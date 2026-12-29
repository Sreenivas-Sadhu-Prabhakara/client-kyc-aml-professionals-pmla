package kyc

import (
	"sort"
	"strings"
)

// This tool ships NO politically-exposed-person or sanctions list. It cannot:
// an authoritative-looking list seeded from recall would be worse than none, and
// a "no match" read against a list the tool does not have is the single most
// dangerous answer a screening tool can give. The data is the operator's to own
// and keep current — their own PEP/sanctions reference, loaded from their own
// source. The ENGINE here — normalising a name and matching it against that
// list — is the deliverable, and a miss is always reported as "not in this
// tool's list", never as a clearance.

// WatchEntry is one name on the operator's own screening list, with a note of
// where it came from so the list's provenance travels with it.
type WatchEntry struct {
	Name     string `json:"name"`
	Category string `json:"category"` // e.g. "PEP", "sanctions", operator's own label
	Source   string `json:"source"`
	Note     string `json:"note"`
}

// ScreenMatch is one hit, with how it matched so a near hit is not mistaken for
// an exact one.
type ScreenMatch struct {
	Entry WatchEntry `json:"entry"`
	Kind  string     `json:"kind"` // exact | contains | lookAlike
}

// ScreenResult is the outcome of screening one name. State is the load-bearing
// field: "noList" and "noMatch" are NOT clearances, and the headline says so in
// words so nothing downstream can read an empty Matches as "all clear".
type ScreenResult struct {
	Query    string        `json:"query"`
	State    string        `json:"state"` // noList | noMatch | matched
	ListSize int           `json:"listSize"`
	Matches  []ScreenMatch `json:"matches"`
	Headline string        `json:"headline"`
}

// Screen matches a name against the operator's watchlist. It matches on the
// normalised key (case, spaces and punctuation removed), reports a substring and
// a near-miss as such, and is explicit that a clean result is the absence of a
// match in THIS list and not a statement about the person.
func Screen(name string, list []WatchEntry) ScreenResult {
	r := ScreenResult{Query: name, ListSize: len(list), Matches: []ScreenMatch{}}
	if len(list) == 0 {
		r.State = "noList"
		r.Headline = "No screening list is loaded, so this name has NOT been screened. Load your own PEP and sanctions reference, or screen the name against an authoritative source yourself. This is not a clearance."
		return r
	}
	key := NormKey(name)
	if key == "" {
		r.State = "noMatch"
		r.Headline = "No name to screen."
		return r
	}
	for _, e := range list {
		ek := NormKey(e.Name)
		if ek == "" {
			continue
		}
		switch {
		case ek == key:
			r.Matches = append(r.Matches, ScreenMatch{Entry: e, Kind: "exact"})
		case strings.Contains(ek, key) || strings.Contains(key, ek):
			r.Matches = append(r.Matches, ScreenMatch{Entry: e, Kind: "contains"})
		case closeKeys(ek, key):
			r.Matches = append(r.Matches, ScreenMatch{Entry: e, Kind: "lookAlike"})
		}
	}
	rank := map[string]int{"exact": 0, "contains": 1, "lookAlike": 2}
	sort.SliceStable(r.Matches, func(i, j int) bool { return rank[r.Matches[i].Kind] < rank[r.Matches[j].Kind] })
	if len(r.Matches) == 0 {
		r.State = "noMatch"
		r.Headline = "Not found in this tool's screening list. This is NOT a confirmation the person is not a PEP or sanctioned — it means only that nothing in the list you loaded matched. Screen against an authoritative source."
		return r
	}
	r.State = "matched"
	r.Headline = "Possible match in your screening list — review each hit below against the actual record. A match here is a prompt to check, not a finding."
	return r
}
