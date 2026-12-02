// Builds Reel for Chrome's messages, run before every typecheck and build (bun run i18n):
//
//   src/i18n/<tag>.json                  every message the extension's pages use, for intl-messageformat
//   src/i18n/index.ts                    the languages, a loader for each, and the MessageKey type
//   public/_locales/<code>/messages.json the manifest's words (__MSG_*__), for Chrome and the Chrome Web Store
//
// The languages are the files in locales/ (en.yaml and its translations). Each takes the keys listed in shared-keys.txt from the desktop app's catalog in apps/reel/locales, so the two never drift apart, and the extension's own keys from locales/. A missing key, a key a translation adds, a placeholder that differs from English or a message that is not valid ICU fails the build.
import { mkdir, readdir, readFile, rm, writeFile } from "node:fs/promises";
import { join } from "node:path";
import IntlMessageFormat from "intl-messageformat";

const CHROME = join(import.meta.dir, "..");

export type Dirs = {
  // apps/reel/locales: the desktop app's catalog.
  reel: string;
  // apps/chrome/locales: the extension's own words.
  locales: string;
  // apps/chrome/shared-keys.txt.
  sharedKeys: string;
};

export const DIRS: Dirs = {
  reel: join(CHROME, "../reel/locales"),
  locales: join(CHROME, "locales"),
  sharedKeys: join(CHROME, "shared-keys.txt"),
};

// The messages the manifest names as __MSG_<key>__, copied into public/_locales. Chrome substitutes them as plain text, so they may hold no ICU placeholders.
export const MANIFEST_KEYS = ["appName", "extName", "extDescription", "cmdToggleRecording"] as const;

export type Built = {
  // Every language's messages by tag (en, zh-Hans, ...), English first.
  messages: Map<string, Record<string, string>>;
  // The English descriptions, for public/_locales.
  descriptions: Record<string, string>;
  errors: string[];
};

type Source = Record<string, { message: string; description: string }>;
type Translation = Record<string, string>;

// Chrome's _locales directory for a language tag: Chrome spells region and script with an underscore and has no script codes, so Simplified Chinese is zh_CN and Traditional zh_TW.
export function chromeLocale(tag: string): string {
  if (tag === "zh-Hans") return "zh_CN";
  if (tag === "zh-Hant") return "zh_TW";
  return tag.replace("-", "_");
}

type Element = ReturnType<IntlMessageFormat["getAst"]>[number];

// The names of a message's arguments ({name}, plurals, selects, tags), sorted; throws when the message is not valid ICU.
export function placeholders(message: string, tag: string): string[] {
  const names = new Set<string>();
  const walk = (els: Element[]) => {
    for (const el of els) {
      // 0 is literal text and 7 a plural's #; every other element names an argument.
      if (el.type !== 0 && el.type !== 7) names.add(el.value as string);
      if ("options" in el) for (const option of Object.values(el.options) as { value: Element[] }[]) walk(option.value);
      if ("children" in el) walk(el.children as Element[]);
    }
  };
  walk(new IntlMessageFormat(message, tag).getAst());
  return [...names].sort();
}

async function yaml<T>(file: string): Promise<T | undefined> {
  const text = await readFile(file, "utf8").catch(() => undefined);
  return text === undefined ? undefined : ((Bun.YAML.parse(text) ?? {}) as T);
}

