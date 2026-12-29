package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sreenivas-sadhu-prabhakara/client-kyc-aml-professionals-pmla/internal/kyc"
)

func testServer(t *testing.T) *httptest.Server {
	t.Helper()
	store := tempStore(t)
	return httptest.NewServer(NewServer(store, fstest.MapFS{}))
}

func do(t *testing.T, srv *httptest.Server, method, path string, body any) (*http.Response, []byte) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, srv.URL+path, rdr)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp, out
}

func TestAppendAndReadBack(t *testing.T) {
	srv := testServer(t)
	defer srv.Close()

	draft := kyc.Draft{ClientID: "C-1", ClientName: "Acme Trading LLP", ClientType: "entity",
		Activities: []string{"managing-accounts", "statutory-audit"}, TransactionDate: "2026-04-01",
		Owners: []kyc.OwnerInput{{Name: "P", Ownership: "60"}, {Name: "Q", Ownership: "40"}}}
	resp, out := do(t, srv, "POST", "/api/record", draft)
	if resp.StatusCode != 200 {
		t.Fatalf("append failed: %d %s", resp.StatusCode, out)
	}

	resp, out = do(t, srv, "GET", "/api/records", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("records: %d %s", resp.StatusCode, out)
	}
	var rr recordsResponse
	if err := json.Unmarshal(out, &rr); err != nil {
		t.Fatal(err)
	}
	if len(rr.Records) != 1 {
		t.Fatalf("want 1 record, got %d", len(rr.Records))
	}
	cr := rr.Records[0]
	if cr.Scope.State != "covered" {
		t.Fatalf("scope must be covered (managing accounts), got %q", cr.Scope.State)
	}
	if len(cr.Owners.Beneficial) != 2 {
		t.Fatalf("both 40%% and 60%% holders are beneficial owners, got %+v", cr.Owners.Beneficial)
	}
	if !rr.Draft {
		t.Fatal("an unconfirmed register must report draft")
	}
}

// A decimal comma in an ownership field must be refused by the API with a clear
// message, not silently reinterpreted (trap 25).
func TestAppendRefusesDecimalComma(t *testing.T) {
	srv := testServer(t)
	defer srv.Close()
	draft := kyc.Draft{ClientID: "C-1", ClientName: "Acme", ClientType: "entity",
		Owners: []kyc.OwnerInput{{Name: "P", Ownership: "10,5"}}}
	resp, out := do(t, srv, "POST", "/api/record", draft)
	if resp.StatusCode == 200 {
		t.Fatal("a decimal comma in ownership must be refused")
	}
	if !strings.Contains(string(out), "comma") {
		t.Fatalf("the error should explain the comma, got %s", out)
	}
}

func TestScreenEndpoint(t *testing.T) {
	srv := testServer(t)
	defer srv.Close()
	// empty list -> not a clearance
	resp, out := do(t, srv, "GET", "/api/screen?name=Jane+Doe", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("screen: %d %s", resp.StatusCode, out)
	}
	var sr kyc.ScreenResult
	json.Unmarshal(out, &sr)
	if sr.State != "noList" {
		t.Fatalf("screening against the empty default list must be noList, got %q", sr.State)
	}
	// add a watch, then a match
	do(t, srv, "POST", "/api/watch", kyc.WatchEntry{Name: "Jane Doe", Category: "PEP"})
	_, out = do(t, srv, "GET", "/api/screen?name=jane+doe", nil)
	json.Unmarshal(out, &sr)
	if sr.State != "matched" {
		t.Fatalf("a loaded name must match, got %q", sr.State)
	}
}

func TestExportEndpointDraftBanner(t *testing.T) {
	srv := testServer(t)
	defer srv.Close()
	do(t, srv, "POST", "/api/record", kyc.Draft{ClientID: "C-1", ClientName: "Acme", ClientType: "entity",
		Activities: []string{"managing-accounts"}, TransactionDate: "2026-04-01"})
	resp, out := do(t, srv, "GET", "/api/export.csv", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("export: %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Disposition"); !strings.Contains(ct, "kyc-register.csv") {
		t.Fatalf("export filename must be generic, got %q", ct)
	}
	if !strings.Contains(string(out), "DRAFT") || !strings.Contains(string(out), "OWN WORKING LAYOUT") {
		t.Fatal("export must carry the DRAFT and own-layout banner")
	}
}

func TestRetentionEndpoint(t *testing.T) {
	srv := testServer(t)
	defer srv.Close()
	resp, out := do(t, srv, "GET", "/api/retention?txn=2026-03-15&asOf=2027-01-01", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("retention: %d %s", resp.StatusCode, out)
	}
	var rs kyc.RetentionStatus
	json.Unmarshal(out, &rs)
	if rs.Transaction.KeepUntil.String() != "2031-03-15" {
		t.Fatalf("transaction keep-until wrong: %s", rs.Transaction.KeepUntil)
	}
	if rs.State != "incomplete" {
		t.Fatalf("with no relationship-end the overall state is incomplete, got %q", rs.State)
	}
}
