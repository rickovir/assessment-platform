// Resolves the visitor's theme before first paint and stores it on <html data-theme>.
// Stored choice ("light" | "dark") wins; otherwise the system preference. See globals.css.
export const THEME_STORAGE_KEY = "theme";

export const themeScript = `(function(){try{var s=localStorage.getItem("${THEME_STORAGE_KEY}");var d=s==="dark"||(s!=="light"&&window.matchMedia("(prefers-color-scheme: dark)").matches);document.documentElement.dataset.theme=d?"dark":"light";}catch(e){document.documentElement.dataset.theme="light";}})();`;
