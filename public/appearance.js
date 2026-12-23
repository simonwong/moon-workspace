// 外观跟着系统走。换的时候整页一起变，不让文字比背景慢半拍。
// 单独一个文件，在页面画出来以前就跑完；内容安全策略不许页面里直接写脚本
(() => {
  const root = document.documentElement;
  const dark = matchMedia("(prefers-color-scheme: dark)");
  const apply = () => {
    root.dataset.still = "true";
    root.dataset.theme = dark.matches ? "dark" : "light";
    getComputedStyle(root).color;
    setTimeout(() => delete root.dataset.still, 50);
  };
  apply();
  dark.addEventListener("change", apply);
})();
