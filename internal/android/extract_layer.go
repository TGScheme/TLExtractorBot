package android

import (
	"errors"
	"os"
	"path"
	"regexp"
	"strconv"

	"github.com/TGScheme/TLExtractorBot/internal/consts"
	"github.com/TGScheme/TLExtractorBot/internal/java"
)

var layerPatterns = []*regexp.Regexp{
	regexp.MustCompile(`this\.layer = ([0-9]+);`),
	regexp.MustCompile(`static final int LAYER = ([0-9]+);`),
}

func extractLayer(workDir string) (int, error) {
	fileNames := []string{"TLRPC.java"}
	if !java.IsUnified(workDir) {
		fileNames = []string{"TLRPC$Message.java", "TLRPC.java"}
	}
	for _, pattern := range layerPatterns {
		for _, fileName := range fileNames {
			content, err := os.ReadFile(path.Join(workDir, consts.TempSources, fileName))
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return -1, err
			}
			if match := pattern.FindSubmatch(content); match != nil {
				return strconv.Atoi(string(match[1]))
			}
		}
	}
	return -1, errors.New("the layer was not found in the tgnet sources")
}
