package rpcv2

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/utila-io/go-sui-sdk/lib"
	"github.com/utila-io/go-sui-sdk/move_types"
	"github.com/utila-io/go-sui-sdk/sui_types"
)

func TestTypeTagString(t *testing.T) {
	u64Tag := move_types.TypeTag{U64: &lib.EmptyEnum{}}
	cases := []struct {
		name string
		in   move_types.TypeTag
		want string
	}{
		{name: "u64", in: u64Tag, want: "u64"},
		{name: "vector of u64", in: move_types.TypeTag{Vector: &u64Tag}, want: "vector<u64>"},
		{name: "address", in: move_types.TypeTag{Address: &lib.EmptyEnum{}}, want: "address"},
		{
			name: "nested struct keeps 64-hex addresses",
			in: move_types.TypeTag{Struct: &move_types.StructTag{
				Address: mustAddress(t, longSuiPackage),
				Module:  "coin",
				Name:    "Coin",
				TypeParams: []move_types.TypeTag{{Struct: &move_types.StructTag{
					Address: mustAddress(t, longSuiPackage),
					Module:  "sui",
					Name:    "SUI",
				}}},
			}},
			want: longGasType,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, typeTagString(c.in))
		})
	}
}

func TestCallArgJSONFundsWithdrawal(t *testing.T) {
	cases := []struct {
		name             string
		withdrawFrom     sui_types.WithdrawFrom
		wantWithdrawFrom interface{}
	}{
		{
			name:             "sender",
			withdrawFrom:     sui_types.WithdrawFrom{Sender: &lib.EmptyEnum{}},
			wantWithdrawFrom: "sender",
		},
		{
			name:             "sponsor",
			withdrawFrom:     sui_types.WithdrawFrom{Sponsor: &lib.EmptyEnum{}},
			wantWithdrawFrom: "sponsor",
		},
		{
			name: "sender allowance",
			withdrawFrom: sui_types.WithdrawFrom{SenderAllowance: &sui_types.SenderAllowanceWithdrawFrom{
				Funder:    mustAddress(t, longOwnerAddress),
				Allowance: mustAddress(t, longObjectID),
			}},
			wantWithdrawFrom: map[string]interface{}{"senderAllowance": map[string]interface{}{
				"funder":    longOwnerAddress,
				"allowance": longObjectID,
			}},
		},
		{
			name: "frozen address",
			withdrawFrom: sui_types.WithdrawFrom{FrozenAddress: &sui_types.FrozenAddressWithdrawFrom{
				SeizedFrom: mustAddress(t, longOwnerAddress),
				SeizeAuth:  mustAddress(t, longObjectID),
			}},
			wantWithdrawFrom: map[string]interface{}{"frozenAddress": map[string]interface{}{
				"seizedFrom": longOwnerAddress,
				"seizeAuth":  longObjectID,
			}},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			maxAmount := uint64(2_000_000)
			arg := sui_types.CallArg{FundsWithdrawal: &sui_types.FundsWithdrawalArg{
				Reservation: sui_types.Reservation{MaxAmountU64: &maxAmount},
				TypeArg: sui_types.WithdrawalTypeArg{Balance: &move_types.TypeTag{Struct: &move_types.StructTag{
					Address: mustAddress(t, longSuiPackage),
					Module:  "sui",
					Name:    "SUI",
				}}},
				WithdrawFrom: c.withdrawFrom,
			}}

			require.Equal(t, map[string]interface{}{
				"type":         "fundsWithdrawal",
				"reservation":  map[string]interface{}{"maxAmountU64": "2000000"},
				"typeArg":      map[string]interface{}{"balance": longSuiType},
				"withdrawFrom": c.wantWithdrawFrom,
			}, callArgJSON(arg, ""))
		})
	}
}
