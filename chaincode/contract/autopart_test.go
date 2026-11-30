package contract_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"

	"gklb_intm126/chaincode/contract"
)

func TestRegisterAndGetParts(t *testing.T) {
	sc := &contract.SmartContract{}
	ctx := newFakeContext(contract.OrgBudapestMSP)

	eng, err := sc.RegisterPart(ctx, "ENG", "ENG-001", 120000, "Diesel", 0, "", "", 0, "Initial registration", "budapest")
	if err != nil {
		t.Fatalf("RegisterPart ENG failed: %v", err)
	}
	if eng.TypeID != "ENG" || eng.ElementID != "ENG-001" {
		t.Fatalf("unexpected identifiers: %+v", eng)
	}
	if eng.OwnerOrg != contract.OrgBudapestMSP {
		t.Fatalf("expected OwnerOrg=%s, got %s", contract.OrgBudapestMSP, eng.OwnerOrg)
	}
	if eng.MileageKm != 120000 || eng.FuelType != "Diesel" {
		t.Fatalf("unexpected engine fields: %+v", eng)
	}
	if eng.LastEvent.Action != contract.ActionRegistered || eng.LastEvent.OrgMSP != contract.OrgBudapestMSP {
		t.Fatalf("unexpected LastEvent: %+v", eng.LastEvent)
	}
	if eng.UpdatedAt == "" {
		t.Fatal("expected deterministic UpdatedAt timestamp")
	}

	// Register TRN from Gyor
	ctx.setOrg(contract.OrgGyorMSP)
	trn, err := sc.RegisterPart(ctx, "TRN", "TRN-001", 0, "", 6, "Manual", "", 0, "Factory gearbox", "gyor")
	if err != nil {
		t.Fatalf("RegisterPart TRN failed: %v", err)
	}
	if trn.GearCount != 6 || trn.TransmissionType != "Manual" || trn.OwnerOrg != contract.OrgGyorMSP {
		t.Fatalf("unexpected TRN part: %+v", trn)
	}

	// Register BRK from Budapest
	ctx.setOrg(contract.OrgBudapestMSP)
	brk, err := sc.RegisterPart(ctx, "BRK", "BRK-001", 0, "", 0, "", "Ceramic", 12, "Front brake module", "budapest")
	if err != nil {
		t.Fatalf("RegisterPart BRK failed: %v", err)
	}
	if brk.BrakeType != "Ceramic" || brk.PadThicknessMM != 12 {
		t.Fatalf("unexpected BRK part: %+v", brk)
	}

	// Duplicate registration must fail
	ctx.nextTx()
	if _, err := sc.RegisterPart(ctx, "ENG", "ENG-001", 1000, "Petrol", 0, "", "", 0, "Dup", "budapest"); err == nil {
		t.Fatal("expected duplicate RegisterPart to fail")
	}

	// Invalid type must fail
	if _, err := sc.RegisterPart(ctx, "WHEEL", "W-001", 0, "", 0, "", "", 0, "Bad type", "budapest"); err == nil {
		t.Fatal("expected invalid part type to fail")
	}

	// GetPart from another org must still succeed (shared ledger visibility)
	ctx.setOrg(contract.OrgGyorMSP)
	fetched, err := sc.GetPart(ctx, "ENG", "ENG-001")
	if err != nil {
		t.Fatalf("GetPart failed: %v", err)
	}
	if fetched.ElementID != "ENG-001" || fetched.OwnerOrg != contract.OrgBudapestMSP {
		t.Fatalf("unexpected fetched part: %+v", fetched)
	}
}

func TestListPartsFilterByType(t *testing.T) {
	sc := &contract.SmartContract{}
	ctx := newFakeContext(contract.OrgBudapestMSP)

	// Empty ledger returns empty non-nil slice
	empty, err := sc.ListParts(ctx, "")
	if err != nil {
		t.Fatalf("ListParts empty failed: %v", err)
	}
	if empty == nil || len(empty) != 0 {
		t.Fatalf("expected non-nil empty slice, got %#v", empty)
	}

	if _, err := sc.RegisterPart(ctx, "ENG", "ENG-001", 10000, "Petrol", 0, "", "", 0, "Reg", "budapest"); err != nil {
		t.Fatal(err)
	}
	ctx.nextTx()
	if _, err := sc.RegisterPart(ctx, "ENG", "ENG-002", 20000, "Hybrid", 0, "", "", 0, "Reg", "budapest"); err != nil {
		t.Fatal(err)
	}
	ctx.nextTx()
	if _, err := sc.RegisterPart(ctx, "BRK", "BRK-001", 0, "", 0, "", "Disc", 10, "Reg", "budapest"); err != nil {
		t.Fatal(err)
	}

	all, err := sc.ListParts(ctx, "")
	if err != nil || len(all) != 3 {
		t.Fatalf("expected 3 parts, got %d (err=%v)", len(all), err)
	}

	engines, err := sc.ListParts(ctx, "ENG")
	if err != nil || len(engines) != 2 {
		t.Fatalf("expected 2 ENG parts, got %d (err=%v)", len(engines), err)
	}

	if _, err := sc.ListParts(ctx, "INVALID"); err == nil {
		t.Fatal("expected error for invalid type filter")
	}
}

