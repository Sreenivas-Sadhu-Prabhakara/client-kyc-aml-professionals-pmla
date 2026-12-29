package kyc

import "testing"

// Misleading-way #6: a beneficial owner missed. The boundary is strict (> not
// >=), percentages are exact, incomplete cap tables do not read as "none", and
// look-alike names are flagged.
func TestBeneficialOwnerBoundaryIsStrict(t *testing.T) {
	owners := []Owner{
		{Name: "At threshold", OwnershipBps: 1000}, // exactly 10% -> NOT a beneficial owner
		{Name: "Just over", OwnershipBps: 1001},    // 10.01% -> beneficial owner
		{Name: "Majority", OwnershipBps: 10000 - 1000 - 1001},
	}
	r := BeneficialOwners(owners, DefaultBOThresholdBps)
	if len(r.Beneficial) != 2 {
		t.Fatalf("the two holdings over 10%% are beneficial owners, got %+v", r.Beneficial)
	}
	for _, o := range r.Beneficial {
		if o.Name == "At threshold" {
			t.Fatal("a holding of exactly the threshold must NOT be a beneficial owner")
		}
	}
	if len(r.BelowOrAt) != 1 || r.BelowOrAt[0].Name != "At threshold" {
		t.Fatalf("the holding at exactly the threshold belongs below-or-at, got %+v", r.BelowOrAt)
	}
	if !r.Complete {
		t.Fatalf("holdings total %d bps, expected a complete 10000", r.TotalBps)
	}
}

// Trap 20: one owner entered two ways whose names fold to the same key is summed
// before judging the threshold, so two 6% rows for one person read as 12% — a
// beneficial owner — not as two sub-threshold holders.
func TestSameKeyOwnersFolded(t *testing.T) {
	owners := []Owner{{Name: "A. Rao", OwnershipBps: 600}, {Name: "A Rao", OwnershipBps: 600}}
	r := BeneficialOwners(owners, DefaultBOThresholdBps)
	if len(r.Beneficial) != 1 || r.Beneficial[0].OwnershipBps != 1200 {
		t.Fatalf("same-key holdings must fold to one 12%% beneficial owner, got %+v", r.Beneficial)
	}
	if len(r.Warnings) == 0 {
		t.Fatal("folding two same-name rows must be reported")
	}
}

func TestIncompleteCapTableWarnsNotNone(t *testing.T) {
	owners := []Owner{{Name: "A", OwnershipBps: 500}, {Name: "B", OwnershipBps: 500}} // only 10% declared
	r := BeneficialOwners(owners, DefaultBOThresholdBps)
	if r.Complete {
		t.Fatal("a cap table totalling 10% must not read as complete")
	}
	if len(r.Warnings) == 0 {
		t.Fatal("an incomplete cap table must warn, not silently report no beneficial owner")
	}
}

func TestOwnerLookAlikeFlagged(t *testing.T) {
	owners := []Owner{{Name: "Asha Rao", OwnershipBps: 600}, {Name: "Asha Rau", OwnershipBps: 600}}
	r := BeneficialOwners(owners, DefaultBOThresholdBps)
	if len(r.LookAlikes) == 0 {
		t.Fatal("two near-identical owner names must be flagged as look-alikes")
	}
}

func TestParseOwnershipBps(t *testing.T) {
	cases := []struct {
		in   string
		want int
		ok   bool
	}{
		{"10", 1000, true},
		{"10.5", 1050, true},
		{"12.25", 1225, true},
		{"0", 0, true},
		{"100", 10000, true},
		{"10,5", 0, false},     // decimal comma refused (trap 25)
		{"1,00,000", 0, false}, // a percentage takes no thousands group
		{"10.555", 0, false},   // more than two decimals
		{"101", 0, false},      // over 100
		{"-5", 0, false},       // negative
		{"abc", 0, false},
		{"", 0, false},
	}
	for _, c := range cases {
		got, err := ParseOwnershipBps(c.in)
		if c.ok && (err != nil || got != c.want) {
			t.Errorf("ParseOwnershipBps(%q) = %d,%v; want %d,nil", c.in, got, err, c.want)
		}
		if !c.ok && err == nil {
			t.Errorf("ParseOwnershipBps(%q) = %d,nil; want an error", c.in, got)
		}
	}
}

// Round-trip: every figure the tool writes into a form must read back through
// the same parser (trap 25's second half).
func TestOwnershipRoundTrip(t *testing.T) {
	for _, bps := range []int{0, 1000, 1050, 1225, 10000, 333} {
		s := FormatBps(bps)
		got, err := ParseOwnershipBps(s)
		if err != nil || got != bps {
			t.Errorf("round-trip %d -> %q -> %d (err %v)", bps, s, got, err)
		}
	}
}
