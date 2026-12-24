package java

import (
	"bytes"
	"os"
	"path"
	"strings"

	"github.com/TGScheme/TLExtractorBot/internal/consts"
	"github.com/TGScheme/TLExtractorBot/internal/fsutil"
)

func getTlgenFile(workDir string) (string, error) {
	files, err := fsutil.GetFiles(path.Join(workDir, consts.TempTlgen))
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var content strings.Builder
	content.WriteString("public class " + consts.TlgenParent + " {\n")
	for _, file := range files {
		if file.IsDir || !strings.HasSuffix(file.Name, ".java") {
			continue
		}
		readFile, err := os.ReadFile(path.Join(file.FullPath, file.Name))
		if err != nil {
			return "", err
		}
		start := bytes.Index(readFile, []byte("public class "))
		if start < 0 {
			continue
		}
		class := bytes.ReplaceAll(readFile[start:], []byte("public class "+consts.TlgenPrefix), []byte("public static class TL_"))
		class = bytes.ReplaceAll(class, []byte("$"), []byte("."))
		content.Write(class)
		content.WriteString("\n\n")
	}
	content.WriteString("}")
	return content.String(), nil
}
