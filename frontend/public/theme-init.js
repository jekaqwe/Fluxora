(() => {
  try {
    const savedTheme = localStorage.getItem("fluxora_theme") || "auto";
    const resolvedTheme =
      savedTheme === "auto"
        ? window.matchMedia("(prefers-color-scheme: dark)").matches
          ? "dark"
          : "light"
        : savedTheme;
    document.documentElement.dataset.theme = resolvedTheme;
  } catch {
    document.documentElement.dataset.theme = "dark";
  }
})();
