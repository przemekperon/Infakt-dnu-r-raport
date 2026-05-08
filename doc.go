// Package dnureport generates a draft of the Polish GUS DNU-R yearly
// report (annual statement of services exchanged with non-residents)
// from inFakt sales/cost invoices and NBP reference exchange rates.
//
// The package is organised around four concerns:
//
//   - Fetching: pulling sales invoices through the inFakt SDK and cost
//     invoices through a small built-in HTTP client (the SDK does not yet
//     expose them).
//   - Currency conversion: resolving each invoice's net amount into PLN by
//     applying the NBP table A average rate from the business day preceding
//     the invoice date.
//   - Aggregation: grouping transactions by counterparty (company + tax id)
//     and country, separately for delivered (Dział 1) and acquired
//     (Dział 2) services.
//   - Reporting: emitting a human-editable plain-text report that the user
//     copies into the GUS DNU-R form. Service codes are left as "???"
//     placeholders because they cannot be derived from inFakt data.
//
// All user-facing strings (CLI logs, errors, godoc) are in English. The
// official Polish section labels and service-code descriptions in the
// rendered report are preserved verbatim because users transcribe them
// into the Polish reporting portal.
package dnureport
