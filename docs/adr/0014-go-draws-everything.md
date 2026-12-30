# 界面用 Go 直接画，不用网页

网页窗口滚过头会把整页拉开，顶栏切掉一半，看着不像原生应用。这类问题只能碰到一个修一个，所以全部改用 Go 画。

- `internal/domain`：数据结构和规则。
- `internal/assistant`：对话、清单、压缩、排今天。
- `internal/gemini`：连 Gemini，从钥匙串取密钥。
- `internal/session`：读写、撤销、同步、人在哪页。
- `internal/screen`：全部页面，用 MyGo 的 `mygo/ui` 画。

## 规则靠录像核对

- `internal/domain/testdata/rules.jsonl.gz`：规则，8487 步。
- `internal/assistant/testdata/talks.jsonl.gz`：对话，335 步。

`TestRecorded` 每次照着重做一遍，差一个字就不过。有意改了规则，先看清不一样的地方都是想要的，再重录：

```sh
go test ./internal/domain ./internal/assistant -run Recorded -update
```

重录只改答案，不加新的步骤，所以新规则要另写测试。重录前没看清，错的也会被当成对的。

## 没有选的

- **只画首页，其余还是网页。** 要养两套控件和两套状态。
- **界面用 Go，规则留在 TypeScript。** 要为它留一个看不见的网页。

## 代价

- `mygo/ui` 还是测试版（beta.14），升级时可能要跟着改。
- 选字、输入法、读屏由它自己实现，出了问题要等它修，或者自己绕。
