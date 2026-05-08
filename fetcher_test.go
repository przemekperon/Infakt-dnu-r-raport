package dnureport

import (
	"context"
	"errors"
	"testing"

	infakt "github.com/przemekperon/infakt-go-sdk"
)

type fakeSalesLister struct {
	pages [][]infakt.Invoice
	total int
	calls []infakt.InvoiceListOptions
	err   error
	idx   int
}

func (f *fakeSalesLister) List(_ context.Context, opts *infakt.InvoiceListOptions) ([]infakt.Invoice, *infakt.MetaInfo, error) {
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

func TestFetchSalesTransactions_FiltersAndPaginates(t *testing.T) {
	page1 := []infakt.Invoice{
		{
			Number: "FV/1", Currency: "EUR", InvoiceDate: "2025-03-01",
			NetPrice: 100000, ClientCompanyName: "Acme GmbH",
			ClientCountry: "DE", ClientTaxCode: "DE123",
			ClientBusinessActivityKind: "other_business",
		},
		{
			// PL — skipped (resident)
			Number: "FV/2", Currency: "PLN", InvoiceDate: "2025-03-02",
			NetPrice: 50000, ClientCompanyName: "Polska Spółka",
			ClientCountry: "PL", ClientBusinessActivityKind: "other_business",
		},
		{
			// private_person — skipped
			Number: "FV/3", Currency: "EUR", InvoiceDate: "2025-03-03",
			NetPrice: 20000, ClientFirstName: "Jan", ClientLastName: "Kowalski",
			ClientCountry: "DE", ClientBusinessActivityKind: "private_person",
		},
		{
			// proforma — skipped
			Number: "PF/1", Kind: "proforma", Currency: "EUR",
			InvoiceDate: "2025-03-04", NetPrice: 30000,
			ClientCompanyName: "Foo SA", ClientCountry: "FR",
			ClientBusinessActivityKind: "other_business",
		},
	}
	page2 := []infakt.Invoice{
		{
			Number: "FV/5", Currency: "USD", InvoiceDate: "2025-04-01",
			NetPrice: 50000, ClientFirstName: "John", ClientLastName: "Doe",
			ClientCountry: "US", ClientTaxCode: "US987",
			ClientBusinessActivityKind: "self_employed",
		},
	}
	svc := &fakeSalesLister{pages: [][]infakt.Invoice{page1, page2}, total: 5}

	got, err := FetchSalesTransactions(context.Background(), svc, 2025)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 transactions, got %d", len(got))
	}

	if got[0].Counterparty != "Acme GmbH" || got[0].Country != "DE" {
		t.Errorf("first transaction: %#v", got[0])
	}
	if got[0].NetAmount != 1000.0 {
		t.Errorf("NetAmount: expected 1000.0, got %v", got[0].NetAmount)
	}
	if got[1].Counterparty != "John Doe" || got[1].Country != "US" {
		t.Errorf("second transaction: %#v", got[1])
	}
}

func TestFetchSalesTransactions_NilService(t *testing.T) {
	if _, err := FetchSalesTransactions(context.Background(), nil, 2025); err == nil {
		t.Error("expected error for nil service")
	}
}

func TestFetchSalesTransactions_BadYear(t *testing.T) {
	svc := &fakeSalesLister{}
	if _, err := FetchSalesTransactions(context.Background(), svc, 0); err == nil {
		t.Error("expected error for invalid year")
	}
}

func TestFetchSalesTransactions_PropagatesError(t *testing.T) {
	want := errors.New("boom")
	svc := &fakeSalesLister{err: want}
	_, err := FetchSalesTransactions(context.Background(), svc, 2025)
	if err == nil || !errors.Is(err, want) {
		t.Errorf("expected error wrapping %v, got %v", want, err)
	}
}

func TestFetchSalesTransactions_BadDate(t *testing.T) {
	page := []infakt.Invoice{{
		Number: "FV/X", Currency: "EUR", InvoiceDate: "not-a-date",
		NetPrice: 100, ClientCompanyName: "X", ClientCountry: "DE",
	}}
	svc := &fakeSalesLister{pages: [][]infakt.Invoice{page}, total: 1}
	if _, err := FetchSalesTransactions(context.Background(), svc, 2025); err == nil {
		t.Error("expected error for unparseable date")
	}
}
