package main

import (
	"sort"
	"time"
)

type DomainRun struct {
	Key         string
	Provider    string
	Model       string
	Label       string
	Suite       string
	SuiteScore  float64
	Passed      int
	Total       int
	Timestamp   time.Time
	TimeLabel   string
}

func parseDomainSummaries(rows []jsonlRow) []DomainRun {
	var runs []DomainRun
	for _, r := range rows {
		if metaType(r) != "summary" {
			continue
		}
		suite, _ := r.Meta["suite"].(string)
		run := DomainRun{
			Key:       entityKey(r.Provider, r.Model),
			Provider:  r.Provider,
			Model:     r.Model,
			Label:     displayLabel(r.Provider, r.Model),
			Suite:     suite,
			Timestamp: r.Timestamp,
			TimeLabel: r.Timestamp.Format("2006-01-02 15:04"),
		}
		run.SuiteScore = metricFloat(r.Metrics, "suite_score")
		run.Passed = int(metricFloat(r.Metrics, "prompts_passed"))
		run.Total = int(metricFloat(r.Metrics, "prompts_total"))
		runs = append(runs, run)
	}
	sort.Slice(runs, func(i, j int) bool {
		return runs[i].Timestamp.After(runs[j].Timestamp)
	})
	return runs
}

func domainLeaderboard(runs []DomainRun) []DomainRun {
	latest := map[string]DomainRun{}
	for _, r := range runs {
		k := r.Key + "/" + r.Suite
		if ex, ok := latest[k]; !ok || r.Timestamp.After(ex.Timestamp) {
			latest[k] = r
		}
	}
	board := make([]DomainRun, 0, len(latest))
	for _, r := range latest {
		board = append(board, r)
	}
	sort.Slice(board, func(i, j int) bool {
		return board[i].SuiteScore > board[j].SuiteScore
	})
	return board
}
