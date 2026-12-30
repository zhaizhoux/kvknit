package kv

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"sort"
	"strings"
)

// Message represents one chat message inside a rendered LLM request.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ToolDef represents a tool definition serialized into the prompt prefix.
type ToolDef struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// PromptRequest models one rendered LLM request in a JSONL traffic capture.
type PromptRequest struct {
	ID       string    `json:"id"`
	System   string    `json:"system,omitempty"`
	Tools    []ToolDef `json:"tools,omitempty"`
	Messages []Message `json:"messages,omitempty"`
	Prompt   string    `json:"prompt,omitempty"`
}

// EngineProfile parameterizes prefix-cache granularity and pricing per inference backend.
type EngineProfile struct {
	Name              string  `json:"name"` // openai, anthropic, vllm
	MinPrefixTokens   int     `json:"min_prefix_tokens"`
	BlockSize         int     `json:"block_size"`
	InputPricePer1M   float64 `json:"input_price_per_1m"`
	CacheReadDiscount float64 `json:"cache_read_discount"` // e.g. 0.50 (OpenAI) or 0.90 (Anthropic)
	MinHitRate        float64 `json:"min_hit_rate"`        // default 0.50
}

// ProfileFor returns the default prefix-cache profile for openai, anthropic, or vllm.
func ProfileFor(engine string) EngineProfile {
	switch strings.ToLower(strings.TrimSpace(engine)) {
	case "anthropic", "claude":
		return EngineProfile{
			Name:              "anthropic",
			MinPrefixTokens:   1024,
			BlockSize:         1,
			InputPricePer1M:   3.00,
			CacheReadDiscount: 0.90,
			MinHitRate:        0.50,
		}
	case "vllm", "sglang":
		return EngineProfile{
			Name:              "vllm",
			MinPrefixTokens:   16,
			BlockSize:         16,
			InputPricePer1M:   0.80,
			CacheReadDiscount: 0.80,
			MinHitRate:        0.50,
		}
	default:
		return EngineProfile{
			Name:              "openai",
			MinPrefixTokens:   1024,
			BlockSize:         128,
			InputPricePer1M:   2.50,
			CacheReadDiscount: 0.50,
			MinHitRate:        0.50,
		}
	}
}

// DivergencePoint pinpoints the exact token position and values where two requests stopped sharing a KV prefix.
type DivergencePoint struct {
	RequestID  string `json:"request_id"`
	TokenIndex int    `json:"token_index"`
	PrevToken  string `json:"prev_token"`
	CurrToken  string `json:"curr_token"`
	Cause      string `json:"cause"` // DYNAMIC_TIMESTAMP, DYNAMIC_UUID_OR_ID, UNSTABLE_TOOL_ORDER, VOLATILE_PREFIX_VAR
}

// RequestResult holds simulated KV-cache hit metrics for one request.
type RequestResult struct {
	ID             string  `json:"id"`
	TotalTokens    int     `json:"total_tokens"`
	CachedTokens   int     `json:"cached_tokens"`
	UncachedTokens int     `json:"uncached_tokens"`
	HitRate        float64 `json:"hit_rate"`
	DivergedAt     int     `json:"diverged_at"`
}

// Finding represents one KV-cache optimization issue (KV001-KV006).
type Finding struct {
	RuleID     string `json:"rule_id"`
	Kind       string `json:"kind"`
	Severity   string `json:"severity"` // HIGH, MEDIUM, LOW
	Location   string `json:"location"`
	Detail     string `json:"detail"`
	Suggestion string `json:"suggestion"`
}

