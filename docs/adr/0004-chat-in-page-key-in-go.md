# 对话在网页里跑，密钥只留在 Go

> 2026-12-29：对话已经改在 Go 里跑，见 [0014](0014-go-draws-everything.md)。最后一段说的把关照旧。

对话用 TanStack AI 接 Google AI Studio 的 Gemini。它是 TypeScript 库，要改的数据和规则也都在 `src/domain`，所以 `chat()` 直接在窗口的网页里跑，不为它另开一个 Node 服务。网页不能拿到密钥，请求因此发到 `ai://localhost`，由 Go（`internal/gemini`）从钥匙串取出密钥、加上后转给 Google，再把回答逐段传回来。Go 只放行生成回答这一种请求，也没有把密钥读回网页的接口。

没有选官方示例的服务端写法：那要随应用带一个 Node 进程，改动还得在两边来回传。代价是浏览器预览（`bun run dev:web`）里接不了 AI，换一家模型时 TypeScript 和 Go 各要改一处。

改动不靠模型自觉：工具执行前先在副本上照着做一遍，做不成就退回；一轮只许直接改一处，两处以上必须用户采纳，这两条都由代码拦。
