package kyc

import (
	"fmt"
	"sort"
	"strings"
)

// GovSnapshot is the governing figures frozen into a record at the moment it was
// written. A later change to the threshold or a retention period in settings
// must never silently re-decide who was a beneficial owner of a past client, or
// move a past record's disposal date — so each record carries the figures it was
// judged against, sealed by its hash.
type GovSnapshot struct {
	BOThresholdBps         int `json:"boThresholdBps"`
	TxnRetentionYears      int `json:"txnRetentionYears"`
	IdentityRetentionYears int `json:"identityRetentionYears"`
}

// Entry is one append-only record of client due diligence. A record is never
// edited and never deleted once written: a mistake is fixed by writing a NEW
// record that supersedes the old one, and both stay on the register, visibly
// marked. Nothing derived from a record — the scope verdict, the beneficial
// owners, the risk rating, the retention dates — is stored; it is all worked out
// by replaying the records still in force.
type Entry struct {
	Seq        int    `json:"seq"`
	RecordedAt string `json:"recordedAt"` // RFC3339, set by the tool, never by a form
	Version    string `json:"version"`

	ClientID   string `json:"clientId"`
	ClientName string `json:"clientName"`
	ClientType string `json:"clientType"` // individual | entity

	Activities []string `json:"activities"`
	ScopeNote  string   `json:"scopeNote"`

	IDType string `json:"idType"`
	IDRef  string `json:"idRef"`
	IDNote string `json:"idNote"`

	Owners []Owner `json:"owners"`

	PEPDeclared bool   `json:"pepDeclared"`
	PEPNote     string `json:"pepNote"`

	RiskFactors []string `json:"riskFactors"`

	RelationshipStart Date `json:"relationshipStart"`
	TransactionDate   Date `json:"transactionDate"`
	RelationshipEnd   Date `json:"relationshipEnd"`
	AccountClosed     Date `json:"accountClosed"`

	Supersedes int    `json:"supersedes"`
	Reason     string `json:"reason"`

	Snap GovSnapshot `json:"snap"`

	PrevHash string `json:"prevHash"`
	Hash     string `json:"hash"`
}

// Settings is the firm and the editable figures. Only the figures are governing,
// and each is snapshotted into every record, so settings may be edited freely.
type Settings struct {
	FirmName           string `json:"firmName"`
	FirmRegistrationNo string `json:"firmRegistrationNo"`
	FIURegistrationRef string `json:"fiuRegistrationRef"`

	BOThresholdBps         int `json:"boThresholdBps"`
	TxnRetentionYears      int `json:"txnRetentionYears"`
	IdentityRetentionYears int `json:"identityRetentionYears"`

	// Confirmed records that the operator has checked the three editable figures
	// above against the current rules. Until it is set, every record and export
	// is stamped DRAFT: the tool will not let an unverified figure be filed as if
	// it were confirmed law.
	Confirmed bool `json:"confirmed"`
}

// Register is the whole data file: the settings, the append-only record log and
// the operator's own screening list.
type Register struct {
	Settings  Settings     `json:"settings"`
	Entries   []Entry      `json:"entries"`
	Watchlist []WatchEntry `json:"watchlist"`
}

// New starts an empty register with the default editable figures.
func New() *Register {
	return &Register{
		Settings: Settings{
			BOThresholdBps:         DefaultBOThresholdBps,
			TxnRetentionYears:      DefaultTxnRetentionYears,
			IdentityRetentionYears: DefaultIdentityRetentionYears,
		},
		Entries:   []Entry{},
		Watchlist: []WatchEntry{},
	}
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > MaxTextLen {
		return string(r[:MaxTextLen])
	}
	return string(r)
}