// SimReport aggregates prefix-cache simulation stats, divergence diagnostics, cost savings, and KV001-KV006 findings.
type SimReport struct {
	Source               string            `json:"source"`
	Engine               EngineProfile     `json:"engine"`
	RequestCount         int               `json:"request_count"`
	TotalInputTokens     int               `json:"total_input_tokens"`
	TotalCachedTokens    int               `json:"total_cached_tokens"`
	OverallHitRate       float64           `json:"overall_hit_rate"`
	SteadyStateHitRate   float64           `json:"steady_state_hit_rate"` // excluding cold request #1
	PotentialHitRate     float64           `json:"potential_hit_rate"`    // if volatile early tokens / tool order fixed
	ActualCostPer100K    float64           `json:"actual_cost_per_100k_usd"`
	PotentialCostPer100K float64           `json:"potential_cost_per_100k_usd"`
	SavingsPer100K       float64           `json:"savings_per_100k_usd"`
	ToolOrderDriftCount  int               `json:"tool_order_drift_count"`
	EarlyBustCount       int               `json:"early_bust_count"`
	Divergences          []DivergencePoint `json:"divergences,omitempty"`
	Requests             []RequestResult   `json:"requests"`
	HighCount            int               `json:"high_count"`
	MediumCount          int               `json:"medium_count"`
	LowCount             int               `json:"low_count"`
	HealthScore          int               `json:"health_score"`
	Grade                string            `json:"grade"`
	Findings             []Finding         `json:"findings"`
}

var (
	reISO8601 = regexp.MustCompile(`\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}`)
	reUUID    = regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	reReqID   = regexp.MustCompile(`(?i)^(req|trace|sess|user|id)[-_:=][a-z0-9_-]{3,}$`)
)

// LoadJSONL reads rendered PromptRequests from a JSONL file.
func LoadJSONL(path string) ([]PromptRequest, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()
	return ParseJSONL(f)
}

// ParseJSONL parses PromptRequests from an io.Reader.
func ParseJSONL(r io.Reader) ([]PromptRequest, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	var out []PromptRequest
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		var req PromptRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			return nil, fmt.Errorf("line %d: %w", lineNo, err)
		}
		if strings.TrimSpace(req.ID) == "" {
			req.ID = fmt.Sprintf("req-%03d", lineNo)
		}
		out = append(out, req)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no prompt requests found")
	}
	return out, nil
}

func tokenizeRendered(req PromptRequest, sortTools bool) (tokens []string, systemEnd int, toolsEnd int) {
	addText := func(s string) {
		for _, w := range strings.Fields(s) {
			tokens = append(tokens, w)
		}
	}
	if req.System != "" {
		tokens = append(tokens, "<|system|>")
		addText(req.System)
	}
	systemEnd = len(tokens)

	if len(req.Tools) > 0 {
		tools := make([]ToolDef, len(req.Tools))
		copy(tools, req.Tools)
		if sortTools {
			sort.Slice(tools, func(i, j int) bool { return tools[i].Name < tools[j].Name })
		}
		tokens = append(tokens, "<|tools|>")
		for _, t := range tools {
			tokens = append(tokens, "tool:"+t.Name)
			addText(t.Description)
		}
	}
	toolsEnd = len(tokens)

	for _, m := range req.Messages {
		tokens = append(tokens, "<|"+strings.ToLower(m.Role)+"|>")
		addText(m.Content)
	}
	if req.Prompt != "" {
		addText(req.Prompt)
	}
	return tokens, systemEnd, toolsEnd
}

func classifyDivergence(prev, curr string, idx, systemEnd, toolsEnd int) string {
	if reISO8601.MatchString(prev) || reISO8601.MatchString(curr) {
		return "DYNAMIC_TIMESTAMP"
	}
	if reUUID.MatchString(prev) || reUUID.MatchString(curr) || reReqID.MatchString(prev) || reReqID.MatchString(curr) {
		return "DYNAMIC_UUID_OR_ID"
	}
	if idx >= systemEnd && idx < toolsEnd && (strings.HasPrefix(prev, "tool:") || strings.HasPrefix(curr, "tool:")) {
		return "UNSTABLE_TOOL_ORDER"
	}
	return "VOLATILE_PREFIX_VAR"
}

func toolOrderSignature(tools []ToolDef) (rawSig, sortedSig string) {
	if len(tools) == 0 {
		return "", ""
	}
	names := make([]string, len(tools))
	for i, t := range tools {
		names[i] = t.Name
	}
	rawSig = strings.Join(names, ",")
	sorted := make([]string, len(names))
	copy(sorted, names)
	sort.Strings(sorted)
	sortedSig = strings.Join(sorted, ",")
	return rawSig, sortedSig
}

