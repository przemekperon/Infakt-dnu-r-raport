package dnureport

import (
	"context"
	"errors"
	"fmt"
	"time"

	nbp "github.com/przemekperon/nbp-exchange-rates-golang"
)

// maxRateLookbackDays bounds how far back RateForInvoice walks looking
// for an NBP publication. Real-world NBP gaps (Christmas/Easter) are at
// most a handful of days; ten is well over the worst case.
const maxRateLookbackDays = 10

// RatesProvider abstracts the NBP rate lookup so callers can plug in a
// fake during tests. The single method mirrors nbp.RatesService.OnDate
// for table A.
type RatesProvider interface {
	OnDate(ctx context.Context, currency string, date time.Time) (float64, error)
}

// NBPRatesProvider adapts an *nbp.Client to RatesProvider, always using
// the table A (average) rate.
type NBPRatesProvider struct {
	Client *nbp.Client
}

// OnDate fetches the average NBP rate for the given currency on the
// given date. nbp.ErrNoData is returned verbatim so callers can detect
// non-publication days (weekends/holidays).
func (p NBPRatesProvider) OnDate(ctx context.Context, currency string, date time.Time) (float64, error) {
	if p.Client == nil {
		return 0, fmt.Errorf("dnureport: NBPRatesProvider has no client")
	}
	rates, err := p.Client.Rates.OnDate(ctx, nbp.TableA, currency, date)
	if err != nil {
		return 0, err
	}
	if len(rates.Quotations) == 0 {
		return 0, fmt.Errorf("dnureport: no NBP quotations for %s on %s", currency, date.Format("2006-01-02"))
	}
	return rates.Quotations[0].Mid, nil
}

// RateForInvoice resolves the NBP table A rate to apply to an invoice.
//
// Per Polish accounting practice the rate from the business day preceding
// the invoice date is used (D-1). If that day was a weekend or public
// holiday NBP returns ErrNoData and the function walks back day-by-day
// until it finds a published rate, capped at maxRateLookbackDays.
//
// PLN invoices return (1.0, invoiceDate, nil) without making any HTTP call.
func RateForInvoice(ctx context.Context, provider RatesProvider, currency string, invoiceDate time.Time) (float64, time.Time, error) {
	if currency == "PLN" {
		return 1.0, invoiceDate, nil
	}
	if provider == nil {
		return 0, time.Time{}, fmt.Errorf("dnureport: NBP rates provider is nil")
	}

	candidate := invoiceDate.AddDate(0, 0, -1)
	for attempt := 0; attempt < maxRateLookbackDays; attempt++ {
		rate, err := provider.OnDate(ctx, currency, candidate)
		if err == nil {
			return rate, candidate, nil
		}
		if !errors.Is(err, nbp.ErrNoData) {
			return 0, time.Time{}, fmt.Errorf("dnureport: fetching %s rate for %s: %w", currency, candidate.Format("2006-01-02"), err)
		}
		candidate = candidate.AddDate(0, 0, -1)
	}
	return 0, time.Time{}, fmt.Errorf("dnureport: no NBP rate found for %s within %d days before %s", currency, maxRateLookbackDays, invoiceDate.Format("2006-01-02"))
}
