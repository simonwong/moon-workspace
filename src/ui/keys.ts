/** 输入法正在选词，这时的回车和 Esc 归它。Safari 先报选完再发回车，只有 229 还认得出来 */
export const composing = (e: KeyboardEvent) => e.isComposing || e.keyCode === 229;
