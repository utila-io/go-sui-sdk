#!/usr/bin/env bash
# Find Sui testnet and mainnet releases with a new BCS format.
# For each release from the last 48 hours, compare its format with the previous release of the same network.
# The previous release is the next lower version that is not a draft or a prerelease.
# It must be in the newest 100 releases.
# Report each release with a different format. The check keeps no state.
#
# Usage: scripts/sui-format-drift.sh [--dry-run] [--ignore-window] [--tag <tag>]
#   --dry-run        Print the Slack text and the step summary. Do not write the GitHub Actions files.
#   --ignore-window  Check the highest version of each network, also if it is older than the window. Use it to test.
#   --tag <tag>      Check only <tag>, for example mainnet-v1.79.1, and ignore the window. Use it to test.
#
# In GitHub Actions, the script writes the outputs "drift" and "text" and the step summary.
# Outside GitHub Actions, it prints them.
# The exit status is 3 when the script reports a release.
# The script reads GitHub with gh and needs gh to be signed in. In GitHub Actions, set GH_TOKEN.
set -euo pipefail

sui_repo=https://github.com/MystenLabs/sui
schema_path=crates/sui-types/tests/snapshots/format__sui.yaml.snap
networks="testnet mainnet"
# sui_types mirrors these types. The report also flags each type that they reference.
mirrored=(
  TransactionData TransactionExpiration TransactionKind Command Argument CallArg ObjectArg Reservation
  WithdrawalTypeArg WithdrawFrom Owner Data MoveObjectType_ TypeTag
)
# The workflow runs each day. Thus a run that is less than 24 hours late cannot miss a release.
# Usually a release gets two reports.
window_hours=48
drift_exit=3

dry_run=false
ignore_window=false
only_tag=""
while [ $# -gt 0 ]; do
  case $1 in
  --dry-run) dry_run=true ;;
  --ignore-window) ignore_window=true ;;
  --tag)
    only_tag=${2:?--tag needs a tag}
    shift
    ;;
  *)
    echo "unknown argument: $1" >&2
    exit 2
    ;;
  esac
  shift
done

if [ -n "$only_tag" ]; then
  networks=${only_tag%%-v*}
  case $networks in
  testnet | mainnet) ;;
  *)
    echo "--tag needs a testnet or mainnet tag, not $only_tag." >&2
    exit 2
    ;;
  esac
fi

# gh adds colors or fails when colors are forced. jq and diff need plain output.
unset CLICOLOR_FORCE GH_FORCE_TTY

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# Write the response of a gh api call to the file. A transient GitHub error must not stop the run.
gh_get() { # dest gh-api-arguments...
  local dest=$1 attempt
  shift

  for attempt in 1 2 3; do
    if gh api "$@" >"$dest"; then
      return 0
    fi

    if [ "$attempt" -lt 3 ]; then
      sleep $((attempt * 10))
    fi
  done

  return 1
}

# Download the schema file of the tag once, and print its path.
schema() { # tag
  local dest="$work/$1.snap"

  if [ ! -e "$dest" ]; then
    if ! gh_get "$dest.part" -H "Accept: application/vnd.github.raw+json" \
      "repos/MystenLabs/sui/contents/$schema_path?ref=$1"; then
      echo "Cannot download $schema_path at $1." >&2
      return 1
    fi

    mv "$dest.part" "$dest"
  fi

  echo "$dest"
}

# Print "<tag> <published epoch> <published ISO time>" for each release of the network, lowest version first.
network_releases() { # releases network
  jq -r --arg n "$2" '
    .[]
    | select(.draft == false and .prerelease == false and .published_at != null)
    | select(.tag_name | test("^" + $n + "-v[0-9]+\\.[0-9]+\\.[0-9]+$"))
    | "\(.tag_name) \(.published_at | fromdateiso8601) \(.published_at)"' "$1" |
    sort -V -k1,1
}

# Print "<tag> <previous tag> <published ISO time>" for each release that this run checks.
releases_to_check() { # releases
  awk -v now="$now" -v max_age=$((window_hours * 3600)) -v only="$only_tag" -v newest="$ignore_window" '
    { tag[NR] = $1; epoch[NR] = $2; iso[NR] = $3; if ($1 == only) found = NR }
    END {
      if (only != "" && !found) { print "Found no release " only " in the newest releases." > "/dev/stderr"; exit 1 }
      first = 1; last = NR
      if (only != "") first = last = found
      else if (newest == "true") first = last
      for (i = first; i <= last; i++) {
        if (only == "" && newest != "true" && now - epoch[i] >= max_age) continue
        if (i == 1) { print "Found no release before " tag[i] " in the newest releases." > "/dev/stderr"; exit 1 }
        print tag[i], tag[i - 1], iso[i]
      }
    }' "$1"
}

# Print "<type> <added|removed|changed>" for each top-level type that differs between the two files.
changed_types() { # old new
  awk '
    FNR == 1 { f++; t = "" }
    /^[A-Za-z0-9_]+:$/ { t = substr($0, 1, length($0) - 1); all[t] = 1; body[f, t] = ""; next }
    t != "" { body[f, t] = body[f, t] $0 "\n" }
    END {
      for (t in all) {
        if (!((1, t) in body)) print t, "added"
        else if (!((2, t) in body)) print t, "removed"
        else if (body[1, t] != body[2, t]) print t, "changed"
      }
    }' "$1" "$2" | sort
}

