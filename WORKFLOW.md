# Invoice Generator agent workflow

Run commands from the Invoice Generator repository. Start with
[AGENTS.md](AGENTS.md) and [README.md](README.md).

## 1. Identify the affected stage

1. Run `git status --short --branch` and review related local edits.
2. Identify the entry point and expected output. The CLI starts in
   `cmd/invoice/`, parsers live in `internal/input/`, invoice validation
   and totals live in `internal/invoice/`, and HTML and browser rendering
   live in `internal/pdf/` and `templates/`.
3. Pick a representative fixture from `examples/`. For a layout or
   calculation regression, record which value, label, or page behavior
   needs to change before editing.

## 2. Implement at the owning layer

| Area | Cases to check |
| --- | --- |
| Excel or CSV input | Required fields, optional columns, invalid values, and any relevant CLI flag precedence. Verify the supported input formats affected by the change. |
| Calculation or validation | Quantities, discounts, rounding in the existing money representation, and signed previous balances where relevant. Check the invoice total and account total separately. |
| Branding or template | Persian RTL ordering, long labels and line descriptions, fonts, logo behavior, and page breaks for affected layouts. |
| CLI or renderer | Argument validation, clear failures, the output directory, and a readable PDF from the actual CLI. |
| Accounting integration | Compare the fields and totals at the programmatic input boundary with equivalent standalone CLI data. Keep the existing Excel and CSV entry points working. |

## 3. Run focused and full checks

Run the packages relevant to the change first. These commands mirror the
repository's CI checks for formatting, vet, and tests.

```bash
go test ./internal/input ./internal/invoice ./internal/pdf -count=1
gofmt -l .
go vet ./...
go test ./...
```

For rendering changes, run the browser tests with Chrome or Chromium
available. Use `CHROME_BIN` if browser discovery needs an explicit path.
Check the verbose output for skipped browser cases.

```bash
go test ./internal/pdf -count=1 -v
```

For the CLI smoke test, create a temporary output directory and use a
nonzero previous balance to make it easy to check that the account total
reflects it. The CLI flag intentionally overrides the sample workbook value.

```bash
invoice_smoke_dir="$(mktemp -d)"
go run ./cmd/invoice generate examples/invoice.xlsx --previous-balance 250000 --output "$invoice_smoke_dir"
```

Open the resulting PDF. Check that the output is readable and that the
invoice total, previous balance, and account total agree with the source
and CLI summary. For a change to the workbook's own balance field, also
exercise the applicable workbook without a balance override.

## 4. Close the task

- Review `git diff --check`, the diff, and any new files. Keep smoke-test
  output in the temporary directory.
- Update [README.md](README.md) when input formats, flags, or output
  behavior change. Record verified progress in [STATUS.md](STATUS.md) and
  completed work in [BACKLOG.md](BACKLOG.md).
- Report which input formats and checks ran, whether browser tests
  executed, and what was checked in the generated PDF.
