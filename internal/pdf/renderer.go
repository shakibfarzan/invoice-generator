// Package pdf turns an invoice into a PDF document.
//
// The pipeline mirrors roadmap steps 11 and 15:
//
//	Invoice ──► Go HTML template ──► HTML ──► headless Chromium ──► PDF
//
// Rendering (this file) and printing (generator.go) are kept apart so the
// HTML can be tested without launching a browser.
package pdf

import (
	"encoding/base64"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"invoice-generator/internal/config"
	"invoice-generator/internal/invoice"
	"invoice-generator/templates"
)

const (
	// templateName names the parsed template for error messages.
	templateName = "invoice"
)

// View contains the invoice data formatted for the shared HTML template.
type View struct {
	Number, Date, Customer, CustomerPhone, CustomerAddress, Description string
	Items                                                               []Line
	Total, PreviousBalance, AccountTotal                                string
	Company                                                             config.Company
	Logo                                                                string
	HasDiscount                                                         bool
	FontFaceCSS                                                         template.CSS
	accountTotalError                                                   error
}

// Line carries the printable values of one invoice item.
type Line struct {
	TechnicalCode, Description, Quantity, UnitPrice, Price, Discount string
}

// NewView prepares a priced spreadsheet invoice for rendering.
func NewView(inv invoice.Invoice, total int64, company config.Company) View {
	view := View{
		Number: inv.Number, Customer: inv.Customer, Description: inv.Description,
		Company: company, Total: ToPersianDigits(FormatMoney(total)),
		PreviousBalance: ToPersianDigits(FormatMoney(inv.BalanceBefore())),
	}
	if !inv.Date.IsZero() {
		view.Date = ToJalali(inv.Date)
	}
	// The CLI validates this sum before rendering.
	accountTotal, err := invoice.CalculateAccountTotal(total, inv.BalanceBefore())
	view.AccountTotal = ToPersianDigits(FormatMoney(accountTotal))
	view.accountTotalError = err
	for _, item := range inv.Items {
		line := Line{
			TechnicalCode: item.TechnicalCode, Description: item.Description,
			Quantity:  ToPersianDigits(strconv.FormatUint(uint64(item.Quantity), 10)),
			UnitPrice: ToPersianDigits(FormatMoney(item.UnitPrice)), Price: ToPersianDigits(FormatMoney(item.Price)),
		}
		if item.DiscountPercent > 0 {
			line.Discount = ToPersianDigits(FormatPercent(item.DiscountPercent))
			view.HasDiscount = true
		}
		view.Items = append(view.Items, line)
	}
	return view
}

// Render returns the full HTML document for the view.
func Render(v View) (string, error) {
	var b strings.Builder
	if err := RenderTo(&b, v); err != nil {
		return "", err
	}
	return b.String(), nil
}

// RenderTo writes the rendered HTML document to w.
func RenderTo(w io.Writer, v View) error {
	if v.accountTotalError != nil {
		return v.accountTotalError
	}
	v.Logo = resolveLogo(v.Company.Logo)
	v.FontFaceCSS = template.CSS(FontFaceCSS())
	tmpl, err := ParseTemplate()
	if err != nil {
		return err
	}

	if err := tmpl.Execute(w, v); err != nil {
		return fmt.Errorf("failed to render invoice template: %w", err)
	}
	return nil
}

// ParseTemplate parses the embedded invoice template together with the
// functions the template is allowed to call.
func ParseTemplate() (*template.Template, error) {
	tmpl, err := template.New(templateName).
		Funcs(template.FuncMap{
			"inc": func(i int) string { return ToPersianDigits(strconv.Itoa(i + 1)) },
			"fa":  ToPersianDigits,
		}).
		Parse(templates.InvoiceHTML)
	if err != nil {
		return nil, fmt.Errorf("failed to parse invoice template: %w", err)
	}
	return tmpl, nil
}

// resolveLogo turns a logo file path into an inline data: URI so the PDF
// renderer does not depend on the filesystem layout Chromium sees. A missing
// or unreadable logo yields an empty string, which the template treats as
// "no logo" (roadmap step 24: the invoice stays valid without a logo).
//
// The path is interpreted relative to the process working directory, so a
// config that sets "logo: ./assets/logo.png" resolves from wherever the CLI
// is run. An absolute path is used as-is.
func resolveLogo(logoPath string) string {
	if logoPath == "" {
		return ""
	}

	data, err := os.ReadFile(logoPath)
	if err != nil {
		return ""
	}

	return fmt.Sprintf("data:%s;base64,%s",
		logoMIME(logoPath), base64.StdEncoding.EncodeToString(data))
}

// logoMIME maps a logo file extension to its image MIME type.
func logoMIME(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".svg":
		return "image/svg+xml"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	default:
		return "image/png"
	}
}