// Normalise tidies the SETTINGS and the watchlist only. It never touches an
// entry: a record is sealed by its hash exactly as it was written, and rewriting
// a field on load would break the chain for no reason. A register loaded from a
// hand-edited file has its records verified by VerifyChain, not silently
// repaired.
func (r *Register) Normalise() {
	s := &r.Settings
	s.FirmName = clip(s.FirmName)
	s.FirmRegistrationNo = clip(s.FirmRegistrationNo)
	s.FIURegistrationRef = clip(s.FIURegistrationRef)
	if s.BOThresholdBps < 0 {
		s.BOThresholdBps = 0
	}
	if s.BOThresholdBps > MaxBps {
		s.BOThresholdBps = MaxBps
	}
	if s.TxnRetentionYears <= 0 {
		s.TxnRetentionYears = DefaultTxnRetentionYears
	}
	if s.TxnRetentionYears > MaxRetentionYears {
		s.TxnRetentionYears = MaxRetentionYears
	}
	if s.IdentityRetentionYears <= 0 {
		s.IdentityRetentionYears = DefaultIdentityRetentionYears
	}
	if s.IdentityRetentionYears > MaxRetentionYears {
		s.IdentityRetentionYears = MaxRetentionYears
	}
	if r.Entries == nil {
		r.Entries = []Entry{}
	}
	if r.Watchlist == nil {
		r.Watchlist = []WatchEntry{}
	}
	kept := make([]WatchEntry, 0, len(r.Watchlist))
	for _, w := range r.Watchlist {
		w.Name = clip(w.Name)
		w.Category = clip(w.Category)
		w.Source = clip(w.Source)
		w.Note = clip(w.Note)
		if w.Name == "" {
			continue
		}
		kept = append(kept, w)
		if len(kept) >= MaxWatchlist {
			break
		}
	}
	r.Watchlist = kept
}

// ValidateSettings refuses settings the operator is trying to save, rather than
// quietly repairing them, so the form tells them what is wrong.
func (s Settings) Validate() error {
	if s.BOThresholdBps < 0 || s.BOThresholdBps > MaxBps {
		return fmt.Errorf("a beneficial-owner threshold of %s%% is not one this tool takes: use 0 to 100", FormatBps(s.BOThresholdBps))
	}
	if s.TxnRetentionYears < 1 || s.TxnRetentionYears > MaxRetentionYears {
		return fmt.Errorf("a transaction-record retention of %d years is not one this tool takes: use 1 to %d", s.TxnRetentionYears, MaxRetentionYears)
	}
	if s.IdentityRetentionYears < 1 || s.IdentityRetentionYears > MaxRetentionYears {
		return fmt.Errorf("an identity-record retention of %d years is not one this tool takes: use 1 to %d", s.IdentityRetentionYears, MaxRetentionYears)
	}
	return nil
}

// OwnerInput is one owner as typed on the form: the ownership arrives as the
// string that was entered so the tool parses it itself — refusing a comma,
// reading the decimal — rather than trusting a number the form already mangled.
type OwnerInput struct {
	Name      string `json:"name"`
	Ownership string `json:"ownership"`
	Note      string `json:"note"`
}

// Draft is a client record the operator is trying to write: an original
// onboarding, or a correction that supersedes an existing record.
type Draft struct {
	ClientID   string `json:"clientId"`
	ClientName string `json:"clientName"`
	ClientType string `json:"clientType"`

	Activities []string `json:"activities"`
	ScopeNote  string   `json:"scopeNote"`

	IDType string `json:"idType"`
	IDRef  string `json:"idRef"`
	IDNote string `json:"idNote"`

	Owners []OwnerInput `json:"owners"`

	PEPDeclared bool   `json:"pepDeclared"`
	PEPNote     string `json:"pepNote"`

	RiskFactors []string `json:"riskFactors"`

	RelationshipStart string `json:"relationshipStart"`
	TransactionDate   string `json:"transactionDate"`
	RelationshipEnd   string `json:"relationshipEnd"`
	AccountClosed     string `json:"accountClosed"`

	Supersedes int    `json:"supersedes"`
	Reason     string `json:"reason"`
}

func parseDraftDate(raw, what string) (Date, error) {
	d, err := ParseDate(raw)
	if err != nil {
		return Date{}, err
	}
	if !d.Zero() && (d.Year < earliestYear || d.Year > latestYear) {
		return Date{}, fmt.Errorf("the %s %s looks like a typing slip — this tool takes years %d to %d", what, d, earliestYear, latestYear)
	}
	return d, nil
}

