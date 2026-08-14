package schemas

import (
	"embed"
	"path/filepath"
	"sort"
	"strings"
)

//go:embed *.schema.json
var files embed.FS

func Names() []string {
	entries, err := files.ReadDir(".")
	if err != nil {
		return nil
	}
	result := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".schema.json") {
			continue
		}
		result = append(result, strings.TrimSuffix(entry.Name(), ".schema.json"))
	}
	sort.Strings(result)
	return result
}

func Get(name string) ([]byte, bool) {
	name = filepath.Base(name)
	if strings.HasSuffix(name, ".schema.json") {
		name = strings.TrimSuffix(name, ".schema.json")
	}
	data, err := files.ReadFile(name + ".schema.json")
	if err != nil {
		return nil, false
	}
	return data, true
}
