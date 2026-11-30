package auth_test

import (
	"testing"
	"time"

	"gklb_intm126/backend/internal/auth"
)

func TestJWTIssueVerifyAndCrossOrgRejection(t *testing.T) {
	bpAuth := auth.NewManager("budapest-secret-key", "TelephelyBudapestMSP", time.Hour)
	gyorAuth := auth.NewManager("gyor-secret-key", "TelephelyGyorMSP", time.Hour)

	tok, err := bpAuth.IssueToken("budapest")
	if err != nil {
		t.Fatalf("IssueToken failed: %v", err)
	}

	claims, err := bpAuth.VerifyToken(tok)
	if err != nil {
		t.Fatalf("VerifyToken failed: %v", err)
	}
	if claims.Subject != "budapest" || claims.OrgMSP != "TelephelyBudapestMSP" {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	// Token signed by Budapest MUST be rejected by Gyor
	if _, err := gyorAuth.VerifyToken(tok); err == nil {
		t.Fatal("expected Gyor manager to reject Budapest JWT")
	}

	// Expired token must be rejected
	expiredMgr := auth.NewManager("budapest-secret-key", "TelephelyBudapestMSP", -time.Minute)
	expiredTok, err := expiredMgr.IssueToken("budapest")
	if err != nil {
		t.Fatalf("IssueToken expired failed: %v", err)
	}
	if _, err := bpAuth.VerifyToken(expiredTok); err == nil {
		t.Fatal("expected expired JWT to be rejected")
	}
}
