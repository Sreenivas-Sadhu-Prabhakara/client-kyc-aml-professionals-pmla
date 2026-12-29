package kyc

import (
	"fmt"
	"sort"
	"strings"
)

// Owner is one person's declared ownership of an entity client. OwnershipBps is
// a percentage in basis points — 1 bp = 0.01%, so 10% is 1000 and a quarter is
// 2500 — kept as an integer so a quarter share is exactly a quarter and never a
// binary float that rounds a holder onto or off the threshold.
type Owner struct {
	Name         string `json:"name"`
	OwnershipBps int    `json:"ownershipBps"`
	Note         string `json:"note"`
}

// NormKey folds a name to a key for matching: lower case, with spaces and
// punctuation removed, so "A. Rao" and "Asha Rao" do not silently become two
// different owners — and so "Room 1" and "Room1" match. Two names with the same
// key are treated as the same party.
func NormKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// FormatBps renders a basis-point figure as a decimal percentage the same way a
// person typed it — "10", "10.5", "12.25" — with no trailing zeroes. The edit
// form pre-fills with this, and ParseOwnershipBps reads it back, so a figure the
// tool writes into an input always round-trips through the same parser.
func FormatBps(bps int) string {
	whole := bps / 100
	frac := bps % 100
	if frac < 0 {
		frac = -frac
	}
	if frac == 0 {
		return fmt.Sprintf("%d", whole)
	}
	if frac%10 == 0 {
		return fmt.Sprintf("%d.%d", whole, frac/10)
	}
	return fmt.Sprintf("%d.%02d", whole, frac)
}

// ParseOwnershipBps reads a typed percentage into basis points. It accepts
// digits and at most one decimal point, with up to two decimal places, between
// 0 and 100. It refuses a comma outright: a percentage has no thousands group,
// and "10,5" could be ten-point-five or ten-thousand-five, so the tool will not
// guess — it says what was typed and asks for a point.
func ParseOwnershipBps(raw string) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("enter an ownership percentage")
	}
	if strings.ContainsRune(s, ',') {
		return 0, fmt.Errorf("%q has a comma: a percentage takes no thousands separator — write it with a point, like 10.5", raw)
	}
	neg := false
	if strings.HasPrefix(s, "+") {
		s = s[1:]
	} else if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}
	intPart, fracPart := s, ""
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		intPart = s[:dot]
		fracPart = s[dot+1:]
	}
	if intPart == "" && fracPart == "" {
		return 0, fmt.Errorf("%q is not a percentage", raw)
	}
	if len(fracPart) > 2 {
		return 0, fmt.Errorf("%q has more than two decimal places — basis points go to a hundredth of a per cent", raw)
	}
	for _, part := range []string{intPart, fracPart} {
		for _, r := range part {
			if r < '0' || r > '9' {
				return 0, fmt.Errorf("%q is not a percentage", raw)
			}
		}
	}
	whole := 0
	for _, r := range intPart {
		whole = whole*10 + int(r-'0')
		if whole > 100 {
			return 0, fmt.Errorf("%q is more than 100%% — check the figure", raw)
		}
	}
	frac := 0
	switch len(fracPart) {
	case 0:
		frac = 0
	case 1:
		frac = int(fracPart[0]-'0') * 10
	case 2:
		frac = int(fracPart[0]-'0')*10 + int(fracPart[1]-'0')
	}
	bps := whole*100 + frac
	if bps > MaxBps {
		return 0, fmt.Errorf("%q is more than 100%% — check the figure", raw)
	}
	if neg && bps != 0 {
		return 0, fmt.Errorf("an ownership percentage cannot be negative")
	}
	return bps, nil
}

// LookAlikePair is two owner names that are close but not identical, for the
// operator to judge — a defence against one holder entered two ways and then
// read as two sub-threshold holders when together they control the entity.
type LookAlikePair struct {
	A string `json:"a"`
	B string `json:"b"`
}

// lookAlikes finds names whose normalised keys differ but are within a small
// edit distance, so near-duplicates surface beside the result they affect.
func lookAlikes(names []string) []LookAlikePair {
	out := []LookAlikePair{}
	type nk struct{ name, key string }
	seen := map[string]bool{}
	var list []nk
	for _, n := range names {
		k := NormKey(n)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		list = append(list, nk{n, k})
	}
	for i := 0; i < len(list); i++ {
		for j := i + 1; j < len(list); j++ {
			if closeKeys(list[i].key, list[j].key) {
				out = append(out, LookAlikePair{A: list[i].name, B: list[j].name})
			}
		}
	}
	return out
}

// closeKeys reports whether two normalised keys are within edit distance 1 (or a
// containment, one a prefix/suffix of the other), the band where a typo or an
// abbreviation hides a duplicate.
func closeKeys(a, b string) bool {
	if a == b {
		return false
	}
	if strings.HasPrefix(a, b) || strings.HasPrefix(b, a) || strings.HasSuffix(a, b) || strings.HasSuffix(b, a) {
		return true
	}
	return editDistanceWithin1(a, b)
}

