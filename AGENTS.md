# Invoice Generator agent instructions

Follow [WORKFLOW.md](WORKFLOW.md) to verify changes from invoice input through PDF output.

- Use `cmd/invoice/` as the CLI entry point. Keep parsing in
  `internal/input/`, calculation and validation in `internal/invoice/`,
  and HTML and Chromium rendering in `internal/pdf/`.
- Preserve Excel and CSV compatibility and the documented precedence of
  CLI flags over input values. Use the existing money representation and
  calculations when changing totals or balances.
- Run `go test ./...` and `go vet ./...`. For PDF changes, run the browser
  tests with Chrome or Chromium available and inspect a PDF generated from
  the sample workbook. Check Persian RTL layout, labels, and totals.
- Use [README.md](README.md) for commands and browser setup,
  [STATUS.md](STATUS.md) for current behavior, and
  [BACKLOG.md](BACKLOG.md) for upcoming work.