func TestRepairAndTransferLifecycleWithOwnershipEnforcement(t *testing.T) {
	sc := &contract.SmartContract{}
	ctx := newFakeContext(contract.OrgBudapestMSP)

	// 1. Budapest registers ENG-001
	if _, err := sc.RegisterPart(ctx, "ENG", "ENG-001", 100000, "Diesel", 0, "", "", 0, "Registered in Budapest", "budapest"); err != nil {
		t.Fatalf("RegisterPart failed: %v", err)
	}

	// 2. Gyor tries to repair ENG-001 while Budapest holds it -> MUST FAIL
	ctx.setOrg(contract.OrgGyorMSP)
	if _, err := sc.RecordRepair(ctx, "ENG", "ENG-001", "Unauthorized repair", "gyor"); err == nil {
		t.Fatal("expected RecordRepair by non-owner org to fail")
	} else if !strings.Contains(strings.ToLower(err.Error()), "owner") {
		t.Fatalf("expected ownership error, got: %v", err)
	}

	// 3. Gyor tries to steal/transfer ENG-001 while Budapest holds it -> MUST FAIL
	if _, err := sc.TransferPart(ctx, "ENG", "ENG-001", contract.OrgGyorMSP, "Steal", "gyor"); err == nil {
		t.Fatal("expected TransferPart by non-owner org to fail")
	}

	// 4. Budapest logs repair #1
	ctx.setOrg(contract.OrgBudapestMSP)
	repaired, err := sc.RecordRepair(ctx, "ENG", "ENG-001", "Timing belt replacement", "budapest")
	if err != nil {
		t.Fatalf("RecordRepair by owner failed: %v", err)
	}
	if repaired.LastEvent.Action != contract.ActionRepair || repaired.LastEvent.Description != "Timing belt replacement" {
		t.Fatalf("unexpected repaired part: %+v", repaired)
	}

	// 5. Budapest cannot transfer to itself or malformed org MSP
	ctx.nextTx()
	if _, err := sc.TransferPart(ctx, "ENG", "ENG-001", contract.OrgBudapestMSP, "Self", "budapest"); err == nil {
		t.Fatal("expected self-transfer to fail")
	}
	if _, err := sc.TransferPart(ctx, "ENG", "ENG-001", "invalid_org", "Bad target", "budapest"); err == nil {
		t.Fatal("expected malformed target org MSP to fail")
	}

	// 6. Budapest transfers ENG-001 -> Gyor
	transferred, err := sc.TransferPart(ctx, "ENG", "ENG-001", contract.OrgGyorMSP, "Shipped to Gyor depot", "budapest")
	if err != nil {
		t.Fatalf("TransferPart BP->Gyor failed: %v", err)
	}
	if transferred.OwnerOrg != contract.OrgGyorMSP || transferred.LastEvent.Action != contract.ActionTransferred {
		t.Fatalf("unexpected transferred part: %+v", transferred)
	}

	// 7. Budapest can no longer repair ENG-001
	ctx.nextTx()
	if _, err := sc.RecordRepair(ctx, "ENG", "ENG-001", "Late repair", "budapest"); err == nil {
		t.Fatal("expected Budapest repair after transfer to fail")
	}

	// 8. Gyor logs repair #2
	ctx.setOrg(contract.OrgGyorMSP)
	repairedByGyor, err := sc.RecordRepair(ctx, "ENG", "ENG-001", "Injector overhaul in Gyor", "gyor")
	if err != nil {
		t.Fatalf("RecordRepair by Gyor failed: %v", err)
	}
	if repairedByGyor.LastEvent.Description != "Injector overhaul in Gyor" || repairedByGyor.LastEvent.OrgMSP != contract.OrgGyorMSP {
		t.Fatalf("unexpected Gyor repair: %+v", repairedByGyor)
	}

	// 9. Gyor transfers ENG-001 back -> Budapest
	ctx.nextTx()
	back, err := sc.TransferPart(ctx, "ENG", "ENG-001", contract.OrgBudapestMSP, "Returned to Budapest", "gyor")
	if err != nil {
		t.Fatalf("TransferPart Gyor->BP failed: %v", err)
	}
	if back.OwnerOrg != contract.OrgBudapestMSP {
		t.Fatalf("expected OwnerOrg=%s, got %s", contract.OrgBudapestMSP, back.OwnerOrg)
	}

	// 10. Full immutable history must have all 5 transactions in order
	history, err := sc.GetPartHistory(ctx, "ENG", "ENG-001")
	if err != nil {
		t.Fatalf("GetPartHistory failed: %v", err)
	}
	if len(history) != 5 {
		t.Fatalf("expected 5 history entries, got %d", len(history))
	}
	wantActions := []string{
		contract.ActionRegistered,
		contract.ActionRepair,
		contract.ActionTransferred,
		contract.ActionRepair,
		contract.ActionTransferred,
	}
	for i, want := range wantActions {
		if history[i].Record.LastEvent.Action != want {
			t.Errorf("history[%d] action=%s, want %s", i, history[i].Record.LastEvent.Action, want)
		}
		if history[i].TxID == "" || history[i].Timestamp == "" {
			t.Errorf("history[%d] missing txId or timestamp: %+v", i, history[i])
		}
	}
}

