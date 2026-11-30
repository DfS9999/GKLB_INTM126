package contract

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

const (
	PartTypeEngine       = "ENG"
	PartTypeTransmission = "TRN"
	PartTypeBrake        = "BRK"

	OrgBudapestMSP = "TelephelyBudapestMSP"
	OrgGyorMSP     = "TelephelyGyorMSP"

	ActionRegistered  = "REGISTERED"
	ActionRepair      = "REPAIR"
	ActionTransferred = "TRANSFERRED"

	partObjectType = "part"
)

// SmartContract manages critical vehicle parts and their immutable repair/transfer history.
type SmartContract struct {
	contractapi.Contract
}

// RepairEvent captures the latest registration, repair, or ownership transfer event.
type RepairEvent struct {
	Action      string `json:"action"`
	Description string `json:"description"`
	PerformedBy string `json:"performedBy"`
	OrgMSP      string `json:"orgMsp"`
}

// AutoPart is the single ledger state struct used for all three critical auto part types.
// Unused type-specific fields remain zero/empty and are omitted from JSON.
type AutoPart struct {
	TypeID           string      `json:"typeId"`
	ElementID        string      `json:"elementId"`
	OwnerOrg         string      `json:"ownerOrg"`
	MileageKm        int         `json:"mileageKm,omitempty" metadata:"mileageKm,optional"`
	FuelType         string      `json:"fuelType,omitempty" metadata:"fuelType,optional"`
	GearCount        int         `json:"gearCount,omitempty" metadata:"gearCount,optional"`
	TransmissionType string      `json:"transmissionType,omitempty" metadata:"transmissionType,optional"`
	BrakeType        string      `json:"brakeType,omitempty" metadata:"brakeType,optional"`
	PadThicknessMM   int         `json:"padThicknessMm,omitempty" metadata:"padThicknessMm,optional"`
	LastEvent        RepairEvent `json:"lastEvent"`
	UpdatedAt        string      `json:"updatedAt"`
}

// HistoryRecord represents one immutable blockchain transaction snapshot returned by GetHistoryForKey.
type HistoryRecord struct {
	TxID      string    `json:"txId"`
	Timestamp string    `json:"timestamp"`
	IsDelete  bool      `json:"isDelete"`
	Record    *AutoPart `json:"record,omitempty" metadata:"record,optional"`
}

func validatePartType(typeID string) (string, error) {
	t := strings.ToUpper(strings.TrimSpace(typeID))
	switch t {
	case PartTypeEngine, PartTypeTransmission, PartTypeBrake:
		return t, nil
	default:
		return "", fmt.Errorf("invalid input: unsupported part type %q (allowed: ENG, TRN, BRK)", typeID)
	}
}

func validateOrgMSP(mspID string) error {
	id := strings.TrimSpace(mspID)
	if len(id) < 4 || !strings.HasSuffix(id, "MSP") || strings.ContainsAny(id, " \t\r\n/") {
		return fmt.Errorf("invalid input: unsupported organization MSP %q (must end with 'MSP')", mspID)
	}
	return nil
}

func validateElementID(elementID string) (string, error) {
	id := strings.TrimSpace(elementID)
	if id == "" || strings.ContainsRune(id, '\x00') {
		return "", fmt.Errorf("invalid input: elementId must be non-empty")
	}
	return id, nil
}

func makePartKey(ctx contractapi.TransactionContextInterface, typeID, elementID string) (string, string, string, error) {
	t, err := validatePartType(typeID)
	if err != nil {
		return "", "", "", err
	}
	id, err := validateElementID(elementID)
	if err != nil {
		return "", "", "", err
	}
	key, err := ctx.GetStub().CreateCompositeKey(partObjectType, []string{t, id})
	if err != nil {
		return "", "", "", fmt.Errorf("failed to create composite key: %w", err)
	}
	return key, t, id, nil
}

func callerOrgMSP(ctx contractapi.TransactionContextInterface) (string, error) {
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return "", fmt.Errorf("failed to get client MSP ID: %w", err)
	}
	if err := validateOrgMSP(mspID); err != nil {
		return "", err
	}
	return mspID, nil
}

func txTimestampRFC3339(ctx contractapi.TransactionContextInterface) (string, error) {
	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return "", fmt.Errorf("failed to get transaction timestamp: %w", err)
	}
	return ts.AsTime().UTC().Format(time.RFC3339), nil
}

