package bot

import "strings"

func command(text string) (string, bool) {
	text = strings.TrimSpace(text)
	if text == "" || text[0] != '/' {
		return "", false
	}
	field := strings.Fields(text)[0]
	field = strings.TrimPrefix(field, "/")
	if i := strings.IndexByte(field, '@'); i >= 0 {
		field = field[:i]
	}
	if field == "" {
		return "", false
	}
	return field, true
}
