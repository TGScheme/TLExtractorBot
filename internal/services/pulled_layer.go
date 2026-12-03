package services

import (
	"fmt"

	"github.com/Laky-64/gologging"
	"github.com/TGScheme/TLExtractorBot/internal/assets"
	"github.com/TGScheme/TLExtractorBot/internal/db"
)

func (s *Service) trackPackageLayer(update UpdateInfo, layer int) (int, error) {
	if update.Source != "android" {
		return 0, nil
	}
	previous, err := s.db.PackagesStore.GetPackageLayer(update.Package)
	if err = db.IgnoreNoRows(err); err != nil {
		return 0, err
	}
	if err = s.db.PackagesStore.SetPackageLayer(update.Package, int64(layer)); err != nil {
		return 0, err
	}
	return int(previous), nil
}

func (s *Service) announcePulled(update UpdateInfo, layer, previewLayer, packageLayer int, pulledLayer int64) error {
	official := s.scheme.UpstreamLayer()
	if update.Source != "android" || packageLayer != previewLayer || official == 0 || official >= previewLayer || pulledLayer == int64(previewLayer) {
		return s.bot.DropStatus()
	}
	gologging.Info(fmt.Sprintf("scheme: %s went back from layer %d to %d, announcing it", update.Package, previewLayer, layer))
	html := assets.Render("layer_pulled", map[string]any{
		"update":       update,
		"layer":        layer,
		"pulled_layer": previewLayer,
	})
	if err := s.bot.PublishRich(html, false, nil, nil); err != nil {
		return err
	}
	return s.db.SettingsStore.SetPulledLayer(int64(previewLayer))
}
