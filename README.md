# Invoice Generator

A small, local-first Go CLI that turns invoice data from an Excel/CSV file into
a professional, print-ready **PDF invoice** with Persian (RTL) support.

```text
CSV / Excel / CLI
        │
        ▼
   Input Parser  ──►  Validation  ──►  Calculation  ──►  HTML Template  ──►  Headless Chromium  ──►  PDF
```

The project is intentionally small: it generates invoices and gets out of your
way. There is no database, web server, accounts, or payments — those belong to a
future accounting application (see the roadmap file).

---

## Features

- **Excel (`.xlsx`) and CSV input** — the same domain model regardless of source.
- **Validation** — required fields and sane numeric ranges are checked before
  anything is rendered.
- **Deterministic money math** — amounts are stored as integers (smallest
  currency unit) so there are no floating-point rounding surprises.
- **Professional PDF** — A4, RTL layout, embedded Persian font (Vazirmatn).
- **Cross-platform** — one codebase for Linux, Windows and macOS. The
  rendered HTML is streamed to the browser over the Chrome DevTools
  Protocol: no temporary files, no symlinks, no OS-specific setup.
- **Company branding** — an optional `config.yaml` supplies the seller's name,
  contact details and logo (roadmap steps 23 & 24).
- **Safe output names** — the PDF is written as `invoice-<number>.pdf` with the
  number sanitized so it can never escape the output directory.

---

## Requirements

