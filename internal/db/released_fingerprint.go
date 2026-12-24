package db

import (
	"cmp"
	"crypto/md5"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"

	"github.com/TGScheme/TLExtractorBot/internal/db/models"
	"github.com/TGScheme/TLExtractorBot/internal/telegram/scheme/types"
)

type releasedKey struct {
	kind  string
	crc32 int64
}

func ReleasedFingerprint(released types.ReleasedLayer) string {
	seen := make(map[releasedKey]bool)
	var keys []releasedKey
	add := func(kind models.TlKindEnum, objects []types.ReleasedConstructor) {
		for _, o := range objects {
			key := releasedKey{string(kind), ParseID(o.ID)}
			if !seen[key] {
				seen[key] = true
				keys = append(keys, key)
			}
		}
	}
	add(models.TlKindEnumConstructor, released.Constructors)
	add(models.TlKindEnumMethod, released.Methods)
	slices.SortFunc(keys, func(a, b releasedKey) int {
		return cmp.Or(strings.Compare(a.kind, b.kind), cmp.Compare(a.crc32, b.crc32))
	})
	parts := make([]string, len(keys))
	for i, key := range keys {
		parts[i] = key.kind + ":" + strconv.FormatInt(key.crc32, 10)
	}
	sum := md5.Sum([]byte(strings.Join(parts, ",")))
	return hex.EncodeToString(sum[:])
}
