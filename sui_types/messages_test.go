package sui_types

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/fardream/go-bcs/bcs"
	"github.com/stretchr/testify/require"

	"github.com/utila-io/go-sui-sdk/lib"
)

func repeatedAddress(b byte) SuiAddress {
	var address SuiAddress
	copy(address[:], bytes.Repeat([]byte{b}, len(address)))

	return address
}

// TestWithdrawFromBcs checks the variant indices and field order against Sui's format__sui.yaml.snap.
func TestWithdrawFromBcs(t *testing.T) {
	tests := []struct {
		name    string
		value   WithdrawFrom
		wantHex string
	}{
		{
			name:    "sender",
			value:   WithdrawFrom{Sender: &lib.EmptyEnum{}},
			wantHex: "00",
		},
		{
			name:    "sponsor",
			value:   WithdrawFrom{Sponsor: &lib.EmptyEnum{}},
			wantHex: "01",
		},
		{
			name: "sender allowance",
			value: WithdrawFrom{SenderAllowance: &SenderAllowanceWithdrawFrom{
				Funder:    repeatedAddress(0xaa),
				Allowance: repeatedAddress(0xbb),
			}},
			wantHex: "02" + strings.Repeat("aa", 32) + strings.Repeat("bb", 32),
		},
		{
			name: "frozen address",
			value: WithdrawFrom{FrozenAddress: &FrozenAddressWithdrawFrom{
				SeizedFrom: repeatedAddress(0xcc),
				SeizeAuth:  repeatedAddress(0xdd),
			}},
			wantHex: "03" + strings.Repeat("cc", 32) + strings.Repeat("dd", 32),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			encoded, err := bcs.Marshal(tt.value)
			require.NoError(t, err)
			require.Equal(t, tt.wantHex, hex.EncodeToString(encoded))

			var decoded WithdrawFrom
			_, err = bcs.Unmarshal(encoded, &decoded)
			require.NoError(t, err)
			require.Equal(t, tt.value, decoded)
		})
	}
}

func TestObjectArgReceivingBcsRoundTrip(t *testing.T) {
	objectID, err := NewAddressFromHex("0x1351555dfb66e746c04e1f22a6b55535352075806d55558796b78d732dc7ec33")
	require.NoError(t, err)
	digest, err := NewDigest("FPkg47tVeD87ufWfcfkfaV4eBg85Yi8XuXckNJUCsWPM")
	require.NoError(t, err)
	ref := &ObjectRef{ObjectId: *objectID, Version: 450348042, Digest: *digest}

	arg := ObjectArg{Receiving: ref}
	require.Equal(t, *objectID, arg.id())

	encoded, err := bcs.Marshal(arg)
	require.NoError(t, err)
	// Receiving is BCS enum variant 2, with the same ObjectRef payload as
	// ImmOrOwnedObject (variant 0).
	require.EqualValues(t, 2, encoded[0])
	owned, err := bcs.Marshal(ObjectArg{ImmOrOwnedObject: ref})
	require.NoError(t, err)
	require.Equal(t, owned[1:], encoded[1:])

	var decoded ObjectArg
	_, err = bcs.Unmarshal(encoded, &decoded)
	require.NoError(t, err)
	require.Nil(t, decoded.ImmOrOwnedObject)
	require.Nil(t, decoded.SharedObject)
	require.Equal(t, arg, decoded)
}
