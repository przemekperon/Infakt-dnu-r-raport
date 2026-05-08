package dnureport

import (
	"context"
	"fmt"
	"strings"
	"time"

	infakt "github.com/przemekperon/infakt-go-sdk"
)

// SalesInvoiceLister is the subset of *infakt.InvoiceService used by
// FetchSalesTransactions. Defined as an interface so tests can substitute
// a fake implementation without spinning up an HTTP server.
type SalesInvoiceLister interface {
	List(ctx context.Context, opts *infakt.InvoiceListOptions) ([]infakt.Invoice, *infakt.MetaInfo, error)
}

// salesPageLimit is the inFakt API page size cap.
const salesPageLimit = 100

// FetchSalesTransactions returns all sales invoices issued to non-resident
// counterparties in the given calendar year, normalised as Transactions in
// the DirectionDelivered direction.
//
// Filtering rules (per DNU-R guidance):
//   - empty or "PL" client country is skipped (residents — out of scope);
//   - private_person clients are skipped (DNU-R excludes sales to private
//     persons travelling abroad);
//   - proforma invoices are skipped (not booked).
//
// Currency conversion is NOT performed here; callers must populate
// Transaction.NetAmountPLN, Transaction.ExchangeRate and
// Transaction.ExchangeRateDate, typically via RateForInvoice.
func FetchSalesTransactions(ctx context.Context, svc SalesInvoiceLister, year int) ([]Transaction, error) {
	if svc == nil {
		return nil, fmt.Errorf("dnureport: SalesInvoiceLister is nil")
	}
	if year < 1900 || year > 9999 {
		return nil, fmt.Errorf("dnureport: invalid year %d", year)
	}

	dateFrom := fmt.Sprintf("%04d-01-01", year)
	dateTo := fmt.Sprintf("%04d-12-31", year)

	var out []Transaction
	offset := 0
	for {
		opts := &infakt.InvoiceListOptions{
			ListOptions: infakt.ListOptions{Offset: offset, Limit: salesPageLimit},
			DateFrom:    dateFrom,
			DateTo:      dateTo,
		}

		page, meta, err := svc.List(ctx, opts)
		if err != nil {
			return nil, fmt.Errorf("dnureport: listing sales invoices (offset=%d): %w", offset, err)
		}
		if len(page) == 0 {
			break
		}

		for _, inv := range page {
			tx, ok, err := salesInvoiceToTransaction(inv)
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

func salesInvoiceToTransaction(inv infakt.Invoice) (Transaction, bool, error) {
	if strings.EqualFold(inv.Kind, "proforma") {
		return Transaction{}, false, nil
	}

	country := strings.ToUpper(strings.TrimSpace(inv.ClientCountry))
	if country == "" || country == "PL" {
		return Transaction{}, false, nil
	}

	// Skip private_person clients — DNU-R excludes sales to private
	// persons travelling abroad.
	if strings.EqualFold(inv.ClientBusinessActivityKind, "private_person") {
		return Transaction{}, false, nil
	}

	currency := strings.ToUpper(strings.TrimSpace(inv.Currency))
	if currency == "" {
		return Transaction{}, false, nil
	}

	date, err := time.Parse("2006-01-02", inv.InvoiceDate)
	if err != nil {
		return Transaction{}, false, fmt.Errorf("dnureport: sales invoice %q has invalid date %q: %w", inv.Number, inv.InvoiceDate, err)
	}

	counterparty := strings.TrimSpace(inv.ClientCompanyName)
	if counterparty == "" {
		counterparty = strings.TrimSpace(inv.ClientFirstName + " " + inv.ClientLastName)
	}

	tx := Transaction{
		Direction:       DirectionDelivered,
		InvoiceNumber:   inv.Number,
		InvoiceDate:     date,
		Counterparty:    counterparty,
		CounterpartyNIP: strings.TrimSpace(inv.ClientTaxCode),
		Country:         country,
		Currency:        currency,
		NetAmount:       float64(inv.NetPrice) / 100.0,
	}
	return tx, true, nil
}
