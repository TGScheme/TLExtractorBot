package java

import (
	"regexp"

	"github.com/TGScheme/TLExtractorBot/internal/java/types"
)

var serializedConstructorRgx = regexp.MustCompile(`^\{\s*\w+\.writeInt32\((-?[0-9]+)\);`)

func addSerializedConstructor(class *types.AstClass) {
	if _, ok := class.Vars["constructor"]; ok {
		return
	}
	match := serializedConstructorRgx.FindStringSubmatch(class.Functions["serializeToStream"])
	if match == nil {
		return
	}
	class.Vars["constructor"] = &types.AstVar{Type: "int", Value: match[1]}
}