// RegisterPart registers a new critical auto part under composite key part~<typeId>~<elementId>.
func (s *SmartContract) RegisterPart(
	ctx contractapi.TransactionContextInterface,
	typeID, elementID string,
	mileageKm int, fuelType string,
	gearCount int, transmissionType string,
	brakeType string, padThicknessMm int,
	description, performedBy string,
) (*AutoPart, error) {
	key, normType, normID, err := makePartKey(ctx, typeID, elementID)
	if err != nil {
		return nil, err
	}
	performedBy = strings.TrimSpace(performedBy)
	if performedBy == "" {
		return nil, fmt.Errorf("invalid input: performedBy must be non-empty")
	}
	callerMSP, err := callerOrgMSP(ctx)
	if err != nil {
		return nil, err
	}

	existing, err := ctx.GetStub().GetState(key)
	if err != nil {
		return nil, fmt.Errorf("failed to read world state: %w", err)
	}
	if existing != nil {
		return nil, fmt.Errorf("already exists: part %s/%s already registered", normType, normID)
	}

	updatedAt, err := txTimestampRFC3339(ctx)
	if err != nil {
		return nil, err
	}

	desc := strings.TrimSpace(description)
	if desc == "" {
		desc = "Initial registration"
	}

	part := AutoPart{
		TypeID:    normType,
		ElementID: normID,
		OwnerOrg:  callerMSP,
		LastEvent: RepairEvent{
			Action:      ActionRegistered,
			Description: desc,
			PerformedBy: performedBy,
			OrgMSP:      callerMSP,
		},
		UpdatedAt: updatedAt,
	}

	switch normType {
	case PartTypeEngine:
		if mileageKm < 0 {
			return nil, fmt.Errorf("invalid input: mileageKm cannot be negative")
		}
		part.MileageKm = mileageKm
		part.FuelType = strings.TrimSpace(fuelType)
	case PartTypeTransmission:
		if gearCount < 0 {
			return nil, fmt.Errorf("invalid input: gearCount cannot be negative")
		}
		part.GearCount = gearCount
		part.TransmissionType = strings.TrimSpace(transmissionType)
	case PartTypeBrake:
		if padThicknessMm < 0 {
			return nil, fmt.Errorf("invalid input: padThicknessMm cannot be negative")
		}
		part.BrakeType = strings.TrimSpace(brakeType)
		part.PadThicknessMM = padThicknessMm
	}

	return savePart(ctx, key, &part)
}

// RecordRepair logs a repair/maintenance event on an existing part.
// Prerequisite: the calling organization must currently hold (own) the part.
func (s *SmartContract) RecordRepair(
	ctx contractapi.TransactionContextInterface,
	typeID, elementID, description, performedBy string,
) (*AutoPart, error) {
	key, normType, normID, err := makePartKey(ctx, typeID, elementID)
	if err != nil {
		return nil, err
	}
	description = strings.TrimSpace(description)
	if description == "" {
		return nil, fmt.Errorf("invalid input: repair description must be non-empty")
	}
	performedBy = strings.TrimSpace(performedBy)
	if performedBy == "" {
		return nil, fmt.Errorf("invalid input: performedBy must be non-empty")
	}
	callerMSP, err := callerOrgMSP(ctx)
	if err != nil {
		return nil, err
	}

	part, err := readOwnedPart(ctx, key, normType, normID, callerMSP)
	if err != nil {
		return nil, err
	}

	updatedAt, err := txTimestampRFC3339(ctx)
	if err != nil {
		return nil, err
	}

	part.LastEvent = RepairEvent{
		Action:      ActionRepair,
		Description: description,
		PerformedBy: performedBy,
		OrgMSP:      callerMSP,
	}
	part.UpdatedAt = updatedAt

	return savePart(ctx, key, part)
}

// TransferPart transfers ownership of a part from the current OwnerOrg to another organization.
func (s *SmartContract) TransferPart(
	ctx contractapi.TransactionContextInterface,
	typeID, elementID, targetOrgMSP, description, performedBy string,
) (*AutoPart, error) {
	key, normType, normID, err := makePartKey(ctx, typeID, elementID)
	if err != nil {
		return nil, err
	}
	targetOrgMSP = strings.TrimSpace(targetOrgMSP)
	if err := validateOrgMSP(targetOrgMSP); err != nil {
		return nil, err
	}
	performedBy = strings.TrimSpace(performedBy)
	if performedBy == "" {
		return nil, fmt.Errorf("invalid input: performedBy must be non-empty")
	}
	callerMSP, err := callerOrgMSP(ctx)
	if err != nil {
		return nil, err
	}
	if targetOrgMSP == callerMSP {
		return nil, fmt.Errorf("invalid input: target organization must differ from current owner %s", callerMSP)
	}

	part, err := readOwnedPart(ctx, key, normType, normID, callerMSP)
	if err != nil {
		return nil, err
	}

	updatedAt, err := txTimestampRFC3339(ctx)
	if err != nil {
		return nil, err
	}

	desc := strings.TrimSpace(description)
	if desc == "" {
		desc = fmt.Sprintf("Transferred from %s to %s", callerMSP, targetOrgMSP)
	}

	part.OwnerOrg = targetOrgMSP
	part.LastEvent = RepairEvent{
		Action:      ActionTransferred,
		Description: desc,
		PerformedBy: performedBy,
		OrgMSP:      callerMSP,
	}
	part.UpdatedAt = updatedAt

	return savePart(ctx, key, part)
}

