package dnureport

import (
	"fmt"
	"io"
	"strings"
	"time"
)

// servicePlaceholder is written as the service-code column for every
// row. The user replaces it manually after consulting the codes list
// printed at the top of the report.
const servicePlaceholder = "???"

// WriteReport renders rows into the human-editable DNU-R draft. The
// output is UTF-8 plain text; year is used in the header. now controls
// the "Generated" timestamp — pass time.Now() in production and a fixed
// value in tests for deterministic output.
//
// Section labels and the service-code list keep their official Polish
// wording (from the GUS DNU-R form annexes) because users transcribe
// them verbatim into the Polish reporting portal; the surrounding
// metadata, column headers and inline comments are in English.
func WriteReport(w io.Writer, year int, rows []AggregatedRow, now time.Time) error {
	bw := &errWriter{w: w}

	bw.printf("# DNU-R draft report for %d\n", year)
	bw.printf("# Generated: %s\n", now.UTC().Format(time.RFC3339))
	bw.printf("# NOTE: the \"service_code\" column must be filled in manually.\n")
	bw.printf("# Service codes (annex 1, part A of the DNU-R guidance — Polish wording preserved):\n")
	for _, sc := range ServiceCodes {
		bw.printf("#   %s — %s\n", sc.Code, sc.Description)
	}
	bw.printf("#\n")
	bw.printf("# Row format: service_code;country_code;amount_pln;processing_share;# counterparty (VAT-ID) — invoice_count, currencies: ...\n")
	bw.printf("\n")

	writeSection(bw, "## Dział 1 — Usługi dostarczone nierezydentom (services delivered to non-residents)", filterByDirection(rows, DirectionDelivered))
	bw.printf("\n")
	writeSection(bw, "## Dział 2 — Usługi nabyte od nierezydentów (services acquired from non-residents)", filterByDirection(rows, DirectionAcquired))

	return bw.err
}

func writeSection(bw *errWriter, header string, rows []AggregatedRow) {
	bw.printf("%s\n", header)
	if len(rows) == 0 {
		bw.printf("# (no transactions)\n")
		return
	}
	for _, row := range rows {
		bw.printf("%s;%s;%d;;# %s\n",
			servicePlaceholder,
			row.Key.Country,
			row.AmountPLN,
			rowComment(row),
		)
	}
}

func rowComment(row AggregatedRow) string {
	name := row.Key.Counterparty
	if name == "" {
		name = "(no counterparty name)"
	}
	nip := row.Key.CounterpartyNIP
	if nip == "" {
		nip = "no VAT-ID"
	}
	currencies := "none"
	if len(row.Currencies) > 0 {
		currencies = strings.Join(row.Currencies, ", ")
	}
	return fmt.Sprintf("%s (%s) — %s, currencies: %s",
		name, nip, pluralInvoices(row.Invoices), currencies)
}

func pluralInvoices(n int) string {
	if n == 1 {
		return "1 invoice"
	}
	return fmt.Sprintf("%d invoices", n)
}

func filterByDirection(rows []AggregatedRow, dir Direction) []AggregatedRow {
	out := make([]AggregatedRow, 0, len(rows))
	for _, r := range rows {
		if r.Key.Direction == dir {
			out = append(out, r)
		}
	}
	return out
}

// errWriter wraps io.Writer to capture the first error, mirroring the
// pattern in the standard library so we don't have to check after each
// fmt.Fprintf.
type errWriter struct {
	w   io.Writer
	err error
}

func (e *errWriter) printf(format string, args ...any) {
	if e.err != nil {
		return
	}
	_, e.err = fmt.Fprintf(e.w, format, args...)
}
