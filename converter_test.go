package dnureport

import (
	"context"
	"errors"
	"testing"
	"time"

	nbp "github.com/przemekperon/nbp-exchange-rates-golang"
)

type fakeRates struct {
	// rates[code][YYYY-MM-DD] = rate; missing entry → ErrNoData
	rates map[string]map[string]float64
	calls int
}

func (f *fakeRates) OnDate(_ context.Context, currency string, date time.Time) (float64, error) {
	f.calls++
	if r, ok := f.rates[currency][date.Format("2006-01-02")]; ok {
		return r, nil
	}
	// "Brak danych" is the verbatim NBP API response body for missing
	// data; the upstream nbp package matches that exact string to map
	// the 404 onto ErrNoData. Do not translate.
	return 0, &nbp.ErrorResponse{StatusCode: 404, Message: "404 NotFound - Brak danych"}
}

func TestRateForInvoice_PLNNoLookup(t *testing.T) {
	provider := &fakeRates{}
	d := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)
	rate, rateDate, err := RateForInvoice(context.Background(), provider, "PLN", d)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rate != 1.0 || !rateDate.Equal(d) {
		t.Errorf("PLN: expected (1.0, %s), got (%v, %v)", d, rate, rateDate)
	}
	if provider.calls != 0 {
		t.Errorf("PLN must not call NBP, calls=%d", provider.calls)
	}
}

func TestRateForInvoice_DMinusOne(t *testing.T) {
	// Tue 2025-01-07; D-1 = Mon 2025-01-06 — rate available
	provider := &fakeRates{rates: map[string]map[string]float64{
		"EUR": {"2025-01-06": 4.20},
	}}
	d := time.Date(2025, 1, 7, 0, 0, 0, 0, time.UTC)
	rate, rateDate, err := RateForInvoice(context.Background(), provider, "EUR", d)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if rate != 4.20 {
		t.Errorf("rate: %v", rate)
	}
	if rateDate.Format("2006-01-02") != "2025-01-06" {
		t.Errorf("rateDate: %v", rateDate)
	}
}

func TestRateForInvoice_FallbackThroughWeekend(t *testing.T) {
	// Invoice issued on Mon 2025-01-06; D-1 = Sun 01-05 (no rate),
	// D-2 = Sat 01-04 (no rate), D-3 = Fri 01-03 (rate available).
	provider := &fakeRates{rates: map[string]map[string]float64{
		"EUR": {"2025-01-03": 4.18},
	}}
	d := time.Date(2025, 1, 6, 0, 0, 0, 0, time.UTC)
	rate, rateDate, err := RateForInvoice(context.Background(), provider, "EUR", d)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if rate != 4.18 {
		t.Errorf("rate: %v", rate)
	}
	if rateDate.Format("2006-01-02") != "2025-01-03" {
		t.Errorf("rateDate: %v", rateDate)
	}
	if provider.calls != 3 {
		t.Errorf("expected 3 calls, got %d", provider.calls)
	}
}

func TestRateForInvoice_GivesUpAfterMaxLookback(t *testing.T) {
	provider := &fakeRates{rates: map[string]map[string]float64{}}
	d := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)
	if _, _, err := RateForInvoice(context.Background(), provider, "EUR", d); err == nil {
		t.Error("expected error after lookback exhausted")
	}
	if provider.calls != maxRateLookbackDays {
		t.Errorf("expected %d calls, got %d", maxRateLookbackDays, provider.calls)
	}
}

type erroringProvider struct{ err error }

func (e erroringProvider) OnDate(_ context.Context, _ string, _ time.Time) (float64, error) {
	return 0, e.err
}

func TestRateForInvoice_NonNoDataErrorPropagates(t *testing.T) {
	want := errors.New("network down")
	d := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)
	_, _, err := RateForInvoice(context.Background(), erroringProvider{err: want}, "EUR", d)
	if err == nil || !errors.Is(err, want) {
		t.Errorf("expected %v, got %v", want, err)
	}
}
