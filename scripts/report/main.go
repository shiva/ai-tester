package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

var palette = []string{
	"#4e79a7", "#f28e2b", "#e15759", "#76b7b2",
	"#59a14f", "#edc948", "#b07aa1", "#ff9da7",
}

type jsonlRow struct {
	Timestamp time.Time      `json:"timestamp"`
	Benchmark string         `json:"benchmark"`
	Provider  string         `json:"provider"`
	Model     string         `json:"model"`
	Metrics   map[string]any `json:"metrics"`
	Meta      map[string]any `json:"meta"`
}

type QualityRun struct {
	Date          string
	Model         string
	Provider      string
	OverallScore  float64
	ExactMatch    float64
	ReasoningPass float64
	FormatPass    float64
	Chip          string
	MemGB         int
	OSVer         string
	Timestamp     time.Time
}

type dataset struct {
	Label string `json:"label"`
	Color string `json:"color"`
	Data  []any  `json:"data"`
}

type pageData struct {
	GeneratedAt   string
	Leaderboard   []QualityRun
	AllRuns       []QualityRun
	ChartLabels   template.JS
	ChartDatasets template.JS
}

func main() {
	resultsDir := flag.String("results", "results", "results directory")
	outputDir  := flag.String("output",  "docs",    "output directory")
	flag.Parse()

	runs, err := loadQualityRuns(*resultsDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "load: %v\n", err)
		os.Exit(1)
	}
	if len(runs) == 0 {
		fmt.Fprintln(os.Stderr, "warning: no quality summary rows found")
	}

	labels, datasets := buildChart(runs)
	labelsJSON,   _ := json.Marshal(labels)
	datasetsJSON, _ := json.Marshal(datasets)

	data := pageData{
		GeneratedAt:   time.Now().UTC().Format("2006-01-02 15:04 UTC"),
		Leaderboard:   leaderboard(runs),
		AllRuns:       runs,
		ChartLabels:   template.JS(labelsJSON),
		ChartDatasets: template.JS(datasetsJSON),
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
	fmt.Printf("→ %s  (%d runs, %d models)\n", out, len(runs), len(data.Leaderboard))
}

func loadQualityRuns(dir string) ([]QualityRun, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var runs []QualityRun
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		path := filepath.Join(dir, e.Name(), "bench-quality.jsonl")
		runs = append(runs, parseQualityFile(path, e.Name())...)
	}
	sort.Slice(runs, func(i, j int) bool {
		return runs[i].Timestamp.Before(runs[j].Timestamp)
	})
	return runs, nil
}

func parseQualityFile(path, date string) []QualityRun {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	var out []QualityRun
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var r jsonlRow
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			continue
		}
		if t, _ := r.Meta["type"].(string); t != "summary" {
			continue
		}
		run := QualityRun{
			Date:      date,
			Model:     r.Model,
			Provider:  r.Provider,
			Timestamp: r.Timestamp,
		}
		if v, ok := r.Metrics["overall_score"].(float64);  ok { run.OverallScore  = v }
		if v, ok := r.Metrics["exact_match"].(float64);    ok { run.ExactMatch    = v }
		if v, ok := r.Metrics["reasoning_pass"].(float64); ok { run.ReasoningPass = v }
		if v, ok := r.Metrics["format_pass"].(float64);    ok { run.FormatPass    = v }
		if hw, ok := r.Meta["hw"].(map[string]any); ok {
			if v, ok := hw["chip"].(string);   ok { run.Chip  = v }
			if v, ok := hw["os"].(string);     ok { run.OSVer = v }
			if v, ok := hw["mem_gb"].(float64); ok { run.MemGB = int(v) }
		}
		out = append(out, run)
	}
	return out
}

