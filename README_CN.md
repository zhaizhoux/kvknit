# kvknit

> **零依赖 LLM 提示词前缀与 KV-Cache 命中率仿真器（`KV001`–`KV006`）— 精确指出击穿 OpenAI / Anthropic / vLLM 自动前缀缓存的 Token 位置、计算每 10 万请求可省美元，并导出零 CDN SVG 热力图。**

系统提示词第一行里一个时间戳、UUID 或未排序的工具定义列表，就足以把自动前缀缓存命中率从 **93%+ 直接打到 0%**，造成账单翻倍与首字延迟暴涨。`kvknit` 按三大推理引擎真实分块规则离线回放 JSONL 请求流，秒级定位前缀分叉点并量化省钱空间。

## 核心特性

- **三大引擎分块仿真**：内置 **OpenAI**（1024 起步 / 128 分块）、**Anthropic**（1024 起步 / 90% 缓存读折扣）与 **vLLM/SGLang**（16 Token PagedAttention 分块）规则。
- **精确分叉点取证**：直接定位 `token=#3 DYNAMIC_TIMESTAMP "2026-12-30T02:01:00Z" -> "2026-12-30T02:01:01Z"` 与工具乱序漂移（`KV001`–`KV006`）。
- **收益量化与可视化**：对比实际与理论最优命中率、核算每 10 万次请求省钱额，并生成 `--html heatmap.html` 零外链 SVG 热力图。
- **零外部依赖**：纯 Go 1.22+ 标准库实现，自带 `kvknit demo` 离线演示。

## 快速开始

```bash
go install github.com/zhaizhoux/kvknit/cmd/kvknit@latest

# 运行内置离线演示（缓存击穿请求流 vs 前缀优化请求流）
kvknit demo

# 按 Anthropic/OpenAI/vLLM 规则仿真并导出 SVG 热力图
kvknit sim examples/trace.jsonl --engine anthropic --html kv-heatmap.html
```

## 开源协议

MIT License，详见 [LICENSE](LICENSE)。
