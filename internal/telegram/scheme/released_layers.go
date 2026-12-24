package scheme

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/TGScheme/TLExtractorBot/internal/consts"
	"github.com/TGScheme/TLExtractorBot/internal/telegram/scheme/types"
	"regexp"
	"strconv"
	"time"

	"github.com/Laky-64/gologging"
	"github.com/Laky-64/http"
	"github.com/TGScheme/TLExtractorBot/internal/db"
)

const fallbackRetryDelay = 10 * time.Minute

func (ctx *Client) releasedFingerprints() (map[int]string, error) {
	if ctx.fingerprints != nil {
		return ctx.fingerprints, nil
	}
	rows, err := ctx.db.ReleasedStore.ListReleasedFingerprints()
	if err != nil {
		return nil, err
	}
	fingerprints := make(map[int]string, len(rows))
	for _, row := range rows {
		fingerprints[int(row.Layer)] = row.Fingerprint
	}
	ctx.fingerprints = fingerprints
	return fingerprints, nil
}

func sameFingerprint(fingerprints map[int]string, layer int, fingerprint string) int {
	for other, value := range fingerprints {
		if other != layer && value == fingerprint {
			return other
		}
	}
	return 0
}

func (ctx *Client) shouldFetch(layer, startLayer int, fingerprints map[int]string) bool {
	if tried, ok := ctx.fallbackTry[layer]; ok {
		return time.Since(tried) >= fallbackRetryDelay
	}
	fingerprint, stored := fingerprints[layer]
	if !stored {
		return layer >= startLayer
	}
	for other, value := range fingerprints {
		if other < layer && value == fingerprint {
			return true
		}
	}
	return false
}

func (ctx *Client) invalidateRemoved() {
	ctx.syncDep.Lock()
	defer ctx.syncDep.Unlock()
	ctx.removedComputed = false
}

func (ctx *Client) RefreshReleasedLayers() (latestVersion int, forceNoUpdate bool, err error) {
	if !ctx.releasedMutex.TryLock() {
		return 0, false, nil
	}
	defer ctx.releasedMutex.Unlock()
	res, err := http.ExecuteRequest(fmt.Sprintf("%s/schema", consts.MainReleasedTL))
	if err != nil {
		return 0, false, err
	}
	var versionsAvailable []int
	if rgx := regexp.MustCompile(`<li><a href="\?layer=([0-9]+)">`).FindAllStringSubmatch(res.String(), -1); len(rgx) > 0 {
		for _, v := range rgx {
			parsedLayer, _ := strconv.Atoi(v[1])
			versionsAvailable = append(versionsAvailable, parsedLayer)
		}
	}
	if len(versionsAvailable) == 0 {
		return 0, false, errors.New("failed to get the latest version of the TL scheme")
	}
	versionsAvailable = versionsAvailable[1:]
	startLayer := versionsAvailable[0]
	known, err := ctx.db.ReleasedStore.GetMaxReleasedLayer()
	if err != nil {
		return 0, false, err
	}
	if known == 0 {
		forceNoUpdate = true
	} else {
		startLayer = int(known)
	}
	latestVersion = versionsAvailable[len(versionsAvailable)-1]
	fingerprints, err := ctx.releasedFingerprints()
	if err != nil {
		return 0, false, err
	}
	for _, layer := range versionsAvailable {
		if !ctx.shouldFetch(layer, startLayer, fingerprints) {
			continue
		}
		tlRes, reqErr := http.ExecuteRequest(
			fmt.Sprintf("%s/schema/json", consts.MainReleasedTL),
			http.Cookies(map[string]string{
				"stel_dev_layer": strconv.Itoa(layer),
			}),
		)
		if reqErr != nil {
			return 0, false, reqErr
		}
		var releasedLayer types.ReleasedLayer
		if reqErr = json.Unmarshal(tlRes.Body, &releasedLayer); reqErr != nil {
			return 0, false, reqErr
		}
		fingerprint := db.ReleasedFingerprint(releasedLayer)
		if other := sameFingerprint(fingerprints, layer, fingerprint); other != 0 {
			ctx.fallbackTry[layer] = time.Now()
			if _, stored := fingerprints[layer]; stored {
				if reqErr = ctx.db.ReleasedStore.DeleteReleasedLayer(int64(layer)); reqErr != nil {
					return 0, false, reqErr
				}
				delete(fingerprints, layer)
				ctx.invalidateRemoved()
			}
			gologging.Warn(fmt.Sprintf("corefork: layer %d is still served as layer %d, retrying later", layer, other))
			continue
		}
		delete(ctx.fallbackTry, layer)
		if fingerprints[layer] == fingerprint {
			continue
		}
		if reqErr = ctx.db.ReplaceReleasedLayer(layer, releasedLayer); reqErr != nil {
			return 0, false, reqErr
		}
		fingerprints[layer] = fingerprint
		ctx.invalidateRemoved()
	}
	return latestVersion, forceNoUpdate, nil
}
