import { defineConfig } from "mygo-cli";

// 带上描述文件，密钥才能经 iCloud 钥匙串同步。scripts/install.sh 打包时设；没有它就只存本机。
const profile = process.env.MOON_PROFILE;

// 生产版和测试版是两个应用：名字、标识、图标都不同，系统才会把密钥、窗口和网页存储也分开。
// 只看编译标签这一处，和 internal/edition 用的是同一个。
const production = /-tags=\S*\bmoon_production\b/.test(process.env.GOFLAGS ?? "");

export default defineConfig(({ command }) => ({
  name: production || command !== "build" ? "Moon Workspace" : "Moon Workspace Test",
  identifier: production || command !== "build" ? "app.moonunder.workspace" : "app.moonunder.workspace.test",
  icon: production ? "resources/icon.png" : "resources/icon-dev.png",
  version: "0.1.0",
  // `mygo dev` runs devCommand and loads devUrl; `mygo build` runs
  // buildCommand and embeds frontendDist into the app.
  devUrl: "http://localhost:5173",
  devCommand: "bun run dev:web",
  buildCommand: "bun run build:web",
  frontendDist: "dist",
  bindings: "src/mygo.ts",
  out: production ? "build/production" : "build/test",
  macos: {
    ...(production && profile ? { provisioningProfile: profile, entitlements: "signing/keychain.entitlements" } : {}),
    infoPlist: {
      // 应用只有中文：系统加进菜单的“听写”“表情”这些也跟着用中文
      CFBundleDevelopmentRegion: "zh-Hans",
      CFBundleLocalizations: ["zh-Hans"],
      // 第一次读写 iCloud 云盘时，系统弹窗里写的用途
      NSFileProviderDomainUsageDescription: "把工作台的数据同步到你的 iCloud 云盘。",
    },
  },
}));
