#!/usr/bin/env bash
set -euo pipefail

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

go build -o "$TMP_DIR/kvknit" ./cmd/kvknit

"$TMP_DIR/kvknit" version | grep -q "kvknit v"

"$TMP_DIR/kvknit" demo > "$TMP_DIR/demo.txt"
grep -q "KV001" "$TMP_DIR/demo.txt"
grep -q "KV002" "$TMP_DIR/demo.txt"
grep -q "DYNAMIC_TIMESTAMP" "$TMP_DIR/demo.txt"
grep -q "100/100 (Grade A)" "$TMP_DIR/demo.txt"

"$TMP_DIR/kvknit" sim examples/trace.jsonl --engine vllm --html "$TMP_DIR/heatmap.html" --fail-on none > /dev/null
grep -q "<svg" "$TMP_DIR/heatmap.html"

echo "smoke test passed"
