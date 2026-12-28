/** 几个主流的 AI 怎么接 MCP。2026-12-25 用它们自己的命令写过一遍配置，照着抄的 */
export type Client = "claude" | "agy" | "codex";
export interface Setup { id: Client; name: string; /** 全局的配置文件 */ user: string; /** 项目里的，从项目文件夹算起 */ project: string; code: (name: string, command: string) => string }

const json = (name: string, command: string) => `{
  "mcpServers": {
    "${name}": {
      "command": ${JSON.stringify(command)},
      "args": ["mcp"]
    }
  }
}`;

export const CLIENTS: Setup[] = [
  { id: "claude", name: "Claude Code", user: "~/.claude.json", project: ".mcp.json", code: json },
  { id: "agy", name: "agy", user: "~/.gemini/config/mcp_config.json", project: ".agents/mcp_config.json", code: json },
  // TOML 的双引号字符串和 JSON 的写法一样
  { id: "codex", name: "Codex", user: "~/.codex/config.toml", project: ".codex/config.toml", code: (name, command) => `[mcp_servers.${name}]\ncommand = ${JSON.stringify(command)}\nargs = ["mcp"]` },
];
