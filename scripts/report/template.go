package main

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
.wrap{max-width:1200px;margin:0 auto}
header{margin-bottom:1.5rem;display:flex;flex-wrap:wrap;align-items:flex-end;justify-content:space-between;gap:1rem}
h1{font-size:1.75rem;font-weight:700;letter-spacing:-.5px}
.sub{color:#8b949e;margin-top:.3rem;font-size:.875rem}
.filters{display:flex;gap:.5rem;align-items:center;flex-wrap:wrap}
.filters label{font-size:.75rem;color:#8b949e;text-transform:uppercase;letter-spacing:.06em}
.filters select{background:#161b22;color:#e6edf3;border:1px solid #30363d;border-radius:6px;padding:.4rem .6rem;font-size:.875rem}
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
.chart-wrap{padding:1.25rem 1.5rem;position:relative;height:320px}
.chart-wrap.tall{height:380px}
.chart-grid{display:grid;grid-template-columns:1fr 1fr;gap:1rem}
@media(max-width:800px){.chart-grid{grid-template-columns:1fr}}
.empty{color:#6e7681;padding:2rem;text-align:center;font-size:.875rem}
.hidden{display:none!important}
.heat-wrap{overflow-x:auto;padding:1rem}
.heat table{font-size:.7rem}
.heat td,.heat th{padding:.35rem .4rem;text-align:center;min-width:2rem}
.heat .pass{background:#1a3d2a;color:#3fb950}
.heat .fail{background:#3d1a1a;color:#f85149}
.heat .na{background:#21262d;color:#484f58}
footer{color:#6e7681;font-size:.8rem;text-align:center;padding-top:2rem;margin-top:1rem;border-top:1px solid #21262d}
</style>
</head>
<body>
<div class="wrap">

<header>
  <div>
    <h1>AI Model Benchmarks</h1>
    <p class="sub">Updated [[.GeneratedAt]]</p>
  </div>
  <div class="filters">
    <label for="prov-filter">Provider</label>
    <select id="prov-filter">
      <option value="">All</option>
      [[range .Providers]]<option value="[[.]]">[[.]]</option>[[end]]
    </select>
  </div>
</header>

<div class="sec" data-section="quality">
  <div class="sec-title">Quality Leaderboard</div>
  <div class="card">
    [[if .Leaderboard]]
    <table id="leaderboard">
      <thead>
        <tr>
          <th class="rank">#</th>
          <th>Model</th>
          <th>Overall</th>
          <th>Factual</th>
          <th>Reasoning</th>
          <th>Format</th>
          <th>Hardware</th>
          <th>When</th>
        </tr>
      </thead>
      <tbody>
        [[range $i, $r := .Leaderboard]]
        <tr data-provider="[[.Provider]]">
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
          <td style="color:#6e7681;font-size:.8rem">[[.TimeLabel]]</td>
        </tr>
        [[end]]
      </tbody>
    </table>
    [[else]]
    <p class="empty">No results yet. Run bench-quality to generate data.</p>
    [[end]]
  </div>
</div>

<div class="sec" data-section="quality">
  <div class="sec-title">Sub-scores &mdash; Latest per Model</div>
  <div class="card"><div class="chart-wrap"><canvas id="subscore-chart"></canvas></div></div>
</div>

<div class="sec" data-section="quality">
  <div class="sec-title">Overall Score &mdash; Run History</div>
  <div class="card"><div class="chart-wrap tall"><canvas id="trend-chart"></canvas></div></div>
</div>

<div class="sec" data-section="quality">
  <div class="sec-title">All Quality Runs</div>
  <div class="card">
    [[if .AllRuns]]
    <table id="run-history">
      <thead>
        <tr><th>When</th><th>Model</th><th>Overall</th><th>Factual</th><th>Reasoning</th><th>Format</th></tr>
      </thead>
      <tbody>
        [[range .AllRuns]]
        <tr data-provider="[[.Provider]]">
          <td style="color:#6e7681;font-size:.8rem">[[.TimeLabel]]</td>
          <td><div class="model-name">[[.Model]]</div><div class="prov">[[.Provider]]</div></td>
          <td class="[[scoreClass .OverallScore]]">[[pct .OverallScore]]</td>
          <td class="[[scoreClass .ExactMatch]]">[[pct .ExactMatch]]</td>
          <td class="[[scoreClass .ReasoningPass]]">[[pct .ReasoningPass]]</td>
          <td class="[[scoreClass .FormatPass]]">[[pct .FormatPass]]</td>
        </tr>
        [[end]]
      </tbody>
    </table>
    [[else]]
    <p class="empty">No run history.</p>
    [[end]]
  </div>
</div>

<div class="sec" data-section="quality">
  <div class="sec-title">Per-prompt Pass/Fail</div>
  <div class="card heat-wrap heat" id="heatmap-wrap">
    <p class="empty">No per-prompt data.</p>
  </div>
</div>

<div class="sec" data-section="speed">
  <div class="sec-title">Speed &mdash; Tokens per Second</div>
  <div class="card"><div class="chart-wrap"><canvas id="tps-chart"></canvas></div></div>
</div>

<div class="sec" data-section="speed">
  <div class="sec-title">Speed &mdash; Time to First Token (ms)</div>
  <div class="card"><div class="chart-wrap"><canvas id="ttft-chart"></canvas></div></div>
</div>

<div class="sec" data-section="speed">
  <div class="sec-title">Speed Summary</div>
  <div class="card">
    [[if .SpeedBoard]]
    <table id="speed-table">
      <thead>
        <tr><th>Model</th><th>Short TPS</th><th>Medium TPS</th><th>Long TPS</th><th>Short TTFT</th></tr>
      </thead>
      <tbody>
        [[range .SpeedBoard]]
        <tr data-provider="[[.Provider]]">
          <td><div class="model-name">[[.Model]]</div><div class="prov">[[.Provider]]</div></td>
          <td>[[num .ShortTPS]]</td>
          <td>[[num .MediumTPS]]</td>
          <td>[[num .LongTPS]]</td>
          <td>[[num .ShortTTFT]] ms</td>
        </tr>
        [[end]]
      </tbody>
    </table>
    [[else]]
    <p class="empty">No speed results. Run bench-speed to generate data.</p>
    [[end]]
  </div>
</div>

<div class="sec" data-section="speed">
  <div class="sec-title">Quality vs Speed</div>
  <div class="card"><div class="chart-wrap"><canvas id="scatter-chart"></canvas></div></div>
</div>

<div class="sec" data-section="domain">
  <div class="sec-title">Domain Suites</div>
  <div class="card">
    [[if .DomainBoard]]
    <table id="domain-table">
      <thead>
        <tr><th>Suite</th><th>Model</th><th>Score</th><th>Passed</th><th>When</th></tr>
      </thead>
      <tbody>
        [[range .DomainBoard]]
        <tr data-provider="[[.Provider]]">
          <td>[[.Suite]]</td>
          <td><div class="model-name">[[.Model]]</div><div class="prov">[[.Provider]]</div></td>
          <td class="[[scoreClass .SuiteScore]]">[[pct .SuiteScore]]</td>
          <td>[[.Passed]]/[[.Total]]</td>
          <td style="color:#6e7681;font-size:.8rem">[[.TimeLabel]]</td>
        </tr>
        [[end]]
      </tbody>
    </table>
    [[else]]
    <p class="empty">No domain results. Run bench-domain to generate data.</p>
    [[end]]
  </div>
</div>

<footer>
  Generated by <a href="https://github.com/shiva/ai-tester">shiva/ai-tester</a>
</footer>

</div>
<script>
(function() {
  var provFilter = document.getElementById('prov-filter');
  var heatCols = [[.HeatmapCols]];
  var heatRows = [[.HeatmapRows]];

  function filterRows(sel) {
    document.querySelectorAll(sel).forEach(function(tr) {
      var p = tr.getAttribute('data-provider');
      var show = !provFilter.value || p === provFilter.value;
      tr.classList.toggle('hidden', !show);
    });
  }

  function filterDatasets(raw) {
    if (!provFilter.value) return raw;
    return raw.filter(function(d) { return d.provider === provFilter.value; });
  }

  provFilter.addEventListener('change', function() {
    filterRows('#leaderboard tbody tr');
    filterRows('#run-history tbody tr');
    filterRows('#speed-table tbody tr');
    filterRows('#domain-table tbody tr');
    renderHeatmap();
    Object.keys(charts).forEach(function(k) { charts[k].destroy(); });
    charts = {};
    initCharts();
  });

  function pctAxis() {
    return {
      min: 0, max: 1,
      ticks: { color: '#8b949e', callback: function(v) { return (v*100)+'%'; } },
      grid: { color: '#21262d' }
    };
  }

  function baseOpts(yAxis) {
    return {
      responsive: true,
      maintainAspectRatio: false,
      plugins: {
        legend: { labels: { color: '#8b949e', boxWidth: 14, padding: 12 } },
        tooltip: {
          callbacks: {
            label: function(ctx) {
              var v = ctx.raw;
              if (v == null) return ' ' + ctx.dataset.label + ': —';
              if (ctx.chart.canvas.id === 'ttft-chart') return ' ' + ctx.dataset.label + ': ' + Math.round(v) + ' ms';
              if (ctx.chart.canvas.id === 'tps-chart' || ctx.chart.canvas.id === 'scatter-chart')
                return ' ' + ctx.dataset.label + ': ' + (typeof v === 'object' ? v.y : v).toFixed ? (typeof v === 'object' ? (v.y*100).toFixed(0)+'% / '+v.x.toFixed(1)+' tps' : v.toFixed(1)) : v;
              return ' ' + ctx.dataset.label + ': ' + Math.round(v * 100) + '%';
            }
          }
        }
      },
      scales: {
        x: { ticks: { color: '#8b949e', maxRotation: 45 }, grid: { color: '#21262d' } },
        y: yAxis || pctAxis()
      }
    };
  }

  function lineData(raw) {
    return raw.map(function(d) {
      return {
        label: d.label, data: d.data,
        borderColor: d.color, backgroundColor: d.color + '25',
        pointBackgroundColor: d.color, borderWidth: 2,
        pointRadius: 4, tension: 0.2, spanGaps: false, fill: false
      };
    });
  }

  function barData(raw) {
    return raw.map(function(d) {
      return { label: d.label, data: d.data, backgroundColor: d.color + 'cc' };
    });
  }

  var charts = {};

  function initCharts() {
    var trendRaw = filterDatasets([[.TrendDatasets]]);
    var subBoard = [[.SubscoreBoard]];
    var subFiltered = provFilter.value ? subBoard.filter(function(r) { return r.provider === provFilter.value; }) : subBoard;
    var tpsRaw = filterDatasets([[.SpeedTPSSets]]);
    var ttftRaw = filterDatasets([[.SpeedTTFTSets]]);
    var scatterAll = [[.ScatterPoints]];
    var scatter = provFilter.value ? scatterAll.filter(function(p) { return p.provider === provFilter.value; }) : scatterAll;

    if (document.getElementById('trend-chart')) {
      charts.trend = new Chart(document.getElementById('trend-chart'), {
        type: 'line',
        data: { labels: [[.TrendLabels]], datasets: lineData(trendRaw) },
        options: baseOpts()
      });
    }
    if (document.getElementById('subscore-chart') && subFiltered.length) {
      charts.sub = new Chart(document.getElementById('subscore-chart'), {
        type: 'bar',
        data: {
          labels: subFiltered.map(function(r) { return r.label; }),
          datasets: [
            { label: 'Factual',   data: subFiltered.map(function(r) { return r.factual; }),   backgroundColor: '#4e79a7cc' },
            { label: 'Reasoning', data: subFiltered.map(function(r) { return r.reasoning; }), backgroundColor: '#f28e2bcc' },
            { label: 'Format',    data: subFiltered.map(function(r) { return r.format; }),    backgroundColor: '#59a14fcc' }
          ]
        },
        options: Object.assign(baseOpts(), { scales: { x: { stacked: false, ticks: { color: '#8b949e', maxRotation: 45 } }, y: pctAxis() } })
      });
    }
    if (document.getElementById('tps-chart') && tpsRaw.length) {
      charts.tps = new Chart(document.getElementById('tps-chart'), {
        type: 'bar',
        data: { labels: ['short','medium','long'], datasets: barData(tpsRaw) },
        options: baseOpts({ ticks: { color: '#8b949e' }, grid: { color: '#21262d' } })
      });
    }
    if (document.getElementById('ttft-chart') && ttftRaw.length) {
      charts.ttft = new Chart(document.getElementById('ttft-chart'), {
        type: 'bar',
        data: { labels: ['short','medium','long'], datasets: barData(ttftRaw) },
        options: baseOpts({ ticks: { color: '#8b949e' }, grid: { color: '#21262d' } })
      });
    }
    if (document.getElementById('scatter-chart') && scatter.length) {
      charts.scatter = new Chart(document.getElementById('scatter-chart'), {
        type: 'scatter',
        data: {
          datasets: [{
            label: 'models',
            data: scatter.map(function(p) { return { x: p.x, y: p.y, label: p.label }; }),
            backgroundColor: '#4e79a7cc', pointRadius: 8
          }]
        },
        options: {
          responsive: true, maintainAspectRatio: false,
          plugins: {
            legend: { display: false },
            tooltip: {
              callbacks: {
                label: function(ctx) {
                  var p = scatter[ctx.dataIndex];
                  return ' ' + p.label + ': ' + p.x.toFixed(1) + ' tps, ' + Math.round(p.y*100) + '% quality';
                }
              }
            }
          },
          scales: {
            x: { title: { display: true, text: 'TPS (short prompt)', color: '#8b949e' }, ticks: { color: '#8b949e' }, grid: { color: '#21262d' } },
            y: Object.assign(pctAxis(), { title: { display: true, text: 'Overall quality', color: '#8b949e' } })
          }
        }
      });
    }
  }

  function renderHeatmap() {
    var wrap = document.getElementById('heatmap-wrap');
    if (!wrap || !heatRows.length) return;
    var rows = provFilter.value ? heatRows.filter(function(r) { return r.provider === provFilter.value; }) : heatRows;
    if (!rows.length) { wrap.innerHTML = '<p class="empty">No data for this provider.</p>'; return; }
    var html = '<table><thead><tr><th>Model</th>';
    heatCols.forEach(function(c) { html += '<th>' + c + '</th>'; });
    html += '</tr></thead><tbody>';
    rows.forEach(function(r) {
      html += '<tr data-provider="' + r.provider + '"><td style="text-align:left;white-space:nowrap">' + r.label + '</td>';
      r.cells.forEach(function(v) {
        var cls = v === 1 ? 'pass' : (v === -1 ? 'fail' : 'na');
        var txt = v === 1 ? '✓' : (v === -1 ? '✗' : '·');
        html += '<td class="' + cls + '">' + txt + '</td>';
      });
      html += '</tr>';
    });
    html += '</tbody></table>';
    wrap.innerHTML = html;
  }

  renderHeatmap();
  initCharts();
})();
</script>
</body>
</html>
`