func TestBrakeRepairAndJSONOmitEmpty(t *testing.T) {
	sc := &contract.SmartContract{}
	ctx := newFakeContext(contract.OrgGyorMSP)

	brk, err := sc.RegisterPart(ctx, "BRK", "BRK-042", 99999, "Diesel", 6, "Manual", "Disc", 11, "New brake kit", "gyor")
	if err != nil {
		t.Fatalf("RegisterPart BRK failed: %v", err)
	}
	// Unused ENG/TRN fields must be cleared and omitted in JSON
	raw, err := json.Marshal(brk)
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	for _, forbidden := range []string{"mileageKm", "fuelType", "gearCount", "transmissionType"} {
		if strings.Contains(s, forbidden) {
			t.Fatalf("expected %s to be omitted for BRK, got JSON: %s", forbidden, s)
		}
	}

	ctx.nextTx()
	updated, err := sc.RecordRepair(ctx, "BRK", "BRK-042", "Replaced brake pads", "gyor")
	if err != nil {
		t.Fatalf("RecordRepair BRK failed: %v", err)
	}
	if updated.LastEvent.Description != "Replaced brake pads" || updated.PadThicknessMM != 11 {
		t.Fatalf("unexpected updated BRK: %+v", updated)
	}
}

func TestContractAPISchemaMarksTypeSpecificFieldsOptional(t *testing.T) {
	cc, err := contractapi.NewChaincode(&contract.SmartContract{})
	if err != nil {
		t.Fatalf("contractapi.NewChaincode failed: %v", err)
	}
	stub := newFakeStub()
	stub.fn = "org.hyperledger.fabric:GetMetadata"
	resp := cc.Invoke(stub)
	if resp.Status != 200 {
		t.Fatalf("GetMetadata failed (status=%d): %s", resp.Status, resp.Message)
	}
	metaJSON := resp.Payload
	var meta struct {
		Components struct {
			Schemas map[string]struct {
				Required []string `json:"required"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal([]byte(metaJSON), &meta); err != nil {
		t.Fatalf("unmarshal metadata: %v", err)
	}
	autoPartSchema, ok := meta.Components.Schemas["AutoPart"]
	if !ok {
		t.Fatalf("AutoPart schema missing from metadata: %s", metaJSON)
	}
	optionalFields := map[string]bool{
		"mileageKm": true, "fuelType": true,
		"gearCount": true, "transmissionType": true,
		"brakeType": true, "padThicknessMm": true,
	}
	for _, req := range autoPartSchema.Required {
		if optionalFields[req] {
			t.Fatalf("type-specific field %q must be optional in ContractAPI schema, got required=%v", req, autoPartSchema.Required)
		}
	}
}

func TestFutureOrgCanJoinAndReceiveTransfer(t *testing.T) {
	sc := &contract.SmartContract{}
	ctx := newFakeContext(contract.OrgBudapestMSP)

	if _, err := sc.RegisterPart(ctx, "TRN", "TRN-900", 0, "", 8, "Automatic", "", 0, "Gearbox", "budapest"); err != nil {
		t.Fatalf("RegisterPart failed: %v", err)
	}
	ctx.nextTx()
	moved, err := sc.TransferPart(ctx, "TRN", "TRN-900", "TelephelyDebrecenMSP", "Shipped to new org", "budapest")
	if err != nil {
		t.Fatalf("TransferPart to future org failed: %v", err)
	}
	if moved.OwnerOrg != "TelephelyDebrecenMSP" {
		t.Fatalf("expected OwnerOrg=TelephelyDebrecenMSP, got %s", moved.OwnerOrg)
	}
}


