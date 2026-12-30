# 第三方内容

这个仓库里有几处是别人写的，各自按原来的许可证使用。Go 和 node 的依赖不在仓库里，见 go.mod 和 package.json。发布的应用里有一份 `THIRD_PARTY_LICENSES.txt`，连同 Go 依赖的许可证一起写着。

| 内容 | 来自 | 许可证 |
| --- | --- | --- |
| `internal/screen/icons/` | [Lucide](https://lucide.dev)，其中一部分源自 Feather | ISC，Feather 部分是 MIT |
| `internal/screen` 里黑洞的形状和转法，改写自 Accretion disk | [AsciiUI](https://asciiui.site) | MIT |
| `.agents/skills/` 里的 swarm、unslop | [cursor/plugins](https://github.com/cursor/plugins/tree/main/pstack) 的 pstack | MIT |
| `.agents/skills/mygo-skills`、`.claude/skills/mygo-skills` 和 `modules/cloudkey` 里生成的文件 | [MyGo](https://github.com/egoist/mygo) | MIT |
| `.agents/skills/` 里的其余几个 | [mattpocock/skills](https://github.com/mattpocock/skills) | MIT |

## Lucide

```text
ISC License

Copyright (c) 2026 Lucide Icons and Contributors

Permission to use, copy, modify, and/or distribute this software for any
purpose with or without fee is hereby granted, provided that the above
copyright notice and this permission notice appear in all copies.

THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES
WITH REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF
MERCHANTABILITY AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR
ANY SPECIAL, DIRECT, INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES
WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS, WHETHER IN AN
ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION, ARISING OUT OF
OR IN CONNECTION WITH THE USE OR PERFORMANCE OF THIS SOFTWARE.
```

## MIT

```text
Copyright (c) 2013-present Cole Bemis (Feather)
Copyright (c) 2026 Md Kasif Uddin (AsciiUI)
Copyright (c) 2026 Lauren Tan (pstack)
Copyright (c) 2026 MyGo contributors
Copyright (c) 2026 Matt Pocock

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```
