package kyc

import "strings"

// The risk rating is THIS TOOL'S OWN working model, not a statutory formula.
// There is no prescribed scoring table for a professional's client risk; a
// reporting entity sets its own risk methodology. The band below is a transparent
// default so an empty assessment is not useless, and every rating names the
// factors that produced it so the operator can see and override the reasoning.
// It is labelled as the tool's own throughout, in the UI and here.

// RiskFactor is one thing that raises a client's money-laundering risk, with the
// weight this tool's model gives it.
type RiskFactor struct {
	Code   string `json:"code"`
	Label  string `json:"label"`
	Weight string `json:"weight"` // high | medium
}

var seededFactors = []RiskFactor{
	{Code: "pep", Label: "Client or a beneficial owner is a politically-exposed person", Weight: "high"},
	{Code: "sanctions-nexus", Label: "A possible sanctions or watchlist match is unresolved", Weight: "high"},
	{Code: "high-risk-jurisdiction", Label: "Client, funds or control linked to a high-risk jurisdiction", Weight: "high"},
	{Code: "opaque-ownership", Label: "Ownership or control is complex, layered or opaque", Weight: "medium"},
	{Code: "cash-intensive", Label: "Client runs a cash-intensive business", Weight: "medium"},
	{Code: "non-face-to-face", Label: "Onboarded without meeting the client in person", Weight: "medium"},
	{Code: "adverse-media", Label: "Adverse media or reputational concern", Weight: "medium"},
	{Code: "unusual-transaction", Label: "The transaction is unusual for this client or has no clear purpose", Weight: "medium"},
}

// Factors returns a copy of the shipped risk-factor catalog.
func Factors() []RiskFactor {
	out := make([]RiskFactor, len(seededFactors))
	copy(out, seededFactors)
	return out
}

func factorByCode(code string) (RiskFactor, bool) {
	code = strings.ToLower(strings.TrimSpace(code))
	for _, f := range seededFactors {
		if f.Code == code {
			return f, true
		}
	}
	return RiskFactor{}, false
}

// RiskVerdict is the rating and the reasoning behind it. Unknown factor codes
// are surfaced, not dropped — a rating that silently ignored an input it did not
// recognise could read lower than it should.
type RiskVerdict struct {
	Rating  string       `json:"rating"` // low | medium | high
	Drivers []RiskFactor `json:"drivers"`
	Unknown []string     `json:"unknown"`
	Basis   string       `json:"basis"`
}

// RateRisk turns the selected factors into a rating. The model is deliberately
// simple and conservative: any single high-weight factor makes the client High;
// otherwise two or more medium factors make it High, one makes it Medium, none
// Low. A PEP is therefore never below High, which is the floor FATF guidance
// sets for a politically-exposed person.
func RateRisk(codes []string) RiskVerdict {
	v := RiskVerdict{
		Rating:  "low",
		Drivers: []RiskFactor{},
		Unknown: []string{},
		Basis:   "This tool's own risk model (not a statutory formula): any high factor is High; two or more medium factors are High; one medium is Medium.",
	}
	seen := map[string]bool{}
	highs, mediums := 0, 0
	for _, raw := range codes {
		code := strings.ToLower(strings.TrimSpace(raw))
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		f, ok := factorByCode(code)
		if !ok {
			v.Unknown = append(v.Unknown, raw)
			continue
		}
		v.Drivers = append(v.Drivers, f)
		if f.Weight == "high" {
			highs++
		} else {
			mediums++
		}
	}
	switch {
	case highs > 0 || mediums >= 2:
		v.Rating = "high"
	case mediums == 1:
		v.Rating = "medium"
	default:
		v.Rating = "low"
	}
	return v
}
