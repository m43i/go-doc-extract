package chunking

import "strings"

var shortformTokenSet = map[string]bool{
	"dr": true, "prof": true, "nr": true, "abs": true, "art": true,
	"vgl": true, "bzw": true, "ca": true, "hr": true, "fr": true,
	"usw": true, "etc": true, "inkl": true, "zzgl": true, "insb": true,
	"z": true, "b": true, "u": true,
}

func isShortformToken(token string) bool {
	if token == "" {
		return false
	}
	if len([]rune(token)) == 1 {
		return true
	}
	return shortformTokenSet[strings.ToLower(token)]
}
