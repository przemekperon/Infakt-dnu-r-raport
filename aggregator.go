package dnureport

import (
	"math"
	"sort"
)

// AggregateKey identifies one DNU-R row: a counterparty (company name +
// tax id) within a country, on one side of the report. Counterparty pair
// is used instead of country alone so the user can later assign a
// service code per counterparty when filling the form.
type AggregateKey struct {
	Direction       Direction
	Counterparty    string
	CounterpartyNIP string
	Country         string
}

// AggregatedRow is a single line of the report.
type AggregatedRow struct {
	Key        AggregateKey
	AmountPLN  int64
	Invoices   int
	Currencies []string
}

// Aggregate groups transactions by (Direction, Counterparty, NIP, Country),
// sums their PLN amounts (rounded mathematically to whole złotys) and
// returns the rows sorted by direction, country, then counterparty name.
func Aggregate(txs []Transaction) []AggregatedRow {
	type bucket struct {
		key      AggregateKey
		sum      float64
		count    int
		currency map[string]struct{}
	}
	groups := make(map[AggregateKey]*bucket)

	for _, tx := range txs {
		key := AggregateKey{
			Direction:       tx.Direction,
			Counterparty:    tx.Counterparty,
			CounterpartyNIP: tx.CounterpartyNIP,
			Country:         tx.Country,
		}
		b, ok := groups[key]
		if !ok {
			b = &bucket{key: key, currency: map[string]struct{}{}}
			groups[key] = b
		}
		b.sum += tx.NetAmountPLN
		b.count++
		if tx.Currency != "" {
			b.currency[tx.Currency] = struct{}{}
		}
	}

	rows := make([]AggregatedRow, 0, len(groups))
	for _, b := range groups {
		currs := make([]string, 0, len(b.currency))
		for c := range b.currency {
			currs = append(currs, c)
		}
		sort.Strings(currs)

		rows = append(rows, AggregatedRow{
			Key:        b.key,
			AmountPLN:  int64(math.Round(b.sum)),
			Invoices:   b.count,
			Currencies: currs,
		})
	}

	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Key.Direction != rows[j].Key.Direction {
			return rows[i].Key.Direction < rows[j].Key.Direction
		}
		if rows[i].Key.Country != rows[j].Key.Country {
			return rows[i].Key.Country < rows[j].Key.Country
		}
		if rows[i].Key.Counterparty != rows[j].Key.Counterparty {
			return rows[i].Key.Counterparty < rows[j].Key.Counterparty
		}
		return rows[i].Key.CounterpartyNIP < rows[j].Key.CounterpartyNIP
	})

	return rows
}
