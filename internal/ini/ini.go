// Package ini edits Android AVD config.ini files (flat key=value lines).
package ini

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Apply returns content with every key in kv set to its value. Existing keys
// are updated in place (keeping their position), unrelated lines and comments
// are preserved, and new keys are appended in sorted order.
func Apply(content string, kv map[string]string) string {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(strings.TrimRight(content, "\n"), "\n")
	if content == "" {
		lines = nil
	}
	done := map[string]bool{}
	out := make([]string, 0, len(lines)+len(kv))
	for _, line := range lines {
		key, _, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if v, has := kv[key]; ok && has {
			if !done[key] { // drop duplicate definitions of the same key
				out = append(out, key+"="+v)
				done[key] = true
			}
			continue
		}
		out = append(out, line)
	}
	var missing []string
	for k := range kv {
		if !done[k] {
			missing = append(missing, k)
		}
	}
	sort.Strings(missing)
	for _, k := range missing {
		out = append(out, k+"="+kv[k])
	}
	return strings.Join(out, "\n") + "\n"
}

// Get returns the value of key in content.
func Get(content, key string) (string, bool) {
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		k, v, ok := strings.Cut(line, "=")
		if ok && strings.TrimSpace(k) == key {
			return strings.TrimSpace(v), true
		}
	}
	return "", false
}

// Update applies kv to the file at path, writing atomically.
func Update(path string, kv map[string]string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.WriteString(Apply(string(data), kv)); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}
