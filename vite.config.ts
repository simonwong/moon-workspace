import { type Plugin, defineConfig } from "vite";
import react from "@vitejs/plugin-react";

/**
 * 内容安全策略，只加在打包的页面里（开发时 Vite 要往页面里写脚本）。
 * 项目名、AI 的回答都是外来的字：就算混进了代码也不许跑，页面也连不到别的网站。
 * ai: 是问 Gemini 的，由 Go 转发；mygo: 是和 Go 说话的。
 */
const policy: Plugin = {
  name: "content-security-policy",
  apply: "build",
  transformIndexHtml: () => [{
    tag: "meta",
    injectTo: "head-prepend",
    attrs: {
      "http-equiv": "Content-Security-Policy",
      content: "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self' ai: mygo:; base-uri 'none'; form-action 'none'",
    },
  }],
};

export default defineConfig({
  plugins: [react(), policy],
  server: {
    // The MyGo app loads this address during `mygo dev` (devUrl in mygo.config.ts).
    port: 5173,
    strictPort: true,
    watch: { ignored: ["**/.mygo/**", "**/build/**"] },
  },
});
