package kyc

import "testing"

// Misleading-way #2: a PEP/sanctions "no match" read as a clearance. An empty
// list is not a clearance, a miss against a loaded list is not a clearance, and
// a real match surfaces.
func TestScreenEmptyListIsNotAClearance(t *testing.T) {
	r := Screen("Jane Doe", nil)
	if r.State != "noList" {
		t.Fatalf("screening against no list must report noList, got %q", r.State)
	}
	if len(r.Matches) != 0 {
		t.Fatal("there can be no matches against an empty list")
	}
}

func TestScreenNoMatchIsNotAClearance(t *testing.T) {
	list := []WatchEntry{{Name: "Someone Else", Category: "PEP"}}
	r := Screen("Jane Doe", list)
	if r.State != "noMatch" {
		t.Fatalf("a miss must report noMatch, got %q", r.State)
	}
	if r.State == "clear" || r.Headline == "" {
		t.Fatal("a miss must carry a headline that it is not a clearance")
	}
}

func TestScreenExactAndLookAlikeMatch(t *testing.T) {
	list := []WatchEntry{
		{Name: "Ravi Kumar", Category: "PEP"},
		{Name: "Ravi Kumaar", Category: "sanctions"}, // near miss
	}
	r := Screen("ravi kumar", list) // case/space-insensitive
	if r.State != "matched" {
		t.Fatalf("a matching name must report matched, got %q", r.State)
	}
	if len(r.Matches) < 1 || r.Matches[0].Kind != "exact" {
		t.Fatalf("the exact match must come first, got %+v", r.Matches)
	}
}
