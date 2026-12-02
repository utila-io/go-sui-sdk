package sui_types

import (
	"bytes"
	"encoding/hex"
	"errors"
	"reflect"
	"testing"

	"github.com/fardream/go-bcs/bcs"
	"github.com/utila-io/go-sui-sdk/lib"
	"github.com/utila-io/go-sui-sdk/move_types"
)

func TestParseCoinTypeTag(t *testing.T) {
	tag, err := ParseCoinTypeTag("0x2::sui::SUI")
	if err != nil {
		t.Fatal(err)
	}
	if tag.Struct == nil {
		t.Fatal("expected Struct tag")
	}
	if tag.Struct.Module != "sui" || tag.Struct.Name != "SUI" {
		t.Fatalf("unexpected tag: %+v", tag.Struct)
	}
}

func TestParseCoinTypeTag_invalidWrappedError(t *testing.T) {
	_, err := ParseCoinTypeTag("not-a-coin-type")
	if err == nil {
		t.Fatal("expected error")
	}
	if !IsInvalidCoinTypeError(err) {
		t.Fatalf("expected IsInvalidCoinTypeError, got %v", err)
	}
	var inv *InvalidCoinTypeError
	if !errors.As(err, &inv) {
		t.Fatalf("expected errors.As to *InvalidCoinTypeError: %v", err)
	}
}

func TestHexToChainIdentifier(t *testing.T) {
	chain, err := HexToChainIdentifier("4c78adac")
	if err != nil {
		t.Fatal(err)
	}
	if len(chain) != 32 {
		t.Fatalf("expected 32 bytes, got %d", len(chain))
	}
	// First 4 bytes of testnet genesis digest should be 4c78adac
	if chain[0] != 0x4c || chain[1] != 0x78 || chain[2] != 0xad || chain[3] != 0xac {
		t.Fatalf("unexpected chain bytes prefix: %x", chain[:4])
	}
}

