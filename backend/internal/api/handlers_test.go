package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"gklb_intm126/backend/internal/api"
	"gklb_intm126/backend/internal/auth"
	"gklb_intm126/backend/internal/db"
	"gklb_intm126/backend/internal/fabric"
)

type fakePartService struct {
	orgMSP  string
	parts   map[string]*fabric.AutoPart
	history map[string][]*fabric.HistoryRecord
}

func newFakePartService(orgMSP string) *fakePartService {
	return &fakePartService{
		orgMSP:  orgMSP,
		parts:   make(map[string]*fabric.AutoPart),
		history: make(map[string][]*fabric.HistoryRecord),
	}
}

func (f *fakePartService) key(t, id string) string { return t + "/" + id }

func (f *fakePartService) RegisterPart(_ context.Context, in fabric.RegisterPartInput) (*fabric.AutoPart, error) {
	if in.TypeID != "ENG" && in.TypeID != "TRN" && in.TypeID != "BRK" {
		return nil, errors.New("invalid input: unsupported part type")
	}
	k := f.key(in.TypeID, in.ElementID)
	if _, exists := f.parts[k]; exists {
		return nil, errors.New("already exists: part already registered")
	}
	p := &fabric.AutoPart{
		TypeID:           in.TypeID,
		ElementID:        in.ElementID,
		OwnerOrg:         f.orgMSP,
		MileageKm:        in.MileageKm,
		FuelType:         in.FuelType,
		GearCount:        in.GearCount,
		TransmissionType: in.TransmissionType,
		BrakeType:        in.BrakeType,
		PadThicknessMM:   in.PadThicknessMM,
		LastEvent: fabric.RepairEvent{
			Action:      "REGISTERED",
			Description: in.Description,
			PerformedBy: in.PerformedBy,
			OrgMSP:      f.orgMSP,
		},
		UpdatedAt: "2026-11-25T12:00:00Z",
	}
	cp := *p
	f.parts[k] = &cp
	f.history[k] = append(f.history[k], &fabric.HistoryRecord{TxID: "tx-1", Timestamp: p.UpdatedAt, Record: &cp})
	return p, nil
}

func (f *fakePartService) RecordRepair(_ context.Context, in fabric.RecordRepairInput) (*fabric.AutoPart, error) {
	k := f.key(in.TypeID, in.ElementID)
	p, ok := f.parts[k]
	if !ok {
		return nil, errors.New("not found: part does not exist")
	}
	if p.OwnerOrg != f.orgMSP {
		return nil, errors.New("permission denied: caller is not current owner")
	}
	p.LastEvent = fabric.RepairEvent{
		Action:      "REPAIR",
		Description: in.Description,
		PerformedBy: in.PerformedBy,
		OrgMSP:      f.orgMSP,
	}
	cp := *p
	f.history[k] = append(f.history[k], &fabric.HistoryRecord{TxID: "tx-2", Timestamp: p.UpdatedAt, Record: &cp})
	return &cp, nil
}

func (f *fakePartService) TransferPart(_ context.Context, in fabric.TransferPartInput) (*fabric.AutoPart, error) {
	k := f.key(in.TypeID, in.ElementID)
	p, ok := f.parts[k]
	if !ok {
		return nil, errors.New("not found: part does not exist")
	}
	if p.OwnerOrg != f.orgMSP {
		return nil, errors.New("permission denied: caller is not current owner")
	}
	p.OwnerOrg = in.TargetOrgMSP
	p.LastEvent = fabric.RepairEvent{
		Action:      "TRANSFERRED",
		Description: in.Description,
		PerformedBy: in.PerformedBy,
		OrgMSP:      f.orgMSP,
	}
	cp := *p
	f.history[k] = append(f.history[k], &fabric.HistoryRecord{TxID: "tx-3", Timestamp: p.UpdatedAt, Record: &cp})
	return &cp, nil
}

func (f *fakePartService) GetPart(_ context.Context, typeID, elementID string) (*fabric.AutoPart, error) {
	p, ok := f.parts[f.key(typeID, elementID)]
	if !ok {
		return nil, errors.New("not found: part does not exist")
	}
	cp := *p
	return &cp, nil
}

func (f *fakePartService) ListParts(_ context.Context, typeID string) ([]*fabric.AutoPart, error) {
	out := make([]*fabric.AutoPart, 0)
	for _, p := range f.parts {
		if typeID == "" || p.TypeID == typeID {
			cp := *p
			out = append(out, &cp)
		}
	}
	return out, nil
}

func (f *fakePartService) GetPartHistory(_ context.Context, typeID, elementID string) ([]*fabric.HistoryRecord, error) {
	h, ok := f.history[f.key(typeID, elementID)]
	if !ok {
		return nil, errors.New("not found: part does not exist")
	}
	return h, nil
}

