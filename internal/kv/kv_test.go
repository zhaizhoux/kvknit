package kv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSimulateBustedAndOptimizedTraces(t *testing.T) {
	busted, optimized := DemoDatasets()
	prof := ProfileFor("openai")

	// 1) Busted prefix trace: 0% cache hit, catches KV001, KV002, KV003, KV005
	repBad := Simulate("demo/busted.jsonl", busted, prof)
	if repBad.SteadyStateHitRate != 0 || repBad.PotentialHitRate < 0.80 {
		t.Fatalf("expected 0%% actual vs >=80%% potential hit rate, got actual=%.2f potential=%.2f",
			repBad.SteadyStateHitRate, repBad.PotentialHitRate)
	}
	got := map[string]bool{}
	for _, f := range repBad.Findings {
		got[f.RuleID] = true
	}
	for _, want := range []string{"KV001", "KV002", "KV003", "KV005"} {
		if !got[want] {
			t.Errorf("expected rule %s to trigger, findings=%+v", want, repBad.Findings)
		}
	}
	if len(repBad.Divergences) == 0 || repBad.Divergences[0].Cause != "DYNAMIC_TIMESTAMP" {
		t.Errorf("expected DYNAMIC_TIMESTAMP divergence, got %+v", repBad.Divergences)
	}
	if !strings.Contains(FormatTable(repBad), "DYNAMIC_TIMESTAMP") || !strings.Contains(FormatMarkdown(repBad), "`KV001`") {
		t.Errorf("missing expected divergence output")
	}
	htmlOut := FormatHTML(repBad)
	if !strings.Contains(htmlOut, "<svg") || strings.Contains(htmlOut, "http://") || strings.Contains(htmlOut, "https://") {
		t.Errorf("HTML must include zero-CDN inline SVG")
	}

	// 2) Optimized trace passes 100/100 Grade A across OpenAI, Anthropic, and vLLM profiles
	for _, engine := range []string{"openai", "anthropic", "vllm"} {
		repGood := Simulate("demo/optimized.jsonl", optimized, ProfileFor(engine))
		if len(repGood.Findings) != 0 || repGood.HealthScore != 100 || repGood.Grade != "A" {
			t.Errorf("engine=%s expected 100/100 Grade A, got score=%d hit=%.2f findings=%+v",
				engine, repGood.HealthScore, repGood.SteadyStateHitRate, repGood.Findings)
		}
	}

	// 3) Below 1024-token threshold + tiny trace triggers KV004 & KV006
	shortSys := strings.Repeat("Static instruction token block ", 60) // ~240 tokens < 1024
	shortReqs := []PromptRequest{
		{ID: "s1", System: shortSys, Messages: []Message{{Role: "user", Content: "hi 1"}}},
		{ID: "s2", System: shortSys, Messages: []Message{{Role: "user", Content: "hi 2"}}},
	}
	repShort := Simulate("short.jsonl", shortReqs, ProfileFor("anthropic"))
	gotShort := map[string]bool{}
	for _, f := range repShort.Findings {
		gotShort[f.RuleID] = true
	}
	if !gotShort["KV004"] || !gotShort["KV006"] {
		t.Errorf("expected KV004 and KV006 on short/tiny trace, got %+v", repShort.Findings)
	}
	if js, err := FormatJSON(repShort); err != nil || !strings.Contains(string(js), `"KV004"`) {
		t.Errorf("FormatJSON error: %v", err)
	}
}

func TestLoadJSONLAndErrors(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "trace.jsonl")
	raw := "# comment\n{\"id\":\"r1\",\"system\":\"hello\",\"messages\":[{\"role\":\"user\",\"content\":\"hi\"}]}\n"
	if err := os.WriteFile(p, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	reqs, err := LoadJSONL(p)
	if err != nil || len(reqs) != 1 || reqs[0].ID != "r1" {
		t.Fatalf("LoadJSONL unexpected: %+v err=%v", reqs, err)
	}
	if _, err := LoadJSONL("/nonexistent/trace.jsonl"); err == nil {
		t.Error("expected missing file error")
	}
	if _, err := ParseJSONL(strings.NewReader("   \n")); err == nil {
		t.Error("expected empty JSONL error")
	}
	if _, err := ParseJSONL(strings.NewReader("{bad\n")); err == nil {
		t.Error("expected parse error")
	}
}