func leaderboard(runs []QualityRun) []QualityRun {
	latest := map[string]QualityRun{}
	for _, r := range runs {
		key := r.Provider + "/" + r.Model
		if ex, ok := latest[key]; !ok || r.Timestamp.After(ex.Timestamp) {
			latest[key] = r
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

func buildChart(runs []QualityRun) ([]string, []dataset) {
	dateSet  := map[string]bool{}
	modelSet := map[string]bool{}
	for _, r := range runs {
		dateSet[r.Date] = true
		modelSet[r.Provider+"/"+r.Model] = true
	}

	dates  := mapKeys(dateSet)
	models := mapKeys(modelSet)
	sort.Strings(dates)
	sort.Strings(models)

	type key struct{ model, date string }
	best := map[key]float64{}
	for _, r := range runs {
		k := key{r.Provider + "/" + r.Model, r.Date}
		if v, ok := best[k]; !ok || r.OverallScore > v {
			best[k] = r.OverallScore
		}
	}

	ds := make([]dataset, len(models))
	for i, m := range models {
		data := make([]any, len(dates))
		for j, d := range dates {
			if v, ok := best[key{m, d}]; ok {
				data[j] = v
			}
		}
		label := strings.TrimPrefix(strings.TrimPrefix(m, "ollama/"), "omlx/")
		ds[i] = dataset{Label: label, Color: palette[i%len(palette)], Data: data}
	}
	return dates, ds
}

func mapKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

const htmlTmpl = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>AI Model Benchmarks</title>
<script src="https://cdn.jsdelivr.net/npm/chart.js@4/dist/chart.umd.min.js"></script>
<style>
*,*::before,*::after{box-sizing:border-box;margin:0;padding:0}
html{font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',system-ui,sans-serif;font-size:15px}
body{background:#0d1117;color:#e6edf3;min-height:100vh;padding:2rem 1rem}
a{color:#58a6ff;text-decoration:none}
a:hover{text-decoration:underline}
.wrap{max-width:1100px;margin:0 auto}
header{margin-bottom:2.5rem}
h1{font-size:1.75rem;font-weight:700;letter-spacing:-.5px}
.sub{color:#8b949e;margin-top:.3rem;font-size:.875rem}
.sec{margin-bottom:2.5rem}
.sec-title{font-size:.75rem;font-weight:600;color:#8b949e;text-transform:uppercase;letter-spacing:.1em;margin-bottom:.85rem}
.card{background:#161b22;border:1px solid #30363d;border-radius:8px;overflow:hidden}
table{width:100%;border-collapse:collapse;font-size:.875rem}
th{background:#0d1117;color:#8b949e;font-weight:600;font-size:.75rem;text-transform:uppercase;letter-spacing:.06em;padding:.55rem 1rem;text-align:left;border-bottom:1px solid #30363d}
td{padding:.65rem 1rem;border-bottom:1px solid #21262d;vertical-align:middle}
tr:last-child td{border-bottom:none}
tbody tr:hover td{background:#1c2129}
.rank{color:#6e7681;font-size:.85rem;width:2rem}
.model-name{font-weight:600;font-size:.9rem}
.prov{font-size:.75rem;color:#6e7681;margin-top:2px}
.hw{font-size:.78rem;color:#8b949e}
.score-high{color:#3fb950;font-weight:700}
.score-mid{color:#d29922;font-weight:700}
.score-low{color:#f85149;font-weight:700}
.chart-wrap{padding:1.25rem 1.5rem;position:relative;height:300px}
.empty{color:#6e7681;padding:2rem;text-align:center;font-size:.875rem}
footer{color:#6e7681;font-size:.8rem;text-align:center;padding-top:2rem;margin-top:1rem;border-top:1px solid #21262d}
</style>
</head>
<body>
<div class="wrap">

<header>
  <h1>AI Model Benchmarks</h1>
  <p class="sub">Updated [[.GeneratedAt]]</p>
</header>

<div class="sec">
  <div class="sec-title">Quality Leaderboard</div>
  <div class="card">
    [[if .Leaderboard]]
    <table>
      <thead>
        <tr>
          <th class="rank">#</th>
          <th>Model</th>
          <th>Overall</th>
          <th>Factual</th>
          <th>Reasoning</th>
          <th>Format</th>
          <th>Hardware</th>
          <th>Date</th>
        </tr>
      </thead>
      <tbody>
        [[range $i, $r := .Leaderboard]]
        <tr>
          <td class="rank">[[inc $i]]</td>
          <td>
            <div class="model-name">[[.Model]]</div>
            <div class="prov">[[.Provider]]</div>
          </td>
          <td class="[[scoreClass .OverallScore]]">[[pct .OverallScore]]</td>
          <td class="[[scoreClass .ExactMatch]]">[[pct .ExactMatch]]</td>
          <td class="[[scoreClass .ReasoningPass]]">[[pct .ReasoningPass]]</td>
          <td class="[[scoreClass .FormatPass]]">[[pct .FormatPass]]</td>
          <td class="hw">[[hwLabel .Chip .MemGB]]</td>
          <td style="color:#6e7681;font-size:.8rem">[[.Date]]</td>
        </tr>
        [[end]]
      </tbody>
    </table>
    [[else]]
    <p class="empty">No results yet. Run bench-quality to generate data.</p>
    [[end]]
  </div>
</div>

<div class="sec">
  <div class="sec-title">Overall Score &mdash; Trends</div>
  <div class="card">
    <div class="chart-wrap">
      <canvas id="chart"></canvas>
    </div>
  </div>
</div>

<footer>
  Generated by <a href="https://github.com/shiva/ai-tester">shiva/ai-tester</a>
</footer>

</div>
<script>
(function() {
  var labels = [[.ChartLabels]];
  var raw    = [[.ChartDatasets]];
  new Chart(document.getElementById('chart'), {
    type: 'line',
    data: {
      labels: labels,
      datasets: raw.map(function(d) {
        return {
          label: d.label,
          data: d.data,
          borderColor: d.color,
          backgroundColor: d.color + '25',
          pointBackgroundColor: d.color,
          borderWidth: 2,
          pointRadius: 5,
          pointHoverRadius: 7,
          tension: 0.3,
          spanGaps: false,
          fill: false
        };
      })
    },
    options: {
      responsive: true,
      maintainAspectRatio: false,
      plugins: {
        legend: {
          labels: { color: '#8b949e', boxWidth: 14, padding: 16 }
        },
        tooltip: {
          callbacks: {
            label: function(ctx) {
              return ' ' + ctx.dataset.label + ': ' + Math.round(ctx.raw * 100) + '%';
            }
          }
        }
      },
      scales: {
        x: {
          ticks: { color: '#8b949e' },
          grid:  { color: '#21262d' }
        },
        y: {
          min: 0,
          max: 1,
          ticks: {
            color: '#8b949e',
            callback: function(v) { return (v * 100) + '%'; }
          },
          grid: { color: '#21262d' }
        }
      }
    }
  });
})();
</script>
</body>
</html>
`
