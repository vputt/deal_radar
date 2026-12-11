package domain

import "testing"

func TestProductValidate(t *testing.T) {
	tests := []struct {
		name    string
		modify  func(*Product)
		wantErr bool
	}{
		// Target price
		{name: "nil target price"},
		{
			name: "zero target price",
			modify: func(p *Product) {
				zero := int64(0)
				p.TargetPriceMinor = &zero
			},
		},
		{
			name: "positive target price",
			modify: func(p *Product) {
				price := int64(100)
				p.TargetPriceMinor = &price
			},
		},
		{
			name: "negative target price",
			modify: func(p *Product) {
				price := int64(-1)
				p.TargetPriceMinor = &price
			},
			wantErr: true,
		},

		// ID
		{name: "empty ID", modify: func(p *Product) { p.ID = "" }, wantErr: true},
		{name: "whitespace ID", modify: func(p *Product) { p.ID = " " }, wantErr: true},
		{name: "ID with leading space", modify: func(p *Product) { p.ID = " 1" }, wantErr: true},
		{name: "ID with trailing space", modify: func(p *Product) { p.ID = "1 " }, wantErr: true},

		// Title
		{name: "empty title", modify: func(p *Product) { p.Title = "" }, wantErr: true},
		{name: "whitespace title", modify: func(p *Product) { p.Title = " " }, wantErr: true},

		// Currency
		{name: "empty currency", modify: func(p *Product) { p.Currency = "" }, wantErr: true},
		{name: "whitespace currency", modify: func(p *Product) { p.Currency = " " }, wantErr: true},
		{name: "currency with leading space", modify: func(p *Product) { p.Currency = " USD" }, wantErr: true},
		{name: "currency with trailing space", modify: func(p *Product) { p.Currency = "USD " }, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := Product{
				ID:       "1",
				Title:    "Test Product",
				Currency: "USD",
			}

			if tt.modify != nil {
				tt.modify(&p)
			}

			before := p

			var beforeTarget int64
			if p.TargetPriceMinor != nil {
				beforeTarget = *p.TargetPriceMinor
			}

			err := p.Validate()

			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() = %v, wantErr = %v",
					err, tt.wantErr)
			}

			if p != before {
				t.Fatal("Validate() modified the product")
			}

			if p.TargetPriceMinor != nil &&
				*p.TargetPriceMinor != beforeTarget {
				t.Error("Validate() modified the target price")
			}
		})
	}
}
