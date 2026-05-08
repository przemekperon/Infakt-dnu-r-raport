package dnureport

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"testing"
)

func ptr[T any](v T) *T { return &v }

func TestFetchCostTransactions_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-inFakt-ApiKey") != "secret" {
			http.Error(w, "no key", http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/v3/documents/costs.json" {
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusNotFound)
			return
		}
		q := r.URL.Query()
		if q.Get("q[issue_date_gteq]") != "2025-01-01" || q.Get("q[issue_date_lteq]") != "2025-12-31" {
			http.Error(w, "bad filters", http.StatusBadRequest)
			return
		}

		resp := costListResponse{
			Entities: []CostInvoice{
				{
					UUID: "u-1", Number: "nc-1", Currency: "EUR", NetPrice: ptr(57500),
					IssueDate:     "2025-02-04",
					SellerName:    ptr("netcup GmbH"),
					SellerTaxCode: ptr("DE262851304"),
				},
				{
					UUID: "u-2", Number: "PL/1", Currency: "PLN", NetPrice: ptr(50000),
					IssueDate:     "2025-03-01",
					SellerName:    ptr("OVH Sp. z o.o."),
					SellerTaxCode: ptr("8992520556"), // Polish VAT-ID — skipped
				},
				{
					UUID: "u-3", Number: "EL/1", Currency: "EUR", NetPrice: ptr(10000),
					IssueDate:     "2025-04-01",
					SellerName:    ptr("Greek supplier"),
					SellerTaxCode: ptr("EL123456789"), // EL → GR
				},
			},
		}
		resp.Metainfo.TotalCount = 3

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	logger := log.New(io.Discard, "", 0)
	got, err := FetchCostTransactions(context.Background(), srv.Client(), srv.URL, "secret", 2025, logger)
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
}

func TestFetchCostTransactions_404Skips(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.NotFound(w, nil)
	}))
	defer srv.Close()

	logger := log.New(io.Discard, "", 0)
	got, err := FetchCostTransactions(context.Background(), srv.Client(), srv.URL, "secret", 2025, logger)
	if err != nil {
		t.Fatalf("404 must not error: %v", err)
	}
	if got != nil {
		t.Errorf("expected nil, got %v", got)
	}
}

func TestFetchCostTransactions_403Skips(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "forbidden", http.StatusForbidden)
	}))
	defer srv.Close()

	logger := log.New(io.Discard, "", 0)
	got, err := FetchCostTransactions(context.Background(), srv.Client(), srv.URL, "secret", 2025, logger)
	if err != nil {
		t.Fatalf("403 must not error: %v", err)
	}
	if got != nil {
		t.Errorf("expected nil, got %v", got)
	}
}

func TestFetchCostTransactions_500Errors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()

	logger := log.New(io.Discard, "", 0)
	if _, err := FetchCostTransactions(context.Background(), srv.Client(), srv.URL, "secret", 2025, logger); err == nil {
		t.Error("expected error for HTTP 500")
	}
}

func TestFetchCostTransactions_RequiresAPIKey(t *testing.T) {
	logger := log.New(io.Discard, "", 0)
	if _, err := FetchCostTransactions(context.Background(), http.DefaultClient, "https://api.infakt.pl", "", 2025, logger); err == nil {
		t.Error("expected error for empty API key")
	}
}

func TestCountryFromVATID(t *testing.T) {
	cases := []struct {
		nip      string
		want     string
		isOK     bool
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
