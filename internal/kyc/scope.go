package kyc

import "strings"

// A professional (CA, CS or cost accountant in practice) is a reporting entity
// under the PMLA only when carrying out a financial transaction for a client in
// one of a few listed areas, plus the formation-agent roles. Doing an audit or
// filing a return is NOT a covered activity, and the scope question exists so
// those engagements are not wrongly swept in.
//
// The classification below is seeded from the entry's law_check, which settled
// it against the 2023 notifications as reproduced by one secondary source. It is
// shown in the interface as "check current rules" and the operator may add their
// own activities, because a single-source scope list must not read as the last
// word.

// ScopeActivity is one kind of work a professional does for a client, and
// whether doing it as a financial transaction brings the engagement inside the
// PMLA for that professional.
type ScopeActivity struct {
	Code    string `json:"code"`
	Label   string `json:"label"`
	Covered bool   `json:"covered"`
	Basis   string `json:"basis"`
	Note    string `json:"note"`
}

// seededActivities is the shipped catalog. Codes are stable identifiers stored
// in each entry; labels and notes are display text.
var seededActivities = []ScopeActivity{
	{Code: "property-sale", Label: "Buying or selling immovable property for the client", Covered: true,
		Basis: "listed activity (i)", Note: "A financial transaction in real property brings the engagement in."},
	{Code: "managing-client-assets", Label: "Managing client money, securities or other assets", Covered: true,
		Basis: "listed activity (ii)", Note: "Handling the client's money or securities is a covered activity."},
	{Code: "managing-accounts", Label: "Managing bank, savings or securities accounts", Covered: true,
		Basis: "listed activity (iii)", Note: "Operating or managing the client's accounts is covered."},
	{Code: "raising-company-funds", Label: "Organising contributions to create, operate or manage a company", Covered: true,
		Basis: "listed activity (iv)", Note: "Raising funds for a company's creation or operation is covered."},
	{Code: "running-trading-entities", Label: "Creating, operating, managing or buying/selling companies, LLPs or trusts", Covered: true,
		Basis: "listed activity (v)", Note: "Running or trading corporate entities or trusts for the client is covered."},
	{Code: "formation-agent", Label: "Acting as a formation agent for companies or LLPs", Covered: true,
		Basis: "formation-agent limb", Note: "Covered separately from the five financial-transaction activities."},
	{Code: "nominee-director-or-shareholder", Label: "Acting as, or arranging, a nominee director or shareholder", Covered: true,
		Basis: "formation-agent limb", Note: "Covered separately from the five financial-transaction activities."},
	{Code: "registered-office-provider", Label: "Providing a registered office or business address", Covered: true,
		Basis: "formation-agent limb", Note: "Covered separately from the five financial-transaction activities."},
	{Code: "incorporation-declaration-only", Label: "Only signing the incorporation declaration", Covered: false,
		Basis: "expressly outside", Note: "law_check: signing the incorporation declaration alone is NOT the formation-agent activity and is not covered on its own."},
	{Code: "statutory-audit", Label: "Statutory audit or assurance engagement", Covered: false,
		Basis: "not a listed activity", Note: "An audit is not one of the covered financial transactions."},
	{Code: "return-filing", Label: "Income-tax or GST return preparation and filing", Covered: false,
		Basis: "not a listed activity", Note: "Return filing is not one of the covered financial transactions."},
}

// Activities returns a copy of the shipped catalog.
func Activities() []ScopeActivity {
	out := make([]ScopeActivity, len(seededActivities))
	copy(out, seededActivities)
	return out
}

func activityByCode(code string) (ScopeActivity, bool) {
	code = strings.ToLower(strings.TrimSpace(code))
	for _, a := range seededActivities {
		if a.Code == code {
			return a, true
		}
	}
	return ScopeActivity{}, false
}

// ScopeVerdict is the answer to "does this engagement bring us inside the PMLA
// for this client?" — never a bare yes or no. It names every activity that
// decided it and carries the rule it rests on, marked unverified.
type ScopeVerdict struct {
	State      string          `json:"state"` // covered | notCovered | notAssessed | unknownActivity
	Headline   string          `json:"headline"`
	Covered    []ScopeActivity `json:"covered"`  // selected activities that are covered
	Excluded   []ScopeActivity `json:"excluded"` // selected activities that are not covered
	Unknown    []string        `json:"unknown"`  // selected codes not in the catalog
	Basis      string          `json:"basis"`
	Unverified bool            `json:"unverified"`
}

// AssessScope decides, from the activity codes selected for an engagement,
// whether client due diligence is required. An engagement is covered if ANY
// selected activity is covered — one covered activity is enough — so a mixed
// engagement (an audit plus managing the client's accounts) is correctly in.
//
// An activity code the catalog does not know is reported as unknown rather than
// silently ignored: a scope decision made by dropping inputs is exactly the kind
// of quiet wrong answer this tool must never give.
func AssessScope(codes []string) ScopeVerdict {
	v := ScopeVerdict{
		Covered:    []ScopeActivity{},
		Excluded:   []ScopeActivity{},
		Unknown:    []string{},
		Basis:      Citations.Scope.Rule,
		Unverified: true,
	}
	seen := map[string]bool{}
	for _, raw := range codes {
		code := strings.ToLower(strings.TrimSpace(raw))
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		a, ok := activityByCode(code)
		if !ok {
			v.Unknown = append(v.Unknown, raw)
			continue
		}
		if a.Covered {
			v.Covered = append(v.Covered, a)
		} else {
			v.Excluded = append(v.Excluded, a)
		}
	}

	switch {
	case len(v.Covered) > 0:
		v.State = "covered"
		v.Headline = "Covered — client due diligence and record-keeping are required for this engagement."
	case len(v.Unknown) > 0:
		v.State = "unknownActivity"
		v.Headline = "Cannot decide — one or more selected activities are not in this tool's catalog. Add them and set whether each is covered."
	case len(v.Excluded) > 0:
		v.State = "notCovered"
		v.Headline = "Not covered on the basis of the activities selected. Re-run this if the engagement changes — one covered activity would bring it in."
	default:
		v.State = "notAssessed"
		v.Headline = "Not assessed — select the activities this engagement actually involves."
	}
	return v
}
