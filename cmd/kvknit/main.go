package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/zhaizhoux/kvknit/internal/kv"
)

const version = "0.1.0"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}
	switch args[0] {
	case "sim", "audit", "analyze":
		return runSim(args[1:], stdout, stderr)
	case "demo":
		return runDemo(stdout, stderr)
	case "version", "--version", "-v":
		fmt.Fprintf(stdout, "kvknit v%s\n", version)
		return 0
	case "help", "-h", "--help":
		printUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "kvknit: unknown subcommand %q\n\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `kvknit — Zero-dep LLM prompt-prefix & KV-cache hit rate simulator

Usage:
  kvknit sim <requests.jsonl> [flags]
  kvknit demo
  kvknit version

Flags for sim:
  --engine        openai | anthropic | vllm (default: openai)
  --min-hit-rate  minimum steady-state cache hit rate 0..1 (default: 0.50)
  --format        table | json | md (default: table)
  --html          optional path to write a zero-CDN SVG prefix-cache heatmap
  --fail-on       high | medium | low | none (default: high)
`)
}

func splitFlagsAndPositional(args []string, valueFlags map[string]bool) ([]string, []string) {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			flags = append(flags, a)
			if !strings.Contains(a, "=") && valueFlags[a] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
		} else {
			pos = append(pos, a)
		}
	}
	return flags, pos
}

func runSim(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("sim", flag.ContinueOnError)
	fs.SetOutput(stderr)
	engine := fs.String("engine", "openai", "backend engine profile: openai, anthropic, or vllm")
	minHit := fs.Float64("min-hit-rate", 0.50, "minimum steady-state cache hit rate (0..1)")
	format := fs.String("format", "table", "output format: table, json, or md")
	htmlPath := fs.String("html", "", "optional path to write zero-CDN SVG heatmap HTML")
	failOn := fs.String("fail-on", "high", "exit non-zero threshold: high, medium, low, or none")

	flagArgs, posArgs := splitFlagsAndPositional(args, map[string]bool{
		"--engine": true, "-engine": true,
		"--min-hit-rate": true, "-min-hit-rate": true,
		"--format": true, "-format": true,
		"--html": true, "-html": true,
		"--fail-on": true, "-fail-on": true,
	})
	if err := fs.Parse(flagArgs); err != nil {
		return 2
	}
	if len(posArgs) == 0 {
		fmt.Fprintln(stderr, "kvknit: missing requests JSONL file path")
		return 2
	}

	reqs, err := kv.LoadJSONL(posArgs[0])
	if err != nil {
		fmt.Fprintf(stderr, "kvknit: %v\n", err)
		return 2
	}
	prof := kv.ProfileFor(*engine)
	prof.MinHitRate = *minHit
	rep := kv.Simulate(posArgs[0], reqs, prof)

	if *htmlPath != "" {
		if err := os.WriteFile(*htmlPath, []byte(kv.FormatHTML(rep)), 0o644); err != nil {
			fmt.Fprintf(stderr, "kvknit: write html %s: %v\n", *htmlPath, err)
			return 2
		}
	}

	switch strings.ToLower(*format) {
	case "table":
		fmt.Fprint(stdout, kv.FormatTable(rep))
	case "md", "markdown":
		fmt.Fprint(stdout, kv.FormatMarkdown(rep))
	case "json":
		b, err := kv.FormatJSON(rep)
		if err != nil {
			fmt.Fprintf(stderr, "kvknit: marshal json: %v\n", err)
			return 2
		}
		fmt.Fprintln(stdout, string(b))
	default:
		fmt.Fprintf(stderr, "kvknit: unsupported format %q\n", *format)
		return 2
	}

	switch strings.ToLower(*failOn) {
	case "none":
		return 0
	case "high":
		if rep.HighCount > 0 {
			return 1
		}
	case "medium":
		if rep.HighCount > 0 || rep.MediumCount > 0 {
			return 1
		}
	case "low":
		if len(rep.Findings) > 0 {
			return 1
		}
	default:
		fmt.Fprintf(stderr, "kvknit: unsupported --fail-on %q\n", *failOn)
		return 2
	}
	return 0
}

func runDemo(stdout, _ io.Writer) int {
	busted, optimized := kv.DemoDatasets()
	prof := kv.ProfileFor("openai")

	fmt.Fprintln(stdout, "=== 1) Cache-Busted Trace (Timestamp in Line 1 + Shuffled Tools) ===")
	fmt.Fprintln(stdout, kv.FormatTable(kv.Simulate("demo/busted-prefix.jsonl", busted, prof)))

	fmt.Fprintln(stdout, "=== 2) Cache-Optimized Trace (Static System + Sorted Tools + Tail Vars) ===")
	fmt.Fprint(stdout, kv.FormatTable(kv.Simulate("demo/optimized-prefix.jsonl", optimized, prof)))
	return 0
}
