package main

import (
	"sort"
	"time"
)

type QualityRun struct {
	Key           string
	Date          string
	Model         string
	Provider      string
	OverallScore  float64
	ExactMatch    float64
	ReasoningPass float64
	FormatPass    float64
	Consistency   float64
	HasConsistency bool
	Chip          string
	MemGB         int
	Timestamp     time.Time
	TimeLabel     string
}

type PromptCell struct {
	ID     string
	Type   string
	Pass   bool
	Key    string
	Label  string
}

func parseQualitySummaries(rows []jsonlRow) []QualityRun {
	var runs []QualityRun
	for _, r := range rows {
		if metaType(r) != "summary" {
			continue
		}
		run := QualityRun{
			Key:       entityKey(r.Provider, r.Model),
			Date:      r.Timestamp.Format("2006-01-02"),
			Model:     r.Model,
			Provider:  r.Provider,
			Timestamp: r.Timestamp,
			TimeLabel: r.Timestamp.Format("2006-01-02 15:04"),
		}
		run.OverallScore = metricFloat(r.Metrics, "overall_score")
		run.ExactMatch = metricFloat(r.Metrics, "exact_match")
		run.ReasoningPass = metricFloat(r.Metrics, "reasoning_pass")
		run.FormatPass = metricFloat(r.Metrics, "format_pass")
		if v, ok := r.Metrics["consistency"].(float64); ok {
			run.Consistency = v
			run.HasConsistency = true
		}
		run.Chip, run.MemGB = hwFromMeta(r.Meta)
		runs = append(runs, run)
	}
	sort.Slice(runs, func(i, j int) bool {
		return runs[i].Timestamp.Before(runs[j].Timestamp)
	})
	return runs
}

func qualityLeaderboard(runs []QualityRun) []QualityRun {
	latest := map[string]QualityRun{}
	for _, r := range runs {
		if ex, ok := latest[r.Key]; !ok || r.Timestamp.After(ex.Timestamp) {
			latest[r.Key] = r
		}
	}
	board := make([]QualityRun, 0, len(latest))
	for _, r := range latest {
		board = append(board, r)
	}
	sort.Slice(board, func(i, j int) bool {
		return board[i].OverallScore > board[j].OverallScore
	})
	return board
}

func parsePromptCells(rows []jsonlRow, keys []string) []PromptCell {
	latestRun := map[string]time.Time{}
	for _, r := range rows {
		t := metaType(r)
		if t != "factual" && t != "reasoning" && t != "format" {
			continue
		}
		key := entityKey(r.Provider, r.Model)
		if ts, ok := latestRun[key]; !ok || r.Timestamp.After(ts) {
			latestRun[key] = r.Timestamp
		}
	}

	type cellKey struct{ runKey, id string }
	seen := map[cellKey]PromptCell{}
	for _, r := range rows {
		t := metaType(r)
		if t != "factual" && t != "reasoning" && t != "format" {
			continue
		}
		key := entityKey(r.Provider, r.Model)
		if r.Timestamp != latestRun[key] {
			continue
		}
		id, _ := r.Meta["id"].(string)
		ck := cellKey{key, id}
		seen[ck] = PromptCell{
			ID:    id,
			Type:  t,
			Pass:  metricBool(r.Metrics, "pass"),
			Key:   key,
			Label: displayLabel(r.Provider, r.Model),
		}
	}

	var cells []PromptCell
	for _, c := range seen {
		cells = append(cells, c)
	}
	sort.Slice(cells, func(i, j int) bool {
		if cells[i].Key != cells[j].Key {
			return cells[i].Key < cells[j].Key
		}
		if cells[i].Type != cells[j].Type {
			return cells[i].Type < cells[j].Type
		}
		return cells[i].ID < cells[j].ID
	})

	_ = keys
	return cells
}

func qualityProviders(runs []QualityRun) []string {
	var ps []string
	for _, r := range runs {
		ps = append(ps, r.Provider)
	}
	return uniqueSorted(ps)
}
