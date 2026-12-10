package sui_types

import (
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"github.com/fardream/go-bcs/bcs"
	"github.com/stretchr/testify/require"

	"github.com/utila-io/go-sui-sdk/lib"
)

// TestOwnerBcs checks the variant indices and field order against Sui's format__sui.yaml.snap.
func TestOwnerBcs(t *testing.T) {
	owner := repeatedAddress(0xaa)

	tests := []struct {
		name    string
		value   Owner
		wantHex string
	}{
		{
			name:    "address owner",
			value:   Owner{AddressOwner: &owner},
			wantHex: "00" + strings.Repeat("aa", 32),
		},
		{
			name:    "object owner",
			value:   Owner{ObjectOwner: &owner},
			wantHex: "01" + strings.Repeat("aa", 32),
		},
		{
			name: "shared",
			value: Owner{Shared: &struct {
				InitialSharedVersion SequenceNumber `json:"initial_shared_version"`
			}{InitialSharedVersion: 9}},
			wantHex: "02" + "0900000000000000",
		},
		{
			name:    "immutable",
			value:   Owner{Immutable: &lib.EmptyEnum{}},
			wantHex: "03",
		},
		{
			name: "consensus address owner",
			value: Owner{ConsensusAddressOwner: &ConsensusAddressOwner{
				StartVersion: 7,
				Owner:        owner,
			}},
			wantHex: "04" + "0700000000000000" + strings.Repeat("aa", 32),
		},
		{
			name: "party without members",
			value: Owner{Party: &PartyOwner{
				StartVersion: 258,
				Permissions:  Party{DefaultPermissions: 15, Members: []PartyMember{}},
			}},
			wantHex: "05" + "0201000000000000" + "0f00000000000000" + "00",
		},
		{
			name: "party with members",
			value: Owner{Party: &PartyOwner{
				StartVersion: 258,
				Permissions: Party{
					DefaultPermissions: 0,
					Members: []PartyMember{
						{Address: repeatedAddress(0xaa), Permissions: 3},
						{Address: repeatedAddress(0xbb), Permissions: 15},
					},
				},
			}},
			wantHex: "05" + "0201000000000000" + "0000000000000000" + "02" +
				strings.Repeat("aa", 32) + "0300000000000000" +
				strings.Repeat("bb", 32) + "0f00000000000000",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			encoded, err := bcs.Marshal(tt.value)
			require.NoError(t, err)
			require.Equal(t, tt.wantHex, hex.EncodeToString(encoded))

			var decoded Owner
			_, err = bcs.Unmarshal(encoded, &decoded)
			require.NoError(t, err)
			require.Equal(t, tt.value, decoded)
		})
	}
}

// TestPartyOwnerJSON uses Sui's serde form, where Party members are [address, permissions] tuples.
func TestPartyOwnerJSON(t *testing.T) {
	membersJSON := `[["0x` + strings.Repeat("aa", 32) + `",3]]`
	suiJSON := `{"Party":{"start_version":258,"permissions":{"default_permissions":15,"members":` + membersJSON + `}}}`
	want := Owner{Party: &PartyOwner{
		StartVersion: 258,
		Permissions: Party{
			DefaultPermissions: 15,
			Members:            []PartyMember{{Address: repeatedAddress(0xaa), Permissions: 3}},
		},
	}}

	var decoded Owner
	err := json.Unmarshal([]byte(suiJSON), &decoded)
	require.NoError(t, err)
	require.Equal(t, want, decoded)

	encoded, err := json.Marshal(decoded.Party.Permissions.Members)
	require.NoError(t, err)
	require.JSONEq(t, membersJSON, string(encoded))
}

func TestPartyMemberJSONRejectsMalformedTuple(t *testing.T) {
	address := `"0x` + strings.Repeat("aa", 32) + `"`
	tests := []struct {
		name  string
		input string
	}{
		{name: "object", input: `{"address":` + address + `,"permissions":3}`},
		{name: "one element", input: `[` + address + `]`},
		{name: "three elements", input: `[` + address + `,3,4]`},
		{name: "bad address", input: `["0xzz",3]`},
		{name: "string permissions", input: `[` + address + `,"3"]`},
		{name: "null permissions", input: `[` + address + `,null]`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var member PartyMember
			require.Error(t, json.Unmarshal([]byte(tt.input), &member))
		})
	}
}
