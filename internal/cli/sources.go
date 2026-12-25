package cli

import (
	"dealradar/internal/app"
	"dealradar/internal/config"
	"dealradar/internal/httpclient"
	"dealradar/internal/provider"
	"fmt"
)

// buildSources создает источники в порядке провайдеров из конфигурации
func buildSources(providers []config.ProviderConfig, client *httpclient.Client, opts options) ([]app.Source, error) {
	sources := make([]app.Source, 0, len(providers))
	for _, settings := range providers {
		providerClient := client.WithInterval(opts.interval).WithBreaker(opts.breakerErrors, opts.breakerPause)
		var decoder provider.Decoder
		switch settings.Adapter {
		case "a":
			decoder = provider.DecodeA
		case "b":
			decoder = provider.DecodeB
		case "c":
			decoder = provider.DecodeC
		case "d":
			sources = append(sources, provider.SourceD{ProviderID: settings.ID, Endpoint: settings.Endpoint, Client: providerClient})
			continue
		default:
			return nil, fmt.Errorf("provider %q: unknown adapter %q", settings.ID, settings.Adapter)
		}
		source, err := provider.NewHTTPSource(settings.ID, settings.Endpoint, decoder, providerClient)
		if err != nil {
			return nil, fmt.Errorf("provider %q: %w", settings.ID, err)
		}
		sources = append(sources, source)
	}
	return sources, nil
}
