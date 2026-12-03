# Invoice Generator backlog

## Next

- [ ] **Verify the sample invoice.** Requires Chrome or Chromium. Run
  `generate` on `examples/invoice.xlsx` and inspect the resulting PDF.
  Done when the Persian RTL layout is readable and the invoice total,
  previous balance, and total account balance match the input and calculations.

## Later

- [ ] **Expose invoice rendering for Accounting.** Depends on the verified
  rendering baseline and an agreed input contract. Done when Accounting can
  submit invoice data without constructing a spreadsheet and the existing CLI
  still generates its sample PDF.
- [ ] **Add the remaining CLI workflows.** Follow the
  [generator roadmap](invoice-generator-roadmap.md) for `validate`,
  `preview`, and `batch`. Update the usage docs as each command lands.
