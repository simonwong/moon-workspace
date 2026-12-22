import { defineConfig } from "mygo-cli";

// 带上描述文件，密钥才能经 iCloud 钥匙串同步。scripts/install.sh 打包时设；没有它就只存本机。
const profile = process.env.MOON_PROFILE;

export default defineConfig({
  name: "Moon Workspace",
  identifier: "app.moonunder.workspace",
  version: "0.1.0",
  // `mygo dev` runs devCommand and loads devUrl; `mygo build` runs
  // buildCommand and embeds frontendDist into the app.
  devUrl: "http://localhost:5173",
  devCommand: "bun run dev:web",
  buildCommand: "bun run build:web",
  frontendDist: "dist",
  bindings: "src/mygo.ts",
  out: "build",
  macos: {
    ...(profile ? { provisioningProfile: profile, entitlements: "signing/keychain.entitlements" } : {}),
    // 第一次读写 iCloud 云盘时，系统弹窗里写的用途
    infoPlist: { NSFileProviderDomainUsageDescription: "把工作台的数据同步到你的 iCloud 云盘。" },
  },
});
