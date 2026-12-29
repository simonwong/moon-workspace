# 接口

**状态：大半还是设计稿。** 项目的六种状态已经写进应用；`list` 和 `get` 写好了，只给 MCP 用，2026-12-26 已装。`change` 还没有，Gemini 现在用的仍是 `internal/assistant/change.go` 里的旧写法。以后应用里的 Gemini 和 MCP 客户端共用这一套。

AI 只说改成什么样。后面接哪件、提议什么、能不能撤销，都由应用照 `internal/domain/apply.go` 的规则算。

## 三个工具

| 工具 | 做什么 |
| --- | --- |
| `list` | 列出来，能筛选 |
| `get` | 按编号看全文 |
| `change` | 改，一处或多处 |

```json change
{ "changes": [
  { "op": "add_project", "id": "new1", "name": "云朵相册", "kind": "app" },
  { "op": "add_task", "project_id": "new1", "title": "画三张首页草图" },
  { "op": "update_task", "id": "x5", "state": "done" },
  { "op": "update_project", "id": "x4", "area_id": "x3", "goal": null },
  { "op": "delete_task", "id": "x9" }
] }
```

- 没写的栏不动，`null` 是清空。
- 新建时可以自己起个 `id`，同一批里后面就用它指。真的编号在结果里给。
- 一批要么全做，要么全不做，一次撤销。

## 能做的操作

| 对象 | 新建 | 修改 | 删除 |
| --- | --- | --- | --- |
| 空间 | `add_space` | `update_space` | `delete_space` |
| 领域 | `add_area` | `update_area` | `delete_area` |
| 项目 | `add_project` | `update_project` | `delete_project` |
| 任务 | `add_task` | `update_task` | `delete_task` |
| 记忆 | `add_memory` | `update_memory` | `delete_memory` |
| 进展 | `add_note` | | |
| 状态说明 | | `update_state_note` | |
| 设置 | | `update_settings` | |

另外只有两个：`undo` 撤销上一步，`arrange_today` 重新排今天。一共 20 个。

除了新建、`update_settings`、`undo`、`arrange_today`，都要写 `id`。

## 每一栏

标“必填”的，是新建时必填。`space_id` 不写就是当前空间。

### 任务 task

| 栏 | 填什么 | 意思 |
| --- | --- | --- |
| `title` | 文字，必填 | 要做的事，最多 200 字 |
| `state` | 见下表 | 做到哪了。新建时不写，应用照规则决定现在做还是先放候选 |
| `project_id` | 项目编号 | 属于哪个项目。`null` 是独立任务 |
| `space_id` | 空间编号 | 在哪个空间。有项目的跟着项目走 |
| `done_when` | 文字 | 做到什么样算完成 |
| `due` | `{text, from, to}` | 日期。`text` 是用户原话，如“周五前”，`from` 和 `to` 是换算出的日子 |
| `then` | 文字 | 做完以后接着做哪件，做完时自动变成任务 |
| `priority` | `urgent` `high` `medium` `low` | 优先级。`null` 是跟着项目 |
| `first_from` | 日期 | 从哪天起先做这件，今天就写今天。`null` 是不再先做 |
| `owner` | `me` `ai` | 谁来做，只是记一笔 |
| `wait_for` | 文字 | 在等谁、等什么。只在 `waiting` 时写，这时必填 |
| `wait_until` | 日期 | 哪天回来问等到了没有。不写是 7 天后 |

| `state` | 意思 |
| --- | --- |
| `open` | 在做。等到了、重新开始，也写它 |
| `candidate` | 候选，以后再说 |
| `waiting` | 在等别人 |
| `done` | 做完了 |
| `dropped` | 放弃，留着记录。对提议写它就是跳过 |
| `proposed` | 应用提议的下一步，等你决定。只能看，不能写 |

### 项目 project

| 栏 | 填什么 | 意思 |
| --- | --- | --- |
| `name` | 文字，必填 | 名字，最多 24 字 |
| `kind` | `app` `site` `tool` `ongoing` `other`，必填 | 应用、网站、自用工具、一直做下去的、其他 |
| `state` | 见下表 | 项目现在怎样。新建时不写就是 `build`，`ongoing` 是 `iterate` |
| `space_id` | 空间编号 | 在哪个空间。换空间会带走全部任务 |
| `area_id` | 领域编号 | 归入哪个领域，要在同一个空间 |
| `goal` | 文字 | 目标 |
| `stop_when` | 文字 | 出现什么情况就停 |
| `priority` | 同任务 | 名下没定优先级的任务跟着它 |
| `memo` | 文字 | 说明，最多 5000 字 |
| `links` | `[{url, name}]` | 链接，最多 12 个。`name` 可以不写 |

