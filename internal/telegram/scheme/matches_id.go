package scheme

import (
	"strconv"
	"strings"

	"github.com/TGScheme/TLExtractorBot/internal/telegram/scheme/types"
)

func MatchesID(name, result string, params []types.Parameter, constructor string) bool {
	id, err := strconv.ParseUint(ParseConstructor(constructor), 16, 32)
	if err != nil {
		return false
	}
	var representation strings.Builder
	representation.WriteString(name)
	for _, param := range params {
		representation.WriteString(" " + param.Name + ":" + param.Type)
	}
	representation.WriteString(" = " + result)
	return inferIDFromText(representation.String()) == uint32(id)
}