func TestTransactionExpirationBCSRoundTrip(t *testing.T) {
	minEpoch := uint64(100)
	maxEpoch := uint64(200)
	nonce := uint32(42)
	chain, _ := HexToChainIdentifier("4c78adac")

	exp := TransactionExpiration{
		ValidDuring: &ValidDuringExpiration{
			MinEpoch: &minEpoch,
			MaxEpoch: &maxEpoch,
			Chain:    chain,
			Nonce:    nonce,
		},
	}

	data, err := bcs.Marshal(exp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded TransactionExpiration
	_, err = bcs.Unmarshal(data, &decoded)
	if err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if decoded.ValidDuring == nil {
		t.Fatal("expected ValidDuring variant")
	}
	if *decoded.ValidDuring.MinEpoch != minEpoch {
		t.Fatalf("min epoch mismatch: got %d", *decoded.ValidDuring.MinEpoch)
	}
	if *decoded.ValidDuring.MaxEpoch != maxEpoch {
		t.Fatalf("max epoch mismatch: got %d", *decoded.ValidDuring.MaxEpoch)
	}
	if decoded.ValidDuring.Nonce != nonce {
		t.Fatalf("nonce mismatch: got %d", decoded.ValidDuring.Nonce)
	}
}

func TestCallArgFundsWithdrawalBCSRoundTrip(t *testing.T) {
	amount := uint64(1_000_000)
	tag, _ := ParseCoinTypeTag("0x2::sui::SUI")

	arg := CallArg{
		FundsWithdrawal: &FundsWithdrawalArg{
			Reservation:  Reservation{MaxAmountU64: &amount},
			TypeArg:      WithdrawalTypeArg{Balance: &tag},
			WithdrawFrom: WithdrawFrom{Sender: &lib.EmptyEnum{}},
		},
	}

	data, err := bcs.Marshal(arg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded CallArg
	_, err = bcs.Unmarshal(data, &decoded)
	if err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if decoded.FundsWithdrawal == nil {
		t.Fatal("expected FundsWithdrawal variant")
	}
	if *decoded.FundsWithdrawal.Reservation.MaxAmountU64 != amount {
		t.Fatalf("amount mismatch: got %d", *decoded.FundsWithdrawal.Reservation.MaxAmountU64)
	}
}

func TestFullTransactionDataWithSIP58BCSRoundTrip(t *testing.T) {
	amount := uint64(500_000)
	tag, _ := ParseCoinTypeTag("0x2::sui::SUI")
	chain, _ := HexToChainIdentifier("4c78adac")
	nonce := uint32(99)
	minEpoch := uint64(10)
	maxEpoch := uint64(20)

	var sender SuiAddress
	sender[31] = 0x01

	ptb := ProgrammableTransaction{
		Inputs: []CallArg{
			{FundsWithdrawal: &FundsWithdrawalArg{
				Reservation:  Reservation{MaxAmountU64: &amount},
				TypeArg:      WithdrawalTypeArg{Balance: &tag},
				WithdrawFrom: WithdrawFrom{Sender: &lib.EmptyEnum{}},
			}},
		},
		Commands: []Command{
			{MoveCall: &ProgrammableMoveCall{
				Package:       Sui2FrameworkID,
				Module:        move_types.Identifier("coin"),
				Function:      move_types.Identifier("redeem_funds"),
				TypeArguments: []move_types.TypeTag{tag},
				Arguments:     []Argument{{Input: ptrU16(0)}},
			}},
		},
	}

	txData := NewProgrammableWithExpiration(
		sender, nil, ptb, 3_000_000, 1000,
		TransactionExpiration{
			ValidDuring: &ValidDuringExpiration{
				MinEpoch: &minEpoch,
				MaxEpoch: &maxEpoch,
				Chain:    chain,
				Nonce:    nonce,
			},
		},
	)

	data, err := bcs.Marshal(txData)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded TransactionData
	_, err = bcs.Unmarshal(data, &decoded)
	if err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if decoded.V1 == nil {
		t.Fatal("expected V1")
	}
	if decoded.V1.Expiration.ValidDuring == nil {
		t.Fatal("expected ValidDuring expiration")
	}
	if decoded.V1.Expiration.ValidDuring.Nonce != nonce {
		t.Fatalf("nonce mismatch: got %d", decoded.V1.Expiration.ValidDuring.Nonce)
	}

	ptbDecoded := decoded.V1.Kind.ProgrammableTransaction
	if ptbDecoded == nil {
		t.Fatal("expected ProgrammableTransaction")
	}
	if len(ptbDecoded.Inputs) != 1 {
		t.Fatalf("expected 1 input, got %d", len(ptbDecoded.Inputs))
	}
	if ptbDecoded.Inputs[0].FundsWithdrawal == nil {
		t.Fatal("expected FundsWithdrawal input")
	}
}

func TestWithdrawalTransfer_WithCoins(t *testing.T) {
	var recipient SuiAddress
	recipient[31] = 0xBB

	coinType, _ := ParseCoinTypeTag("0x2::sui::SUI")

	var coinID1, coinID2 ObjectID
	coinID1[31] = 0xC1
	coinID2[31] = 0xC2
	coins := []*ObjectRef{
		{ObjectId: coinID1},
		{ObjectId: coinID2},
	}

	ptb := NewProgrammableTransactionBuilder()
	err := ptb.WithdrawalTransfer(recipient, coins, 1_500_000, 500_000, coinType)
	if err != nil {
		t.Fatal(err)
	}

	pt := ptb.Finish()

	// Inputs: recipient(0), amount(1), withdrawal(2), coin0(3), coin1(4)
	if len(pt.Inputs) != 5 {
		t.Fatalf("expected 5 inputs, got %d", len(pt.Inputs))
	}
	if pt.Inputs[0].Pure == nil {
		t.Fatal("input[0] must be recipient pure")
	}
	if pt.Inputs[1].Pure == nil {
		t.Fatal("input[1] must be amount pure")
	}
	if pt.Inputs[2].FundsWithdrawal == nil {
		t.Fatal("input[2] must be FundsWithdrawal")
	}
	if pt.Inputs[3].Object == nil {
		t.Fatal("input[3] must be coin object")
	}
	if pt.Inputs[4].Object == nil {
		t.Fatal("input[4] must be coin object")
	}

	// Commands: redeem_funds, MergeCoins, SplitCoins, TransferObjects
	if len(pt.Commands) != 4 {
		t.Fatalf("expected 4 commands, got %d", len(pt.Commands))
	}
	if m, f := moveCallFn(t, pt.Commands[0]); m != "coin" || f != "redeem_funds" {
		t.Fatalf("cmd[0] = %s::%s, want coin::redeem_funds", m, f)
	}
	if pt.Commands[1].MergeCoins == nil {
		t.Fatal("cmd[1] must be MergeCoins")
	}
	if pt.Commands[2].SplitCoins == nil {
		t.Fatal("cmd[2] must be SplitCoins")
	}
	if pt.Commands[3].TransferObjects == nil {
		t.Fatal("cmd[3] must be TransferObjects")
	}

	// BCS round-trip
	var sender SuiAddress
	sender[31] = 0xAA
	txData := NewProgrammable(sender, nil, pt, 0, 0)
	data, err := bcs.Marshal(txData)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded TransactionData
	_, err = bcs.Unmarshal(data, &decoded)
	if err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(decoded.V1.Kind.ProgrammableTransaction.Inputs) != 5 {
		t.Fatal("decoded inputs count mismatch")
	}
	if decoded.V1.Kind.ProgrammableTransaction.Inputs[2].FundsWithdrawal == nil {
		t.Fatal("decoded input[2] must be FundsWithdrawal")
	}
}

func TestWithdrawalTransfer_zeroWithdrawalRejected(t *testing.T) {
	var recipient SuiAddress
	coinType, _ := ParseCoinTypeTag("0x2::sui::SUI")
	ptb := NewProgrammableTransactionBuilder()
	err := ptb.WithdrawalTransfer(recipient, nil, 1, 0, coinType)
	if err == nil {
		t.Fatal("expected error for withdrawalAmount == 0")
	}
}

func TestWithdrawalTransfer_WithoutCoins(t *testing.T) {
	var recipient SuiAddress
	recipient[31] = 0xBB

	coinType, _ := ParseCoinTypeTag("0x2::sui::SUI")

	ptb := NewProgrammableTransactionBuilder()
	err := ptb.WithdrawalTransfer(recipient, nil, 2_000_000, 2_000_000, coinType)
	if err != nil {
		t.Fatal(err)
	}

	pt := ptb.Finish()

	// Inputs: recipient(0), withdrawal(1)
	if len(pt.Inputs) != 2 {
		t.Fatalf("expected 2 inputs, got %d", len(pt.Inputs))
	}
	if pt.Inputs[0].Pure == nil {
		t.Fatal("input[0] must be recipient pure")
	}
	if pt.Inputs[1].FundsWithdrawal == nil {
		t.Fatal("input[1] must be FundsWithdrawal")
	}

	// Commands: redeem_funds, TransferObjects. The redeemed Coin<T> is transferred
	// whole — an unconsumed redeem result would abort with UnusedValueWithoutDrop.
	if len(pt.Commands) != 2 {
		t.Fatalf("expected 2 commands, got %d", len(pt.Commands))
	}
	// Must be coin::redeem_funds — balance::redeem_funds returns a Balance<T>,
	// which is not an object and cannot be handed to TransferObjects.
	if m, f := moveCallFn(t, pt.Commands[0]); m != "coin" || f != "redeem_funds" {
		t.Fatalf("cmd[0] = %s::%s, want coin::redeem_funds", m, f)
	}
	redeem := pt.Commands[0].MoveCall
	if len(redeem.TypeArguments) != 1 || !reflect.DeepEqual(redeem.TypeArguments[0], coinType) {
		t.Fatalf("redeem_funds type arguments = %+v, want [%+v]", redeem.TypeArguments, coinType)
	}
	if len(redeem.Arguments) != 1 || redeem.Arguments[0].Input == nil || *redeem.Arguments[0].Input != 1 {
		t.Fatalf("redeem_funds argument must be the FundsWithdrawal input[1], got %+v", redeem.Arguments)
	}
	if got := *pt.Inputs[1].FundsWithdrawal.Reservation.MaxAmountU64; got != 2_000_000 {
		t.Fatalf("withdrawal reservation = %d, want 2000000", got)
	}
	transfer := pt.Commands[1].TransferObjects
	if transfer == nil {
		t.Fatal("cmd[1] must be TransferObjects")
	}
	if len(transfer.Arguments) != 1 {
		t.Fatalf("expected 1 transferred object, got %d", len(transfer.Arguments))
	}
	if transfer.Arguments[0].Result == nil || *transfer.Arguments[0].Result != 0 {
		t.Fatalf("transferred object must be the redeem_funds result, got %+v", transfer.Arguments[0])
	}
	if transfer.Argument.Input == nil || *transfer.Argument.Input != 0 {
		t.Fatalf("transfer recipient must be input[0], got %+v", transfer.Argument)
	}
}

func TestWithdrawalTransfer_WithoutCoins_amountMismatchRejected(t *testing.T) {
	var recipient SuiAddress
	recipient[31] = 0xBB

	coinType, _ := ParseCoinTypeTag("0x2::sui::SUI")

	ptb := NewProgrammableTransactionBuilder()
	err := ptb.WithdrawalTransfer(recipient, nil, 1_000_000, 2_000_000, coinType)
	if err == nil {
		t.Fatal("expected error when withdrawalAmount != amount and no coins are supplied")
	}
	if len(ptb.Inputs) != 0 || len(ptb.Commands) != 0 {
		t.Fatal("builder must not be mutated on rejection")
	}
}

func ptrU16(v uint16) *uint16 { return &v }

// TestTransactionExpirationValidityDecodesMainnetTx decodes the TransactionData of mainnet
// transaction 3qRFMBSKTMGCvzZJ3XvqqZqtavHb5fDvyjeBpZZ1YGfx, a swap whose expiration is the
// Validity variant.
func TestTransactionExpirationValidityDecodesMainnetTx(t *testing.T) {
	data, err := hex.DecodeString(
		"00001400204598648c5dc4681a78618b37ae11134bfe5d2839f6bbe20a31e8bb9eb054382e00080000000000000000000100000101010125db8128dc9ccbe5fcd15e5700fea555c6b111a8c8a1f20c426b696caac2bea4cef9911d000000000101019ab4" +
			"69842f85fd2a1bac9ba695d867adb1caa7d5705809737922b5cee552eb6fcef9911d0000000001010129e6c1c2176485dc045a2e39eb8844b4ca1cf8452d964447c11202f84a76cb1acef9911d0000000001000832ba0500000000000008102700000000" +
			"000000081625b134a201000000090182ba0500000000000101ada98dd9e028db64e206dd81fdecb3dbc8b4c16be08d9f175550032bfdcf56f3cef9911d00000000000101daa46292632c3c4d8f31f23ea0f9b36a28ff3677e9684980e4438403a67a3d8f" +
			"2e05180000000000000101a7417fb5f59e23b0a7826d78f025653823c49265be07bbf6dd9e553ba4249a56eb90323000000000010010faf816eb2bff92020100000000000000010100000000000000000000000000000000000000000000000000000000" +
			"000000060100000000000000000020d81178a295098522f87d287b9a8a26f59eeaadb87d49a7a80c0ed3d927f808f6020082ba050000000000000744f838219cf67b058f3b37907b655f226153c18e33dfcd0da559a844fea9b1c1067573647375690655" +
			"53445355490000000882ba0500000000000020d81178a295098522f87d287b9a8a26f59eeaadb87d49a7a80c0ed3d927f808f60c00000000000000000000000000000000000000000000000000000000000000000204636f696e0c72656465656d5f6675" +
			"6e6473010744f838219cf67b058f3b37907b655f226153c18e33dfcd0da559a844fea9b1c106757364737569065553445355490001011100020200000101120000000000000000000000000000000000000000000000000000000000000000000204636f" +
			"696e0a73656e645f66756e6473010744f838219cf67b058f3b37907b655f226153c18e33dfcd0da559a844fea9b1c10675736473756906555344535549000202000001130000c263060d3cbb4155057f0010f92f63ca56d5121c298d01f7a33607342ec2" +
			"99b00f636f6d6d697373696f6e5f747970650a70657263656e74616765000000c263060d3cbb4155057f0010f92f63ca56d5121c298d01f7a33607342ec299b00a636f6d6d697373696f6e036e6577000501000002030001010001020001030000000000" +
			"0000000000000000000000000000000000000000000000000000000001066f7074696f6e04736f6d650107c263060d3cbb4155057f0010f92f63ca56d5121c298d01f7a33607342ec299b00a636f6d6d697373696f6e0a436f6d6d697373696f6e000102" +
			"040000c263060d3cbb4155057f0010f92f63ca56d5121c298d01f7a33607342ec299b010756e6976657273616c5f726f75746572056275696c64020744f838219cf67b058f3b37907b655f226153c18e33dfcd0da559a844fea9b1c10675736473756906" +
			"5553445355490007dba34672e30cb065b1f93e3ab55318768fd6fef66c15942c9f7cb846e2f900e704757364630455534443000a0104000105000106000301000000010700010800010900010a00020500010b0000c263060d3cbb4155057f0010f92f63" +
			"ca56d5121c298d01f7a33607342ec299b010756e6976657273616c5f726f757465720d73746172745f726f7574696e67030744f838219cf67b058f3b37907b655f226153c18e33dfcd0da559a844fea9b1c106757364737569065553445355490007dba3" +
			"4672e30cb065b1f93e3ab55318768fd6fef66c15942c9f7cb846e2f900e7047573646304555344430007dba34672e30cb065b1f93e3ab55318768fd6fef66c15942c9f7cb846e2f900e7047573646304555344430002020600010b0000f564e4b265bda2" +
			"e4ba0def91cf290168a8d00a3dd1f3995590d00c3c5f316f550b737761705f726f7574657211737761705f65786163745f795f746f5f780207dba34672e30cb065b1f93e3ab55318768fd6fef66c15942c9f7cb846e2f900e70475736463045553444300" +
			"0744f838219cf67b058f3b37907b655f226153c18e33dfcd0da559a844fea9b1c106757364737569065553445355490005020700010c00010d00010e00010f0000c263060d3cbb4155057f0010f92f63ca56d5121c298d01f7a33607342ec299b010756e" +
			"6976657273616c5f726f757465720e66696e6973685f726f7574696e67030744f838219cf67b058f3b37907b655f226153c18e33dfcd0da559a844fea9b1c106757364737569065553445355490007dba34672e30cb065b1f93e3ab55318768fd6fef66c" +
			"15942c9f7cb846e2f900e704757364630455534443000744f838219cf67b058f3b37907b655f226153c18e33dfcd0da559a844fea9b1c106757364737569065553445355490003020600020700010b0000c263060d3cbb4155057f0010f92f63ca56d512" +
			"1c298d01f7a33607342ec299b010756e6976657273616c5f726f7574657206736574746c65020744f838219cf67b058f3b37907b655f226153c18e33dfcd0da559a844fea9b1c106757364737569065553445355490007dba34672e30cb065b1f93e3ab5" +
			"5318768fd6fef66c15942c9f7cb846e2f900e7047573646304555344430005010400010600020600010b00010f000101020a00011000d81178a295098522f87d287b9a8a26f59eeaadb87d49a7a80c0ed3d927f808f600d81178a295098522f87d287b9a" +
			"8a26f59eeaadb87d49a7a80c0ed3d927f808f66400000000000000436d2b00000000000301310500000000000001320500000000000000002035834a8ac17ca48fb14ac8f99c17c98747e95dd07294ae41a46b382246a4499b65d2bbc101310500000000" +
			"00000301000000030000003a000000",
	)
	if err != nil {
		t.Fatalf("decode hex: %v", err)
	}

	var decoded TransactionData
	if _, err := bcs.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.V1 == nil {
		t.Fatal("expected V1")
	}

	validity := decoded.V1.Expiration.Validity
	if validity == nil {
		t.Fatal("expected Validity expiration")
	}
	if validity.MinEpoch == nil || *validity.MinEpoch != 1329 {
		t.Fatalf("min epoch mismatch: got %v", validity.MinEpoch)
	}
	if validity.MaxEpoch == nil || *validity.MaxEpoch != 1330 {
		t.Fatalf("max epoch mismatch: got %v", validity.MaxEpoch)
	}
	if validity.Nonce != 3250311781 {
		t.Fatalf("nonce mismatch: got %d", validity.Nonce)
	}
	wantProposers := &AllowedProposers{Epoch: 1329, Proposers: []uint32{1, 3, 58}}
	if !reflect.DeepEqual(validity.AllowedProposers, wantProposers) {
		t.Fatalf("allowed proposers mismatch: got %+v", validity.AllowedProposers)
	}

	reencoded, err := bcs.Marshal(decoded)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !bytes.Equal(reencoded, data) {
		t.Fatal("re-encoded TransactionData differs from the mainnet bytes")
	}
}
