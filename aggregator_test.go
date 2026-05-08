package dnureport

import (
	"reflect"
	"testing"
	"time"
)

func tx(direction Direction, country, name, nip, currency string, plnAmount float64) Transaction {
	return Transaction{
		Direction:       direction,
		InvoiceDate:     time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
		Country:         country,
		Counterparty:    name,
		CounterpartyNIP: nip,
		Currency:        currency,
		NetAmountPLN:    plnAmount,
	}
}

func TestAggregate_GroupsByCounterpartyAndCountry(t *testing.T) {
	txs := []Transaction{
		tx(DirectionDelivered, "DE", "Acme", "DE1", "EUR", 1000.49),
		tx(DirectionDelivered, "DE", "Acme", "DE1", "EUR", 500.51),
		tx(DirectionDelivered, "DE", "Beta", "DE2", "EUR", 200.0),
		tx(DirectionDelivered, "US", "Acme", "DE1", "USD", 750.0), // different country → different group
		tx(DirectionAcquired, "IE", "Stripe", "IE1", "EUR", 100.0),
	}

	got := Aggregate(txs)
	if len(got) != 4 {
		t.Fatalf("expected 4 rows, got %d", len(got))
	}

	// Sort order: Direction asc, Country asc, Counterparty asc.
	wantOrder := []AggregateKey{
		{DirectionDelivered, "Acme", "DE1", "DE"},
		{DirectionDelivered, "Beta", "DE2", "DE"},
		{DirectionDelivered, "Acme", "DE1", "US"},
		{DirectionAcquired, "Stripe", "IE1", "IE"},
	}
	for i, w := range wantOrder {
		if !reflect.DeepEqual(got[i].Key, w) {
			t.Errorf("row %d: expected %#v, got %#v", i, w, got[i].Key)
		}
	}

	// Acme/DE: 1000.49 + 500.51 = 1501.0 → 1501 PLN.
	if got[0].AmountPLN != 1501 {
		t.Errorf("Acme/DE total: expected 1501, got %d", got[0].AmountPLN)
	}
	if got[0].Invoices != 2 {
		t.Errorf("Acme/DE invoice count: expected 2, got %d", got[0].Invoices)
	}
	if !reflect.DeepEqual(got[0].Currencies, []string{"EUR"}) {
		t.Errorf("Acme/DE currencies: %v", got[0].Currencies)
	}
}

func TestAggregate_MultipleCurrencies(t *testing.T) {
	txs := []Transaction{
		tx(DirectionDelivered, "DE", "Multi", "DE9", "EUR", 100),
		tx(DirectionDelivered, "DE", "Multi", "DE9", "USD", 200),
	}
	got := Aggregate(txs)
	if len(got) != 1 {
		t.Fatalf("expected 1 row, got %d", len(got))
	}
	want := []string{"EUR", "USD"}
	if !reflect.DeepEqual(got[0].Currencies, want) {
		t.Errorf("currencies: expected %v, got %v", want, got[0].Currencies)
	}
}

func TestAggregate_RoundsHalfAwayFromZero(t *testing.T) {
	txs := []Transaction{
		tx(DirectionDelivered, "DE", "X", "1", "EUR", 100.5),
	}
	got := Aggregate(txs)
	// math.Round(100.5) == 101.
	if got[0].AmountPLN != 101 {
		t.Errorf("rounding: expected 101, got %d", got[0].AmountPLN)
	}
}

func TestAggregate_Empty(t *testing.T) {
	got := Aggregate(nil)
	if len(got) != 0 {
		t.Errorf("expected empty slice, got %v", got)
	}
}