func doJSON(t *testing.T, ts *httptest.Server, method, path, token string, body any) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, ts.URL+path, &buf)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestOrgAPIUsersAndPartsFlow(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "bp.db"))
	if err != nil {
		t.Fatalf("db.Open failed: %v", err)
	}
	defer store.Close()

	authMgr := auth.NewManager("bp-test-secret", "TelephelyBudapestMSP", time.Hour)
	partsSvc := newFakePartService("TelephelyBudapestMSP")
	srv := api.NewServer(api.ServerInfo{
		OrgName:       "TelephelyBudapest",
		OrgMSP:        "TelephelyBudapestMSP",
		PeerOrgMSP:    "TelephelyGyorMSP",
		ChannelName:   "autopartchannel",
		ChaincodeName: "autoparts",
	}, store, authMgr, partsSvc, "")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Info on empty DB reports hasUsers=false
	resp := doJSON(t, ts, http.MethodGet, "/api/info", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/info status=%d, want 200", resp.StatusCode)
	}
	var infoRes struct {
		OrgMSP   string `json:"orgMsp"`
		HasUsers bool   `json:"hasUsers"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&infoRes)
	resp.Body.Close()
	if infoRes.HasUsers {
		t.Fatal("expected hasUsers=false on fresh empty DB")
	}

	// 2. Unauthenticated access blocked
	resp = doJSON(t, ts, http.MethodGet, "/api/parts", "", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /api/parts unauth status=%d, want 401", resp.StatusCode)
	}
	resp.Body.Close()

	// 3. Initial bootstrap: create FIRST user via POST /api/auth/register (201)
	resp = doJSON(t, ts, http.MethodPost, "/api/auth/register", "", map[string]string{
		"username": "budapest", "password": "pass1234",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("initial POST /api/auth/register status=%d, want 201", resp.StatusCode)
	}
	var loginRes struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&loginRes)
	resp.Body.Close()
	if loginRes.Token == "" {
		t.Fatal("expected JWT token from initial registration")
	}

	// 3b. Info now reports hasUsers=true and public /api/auth/register is locked (403)
	resp = doJSON(t, ts, http.MethodGet, "/api/info", "", nil)
	_ = json.NewDecoder(resp.Body).Decode(&infoRes)
	resp.Body.Close()
	if !infoRes.HasUsers {
		t.Fatal("expected hasUsers=true after first user created")
	}

	resp = doJSON(t, ts, http.MethodPost, "/api/auth/register", "", map[string]string{
		"username": "stranger", "password": "pass1234",
	})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("second public POST /api/auth/register status=%d, want 403", resp.StatusCode)
	}
	resp.Body.Close()

	// 3c. Regular login works for existing user
	resp = doJSON(t, ts, http.MethodPost, "/api/auth/login", "", map[string]string{
		"username": "budapest", "password": "pass1234",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/auth/login status=%d, want 200", resp.StatusCode)
	}
	resp.Body.Close()

	// 4. Add a new local user via POST /api/users, log in as them, then delete them -> JWT immediately revoked
	resp = doJSON(t, ts, http.MethodPost, "/api/users", loginRes.Token, map[string]string{
		"username": "janos", "password": "secret123",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/users status=%d, want 201", resp.StatusCode)
	}
	resp.Body.Close()

	// Self-delete MUST be blocked
	resp = doJSON(t, ts, http.MethodDelete, "/api/users/budapest", loginRes.Token, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("self DELETE /api/users/budapest status=%d, want 400", resp.StatusCode)
	}
	resp.Body.Close()

	// Login as janos
	resp = doJSON(t, ts, http.MethodPost, "/api/auth/login", "", map[string]string{
		"username": "janos", "password": "secret123",
	})
	var janosLogin struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&janosLogin)
	resp.Body.Close()

	// Delete janos using budapest account
	resp = doJSON(t, ts, http.MethodDelete, "/api/users/janos", loginRes.Token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE /api/users/janos status=%d, want 200", resp.StatusCode)
	}
	resp.Body.Close()

	// janos's existing JWT must NOW fail with 401
	resp = doJSON(t, ts, http.MethodGet, "/api/parts", janosLogin.Token, nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("deleted user JWT status=%d, want 401", resp.StatusCode)
	}
	resp.Body.Close()

	// 5. Register part, record repair, transfer, and check history
	resp = doJSON(t, ts, http.MethodPost, "/api/parts", loginRes.Token, map[string]any{
		"typeId": "ENG", "elementId": "ENG-001", "mileageKm": 50000, "fuelType": "Petrol", "description": "New engine",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/parts status=%d, want 201", resp.StatusCode)
	}
	var created fabric.AutoPart
	_ = json.NewDecoder(resp.Body).Decode(&created)
	resp.Body.Close()
	if created.LastEvent.PerformedBy != "budapest" {
		t.Fatalf("expected performedBy=budapest from JWT, got %q", created.LastEvent.PerformedBy)
	}

	resp = doJSON(t, ts, http.MethodPost, "/api/parts/ENG/ENG-001/repairs", loginRes.Token, map[string]any{
		"description": "Oil pump replaced",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST repair status=%d, want 200", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doJSON(t, ts, http.MethodPost, "/api/parts/ENG/ENG-001/transfer", loginRes.Token, map[string]any{
		"targetOrgMsp": "TelephelyGyorMSP", "description": "Sent to Gyor",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST transfer status=%d, want 200", resp.StatusCode)
	}
	resp.Body.Close()

	// Now Budapest no longer owns ENG-001 -> repair must return 403 Forbidden
	resp = doJSON(t, ts, http.MethodPost, "/api/parts/ENG/ENG-001/repairs", loginRes.Token, map[string]any{
		"description": "Should be forbidden",
	})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("repair after transfer status=%d, want 403", resp.StatusCode)
	}
	resp.Body.Close()

	// History returns all 3 events
	resp = doJSON(t, ts, http.MethodGet, "/api/parts/ENG/ENG-001/history", loginRes.Token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET history status=%d, want 200", resp.StatusCode)
	}
	var hist []fabric.HistoryRecord
	_ = json.NewDecoder(resp.Body).Decode(&hist)
	resp.Body.Close()
	if len(hist) != 3 {
		t.Fatalf("expected 3 history records, got %d", len(hist))
	}
}