// Prepare turns a draft into the exact record that will be appended: validated,
// with the governing figures snapshotted from the current settings, its sequence
// and recorded-at set, and its place in the hash chain sealed. It does not mutate
// the register; the store appends what it returns under a lock.
func (r *Register) Prepare(d Draft, nextSeq int, prevHash, recordedAt string) (Entry, error) {
	e := Entry{
		Seq:         nextSeq,
		RecordedAt:  recordedAt,
		Version:     EntryVersion,
		ClientID:    clip(d.ClientID),
		ClientName:  clip(d.ClientName),
		ClientType:  strings.ToLower(strings.TrimSpace(d.ClientType)),
		ScopeNote:   clip(d.ScopeNote),
		IDType:      clip(d.IDType),
		IDRef:       clip(d.IDRef),
		IDNote:      clip(d.IDNote),
		PEPDeclared: d.PEPDeclared,
		PEPNote:     clip(d.PEPNote),
		Supersedes:  d.Supersedes,
		Reason:      clip(d.Reason),
		Snap: GovSnapshot{
			BOThresholdBps:         r.Settings.BOThresholdBps,
			TxnRetentionYears:      r.Settings.TxnRetentionYears,
			IdentityRetentionYears: r.Settings.IdentityRetentionYears,
		},
	}
	if e.ClientID == "" {
		return Entry{}, fmt.Errorf("the record needs a client reference — your own code or number for the client")
	}
	if e.ClientName == "" {
		return Entry{}, fmt.Errorf("the record needs the client's name")
	}
	if e.ClientType != "individual" && e.ClientType != "entity" {
		return Entry{}, fmt.Errorf("client type %q is not \"individual\" or \"entity\"", d.ClientType)
	}

	e.Activities = cleanCodes(d.Activities)
	e.RiskFactors = cleanCodes(d.RiskFactors)

	owners := make([]Owner, 0, len(d.Owners))
	for i, in := range d.Owners {
		name := clip(in.Name)
		if name == "" && strings.TrimSpace(in.Ownership) == "" {
			continue
		}
		if name == "" {
			return Entry{}, fmt.Errorf("owner %d has an ownership figure but no name", i+1)
		}
		bps, err := ParseOwnershipBps(in.Ownership)
		if err != nil {
			return Entry{}, fmt.Errorf("owner %q: %w", name, err)
		}
		owners = append(owners, Owner{Name: name, OwnershipBps: bps, Note: clip(in.Note)})
	}
	if len(owners) > MaxOwners {
		return Entry{}, fmt.Errorf("%d owners is more than this tool records on one client: the limit is %d", len(owners), MaxOwners)
	}
	if e.ClientType == "individual" && len(owners) > 0 {
		return Entry{}, fmt.Errorf("an individual client has no beneficial-owner list — remove the owners or set the client type to entity")
	}
	e.Owners = owners

	var err error
	if e.RelationshipStart, err = parseDraftDate(d.RelationshipStart, "relationship-start date"); err != nil {
		return Entry{}, err
	}
	if e.TransactionDate, err = parseDraftDate(d.TransactionDate, "transaction date"); err != nil {
		return Entry{}, err
	}
	if e.RelationshipEnd, err = parseDraftDate(d.RelationshipEnd, "relationship-end date"); err != nil {
		return Entry{}, err
	}
	if e.AccountClosed, err = parseDraftDate(d.AccountClosed, "account-closed date"); err != nil {
		return Entry{}, err
	}
	if !e.RelationshipStart.Zero() && !e.RelationshipEnd.Zero() && e.RelationshipEnd.Before(e.RelationshipStart) {
		return Entry{}, fmt.Errorf("the relationship cannot end on %s, before it started on %s", e.RelationshipEnd, e.RelationshipStart)
	}

	// A correction must point at a record that is still in force and give a
	// reason; an original must not reuse a client reference that already has a
	// live record, so one client never has two live records read as two.
	if d.Supersedes != 0 {
		if strings.TrimSpace(e.Reason) == "" {
			return Entry{}, fmt.Errorf("a correction needs a reason")
		}
		target, ok := r.find(d.Supersedes)
		if !ok {
			return Entry{}, fmt.Errorf("there is no record #%d to correct", d.Supersedes)
		}
		if by := r.supersededBy()[d.Supersedes]; by != 0 {
			return Entry{}, fmt.Errorf("record #%d has already been corrected by record #%d — correct that one instead", d.Supersedes, by)
		}
		if !strings.EqualFold(NormKey(target.ClientID), NormKey(e.ClientID)) {
			return Entry{}, fmt.Errorf("record #%d is for client %q, not %q — a correction keeps the same client reference", d.Supersedes, target.ClientID, e.ClientID)
		}
	} else if existing, ok := r.effectiveByClient(e.ClientID); ok {
		return Entry{}, fmt.Errorf("client reference %q already has a live record (#%d) — correct that record instead of adding a second", e.ClientID, existing.Seq)
	}

	e.PrevHash = prevHash
	e.Hash = hashOf(prevHash, e)
	return e, nil
}

