package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"time"
)

type pageData struct {
	GeneratedAt string
	Providers   []string

	Leaderboard []QualityRun
	AllRuns     []QualityRun
	DomainBoard []DomainRun
	SpeedBoard  []SpeedSummary

	TrendLabels    template.JS
	TrendDatasets  template.JS
	SubscoreBoard  template.JS
	SpeedTTFTSets  template.JS
	SpeedTPSSets   template.JS
	ScatterPoints  template.JS
	HeatmapRows    template.JS
	HeatmapCols    template.JS
}

func main() {
	resultsDir := flag.String("results", "results", "results directory")
	outputDir := flag.String("output", "docs", "output directory")
	flag.Parse()

	qualityRows, err := loadJSONL(*resultsDir, "bench-quality")
	if err != nil {
		fmt.Fprintf(os.Stderr, "load quality: %v\n", err)
		os.Exit(1)
	}
	speedRows, err := loadJSONL(*resultsDir, "bench-speed")
	if err != nil {
		fmt.Fprintf(os.Stderr, "load speed: %v\n", err)
		os.Exit(1)
	}
	domainRows, err := loadJSONL(*resultsDir, "bench-domain")
	if err != nil {
		fmt.Fprintf(os.Stderr, "load domain: %v\n", err)
		os.Exit(1)
	}

	qualityRuns := parseQualitySummaries(qualityRows)
	speedAggs := parseSpeedAggs(speedRows)
	speedBoard := speedSummaries(speedAggs)
	domainRuns := parseDomainSummaries(domainRows)
	promptCells := parsePromptCells(qualityRows, nil)
	promptCols := promptIDs(promptCells)

	board := qualityLeaderboard(qualityRuns)
	trendLabels, trendDS := buildTrendChart(qualityRuns)
	type subRow struct {
		Provider  string  `json:"provider"`
		Label     string  `json:"label"`
		Factual   float64 `json:"factual"`
		Reasoning float64 `json:"reasoning"`
		Format    float64 `json:"format"`
	}
	var subBoard []subRow
	for _, r := range board {
		subBoard = append(subBoard, subRow{
			Provider: r.Provider, Label: r.Label(),
			Factual: r.ExactMatch, Reasoning: r.ReasoningPass, Format: r.FormatPass,
		})
	}
	_, ttftDS := buildSpeedChart(speedAggs, "ttft")
	_, tpsDS := buildSpeedChart(speedAggs, "tps")
	scatter := buildScatter(qualityRuns, speedBoard)
	heatmap := buildHeatmap(promptCells, promptCols)

	providers := uniqueSorted(append(qualityProviders(qualityRuns), speedProviders(speedAggs)...))

	data := pageData{
		GeneratedAt:   time.Now().UTC().Format("2006-01-02 15:04 UTC"),
		Providers:     providers,
		Leaderboard:   board,
		AllRuns:       qualityRuns,
		DomainBoard:   domainLeaderboard(domainRuns),
		SpeedBoard:    speedBoard,
		TrendLabels:   mustJS(trendLabels),
		TrendDatasets: mustJS(trendDS),
		SubscoreBoard: mustJS(subBoard),
		SpeedTTFTSets: mustJS(ttftDS),
		SpeedTPSSets:  mustJS(tpsDS),
		ScatterPoints: mustJS(scatter),
		HeatmapRows:   mustJS(heatmap),
		HeatmapCols:   mustJS(promptCols),
	}

	if len(qualityRuns) == 0 {
		fmt.Fprintln(os.Stderr, "warning: no quality summary rows found")
	}

	if err := os.MkdirAll(*outputDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "mkdir: %v\n", err)
		os.Exit(1)
	}
	out := filepath.Join(*outputDir, "index.html")
	f, err := os.Create(out)
	if err != nil {
		fmt.Fprintf(os.Stderr, "create: %v\n", err)
		os.Exit(1)
	}
	defer f.Close()

	tmpl := template.Must(
		template.New("report").
			Delims("[[", "]]").
			Funcs(template.FuncMap{
				"pct": func(v float64) string { return fmt.Sprintf("%.0f%%", v*100) },
				"num": func(v float64) string { return fmt.Sprintf("%.1f", v) },
				"scoreClass": func(v float64) string {
					switch {
					case v >= 0.8:
						return "score-high"
					case v >= 0.6:
						return "score-mid"
					default:
						return "score-low"
					}
				},
				"inc": func(i int) int { return i + 1 },
				"hwLabel": func(chip string, memGB int) string {
					if chip == "" && memGB == 0 {
						return "—"
					}
					s := chip
					if memGB > 0 {
						if s != "" {
							s += " · "
						}
						s += fmt.Sprintf("%d GB", memGB)
					}
					return s
				},
			}).
			Parse(htmlTmpl),
	)

	if err := tmpl.Execute(f, data); err != nil {
		fmt.Fprintf(os.Stderr, "template: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("→ %s  (%d quality runs, %d models, %d speed, %d domain)\n",
		out, len(qualityRuns), len(board), len(speedBoard), len(data.DomainBoard))
}

func mustJS(v any) template.JS {
	b, _ := json.Marshal(v)
	return template.JS(b)
}
