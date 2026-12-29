package kyc

// Every statutory figure this tool uses lives here, is labelled, and is editable
// inside the tool. None of it is a published rate this tool asserts on its own
// authority: the entry's law_check settled the five covered activities and the
// formation-agent rule against the 2023 notifications (as reproduced by one
// secondary source), but left the beneficial-owner percentage in the PMLA rules
// themselves and the FIU-IND registration mechanics UNSETTLED. So the threshold
// and the two retention periods are starting points the operator confirms
// against the current rules, and the tool stamps its output DRAFT until they do.
//
// Confirm every figure against the Act, the Maintenance of Records Rules and the
// current FIU-IND guidance before relying on anything here.

const (
	// earliestYear and latestYear bound a typed date so a slipped digit shows up
	// as an error rather than as a retention clock that ends in the year 226.
	earliestYear = 1900
	latestYear   = 2200

	// MaxTextLen caps every free-text field so a pasted document cannot bloat
	// the data file.
	MaxTextLen = 500
	// MaxOwners caps the beneficial-owner list on one record.
	MaxOwners = 50
	// MaxEntries caps the register so a broken import cannot fill the disk.
	MaxEntries = 20000
	// MaxWatchlist caps the operator's screening list.
	MaxWatchlist = 50000
)

// ---------- beneficial-owner threshold ----------
//
// The PMLA Maintenance of Records Rules define a beneficial owner by a controlling
// ownership interest, and the percentage has differed by entity type and over
// time. law_check could NOT settle the figure in the rules themselves; the "more
// than 10 per cent" used as the starting point here is taken from RBI's KYC
// Master Direction for banks, cited only as a guide. The operator sets the
// figure that actually applies and confirms it.

// DefaultBOThresholdBps is "more than 10 per cent", expressed in basis points
// (1 bp = 0.01%). A holding is a beneficial-ownership interest when it is
// strictly greater than this.
const DefaultBOThresholdBps = 1000 // 10.00%

// MaxBps is 100.00% in basis points, the ceiling on any ownership figure.
const MaxBps = 10000

// ---------- retention periods ----------
//
// Two separate clocks, from the record-keeping obligations a reporting entity
// carries under the PMLA. law_check gives both as five years but notes the
// start points were "not stated in the source", so both are editable and the
// output is marked DRAFT until confirmed.

const (
	// DefaultTxnRetentionYears is how long transaction records are kept, counted
	// from the transaction.
	DefaultTxnRetentionYears = 5
	// DefaultIdentityRetentionYears is how long identity / client-due-diligence
	// records are kept, counted from the later of the day the relationship ended
	// and the day the account was closed.
	DefaultIdentityRetentionYears = 5
	// MaxRetentionYears caps a retention period so a mistyped figure cannot push
	// a disposal date centuries away.
	MaxRetentionYears = 50
)

// Citation ties a figure or a rule to its named source and the date that source
// was read, so the interface can show every figure's provenance and whether it
// is still unverified.
type Citation struct {
	Rule   string `json:"rule"`
	Source string `json:"source"`
	AsOf   string `json:"asOf"`
	Note   string `json:"note"`
}

// Citations are the provenance of every figure and classification this tool
// ships. They are shown in the interface, not only in the README.
var Citations = struct {
	Scope           Citation
	BOThreshold     Citation
	TxnRetention    Citation
	IDRetention     Citation
	FIURegistration Citation
}{
	Scope: Citation{
		Rule:   "PMLA 2002 s.2(1)(sa)(vi); notifications S.O. 2036(E) (3 May 2023) and S.O. 2135(E) (9 May 2023)",
		Source: "https://taxguru.in/chartered-accountant/chartered-accountants-company-secretaries-cost-accountants-pmla.html",
		AsOf:   "2026-12-22",
		Note:   "The five covered activities and the formation-agent rule are read from ONE secondary source that reproduces the notifications. No independent text of the notifications was read. Check against the current notifications before relying on the scope decision.",
	},
	BOThreshold: Citation{
		Rule:   "Beneficial owner — controlling ownership interest (PMLA Maintenance of Records Rules)",
		Source: "https://www.rbi.org.in/Scripts/BS_ViewMasDirections.aspx?id=11566",
		AsOf:   "2026-12-22",
		Note:   "The percentage in the PMLA rules themselves was NOT settled by the research. The 'more than 10%' starting point is taken from RBI's KYC Master Direction for banks, used only as a guide. Set the figure that applies to your client type and confirm it.",
	},
	TxnRetention: Citation{
		Rule:   "Retention of transaction records — five years from the transaction",
		Source: "https://taxguru.in/chartered-accountant/chartered-accountants-company-secretaries-cost-accountants-pmla.html",
		AsOf:   "2026-12-22",
		Note:   "Five years is from the source; the exact day the clock starts was 'not stated in the source'. This tool counts from the transaction date you enter. Confirm the period and its start against the current rules.",
	},
	IDRetention: Citation{
		Rule:   "Retention of identity records — five years after the relationship ends or the account is closed, whichever is later",
		Source: "https://taxguru.in/chartered-accountant/chartered-accountants-company-secretaries-cost-accountants-pmla.html",
		AsOf:   "2026-12-22",
		Note:   "Five years is from the source; the exact day the clock starts was 'not stated in the source'. This tool counts from the later of the relationship-end and account-closed dates you enter. Confirm against the current rules.",
	},
	FIURegistration: Citation{
		Rule:   "Registration with FIU-IND as a reporting entity",
		Source: "",
		AsOf:   "2026-12-22",
		Note:   "Whether and how a professional must register with FIU-IND was NOT settled by the research. This tool asserts no form number, portal or deadline. Record your own FIU-IND registration reference if you have one; confirm the requirement with FIU-IND.",
	},
}
