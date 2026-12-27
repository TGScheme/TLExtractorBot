package services

import (
	"fmt"
	"slices"

	"github.com/Laky-64/gologging"
	"github.com/TGScheme/TLExtractorBot/internal/android"
	"github.com/TGScheme/TLExtractorBot/internal/db"
	"github.com/TGScheme/TLExtractorBot/internal/telegram/scheme"
	schemeTypes "github.com/TGScheme/TLExtractorBot/internal/telegram/scheme/types"
)

const maxRemovalRatio = 0.10

func resolveDropped(previous, extracted []string, dropped map[string]int64, build int64) (missing, restored []string, excluded map[string]bool) {
	present := make(map[string]bool, len(extracted))
	for _, id := range extracted {
		present[id] = true
	}
	for _, id := range previous {
		if !present[id] {
			missing = append(missing, id)
		}
	}
	excluded = make(map[string]bool, len(dropped)+len(missing))
	for _, id := range missing {
		excluded[id] = true
	}
	for id, droppedAt := range dropped {
		if present[id] && droppedAt < build {
			restored = append(restored, id)
			continue
		}
		excluded[id] = true
	}
	return missing, restored, excluded
}

func trustUpstream(upstream map[string]bool, missing, restored []string, excluded map[string]bool, dropped map[string]int64) ([]string, []string) {
	if len(upstream) == 0 {
		return missing, restored
	}
	missing = slices.DeleteFunc(missing, func(id string) bool { return upstream[id] })
	for id := range excluded {
		if !upstream[id] {
			continue
		}
		delete(excluded, id)
		if _, ok := dropped[id]; ok && !slices.Contains(restored, id) {
			restored = append(restored, id)
		}
	}
	return missing, restored
}

func unshippedObjects(preview *schemeTypes.TLFullScheme, extracted []string, dropped map[string]int64, coverage android.Coverage) map[string]bool {
	if preview == nil || coverage == android.CoverageFull {
		return nil
	}
	present := make(map[string]bool, len(extracted))
	for _, id := range extracted {
		present[id] = true
	}
	unshipped := make(map[string]bool)
	for _, part := range []*schemeTypes.TLScheme{&preview.MainApi, &preview.E2EApi} {
		objects := part.GetMethods()
		if coverage == android.CoverageUsedObjects {
			objects = append(objects, part.GetConstructors()...)
		}
		for _, object := range objects {
			id := scheme.ParseConstructor(object.Constructor())
			if _, isDropped := dropped[id]; !present[id] && !isDropped {
				unshipped[id] = true
			}
		}
	}
	return unshipped
}

func withoutOrphanMethods(fullScheme, preview *schemeTypes.TLFullScheme, unshipped map[string]bool) map[string]bool {
	if preview == nil {
		return unshipped
	}
	declared := make(map[string]bool)
	for _, part := range []*schemeTypes.TLScheme{&fullScheme.MainApi, &fullScheme.E2EApi} {
		for _, constructor := range part.Constructors {
			declared[constructor.Type] = true
		}
	}
	for _, part := range []*schemeTypes.TLScheme{&preview.MainApi, &preview.E2EApi} {
		for _, constructor := range part.Constructors {
			if unshipped[scheme.ParseConstructor(constructor.Constructor())] {
				declared[constructor.Type] = true
			}
		}
	}
	for _, part := range []*schemeTypes.TLScheme{&preview.MainApi, &preview.E2EApi} {
		for _, method := range part.Methods {
			if result := android.BaseType(method.Type); !declared[result] && !android.IsBuiltinType(result) {
				delete(unshipped, scheme.ParseConstructor(method.Constructor()))
			}
		}
	}
	return unshipped
}

func otherPackageObjects(others, extracted []string, excluded map[string]bool) map[string]bool {
	present := make(map[string]bool, len(extracted))
	for _, id := range extracted {
		present[id] = true
	}
	kept := make(map[string]bool)
	for _, id := range others {
		if !present[id] && !excluded[id] {
			kept[id] = true
		}
	}
	return kept
}

func (s *Service) applyDropped(update UpdateInfo, fullScheme, preview *schemeTypes.TLFullScheme, extracted []string, coverage android.Coverage) error {
	previous, err := s.db.LoadExtractedObjects(update.Package)
	if err != nil {
		return err
	}
	dropped, err := s.db.LoadDroppedObjects()
	if err != nil {
		return err
	}
	build := int64(update.BuildNumber)
	missing, restored, excluded := resolveDropped(previous, extracted, dropped, build)
	unshipped := unshippedObjects(preview, extracted, dropped, coverage)
	missing = slices.DeleteFunc(missing, func(id string) bool { return unshipped[id] })
	for id := range unshipped {
		delete(excluded, id)
	}
	if len(previous) > 0 && float64(len(missing)) > float64(len(previous))*maxRemovalRatio {
		return fmt.Errorf(
			"the app dropped %d of %d objects, refusing to publish a likely broken extraction",
			len(missing), len(previous),
		)
	}
	missing, restored = trustUpstream(s.scheme.UpstreamObjects(fullScheme.Layer), missing, restored, excluded, dropped)
	for _, id := range missing {
		if err = s.db.SetDroppedObject(id, build); err != nil {
			return err
		}
	}
	for _, id := range restored {
		if err = s.db.RestoreDroppedObject(id); err != nil {
			return err
		}
	}
	if removed := scheme.RemoveObjects(fullScheme, excluded); removed > 0 {
		gologging.Info(fmt.Sprintf(
			"scheme: kept %d objects dropped by the app out of the scheme (%d newly missing from %s)",
			removed, len(missing), update.Package,
		))
	}
	others, err := s.db.LoadOtherExtractedObjects(update.Package)
	if err != nil {
		return err
	}
	if kept := scheme.KeepObjects(fullScheme, preview, otherPackageObjects(others, extracted, excluded)); kept > 0 {
		gologging.Info(fmt.Sprintf("scheme: kept %d objects that only the other apk packages carry", kept))
	}
	if kept := scheme.KeepObjects(fullScheme, preview, withoutOrphanMethods(fullScheme, preview, unshipped)); kept > 0 {
		gologging.Info(fmt.Sprintf("scheme: kept %d objects that %s no longer ships", kept, update.Package))
	}
	return db.IgnoreNoRows(s.db.SaveExtractedObjects(update.Package, extracted))
}