// Simulate evaluates prefix-cache hits across a sequence of PromptRequests and runs KV001-KV006 diagnostics.
func Simulate(source string, reqs []PromptRequest, profile EngineProfile) *SimReport {
	if profile.BlockSize <= 0 {
		profile.BlockSize = 1
	}
	if profile.MinHitRate <= 0 {
		profile.MinHitRate = 0.50
	}

	rep := &SimReport{
		Source:       source,
		Engine:       profile,
		RequestCount: len(reqs),
	}

	var prevTokenLists [][]string
	var steadyTotal, steadyCached int
	var rawSharedSum, potentialSharedSum int
	var firstRawToolSig, firstSortedToolSig string

	// Track token-position frequency across requests to estimate optimal cacheable static prefix
	allToks := make([][]string, len(reqs))
	sysEnds := make([]int, len(reqs))
	toolEnds := make([]int, len(reqs))
	for i, r := range reqs {
		toks, se, te := tokenizeRendered(r, false)
		allToks[i] = toks
		sysEnds[i] = se
		toolEnds[i] = te

		rawSig, sortedSig := toolOrderSignature(r.Tools)
		if rawSig != "" {
			if firstRawToolSig == "" {
				firstRawToolSig = rawSig
				firstSortedToolSig = sortedSig
			} else if rawSig != firstRawToolSig && sortedSig == firstSortedToolSig {
				rep.ToolOrderDriftCount++
			}
		}
	}

	// Estimate static/canonicalizable token count by comparing sorted-tool + volatile-stripped sequences
	canonicalToks := make([][]string, len(reqs))
	for i, r := range reqs {
		toks, _, _ := tokenizeRendered(r, true)
		var clean []string
		for _, tok := range toks {
			if reISO8601.MatchString(tok) || reUUID.MatchString(tok) || reReqID.MatchString(tok) {
				continue
			}
			clean = append(clean, tok)
		}
		canonicalToks[i] = clean
	}

	for i, r := range reqs {
		toks := allToks[i]
		total := len(toks)
		bestLCP := 0
		bestPrevIdx := -1
		for pIdx, prev := range prevTokenLists {
			lcp := commonPrefixLen(prev, toks)
			if lcp > bestLCP {
				bestLCP = lcp
				bestPrevIdx = pIdx
			}
		}
		prevTokenLists = append(prevTokenLists, toks)

		cached := 0
		if bestLCP >= profile.MinPrefixTokens {
			cached = (bestLCP / profile.BlockSize) * profile.BlockSize
		}
		if cached > total {
			cached = total
		}
		uncached := total - cached
		hitRate := 0.0
		if total > 0 {
			hitRate = float64(cached) / float64(total)
		}

		rep.TotalInputTokens += total
		rep.TotalCachedTokens += cached
		if i > 0 {
			steadyTotal += total
			steadyCached += cached
			rawSharedSum += bestLCP

			// Potential cached tokens after moving volatile prefix tokens & sorting tools
			bestCanon := 0
			for j := 0; j < i; j++ {
				if l := commonPrefixLen(canonicalToks[j], canonicalToks[i]); l > bestCanon {
					bestCanon = l
				}
			}
			potCached := 0
			if bestCanon >= profile.MinPrefixTokens {
				potCached = (bestCanon / profile.BlockSize) * profile.BlockSize
			}
			if potCached > total {
				potCached = total
			}
			potentialSharedSum += potCached

			// Pinpoint exact divergence when cached hit rate < 50% and there is a previous request
			if bestPrevIdx >= 0 && bestLCP < len(toks) && bestLCP < len(allToks[bestPrevIdx]) {
				prevTok := allToks[bestPrevIdx][bestLCP]
				currTok := toks[bestLCP]
				cause := classifyDivergence(prevTok, currTok, bestLCP, sysEnds[i], toolEnds[i])
				if bestLCP < sysEnds[i] && (cause == "DYNAMIC_TIMESTAMP" || cause == "DYNAMIC_UUID_OR_ID" || (sysEnds[i] > 20 && bestLCP < sysEnds[i]/2)) {
					rep.EarlyBustCount++
				}
				if len(rep.Divergences) < 6 && bestLCP < toolEnds[i] {
					rep.Divergences = append(rep.Divergences, DivergencePoint{
						RequestID:  r.ID,
						TokenIndex: bestLCP,
						PrevToken:  prevTok,
						CurrToken:  currTok,
						Cause:      cause,
					})
				}
			}
		}

		rep.Requests = append(rep.Requests, RequestResult{
			ID:             r.ID,
			TotalTokens:    total,
			CachedTokens:   cached,
			UncachedTokens: uncached,
			HitRate:        round4(hitRate),
			DivergedAt:     bestLCP,
		})
	}

	if rep.TotalInputTokens > 0 {
		rep.OverallHitRate = round4(float64(rep.TotalCachedTokens) / float64(rep.TotalInputTokens))
	}
	if steadyTotal > 0 {
		rep.SteadyStateHitRate = round4(float64(steadyCached) / float64(steadyTotal))
		rep.PotentialHitRate = round4(float64(potentialSharedSum) / float64(steadyTotal))
		if rep.PotentialHitRate < rep.SteadyStateHitRate {
			rep.PotentialHitRate = rep.SteadyStateHitRate
		}
	}

	// Cost per 100,000 steady-state requests
	avgTok := 0.0
	if rep.RequestCount > 0 {
		avgTok = float64(rep.TotalInputTokens) / float64(rep.RequestCount)
	}
	tokens100K := avgTok * 100_000.0
	baseCost := (tokens100K / 1_000_000.0) * profile.InputPricePer1M
	rep.ActualCostPer100K = round2(baseCost * (1.0 - rep.SteadyStateHitRate*profile.CacheReadDiscount))
	rep.PotentialCostPer100K = round2(baseCost * (1.0 - rep.PotentialHitRate*profile.CacheReadDiscount))
	rep.SavingsPer100K = round2(rep.ActualCostPer100K - rep.PotentialCostPer100K)
	if rep.SavingsPer100K < 0 {
		rep.SavingsPer100K = 0
	}

	add := func(rule, kind, sev, loc, detail, sug string) {
		rep.Findings = append(rep.Findings, Finding{
			RuleID:     rule,
			Kind:       kind,
			Severity:   sev,
			Location:   loc,
			Detail:     detail,
			Suggestion: sug,
		})
		switch sev {
		case "HIGH":
			rep.HighCount++
		case "MEDIUM":
			rep.MediumCount++
		case "LOW":
			rep.LowCount++
		}
	}

	// KV001: Early dynamic prefix bust (timestamp / UUID / request ID inside system prompt)
	if rep.EarlyBustCount > 0 {
		sample := ""
		if len(rep.Divergences) > 0 {
			d := rep.Divergences[0]
			sample = fmt.Sprintf(" (e.g. token #%d: %q vs %q, cause=%s)", d.TokenIndex, d.PrevToken, d.CurrToken, d.Cause)
		}
		add("KV001", "PREFIX_CACHE_BUSTED_EARLY", "HIGH", "system_prompt",
			fmt.Sprintf("Dynamic prefix value busted KV cache early on %d/%d warm request(s)%s.",
				rep.EarlyBustCount, max1(rep.RequestCount-1), sample),
			"Move timestamps, request IDs, and per-user variables to the final user message so the static prefix stays identical.")
	}

	// KV002: Unstable tool ordering
	if rep.ToolOrderDriftCount > 0 {
		add("KV002", "UNSTABLE_TOOL_ORDER", "HIGH", "tools",
			fmt.Sprintf("Same tool set was serialized in different order on %d request(s), invalidating KV prefix blocks.", rep.ToolOrderDriftCount),
			"Sort tool definitions deterministically by `name` before rendering requests.")
	}

	// KV003: Low steady-state hit rate
	if rep.RequestCount >= 2 && rep.SteadyStateHitRate < profile.MinHitRate {
		add("KV003", "LOW_CACHE_HIT_RATE", "MEDIUM", "__overall__",
			fmt.Sprintf("Steady-state prefix cache hit rate is %.1f%% (potential %.1f%%), below %.1f%% target.",
				rep.SteadyStateHitRate*100, rep.PotentialHitRate*100, profile.MinHitRate*100),
			"Stabilize the system prompt and tool schema prefix, and keep dynamic context at the tail.")
	}

	// KV004: Shared prefix exists but falls below provider MinPrefixTokens (1024 for OpenAI/Anthropic)
	if rep.RequestCount >= 2 && profile.MinPrefixTokens >= 1024 && rep.SteadyStateHitRate == 0 {
		avgShared := rawSharedSum / max1(rep.RequestCount-1)
		if avgShared >= 120 && avgShared < profile.MinPrefixTokens {
			add("KV004", "BELOW_MIN_CACHE_THRESHOLD", "MEDIUM", "prefix_length",
				fmt.Sprintf("Average shared prefix is %d tokens, below %s's %d-token minimum cacheable prefix.",
					avgShared, profile.Name, profile.MinPrefixTokens),
				"Consolidate static instructions, schemas, and few-shot examples into the shared prefix (>=1,024 tokens) or use vLLM APC.")
		}
	}

	// KV005: High avoidable monthly spend (> $25 per 100k requests)
	if rep.SavingsPer100K >= 25.0 {
		add("KV005", "UNCAPTURED_CACHE_SAVINGS", "MEDIUM", "cost_impact",
			fmt.Sprintf("Fixing prefix busting saves $%.2f per 100k requests ($%.2f -> $%.2f).",
				rep.SavingsPer100K, rep.ActualCostPer100K, rep.PotentialCostPer100K),
			"Apply KV001/KV002 fixes to capture prefix cache read discounts automatically.")
	}

	// KV006: Tiny trace
	if rep.RequestCount < 3 {
		add("KV006", "TINY_REQUEST_TRACE", "LOW", "__dataset__",
			fmt.Sprintf("Trace has only %d request(s); capture >=5 sequential requests to evaluate steady-state hit rate.", rep.RequestCount),
			"Feed a representative multi-turn or batch JSONL capture of at least 5–20 requests.")
	}

	score := 100 - rep.HighCount*24 - rep.MediumCount*12 - rep.LowCount*5
	if score < 0 {
		score = 0
	}
	rep.HealthScore = score
	switch {
	case score >= 90:
		rep.Grade = "A"
	case score >= 80:
		rep.Grade = "B"
	case score >= 70:
		rep.Grade = "C"
	case score >= 55:
		rep.Grade = "D"
	default:
		rep.Grade = "F"
	}
	return rep
}

