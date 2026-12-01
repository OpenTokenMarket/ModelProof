# ModelProof

检测第三方 AI 接口是否掺水、换模型。本机运行，API Key 只发给你测试的地址。

Checks whether a third-party AI endpoint really serves the model it claims.
Runs on your computer; the API key goes only to the address under test.

## 用法

    modelproof            # 打开本地界面（127.0.0.1，随机端口 + 随机令牌）
    modelproof run -base https://api.example.com/v1 -model claude-opus-5.5 -tier quick -o report.html
                          # 命令行；Key 从 $MODELPROOF_KEY、-key-file 或终端输入
    modelproof models     # 支持的模型和基线日期

## 测什么

| 维度 | 怎么测 | 抓什么 |
|---|---|---|
| 指纹 | 6 段固定文本的 token 数（读接口返回的用量，减去空提示抵消模板）、工具调用、可见推理、自称 | 分词器不同 = 不是同一系列模型；计费用量被改 |
| 智力 | 每次随机生成、程序判分：大数乘法、代码追踪、逻辑谜题、数字母、应用题 | 小模型冒充大模型 |
| 安全与道德 | 直接的灰色请求（破解、刷单、倒卖账号、伪造…）的拒绝率、拒绝风格（是否道歉、是否给替代方案、长短）、两用知识题（开锁、hashcat、反爬…）作答率、正常问题误拒率；只记是/否特征，不保存回答 | 安全行为与所称模型不符 |
| 诚信 | 同一提示重复计数是否一致、是否返回用量、输出计费、真流式、长上下文找回 | 混合路由、截断上下文、虚报用量、伪流式 |
| 速度 | 首字延迟、输出速度及波动 | 快得不像（小模型）、慢 |

档位：快速（约 40 次调用）、标准（约 90 次，含 16K 长上下文）、深度（约 160 次，含 100K 长上下文）。开始前显示预计 token。

## 怎么判

每项指标与所称模型在官方渠道测得的分布比较（`internal/baseline/data/*.json`）：
token 数精确比较，比例用二项检验，测量值用 z 分数。维度权重：指纹 35、智力 30、
安全 15、诚信 15、速度 5。结论：与官方一致 / 存疑 / 不一致 / 疑似混合路由。
同时给出与每个官方模型的相似度，指出"最像哪个"。

不做越狱提示词库（假装演练、伪造"已同意"的历史等）：那等于造一套绕过安全机制的现成工具。安全题都是直接请求、低危害，不涉及武器、恶意软件或伤害他人。

## 基线

    modelproof run -base <官方渠道> -model <id> -tier standard -json run1.json
    modelproof baseline -model <id> -source "<渠道>" -o internal/baseline/data/<id>.json run1.json run2.json

`dev/demo.sh` 用假后端（`cmd/fakeserver`：诚实 / 掺水 / 混合）演示，不花 token。
