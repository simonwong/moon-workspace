import { createModel, extendAdapter } from "@tanstack/ai";
import { createGeminiChat } from "@tanstack/ai-gemini";

/** 用哪个模型，只在这里改。换一家也只改这个文件和 Go 那边的 internal/gemini */
export const MODEL = "gemini-helium";

// 适配器的名单还没收录这个型号
const gemini = extendAdapter(createGeminiChat, [createModel(MODEL, ["text"])] as const);

/** 请求交给 Go 转发（main.go 的 ai 协议）。真正的密钥在钥匙串里，由 Go 加上，这里放的只是占位 */
export const adapter = (baseURL = "ai://localhost") => gemini(MODEL, "kept-in-keychain", { baseURL });
