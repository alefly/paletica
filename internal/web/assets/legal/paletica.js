(() => {
  "use strict";

  const sections = document.querySelectorAll("[data-content-language]");
  const buttons = document.querySelectorAll("[data-language]");
  const page = document.body.dataset.page;
  const metadata = {
    overview: {
      ru: { title: "Paletica — головоломка про смешивание цветов", description: "Paletica — расслабляющая головоломка про смешивание цветов от Logic and Magic. Смешивайте цвета, находите оттенки и наслаждайтесь спокойной игрой." },
      en: { title: "Paletica — a relaxing color-mixing puzzle", description: "Paletica is a relaxing color-mixing puzzle game by Logic and Magic. Combine colors, discover shades, and enjoy a moment of calm." }
    },
    support: {
      ru: { title: "Поддержка Paletica", description: "Поддержка игры Paletica: вопросы об игре, сообщения об ошибках и удаление данных." },
      en: { title: "Paletica Support", description: "Paletica game support: questions, bug reports and deleting your data." }
    },
    "privacy-policy": {
      ru: { title: "Политика конфиденциальности Paletica", description: "Политика конфиденциальности игры Paletica: хранение прогресса, реклама, удаление данных и контакты." },
      en: { title: "Paletica Privacy Policy", description: "Paletica game privacy policy: progress storage, advertising, data deletion and contact details." }
    }
  };

  function selectLanguage(language, persist) {
    const selected = language === "en" ? "en" : "ru";
    sections.forEach((section) => { section.hidden = section.dataset.contentLanguage !== selected; });
    buttons.forEach((button) => { button.setAttribute("aria-pressed", String(button.dataset.language === selected)); });
    document.documentElement.lang = selected;
    const meta = metadata[page][selected];
    document.title = meta.title;
    document.querySelector('meta[name="description"]').content = meta.description;
    document.querySelector('meta[property="og:title"]').content = meta.title;
    document.querySelector('meta[property="og:description"]').content = meta.description;
    // Preserve the matching contents anchor when switching policy languages.
    if (/-(ru|en)$/.test(location.hash)) {
      try { history.replaceState(null, "", location.hash.replace(/-(ru|en)$/, "-" + selected)); } catch (_) { /* History may be restricted. */ }
    }
    if (persist) {
      try { localStorage.setItem("paletica-language", selected); } catch (_) { /* Storage may be disabled. */ }
    }
  }

  let saved;
  try { saved = localStorage.getItem("paletica-language"); } catch (_) { /* Storage may be disabled. */ }
  const initial = saved === "ru" || saved === "en" ? saved : (navigator.language || "ru").toLowerCase().startsWith("ru") ? "ru" : "en";
  buttons.forEach((button) => button.addEventListener("click", () => selectLanguage(button.dataset.language, true)));
  selectLanguage(initial, false);
})();
