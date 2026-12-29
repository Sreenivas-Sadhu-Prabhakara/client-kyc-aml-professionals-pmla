package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/client-kyc-aml-professionals-pmla/internal/kyc"
)

func tempStore(t *testing.T) *Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data.json")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func onboarding() kyc.Draft {
	return kyc.Draft{ClientID: "C-1", ClientName: "Acme Trading LLP", ClientType: "entity",
		Activities: []string{"managing-accounts"}, TransactionDate: "2026-04-01"}
}

func TestStoreAppendPersists(t *testing.T) {
	s := tempStore(t)
	if _, err := s.Append(onboarding()); err != nil {
		t.Fatal(err)
	}
	// Reopen from disk and confirm the record survived and the chain verifies.
	s2, err := OpenStore(s.Path())
	if err != nil {
		t.Fatal(err)
	}
	s2.Read(func(r *kyc.Register) {
		if len(r.Entries) != 1 {
			t.Fatalf("want 1 record after reopen, got %d", len(r.Entries))
		}
		if v := r.Verify(); !v.OK {
			t.Fatalf("chain broke across a save/reload: %+v", v)
		}
		if r.Entries[0].RecordedAt == "" {
			t.Fatal("the recorded-at timestamp must be set by the store")
		}
	})
}

// Trap 23: a damaged (empty) data file must be refused, not opened as an empty
// register that silently hides the loss of every KYC record.
func TestEmptyFileRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	if err := os.WriteFile(path, []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("an empty data file must be refused, not opened as a new register")
	}
}

func TestStoreSettingsValidated(t *testing.T) {
	s := tempStore(t)
	bad := kyc.Settings{BOThresholdBps: 1000, TxnRetentionYears: 0, IdentityRetentionYears: 5}
	if err := s.SaveSettings(bad); err == nil {
		t.Fatal("a zero retention period must be refused")
	}
}
