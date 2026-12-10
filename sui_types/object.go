package sui_types

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/utila-io/go-sui-sdk/lib"
)

const (
	ObjectStartVersion = SequenceNumber(1)
)

type Data struct {
	Move    *MoveObject
	Package *MovePackage
}

func (d Data) IsBcsEnum() {

}

type MoveObjectType = MoveObjectType_

type MoveObject struct {
	Type              MoveObjectType
	HasPublicTransfer bool
	Version           SequenceNumber
	Contents          []uint8
}

type Owner struct {
	AddressOwner *SuiAddress `json:"AddressOwner"`
	ObjectOwner  *SuiAddress `json:"ObjectOwner"`
	Shared       *struct {
		InitialSharedVersion SequenceNumber `json:"initial_shared_version"`
	} `json:"Shared,omitempty"`
	Immutable             *lib.EmptyEnum         `json:"Immutable,omitempty"`
	ConsensusAddressOwner *ConsensusAddressOwner `json:"ConsensusAddressOwner,omitempty"`
	Party                 *PartyOwner            `json:"Party,omitempty"`
}

func (o Owner) IsBcsEnum() {
}

func (o Owner) Tag() string {
	return ""
}

func (o Owner) Content() string {
	return ""
}

// ConsensusAddressOwner is an object that one address owns and that consensus sequences.
type ConsensusAddressOwner struct {
	StartVersion SequenceNumber `json:"start_version"`
	Owner        SuiAddress     `json:"owner"`
}

// PartyOwner is an object that consensus sequences, with permissions for each address.
type PartyOwner struct {
	StartVersion SequenceNumber `json:"start_version"`
	Permissions  Party          `json:"permissions"`
}

// Party mirrors Sui's RawPartySerde. Permissions are ObjectPermissions bit flags.
// Sui requires Members sorted by address, with no duplicates. Decoding does not check this.
type Party struct {
	DefaultPermissions uint64        `json:"default_permissions"`
	Members            []PartyMember `json:"members"`
}

// PartyMember uses Sui's JSON tuple form: [address, permissions].
type PartyMember struct {
	Address     SuiAddress
	Permissions uint64
}

func (m PartyMember) MarshalJSON() ([]byte, error) {
	return json.Marshal([]any{m.Address, m.Permissions})
}

func (m *PartyMember) UnmarshalJSON(data []byte) error {
	var tuple []json.RawMessage
	if err := json.Unmarshal(data, &tuple); err != nil {
		return fmt.Errorf("party member: %w", err)
	}

	if len(tuple) != 2 {
		return fmt.Errorf("party member: want 2 tuple elements, got %d", len(tuple))
	}

	if err := json.Unmarshal(tuple[0], &m.Address); err != nil {
		return fmt.Errorf("party member address: %w", err)
	}

	// json.Unmarshal ignores null for a uint64 and returns no error.
	if string(bytes.TrimSpace(tuple[1])) == "null" {
		return errors.New("party member permissions: null")
	}

	if err := json.Unmarshal(tuple[1], &m.Permissions); err != nil {
		return fmt.Errorf("party member permissions: %w", err)
	}

	return nil
}

type Object struct {
	Data                Data
	Owner               Owner
	PreviousTransaction TransactionDigest
	StorageRebate       uint64
}