- **Go 1.27 or newer** (see `go.mod`) to build.
- **Google Chrome or Chromium at runtime** — PDF generation drives a headless
  browser via [`chromedp`](https://github.com/chromedp/chromedp). Any standard
  installation works (APT, Snap, Flatpak, Homebrew, winget, the official
  installers, ...); no particular package manager is assumed.

### Supported operating systems

| OS      | Support                                                                 |
|---------|-------------------------------------------------------------------------|
| Linux   | Supported; integration-tested with a local Chrome/Chromium.             |
| Windows | Supported; cross-compiled (`GOOS=windows GOARCH=amd64`) with the same code. |
| macOS   | Supported; cross-compiled for both `amd64` and `arm64` with the same code. |

Cross-compilation proves that the code builds for an OS; the actual browser
run happens locally on that OS whenever Chrome/Chromium is installed.

### Browser discovery

The browser executable is located automatically, in this order:

1. **`CHROME_BIN` (optional)** — if set to a non-empty value, that exact
   executable is validated and used. The value may contain spaces (e.g.
   `C:\Program Files\...`) and needs no extra escaping; a pair of surrounding
   double quotes is tolerated. A wrong path fails fast with a clear error
   instead of falling back silently.
2. **chromedp's built-in discovery** — the default: it knows the standard
   install locations for each OS (PATH entries such as `google-chrome` and
   `chromium` on Linux, `Program Files` on Windows, `/Applications` on macOS).

The invoice HTML is handed to the browser over the Chrome DevTools protocol
(`Page.setDocumentContent`) and printed from memory with `Page.printToPDF`,
so **no temporary HTML file is ever created**. There is no `TMPDIR` (or any
other temporary-directory) configuration step — the Snap-confined Chromium
workaround that previously required one is obsolete.

#### `CHROME_BIN` examples

Linux (bash/zsh):

```bash
export CHROME_BIN=/usr/bin/chromium            # apt; snap: /snap/bin/chromium
./invoice generate examples/invoice.xlsx --previous-balance 0
```

Windows (PowerShell):

```powershell
$env:CHROME_BIN = "C:\Program Files\Google\Chrome\Application\chrome.exe"
.\invoice.exe generate examples\invoice.xlsx --previous-balance 0
```

Windows (cmd.exe — quote the whole assignment):

```bat
set "CHROME_BIN=C:\Program Files\Google\Chrome\Application\chrome.exe"
invoice.exe generate examples\invoice.xlsx --previous-balance 0
```

macOS (zsh):

```bash
export CHROME_BIN="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
./invoice generate examples/invoice.xlsx --previous-balance 0
```

To make it permanent, set the variable in your shell profile (`~/.bashrc`,
`~/.zshrc`), in the Windows *Environment Variables* dialog, or in your
system's service definition.

### Troubleshooting

| Symptom | What to do |
|---------|------------|
| `no usable Chrome/Chromium browser: ... executable file not found in $PATH` | No browser was found. Install Google Chrome or Chromium, or set `CHROME_BIN`. |
| `CHROME_BIN=... is not a usable browser executable: ...` | The configured path is wrong, points at a directory, or is not executable. Fix the value and verify with `"$CHROME_BIN" --version` (PowerShell: `& $env:CHROME_BIN --version`). |
| `no usable Chrome/Chromium browser: failed to start the browser configured via CHROME_BIN (...)` | The program at `CHROME_BIN` exists but is not a working Chrome/Chromium, or crashed during startup. Run it manually (`<path> --version`) to see why. |
| `chrome failed to start:` followed by the browser's stderr | The browser itself refused to run (missing libraries, sandbox policy, ...). Copy the printed stderr and reproduce the launch manually. |
| `document did not become ready for printing within 20s` | The page never finished loading. All fonts and images are embedded in the document, so this indicates a browser problem — check startup issues first. |
| `... context deadline exceeded` | The whole print exceeded the 60-second budget (`pdfTimeout` in `cmd/invoice/main.go`) — usually a browser that hung while starting up. |

---

## Build

The real entry point lives in `cmd/invoice/` (the root `main.go` is only a
placeholder that prints these instructions).

```bash
go build -o invoice ./cmd/invoice
```

---

## Usage

```bash
./invoice generate <file> [flags]
```

`generate` reads the file, validates it, computes totals, and writes a PDF.

### Input formats

**Excel (`.xlsx`)** — the most complete format. Two sheets:

| Sheet     | Shape                                                     |
|-----------|----------------------------------------------------------|
| `Invoice` | A two-column `Field, Value` table (one metadata row each). |
| `Items`   | One row per line item with a header row.                  |

Recognized `Invoice` fields: `invoice_number`, `date` (YYYY-MM-DD),
`customer`, `description` (optional), and `previous_balance` (whole toman).
Provide `previous_balance` in the sheet or pass `--previous-balance`.

Recognized `Items` columns: `description` (required), `quantity` (required),
`unit_price` (required), `technical_code` (optional), `discount_percent`
(optional, 0–100).

**CSV (`.csv`)** — carries the item table only. Supply the missing invoice
metadata with flags:

```bash
./invoice generate items.csv --number 10023 --date 2026-09-12 --customer "Company ABC" --previous-balance 250000
```

### Flags

| Flag                  | Default        | Description                                                      |
|-----------------------|----------------|------------------------------------------------------------------|
| `--number`            | `""`           | Invoice number (required for CSV input).                         |
| `--date`              | `""`           | Invoice date, `YYYY-MM-DD` (required for CSV input).             |
| `--customer`          | `""`           | Customer name (required for CSV input).                          |
| `--previous-balance`  | Required¹      | Signed previous account balance in whole toman.                 |
| `--output`, `-o`      | `output`       | Directory where the PDF is written.                              |
| `--config`            | `config.yaml`  | Path to the optional company config file (branding/logo).        |

¹ Required for CSV and for Excel files without `previous_balance`. The flag overrides the Excel value when supplied. Enter `0` for no prior balance or a negative amount for customer credit.

The PDF and CLI summary show the invoice total after discounts, the previous balance, and their sum.

### Example

```bash
./invoice generate examples/invoice.xlsx --previous-balance 0
# ▸ output/invoice-10023.pdf
```

If the invoice number is `10023`, the output is `output/invoice-10023.pdf`.

---

## Company branding & logo (`config.yaml`)

Company details belong in configuration, not in every spreadsheet. Drop a
`config.yaml` next to where you run the CLI (or pass `--config <path>`):

```yaml
# All fields are optional. Omit or blank anything you don't want printed.
company:
  name: "شرکت فاکتورساز نمونه"
  logo: ./assets/logo.png          # png, jpg, svg, gif or webp
  phone:   "+98 21 1234 5678"
  email:   info@example.com
  address: "تهران، ایران"
  website: "https://example.com"
  tax_id:  "1234567890"            # national / VAT registration number

# Reserved for a later step (currency, tax rate, output dir). Ignored for now.
invoice:
  currency: IRR
  tax_rate: 10
  output_dir: ./output
```

- The **logo** is embedded into the PDF as an inline data URI, so the document
  is self-contained and renders identically everywhere.
- If the logo file is missing or unreadable, **no logo space is rendered** — the
  invoice stays valid and just omits the image.
- If `config.yaml` does not exist at all, the generator still produces a valid,
  unbranded invoice.

---

## Project layout

```text
invoice-generator/
├── cmd/invoice/main.go        # CLI entry point (the `generate` command)
├── internal/
│   ├── config/                # Company configuration (steps 22–24)
│   ├── input/                 # CSV + Excel parsers
│   ├── invoice/               # Domain model, validation, calculation
│   └── pdf/                   # HTML rendering + Chromium PDF generation
├── templates/
│   └── invoice.html           # The invoice template (RTL, Persian)
├── assets/logo.png            # Sample company logo
├── config.yaml                # Sample company configuration
├── examples/
│   ├── invoice.xlsx           # Reference Excel input
│   └── items.csv              # Reference CSV input (items only)
├── go.mod
└── invoice-generator-roadmap.md
```

The `invoice` domain package deliberately knows nothing about Excel, CSV, the
CLI, or Chromium, so it can later be lifted into a larger accounting backend.

---

## Development

```bash
go test ./...        # run the test suite
go vet ./...         # static checks
gofmt -l .           # list files needing formatting (use `gofmt -w .` to fix)
```

Most tests never launch a browser. The PDF integration tests (rendering a
real PDF through headless Chromium) detect whether Chrome/Chromium is
available and **skip with an explicit reason** when it is not, so the suite
stays green without a browser installed. To exercise them, install a browser
or point `CHROME_BIN` at one:

```bash
CHROME_BIN=/usr/bin/chromium go test ./internal/pdf/ -v
```

The config file is parsed with a tiny, dependency-free YAML subset tailored to
the fields above, so no third-party YAML library is required.

---

## Status & roadmap

See [STATUS.md](STATUS.md) for the latest review, [BACKLOG.md](BACKLOG.md)
for upcoming work, and [AGENTS.md](AGENTS.md) for development instructions.

Implemented:

- Invoice domain model, money-safe calculations, validation.
- Excel + CSV input parsers.
- `generate` command and PDF output (RTL / Persian, embedded font).
- Company configuration and logo support (`config.yaml`, `--config`).

Planned (see `invoice-generator-roadmap.md`):

- `validate`, `preview`, and `batch` commands.
- Richer configuration (default currency, tax rate, output directory).
- Verbose logging and a broader testing strategy.

## Rendering saved sales from Go

Accounting uses `invoice-generator/render` to generate the same Persian RTL
PDF as the CLI. Pass a `render.Document` with the saved line items, total,
and optional previous balance to `render.Generate(ctx, document, company)`.
It returns PDF bytes. Amounts are in toman and the renderer preserves the
stored line totals. The caller supplies a cancellation context. Chrome or
Chromium must be available to the process.