export async function build(dirs: Dirs = DIRS): Promise<Built> {
  const errors: string[] = [];
  const shared = (await readFile(dirs.sharedKeys, "utf8"))
    .split("\n")
    .map((l) => l.trim())
    .filter((l) => l !== "" && !l.startsWith("#"));
  const reelEn = (await yaml<Source>(join(dirs.reel, "en.yaml"))) ?? {};
  const own = (await yaml<Source>(join(dirs.locales, "en.yaml"))) ?? {};
  if (Object.keys(own).length === 0) errors.push(`${dirs.locales}/en.yaml is missing or empty`);

  const descriptions: Record<string, string> = {};
  const english: Record<string, string> = {};
  for (const key of shared) {
    const entry = reelEn[key];
    if (!entry) errors.push(`shared-keys.txt: ${key} is not in apps/reel/locales/en.yaml`);
    else {
      english[key] = entry.message;
      descriptions[key] = entry.description;
    }
  }
  for (const [key, entry] of Object.entries(own)) {
    if (key in reelEn) errors.push(`locales/en.yaml: ${key} is also in apps/reel/locales/en.yaml; list it in shared-keys.txt instead`);
    if (typeof entry?.message !== "string" || typeof entry.description !== "string" || entry.description.trim() === "") errors.push(`locales/en.yaml: ${key} needs a message and a description`);
    else {
      english[key] = entry.message;
      descriptions[key] = entry.description;
    }
  }
  for (const key of MANIFEST_KEYS) if (!(key in english)) errors.push(`${key}, which the manifest uses, is in neither shared-keys.txt nor locales/en.yaml`);

  const reelTags = new Set((await readdir(dirs.reel)).filter((f) => f.endsWith(".yaml")).map((f) => f.slice(0, -5)));
  const tags = (await readdir(dirs.locales))
    .filter((f) => f.endsWith(".yaml"))
    .map((f) => f.slice(0, -5))
    .sort((a, b) => (a === "en" ? -1 : b === "en" ? 1 : a.localeCompare(b)));

  const messages = new Map<string, Record<string, string>>();
  for (const tag of tags) {
    if (!reelTags.has(tag)) {
      errors.push(`locales/${tag}.yaml: ${tag} is not one of the desktop app's languages (apps/reel/locales)`);
      continue;
    }
    let out: Record<string, string>;
    if (tag === "en") out = english;
    else {
      out = {};
      const reelT = (await yaml<Translation>(join(dirs.reel, `${tag}.yaml`))) ?? {};
      const ownT = (await yaml<Translation>(join(dirs.locales, `${tag}.yaml`))) ?? {};
      for (const key of shared) {
        const v = reelT[key];
        if (typeof v === "string") out[key] = v;
        else errors.push(`apps/reel/locales/${tag}.yaml: missing ${key}, which shared-keys.txt lists`);
      }
      for (const key of Object.keys(own)) {
        const v = ownT[key];
        if (typeof v === "string") out[key] = v;
        else errors.push(`locales/${tag}.yaml: missing ${key}`);
      }
      for (const key of Object.keys(ownT)) if (!(key in own)) errors.push(`locales/${tag}.yaml: ${key} is not in locales/en.yaml`);
    }
    for (const [key, message] of Object.entries(out)) {
      let got: string[];
      try {
        got = placeholders(message, tag);
      } catch (e) {
        errors.push(`${tag}: ${key} is not valid ICU MessageFormat (${(e as Error).message}): ${message}`);
        continue;
      }
      const want = placeholders(english[key] ?? "", "en");
      if (got.join() !== want.join()) errors.push(`${tag}: ${key} has placeholders {${got.join("}, {")}} where English has {${want.join("}, {")}}`);
      if ((MANIFEST_KEYS as readonly string[]).includes(key) && (got.length > 0 || message.includes("$"))) errors.push(`${tag}: ${key} is used by the manifest, so it must be plain text without placeholders or "$"`);
    }
    messages.set(tag, out);
  }
  if (!messages.has("en")) errors.push("locales/en.yaml is required");
  return { messages, descriptions, errors };
}

// Writes the outputs of a build without errors under `root` (apps/chrome).
export async function write(built: Built, root = CHROME): Promise<void> {
  const i18n = join(root, "src/i18n");
  const locales = join(root, "public/_locales");
  await rm(i18n, { recursive: true, force: true });
  await rm(locales, { recursive: true, force: true });
  await mkdir(i18n, { recursive: true });
  const tags = [...built.messages.keys()];
  for (const [tag, messages] of built.messages) {
    await writeFile(join(i18n, `${tag}.json`), JSON.stringify(messages, null, 2) + "\n");
    const dir = join(locales, chromeLocale(tag));
    await mkdir(dir, { recursive: true });
    const chrome = Object.fromEntries(MANIFEST_KEYS.map((k) => [k, { message: messages[k], description: built.descriptions[k] }]));
    await writeFile(join(dir, "messages.json"), JSON.stringify(chrome, null, 2) + "\n");
  }
  const keys = Object.keys(built.messages.get("en") ?? {});
  const index = [
    "// Generated by tools/i18n.ts from locales/ and apps/reel/locales/; do not edit.",
    "",
    `export const LANGS = ${JSON.stringify(tags)} as const;`,
    "",
    "export type Lang = (typeof LANGS)[number];",
    "",
    `export type MessageKey = ${keys.map((k) => JSON.stringify(k)).join(" | ")};`,
    "",
    "export type Messages = Record<MessageKey, string>;",
    "",
    "export const LOADERS: Record<Lang, () => Promise<Messages>> = {",
    ...tags.map((t) => `  ${JSON.stringify(t)}: () => import("./${t}.json").then((m) => m.default as Messages),`),
    "};",
    "",
  ].join("\n");
  await writeFile(join(i18n, "index.ts"), index);
}

if (import.meta.main) {
  const built = await build();
  if (built.errors.length > 0) {
    for (const e of built.errors) console.error(`i18n: ${e}`);
    process.exit(1);
  }
  await write(built);
  console.log(`i18n: ${[...built.messages.keys()].join(", ")} (${Object.keys(built.messages.get("en") ?? {}).length} messages)`);
}