func commonPrefixLen(a, b []string) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			return i
		}
	}
	return n
}

func max1(n int) int {
	if n < 1 {
		return 1
	}
	return n
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

// DemoDatasets generates two realistic 5-request OpenAI traces (>1024-token shared instructions):
// (1) busted prefix (timestamp on line 1 + shuffled tool order -> 0% cache hit)
// (2) optimized prefix (static system + sorted tools + dynamic metadata in tail -> ~85%+ cache hit).
func DemoDatasets() (busted, optimized []PromptRequest) {
	staticBlock := strings.Repeat("Policy rule: verify user permissions, cite exact line numbers, never leak secrets, keep JSON responses strictly valid, and follow deterministic formatting guidelines. ", 52)
	toolsAB := []ToolDef{
		{Name: "get_order", Description: strings.Repeat("Fetch customer order status, line items, and shipment carrier details. ", 4)},
		{Name: "search_docs", Description: strings.Repeat("Search internal product documentation and return canonical URLs. ", 4)},
	}
	toolsBA := []ToolDef{toolsAB[1], toolsAB[0]}

	questions := []string{
		"Where is order #1042?",
		"Can I update the shipping address on order #1088?",
		"What is the return policy for enterprise seats?",
		"Explain webhook retry backoff headers.",
		"Show invoice tax fields for EU customers.",
	}

	for i, q := range questions {
		ts := fmt.Sprintf("2026-12-30T02:01:0%dZ", i)
		reqID := fmt.Sprintf("req-00%d", i+1)
		tools := toolsAB
		if i%2 == 1 {
			tools = toolsBA
		}
		busted = append(busted, PromptRequest{
			ID:     reqID,
			System: fmt.Sprintf("Current time: %s Request: %s %s", ts, reqID, staticBlock),
			Tools:  tools,
			Messages: []Message{
				{Role: "user", Content: q},
			},
		})
		optimized = append(optimized, PromptRequest{
			ID:     reqID,
			System: staticBlock,
			Tools:  toolsAB,
			Messages: []Message{
				{Role: "user", Content: fmt.Sprintf("[time=%s id=%s] %s", ts, reqID, q)},
			},
		})
	}
	return busted, optimized
}
