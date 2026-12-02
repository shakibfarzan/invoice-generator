package pdf

import (
	"strings"
	"testing"
	"time"

	"invoice-generator/internal/config"
	"invoice-generator/internal/invoice"
)

// sampleInvoice mirrors examples/items.csv: one plain item and one that may
// carry a discount.
func sampleInvoice(discount float32) invoice.Invoice {
	items := []invoice.InvoiceItem{
		{
			TechnicalCode: "PRD-001",
			Description:   "Product A",
			Quantity:      2,
			UnitPrice:     500000,
		},
		{
			Description:     "Product B",
			Quantity:        3,
			UnitPrice:       250000,
			DiscountPercent: discount,
		},
	}

	return invoice.Invoice{
		Number:      "10023",
		Date:        time.Date(2026, 9, 13, 0, 0, 0, 0, time.UTC),
		Customer:    "شرکت نمونه",
		Description: "توضیحات نمونه",
		Items:       items,
	}
}

// renderSample prices the sample invoice and renders it to HTML.
func renderSample(t *testing.T, discount float32) string {
	t.Helper()

	inv := sampleInvoice(discount)
	invoice.ComputeItemPrices(inv.Items)
	total := invoice.CalculateTotal(inv)

	html, err := Render(NewView(inv, total, config.Company{}))
	if err != nil {
		t.Fatalf("Render returned error: %v", err)
	}
	return html
}

func TestRenderContainsInvoiceData(t *testing.T) {
	// The template renders every number and the date as Persian digits
	// (invoice numbers, money, and the Jalali calendar date), so the
	// expectations below are Persian forms of the sample data:
	// 2 × 500,000 = 1,000,000 and 3 × 250,000 = 750,000, total 1,750,000.
	wants := []string{
		"۱۰۰۲۳",      // invoice number 10023
		"۱۴۰۵/۰۶/۲۲", // 2026-09-13 as a Jalali date
		"شرکت نمونه",
		"Product A",
		"PRD-001",
		"۱,۰۰۰,۰۰۰",
		"۷۵۰,۰۰۰",
		"۱,۷۵۰,۰۰۰",
		"توضیحات نمونه",
	}

	html := renderSample(t, 0)

	for _, want := range wants {
		if !strings.Contains(html, want) {
			t.Errorf("rendered HTML does not contain %q", want)
		}
	}
}

func TestRenderTotalsUseFormattedMoney(t *testing.T) {
	html := renderSample(t, 0)

	// An unformatted amount means the template bypassed the money helper.
	if strings.Contains(html, "1750000") {
		t.Error("rendered HTML contains the unformatted total 1750000")
	}
	if !strings.Contains(html, "۱,۷۵۰,۰۰۰") {
		t.Error("rendered HTML does not contain the formatted total ۱,۷۵۰,۰۰۰")
	}
	if !strings.Contains(html, "جمع کل") {
		t.Error("rendered HTML is missing the grand total label")
	}
}

func TestRenderDiscountColumn(t *testing.T) {
	t.Run("shown when an item is discounted", func(t *testing.T) {
		html := renderSample(t, 10)

		if !strings.Contains(html, "تخفیف") {
			t.Error("expected the discount column for a discounted item")
		}
		if !strings.Contains(html, "۱۰٪") {
			t.Error("expected the discount percentage to be rendered")
		}
	})

	t.Run("hidden when nothing is discounted", func(t *testing.T) {
		html := renderSample(t, 0)

		if strings.Contains(html, "تخفیف") {
			t.Error("did not expect a discount column without any discount")
		}
	})
}

func TestRenderEscapesUntrustedValues(t *testing.T) {
	inv := sampleInvoice(0)
	inv.Customer = "<b>alert</b>"

	html, err := Render(NewView(inv, 1750000, config.Company{}))
	if err != nil {
		t.Fatalf("Render returned error: %v", err)
	}

	if strings.Contains(html, "<b>alert</b>") {
		t.Error("rendered HTML did not escape the customer name")
	}
	if !strings.Contains(html, "&lt;b&gt;alert&lt;/b&gt;") {
		t.Error("expected the escaped customer name in the output")
	}
}

func TestRenderEmptyInvoice(t *testing.T) {
	var inv invoice.Invoice

	html, err := Render(NewView(inv, 0, config.Company{}))
	if err != nil {
		t.Fatalf("Render returned error: %v", err)
	}

	if !strings.Contains(html, "جمع کل") {
		t.Error("expected the totals block even for an empty invoice")
	}
}

func TestRenderAccountBalances(t *testing.T) {
	inv := sampleInvoice(0)
	balance := int64(-250000)
	inv.PreviousBalance = &balance

	html, err := Render(NewView(inv, 1750000, config.Company{}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"جمع کل فاکتور", "۱,۷۵۰,۰۰۰", "مانده حساب قبلی", "-۲۵۰,۰۰۰", "جمع کل حساب با احتساب این فاکتور", "۱,۵۰۰,۰۰۰"} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered HTML does not contain %q", want)
		}
	}
}
