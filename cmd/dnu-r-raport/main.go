// Command dnu-r-raport generates a draft of the Polish GUS DNU-R yearly
// report (annual statement of services exchanged with non-residents)
// from inFakt invoices and NBP exchange rates.
//
// All user-facing messages are in English. The official Polish section
// labels and service-code descriptions in the rendered report are kept
// verbatim because the user transcribes them into the Polish reporting
// portal.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	dnureport "github.com/przemekperon/infakt-dnu-r-raport"
	infakt "github.com/przemekperon/infakt-go-sdk"
	nbp "github.com/przemekperon/nbp-exchange-rates-golang"
)

const (
	exitOK         = 0
	exitConfig     = 1
	exitRuntime    = 2
	reportingLimit = 2_000_000 // PLN — DNU-R reporting threshold (annual)
)

func main() {
	logger := log.New(os.Stderr, "[dnu-r-raport] ", log.LstdFlags)

	defaultYear := time.Now().Year() - 1
	year := flag.Int("year", defaultYear, "DNU-R reporting year (defaults to the previous calendar year)")
	apiKey := flag.String("api-key", "", "inFakt API key (or set INFAKT_API_KEY)")
	output := flag.String("output", "", "output file (defaults to report-{year}.txt)")
	baseURL := flag.String("base-url", "https://api.infakt.pl", "inFakt API base URL")
	flag.Parse()

	if *apiKey == "" {
		*apiKey = os.Getenv("INFAKT_API_KEY")
	}
	if *apiKey == "" {
		logger.Println("ERROR: missing inFakt API key — pass -api-key or set INFAKT_API_KEY")
		os.Exit(exitConfig)
	}
	if *output == "" {
		*output = fmt.Sprintf("report-%d.txt", *year)
	}

	if err := run(context.Background(), logger, *apiKey, *baseURL, *year, *output); err != nil {
		logger.Printf("ERROR: %v", err)
		os.Exit(exitRuntime)
	}
}

func run(ctx context.Context, logger *log.Logger, apiKey, baseURL string, year int, outputPath string) error {
	logger.Printf("generating DNU-R report for %d (output: %s)", year, outputPath)

	infaktClient := infakt.NewClient(apiKey,
		infakt.WithBaseURL(baseURL),
		infakt.WithUserAgent("infakt-dnu-r-raport/0.1"),
	)
	defer infaktClient.Close()

	nbpClient := nbp.NewClient(nbp.WithUserAgent("infakt-dnu-r-raport/0.1"))
	defer nbpClient.Close()

	var (
		wg       sync.WaitGroup
		sales    []dnureport.Transaction
		costs    []dnureport.Transaction
		salesErr error
		costsErr error
	)

	wg.Add(2)
	go func() {
		defer wg.Done()
		sales, salesErr = dnureport.FetchSalesTransactions(ctx, infaktClient.Invoices, year)
	}()
	go func() {
		defer wg.Done()
		costs, costsErr = dnureport.FetchCostTransactions(ctx, http.DefaultClient, baseURL, apiKey, year, logger)
	}()
	wg.Wait()

	if salesErr != nil {
		return fmt.Errorf("sales invoices: %w", salesErr)
	}
	if costsErr != nil {
		return fmt.Errorf("cost invoices: %w", costsErr)
	}

	logger.Printf("fetched %d foreign sales invoices and %d foreign cost invoices", len(sales), len(costs))

	provider := dnureport.NBPRatesProvider{Client: nbpClient}
	all := make([]dnureport.Transaction, 0, len(sales)+len(costs))
	all = append(all, sales...)
	all = append(all, costs...)

	for i := range all {
		// Sequential to be polite to NBP — table A only ticks once per
		// business day, so a per-day cache could be added later, but for
		// a year of invoices the call count stays modest.
		rate, rateDate, err := dnureport.RateForInvoice(ctx, provider, all[i].Currency, all[i].InvoiceDate)
		if err != nil {
			return fmt.Errorf("exchange rate for invoice %s (%s, %s): %w",
				all[i].InvoiceNumber, all[i].Currency, all[i].InvoiceDate.Format("2006-01-02"), err)
		}
		all[i].ExchangeRate = rate
		all[i].ExchangeRateDate = rateDate
		if all[i].Currency == "PLN" {
			all[i].NetAmountPLN = all[i].NetAmount
		} else {
			all[i].NetAmountPLN = all[i].NetAmount * rate
		}
	}

	rows := dnureport.Aggregate(all)

	f, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("creating report %q: %w", outputPath, err)
	}
	defer func() { _ = f.Close() }()

	if err := dnureport.WriteReport(f, year, rows, time.Now()); err != nil {
		return fmt.Errorf("formatting report: %w", err)
	}

	summary(logger, sales, costs, rows)
	return nil
}

func summary(logger *log.Logger, sales, costs []dnureport.Transaction, rows []dnureport.AggregatedRow) {
	var sumDelivered, sumAcquired int64
	for _, r := range rows {
		switch r.Key.Direction {
		case dnureport.DirectionDelivered:
			sumDelivered += r.AmountPLN
		case dnureport.DirectionAcquired:
			sumAcquired += r.AmountPLN
		}
	}

	logger.Printf("SUMMARY:")
	logger.Printf("  sales invoices (Dział 1): %d, total PLN: %d", len(sales), sumDelivered)
	logger.Printf("  cost  invoices (Dział 2): %d, total PLN: %d", len(costs), sumAcquired)
	logger.Printf("  DNU-R reporting threshold: %d PLN per year", reportingLimit)

	if sumDelivered >= reportingLimit || sumAcquired >= reportingLimit {
		logger.Printf("ATTENTION: threshold %d PLN exceeded — DNU-R submission is mandatory.", reportingLimit)
	} else {
		logger.Printf("Threshold %d PLN not exceeded — verify whether you are still required to submit.", reportingLimit)
	}
}
