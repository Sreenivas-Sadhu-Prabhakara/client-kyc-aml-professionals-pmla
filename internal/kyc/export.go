package kyc

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// The exported layout lives in THIS ONE FILE and nowhere else. It is this tool's
// own working layout for carrying a client due-diligence summary into a
// spreadsheet — it is NOT a prescribed FIU-IND return, register or payer export,
// and there is no claim that its columns match any published form. Check it
// against the current prescribed form before filing anything with it. The banner
// rows at the top of the file say the same thing, and the DRAFT marker is set
// whenever the editable figures have not been confirmed.

// registerColumns is the header row. Add to the end only; never reorder.
var registerColumns = []string{
	"seq", "client_ref", "client_name", "client_type",
	"scope_state", "covered_activities",
	"risk_rating", "risk_drivers", "pep_declared",
	"beneficial_owners", "ownership_total_pct", "ownership_complete",
	"id_type", "id_ref",
	"relationship_start", "transaction_date", "relationship_end", "account_closed",
	"transaction_keep_until", "identity_keep_until", "dispose_from", "retention_state",
	"recorded_at", "snapshot_bo_threshold_pct", "snapshot_txn_years", "snapshot_identity_years",
}

// WriteRegisterCSV writes the live records as CSV, worst risk first, behind a
// banner that names the layout as the tool's own and marks it DRAFT when the
// figures are unconfirmed.
func WriteRegisterCSV(w io.Writer, r *Register, asOf Date, draft bool) error {
	cw := csv.NewWriter(w)
	status := "CONFIRMED-FIGURES"
	if draft {
		status = "DRAFT — editable figures NOT confirmed against current rules"
	}
	banner := [][]string{
		{"# Open MSME — Client KYC/AML for professionals (PMLA)"},
		{"# THIS IS THIS TOOL'S OWN WORKING LAYOUT, not a prescribed FIU-IND form, return or register."},
		{"# Check the columns against the current prescribed form before filing anything."},
		{"# Status: " + status},
		{"# As of: " + asOf.String()},
		{"# Retention dates are kept-until (inclusive); dispose_from is the later of both clocks."},
	}
	for _, row := range banner {
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	if err := cw.Write(registerColumns); err != nil {
		return err
	}
	for _, cr := range r.CurrentRecords(asOf) {
		e := cr.Entry
		owners := make([]string, 0, len(cr.Owners.Beneficial))
		for _, o := range cr.Owners.Beneficial {
			owners = append(owners, fmt.Sprintf("%s=%s%%", o.Name, FormatBps(o.OwnershipBps)))
		}
		drivers := make([]string, 0, len(cr.Risk.Drivers))
		for _, d := range cr.Risk.Drivers {
			drivers = append(drivers, d.Code)
		}
		covered := make([]string, 0, len(cr.Scope.Covered))
		for _, a := range cr.Scope.Covered {
			covered = append(covered, a.Code)
		}
		row := []string{
			strconv.Itoa(e.Seq), e.ClientID, e.ClientName, e.ClientType,
			cr.Scope.State, strings.Join(covered, "; "),
			cr.Risk.Rating, strings.Join(drivers, "; "), boolField(e.PEPDeclared),
			strings.Join(owners, "; "), FormatBps(cr.Owners.TotalBps) + "%", boolField(cr.Owners.Complete),
			e.IDType, e.IDRef,
			e.RelationshipStart.String(), e.TransactionDate.String(), e.RelationshipEnd.String(), e.AccountClosed.String(),
			cr.Retention.Transaction.KeepUntil.String(), cr.Retention.Identity.KeepUntil.String(), cr.Retention.DisposeFrom.String(), cr.Retention.State,
			e.RecordedAt, FormatBps(e.Snap.BOThresholdBps) + "%", strconv.Itoa(e.Snap.TxnRetentionYears), strconv.Itoa(e.Snap.IdentityRetentionYears),
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// ReadWatchlistCSV reads the operator's own screening list. The first column is
// the name; optional columns are category, source and note. A header row naming
// the first column "name" is skipped if present. A blank-name row is skipped
// with a warning rather than failing the whole file.
func ReadWatchlistCSV(r io.Reader) ([]WatchEntry, []string, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, nil, fmt.Errorf("that file is not readable as CSV: %w", err)
	}
	out := []WatchEntry{}
	warnings := []string{}
	for i, row := range rows {
		if len(row) == 0 {
			continue
		}
		name := strings.TrimSpace(row[0])
		if i == 0 && strings.EqualFold(name, "name") {
			continue // header
		}
		if strings.HasPrefix(name, "#") {
			continue // comment/banner line
		}
		if name == "" {
			warnings = append(warnings, fmt.Sprintf("line %d: no name, skipped", i+1))
			continue
		}
		e := WatchEntry{Name: name}
		if len(row) > 1 {
			e.Category = strings.TrimSpace(row[1])
		}
		if len(row) > 2 {
			e.Source = strings.TrimSpace(row[2])
		}
		if len(row) > 3 {
			e.Note = strings.TrimSpace(row[3])
		}
		out = append(out, e)
		if len(out) >= MaxWatchlist {
			warnings = append(warnings, fmt.Sprintf("stopped at %d names, the most this tool keeps", MaxWatchlist))
			break
		}
	}
	return out, warnings, nil
}