func cleanCodes(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, raw := range in {
		c := strings.ToLower(strings.TrimSpace(raw))
		if c == "" || seen[c] {
			continue
		}
		seen[c] = true
		out = append(out, c)
	}
	return out
}

func (r *Register) find(seq int) (Entry, bool) {
	for _, e := range r.Entries {
		if e.Seq == seq {
			return e, true
		}
	}
	return Entry{}, false
}

// supersededBy maps the seq of a record to the seq of the record that supersedes
// it. A record in this map is no longer in force.
func (r *Register) supersededBy() map[int]int {
	out := make(map[int]int, len(r.Entries))
	for _, e := range r.Entries {
		if e.Supersedes != 0 {
			if _, already := out[e.Supersedes]; !already {
				out[e.Supersedes] = e.Seq
			}
		}
	}
	return out
}

func isEffective(e Entry, superseded map[int]int) bool {
	return superseded[e.Seq] == 0
}

// EffectiveEntries are the records still in force — the ones every view is
// replayed from. The result does not depend on the order of r.Entries, because
// supersession is by reference to a seq, not by position.
func (r *Register) EffectiveEntries() []Entry {
	superseded := r.supersededBy()
	var out []Entry
	for _, e := range r.Entries {
		if isEffective(e, superseded) {
			out = append(out, e)
		}
	}
	return out
}

func (r *Register) effectiveByClient(clientID string) (Entry, bool) {
	key := NormKey(clientID)
	for _, e := range r.EffectiveEntries() {
		if NormKey(e.ClientID) == key {
			return e, true
		}
	}
	return Entry{}, false
}

// NextSeq is the sequence number the next appended record will take.
func (r *Register) NextSeq() int {
	max := 0
	for _, e := range r.Entries {
		if e.Seq > max {
			max = e.Seq
		}
	}
	return max + 1
}

// Tip is the hash of the last record, the one the next record links to.
func (r *Register) Tip() string {
	if len(r.Entries) == 0 {
		return ""
	}
	return r.Entries[len(r.Entries)-1].Hash
}

// Verify re-walks the hash chain.
func (r *Register) Verify() ChainVerdict { return VerifyChain(r.Entries) }

// Draft marks whether the editable figures are still unconfirmed, which stamps
// every record and export DRAFT.
func (r *Register) Draft() bool { return !r.Settings.Confirmed }

// CurrentRecord is one client's live record with everything derived from it,
// worked out against the figures SNAPSHOTTED into the record, not the current
// settings.
type CurrentRecord struct {
	Entry     Entry                 `json:"entry"`
	Scope     ScopeVerdict          `json:"scope"`
	Owners    BeneficialOwnerResult `json:"owners"`
	Risk      RiskVerdict           `json:"risk"`
	Retention RetentionStatus       `json:"retention"`
	Screen    ScreenResult          `json:"screen"`
}

// Current builds the derived view of one record as of a day.
func (r *Register) Current(e Entry, asOf Date) CurrentRecord {
	cr := CurrentRecord{Entry: e}
	cr.Scope = AssessScope(e.Activities)
	if e.ClientType == "entity" {
		cr.Owners = BeneficialOwners(e.Owners, e.Snap.BOThresholdBps)
	} else {
		cr.Owners = BeneficialOwnerResult{ThresholdBps: e.Snap.BOThresholdBps, Beneficial: []Owner{}, BelowOrAt: []Owner{}, LookAlikes: []LookAlikePair{}, Warnings: []string{}, Complete: true}
	}
	factors := append([]string{}, e.RiskFactors...)
	if e.PEPDeclared {
		factors = append(factors, "pep")
	}
	cr.Risk = RateRisk(factors)
	cr.Retention = Retention(e.TransactionDate, e.RelationshipEnd, e.AccountClosed, e.Snap.TxnRetentionYears, e.Snap.IdentityRetentionYears, asOf)
	cr.Screen = Screen(e.ClientName, r.Watchlist)
	return cr
}

