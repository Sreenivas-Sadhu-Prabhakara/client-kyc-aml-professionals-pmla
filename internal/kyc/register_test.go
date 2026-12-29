package kyc

import "testing"

// appendDraft mimics what the store does under a lock: prepare the entry against
// the current tip and append it. Tests use it to build a register.
func appendDraft(t *testing.T, r *Register, d Draft) Entry {
	t.Helper()
	e, err := r.Prepare(d, r.NextSeq(), r.Tip(), "2026-12-29T10:00:00Z")
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	r.Entries = append(r.Entries, e)
	return e
}

func onboarding(id, name string) Draft {
	return Draft{ClientID: id, ClientName: name, ClientType: "entity",
		Activities: []string{"managing-accounts"}, TransactionDate: "2026-04-01"}
}

// A second live record for one client reference must be refused — otherwise one
// client reads as two and a clash check would say "no duplicate".
func TestSecondLiveRecordRefused(t *testing.T) {
	r := New()
	appendDraft(t, r, onboarding("C-1", "Acme Trading LLP"))
	_, err := r.Prepare(onboarding("C-1", "Acme Trading LLP"), r.NextSeq(), r.Tip(), "x")
	if err == nil {
		t.Fatal("a second original record for the same client reference must be refused")
	}
}

// Misleading-way #5: a correction must supersede, never mutate; the original
// stays on the log and the corrected record becomes current.
func TestCorrectionSupersedes(t *testing.T) {
	r := New()
	orig := appendDraft(t, r, onboarding("C-1", "Acme Trading LLP"))
	appendDraft(t, r, Draft{ClientID: "C-1", ClientName: "Acme Trading LLP", ClientType: "entity",
		Activities: []string{"managing-accounts"}, TransactionDate: "2026-04-01",
		Supersedes: orig.Seq, Reason: "corrected the transaction date"})
	if len(r.Entries) != 2 {
		t.Fatalf("both records must remain on the log, got %d", len(r.Entries))
	}
	eff := r.EffectiveEntries()
	if len(eff) != 1 || eff[0].Seq != 2 {
		t.Fatalf("the correction must be the only live record, got %+v", eff)
	}
	// correcting an already-corrected record is refused
	if _, err := r.Prepare(Draft{ClientID: "C-1", ClientName: "x", ClientType: "entity", Supersedes: orig.Seq, Reason: "again"}, r.NextSeq(), r.Tip(), "x"); err == nil {
		t.Fatal("correcting an already-superseded record must be refused")
	}
}

// Misleading-way #5 / trap 16: a correction recorded out of order must give the
// same live set as one recorded in order, because supersession is by reference,
// not by position.
func TestReplayOrderIndependent(t *testing.T) {
	r := New()
	a := appendDraft(t, r, onboarding("C-1", "Acme"))
	appendDraft(t, r, onboarding("C-2", "Beta"))
	appendDraft(t, r, Draft{ClientID: "C-1", ClientName: "Acme Ltd", ClientType: "entity",
		Activities: []string{"managing-accounts"}, TransactionDate: "2026-04-01",
		Supersedes: a.Seq, Reason: "name fixed"})

	live := map[string]bool{}
	for _, e := range r.EffectiveEntries() {
		live[e.ClientName] = true
	}
	// Shuffle the stored order and recompute: the live set must not change.
	r.Entries[0], r.Entries[2] = r.Entries[2], r.Entries[0]
	live2 := map[string]bool{}
	for _, e := range r.EffectiveEntries() {
		live2[e.ClientName] = true
	}
	if len(live) != len(live2) || !live["Acme Ltd"] || !live2["Acme Ltd"] || live["Acme"] || live2["Acme"] {
		t.Fatalf("live set changed with stored order: %v vs %v", live, live2)
	}
}

// Misleading-way #4 / trap 15: changing the threshold in settings after a record
// is written must NOT re-decide who was a beneficial owner of that past record.
func TestSnapshotSurvivesSettingsChange(t *testing.T) {
	r := New() // threshold 10%
	e := appendDraft(t, r, Draft{ClientID: "C-1", ClientName: "Acme", ClientType: "entity",
		Activities: []string{"managing-accounts"}, TransactionDate: "2026-04-01",
		Owners: []OwnerInput{{Name: "P", Ownership: "15"}, {Name: "Q", Ownership: "85"}}})
	before := r.Current(e, Today()).Owners
	if len(before.Beneficial) != 2 { // 15% and 85% both over 10%
		t.Fatalf("at a 10%% threshold both holders are beneficial owners, got %+v", before.Beneficial)
	}
	// Operator raises the threshold to 20%.
	r.Settings.BOThresholdBps = 2000
	after := r.Current(e, Today()).Owners
	if after.ThresholdBps != 1000 {
		t.Fatalf("the past record must still be judged at its snapshotted 10%% threshold, got %d bps", after.ThresholdBps)
	}
	if len(after.Beneficial) != 2 {
		t.Fatalf("raising the current threshold must not re-decide a past record, got %+v", after.Beneficial)
	}
}

// Misleading-way #4 / trap 3: an unconfirmed register is DRAFT.
func TestDraftUntilConfirmed(t *testing.T) {
	r := New()
	if !r.Draft() {
		t.Fatal("a new register with unconfirmed figures must be DRAFT")
	}
	r.Settings.Confirmed = true
	if r.Draft() {
		t.Fatal("once the figures are confirmed the register is no longer DRAFT")
	}
}

func TestIndividualClientTakesNoOwners(t *testing.T) {
	r := New()
	_, err := r.Prepare(Draft{ClientID: "C-1", ClientName: "Jane", ClientType: "individual",
		Owners: []OwnerInput{{Name: "x", Ownership: "50"}}}, r.NextSeq(), r.Tip(), "x")
	if err == nil {
		t.Fatal("an individual client must not carry a beneficial-owner list")
	}
}

// A client whose name is on the operator's watchlist must carry a "matched"
// screen state through the derived record view the records board renders from —
// so the board can show the hit, never hide it. Guards the data contract behind
// the fix where a matched client was the one card that showed no screening line.
func TestCurrentSurfacesWatchlistMatch(t *testing.T) {
	r := New()
	r.Watchlist = []WatchEntry{{Name: "Acme Trading Pvt Ltd", Category: "sanctions"}}
	e := appendDraft(t, r, onboarding("C-1", "Acme Trading Pvt Ltd"))
	cr := r.Current(e, Today())
	if cr.Screen.State != "matched" {
		t.Fatalf("a watchlisted client must surface state matched in the record view, got %q", cr.Screen.State)
	}
	if len(cr.Screen.Matches) == 0 {
		t.Fatal("a matched client's record view must carry the matches for the board to show")
	}
}
