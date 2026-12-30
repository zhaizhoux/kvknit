package kv

import (
	"encoding/json"
	"fmt"
	"html"
	"strings"
)

// FormatTable renders a crisp terminal prefix-cache simulation & divergence report.
func FormatTable(r *SimReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "kvknit — Zero-Dep LLM Prompt-Prefix & KV-Cache Hit Rate Simulator\n")
	fmt.Fprintf(&b, "===================================================================\n")
	fmt.Fprintf(&b, "Trace        : %s (%d reqs | engine=%s, min=%d tok, block=%d)\n",
		r.Source, r.RequestCount, r.Engine.Name, r.Engine.MinPrefixTokens, r.Engine.BlockSize)
	fmt.Fprintf(&b, "Cache Hit    : Steady=%.1f%% | Overall=%.1f%% | Potential=%.1f%%\n",
		r.SteadyStateHitRate*100, r.OverallHitRate*100, r.PotentialHitRate*100)
	fmt.Fprintf(&b, "Cost / 100k  : $%.2f actual -> $%.2f optimal (save $%.2f / 100k reqs)\n",
		r.ActualCostPer100K, r.PotentialCostPer100K, r.SavingsPer100K)
	fmt.Fprintf(&b, "Health Score : %d/100 (Grade %s) | HIGH=%d MEDIUM=%d LOW=%d\n",
		r.HealthScore, r.Grade, r.HighCount, r.MediumCount, r.LowCount)

	if len(r.Findings) == 0 {
		b.WriteString("\nPASS — prompt prefix and tool ordering maximize automatic KV-cache hits.\n")
		return b.String()
	}

	b.WriteString("\nFindings\n-------------------------------------------------------------------\n")
	for _, f := range r.Findings {
		fmt.Fprintf(&b, "  [%-6s] %-5s %-26s loc=%s\n", f.Severity, f.RuleID, f.Kind, f.Location)
		fmt.Fprintf(&b, "          %s\n", f.Detail)
		fmt.Fprintf(&b, "          Fix: %s\n", f.Suggestion)
	}
	if len(r.Divergences) > 0 {
		b.WriteString("\nExact Prefix Divergences\n-------------------------------------------------------------------\n")
		for _, d := range r.Divergences {
			fmt.Fprintf(&b, "  %-8s token=#%-4d %-20s %q -> %q\n",
				d.RequestID, d.TokenIndex, d.Cause, d.PrevToken, d.CurrToken)
		}
	}
	return b.String()
}

// FormatMarkdown renders a GitHub PR comment-ready Markdown KV-cache report.
func FormatMarkdown(r *SimReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## kvknit Prefix-Cache Report — `%s` (`%s`)\n\n", r.Source, r.Engine.Name)
	fmt.Fprintf(&b, "**Health Score:** `%d/100 (Grade %s)` | **Steady Hit Rate:** `%.1f%%` (Potential `%.1f%%`) | **Avoidable Spend:** `$%.2f / 100k reqs`\n\n",
		r.HealthScore, r.Grade, r.SteadyStateHitRate*100, r.PotentialHitRate*100, r.SavingsPer100K)
	if len(r.Findings) == 0 {
		b.WriteString("> **PASS** — Prefix cache is healthy.\n")
		return b.String()
	}
	b.WriteString("| Rule | Severity | Location | Detail |\n|---|---|---|---|\n")
	for _, f := range r.Findings {
		fmt.Fprintf(&b, "| `%s` | **%s** | `%s` | %s |\n", f.RuleID, f.Severity, f.Location, f.Detail)
	}
	return b.String()
}

