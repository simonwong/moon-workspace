# Moon Workspace

自己用的工作台：Mac 桌面应用，全用 Go 写，界面也是 Go 画的（[MyGo](https://mygo.run) 的 `mygo/ui`）。数据在本机的 SQLite，可以经 iCloud 云盘在几台 Mac 之间同步，对话接 Gemini。

## 平时用的命令

| 要做什么 | 命令 |
| --- | --- |
| 边改边看 | `bun run dev`（开发窗口，数据另放） |
| 全部检查 | `bun run check`（在后台跑，不弹窗） |
| 装生产版 | `bun run install:mac` |
| 装测试版 | `bun run install:test` |

第一次先 `bun install`。装之前要退出正开着的那个应用。

## 出了问题

- 日志：菜单“帮助 → 显示日志”，在 `~/Library/Logs/Moon Workspace`。
- 数据：`~/Library/Application Support/Moon Workspace`，`backups` 里每天一份，留 30 份。设置里能恢复；数据文件坏了，打开时会直接给出恢复的按钮。
- 装的是哪一次提交：“关于 Moon Workspace”，括号里那串，带 `+` 表示打包时还有没提交的改动。

## 再往下看

- [docs/PRODUCT.md](docs/PRODUCT.md)：为什么做成这样，附原话；哪些方案否定过。
- [GLOSSARY.md](GLOSSARY.md)：项目、任务、空间这些词各指什么。
- [docs/design-system.md](docs/design-system.md)：界面怎么设计，代码里从哪改。
- [docs/adr](docs/adr)：几个不容易回头的决定和原因。

`src/` 是以前的网页版，不打包，只用来核对 Go 搬得对不对，见 [adr/0014](docs/adr/0014-go-draws-everything.md)。
