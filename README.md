# Caca

English | [简体中文](./README.zh-CN.md)

Caca is a lightweight, native multi-platform client for self-hosted [Memos](https://usememos.com/) servers, designed with [Sunbeam](https://github.com/AstraFoundry/design) visual minimalism.

## Repository Structure

```text
caca/
├── desktop/                # Native macOS & Windows client (Go + MyGo)
├── android/                # Android client (planned, Kotlin)
├── docs/                   # Shared design mockups & documentation
├── README.md               # English documentation
├── README.zh-CN.md         # Simplified Chinese documentation
└── THIRD_PARTY_LICENSES.md # Third-party open-source licenses
```

## Desktop Client Features (`desktop/`)

- **Calendar & Timeline**: Split and expandable full-month calendar views (state persisted across launches), double-click empty days to create notes, soft Sunbeam hover fade transitions, and quick single-day / full-month toggling.
- **Native Single-Pane Markdown Editor**: Powered by the [ArcMD](https://github.com/Ciao1019/ArcMD) native MyGo Markdown engine — live WYSIWYG editing with `/` slash commands, floating format toolbar, KaTeX inline & block math, Mermaid diagrams, tables, syntax-highlighted code blocks, clipboard/drag-and-drop image upload to Memos attachments, and native IME support.
- **Compact Todo & Done Lists**: Dedicated borderless Sunbeam compact list view for `#todo` (earliest-to-latest) and `#done` (latest-to-earliest) tags with one-click status switching and hover preview icons.
- **Global Quick Capture & AI Task Decomposition**: Optional system-wide hotkey to summon a floating mini-note window with a date picker and OpenAI/Anthropic-compatible AI task decomposition (`⌘T` / `Ctrl+T`) into dated `#todo` memos.
- **S3-Compatible Cloud Mirror & Disaster Recovery**: One-way object-level incremental sync to S3-compatible storage (with Memos S3 auto-prefill, empty-server protection, and explicit Restore from Cloud).
- **Native Desktop Integration**: Light / Dark / System appearance, five Sunbeam accent palettes, Simplified Chinese / Traditional Chinese / English UI, configurable close-window behavior (macOS Menu Bar / Dock / Quit, Windows Tray / Quit), and in-app GitHub Release auto-updater.

## Development & Building

### Desktop (`desktop/`)

```bash
cd desktop

# Run tests
go test -count=1 ./...

# Build macOS (.app / .dmg) and Windows (Caca.exe + portable .zip)
./scripts/build.sh
```

Build outputs are written to `desktop/build/darwin-arm64/` and `desktop/build/windows-amd64/`.

### Android (`android/`)

Reserved for the upcoming native Kotlin Android client.

## Acknowledgments

- **[ArcMD](https://github.com/Ciao1019/ArcMD)** (MIT License): Caca's desktop Markdown writing page integrates ArcMD's native MyGo rich-text Markdown editor engine (`desktop/internal/arcmd/`), providing live Markdown round-tripping, KaTeX math rendering, Mermaid diagrams, tables, and native IME handling. Huge thanks to [@Ciao1019](https://github.com/Ciao1019) and all ArcMD contributors! Full license text is included in [`THIRD_PARTY_LICENSES.md`](./THIRD_PARTY_LICENSES.md) and [`desktop/internal/arcmd/LICENSE`](./desktop/internal/arcmd/LICENSE).
- **[MyGo](https://github.com/egoist/mygo)**: Native cross-platform GPU UI framework for Go.
- **[Memos](https://github.com/usememos/memos)**: Open-source, self-hosted note-taking service.
