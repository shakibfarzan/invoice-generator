# Example input files

These files are the reference for the input formats the tool accepts
(documented in full in `internal/input/doc.go`). The test suite parses both
of them, so they always stay in sync with the parsers.

## invoice.xlsx

The most complete input format. Two sheets:

- **Invoice** — metadata as key/value rows: `invoice_number`, `date`
  (YYYY-MM-DD), `customer`, and optional `description`.
- **Items** — one item per row with columns `technical_code` (optional),
  `description`, `quantity`, `unit_price`, `discount_percent` (optional).

To issue the sample invoice, pass `--previous-balance 0` or add a
`previous_balance` row to the `Invoice` sheet with an amount in whole toman.

## items.csv

The item list only (comma-separated, UTF-8, same columns as the Items
sheet). Provide invoice metadata via CLI flags, including `--previous-balance`.
