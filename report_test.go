package dnureport

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func sampleRows() []AggregatedRow {
	return []AggregatedRow{
		{
			Key:        AggregateKey{DirectionDelivered, "Acme GmbH", "DE123456789", "DE"},
			AmountPLN:  12345,
			Invoices:   4,
			Currencies: []string{"EUR"},
		},
		{
			Key:        AggregateKey{DirectionDelivered, "Foo Inc.", "US987654", "US"},
			AmountPLN:  67890,
			Invoices:   2,
			Currencies: []string{"USD"},
		},
		{
			Key:        AggregateKey{DirectionAcquired, "Stripe", "IE6388047V", "IE"},
			AmountPLN:  5500,
			Invoices:   12,
			Currencies: []string{"EUR"},
		},
	}
}

const expectedReport = `# DNU-R draft report for 2025
# Generated: 2026-05-08T14:32:00Z
# NOTE: the "service_code" column must be filled in manually.
# Service codes (annex 1, part A of the DNU-R guidance — Polish wording preserved):
{{SERVICE_CODES}}#
# Row format: service_code;country_code;amount_pln;processing_share;# counterparty (VAT-ID) — invoice_count, currencies: ...

## Dział 1 — Usługi dostarczone nierezydentom (services delivered to non-residents)
???;DE;12345;;# Acme GmbH (DE123456789) — 4 invoices, currencies: EUR
???;US;67890;;# Foo Inc. (US987654) — 2 invoices, currencies: USD

## Dział 2 — Usługi nabyte od nierezydentów (services acquired from non-residents)
???;IE;5500;;# Stripe (IE6388047V) — 12 invoices, currencies: EUR
`

func TestWriteReport_Golden(t *testing.T) {
	var buf bytes.Buffer
	now := time.Date(2026, 5, 8, 14, 32, 0, 0, time.UTC)
	if err := WriteReport(&buf, 2025, sampleRows(), now); err != nil {
		t.Fatalf("WriteReport: %v", err)
	}

	var codes strings.Builder
	for _, sc := range ServiceCodes {
		codes.WriteString("#   ")
		codes.WriteString(sc.Code)
		codes.WriteString(" — ")
		codes.WriteString(sc.Description)
		codes.WriteString("\n")
	}

	want := strings.Replace(expectedReport, "{{SERVICE_CODES}}", codes.String(), 1)

	got := buf.String()
	if got != want {
		t.Errorf("report mismatch\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestWriteReport_EmptySections(t *testing.T) {
	var buf bytes.Buffer
	now := time.Date(2026, 5, 8, 14, 32, 0, 0, time.UTC)
	if err := WriteReport(&buf, 2025, nil, now); err != nil {
		t.Fatalf("WriteReport: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "## Dział 1 — Usługi dostarczone nierezydentom (services delivered to non-residents)\n# (no transactions)\n") {
		t.Error("missing placeholder for empty Dział 1")
	}
	if !strings.Contains(out, "## Dział 2 — Usługi nabyte od nierezydentów (services acquired from non-residents)\n# (no transactions)\n") {
		t.Error("missing placeholder for empty Dział 2")
	}
}

func TestPluralInvoices(t *testing.T) {
	cases := map[int]string{
		1: "1 invoice", 2: "2 invoices", 0: "0 invoices", 12: "12 invoices",
	}
	for n, want := range cases {
		if got := pluralInvoices(n); got != want {
			t.Errorf("pluralInvoices(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestIsValidCountryAndLookup(t *testing.T) {
	if !IsValidCountry("DE") {
		t.Error("DE should be a known ISO-2 code")
	}
	if !IsValidCountry(" us ") {
		t.Error("US with whitespace should be recognised")
	}
	if IsValidCountry("ZZ") {
		t.Error("ZZ should not be recognised")
	}
	if LookupCountryName("DE") != "Niemcy" {
		t.Errorf("LookupCountryName(DE) = %q", LookupCountryName("DE"))
	}
	if LookupCountryName("ZZ") != "" {
		t.Error("LookupCountryName(ZZ) should be empty")
	}
}