// GetPart reads the current state of a single auto part from world state.
func (s *SmartContract) GetPart(
	ctx contractapi.TransactionContextInterface,
	typeID, elementID string,
) (*AutoPart, error) {
	key, normType, normID, err := makePartKey(ctx, typeID, elementID)
	if err != nil {
		return nil, err
	}
	return readPartByKey(ctx, key, normType, normID)
}

// ListParts returns all parts in world state, optionally filtered by typeID ("ENG", "TRN", "BRK").
func (s *SmartContract) ListParts(
	ctx contractapi.TransactionContextInterface,
	typeID string,
) ([]*AutoPart, error) {
	var attrs []string
	if strings.TrimSpace(typeID) != "" {
		normType, err := validatePartType(typeID)
		if err != nil {
			return nil, err
		}
		attrs = []string{normType}
	}

	iter, err := ctx.GetStub().GetStateByPartialCompositeKey(partObjectType, attrs)
	if err != nil {
		return nil, fmt.Errorf("failed to query parts by composite key: %w", err)
	}
	defer iter.Close()

	parts := make([]*AutoPart, 0)
	for iter.HasNext() {
		kv, err := iter.Next()
		if err != nil {
			return nil, fmt.Errorf("failed iterating parts: %w", err)
		}
		var part AutoPart
		if err := json.Unmarshal(kv.Value, &part); err != nil {
			return nil, fmt.Errorf("failed to unmarshal part %s: %w", kv.Key, err)
		}
		parts = append(parts, &part)
	}
	return parts, nil
}

// GetPartHistory returns the full immutable blockchain history of a part using GetHistoryForKey.
func (s *SmartContract) GetPartHistory(
	ctx contractapi.TransactionContextInterface,
	typeID, elementID string,
) ([]*HistoryRecord, error) {
	key, normType, normID, err := makePartKey(ctx, typeID, elementID)
	if err != nil {
		return nil, err
	}

	iter, err := ctx.GetStub().GetHistoryForKey(key)
	if err != nil {
		return nil, fmt.Errorf("failed to query history for %s/%s: %w", normType, normID, err)
	}
	defer iter.Close()

	records := make([]*HistoryRecord, 0)
	for iter.HasNext() {
		mod, err := iter.Next()
		if err != nil {
			return nil, fmt.Errorf("failed iterating history: %w", err)
		}
		var part *AutoPart
		if len(mod.Value) > 0 {
			part = new(AutoPart)
			if err := json.Unmarshal(mod.Value, part); err != nil {
				return nil, fmt.Errorf("failed to unmarshal history value: %w", err)
			}
		}
		ts := ""
		if mod.Timestamp != nil {
			ts = mod.Timestamp.AsTime().UTC().Format(time.RFC3339)
		}
		records = append(records, &HistoryRecord{
			TxID:      mod.TxId,
			Timestamp: ts,
			IsDelete:  mod.IsDelete,
			Record:    part,
		})
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("not found: part %s/%s does not exist", normType, normID)
	}
	return records, nil
}

func readPartByKey(
	ctx contractapi.TransactionContextInterface,
	key, normType, normID string,
) (*AutoPart, error) {
	raw, err := ctx.GetStub().GetState(key)
	if err != nil {
		return nil, fmt.Errorf("failed to read world state: %w", err)
	}
	if raw == nil {
		return nil, fmt.Errorf("not found: part %s/%s does not exist", normType, normID)
	}
	var part AutoPart
	if err := json.Unmarshal(raw, &part); err != nil {
		return nil, fmt.Errorf("failed to unmarshal part: %w", err)
	}
	return &part, nil
}

func readOwnedPart(
	ctx contractapi.TransactionContextInterface,
	key, normType, normID, callerMSP string,
) (*AutoPart, error) {
	part, err := readPartByKey(ctx, key, normType, normID)
	if err != nil {
		return nil, err
	}
	if part.OwnerOrg != callerMSP {
		return nil, fmt.Errorf("permission denied: organization %s is not the current owner (%s) of %s/%s",
			callerMSP, part.OwnerOrg, normType, normID)
	}
	return part, nil
}

func savePart(ctx contractapi.TransactionContextInterface, key string, part *AutoPart) (*AutoPart, error) {
	raw, err := json.Marshal(part)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal part: %w", err)
	}
	if err := ctx.GetStub().PutState(key, raw); err != nil {
		return nil, fmt.Errorf("failed to save part to world state: %w", err)
	}
	return part, nil
}