# Print the mirrored types and all types that they reference, directly or not, in the given files.
mirrored_closure() { # files...
  awk '
    FNR == 1 { t = "" }
    /^[A-Za-z0-9_]+:$/ { t = substr($0, 1, length($0) - 1); next }
    t != "" && match($0, /TYPENAME: [A-Za-z0-9_]+/) { print t, substr($0, RSTART + 10, RLENGTH - 10) }' "$@" |
    awk -v seeds="${mirrored[*]}" '
      BEGIN { n = split(seeds, q); for (i = 1; i <= n; i++) seen[q[i]] = 1 }
      { refs[$1] = refs[$1] " " $2 }
      END {
        for (i = 1; i <= n; i++) {
          k = split(refs[q[i]], r)
          for (j = 1; j <= k; j++) if (!(r[j] in seen)) { seen[r[j]] = 1; q[++n] = r[j] }
        }
        for (s in seen) print s
      }' | sort
}

# Print "<0|1> <type> <change>" for each changed type. 0 marks a mirrored type. Mirrored types come first.
flagged_types() { # old new
  changed_types "$1" "$2" >"$work/types"
  mirrored_closure "$1" "$2" >"$work/mirrored"
  awk 'NR == FNR { m[$1] = 1; next } { print ($1 in m ? 0 : 1), $1, $2 }' "$work/mirrored" "$work/types" |
    sort -k1,1n -k2,2
}

# Print the types of one group as a comma list for Slack.
slack_types() { # flagged group
  awk -v g="$2" '
    $1 == g { printf "%s`%s`%s", (n++ ? ", " : ""), $2, ($3 == "changed" ? "" : " (" $3 ")") }
    END { print (n ? "" : "none") }' "$1"
}

releases="$work/releases.json"
gh_get "$releases" "repos/MystenLabs/sui/releases?per_page=100"
now=$(date +%s)
reported=""
sections="$work/sections.txt"
slack="$work/slack.txt"
summary="$work/summary.md"
echo "# Sui BCS format changes" >"$summary"
: >"$sections"

for network in $networks; do
  network_releases "$releases" "$network" >"$work/$network.releases"
  if [ ! -s "$work/$network.releases" ]; then
    echo "Found no $network release in the newest releases of $sui_repo." >&2
    exit 1
  fi

  releases_to_check "$work/$network.releases" >"$work/$network.check"

  if [ ! -s "$work/$network.check" ]; then
    echo "$network: no release in the last $window_hours hours."
    printf '\n## %s\n\nNo release in the last %s hours.\n' "$network" "$window_hours" >>"$summary"
    continue
  fi

  while read -r tag previous published_at <&3; do
    new=$(schema "$tag")
    old=$(schema "$previous")
    tag_link="[$tag]($sui_repo/releases/tag/$tag)"
    previous_link="[$previous]($sui_repo/releases/tag/$previous)"
    {
      echo
      echo "## $tag"
      echo
      echo "Release $tag_link, published $published_at. Previous $network release: $previous_link."
      echo
    } >>"$summary"

    status=0
    diff -u --label "$previous" --label "$tag" "$old" "$new" >"$work/$tag.diff" || status=$?
    if [ "$status" -gt 1 ]; then
      exit "$status"
    fi

    if [ "$status" -eq 0 ]; then
      echo "$network: $tag has the same format as $previous."
      echo "The formats are the same." >>"$summary"
      continue
    fi

    echo "$network: $tag has a different format than $previous. Reporting it."
    reported="$reported $tag"
    flagged_types "$old" "$new" >"$work/$tag.flagged"
    {
      echo "*$network*: <$sui_repo/releases/tag/$tag|$tag> has a different BCS format than" \
        "<$sui_repo/releases/tag/$previous|$previous>."
      echo "• Mirrored types: $(slack_types "$work/$tag.flagged" 0)"
      echo "• Other types: $(slack_types "$work/$tag.flagged" 1)"
    } >>"$sections"
    {
      echo "The formats differ."
      echo
      echo "**mirrored** marks a type that \`sui_types\` mirrors, or a type that a mirrored type references."
      echo
      awk '{ printf "- `%s` %s%s\n", $2, $3, ($1 == 0 ? " **mirrored**" : "") }' "$work/$tag.flagged"
      echo
      echo '```diff'
      cat "$work/$tag.diff"
      echo '```'
    } >>"$summary"
  done 3<"$work/$network.check"
done

if [ -n "$reported" ]; then
  run_url="${GITHUB_SERVER_URL:-https://github.com}/${GITHUB_REPOSITORY:-<repo>}/actions/runs/${GITHUB_RUN_ID:-<run>}"
  {
    echo ":warning: *Sui BCS format change*"
    cat "$sections"
    echo "Port the changed mirrored types to \`sui_types\`. Full diff: <$run_url|run summary>."
  } >"$slack"
fi

if $dry_run || [ -z "${GITHUB_OUTPUT:-}" ]; then
  if [ -n "$reported" ]; then
    echo "--- Slack text"
    cat "$slack"
  fi

  echo "--- Step summary"
  cat "$summary"
else
  cat "$summary" >>"${GITHUB_STEP_SUMMARY:?}"
  if [ -n "$reported" ]; then
    {
      echo "drift=true"
      echo "text<<SUI_FORMAT_DRIFT_EOF"
      cat "$slack"
      echo "SUI_FORMAT_DRIFT_EOF"
    } >>"$GITHUB_OUTPUT"
  fi
fi

if [ -n "$reported" ]; then
  echo "Reported:$reported." >&2
  exit "$drift_exit"
fi
