# kvknit

> **Zero-dependency LLM prompt-prefix & KV-cache hit rate simulator (`KV001`–`KV006`) — pinpoints the exact dynamic token or shuffled tool breaking OpenAI, Anthropic, and vLLM Automatic Prefix Caching, quantifies dollar waste per 100k requests, and exports zero-CDN SVG heatmaps.**

A single `Current time: 2026-12-30T02:01:01Z`, UUID, or unsorted JSON tool array at the top of your system prompt silently drops automatic prefix-cache hit rates from **93%+ to 0.0%**, nearly doubling API spend and destroying TTFT. `kvknit` replays captured JSONL prompt traces against realistic engine block rules (**OpenAI** 1024-min / 128-block, **Anthropic** 1024-min / 90% discount, **vLLM/SGLang** 16-token PagedAttention), shows the exact token index and offending values where the KV prefix diverged, and exports Table, JSON, PR Markdown, and zero-CDN SVG HTML heatmaps.

---

## Why `kvknit`?

| Pain Point | Discovering Cache Misses on Monthly Invoices | `kvknit` |
|---|---|---|
| Timestamp / `request_id` in line 1 of system prompt | 0% cache hits with zero visibility into *where* it broke | **`KV001` pinpoints exact `token=#3` & `DYNAMIC_TIMESTAMP`/`DYNAMIC_UUID_OR_ID`** |
| Map iteration shuffles tool schemas across requests | Silently invalidates prefix blocks mid-prompt | **`KV002` detects `UNSTABLE_TOOL_ORDER` deterministically** |
| Shared prefix is 600 tokens (< 1,024 OpenAI/Anthropic floor) | Zero cache discount despite identical system prompt | **`KV004` flags sub-threshold shared prefixes** |
| Guessing ROI of refactoring prompt templates | Hard to prioritize engineering time | **Computes exact actual vs optimal `$ / 100k reqs` savings + SVG heatmap** |

---

## Quick Start

### Install

```bash
go install github.com/zhaizhoux/kvknit/cmd/kvknit@latest
```

### Run Offline Demo

```bash
kvknit demo
```

Real captured output:

```text
=== 1) Cache-Busted Trace (Timestamp in Line 1 + Shuffled Tools) ===
kvknit — Zero-Dep LLM Prompt-Prefix & KV-Cache Hit Rate Simulator
===================================================================
Trace        : demo/busted-prefix.jsonl (5 reqs | engine=openai, min=1024 tok, block=128)
Cache Hit    : Steady=0.0% | Overall=0.0% | Potential=93.4%
Cost / 100k  : $308.15 actual -> $164.23 optimal (save $143.92 / 100k reqs)
Health Score : 28/100 (Grade F) | HIGH=2 MEDIUM=2 LOW=0

Findings
-------------------------------------------------------------------
  [HIGH  ] KV001 PREFIX_CACHE_BUSTED_EARLY  loc=system_prompt
          Dynamic prefix value busted KV cache early on 4/4 warm request(s) (e.g. token #3: "2026-12-30T02:01:00Z" vs "2026-12-30T02:01:01Z", cause=DYNAMIC_TIMESTAMP).
          Fix: Move timestamps, request IDs, and per-user variables to the final user message so the static prefix stays identical.
  [HIGH  ] KV002 UNSTABLE_TOOL_ORDER        loc=tools
          Same tool set was serialized in different order on 2 request(s), invalidating KV prefix blocks.
          Fix: Sort tool definitions deterministically by `name` before rendering requests.
  [MEDIUM] KV003 LOW_CACHE_HIT_RATE         loc=__overall__
          Steady-state prefix cache hit rate is 0.0% (potential 93.4%), below 50.0% target.
          Fix: Stabilize the system prompt and tool schema prefix, and keep dynamic context at the tail.
  [MEDIUM] KV005 UNCAPTURED_CACHE_SAVINGS   loc=cost_impact
          Fixing prefix busting saves $143.92 per 100k requests ($308.15 -> $164.23).
          Fix: Apply KV001/KV002 fixes to capture prefix cache read discounts automatically.

Exact Prefix Divergences
-------------------------------------------------------------------
  req-002  token=#3    DYNAMIC_TIMESTAMP    "2026-12-30T02:01:00Z" -> "2026-12-30T02:01:01Z"
  req-003  token=#3    DYNAMIC_TIMESTAMP    "2026-12-30T02:01:00Z" -> "2026-12-30T02:01:02Z"
  req-004  token=#3    DYNAMIC_TIMESTAMP    "2026-12-30T02:01:00Z" -> "2026-12-30T02:01:03Z"
  req-005  token=#3    DYNAMIC_TIMESTAMP    "2026-12-30T02:01:00Z" -> "2026-12-30T02:01:04Z"

=== 2) Cache-Optimized Trace (Static System + Sorted Tools + Tail Vars) ===
kvknit — Zero-Dep LLM Prompt-Prefix & KV-Cache Hit Rate Simulator
===================================================================
Trace        : demo/optimized-prefix.jsonl (5 reqs | engine=openai, min=1024 tok, block=128)
Cache Hit    : Steady=93.6% | Overall=75.0% | Potential=93.6%
Cost / 100k  : $163.48 actual -> $163.48 optimal (save $0.00 / 100k reqs)
Health Score : 100/100 (Grade A) | HIGH=0 MEDIUM=0 LOW=0

PASS — prompt prefix and tool ordering maximize automatic KV-cache hits.
```

---

## CLI Usage

```bash
# Simulate OpenAI, Anthropic, or vLLM Automatic Prefix Caching
kvknit sim examples/trace.jsonl --engine openai
kvknit sim examples/trace.jsonl --engine anthropic --html kv-heatmap.html --fail-on none
kvknit sim examples/trace.jsonl --engine vllm --format md --fail-on medium
```

### Diagnostic Rules (`KV001`–`KV006`)

| Rule ID | Severity | Check |
|---|---|---|
| `KV001` | `HIGH` | Dynamic prefix value (timestamp, UUID, request ID) busts KV cache early in system prompt |
| `KV002` | `HIGH` | Same tool set serialized in different orders across requests |
| `KV003` | `MEDIUM` | Steady-state cache hit rate below `--min-hit-rate` (default `50%`) |
| `KV004` | `MEDIUM` | Shared prefix exists but stays below provider minimum cacheable length (1,024 tokens) |
| `KV005` | `MEDIUM` | Avoidable prefix-cache waste exceeds `$25` per 100k requests |
| `KV006` | `LOW` | Fewer than 3 sequential requests in captured trace |

---

## License

MIT License — see [LICENSE](LICENSE).
