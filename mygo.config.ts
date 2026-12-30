import { defineConfig } from "mygo-cli";
import pkg from "./package.json" with { type: "json" };

// 带上描述文件，密钥才能经 iCloud 钥匙串同步。scripts/install.sh 打包时设；没有它就只存本机。
const profile = process.env.MOON_PROFILE;

// 生产版和测试版是两个应用：名字、标识、图标都不同，系统才会把密钥和窗口也分开。
// 只看编译标签这一处，和 internal/edition 用的是同一个。
const production = /-tags=\S*\bmoon_production\b/.test(process.env.GOFLAGS ?? "");

// 要发布到 GitHub 的那一份，由 scripts/release.sh 打包：换成 Developer ID 签名，做公证，更新也签上名。
const release = production && process.env.MOON_RELEASE === "1";

// 界面是 Go 画的（internal/screen），所以没有网页要打包
export default defineConfig(({ command }) => ({
  name: production || command !== "build" ? "Moon Workspace" : "Moon Workspace Test",
  identifier: production || command !== "build" ? "app.moonunder.workspace" : "app.moonunder.workspace.test",
  icon: production ? "resources/icon.png" : "resources/icon-dev.png",
  version: pkg.version,
  out: release ? "build/release" : production ? "build/production" : "build/test",
  // 生产版从 GitHub 更新自己，只认用这把钥匙签过的，见 docs/release.md
  ...(production
    ? {
        updates: {
          github: "simonwong/moon-workspace",
          publicKey: "XAFREuONObSlMbo/LH2wSU8LxS3uO5jjZHofmCrLVMA=",
          ...(release ? { privateKey: "~/Library/Application Support/mygo/update-keys/mygo-update.key" } : {}),
        },
      }
    : {}),
  // 许可证要跟着发出去的应用走，由 scripts/licenses.sh 写
  ...(release ? { resources: ["build/THIRD_PARTY_LICENSES.txt"] } : {}),
  macos: {
    ...(release ? { signCommand: "scripts/notarize.sh %1" } : {}),
    ...(production && profile ? { provisioningProfile: profile, entitlements: "build/keychain.entitlements" } : {}),
    infoPlist: {
      // 应用只有中文：系统加进菜单的“听写”“表情”这些也跟着用中文
      CFBundleDevelopmentRegion: "zh-Hans",
      CFBundleLocalizations: ["zh-Hans"],
      // 第一次读写 iCloud 云盘时，系统弹窗里写的用途
      NSFileProviderDomainUsageDescription: "把工作台的数据同步到你的 iCloud 云盘。",
    },
  },
}));
