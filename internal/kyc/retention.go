package kyc

import "fmt"

// A reporting entity keeps two kinds of record for two different lengths of
// time, counted from two different events. Conflating them is how a firm either
// destroys a record it was still obliged to keep, or thinks it is free of an
// obligation it still carries. This tool keeps the two clocks strictly apart,
// names the anchor each counts from, and uses the retention periods SNAPSHOTTED
// into the record when it was written — so changing the period in settings later
// can never shorten a past record's clock behind the firm's back.

// RetentionClock is one retention obligation: the records it covers, the event
// it counts from, how long, and where that leaves the firm on a given day.
type RetentionClock struct {
	Records    string `json:"records"` // "transaction" | "identity"
	Anchor     Date   `json:"anchor"`  // the event the clock counts from
	AnchorWhat string `json:"anchorWhat"`
	Years      int    `json:"years"`
	KeepUntil  Date   `json:"keepUntil"` // keep through and including this day
	State      string `json:"state"`     // notStarted | retaining | mayDispose
	DaysLeft   int    `json:"daysLeft"`
	Note       string `json:"note"`
}

// RetentionStatus is both clocks for one client record, plus the single day on
// or after which every record for the client may be disposed of — the later of
// the two keep-until dates, because a firm is free of the client's records only
// when both obligations have run.
type RetentionStatus struct {
	AsOf        Date           `json:"asOf"`
	Transaction RetentionClock `json:"transaction"`
	Identity    RetentionClock `json:"identity"`
	DisposeFrom Date           `json:"disposeFrom"` // zero while either clock has not started or not run
	State       string         `json:"state"`       // retaining | mayDispose | incomplete
	Note        string         `json:"note"`
}

func retentionClock(records, anchorWhat string, anchor Date, years int, asOf Date) RetentionClock {
	c := RetentionClock{Records: records, Anchor: anchor, AnchorWhat: anchorWhat, Years: years}
	if anchor.Zero() {
		c.State = "notStarted"
		c.Note = "No " + anchorWhat + " recorded, so this clock has not started. The record must be kept."
		return c
	}
	c.KeepUntil = AddYears(anchor, years)
	c.DaysLeft = DaysBetween(asOf, c.KeepUntil)
	if asOf.After(c.KeepUntil) {
		c.State = "mayDispose"
		c.Note = fmt.Sprintf("Kept the required %d years past the %s (%s); the retention period ended on %s.", years, anchorWhat, anchor, c.KeepUntil)
	} else {
		c.State = "retaining"
		c.Note = fmt.Sprintf("Keep until %s inclusive — %d years from the %s on %s.", c.KeepUntil, years, anchorWhat, anchor)
	}
	return c
}

// Retention works out both clocks for a client record as of a day. txnDate is
// the transaction the transaction-record clock counts from; relationshipEnd and
// accountClosed are the two events the identity-record clock counts from,
// whichever is later.
func Retention(txnDate, relationshipEnd, accountClosed Date, txnYears, idYears int, asOf Date) RetentionStatus {
	s := RetentionStatus{AsOf: asOf}
	s.Transaction = retentionClock("transaction", "transaction date", txnDate, txnYears, asOf)

	idAnchor := Later(relationshipEnd, accountClosed)
	anchorWhat := "relationship-end or account-closed date"
	switch {
	case relationshipEnd.Zero() && accountClosed.Zero():
		anchorWhat = "relationship-end or account-closed date"
	case accountClosed.Zero():
		anchorWhat = "relationship-end date"
	case relationshipEnd.Zero():
		anchorWhat = "account-closed date"
	}
	s.Identity = retentionClock("identity", anchorWhat, idAnchor, idYears, asOf)

	// The firm is clear of the client only when BOTH clocks have run. A clock
	// that never started (no transaction, or an ongoing relationship) keeps the
	// overall state short of "may dispose".
	switch {
	case s.Transaction.State == "notStarted" || s.Identity.State == "notStarted":
		s.State = "incomplete"
		s.DisposeFrom = Date{}
		s.Note = "At least one clock has not started (the relationship is ongoing, or a date is missing), so no disposal date can be given yet. Keep every record."
	case s.Transaction.State == "mayDispose" && s.Identity.State == "mayDispose":
		s.State = "mayDispose"
		s.DisposeFrom = Later(s.Transaction.KeepUntil, s.Identity.KeepUntil)
		s.Note = fmt.Sprintf("Both retention periods have ended; the later ended on %s. Records may be disposed of after that, subject to any hold.", s.DisposeFrom)
	default:
		s.State = "retaining"
		s.DisposeFrom = Later(s.Transaction.KeepUntil, s.Identity.KeepUntil)
		s.Note = fmt.Sprintf("Keep every record until %s inclusive — the later of the two retention periods.", s.DisposeFrom)
	}
	return s
}
