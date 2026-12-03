# Invoice Generator status

Reviewed on 2026-12-03 from source and Git history. Runtime verification is pending.

- The standalone Go `generate` command reads Excel or CSV, validates
  invoices, and uses Chromium to render Persian RTL PDFs.
- The output includes invoice totals, previous balance, and the total
  account balance. Company branding is configurable.
- Recent commits updated the Excel fields and the layout of totals and
  account balances. The current workbook baseline is `examples/invoice.xlsx`.
- Accounting integration and the `validate`, `preview`, and `batch`
  commands are planned.

See [BACKLOG.md](BACKLOG.md) for the next checks and
[invoice-generator-roadmap.md](invoice-generator-roadmap.md) for design details.
