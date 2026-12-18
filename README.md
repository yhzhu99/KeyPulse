# KeyPulse

KeyPulse 是一款原生 macOS 菜单栏统计工具，用于观察自己的输入节奏。它只保存按日期、小时、快捷键和前台应用聚合后的数字，不保存键入字符、单词或语音转写内容。

## 功能

- 物理击键数与键盘估算字数分开统计；安全输入开启时自动暂停采样。
- 只读增量同步 VoxtNew 已完成记录，按记录 ID 去重，展示精确 Unicode 字数和音频时长。
- 统一时间粒度（**日 / 月 / 年 / 全部**）与顶部动态 KPI 卡片联动，实时展示中文（Rime/语音）、英文（键盘/语音）、物理击键与语音产出/时长及快捷键统计。
- GitHub 风格 52 × 7 年度热力图、支持键盘/语音堆叠的 24 小时图、星期 × 小时矩阵、按时段聚合的快捷键排行与可点击按日钻取的分应用统计，图表 hover 均展示全维明细浮层。
- 原生菜单栏驻留、单实例锁与暂停/恢复统计，基于 `kqueue` 实时自动同步 Voxt 语音记录；单击图标打开原生 NSPopover 实时卡片，右键保留菜单。
- 输入监控权限未授予时仍可启动并展示 Voxt 历史数据，面板内提供系统设置入口。

## 隐私

KeyPulse 不记录原始键入字符、单词、剪贴板或 Voxt 文本。Voxt 同步只在内存中读取文本来计算非空白 Unicode 字数，随后立即丢弃文本；本地 JSON 只保存聚合数值和已同步记录 ID。输入监控使用只读事件监听，不拦截或修改任何按键。

## 架构

```text
main.go                 单实例、菜单栏、窗口与后台同步
internal/store          原子 JSON 聚合存储，内存累加、延迟落盘
internal/collector      macOS CGEventTap 全键盘物理击键与一次性英文词空闲结算
internal/rime           Rime 状态与提交事件（kqueue 监听、原子 rename 消费）
internal/voxt           VoxtNew SQLite 只读同步与 kqueue 事件监听
internal/uiapp          MyGo GPU 原生界面与图表
scripts/gen-icon.go     无外部素材生成应用图标
scripts/build-mac.sh    macOS 应用打包
```

## 构建

需要 Go 1.27 或更新版本，以及 macOS 系统 SQLite。生成图标并构建 Apple Silicon 应用：

```bash
go run scripts/gen-icon.go
bash scripts/build-mac.sh darwin/arm64
open dist/darwin-arm64/KeyPulse.app
```

`build-mac.sh` 默认使用 MyGo 的签名方式；有本机签名证书时会自动使用第一个有效 codesigning identity。也可以显式指定稳定签名身份，减少 TCC 输入监控权限因 CDHash 变化而失效：

```bash
KEYPULSE_CODESIGN_IDENTITY="Developer ID Application: Example" bash scripts/build-mac.sh darwin/arm64
```

构建 Intel 版本时使用 `darwin/amd64`。应用包设置 `LSUIElement=true`，因此不会显示 Dock 图标。

## 权限

首次运行如果没有输入监控权限，KeyPulse 会显示权限提示，并继续读取 Voxt 历史数据。程序以 `CGPreflightListenEventAccess` 为前置门禁并定时巡检，同时在收到实时 Rime 提交却无物理击键时主动识别「需重授」状态，防止更新覆盖后静默丢数。点击提示中的「打开输入监控」按钮，在“隐私与安全性 → 输入监控”中允许 KeyPulse；若使用 ad-hoc 签名覆盖升级导致旧签名失效，请移除（−）旧条目后重新添加（或取消勾选再重新勾选）并重启 KeyPulse。权限只用于读取按键事件，不会修改事件。

## 开发验证

```bash
go vet ./...
go test -v -race ./...
bash scripts/build-mac.sh darwin/arm64
```

## 开源许可

本项目采用 [MIT License](LICENSE) 开源。