// FormatHTML renders a zero-CDN inline SVG Prefix-Cache Heatmap HTML dashboard.
func FormatHTML(r *SimReport) string {
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="en"><head><meta charset="utf-8"><title>kvknit Prefix-Cache Heatmap</title><style>`)
	b.WriteString(`body{font-family:system-ui,-apple-system,sans-serif;background:#0f172a;color:#e2e8f0;margin:0;padding:24px}`)
	b.WriteString(`.wrap{max-width:960px;margin:0 auto}.cards{display:grid;grid-template-columns:repeat(4,1fr);gap:12px;margin:16px 0}`)
	b.WriteString(`.card{background:#1e293b;border-radius:10px;padding:14px;border:1px solid #334155}.k{font-size:12px;color:#94a3b8;text-transform:uppercase}.v{font-size:22px;font-weight:700;margin-top:4px}`)
	b.WriteString(`.panel{background:#1e293b;border-radius:10px;padding:16px;margin-top:16px;border:1px solid #334155}table{width:100%;border-collapse:collapse;font-size:13px}th,td{padding:8px;border-bottom:1px solid #334155;text-align:left}`)
	b.WriteString(`</style></head><body><div class="wrap">`)
	fmt.Fprintf(&b, `<h1>kvknit Prefix-Cache Heatmap — %s (%s)</h1>`, html.EscapeString(r.Source), html.EscapeString(r.Engine.Name))
	b.WriteString(`<div class="cards">`)
	fmt.Fprintf(&b, `<div class="card"><div class="k">Health Score</div><div class="v">%d/100 (%s)</div></div>`, r.HealthScore, html.EscapeString(r.Grade))
	fmt.Fprintf(&b, `<div class="card"><div class="k">Steady Hit Rate</div><div class="v">%.1f%%</div></div>`, r.SteadyStateHitRate*100)
	fmt.Fprintf(&b, `<div class="card"><div class="k">Potential Hit Rate</div><div class="v">%.1f%%</div></div>`, r.PotentialHitRate*100)
	fmt.Fprintf(&b, `<div class="card"><div class="k">Save / 100k Reqs</div><div class="v">$%.2f</div></div>`, r.SavingsPer100K)
	b.WriteString(`</div>`)

	barH := 30
	svgH := len(r.Requests)*barH + 40
	if svgH < 80 {
		svgH = 80
	}
	b.WriteString(`<div class="panel"><h2>Per-Request Cached vs Uncached Token Prefix (Zero-CDN SVG)</h2>`)
	fmt.Fprintf(&b, `<svg viewBox="0 0 760 %d" width="100%%" role="img" aria-label="KV cache hit heatmap">`, svgH)
	for i, req := range r.Requests {
		y := 16 + i*barH
		cachedW := int(req.HitRate * 420)
		fmt.Fprintf(&b, `<text x="8" y="%d" fill="#cbd5e1" font-size="12">%s</text>`, y+14, html.EscapeString(req.ID))
		fmt.Fprintf(&b, `<rect x="110" y="%d" width="420" height="16" rx="4" fill="#ef4444"/>`, y)
		if cachedW > 0 {
			fmt.Fprintf(&b, `<rect x="110" y="%d" width="%d" height="16" rx="4" fill="#22c55e"/>`, y, cachedW)
		}
		fmt.Fprintf(&b, `<text x="542" y="%d" fill="#e2e8f0" font-size="12">%d / %d cached (%.1f%%)</text>`,
			y+14, req.CachedTokens, req.TotalTokens, req.HitRate*100)
	}
	b.WriteString(`</svg></div>`)

	b.WriteString(`<div class="panel"><h2>Findings</h2>`)
	if len(r.Findings) == 0 {
		b.WriteString(`<p>PASS — Prefix cache is healthy.</p>`)
	} else {
		b.WriteString(`<table><thead><tr><th>Rule</th><th>Severity</th><th>Location</th><th>Detail</th></tr></thead><tbody>`)
		for _, f := range r.Findings {
			fmt.Fprintf(&b, `<tr><td><code>%s</code></td><td><strong>%s</strong></td><td><code>%s</code></td><td>%s</td></tr>`,
				html.EscapeString(f.RuleID), html.EscapeString(f.Severity), html.EscapeString(f.Location), html.EscapeString(f.Detail))
		}
		b.WriteString(`</tbody></table>`)
	}
	b.WriteString(`</div></div></body></html>`)
	return b.String()
}

// FormatJSON marshals any struct to indented JSON.
func FormatJSON(v any) ([]byte, error) {
	return json.MarshalIndent(v, "", "  ")
}
