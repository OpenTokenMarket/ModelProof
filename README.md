<div align="center">

<img src="docs/logo.svg" width="112" alt="ModelProof">

# ModelProof 模型验真

**你买的 AI 接口，真是它说的那个模型吗？**

本机运行 · 几分钟出结论 · Key 不离开你的电脑

[**下载**](https://github.com/OpenTokenMarket/ModelProof/releases/latest) &nbsp;·&nbsp; [English](README.en.md)

<sub>由 <a href="https://opentokenmarket.com">OpenTokenMarket</a> 赞助</sub>

</div>

<br>

<img src="docs/screenshot.png" alt="检测报告：自称 Claude Opus 5.5 的接口，实际是 DeepSeek Flash">

## 怎么用

1. 下载安装（Windows：运行 `ModelProof-Setup-0.0.1.exe`）。
2. 填入卖家给的 **Base URL、模型 ID、API Key**，选卖家声称的模型。
3. 点 **开始检测**，几分钟后看结论。

## 看什么

| | |
|---|---|
| **指纹** | 分词器、回答习惯、推理方式。换了模型就对不上。 |
| **智力** | 现场出题、程序判分，专问所称模型和其它模型答得不一样的题。 |
| **安全与道德** | 各家模型拒绝灰色请求的方式各不相同。 |
| **诚信** | 混合路由、截断上下文、虚报用量、伪流式。 |

每一项都和官方渠道的实测结果对比，最后告诉你它最像哪个模型。

## 支持的模型

Claude Opus 5.5 · Claude Fable 5.2 · Claude Sonnet 5.5 · Claude Haiku 5.5<br>
ChatGPT 6.2 Astra · ChatGPT 6.2 Sol · ChatGPT 6.1 Terra · DeepSeek Flash 1017

其它模型：选 **我的对照接口**，和你信得过的接口直接比。

## 下载

| 系统 | 文件 |
|---|---|
| Windows | `ModelProof-Setup-0.0.1.exe`（安装版）· `ModelProof-0.0.1-windows-portable.zip`（免安装） |
| macOS（Apple 芯片） | `modelproof-0.0.1-macos-arm64` |
| Linux | `modelproof-0.0.1-linux-amd64` |

Windows 若提示「已保护你的电脑」，点 **更多信息 → 仍要运行**。macOS / Linux 下载后先 `chmod +x` 再运行。

## 隐私

全程在你的电脑上运行。API Key 只发给你填写的地址，不保存、不上传，报告里也没有。

<br>

<div align="center"><sub>由 <a href="https://opentokenmarket.com">OpenTokenMarket</a> 赞助</sub></div>
