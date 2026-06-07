# Design Choices

Decisions made building this repo. Updated as the project evolves.

---

## Language: Go, stdlib only

**Options:** Go, Rust, Python  
**Chosen:** Go

- No external deps → no dependency rot, no build friction
- GC jitter (~<1ms) irrelevant at inference timescales (seconds)
- Static binary, ships anywhere
- `net/http`, `encoding/json`, `bufio` covers 100% of the use case

No YAML (JSON for config), no CLI frameworks (stdlib `flag`), no test frameworks.

---

## No third-party eval frameworks

**Rejected:** promptfoo, lm-evaluation-harness

**Why:**
- Academic benchmarks (MMLU, HumanEval, TruthfulQA) are contaminated — models train on them. Scores measure memorization, not generalization.
- For harness comparison (ollama vs omlx), controlled custom prompts give cleaner signal than academic tasks.
- Red team / safety testing (promptfoo's strength) is out of scope.

**What we do instead:** Custom scripts with embedded prompt suites. Less comparable to published leaderboard numbers; more accurate for what we actually care about.

---

## Three scripts, single concern each

| Script | Measures |
|--------|----------|
| `bench-speed` | Harness performance: TPS, TTFT, latency. Local providers only. |
| `bench-quality` | Output quality: factual accuracy, format compliance, reasoning. All providers. |
| `bench-domain` | Custom domain tasks: user-defined prompts + pass/fail checks. All providers. |

Kept separate so each can be run independently and results don't mix concerns in the output.

---

## JSONL output + generated HTML dashboard

One JSON object per line in `results/YYYY-MM-DD/<benchmark>.jsonl`. `scripts/report` reads all JSONL files and emits `docs/index.html`, deployed via GitHub Pages.

- JSONL stays append-safe and grep-friendly; the report layer is read-only
- Chart.js loaded via CDN — only external dep, HTML side only; Go stays stdlib
- `results/` now tracked in git (previously gitignored) so CI has history to render

---

## Ollama unload after each run (default on)

16GB RAM won't hold two large models simultaneously. Each script sends `keep_alive: 0` to `/api/generate` after completion to evict the model. Override with `-no-unload`.

---

## Accuracy over score inflation

Factual and reasoning checks use exact substring match — no partial credit, no fuzzy scoring. Format checks use structural rules (JSON validity, word count, regex). A model either passed or it didn't.
