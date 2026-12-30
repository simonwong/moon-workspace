# 默认都是测试版，生产版要明说

同一份代码打出两个应用，生产版 `Moon Workspace` 和测试版 `Moon Workspace Test`。两个可以装在同一台 Mac 上同时开着。标识、数据文件夹和密钥各用各的，互相读不到。

区分靠编译标签 `moon_production`，只有 `bun run install:mac` 和 `bun run release` 会加。没加的都是测试版，包括开发窗口和直接 `mygo build` 出来的包。忘了加标签，最多多出一个测试版，不会写坏真数据。

没有用环境变量或设置项切换。它们在运行时能变，同一个包会有时碰真数据，有时不碰。

测试版不接真的 iCloud。把 `WORKBENCH_DB`、`WORKBENCH_ICLOUD` 指到生产数据，它会拒绝打开。生产版不认这两个变量，也不能用 `mygo dev` 打开。

两个版本第一次打开时都是同一套示例。代价是生产版的签名和钥匙串同步只能在生产版上试。
