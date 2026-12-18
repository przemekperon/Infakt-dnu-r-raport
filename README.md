# infakt-dnu-r-raport

[![CI](https://github.com/przemekperon/infakt-dnu-r-raport/actions/workflows/ci.yml/badge.svg)](https://github.com/przemekperon/infakt-dnu-r-raport/actions/workflows/ci.yml)
[![govulncheck](https://github.com/przemekperon/infakt-dnu-r-raport/actions/workflows/govulncheck.yml/badge.svg)](https://github.com/przemekperon/infakt-dnu-r-raport/actions/workflows/govulncheck.yml)
[![CodeQL](https://github.com/przemekperon/infakt-dnu-r-raport/actions/workflows/codeql.yml/badge.svg)](https://github.com/przemekperon/infakt-dnu-r-raport/actions/workflows/codeql.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/przemekperon/infakt-dnu-r-raport.svg)](https://pkg.go.dev/github.com/przemekperon/infakt-dnu-r-raport)

A Go CLI that turns foreign invoices stored in [inFakt](https://www.infakt.pl/) and NBP reference exchange rates into a draft text file ready to be transcribed into the Polish GUS **DNU-R** form (annual statement of services exchanged with non-residents).

## What it is

## Related projects

- [infakt-go-sdk](https://github.com/przemekperon/infakt-go-sdk) - Go client for the inFakt API used by this tool.
- [nbp-exchange-rates-golang](https://github.com/przemekperon/nbp-exchange-rates-golang) - Go client for NBP exchange rates used by this tool.

DNU-R is the yearly GUS report on services exchanged with non-residents, mandatory for Polish businesses whose **deliveries** or **acquisitions** of services to/from non-residents exceed **PLN 2,000,000** per year.

`infakt-dnu-r-raport`:

- pulls sales and cost invoices from your inFakt account for a given calendar year,
- discards Polish-resident invoices and invoices issued to private individuals,
- converts net amounts to PLN using the NBP table A average rate from the business day **preceding** the invoice issue date (D-1, with fallback to the previous business day),
- groups the result by counterparty + country pair,
- writes a `report-{YEAR}.txt` file with rows ready to be typed into the GUS reporting portal.

The tool **does not submit** anything to GUS — it produces a worksheet you fill in (the DNU-R service code) and transcribe yourself.

## Requirements

- Go **1.24+** (matches `go.mod`)
- inFakt API key — passed via `INFAKT_API_KEY` env var or the `-api-key` flag
- API key scopes:
  - `api:invoices:read` — to read sales invoices,
  - `api:costs:read` — to read cost invoices

The only runtime dependencies are the author's own Go modules: [`infakt-go-sdk`](https://github.com/przemekperon/infakt-go-sdk) (v1.0.1) and [`nbp-exchange-rates-golang`](https://github.com/przemekperon/nbp-exchange-rates-golang).

## Installation

The simplest path is `go install` (the binary lands in `$GOBIN`, usually `~/go/bin`):

```bash
go install github.com/przemekperon/infakt-dnu-r-raport/cmd/dnu-r-raport@latest
```

Or build from source:

```bash
git clone https://github.com/przemekperon/infakt-dnu-r-raport.git
cd infakt-dnu-r-raport
go build ./cmd/dnu-r-raport
```

## Usage

```bash
export INFAKT_API_KEY=...

# Defaults: previous calendar year, output file report-{YEAR}.txt
dnu-r-raport

# Specific reporting year
dnu-r-raport -year 2025

# Custom output path
dnu-r-raport -year 2025 -output ./reports/dnu-r-2025.txt

# API key as a flag instead of an env var
dnu-r-raport -year 2025 -api-key sk_live_...

# Different API base URL (e.g. a staging/sandbox or test mock)
dnu-r-raport -year 2025 -base-url https://api.infakt.test
```

Full flag reference:

| Flag | Default | Description |
|---|---|---|
| `-year` | current year minus 1 | DNU-R reporting year |
| `-api-key` | value of `INFAKT_API_KEY` | inFakt API key; the flag takes precedence over the env var |
| `-output` | `report-{YEAR}.txt` | output file path |
| `-base-url` | `https://api.infakt.pl` | inFakt API base URL |

Logs are written to `stderr` in English. Exit codes: `0` — success, `1` — configuration error (e.g. missing API key), `2` — runtime error (network, API, NBP, file I/O).

## Output format

The generated `report-{YEAR}.txt` starts with the DNU-R service-code list (annex 1, part A — Polish wording preserved verbatim because users transcribe it 1:1 into the GUS portal) and contains two sections — Dział 1 (services delivered to non-residents) and Dział 2 (services acquired from non-residents). Each row is a single aggregate over a **(counterparty, country)** pair.

```text
# DNU-R draft report for 2025
# Generated: 2026-05-08T14:32:00Z
# NOTE: the "service_code" column must be filled in manually.
# Service codes (annex 1, part A of the DNU-R guidance — Polish wording preserved):
#   150 — Usługi uszlachetniania
#   276 — Usługi w zakresie programowania komputerowego
#   ... (full list inlined in the file)
#
# Row format: service_code;country_code;amount_pln;processing_share;# counterparty (VAT-ID) — invoice_count, currencies: ...

## Dział 1 — Usługi dostarczone nierezydentom (services delivered to non-residents)
???;DE;128450;;# Acme GmbH (DE123456789) — 4 invoices, currencies: EUR
???;US;356720;;# Foo Inc. (US-EIN-12-3456789) — 12 invoices, currencies: USD

## Dział 2 — Usługi nabyte od nierezydentów (services acquired from non-residents)
???;IE;5500;;# Stripe Technology Europe Limited (IE6388047V) — 12 invoices, currencies: EUR
???;US;9230;;# GitHub, Inc. (no VAT-ID) — 12 invoices, currencies: USD
```

A more complete example is at [`examples/sample-report-2025.txt`](examples/sample-report-2025.txt).

Things worth knowing:

- The `service_code` column is `???` everywhere — replace it manually with the right code from the list at the top of the report (split a row by hand if a single counterparty was billed for services of different types).
- `amount_pln` values are **whole złotys** (rounded mathematically with `math.Round`) and **net of VAT**.
- `processing_share` is empty — only relevant for processing services (code 150) per the GUS guidance.
- Comments after `#` are informational and do **not** go into the GUS form — they only help verify what each row aggregates.
- Rows are sorted by Dział (1 before 2), then by country code, then by counterparty name.

## How it works

- **Sales invoices** — pulled through [`infakt-go-sdk`](https://github.com/przemekperon/infakt-go-sdk) (paginated, 100 records per page). Filter: client country is non-empty and not `PL`; `client_business_activity_kind == "private_person"` and proformas (`kind == "proforma"`) are skipped. Direction: **DirectionDelivered** (Dział 1).
- **Cost invoices** — pulled through the [`infakt-go-sdk`](https://github.com/przemekperon/infakt-go-sdk) `CostInvoices` service (`GET /v3/documents/costs.json`, paginated, 100 records per page). Foreign suppliers are detected by the **two-letter VAT-EU prefix** in `seller_tax_code` (e.g. `DE262851304` → DE, `IE6388047V` → IE, `EL...` → GR, `XI...` → GB). Suppliers with no prefix or a `PL` prefix are treated as Polish residents and skipped. Direction: **DirectionAcquired** (Dział 2). If the endpoint returns **HTTP 404, 401 or 403**, the tool logs a warning to `stderr` and continues with a sales-only report.
- **NBP rates** — through [`nbp-exchange-rates-golang`](https://github.com/przemekperon/nbp-exchange-rates-golang) using **table A** (average rates) on the business day **preceding** the invoice issue date (D-1). If D-1 was a weekend, public holiday, or any non-publication day, the lookup walks back day by day for **up to 10 days**. PLN invoices skip NBP entirely and use a rate of `1.0`.
- **Aggregation** — transactions are grouped by the tuple `(direction, counterparty name, VAT-ID, country)`. This guarantees one row per counterparty in the output, which makes it easier to assign a DNU-R service code by hand (the right code usually depends on the kind of service rather than the country).
- **Rounding to whole PLN** — the PLN sum is rounded once per aggregate (`math.Round`), not per invoice.
- **Concurrent fetching** — sales and costs are fetched in parallel goroutines; the per-invoice NBP lookups are sequential (the call count for a year of invoices stays modest, and NBP publishes table A only once per business day).

## Caveats

- **DNU-R service codes are not auto-detected.** The data exposed by inFakt is not enough to map an invoice to a specific code from annex 1 part A — that is why the report uses `???` placeholders and groups results **per counterparty** rather than only per country.
- **Cost-invoices endpoint may be inaccessible.** The cost-invoices listing is gated by the `api:costs:read` scope and is not exposed on every inFakt plan; on `404`, `401` or `403` the tool prints a warning and produces a **Dział 1-only** report. Other HTTP errors (e.g. 500) abort the run with a clear message.
- **Reporting threshold: PLN 2,000,000 per year.** After the report is written, the tool prints to `stderr` totals for Dział 1 and Dział 2 plus a note on whether the threshold was crossed — useful when verifying whether DNU-R is actually mandatory in your case.
- **The tool does not submit to GUS.** It only produces a worksheet that the user enters into the GUS reporting portal manually. Responsibility for the correctness of the submitted data is on the user.
- **No persistence or caching.** Every run fetches fresh data from inFakt and NBP; there is no local database and no rate cache between runs.

## Development

```bash
go build ./...
go test ./...
go vet ./...
golangci-lint run ./...
```

The repository is wired up with GitHub Actions:

- **CI** — `go-version` × `os` matrix (Ubuntu, Windows × Go 1.24, 1.25) plus a macOS cross-compile job. Runs `go build`, `go test -race -cover`, `go vet`, and `golangci-lint`.
- **CodeQL** — static analysis for security findings.
- **govulncheck** — checks Go module dependencies against the known-CVE database.

The library package `dnureport` (files at the repo root) is documented with godoc and can be embedded as a library — see [pkg.go.dev](https://pkg.go.dev/github.com/przemekperon/infakt-dnu-r-raport).

## License

MIT.

## Disclaimer

`infakt-dnu-r-raport` is an **independent helper tool**, unaffiliated with GUS or inFakt. The generated file is a draft based on inFakt account data and NBP rates — before transcribing it into the reporting portal, the user is responsible for verifying the amounts, the chosen service codes, and the completeness of the counterparty list. The author accepts no responsibility for errors in DNU-R submissions filed with GUS.
