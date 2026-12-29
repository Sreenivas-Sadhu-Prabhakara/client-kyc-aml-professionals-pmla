package kyc

import "testing"

func TestRiskRatingBands(t *testing.T) {
	if RateRisk(nil).Rating != "low" {
		t.Fatal("no factors must rate low")
	}
	if RateRisk([]string{"cash-intensive"}).Rating != "medium" {
		t.Fatal("one medium factor must rate medium")
	}
	if RateRisk([]string{"cash-intensive", "non-face-to-face"}).Rating != "high" {
		t.Fatal("two medium factors must rate high")
	}
	if RateRisk([]string{"pep"}).Rating != "high" {
		t.Fatal("a PEP must never rate below high")
	}
}

// An unknown factor must not be silently dropped — a rating that ignored an
// input could read lower than it should.
func TestRiskUnknownFactorSurfaced(t *testing.T) {
	v := RateRisk([]string{"made-up-factor"})
	if len(v.Unknown) != 1 {
		t.Fatalf("an unknown factor must be surfaced, got %+v", v.Unknown)
	}
}
