package db_test

import (
	"errors"
	"path/filepath"
	"testing"

	"gklb_intm126/backend/internal/db"
)

func TestSQLiteUserLifecycleAndOrgIsolation(t *testing.T) {
	dir := t.TempDir()
	bpStore, err := db.Open(filepath.Join(dir, "budapest_users.db"))
	if err != nil {
		t.Fatalf("Open Budapest DB failed: %v", err)
	}
	defer bpStore.Close()

	gyorStore, err := db.Open(filepath.Join(dir, "gyor_users.db"))
	if err != nil {
		t.Fatalf("Open Gyor DB failed: %v", err)
	}
	defer gyorStore.Close()

	// Fresh DB must start completely empty (no dummy users)
	has, err := bpStore.HasUsers()
	if err != nil || has {
		t.Fatalf("expected fresh DB HasUsers=false, got has=%v err=%v", has, err)
	}

	// CreateFirstUser succeeds when DB is empty
	first, err := bpStore.CreateFirstUser("budapest", "pass1234")
	if err != nil {
		t.Fatalf("CreateFirstUser failed: %v", err)
	}
	if first.Username != "budapest" || first.CreatedAt == "" {
		t.Fatalf("unexpected first user: %+v", first)
	}
	has, err = bpStore.HasUsers()
	if err != nil || !has {
		t.Fatalf("expected HasUsers=true after first user, got has=%v err=%v", has, err)
	}

	// Second CreateFirstUser MUST be rejected (locks initial setup)
	if _, err := bpStore.CreateFirstUser("intruder", "pass1234"); !errors.Is(err, db.ErrOrgAlreadyInitialized) {
		t.Fatalf("expected ErrOrgAlreadyInitialized, got %v", err)
	}

	// Add user in Budapest -> must NOT exist in Gyor
	u, err := bpStore.CreateUser("janos", "secret123")
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}
	if u.Username != "janos" || u.CreatedAt == "" {
		t.Fatalf("unexpected user: %+v", u)
	}
	if exists, err := gyorStore.UserExists("janos"); err != nil || exists {
		t.Fatalf("expected janos isolated from Gyor DB, exists=%v err=%v", exists, err)
	}

	// Duplicate username in same org fails
	if _, err := bpStore.CreateUser("janos", "otherpass"); !errors.Is(err, db.ErrUserExists) {
		t.Fatalf("expected ErrUserExists, got %v", err)
	}

	// Authenticate valid and invalid password
	if _, err := bpStore.Authenticate("janos", "secret123"); err != nil {
		t.Fatalf("Authenticate valid failed: %v", err)
	}
	if _, err := bpStore.Authenticate("janos", "wrongpass"); !errors.Is(err, db.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}

	// List users in Budapest
	users, err := bpStore.ListUsers()
	if err != nil || len(users) != 2 {
		t.Fatalf("expected 2 Budapest users, got %d (err=%v)", len(users), err)
	}

	// Delete user -> disappears and can no longer authenticate
	if err := bpStore.DeleteUser("janos"); err != nil {
		t.Fatalf("DeleteUser failed: %v", err)
	}
	if exists, err := bpStore.UserExists("janos"); err != nil || exists {
		t.Fatalf("expected janos deleted, exists=%v err=%v", exists, err)
	}
	if err := bpStore.DeleteUser("janos"); !errors.Is(err, db.ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound on second delete, got %v", err)
	}
}
