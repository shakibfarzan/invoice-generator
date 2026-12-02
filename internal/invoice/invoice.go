package invoice

import "time"

type InvoiceItem struct {
	ID              uint
	TechnicalCode   string
	Description     string
	Quantity        uint
	UnitPrice       int64
	DiscountPercent float32
	FinalUnitPrice  int64
	Price           int64
}

type Invoice struct {
	Number      string
	Date        time.Time
	Customer    string
	Items       []InvoiceItem
	Description string
	// PreviousBalance is the signed balance in toman before this invoice.
	// Nil means no balance was supplied.
	PreviousBalance *int64
}

func (inv Invoice) BalanceBefore() int64 {
	if inv.PreviousBalance == nil {
		return 0
	}
	return *inv.PreviousBalance
}
