# Caca

Caca 是一款基于 Go + [MyGo](https://github.com/egoist/mygo) 构建的跨平台（macOS / Windows）原生 [Memos](https://usememos.com/) 桌面客户端。

## 主要特性

- **简洁日历与时间线**：支持单日 / 整月快速切换、可展开的全月日历视图（状态持久化）、双击空白日期快速新建笔记。
- **所见即所得原生 Markdown 写作页（`arcmd` 分支）**：集成来自 [ArcMD](https://github.com/Ciao1019/ArcMD) 的原生单栏富文本 Markdown 编辑器，无需左右分栏预览，支持斜杠命令（`/`）、行内悬浮格式栏、KaTeX 数学公式、Mermaid 图表、表格、代码高亮、图片拖拽/剪贴板粘贴自动上传 Memos 附件等。
- **全局快捷键快速笔记 & AI 任务拆解**：支持自定义系统全局快捷键唤出悬浮小窗，可选择日期、接入 OpenAI 兼容模型自动拆解日程待办（`⌘T` / `Ctrl+T`）。
- **S3 兼容云端镜像与灾难恢复**：对象级单向增量镜像同步，内置空库保护与显式云端覆盖恢复。
- **桌面原生细节**：支持浅色 / 深色 / 跟随系统、多款主题色、简/繁/英三语切换、自定义关闭窗口行为（macOS 菜单栏 / Dock、Windows 系统托盘）以及应用内检查更新。

## 开发与构建

```bash
# 运行测试
go test -count=1 ./...

# 构建 macOS 与 Windows 版本
go tool mygo build -platform darwin/arm64,windows/amd64 -skip-installer
```

## 致谢（Acknowledgments）

- **[ArcMD](https://github.com/Ciao1019/ArcMD)**（MIT License）：本分支（`arcmd`）的笔记写作页面直接集成了 ArcMD 的原生 MyGo Markdown 编辑器引擎（`internal/arcmd/...`），包含富文本排版、所见即所得 Markdown 双向转换、KaTeX 公式渲染、Mermaid 图表、表格与原生 IME 输入支持。衷心感谢 [@Ciao1019](https://github.com/Ciao1019) 及所有 ArcMD 贡献者的卓越开源工作！完整许可协议见 [`THIRD_PARTY_LICENSES.md`](./THIRD_PARTY_LICENSES.md) 与 [`internal/arcmd/LICENSE`](./internal/arcmd/LICENSE)。
- **[MyGo](https://github.com/egoist/mygo)**：跨平台原生 Go GPU UI 框架。
- **[Memos](https://github.com/usememos/memos)**：轻量级开源自托管笔记服务。
