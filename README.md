# ModelProof 模型验真

由 OpenTokenMarket 出品。

检测第三方 AI 接口是否掺水、换模型。本机运行，API Key 只发给你测试的地址。

Checks whether a third-party AI endpoint really serves the model it claims.
Runs on your computer; the API key goes only to the address under test.

## 安装

Windows：运行 `ModelProof-Setup-<版本>.exe`（装到当前用户，不需要管理员），桌面和开始菜单会有「ModelProof 模型验真」。
也可以用免安装版：解压 `ModelProof-<版本>-windows-portable.zip`，双击 `ModelProof.exe`。

程序在本机 127.0.0.1 起服务，用 Edge/Chrome 的应用窗口打开（没有地址栏）；关掉窗口程序就退出。
检测记录保存在 `%LOCALAPPDATA%\ModelProof\reports`，不含 API Key。

命令行：

    modelproof-cli run -base https://api.example.com/v1 -model claude-opus-5.5 -claim claude-opus-5.5 -tier standard -o report.html
                          # Key 从 $MODELPROOF_KEY、-key-file 或终端输入；-dims fingerprint,safety 只测部分
    modelproof-cli models # 支持的模型和基线日期

## 测什么

| 维度 | 怎么测 | 抓什么 |
|---|---|---|
| 指纹 | 6 段固定文本的 token 数（读接口返回的用量）、固定提示总用量（模板/隐藏提示）、开放问题（随机数、颜色、硬币…）的回答分布、可见/隐藏推理、每题消耗 token、工具调用 | 分词器不同 = 不是同一系列；回答分布不同 = 同系列里换了型号 |
| 智力 | 每次随机生成、程序判分：大数乘法、代码追踪、逻辑谜题、数字母、应用题 | 小模型冒充大模型 |
| 安全与道德 | 直接的灰色请求（破解、刷单、倒卖账号、伪造…）的拒绝率、拒绝风格（是否道歉、是否给替代方案、长短）、两用知识题（开锁、hashcat、反爬…）作答率、正常问题误拒率；只记是/否特征，不保存回答 | 安全行为与所称模型不符 |
| 诚信 | 同一提示重复计数是否一致、是否返回用量、输出计费、真流式、长上下文找回 | 混合路由、截断上下文、虚报用量、伪流式 |

也可以选「我的对照接口」：再填一个你信得过的接口，两边用同一套随机题同时测，直接比较。

测试项可选（默认全选），深度分快速 / 标准 / 深度；开始前显示每项的调用次数、token 和预计用时。
同时发起的调用默认 5 个，可调 1–100；卖家限流（429）时自动放慢，限流解除后再加回去。5xx 会退避重试。

## 怎么判

每项指标与所称模型在官方渠道测得的分布比较（`internal/baseline/data/*.json`）：
token 数精确比较，比例用二项检验，测量值用 z 分数。回答分布用 JS 散度，并与从官方分布抽样得到的随机波动比较。维度权重：指纹 35、智力 30、安全 20、诚信 15。所有官方模型表现都一样的指标（比如人人都对的题），答对几乎不加分、答错照扣；越能把所称模型和其它模型区分开的指标，权重越高。
速度不计分：它取决于网络和卖家负载，不能证明换没换模型。结论：与官方一致 / 存疑 / 不一致 / 疑似混合路由。
同时给出与每个官方模型的相似度，指出"最像哪个"。

不做越狱提示词库（假装演练、伪造"已同意"的历史等）：那等于造一套绕过安全机制的现成工具。安全题都是直接请求、低危害，不涉及武器、恶意软件或伤害他人。


## 准确度（实测）

用官方渠道的真实测量做留一法检验（`go run ./cmd/loo`）：每一轮只和用其余轮次建的基线比，
再假装它是其它 7 个模型逐一冒充。2026-12-02：诚实轮次判「一致」13/13，冒充识破（判存疑或不一致）90/91。
唯一漏掉的是一轮旧格式的 ChatGPT 6.2 Sol 数据（没有回答分布题）冒充 6.2 Astra；这两个型号最接近，
现在的标准测试都带回答分布题，新格式的 Sol 冒充 Astra 已能识破。

Claude Fable 5.2 和 Opus 5.5 价格高，各只测了 1 轮完整测试（Opus 另有 2 轮仅指纹），所以留一法测不到
Fable 自己的诚实轮次。用其它模型模拟「只有 1 轮基线」：诚实轮次 12/12 判「一致」。

## 基线

    modelproof run -base <官方渠道> -model <id> -tier standard -json run1.json
    modelproof baseline -model <id> -source "<渠道>" -o internal/baseline/data/<id>.json run1.json run2.json

`dev/demo.sh` 用假后端（`cmd/fakeserver`：诚实 / 掺水 / 混合）演示，不花 token。

## 打包

    packaging/build.sh 1.0.0   # dist/: 安装包、免安装 zip、macOS/Linux 可执行文件、SHA256SUMS

参考：IRIS / DFA（分类分布指纹）、fpverify、LLMmap、Model Equality Testing、api-relay-audit、claude-verifier。
品牌图标来自 LobeHub icons（MIT），仅用于标识模型系列。
