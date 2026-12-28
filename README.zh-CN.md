# Caca

[English](./README.md) | 简体中文

Caca 是一款面向自托管 [Memos](https://usememos.com/) 服务的轻量级跨平台原生客户端，遵循 [Sunbeam](https://github.com/AstraFoundry/design) 极简设计准则。

## 仓库目录结构

```text
caca/
├── desktop/                # macOS & Windows 原生桌面客户端（Go + MyGo）
├── android/                # Android 客户端（规划中，Kotlin）
├── docs/                   # 通用设计稿与文档
├── README.md               # 英文文档
├── README.zh-CN.md         # 简体中文文档
└── THIRD_PARTY_LICENSES.md # 第三方开源许可协议
```

## 桌面客户端特性（`desktop/`）

- **简洁日历与时间线**：支持单日 / 整月快速切换、可展开的全月日历视图（自动记忆展开状态）、双击空白日期快速新建笔记，以及遵循 Sunbeam 动效规范的柔和淡入淡出悬停反馈。
- **原生单栏所见即所得 Markdown 写作页**：集成来自 [ArcMD](https://github.com/Ciao1019/ArcMD) 的原生 MyGo Markdown 编辑器引擎，无需左右分栏预览，支持 `/` 斜杠命令、选中文本悬浮格式栏、KaTeX 行内/块级公式、Mermaid 图表、表格、代码高亮、图片拖拽/剪贴板粘贴自动上传 Memos 附件及原生 IME。
- **Todo / Done 专属紧凑列表**：针对 `#todo`（时间从早到晚）与 `#done`（时间从晚到早）提供无卡片扁平紧凑列表视图，支持悬停预览目标状态图标并一键切换完成状态。
- **全局快捷键快速笔记 & AI 任务拆解**：支持自定义系统全局快捷键唤出悬浮小窗，可选择日期、接入 OpenAI / Anthropic 兼容模型将内容拆解为带日期的 `#todo` 待办（`⌘T` / `Ctrl+T`）。
- **S3 兼容云端镜像与灾难恢复**：对象级单向增量镜像同步，支持自动读取 Memos S3 配置、空库保护与显式云端覆盖恢复。
- **桌面原生细节**：浅色 / 深色 / 跟随系统、五款主题色、简/繁/英三语切换、自定义关闭窗口行为（macOS 菜单栏 / Dock / 退出、Windows 系统托盘 / 退出）及应用内 GitHub Release 自动检查更新。

## 开发与构建

### 桌面端（`desktop/`）

```bash
cd desktop

# 运行测试
go test -count=1 ./...

# 构建 macOS（.app / .dmg）与 Windows（Caca.exe + 便携 .zip）
./scripts/build.sh
```

构建产物位于 `desktop/build/darwin-arm64/` 与 `desktop/build/windows-amd64/`。

### 安卓端（`android/`）

预留目录，后续计划基于 Kotlin 构建原生 Android 客户端。

## 致谢（Acknowledgments）

- **[ArcMD](https://github.com/Ciao1019/ArcMD)**（MIT License）：Caca 桌面端的笔记写作页面集成了 ArcMD 的原生 MyGo Markdown 编辑器引擎（`desktop/internal/arcmd/`），包含富文本排版、所见即所得 Markdown 双向转换、KaTeX 公式渲染、Mermaid 图表、表格与原生 IME 输入支持。衷心感谢 [@Ciao1019](https://github.com/Ciao1019) 及所有 ArcMD 贡献者的卓越开源工作！完整许可协议见 [`THIRD_PARTY_LICENSES.md`](./THIRD_PARTY_LICENSES.md) 与 [`desktop/internal/arcmd/LICENSE`](./desktop/internal/arcmd/LICENSE)。
- **[MyGo](https://github.com/egoist/mygo)**：跨平台原生 Go GPU UI 框架。
- **[Memos](https://github.com/usememos/memos)**：轻量级开源自托管笔记服务。