func editDistanceWithin1(a, b string) bool {
	la, lb := len(a), len(b)
	if la-lb > 1 || lb-la > 1 {
		return false
	}
	if la == lb {
		diff := 0
		for i := 0; i < la; i++ {
			if a[i] != b[i] {
				diff++
				if diff > 1 {
					return false
				}
			}
		}
		return diff == 1
	}
	// lengths differ by one: check for a single insertion.
	if la > lb {
		a, b = b, a
		la, lb = lb, la
	}
	i, j, edits := 0, 0, 0
	for i < la && j < lb {
		if a[i] == b[j] {
			i++
			j++
			continue
		}
		edits++
		if edits > 1 {
			return false
		}
		j++
	}
	return true
}

// BeneficialOwnerResult is who controls an entity client, worked out against a
// threshold. It never reports "no beneficial owner" when the declared holdings
// are incomplete: a silent "none" on a half-entered cap table is a reassuring
// wrong answer, so an incomplete total is flagged loudly instead.
type BeneficialOwnerResult struct {
	ThresholdBps int             `json:"thresholdBps"`
	Beneficial   []Owner         `json:"beneficial"` // holdings strictly over the threshold
	BelowOrAt    []Owner         `json:"belowOrAt"`  // holdings at or under it
	TotalBps     int             `json:"totalBps"`   // sum of declared holdings
	Complete     bool            `json:"complete"`   // declared holdings total 100%
	LookAlikes   []LookAlikePair `json:"lookAlikes"` // near-duplicate names to check
	Warnings     []string        `json:"warnings"`
}

// BeneficialOwners classifies the declared owners against a threshold. A holding
// is a beneficial-ownership interest when it is STRICTLY GREATER than the
// threshold — "more than 10%", not "10% or more" — matching the wording the
// threshold is drawn from.
//
// Holdings whose owner names fold to the same normalised key are summed into one
// before classifying: "A. Rao" 6% and "A Rao" 6% are almost certainly one person
// holding 12%, and counting them as two sub-threshold holders would miss a
// beneficial owner — the exact trap this guards against. The fold is reported so
// the operator can see it happened.
func BeneficialOwners(owners []Owner, thresholdBps int) BeneficialOwnerResult {
	r := BeneficialOwnerResult{
		ThresholdBps: thresholdBps,
		Beneficial:   []Owner{},
		BelowOrAt:    []Owner{},
		LookAlikes:   []LookAlikePair{},
		Warnings:     []string{},
	}
	// Fold same-key holdings, preserving first-seen order and spelling.
	byKey := map[string]*Owner{}
	counts := map[string]int{}
	var order []string
	names := make([]string, 0, len(owners))
	for _, o := range owners {
		names = append(names, o.Name)
		key := NormKey(o.Name)
		if key == "" {
			key = "\x00empty\x00" + o.Note
		}
		if byKey[key] == nil {
			cp := o
			byKey[key] = &cp
			order = append(order, key)
		} else {
			byKey[key].OwnershipBps += o.OwnershipBps
		}
		counts[key]++
	}
	folded := false
	for _, key := range order {
		o := *byKey[key]
		r.TotalBps += o.OwnershipBps
		if counts[key] > 1 {
			folded = true
		}
		if o.OwnershipBps > thresholdBps {
			r.Beneficial = append(r.Beneficial, o)
		} else {
			r.BelowOrAt = append(r.BelowOrAt, o)
		}
	}
	if folded {
		r.Warnings = append(r.Warnings, "Two or more owner rows had the same name (ignoring case, spaces and punctuation) and were added together before judging the threshold — one person entered twice would otherwise read as several small holders. Check the folded rows are really the same person.")
	}
	sort.SliceStable(r.Beneficial, func(i, j int) bool { return r.Beneficial[i].OwnershipBps > r.Beneficial[j].OwnershipBps })
	sort.SliceStable(r.BelowOrAt, func(i, j int) bool { return r.BelowOrAt[i].OwnershipBps > r.BelowOrAt[j].OwnershipBps })

	r.Complete = r.TotalBps == MaxBps
	if la := lookAlikes(names); len(la) > 0 {
		r.LookAlikes = la
		r.Warnings = append(r.Warnings, "Two owner names look alike and may be the same person entered twice — holdings that together clear the threshold would otherwise be missed. Check the names shown.")
	}
	if len(owners) == 0 {
		r.Warnings = append(r.Warnings, "No owners entered. This tool cannot say there is no beneficial owner — enter the ownership, or record in the client file that no natural person controls the entity and who the senior managing official is.")
	} else if r.TotalBps < MaxBps {
		r.Warnings = append(r.Warnings, fmt.Sprintf("Declared holdings total %s%%, under 100%% — the cap table is incomplete, so a beneficial owner may be among the %s%% not entered. Do not read the list below as complete.", FormatBps(r.TotalBps), FormatBps(MaxBps-r.TotalBps)))
	} else if r.TotalBps > MaxBps {
		r.Warnings = append(r.Warnings, fmt.Sprintf("Declared holdings total %s%%, over 100%% — check for a double-entered owner.", FormatBps(r.TotalBps)))
	}
	if len(r.Beneficial) == 0 && r.Complete && len(owners) > 0 {
		r.Warnings = append(r.Warnings, "No single holding is over the threshold even though the cap table is complete. Identify the beneficial owner by control instead, and record the senior managing official if no natural person qualifies.")
	}
	return r
}
