package app

import (
	"os"
	"sort"
	"strings"
)

// SetIni replaces keys in an emulator config.ini and appends the rest.
// Other lines, including comments, are kept.
func SetIni(path string, kv map[string]string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	text = strings.TrimRight(text, "\n")
	var keep []string
	if text != "" {
		for _, line := range strings.Split(text, "\n") {
			key, _, ok := strings.Cut(line, "=")
			key = strings.TrimSpace(key)
			if ok {
				if _, replace := kv[key]; replace {
					continue
				}
			}
			keep = append(keep, line)
		}
	}
	keys := make([]string, 0, len(kv))
	for k := range kv {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, line := range keep {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	for _, k := range keys {
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(kv[k])
		b.WriteByte('\n')
	}
	return os.WriteFile(path, []byte(b.String()), 0644)
}
