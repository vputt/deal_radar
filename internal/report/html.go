package report

import (
	"dealradar/internal/app"
	"html/template"
	"io"
	"slices"
	"time"
)

type point struct {
	X, Y  int
	Price int64
}

func chart(prices []int64) []point {
	low, high := slices.Min(prices), slices.Max(prices)
	points := make([]point, len(prices))
	for i, price := range prices {
		x, y := 320, 60
		if len(prices) > 1 {
			x = 10 + i*620/(len(prices)-1)
		}
		if high > low {
			y = 110 - int(100*float64(price-low)/float64(high-low))
		}
		points[i] = point{X: x, Y: y, Price: price}
	}
	return points
}

var htmlReport = template.Must(template.New("report").Funcs(template.FuncMap{
	"chart":     chart,
	"last":      func(prices []int64) int64 { return prices[len(prices)-1] },
	"trend":     trendText,
	"timestamp": func(t time.Time) string { return t.UTC().Format(time.RFC3339) },
	"reason":    func(err error) string { _, _, message := errorDetails(err); return message },
}).Parse(`<!doctype html>
<html lang="ru"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Deal Radar — {{timestamp .GeneratedAt}}</title>
<style>
body{font:16px/1.5 system-ui;color:#192f3b;background:#f3f6f7;max-width:960px;margin:3rem auto;padding:0 1rem}
section{background:white;border-radius:12px;padding:1.5rem;margin:1rem 0;overflow:auto}
h1,h2{margin:0}strong,a{color:#086650}small{color:#526774}
table{width:100%;border-collapse:collapse;text-align:left}td,th{padding:.6rem;border-bottom:1px solid #dde5e8}
</style></head><body>
<h1>Deal Radar · {{.Status}}</h1>
<small>{{timestamp .GeneratedAt}} · Цены в минимальных единицах валюты</small>
{{range .Products}}<section>
<h2>{{.Product.Title}}</h2><small>{{.Product.ID}} · {{.Status}} · {{.Product.Currency}}</small>
{{with .BestOffer}}<p><strong>Лучшая цена — {{.Price.AmountMinor}} {{.Price.Currency}} у {{.ProviderID}}</strong></p>
{{else}}<p>Нет подходящих предложений</p>{{end}}
{{with .Product.TargetPriceMinor}}<p>Целевая цена — {{.}}</p>{{end}}
{{with .Trend}}<p>Динамика — {{trend .}}</p>{{end}}
{{with .Prices}}{{$points := chart .}}
<p>Лучшая цена по запускам · наблюдений {{len .}}</p>
<svg viewBox="0 0 640 120" role="img" aria-label="Изменение лучшей цены по запускам" style="width:100%;background:#f3f6f7">
<polyline fill="none" stroke="#086650" stroke-width="2" points="{{range $points}}{{.X}},{{.Y}} {{end}}"/>
{{range $points}}<circle cx="{{.X}}" cy="{{.Y}}" r="3" fill="#086650"><title>{{.Price}}</title></circle>{{end}}
</svg><small>Первая цена {{index . 0}} · последняя {{last .}}</small>
{{end}}
{{range .Alerts}}<p><strong>{{.Type}}</strong> · {{.ProviderID}} · {{.AmountMinor}} {{.Currency}}</p>{{end}}
{{if .Offers}}<table><thead><tr><th>Источник</th><th>Товар</th><th>Цена</th><th>В наличии</th><th>Доставка, дней</th></tr></thead>
<tbody>{{range .Offers}}<tr><td>{{.ProviderID}}</td><td><a href="{{.URL}}">{{.Title}}</a></td>
<td>{{.Price.AmountMinor}} {{.Price.Currency}}</td><td>{{if .Available}}да{{else}}нет{{end}}</td><td>{{.DeliveryDays}}</td></tr>{{end}}</tbody></table>{{end}}
<ul>{{range .Providers}}<li>{{.ProviderID}} · попыток {{.Attempts}} · {{if .Err}}{{reason .Err}}{{else}}OK{{end}}</li>{{end}}</ul>
</section>{{end}}</body></html>`))

// WriteHTML записывает автономный отчёт с экранированием данных провайдеров
func WriteHTML(w io.Writer, result app.RunResult) error {
	return htmlReport.Execute(w, result)
}
