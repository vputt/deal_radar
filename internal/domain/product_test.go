package domain

import "testing"

func TestProductValidate(t *testing.T) {
	valid := Product{ID: "item-1", Title: "Item", Currency: "RUB"}
	zero, negative := int64(0), int64(-1)
	for _, tc := range []struct {
		name    string
		change  func(*Product)
		wantErr bool
	}{
		{name: "valid"},
		{name: "zero target", change: func(p *Product) { p.TargetPriceMinor = &zero }},
		{name: "negative target", change: func(p *Product) { p.TargetPriceMinor = &negative }, wantErr: true},
		{name: "empty ID", change: func(p *Product) { p.ID = "" }, wantErr: true},
		{name: "spaced ID", change: func(p *Product) { p.ID = " item-1" }, wantErr: true},
		{name: "blank title", change: func(p *Product) { p.Title = " " }, wantErr: true},
		{name: "empty currency", change: func(p *Product) { p.Currency = "" }, wantErr: true},
		{name: "spaced currency", change: func(p *Product) { p.Currency = "RUB " }, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			product := valid
			if tc.change != nil {
				tc.change(&product)
			}
			if err := product.Validate(); (err != nil) != tc.wantErr {
				t.Fatalf("Validate() = %v, wantErr = %t", err, tc.wantErr)
			}
		})
	}
}
