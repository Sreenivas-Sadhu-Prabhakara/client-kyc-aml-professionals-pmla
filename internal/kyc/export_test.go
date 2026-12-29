package kyc

import (
	"strings"
	"testing"
)

// Trap 2: the export must never imply its layout is a prescribed form, and must
// mark itself DRAFT until the figures are confirmed.
func TestRegisterCSVBannerAndDraft(t *testing.T) {
	r := New()
	appendDraft(t, r, onboarding("C-1", "Acme"))
	var b strings.Builder
	if err := WriteRegisterCSV(&b, r, MustParseDate("2027-01-01"), r.Draft()); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	if !strings.Contains(out, "OWN WORKING LAYOUT") {
		t.Fatal("the export must say the layout is the tool's own, not a prescribed form")
	}
	if !strings.Contains(out, "DRAFT") {
		t.Fatal("an unconfirmed register must export as DRAFT")
	}
	if !strings.Contains(out, "client_ref") {
		t.Fatal("the header row must be present")
	}
}

func TestWatchlistCSVRoundTrip(t *testing.T) {
	in := "name,category,source\nRavi Kumar,PEP,my list\n#a comment,,\n,skipme,\nAsha Rao,sanctions,\n"
	list, warnings, err := ReadWatchlistCSV(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("want 2 names (header, comment and blank skipped), got %d: %+v", len(list), list)
	}
	if list[0].Name != "Ravi Kumar" || list[0].Category != "PEP" {
		t.Fatalf("first row wrong: %+v", list[0])
	}
	if len(warnings) == 0 {
		t.Fatal("the blank-name row must produce a warning, not a silent drop")
	}
}
