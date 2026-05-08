package dnureport

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"testing"

	infakt "github.com/przemekperon/infakt-go-sdk"
)

func ptr[T any](v T) *T { return &v }

type fakeCostLister struct {
	pages [][]infakt.CostInvoice
	total int
	calls []infakt.CostInvoiceListOptions
	err   error
	idx   int
}

func (f *fakeCostLister) List(_ context.Context, opts *infakt.CostInvoiceListOptions) ([]infakt.CostInvoice, *infakt.MetaInfo, error) {
	if f.err != nil {
		return nil, nil, f.err
	}
	if opts != nil {
		f.calls = append(f.calls, *opts)
	}
	if f.idx >= len(f.pages) {
		return nil, &infakt.MetaInfo{TotalCount: f.total}, nil
	}
	page := f.pages[f.idx]
	f.idx++
	return page, &infakt.MetaInfo{TotalCount: f.total}, nil
}

func TestFetchCostTransactions_FiltersAndMaps(t *testing.T) {
	page := []infakt.CostInvoice{
		{
			UUID: "u-1", Number: "nc-1", Currency: "EUR", NetPrice: ptr(57500),
			IssueDate:     "2025-02-04",
			SellerName:    ptr("netcup GmbH"),
			SellerTaxCode: ptr("DE262851304"),
		},
		{
			// Polish supplier — skipped
			UUID: "u-2", Number: "PL/1", Currency: "PLN", NetPrice: ptr(50000),
			IssueDate:     "2025-03-01",
			SellerName:    ptr("OVH Sp. z o.o."),
			SellerTaxCode: ptr("8992520556"),
		},
		{
			// EL → GR mapping
			UUID: "u-3", Number: "EL/1", Currency: "EUR", NetPrice: ptr(10000),
			IssueDate:     "2025-04-01",
			SellerName:    ptr("Greek supplier"),
			SellerTaxCode: ptr("EL123456789"),
		},
	}
	svc := &fakeCostLister{pages: [][]infakt.CostInvoice{page}, total: 3}

	logger := log.New(io.Discard, "", 0)
	got, err := FetchCostTransactions(context.Background(), svc, 2025, logger)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 transactions, got %d", len(got))
	}
	if got[0].Country != "DE" || got[0].Counterparty != "netcup GmbH" {
		t.Errorf("transaction [0] mismatch: %#v", got[0])
	}
	if got[0].NetAmount != 575.0 {
		t.Errorf("NetAmount[0]: expected 575.0, got %v", got[0].NetAmount)
	}
	if got[1].Country != "GR" {
		t.Errorf("EL VAT prefix should map to GR, got %q", got[1].Country)
	}
	if got[0].Direction != DirectionAcquired {
		t.Errorf("expected DirectionAcquired, got %v", got[0].Direction)
	}

	if len(svc.calls) == 0 {
		t.Fatal("expected at least one List call")
	}
	if svc.calls[0].DateFrom != "2025-01-01" || svc.calls[0].DateTo != "2025-12-31" {
		t.Errorf("date filters: %+v", svc.calls[0])
	}
}

func TestFetchCostTransactions_404Skips(t *testing.T) {
	svc := &fakeCostLister{err: &infakt.ErrorResponse{StatusCode: http.StatusNotFound}}

	logger := log.New(io.Discard, "", 0)
	got, err := FetchCostTransactions(context.Background(), svc, 2025, logger)
	if err != nil {
		t.Fatalf("404 must not error: %v", err)
	}
	if got != nil {
		t.Errorf("expected nil, got %v", got)
	}
}

func TestFetchCostTransactions_403Skips(t *testing.T) {
	svc := &fakeCostLister{err: &infakt.ErrorResponse{StatusCode: http.StatusForbidden}}

	logger := log.New(io.Discard, "", 0)
	got, err := FetchCostTransactions(context.Background(), svc, 2025, logger)
	if err != nil {
		t.Fatalf("403 must not error: %v", err)
	}
	if got != nil {
		t.Errorf("expected nil, got %v", got)
	}
}

func TestFetchCostTransactions_500Errors(t *testing.T) {
	svc := &fakeCostLister{err: &infakt.ErrorResponse{StatusCode: http.StatusInternalServerError}}

	logger := log.New(io.Discard, "", 0)
	if _, err := FetchCostTransactions(context.Background(), svc, 2025, logger); err == nil {
		t.Error("expected error for HTTP 500")
	}
}

func TestFetchCostTransactions_PropagatesGenericError(t *testing.T) {
	want := errors.New("boom")
	svc := &fakeCostLister{err: want}
	logger := log.New(io.Discard, "", 0)
	_, err := FetchCostTransactions(context.Background(), svc, 2025, logger)
	if err == nil || !errors.Is(err, want) {
		t.Errorf("expected error wrapping %v, got %v", want, err)
	}
}

func TestFetchCostTransactions_NilService(t *testing.T) {
	logger := log.New(io.Discard, "", 0)
	if _, err := FetchCostTransactions(context.Background(), nil, 2025, logger); err == nil {
		t.Error("expected error for nil service")
	}
}

func TestCountryFromVATID(t *testing.T) {
	cases := []struct {
		nip  string
		want string
		isOK bool
	}{
		{"DE262851304", "DE", true},
		{"IE6388047V", "IE", true},
		{"EL123456789", "GR", true},
		{"XI123456789", "GB", true},
		{"PL5252822767", "", false},
		{"5252822767", "", false}, // Polish without prefix
		{"", "", false},
		{"  de262  ", "DE", true},
	}
	for _, c := range cases {
		got, ok := countryFromVATID(c.nip)
		if got != c.want || ok != c.isOK {
			t.Errorf("countryFromVATID(%q) = (%q, %v), expected (%q, %v)", c.nip, got, ok, c.want, c.isOK)
		}
	}
}
