// Light / dark theme. Loaded in <head> so the theme is set before the first paint.
(() => {
  const STORAGE_KEY = "stashr-theme";
  const root = document.documentElement;

  function savedTheme() {
    try {
      const value = localStorage.getItem(STORAGE_KEY);
      return value === "light" || value === "dark" ? value : null;
    } catch {
      return null; // storage can be blocked by the browser
    }
  }

  function systemTheme() {
    return window.matchMedia("(prefers-color-scheme: light)").matches
      ? "light"
      : "dark";
  }

  let theme = savedTheme() || systemTheme();
  root.dataset.theme = theme;

  document.addEventListener("DOMContentLoaded", () => {
    const button = document.getElementById("themeToggle");
    if (!button) return;

    const describe = () => {
      const label = `Switch to ${theme === "dark" ? "light" : "dark"} mode`;
      button.setAttribute("aria-label", label);
      button.title = label;
    };
    describe();

    button.addEventListener("click", (event) => {
      // Leaves open popovers (notifications) as they are.
      event.stopPropagation();
      theme = theme === "dark" ? "light" : "dark";

      try {
        localStorage.setItem(STORAGE_KEY, theme);
      } catch {
        // the choice then lasts only until the page is closed
      }

      const apply = () => {
        root.dataset.theme = theme;
        describe();
      };

      // Cross-fades the whole page, gradients included, where supported.
      if (document.startViewTransition) document.startViewTransition(apply);
      else apply();
    });
  });
})();
