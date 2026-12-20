package app

import "time"

// PriceTrend хранит сводку цен за период в минимальных единицах валюты товара
type PriceTrend struct {
	From            time.Time `json:"from"`
	Count           int       `json:"count"`
	First           int64     `json:"firstMinor"`
	Last            int64     `json:"lastMinor"`
	Min             int64     `json:"minMinor"`
	Max             int64     `json:"maxMinor"`
	Change          int64     `json:"changeMinor"`
	firstAt, lastAt time.Time
}

// Add учитывает время наблюдения независимо от порядка строк в истории
func (t *PriceTrend) Add(at time.Time, amount int64) {
	if at.Before(t.From) {
		return
	}
	if t.Count == 0 {
		t.Min, t.Max = amount, amount
	}
	if t.Count == 0 || at.Before(t.firstAt) {
		t.firstAt, t.First = at, amount
	}
	if t.Count == 0 || !at.Before(t.lastAt) {
		t.lastAt, t.Last = at, amount
	}
	t.Min, t.Max = min(t.Min, amount), max(t.Max, amount)
	t.Change = t.Last - t.First
	t.Count++
}
