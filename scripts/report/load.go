package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type jsonlRow struct {
	Timestamp time.Time      `json:"timestamp"`
	Benchmark string         `json:"benchmark"`
	Provider  string         `json:"provider"`
	Model     string         `json:"model"`
	Metrics   map[string]any `json:"metrics"`
	Meta      map[string]any `json:"meta"`
}

func loadJSONL(dir, benchmark string) ([]jsonlRow, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rows []jsonlRow
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		path := filepath.Join(dir, e.Name(), benchmark+".jsonl")
		rows = append(rows, parseFile(path)...)
	}
	sort.Slice(rows, func(i, j int) bool {
		return rows[i].Timestamp.Before(rows[j].Timestamp)
	})
	return rows, nil
}

func parseFile(path string) []jsonlRow {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	var out []jsonlRow
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var r jsonlRow
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			continue
		}
		out = append(out, r)
	}
	return out
}

func entityKey(provider, model string) string {
	return provider + "/" + model
}

func displayLabel(provider, model string) string {
	return provider + " · " + model
}

func metaType(r jsonlRow) string {
	t, _ := r.Meta["type"].(string)
	return t
}

func hwFromMeta(meta map[string]any) (chip string, memGB int) {
	hw, ok := meta["hw"].(map[string]any)
	if !ok {
		return "", 0
	}
	if v, ok := hw["chip"].(string); ok {
		chip = v
	}
	if v, ok := hw["mem_gb"].(float64); ok {
		memGB = int(v)
	}
	return chip, memGB
}

func metricFloat(m map[string]any, key string) float64 {
	v, ok := m[key].(float64)
	if !ok {
		return 0
	}
	return v
}

func metricBool(m map[string]any, key string) bool {
	v, ok := m[key].(bool)
	return ok && v
}

func uniqueSorted(ss []string) []string {
	set := map[string]bool{}
	for _, s := range ss {
		set[s] = true
	}
	out := make([]string, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func trimProviderPrefix(key string) string {
	for _, p := range []string{"ollama/", "omlx/", "anthropic/", "openai/"} {
		key = strings.TrimPrefix(key, p)
	}
	return key
}