// CurrentRecords is one derived record per live client, worst risk first.
func (r *Register) CurrentRecords(asOf Date) []CurrentRecord {
	eff := r.EffectiveEntries()
	out := make([]CurrentRecord, 0, len(eff))
	for _, e := range eff {
		out = append(out, r.Current(e, asOf))
	}
	riskRank := map[string]int{"high": 0, "medium": 1, "low": 2}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := riskRank[out[i].Risk.Rating], riskRank[out[j].Risk.Rating]
		if ri != rj {
			return ri < rj
		}
		return strings.ToLower(out[i].Entry.ClientName) < strings.ToLower(out[j].Entry.ClientName)
	})
	return out
}

// ClientLookAlikes flags live clients whose names are near-duplicates, so the
// same client onboarded twice under two spellings surfaces rather than hiding as
// two separate files.
func (r *Register) ClientLookAlikes() []LookAlikePair {
	names := []string{}
	for _, e := range r.EffectiveEntries() {
		names = append(names, e.ClientName)
	}
	return lookAlikes(names)
}

// Row is one line of the full record log, for the register board.
type Row struct {
	Entry        Entry  `json:"entry"`
	Effective    bool   `json:"effective"`
	SupersededBy int    `json:"supersededBy"`
	Supersedes   int    `json:"supersedes"`
	Kind         string `json:"kind"` // onboarding | correction
	RiskRating   string `json:"riskRating"`
}

// Rows is the whole log, newest first, every record kept including superseded
// ones.
func (r *Register) Rows(asOf Date) []Row {
	superseded := r.supersededBy()
	rows := make([]Row, 0, len(r.Entries))
	for _, e := range r.Entries {
		kind := "onboarding"
		if e.Supersedes != 0 {
			kind = "correction"
		}
		factors := append([]string{}, e.RiskFactors...)
		if e.PEPDeclared {
			factors = append(factors, "pep")
		}
		rows = append(rows, Row{
			Entry:        e,
			Effective:    isEffective(e, superseded),
			SupersededBy: superseded[e.Seq],
			Supersedes:   e.Supersedes,
			Kind:         kind,
			RiskRating:   RateRisk(factors).Rating,
		})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Entry.Seq > rows[j].Entry.Seq })
	return rows
}

// Counts summarise the live register for the board header.
type Counts struct {
	Clients    int `json:"clients"`
	High       int `json:"high"`
	Medium     int `json:"medium"`
	Low        int `json:"low"`
	Retaining  int `json:"retaining"`
	MayDispose int `json:"mayDispose"`
	Incomplete int `json:"incomplete"`
}

// Summarise counts the live records by risk and retention state.
func (r *Register) Summarise(asOf Date) Counts {
	var c Counts
	for _, cr := range r.CurrentRecords(asOf) {
		c.Clients++
		switch cr.Risk.Rating {
		case "high":
			c.High++
		case "medium":
			c.Medium++
		default:
			c.Low++
		}
		switch cr.Retention.State {
		case "mayDispose":
			c.MayDispose++
		case "incomplete":
			c.Incomplete++
		default:
			c.Retaining++
		}
	}
	return c
}

// AddWatch appends one name to the operator's screening list.
func (r *Register) AddWatch(w WatchEntry) error {
	w.Name = clip(w.Name)
	w.Category = clip(w.Category)
	w.Source = clip(w.Source)
	w.Note = clip(w.Note)
	if w.Name == "" {
		return fmt.Errorf("a screening entry needs a name")
	}
	if len(r.Watchlist) >= MaxWatchlist {
		return fmt.Errorf("the screening list already holds %d names, which is as many as the tool keeps", MaxWatchlist)
	}
	r.Watchlist = append(r.Watchlist, w)
	return nil
}
