package services

import (
	"fmt"

	"github.com/Laky-64/gologging"
	"github.com/TGScheme/TLExtractorBot/internal/assets"
	"github.com/TGScheme/TLExtractorBot/internal/telegram/scheme"
	schemeTypes "github.com/TGScheme/TLExtractorBot/internal/telegram/scheme/types"
)

func schemeObjects(full *schemeTypes.TLFullScheme) []schemeTypes.TLInterface {
	var objects []schemeTypes.TLInterface
	for _, part := range []*schemeTypes.TLScheme{&full.MainApi, &full.E2EApi} {
		objects = append(objects, part.GetConstructors()...)
		objects = append(objects, part.GetMethods()...)
	}
	return objects
}

func schemeIDs(full *schemeTypes.TLFullScheme) map[string]bool {
	ids := make(map[string]bool)
	for _, object := range schemeObjects(full) {
		ids[scheme.ParseConstructor(object.Constructor())] = true
	}
	return ids
}

func keepsPreviewContent(fullScheme, preview, stable *schemeTypes.TLFullScheme) bool {
	current, previewIDs, stableIDs := schemeIDs(fullScheme), schemeIDs(preview), schemeIDs(stable)
	var novel, kept int
	for id := range previewIDs {
		if !stableIDs[id] {
			novel++
			if current[id] {
				kept++
			}
		}
	}
	for id := range stableIDs {
		if !previewIDs[id] && current[id] {
			return false
		}
	}
	return kept*2 > novel
}

func renumberScheme(full *schemeTypes.TLFullScheme, from, to int) {
	for _, object := range schemeObjects(full) {
		if object.GetLayer() == from {
			object.SetLayer(to)
		}
	}
	if full.Layer == from {
		full.Layer = to
	}
}

func (s *Service) renamedLayer(fullScheme, preview, stable *schemeTypes.TLFullScheme) (bool, error) {
	if preview == nil || stable == nil || fullScheme.Layer <= stable.Layer {
		return false, nil
	}
	path, err := s.db.PagesStore.GetLayerPagePath(int64(fullScheme.Layer))
	if err != nil || path != "" {
		return false, err
	}
	return keepsPreviewContent(fullScheme, preview, stable), nil
}

func (s *Service) renameLayer(fullScheme, preview *schemeTypes.TLFullScheme) error {
	from, to := preview.Layer, fullScheme.Layer
	gologging.Info(fmt.Sprintf("scheme: layer %d was renumbered to %d, keeping its history", from, to))
	if err := s.db.RenameLayer(from, to); err != nil {
		return err
	}
	renumberScheme(preview, from, to)
	renumberScheme(fullScheme, from, to)
	return nil
}

func (s *Service) announceRenamed(update UpdateInfo, layer int, renamedFrom int64) error {
	html := assets.Render("layer_renamed", map[string]any{
		"update":    update,
		"layer":     layer,
		"old_layer": renamedFrom,
	})
	if err := s.bot.PublishRich(html, false, nil, nil); err != nil {
		return err
	}
	return s.db.PagesStore.ClearLayerRenamedFrom(int64(layer))
}