| `state` | 意思 | 应用怎么做 |
| --- | --- | --- |
| `build` | 开发：第一版还没出来 | 催你往发布走，30 天没动静问一句 |
| `iterate` | 迭代：已经在用，还在加东西 | 手上空了就提议下一件 |
| `care` | 维护：差不多了，没什么新功能 | 不再提议，每月问一次 |
| `paused` | 暂停 | 什么都不提议，也不问 |
| `completed` | 完结 | 记录留着 |
| `dropped` | 终止 | 记录留着 |

哪个都能直接换到哪个。恢复、重新开始，就是写 `build`、`iterate` 或 `care`。

`kind` 不决定有哪些状态，只决定应用提议什么任务：

| `kind` | 提议的事 |
| --- | --- |
| `app` | 定下一版的范围、提交审核。提交后这条任务变成等待“商店审核”，过几天来问 |
| `site` | 部署上线、提交收录、挑一页改进、发外链。收录和改进的效果要等几周，也是等待的任务 |
| `tool` | 定下一版的范围、发布一个可用版本 |
| `ongoing` | 定下一件能做完的事 |
| `other` | 同上。`build` 在界面上叫“进行” |

审核、收录、看效果都不是项目的状态，是一条在等的任务：每发一版都要审一次，做成状态就得来回跳。

### 其他

| 对象 | 栏 | 填什么 | 意思 |
| --- | --- | --- | --- |
| 空间 space | `name` | 文字，必填 | 名字，最多 12 字，不能重名 |
| | `background` | 文字 | 背景，AI 每次都会先看，最多 1000 字 |
| | `position` | 数字 | 排第几，从 1 起 |
| | `move_to` | 空间编号 | 只在删除时写：里面的东西搬到哪个空间，等于合并。不写就一起删掉 |
| 领域 area | `name` | 文字，必填 | 名字，最多 12 字。删掉领域，项目还在 |
| | `space_id` | 空间编号 | 只在新建时写 |
| 记忆 memory | `text` | 文字，必填 | 长期记住的一句话，最多 200 字 |
| | `space_id` | 空间编号 | 只在新建时写 |
| 进展 note | `text` | 文字，必填 | 记一句进展，别的都不改 |
| | `about_id` | 编号，必填 | 记在哪个项目或任务上 |
| 状态说明 state_note | `text` | 文字 | 某类项目的某个状态是什么样子，最多 200 字。`null` 换回原来的。编号写 `app.build` 这样 |
| 设置 settings | `model` | 型号 | 用哪个 Gemini |
| | `sync` | `true` `false` | 开不开 iCloud 同步 |
| | `restore` | 备份编号 | 换回哪份备份，现在的会先留一份 |
| | `keep` | `mine` `theirs` | 两台 Mac 都改过时，留这台的还是另一台的 |
| | `forget` | Mac 的编号 | 它的文件读不出时，不再等它 |

密钥不能看，也不能改。`restore`、`keep`、`forget` 会换掉数据或同步的对象，所以先把话答完再做。

## 几条规则

- **写的状态和现在一样**，就是“还在做”，过几天再问。
- **放弃会留下记录，以后能重新开始；删除不留。** 两样都能撤销。
- **链接写整个列表**：想加就多写一个，想删就少写一个，留下的只写网址，名字不会丢。
- **说明、背景、链接没看过全文，或者你中途改过，就不让换**，AI 要先 `get`。应用自己记着它看到的是哪一版。

```json change
{ "changes": [ { "op": "update_project", "id": "x4",
  "links": [ { "url": "https://old.example.com" }, { "url": "https://new.example.com", "name": "官网" } ] } ] }
```

## 状态和撤销

和 React 一样：每次改动都从现在的状态算出一份新的，旧的不改，留着用来撤销。AI 先在副本上试，做不成就什么都没发生。

现在的 `apply` 就是这样写的，不用另做。设置和数据不在一起，撤销管不到。

## 什么时候先问你

- 改一件，直接改，能撤销。
- 改两件以上，先列清单。
- 会顺带丢东西的，只有一件也先列清单：删项目，删空间，结束还有任务的项目，去掉链接。
- 改设置，先列清单，因为撤销管不到。
- 外部来的，第一版一律先列清单。

