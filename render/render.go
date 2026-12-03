// Package render generates Persian RTL invoice PDFs from already priced records.
package render

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"time"

	"invoice-generator/internal/config"
	"invoice-generator/internal/pdf"
)

// Company is the optional seller branding shared with the spreadsheet CLI.
type Company = config.Company

// LoadCompany reads seller branding from the Invoice Generator YAML format.
// Relative logo paths are resolved beside the supplied config file.
func LoadCompany(path string) (Company, error) {
	cfg, err := config.Load(path)
	if cfg.Company.Logo != "" && !filepath.IsAbs(cfg.Company.Logo) {
		cfg.Company.Logo = filepath.Join(filepath.Dir(path), cfg.Company.Logo)
	}
	return cfg.Company, err
}

// Document describes a saved invoice. Amounts are in toman and passed through
// from the source record. A nil previous balance means that no snapshot exists.
type Document struct {
	Number, Customer, CustomerPhone, CustomerAddress, Notes string
	Date                                                    time.Time
	Items                                                   []LineItem
	Total                                                   float64
	PreviousBalance                                         *float64
}

// LineItem carries the original quantities and amounts from the source record.
type LineItem struct {
	Code, Description          string
	Quantity, UnitPrice, Total float64
}

// ErrInvalidDocument means the saved record cannot be represented as an invoice.
var ErrInvalidDocument = errors.New("invalid invoice document")

// Generate returns an A4 PDF using the same template and Chromium renderer as
// the CLI. The caller controls cancellation and the time budget.
func Generate(ctx context.Context, doc Document, company Company) ([]byte, error) {
	if doc.Date.IsZero() || len(doc.Items) == 0 || !finite(doc.Total) {
		return nil, ErrInvalidDocument
	}
	view := pdf.View{
		Number: doc.Number, Date: pdf.ToJalali(doc.Date), Customer: doc.Customer,
		CustomerPhone: doc.CustomerPhone, CustomerAddress: doc.CustomerAddress,
		Description: doc.Notes, Company: company, Total: money(doc.Total),
		PreviousBalance: "—", AccountTotal: "—",
		Items: make([]pdf.Line, 0, len(doc.Items)),
	}
	if doc.PreviousBalance != nil {
		balance := *doc.PreviousBalance
		accountTotal := balance + doc.Total
		if !finite(balance) || !finite(accountTotal) {
			return nil, ErrInvalidDocument
		}
		view.PreviousBalance = money(balance)
		view.AccountTotal = money(accountTotal)
	}
	for _, item := range doc.Items {
		if !finite(item.Quantity) || !finite(item.UnitPrice) || !finite(item.Total) {
			return nil, ErrInvalidDocument
		}
		view.Items = append(view.Items, pdf.Line{
			TechnicalCode: item.Code, Description: item.Description,
			Quantity:  pdf.ToPersianDigits(item.Quantity),
			UnitPrice: money(item.UnitPrice), Price: money(item.Total),
		})
	}
	return pdf.GenerateBytes(ctx, view)
}

func money(amount float64) string {
	return pdf.ToPersianDigits(pdf.FormatDecimalMoney(amount))
}

func finite(number float64) bool {
	return !math.IsNaN(number) && !math.IsInf(number, 0)
}
