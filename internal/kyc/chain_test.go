package kyc

import (
	"encoding/json"
	"testing"
)

func chainOfThree(t *testing.T) *Register {
	t.Helper()
	r := New()
	appendDraft(t, r, onboarding("C-1", "Acme"))
	appendDraft(t, r, onboarding("C-2", "Beta"))
	appendDraft(t, r, onboarding("C-3", "Gamma"))
	return r
}

func TestChainVerifiesWhenIntact(t *testing.T) {
	r := chainOfThree(t)
	if v := r.Verify(); !v.OK || v.Count != 3 {
		t.Fatalf("an intact chain did not verify: %+v", v)
	}
}

// A quiet change to a past record — the kind a tamper-evident log exists to
// catch — must be reported, naming where it broke. This mutates the SERIALISED
// entry, as a hand-edit of the data file would.
func TestChainCatchesATamperedRecord(t *testing.T) {
	r := chainOfThree(t)
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var onDisk Register
	if err := json.Unmarshal(raw, &onDisk); err != nil {
		t.Fatal(err)
	}
	onDisk.Entries[1].ClientName = "Someone Else"
	v := VerifyChain(onDisk.Entries)
	if v.OK {
		t.Fatal("a changed client name verified as intact")
	}
	if v.BrokenAt != 2 {
		t.Fatalf("broke at record #%d, want #2", v.BrokenAt)
	}
}

func TestChainCatchesARemovedRecord(t *testing.T) {
	r := chainOfThree(t)
	trimmed := []Entry{r.Entries[0], r.Entries[2]}
	v := VerifyChain(trimmed)
	if v.OK {
		t.Fatal("a chain with a record cut out verified as intact")
	}
	if v.BrokenAt != r.Entries[2].Seq {
		t.Fatalf("broke at #%d, want #%d", v.BrokenAt, r.Entries[2].Seq)
	}
}

// The version tag is part of the sealed content, so the same fields sealed under
// a different version produce a different hash — this is what lets a later
// version add a field without making every v1 record verify as broken.
func TestVersionTagIsPartOfTheSeal(t *testing.T) {
	e := Entry{Seq: 1, ClientID: "C-1", ClientName: "Acme", ClientType: "entity", Version: EntryVersion}
	v1 := hashOf("", e)
	e.Version = "kyc-entry-v2-hypothetical"
	v2 := hashOf("", e)
	if v1 == v2 {
		t.Fatal("the version tag is not part of the hash")
	}
}
