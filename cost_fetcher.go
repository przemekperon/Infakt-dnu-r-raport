package dnureport

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const costPageLimit = 100

// CostInvoice mirrors the JSON shape returned by
// GET /v3/documents/costs.json. The endpoint does not expose a
// seller_country field; the country is derived from the VAT-ID prefix in
// SellerTaxCode (see countryFromVATID).
type CostInvoice struct {
	UUID          string  `json:"uuid,omitempty"`
	Number        string  `json:"number,omitempty"`
	Currency      string  `json:"currency,omitempty"`
	NetPrice      *int    `json:"net_price,omitempty"`
	IssueDate     string  `json:"issue_date,omitempty"`
	SellerName    *string `json:"seller_name,omitempty"`
	SellerTaxCode *string `json:"seller_tax_code,omitempty"`
}

type costListResponse struct {
	Metainfo struct {
		Count      int `json:"count"`
		TotalCount int `json:"total_count"`
	} `json:"metainfo"`
	TotalCount int           `json:"total_count"`
	Entities   []CostInvoice `json:"entities"`
}

// FetchCostTransactions returns all foreign cost invoices issued in the
// given year, normalised as Transactions in the DirectionAcquired
// direction.
//
// The inFakt SDK does not expose cost invoices, so this function calls
// /v3/documents/costs.json directly. Foreign suppliers are detected by
// the two-letter VAT-EU prefix in seller_tax_code (e.g. "DE262851304" =>
// Germany). Suppliers with no prefix or "PL" prefix are treated as Polish
// residents and skipped.
//
// If the endpoint is unavailable for the supplied API key (HTTP 401, 403,
// or 404), the function logs a warning and returns (nil, nil) so the
// caller can keep producing a sales-only report.
func FetchCostTransactions(ctx context.Context, httpClient *http.Client, baseURL, apiKey string, year int, logger *log.Logger) ([]Transaction, error) {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	if logger == nil {
		logger = log.Default()
	}
	if year < 1900 || year > 9999 {
		return nil, fmt.Errorf("dnureport: invalid year %d", year)
	}
	if strings.TrimSpace(apiKey) == "" {
		return nil, fmt.Errorf("dnureport: API key is required to fetch cost invoices")
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("dnureport: invalid base URL %q: %w", baseURL, err)
	}

	dateFrom := fmt.Sprintf("%04d-01-01", year)
	dateTo := fmt.Sprintf("%04d-12-31", year)

	var out []Transaction
	offset := 0
	for {
		page, total, status, err := fetchCostsPage(ctx, httpClient, base, apiKey, dateFrom, dateTo, offset)
		if err != nil {
			return nil, err
		}
		switch status {
		case http.StatusNotFound:
			logger.Printf("warning: cost-invoices endpoint returned 404, continuing without costs")
			return nil, nil
		case http.StatusForbidden, http.StatusUnauthorized:
			logger.Printf("warning: no access to cost invoices (HTTP %d) — the API key needs the api:costs:read scope; continuing without costs", status)
			return nil, nil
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
		if total > 0 && offset >= total {
			break
		}
	}

	return out, nil
}

func fetchCostsPage(ctx context.Context, httpClient *http.Client, base *url.URL, apiKey, dateFrom, dateTo string, offset int) ([]CostInvoice, int, int, error) {
	u := *base
	u.Path = strings.TrimSuffix(u.Path, "/") + "/v3/documents/costs.json"
	q := url.Values{}
	q.Set("offset", strconv.Itoa(offset))
	q.Set("limit", strconv.Itoa(costPageLimit))
	q.Set("q[issue_date_gteq]", dateFrom)
	q.Set("q[issue_date_lteq]", dateTo)
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("dnureport: building cost-invoices request: %w", err)
	}
	req.Header.Set("X-inFakt-ApiKey", apiKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "infakt-dnu-r-raport/0.1")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("dnureport: fetching cost invoices: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound ||
		resp.StatusCode == http.StatusForbidden ||
		resp.StatusCode == http.StatusUnauthorized {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil, 0, resp.StatusCode, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		body, _ := io.ReadAll(resp.Body)
		return nil, 0, resp.StatusCode, fmt.Errorf("dnureport: fetching cost invoices — status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed costListResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, 0, resp.StatusCode, fmt.Errorf("dnureport: decoding cost-invoices response: %w", err)
	}

	total := parsed.Metainfo.TotalCount
	if total == 0 {
		total = parsed.TotalCount
	}
	return parsed.Entities, total, resp.StatusCode, nil
}

func costInvoiceToTransaction(c CostInvoice) (Transaction, bool, error) {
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
		return Transaction{}, false, fmt.Errorf("dnureport: cost invoice %s has invalid date %q: %w", c.UUID, dateStr, err)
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
// or third-country tax-code prefix. The second return value is false when
// the supplier is Polish (no prefix or "PL" prefix) — those rows are
// excluded from DNU-R reporting.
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