一句话里改过一次以后，再改也先列清单。

## 返回

```json
{ "result": "done", "says": ["完成「提交小岛记账到商店审核」", "小岛记账：接下来等商店审核"], "ids": { "new1": "x20" } }
```

`result` 只有三种：`done` 改好了；`waiting` 清单在应用里等你点头，不要重发；`failed` 没有改，`why` 用一句话说明原因和现在能怎么写。

## 查

写在 `internal/assistant/look.go`，给 MCP 看的参数说明在 `internal/outside/server.go`，两处一起改。

`list` 列出来：

```json
{ "type": "task", "project_id": "x4", "state": ["open", "waiting"] }
```

| 参数 | 意思 |
| --- | --- |
| `type` | 必填：`space` `area` `project` `task` `memory` |
| `space_id` | 只看哪个空间里的。不写就是全部空间 |
| `area_id` | 只看哪个领域里的，用于 `project` 和 `task` |
| `project_id` | 只看哪个项目里的，用于 `task` |
| `state` | 只看哪些状态，用于 `project` 和 `task`。不写就只列没结束的 |
| `query` | 找名字里的字，记忆是找内容 |

写了用不上的参数、没有的状态，会说错在哪，不会当没看见。

```json
{ "total": 2, "items": [
  { "id": "x5", "title": "提交小岛记账到商店审核", "state": "open", "project_id": "x4", "space_id": "x1", "priority": "high" },
  { "id": "x6", "title": "改 logo", "state": "waiting", "project_id": "x4", "space_id": "x1", "wait_for": "小王改 logo", "wait_until": "2026-12-31" }
] }
```

最多 50 件。任务先列在做的，照应用排好的先后，再是别的没结束的，最后是结束了的；几个空间一个接一个。`total` 比列出来的多，就加条件再查。说明、背景这类长文不在里面。

`get` 看全文，一次最多 10 个：

```json
{ "ids": ["x4", "x99"] }
```

```json
{ "items": [
  { "type": "project", "id": "x4", "name": "小岛记账", "kind": "app", "state": "build", "space_id": "x1", "goal": "上架" },
  { "id": "x99", "why": "没有这个编号" }
] }
```

返回上面每一栏现在的值，没填的不写。空间的 `position` 不给，看 `list` 的先后。应用里的 Gemini 以后还能看 `settings`：能用的型号、有哪些备份和同步状态；MCP 看不到。

## MCP

外面的 AI（Claude Code、agy、Codex）启动应用自己的可执行文件，带一个参数 `mcp`。这样开的进程没有窗口，不碰数据库和钥匙串，只把问题经数据库旁边的 `mcp.sock` 转给开着的应用，由它回答。

- 现在只能看：只有 `list` 和 `get`。
- 能看所有空间，没有开关：不把配置加进那个 AI，它就连不上。
- 应用没开，就说没开。窗口收起来照样能答。
- 不开网络端口。socket 只有你自己的账户能连。
- 同时开着两个应用时，先开的那个答；它退出以后，另一个几秒内接上。
- 配置怎么写在 `internal/screen/settings.go`，设置里能直接复制。项目里的配置要先信任那个文件夹，Claude Code 还会再问一次。

以后能改了，也不能 `undo`；应用要认问题的编号，因为同一个问题可能送到两次（`door.go` 的 `pass`）。

## 分几步做

1. **做完了，2026-12-24 已装。** 先改应用的规则：项目只剩上面六种状态，等审核、等收录这些改成等待的任务。现有的项目换算一次，换之前先备份：
   - 改进、看效果、收集反馈、试用、等收录，都算迭代。
   - 等审核的，上架过算迭代，没上架过算开发；再补一条等“商店审核”的任务。
   - 原来在等回访的，留下回访的日子，变成等待的任务。
   - 暂停着的，就是暂停。
2. 用编造的数据和真 Gemini 试这份参数，看它选得准不准。不准先改这里。**试完了**：参数没有填错的，定稿的说明 64 句对 63 句。所有栏平铺成一套参数。
3. 应用里换上：`change`、`list`、`get`，加上删除任务和项目（界面也加）。
4. 改设置。
5. MCP，先只读，再能改。**只读的做完了，2026-12-26 已装。**

现在的检查留着：`internal/domain` 加了操作，这里没有对应的写法，测试就过不了。
