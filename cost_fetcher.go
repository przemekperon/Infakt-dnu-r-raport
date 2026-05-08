package dnureport

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	infakt "github.com/przemekperon/infakt-go-sdk"
)

const costPageLimit = 100

// CostInvoiceLister is the subset of *infakt.CostInvoiceService used by
// FetchCostTransactions. Defined as an interface so tests can substitute
// a fake implementation without spinning up an HTTP server.
type CostInvoiceLister interface {
	List(ctx context.Context, opts *infakt.CostInvoiceListOptions) ([]infakt.CostInvoice, *infakt.MetaInfo, error)
}

// FetchCostTransactions returns all foreign cost invoices issued in the
// given year, normalised as Transactions in the DirectionAcquired
// direction.
//
// Foreign suppliers are detected by the two-letter VAT-EU prefix in
// seller_tax_code (e.g. "DE262851304" => Germany). Suppliers with no
// prefix or "PL" prefix are treated as Polish residents and skipped.
//
// If the inFakt API rejects the call with HTTP 401, 403 or 404 (no
// api:costs:read scope, plan without cost invoices, etc.) the function
// logs a warning and returns (nil, nil) so the caller can keep producing
// a sales-only report.
func FetchCostTransactions(ctx context.Context, svc CostInvoiceLister, year int, logger *log.Logger) ([]Transaction, error) {
	if svc == nil {
		return nil, fmt.Errorf("dnureport: CostInvoiceLister is nil")
	}
	if logger == nil {
		logger = log.Default()
	}
	if year < 1900 || year > 9999 {
		return nil, fmt.Errorf("dnureport: invalid year %d", year)
	}

	dateFrom := fmt.Sprintf("%04d-01-01", year)
	dateTo := fmt.Sprintf("%04d-12-31", year)

	var out []Transaction
	offset := 0
	for {
		opts := &infakt.CostInvoiceListOptions{
			ListOptions: infakt.ListOptions{Offset: offset, Limit: costPageLimit},
			DateFrom:    dateFrom,
			DateTo:      dateTo,
		}

		page, meta, err := svc.List(ctx, opts)
		if err != nil {
			if status, ok := costAPIStatus(err); ok {
				switch status {
				case http.StatusNotFound:
					logger.Printf("warning: cost-invoices endpoint returned 404, continuing without costs")
					return nil, nil
				case http.StatusForbidden, http.StatusUnauthorized:
					logger.Printf("warning: no access to cost invoices (HTTP %d) — the API key needs the api:costs:read scope; continuing without costs", status)
					return nil, nil
				}
			}
			return nil, fmt.Errorf("dnureport: listing cost invoices (offset=%d): %w", offset, err)
		}
		if len(page) == 0 {
			break
		}

		for _, c := range page {
			tx, ok, err := costInvoiceToTransaction(c)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
			out = append(out, tx)
		}

		offset += len(page)
		if meta != nil && meta.TotalCount > 0 && offset >= meta.TotalCount {
			break
		}
	}

	return out, nil
}

// costAPIStatus extracts the HTTP status from an error returned by the
// inFakt SDK so missing-scope / missing-endpoint conditions can be turned
// into a soft warning rather than aborting the report.
func costAPIStatus(err error) (int, bool) {
	var resp *infakt.ErrorResponse
	if errors.As(err, &resp) && resp != nil {
		return resp.StatusCode, true
	}
	return 0, false
}

func costInvoiceToTransaction(c infakt.CostInvoice) (Transaction, bool, error) {
	nip := strings.ToUpper(strings.TrimSpace(deref(c.SellerTaxCode)))
	country, ok := countryFromVATID(nip)
	if !ok {
		return Transaction{}, false, nil
	}

	currency := strings.ToUpper(strings.TrimSpace(c.Currency))
	if currency == "" {
		return Transaction{}, false, nil
	}
	dateStr := strings.TrimSpace(c.IssueDate)
	if dateStr == "" {
		return Transaction{}, false, nil
	}
	date, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		return Transaction{}, false, fmt.Errorf("dnureport: cost invoice %s has invalid issue date %q: %w", c.UUID, dateStr, err)
	}
	netGroszy := 0
	if c.NetPrice != nil {
		netGroszy = *c.NetPrice
	}

	tx := Transaction{
		Direction:       DirectionAcquired,
		InvoiceNumber:   strings.TrimSpace(c.Number),
		InvoiceDate:     date,
		Counterparty:    strings.TrimSpace(deref(c.SellerName)),
		CounterpartyNIP: nip,
		Country:         country,
		Currency:        currency,
		NetAmount:       float64(netGroszy) / 100.0,
	}
	return tx, true, nil
}

// countryFromVATID returns the ISO-2 country code derived from a VAT-EU
// or third-country tax-code prefix. The second return value is false
// when the supplier is Polish (no prefix or "PL" prefix) — those rows
// are excluded from DNU-R reporting.
//
// Special cases follow EU VAT-ID conventions: "EL" => Greece (GR), "XI"
// => Northern Ireland (GB).
func countryFromVATID(nip string) (string, bool) {
	nip = strings.TrimSpace(strings.ToUpper(nip))
	if len(nip) < 3 {
		return "", false
	}
	prefix := nip[:2]
	if prefix[0] < 'A' || prefix[0] > 'Z' || prefix[1] < 'A' || prefix[1] > 'Z' {
		return "", false
	}
	if prefix == "PL" {
		return "", false
	}
	switch prefix {
	case "EL":
		return "GR", true
	case "XI":
		return "GB", true
	default:
		return prefix, true
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
