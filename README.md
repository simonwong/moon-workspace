# Moon Workspace

自己用的工作台，一个 Mac 桌面应用。全用 Go 写，界面用 [MyGo](https://mygo.run) 的 `mygo/ui` 画。数据存在本机的 SQLite，可以经 iCloud 云盘在几台 Mac 之间同步。对话用 Gemini。

## 平时用的命令

| 要做什么 | 命令 |
| --- | --- |
| 边改边看 | `bun run dev`，数据和装好的应用分开 |
| 全部检查 | `bun run check`，在后台跑，不弹窗 |
| 装生产版 | `bun run install:mac` |
| 装测试版 | `bun run install:test` |

第一次先跑 `bun install`。装之前退出正开着的那个应用。

## 出了问题

- **日志**在 `~/Library/Logs/Moon Workspace`，也可以从“帮助”菜单点“显示日志”。
- **数据**在 `~/Library/Application Support/Moon Workspace`。`backups` 里每天一份，留 30 份，在设置里恢复。数据文件坏了，打开应用时会直接给出恢复的按钮。
- **装的是哪次提交**，看“关于 Moon Workspace”括号里那串。带 `+` 表示打包时还有没提交的改动。

## 文档

- [docs/PRODUCT.md](docs/PRODUCT.md)：为什么做成这样，附原话，还有否定过的方案。
- [GLOSSARY.md](GLOSSARY.md)：项目、任务、空间这些词各指什么。
- [docs/two-layer.md](docs/two-layer.md)：项目和任务的规则。
- [docs/design-system.md](docs/design-system.md)：界面怎么设计，代码里从哪改。
- [docs/api.md](docs/api.md)：外面的 AI 怎么看工作台里的内容。
- [docs/adr](docs/adr)：不容易回头的技术决定和原因。
