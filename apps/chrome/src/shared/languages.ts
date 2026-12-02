// The languages' own names (endonyms), which the settings' language picker shows in every language, as desktop Reel's settings.Languages names them (a unit test compares the two), and where each language's privacy policy is on Reel's website.

export const LANGUAGE_NAMES: Record<string, string> = {
  en: "English",
  "zh-Hans": "简体中文",
  "zh-Hant": "繁體中文",
  ja: "日本語",
  ko: "한국어",
  es: "Español",
  "pt-BR": "Português (Brasil)",
  fr: "Français",
  de: "Deutsch",
  ru: "Русский",
  it: "Italiano",
  tr: "Türkçe",
  id: "Bahasa Indonesia",
  vi: "Tiếng Việt",
  th: "ไทย",
  pl: "Polski",
};

export const SITE_URL = "https://reel.nsgo.dev";

// The website's path segment for a language tag: English is the root, Simplified Chinese is /zh/, and the rest are the tag in lower case (/zh-hant/, /pt-br/), as apps/website/src/i18n/langs.ts names them.
export function sitePath(tag: string): string {
  if (tag === "en") return "/";
  if (tag === "zh-Hans") return "/zh/";
  return `/${tag.toLowerCase()}/`;
}

// The privacy policy in a language, which the settings link to and the Chrome Web Store listing names.
export function privacyUrl(tag: string): string {
  return `${SITE_URL}${sitePath(tag)}privacy/`;
}
