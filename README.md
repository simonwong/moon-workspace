<div align="center">

<img src="resources/icon.png" width="128" alt="Moon Workspace 的图标">

# Moon Workspace

**手上事情很多时，告诉你现在先做哪件。**

一个人用的 Mac 工作台。你说一句话，它记下来，排好先后，到时候回来问你结果。

[下载](https://github.com/simonwong/moon-workspace/releases/latest) · [它做什么](#它做什么) · [开始用](#开始用) · [数据和隐私](#数据和隐私) · [文档](#文档)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/home-dark.webp">
  <img src="docs/images/home-light.webp" width="100%" alt="首页：下午好，Moon。建议先加上流星雨提醒，后面列着有时间还可以做的四件事">
</picture>

</div>

首页没有清单，只有几句话。先说建议做哪件和理由，再说有时间还可以做什么，最后是等你回答的问题。

## 它做什么

### 排好今天的先后

接上 Gemini 以后，每天第一次打开首页时排一次，每件写一句理由。手上多了事，它会再排。不同意就点“先做这件”，你定的排在前面。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/plan-dark.webp">
  <img src="docs/images/plan-light.webp" width="100%" alt="今天的安排：五件事，每件下面写着为什么">
</picture>

### 说一句话就记下

“笔记校对完了。周日再去郊外试用一晚，打气不急。”一句话里有三件事，它列出三处改动，你点“采纳”才改。只改一处的直接改好，随时能撤销。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/chat-dark.webp">
  <img src="docs/images/chat-light.webp" width="100%" alt="对话：一句话变成三处改动，等着点采纳">
</picture>

### 看清一个项目走到哪了

做完的、现在做的、在等别人的、接下来的，从左到右排成一条线。等别人的那件写着在等谁、哪天回访，到了那天首页会问你有没有结果。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/project-dark.webp">
  <img src="docs/images/project-light.webp" width="100%" alt="项目页：观星手册，四栏分别是做完了、现在、在等、接下来">
</picture>

### 番茄钟

专心 25 分钟，海水从窗口底下慢慢涨上来，水位就是走了几成。到点退潮，升起一枚小月亮。今天做完几个，背景里就有几枚。

<img src="docs/images/pomo.webp" width="100%" alt="一个番茄钟从头到尾：海水涨到顶，退潮，第三枚月亮亮起来">

### 还有这些

- **空间。** 工作和个人分开，各排各的先后，对话也不混在一起。
- **全部任务。** 点右上角的月亮就到，按进行中、在等、候选分组。月亮越圆，今天要顾的事越多。
- **MCP。** Claude Code、Codex 这类 AI 可以查看和修改你的项目、任务和记忆。改了什么会写在对话里，能撤销。设置里有现成的配置，复制就能用。
- **iCloud 同步。** 几台 Mac 用同一份数据。两台都改过时会问你留哪一份，另一份存进备份。
- **不接 AI 也能用。** 常见的说法由本机规则听懂，先后也由规则排。

## 开始用

要有 macOS 13 或更新的版本，Apple 芯片和 Intel 芯片都行。

1. 在[最新版本](https://github.com/simonwong/moon-workspace/releases/latest)那页下载 `.dmg`，打开后把 Moon Workspace 拖进“应用程序”。
2. 第一次打开，里面是编好的示例，和上面图里的一样，可以随便改。
3. 打开“设置”，粘贴 [Gemini API 密钥](https://aistudio.google.com/apikey)。不接也能用。
4. 在“设置”里填上怎么称呼你。空着就用这台 Mac 的账户名。
5. 按 <kbd>⌘</kbd> <kbd>N</kbd>，说说你手上有什么事。

有新版本时，它会开一个窗口写着改了什么，点“安装更新”就行。想马上看有没有新的，点菜单里的“检查更新…”。

| 快捷键 | 做什么 |
| --- | --- |
| <kbd>⌘</kbd> <kbd>N</kbd> | 对话 |
| <kbd>⌘</kbd> <kbd>F</kbd> 或 <kbd>⌘</kbd> <kbd>K</kbd> | 搜索 |
| <kbd>⌘</kbd> <kbd>Z</kbd> | 撤销上一处改动 |
| <kbd>⌘</kbd> <kbd>,</kbd> | 设置 |

## 数据和隐私

- 数据在本机的 SQLite 文件里。没有账号，没有服务器。
- 接了 Gemini 以后，对话和排今天的安排时，当前空间的项目、任务和说过的话会发给 Google。免费额度下，Google 会用这些内容改进产品。
- 接了 MCP 以后，那个 AI 看到的内容会发给它背后的公司。
- 你的称呼只存在这台 Mac，不发给 AI，也不同步。
- 每天自动备份一份，留 30 份，在设置里恢复。
- 每天去 GitHub 查一次有没有新版本，不带任何你的内容。在设置里能关。

## 开发

全用 Go 写，界面用 [MyGo](https://mygo.run) 的 `mygo/ui` 画，没有网页。要有 [Go](https://go.dev/dl/) 1.27 和 [Bun](https://bun.sh)，先跑一次 `bun install`。

| 要做什么 | 命令 |
| --- | --- |
| 边改边看，数据和装好的应用分开 | `bun run dev` |
| 自己打包测试版，装进“应用程序”，数据和生产版分开 | `bun run install:test` |
| 自己打包生产版，装进“应用程序” | `bun run install:mac` |
| 发布新版本，见[怎么发布](docs/release.md) | `bun run release` |
| 全部检查，在后台跑，不弹窗 | `bun run check` |
| 重画这页的图，用编的数据 | `scripts/pictures.sh` |

装新版之前，先退出正开着的那个应用。

## 出了问题

- **日志**在 `~/Library/Logs/Moon Workspace`，也可以从“帮助”菜单点“显示日志”。
- **数据**在 `~/Library/Application Support/Moon Workspace`，备份在里面的 `backups`。数据文件坏了，打开应用时会直接给出恢复的按钮。
- **装的是哪次提交**，看“关于 Moon Workspace”括号里那串。带 `+` 表示打包时还有没提交的改动。

## 文档

- [产品理念](docs/PRODUCT.md)，为什么做成这样，附原话，还有否定过的方案。
- [词汇表](GLOSSARY.md)，项目、任务、空间这些词各指什么。
- [项目和任务的规则](docs/two-layer.md)。
- [界面怎么设计](docs/design-system.md)，代码里从哪改。
- [给 AI 用的接口](docs/api.md)，外面的 AI 怎么看、怎么改工作台里的内容。
- [怎么发布新版本](docs/release.md)，签名、公证和更新是怎么做的。
- [技术决定](docs/adr)，不容易回头的那些，和当时的原因。

## 许可证

[MIT](LICENSE)。用到的别人的图标和代码见 [THIRD_PARTY.md](THIRD_PARTY.md)。
