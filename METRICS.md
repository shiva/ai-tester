# Metrics Reference

What each script measures and how scores are computed.

---

## bench-speed

**Purpose:** Compare harness performance for the same model. Local providers only (ollama, omlx). Remote providers excluded — network RTT makes latency incomparable.

| Metric | Definition |
|--------|-----------|
| `ttft_ms` | Time to first token (ms). Wall-clock from request send to first non-empty token received. Measures prompt processing + model warmup. |
| `tps` | Tokens per second. For Ollama: uses provider-reported `eval_duration`, which excludes prompt processing — accurate generation throughput. For oMLX: wall-clock based, noisier. |
| `total_latency_ms` | Full wall-clock request duration (ms). |
| `input_tokens` | Prompt token count (provider-reported). |
| `output_tokens` | Generated token count (provider-reported). |
| `ttft_stddev` | Std deviation of TTFT across runs. High value = harness is unstable. |
| `tps_stddev` | Std deviation of TPS across runs. |

Three built-in prompt lengths expose how TPS degrades with context:
- **short** — ~8 tokens
- **medium** — ~30 tokens  
- **long** — ~200 tokens

---

## bench-quality

**Purpose:** Detect quality differences between harnesses (same model) or between models (same harness). All providers.

| Metric | Definition | Weight in `overall_score` |
|--------|-----------|--------------------------|
| `exact_match` | Fraction of 15 factual prompts where response contains the correct answer (case-insensitive substring). No partial credit. | 0.4 |
| `reasoning_pass` | Fraction of 10 reasoning/logic prompts with correct answer. Same scoring as `exact_match`. | 0.4 |
| `format_pass` | Fraction of 5 format-constraint prompts satisfying all structural checks (JSON validity, word count, numbered list, regex). | 0.2 |
| `overall_score` | `0.4 × exact_match + 0.4 × reasoning_pass + 0.2 × format_pass` | — |
| `consistency` | Optional (`-consistency`). Run each of 5 factual prompts N times. Fraction of runs matching run 1. Measures output determinism. | — |

**Note on contamination:** These prompts are simple enough that training data likely contains similar questions. That's intentional — we're testing whether a harness degrades a model's recall, not whether the model is novel.

---

## bench-domain

**Purpose:** "Is this model useful for my specific tasks?" User-defined prompts with pass/fail checks. All providers.

| Metric | Definition |
|--------|-----------|
| `suite_score` | Fraction of prompts where all checks passed. Primary signal. |
| `checks_passed` | Per-prompt: number of individual checks that passed. |
| `checks_total` | Per-prompt: total checks defined. |
| `ttft_ms` | Time to first token per prompt (ms). |
| `total_latency_ms` | Full request duration per prompt (ms). |

**Check types** (defined in domain JSON config):

| Type | Passes when |
|------|------------|
| `contains` | Response contains value (case-insensitive) |
| `not_contains` | Response does not contain value |
| `max_words` | Word count ≤ value |
| `min_words` | Word count ≥ value |
| `json_valid` | Response is valid JSON (strips ``` fences first) |
| `starts_with` | Response starts with value (case-insensitive, trimmed) |
| `regex` | Response matches Go regex pattern |

---

## Output format

All results: `results/YYYY-MM-DD/<benchmark>.jsonl` (newline-delimited JSON).

```json
{
  "timestamp": "2026-06-07T10:00:00Z",
  "benchmark": "bench-quality",
  "provider": "ollama",
  "model": "gemma4:latest",
  "metrics": { "exact_match": 0.733, "overall_score": 0.613 },
  "meta": { "type": "summary" }
}
```

Per-prompt rows use the same schema with `"meta": { "type": "factual", "id": "f01" }` etc.
