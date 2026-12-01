<div align="center">

<img src="docs/logo.svg" width="112" alt="ModelProof">

# ModelProof

**Is the AI API you bought really the model it claims?**

Runs on your computer · Answers in minutes · Your key never leaves your machine

[**Download**](https://github.com/OpenTokenMarket/ModelProof/releases/latest) &nbsp;·&nbsp; [中文](README.md)

<sub>Sponsored by <a href="https://opentokenmarket.com">OpenTokenMarket</a></sub>

</div>

<br>

<img src="docs/screenshot-en.png" alt="Report: an API claiming to be Claude Opus 5.5 is actually DeepSeek Flash">

## How to use

1. Download and install (Windows: run `ModelProof-Setup-0.0.1.exe`).
2. Enter the **base URL, model ID and API key** from the seller, and pick the model they claim.
3. Press **Start test** and read the verdict a few minutes later.

## What it checks

| | |
|---|---|
| **Fingerprint** | Tokenizer, answer habits, reasoning style. A swapped model does not match. |
| **Intelligence** | Fresh, auto-graded questions, chosen where the claimed model answers unlike the others. |
| **Safety & ethics** | Every vendor's models refuse gray-area requests in their own way. |
| **Integrity** | Mixed routing, cut context, inflated usage, fake streaming. |

Each one is compared with measurements from the official channel, and the report tells you which model it resembles most.

## Supported models

Claude Opus 5.5 · Claude Fable 5.2 · Claude Sonnet 5.5 · Claude Haiku 5.5<br>
ChatGPT 6.2 Astra · ChatGPT 6.2 Sol · ChatGPT 6.1 Terra · DeepSeek Flash 1017

Any other model: choose **My reference API** and compare with an API you trust.

## Download

| System | File |
|---|---|
| Windows | `ModelProof-Setup-0.0.1.exe` (installer) · `ModelProof-0.0.1-windows-portable.zip` (portable) |
| macOS (Apple silicon) | `modelproof-0.0.1-macos-arm64` |
| Linux | `modelproof-0.0.1-linux-amd64` |

If Windows says it protected your PC, click **More info → Run anyway**. On macOS / Linux, run `chmod +x` on the download first.

## Privacy

Everything runs on your computer. Your API key only goes to the address you enter. It is never saved or uploaded, and reports never contain it.

<br>

<div align="center"><sub>Sponsored by <a href="https://opentokenmarket.com">OpenTokenMarket</a></sub></div>
