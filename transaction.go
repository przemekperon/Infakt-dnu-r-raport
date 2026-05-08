package dnureport

import "time"

// Direction identifies which DNU-R section a transaction belongs to.
type Direction int

const (
	// DirectionDelivered marks services delivered to non-residents
	// (Dział 1 — sales invoices in the GUS DNU-R form).
	DirectionDelivered Direction = iota
	// DirectionAcquired marks services acquired from non-residents
	// (Dział 2 — cost invoices in the GUS DNU-R form).
	DirectionAcquired
)

// String returns the official Polish DNU-R section label for d. The label
// is preserved verbatim because users transcribe it into the Polish GUS
// portal alongside the data.
func (d Direction) String() string {
	switch d {
	case DirectionDelivered:
		return "Dział 1 — Usługi dostarczone nierezydentom"
	case DirectionAcquired:
		return "Dział 2 — Usługi nabyte od nierezydentów"
	default:
		return "(unknown section)"
	}
}

// Transaction is a single invoice normalised for reporting.
//
// NetAmount stays in the invoice's original currency (already converted
// from grosze to a decimal amount), while NetAmountPLN holds the value
// after applying ExchangeRate. For PLN invoices both fields are equal and
// ExchangeRate is 1.
type Transaction struct {
	Direction        Direction
	InvoiceNumber    string
	InvoiceDate      time.Time
	Counterparty     string
	CounterpartyNIP  string
	Country          string
	Currency         string
	NetAmount        float64
	NetAmountPLN     float64
	ExchangeRate     float64
	ExchangeRateDate time.Time
}
