package kyc

import "testing"

// Misleading-way #3: a retention clock wrong, or the two clocks conflated. The
// transaction clock counts from the transaction; the identity clock counts from
// the LATER of relationship-end and account-closed; the overall disposal date is
// the later of the two.
func TestTransactionClockCountsFromTransaction(t *testing.T) {
	txn := MustParseDate("2026-03-15")
	s := Retention(txn, Date{}, Date{}, 5, 5, MustParseDate("2027-01-01"))
	if want := MustParseDate("2031-03-15"); !s.Transaction.KeepUntil.Equal(want) {
		t.Fatalf("transaction keep-until = %s, want %s", s.Transaction.KeepUntil, want)
	}
	if s.Transaction.State != "retaining" {
		t.Fatalf("a transaction kept two months must be retaining, got %q", s.Transaction.State)
	}
}

func TestIdentityClockUsesWhicheverIsLater(t *testing.T) {
	end := MustParseDate("2026-06-30")
	closed := MustParseDate("2026-09-30") // later
	s := Retention(MustParseDate("2026-01-01"), end, closed, 5, 5, MustParseDate("2027-01-01"))
	if want := MustParseDate("2031-09-30"); !s.Identity.KeepUntil.Equal(want) {
		t.Fatalf("identity keep-until = %s, want %s (the later anchor + 5y)", s.Identity.KeepUntil, want)
	}
}

func TestOngoingRelationshipNeverDisposable(t *testing.T) {
	// transaction long past, but the relationship has not ended.
	s := Retention(MustParseDate("2000-01-01"), Date{}, Date{}, 5, 5, MustParseDate("2027-01-01"))
	if s.State != "incomplete" {
		t.Fatalf("an ongoing relationship must never read as disposable, got %q", s.State)
	}
	if !s.DisposeFrom.Zero() {
		t.Fatalf("no disposal date while a clock has not started, got %s", s.DisposeFrom)
	}
}

func TestDisposeFromIsLaterOfBothClocks(t *testing.T) {
	txn := MustParseDate("2020-01-01")  // txn clock ends 2025-01-01
	end := MustParseDate("2023-01-01")  // identity clock ends 2028-01-01 (later)
	asOf := MustParseDate("2029-01-01") // both have run
	s := Retention(txn, end, Date{}, 5, 5, asOf)
	if s.State != "mayDispose" {
		t.Fatalf("both clocks run by 2029, want mayDispose, got %q", s.State)
	}
	if want := MustParseDate("2028-01-01"); !s.DisposeFrom.Equal(want) {
		t.Fatalf("dispose-from = %s, want the later clock %s", s.DisposeFrom, want)
	}
	// Before the later clock runs, it is still retaining even though the txn
	// clock is done.
	mid := Retention(txn, end, Date{}, 5, 5, MustParseDate("2026-01-01"))
	if mid.State != "retaining" {
		t.Fatalf("with the identity clock still running it must be retaining, got %q", mid.State)
	}
}

// A leap-day anchor plus five years lands on 28 February in a non-leap year,
// never slipping into March.
func TestRetentionLeapDayClamp(t *testing.T) {
	txn := MustParseDate("2024-02-29")
	s := Retention(txn, Date{}, Date{}, 5, 5, MustParseDate("2024-03-01"))
	if want := MustParseDate("2029-02-28"); !s.Transaction.KeepUntil.Equal(want) {
		t.Fatalf("2024-02-29 + 5y = %s, want %s", s.Transaction.KeepUntil, want)
	}
}
