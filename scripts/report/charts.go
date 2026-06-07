package main

import (
	"sort"
)

type dataset struct {
	Label    string  `json:"label"`
	Color    string  `json:"color"`
	Data     []any   `json:"data"`
	Provider string  `json:"provider,omitempty"`
	Key      string  `json:"key,omitempty"`
}

type scatterPoint struct {
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Label    string  `json:"label"`
	Provider string  `json:"provider"`
	Key      string  `json:"key"`
	R        int     `json:"r"`
}

type heatmapRow struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Provider string `json:"provider"`
	Cells    []int  `json:"cells"`
}

var palette = []string{
	"#4e79a7", "#f28e2b", "#e15759", "#76b7b2",
	"#59a14f", "#edc948", "#b07aa1", "#ff9da7",
}

func colorFor(i int) string {
	return palette[i%len(palette)]
}

func buildTrendChart(runs []QualityRun) ([]string, []dataset) {
	labelSet := map[string]bool{}
	keySet := map[string]bool{}
	for _, r := range runs {
		labelSet[r.TimeLabel] = true
		keySet[r.Key] = true
	}

	labels := mapKeysBool(labelSet)
	keys := mapKeysBool(keySet)
	sort.Strings(labels)
	sort.Strings(keys)

	type point struct{ label string; score float64 }
	byKey := map[string][]point{}
	for _, r := range runs {
		byKey[r.Key] = append(byKey[r.Key], point{r.TimeLabel, r.OverallScore})
	}

	ds := make([]dataset, len(keys))
	for i, key := range keys {
		scores := map[string]float64{}
		for _, p := range byKey[key] {
			scores[p.label] = p.score
		}
		data := make([]any, len(labels))
		for j, l := range labels {
			if v, ok := scores[l]; ok {
				data[j] = v
			}
		}
		prov, model := splitKey(key)
		ds[i] = dataset{
			Label:    displayLabel(prov, model),
			Color:    colorFor(i),
			Data:     data,
			Provider: prov,
			Key:      key,
		}
	}
	return labels, ds
}

func (r QualityRun) Label() string {
	return displayLabel(r.Provider, r.Model)
}

func buildSpeedChart(aggs []SpeedAgg, field string) ([]string, []dataset) {
	prompts := []string{"short", "medium", "long"}
	keySet := map[string]bool{}
	for _, a := range aggs {
		keySet[a.Key] = true
	}
	keys := mapKeysBool(keySet)
	sort.Strings(keys)

	type slot struct{ ttft, tps float64; ok bool }
	table := map[string]map[string]slot{}
	for _, a := range aggs {
		if _, ok := table[a.Key]; !ok {
			table[a.Key] = map[string]slot{}
		}
		table[a.Key][a.PromptName] = slot{a.TTFTMs, a.TPS, true}
	}

	ds := make([]dataset, len(keys))
	for i, key := range keys {
		data := make([]any, len(prompts))
		for j, p := range prompts {
			if s, ok := table[key][p]; ok {
				switch field {
				case "ttft":
					data[j] = s.ttft
				default:
					data[j] = s.tps
				}
			}
		}
		prov, model := splitKey(key)
		ds[i] = dataset{
			Label:    displayLabel(prov, model),
			Color:    colorFor(i),
			Data:     data,
			Provider: prov,
			Key:      key,
		}
	}
	return prompts, ds
}

func buildScatter(quality []QualityRun, speed []SpeedSummary) []scatterPoint {
	qLatest := map[string]QualityRun{}
	for _, r := range quality {
		if ex, ok := qLatest[r.Key]; !ok || r.Timestamp.After(ex.Timestamp) {
			qLatest[r.Key] = r
		}
	}
	var pts []scatterPoint
	for _, s := range speed {
		q, ok := qLatest[s.Key]
		if !ok || s.ShortTPS == 0 {
			continue
		}
		pts = append(pts, scatterPoint{
			X: s.ShortTPS, Y: q.OverallScore,
			Label: s.Label, Provider: s.Provider, Key: s.Key,
			R: 8,
		})
	}
	sort.Slice(pts, func(i, j int) bool { return pts[i].Label < pts[j].Label })
	return pts
}

func buildHeatmap(cells []PromptCell, promptIDs []string) []heatmapRow {
	rowMap := map[string]*heatmapRow{}
	for _, c := range cells {
		if _, ok := rowMap[c.Key]; !ok {
			prov, _ := splitKey(c.Key)
			rowMap[c.Key] = &heatmapRow{Key: c.Key, Label: c.Label, Provider: prov}
		}
	}

	cellMap := map[string]map[string]bool{}
	for _, c := range cells {
		if _, ok := cellMap[c.Key]; !ok {
			cellMap[c.Key] = map[string]bool{}
		}
		cellMap[c.Key][c.ID] = c.Pass
	}

	var keys []string
	for k := range rowMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var rows []heatmapRow
	for _, k := range keys {
		row := rowMap[k]
		vals := make([]int, len(promptIDs))
		for i, id := range promptIDs {
			if pass, ok := cellMap[k][id]; ok {
				if pass {
					vals[i] = 1
				} else {
					vals[i] = -1
				}
			}
		}
		row.Cells = vals
		rows = append(rows, *row)
	}
	return rows
}

func promptIDs(cells []PromptCell) []string {
	seen := map[string]bool{}
	var ids []string
	for _, c := range cells {
		if !seen[c.ID] {
			seen[c.ID] = true
			ids = append(ids, c.ID)
		}
	}
	sort.Strings(ids)
	return ids
}

func splitKey(key string) (provider, model string) {
	i := len(key)
	for j, ch := range key {
		if ch == '/' {
			i = j
			break
		}
	}
	if i < len(key) {
		return key[:i], key[i+1:]
	}
	return key, ""
}

func mapKeysBool(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
