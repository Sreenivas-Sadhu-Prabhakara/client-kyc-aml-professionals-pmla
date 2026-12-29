# Client KYC/AML for Professionals (PMLA)

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)** — free, open-source tools for small businesses in India and the Philippines.

A single-binary, offline workbench for a practising CA, CS or cost accountant who has become a **reporting entity under the Prevention of Money-laundering Act, 2002** for certain client transactions. It scopes each engagement, records client due diligence (identity, beneficial ownership, a screen against your own watchlist, a risk rating), and runs the two record-retention clocks the rules require — all as an **append-only, tamper-evident register**.

## What it does

- **Scopes the engagement first.** Client due diligence is required only for covered activities; an audit or a return filing on its own is not. The tool names the activity that decided the verdict and never gives a bare yes/no.
- **Captures identity and beneficial ownership.** Identity references stay on your machine. Beneficial owners are everyone over a threshold you set; same-name rows are folded before the test, and an incomplete cap table is flagged rather than reported as "no beneficial owner".
- **Screens a name against your own list.** The tool ships **no PEP or sanctions list**; you load your own. A non-match is reported as "not in this list", never as a clearance.
- **Rates risk** with a transparent model that is the tool's own (clearly labelled), where a PEP is never below High.
- **Runs two retention clocks** — transaction records (from the transaction) and identity records (from the later of relationship-end and account-closed) — and the combined earliest-disposal date.
- **Keeps an append-only register.** Corrections supersede, never overwrite; a `sha256` hash chain makes a quiet edit visible; the governing figures are snapshotted into each record so a later settings change cannot rewrite the past.

## Who it's for

Small practising CA / CS / CMA firms in India without a dedicated compliance desk.

## The named rules it implements

Every figure and classification is **editable in the tool** and shown as **unverified** where the source was thin. The tool stamps records and exports **DRAFT** until you confirm the editable figures.

| What | As shipped | Source (read 22 Dec 2026) |
|------|-----------|---------------------------|
| Who is covered; the five financial-transaction activities + the formation-agent roles; audit and return filing **not** covered; signing the incorporation declaration alone **not** covered | Editable activity catalog | PMLA 2002 s.2(1)(sa)(vi); notifications **S.O. 2036(E)** (3 May 2023) & **S.O. 2135(E)** (9 May 2023), as reproduced by [Taxguru](https://taxguru.in/chartered-accountant/chartered-accountants-company-secretaries-cost-accountants-pmla.html) — one secondary source |
| Beneficial-owner threshold = **more than 10%** | Editable | Not settled in the PMLA rules by the research; 10% taken from [RBI's KYC Master Direction](https://www.rbi.org.in/Scripts/BS_ViewMasDirections.aspx?id=11566) as a guide |
| Transaction-record retention = **5 years from the transaction** | Editable | [Taxguru](https://taxguru.in/chartered-accountant/chartered-accountants-company-secretaries-cost-accountants-pmla.html); exact start day not stated in the source |
| Identity-record retention = **5 years after the relationship ends or the account is closed, whichever is later** | Editable | [Taxguru](https://taxguru.in/chartered-accountant/chartered-accountants-company-secretaries-cost-accountants-pmla.html); exact start day not stated in the source |
| FIU-IND registration | Operator records their own reference; no form/portal/deadline asserted | Not settled by the research |

The scope list and figures were read from limited sources — in places a single source — on 22 December 2026, and are editable for that reason. Confirm them against the current notifications, the PMLA Maintenance of Records Rules and your Institute's AML guidance before relying on anything here.

## Install and run

One binary, Go standard library only. With Go 1.25 or later:

```sh
go build -o client-kyc-aml-professionals-pmla .
./client-kyc-aml-professionals-pmla
# or: go run .
# different port/data file:
./client-kyc-aml-professionals-pmla -addr 127.0.0.1:8137 -data ~/kyc.json
# tests:
go test ./...
```

Open `http://127.0.0.1:8080/`. It binds to loopback only unless you change `-addr`.

## Data and privacy

Everything is one JSON file at `-data`, written with owner-only (`0600`) permissions and written atomically. It holds client identity references, risk decisions and your screening list — **sensitive personal data readable only by the person who runs this tool on this machine**. Back it up by copying the file, somewhere equally protected. No identity reference ever appears in a log line or an export filename. The tool makes **no outbound network call of any kind**.

## Scope and accuracy — what it does NOT do

- It is **not legal advice** and makes nobody compliant, certified or registered.
- It ships **no PEP or sanctions list**; a non-match against your loaded list is not a clearance.
- It **does not file anything**, generate a statutory return, or contact FIU-IND or any portal. The CSV export is **this tool's own working layout**, not a prescribed form — check it against the current prescribed form before filing.
- The risk rating is **the tool's own model**, not a statutory formula.
- The hash chain makes a quiet edit *visible*; it cannot stop someone who holds the file from rewriting the whole chain.

## License

MIT — see [LICENSE](LICENSE).
