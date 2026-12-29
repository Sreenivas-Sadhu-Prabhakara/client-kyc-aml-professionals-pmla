package kyc

import "testing"

// Misleading-way #1: a scoping false verdict. An audit or a return filing must
// never be swept in, a covered activity must never be missed, and a mixed
// engagement with one covered activity must read as covered.
func TestScopeCoveredWhenAnyCoveredActivity(t *testing.T) {
	v := AssessScope([]string{"statutory-audit", "managing-accounts"})
	if v.State != "covered" {
		t.Fatalf("an engagement that includes managing accounts must be covered, got %q", v.State)
	}
	if len(v.Covered) != 1 || v.Covered[0].Code != "managing-accounts" {
		t.Fatalf("the covered activity must be named, got %+v", v.Covered)
	}
	if len(v.Excluded) != 1 || v.Excluded[0].Code != "statutory-audit" {
		t.Fatalf("the audit must be listed as excluded but present, got %+v", v.Excluded)
	}
	if !v.Unverified {
		t.Fatal("a single-source scope decision must be marked unverified")
	}
}

func TestScopeAuditAloneNotCovered(t *testing.T) {
	v := AssessScope([]string{"statutory-audit", "return-filing"})
	if v.State != "notCovered" {
		t.Fatalf("audit and return filing alone must be not covered, got %q", v.State)
	}
}

func TestScopeIncorporationDeclarationOnlyNotCovered(t *testing.T) {
	v := AssessScope([]string{"incorporation-declaration-only"})
	if v.State != "notCovered" {
		t.Fatalf("signing the incorporation declaration alone must be not covered, got %q", v.State)
	}
	// but being a formation agent IS covered
	if AssessScope([]string{"formation-agent"}).State != "covered" {
		t.Fatal("acting as a formation agent must be covered")
	}
}

func TestScopeNoActivitiesIsNotAssessed(t *testing.T) {
	if AssessScope(nil).State != "notAssessed" {
		t.Fatal("no activities selected must read as not assessed, never as not covered")
	}
}

// An unknown code must not be silently dropped — that could turn a covered
// engagement into a "not covered" answer.
func TestScopeUnknownActivitySurfaced(t *testing.T) {
	v := AssessScope([]string{"something-the-tool-does-not-know"})
	if v.State != "unknownActivity" {
		t.Fatalf("an unknown activity must be surfaced, got %q", v.State)
	}
	if len(v.Unknown) != 1 {
		t.Fatalf("the unknown code must be listed, got %+v", v.Unknown)
	}
}
