import { afterEach, expect, test } from "bun:test";
import { mkdtemp, mkdir, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { build, chromeLocale, DIRS, MANIFEST_KEYS, placeholders, write, type Dirs } from "../../tools/i18n";
import { matchLang, translator } from "../../src/shared/i18n";
import type { Messages } from "../../src/i18n";

// ---- The repository's catalogs ----

test("the extension's messages build without errors, English first", async () => {
  const built = await build();
  expect(built.errors).toEqual([]);
  expect([...built.messages.keys()][0]).toBe("en");
});

test("shared keys come from the desktop app's catalog, as it words them", async () => {
  const built = await build();
  const reelEn = Bun.YAML.parse(await readFile(join(DIRS.reel, "en.yaml"), "utf8")) as Record<string, { message: string }>;
  const shared = (await readFile(DIRS.sharedKeys, "utf8")).split("\n").filter((l) => l.trim() !== "" && !l.startsWith("#"));
  expect(shared.length).toBeGreaterThan(0);
  for (const key of shared) expect(built.messages.get("en")?.[key]).toBe(reelEn[key]!.message);
});

test("every language of the desktop app has the shared keys, with English's placeholders", async () => {
  const shared = (await readFile(DIRS.sharedKeys, "utf8")).split("\n").filter((l) => l.trim() !== "" && !l.startsWith("#"));
  const reelEn = Bun.YAML.parse(await readFile(join(DIRS.reel, "en.yaml"), "utf8")) as Record<string, { message: string }>;
  const tags = [...new Bun.Glob("*.yaml").scanSync(DIRS.reel)].map((f) => f.slice(0, -5));
  expect(tags.length).toBe(16);
  for (const tag of tags.filter((t) => t !== "en")) {
    const t = Bun.YAML.parse(await readFile(join(DIRS.reel, `${tag}.yaml`), "utf8")) as Record<string, string>;
    for (const key of shared) expect({ tag, key, args: placeholders(t[key] ?? "<missing>", tag) }).toEqual({ tag, key, args: placeholders(reelEn[key]!.message, "en") });
  }
});

test("the extension ships every language of the desktop app", async () => {
  const built = await build();
  const desktop = [...new Bun.Glob("*.yaml").scanSync(DIRS.reel)].map((f) => f.slice(0, -5)).sort();
  expect([...built.messages.keys()].sort()).toEqual(desktop);
  expect(desktop).toHaveLength(16);
});

test("the store name and description fit the Chrome Web Store in every language", async () => {
  // The manifest allows 75 characters for the name and 132 for the description; the store shows about 45 of the name in its tiles.
  for (const [tag, m] of (await build()).messages) {
    expect({ tag, name: m.extName!.length <= 45 }).toEqual({ tag, name: true });
    expect({ tag, description: m.extDescription!.length <= 132 }).toEqual({ tag, description: true });
    expect({ tag, brand: m.extName!.startsWith("Reel") }).toEqual({ tag, brand: true });
  }
});

test("the manifest's messages are plain text", async () => {
  const en = (await build()).messages.get("en")!;
  for (const key of MANIFEST_KEYS) {
    expect(en[key]).toBeString();
    expect(placeholders(en[key]!, "en")).toEqual([]);
  }
});

test("Chrome's locale directories", () => {
  expect(chromeLocale("en")).toBe("en");
  expect(chromeLocale("zh-Hans")).toBe("zh_CN");
  expect(chromeLocale("zh-Hant")).toBe("zh_TW");
  expect(chromeLocale("pt-BR")).toBe("pt_BR");
  expect(chromeLocale("ja")).toBe("ja");
});

test("placeholders finds arguments inside plurals, selects and tags", () => {
  expect(placeholders("{count, plural, one {# file in {folder}} other {# files}} <b>{name}</b>", "en")).toEqual(["b", "count", "folder", "name"]);
  expect(() => placeholders("{broken", "en")).toThrow();
});

// ---- Failures, on catalogs of their own ----

let dir: string;

afterEach(async () => {
  if (dir) await rm(dir, { recursive: true, force: true });
});

// A desktop catalog in en and fr, the extension's own en.yaml, optional translations and shared keys.
async function fixture(files: { ownEn?: string; ownFr?: string; reelFr?: string; shared?: string }): Promise<Dirs> {
  dir = await mkdtemp(join(tmpdir(), "reel-i18n-"));
  const d: Dirs = { reel: join(dir, "reel"), locales: join(dir, "locales"), sharedKeys: join(dir, "shared-keys.txt") };
  await mkdir(d.reel);
  await mkdir(d.locales);
  await writeFile(
    join(d.reel, "en.yaml"),
    "appName:\n  message: Reel\n  description: The name.\nsaved:\n  message: Saved to {folder}\n  description: A toast.\n",
  );
  await writeFile(join(d.reel, "fr.yaml"), files.reelFr ?? 'appName: "Reel"\nsaved: "Enregistré dans {folder}"\n');
  await writeFile(d.sharedKeys, files.shared ?? "# comment\nappName\nsaved\n");
  await writeFile(
    join(d.locales, "en.yaml"),
    files.ownEn ??
      "extName:\n  message: Reel - Recorder\n  description: d\nextDescription:\n  message: Record.\n  description: d\ncmdToggleRecording:\n  message: Toggle\n  description: d\nhello:\n  message: Hello {name}\n  description: d\n",
  );
  if (files.ownFr !== undefined) await writeFile(join(d.locales, "fr.yaml"), files.ownFr);
  return d;
}

const FR_OK = 'extName: "Reel - Enregistreur"\nextDescription: "Enregistrer."\ncmdToggleRecording: "Basculer"\nhello: "Bonjour {name}"\n';

test("a complete catalog builds, and writes the runtime and Chrome messages", async () => {
  const built = await build(await fixture({ ownFr: FR_OK }));
  expect(built.errors).toEqual([]);
  expect(built.messages.get("fr")).toEqual({ appName: "Reel", saved: "Enregistré dans {folder}", extName: "Reel - Enregistreur", extDescription: "Enregistrer.", cmdToggleRecording: "Basculer", hello: "Bonjour {name}" });
  await write(built, dir);
  const fr = JSON.parse(await readFile(join(dir, "public/_locales/fr/messages.json"), "utf8"));
  expect(Object.keys(fr).sort()).toEqual([...MANIFEST_KEYS].sort());
  expect(fr.appName).toEqual({ message: "Reel", description: "The name." });
  const index = await readFile(join(dir, "src/i18n/index.ts"), "utf8");
  expect(index).toContain('export const LANGS = ["en","fr"] as const;');
  expect(index).toContain('"hello"');
});

test("a shared key missing from the desktop catalog fails", async () => {
  const built = await build(await fixture({ shared: "appName\nnope\n" }));
  expect(built.errors).toContainEqual(expect.stringContaining("nope is not in apps/reel/locales/en.yaml"));
});

test("a shared key missing from a desktop translation fails", async () => {
  const built = await build(await fixture({ ownFr: FR_OK, reelFr: 'appName: "Reel"\n' }));
  expect(built.errors).toContainEqual(expect.stringContaining("apps/reel/locales/fr.yaml: missing saved"));
});

test("a missing or extra key in a translation fails", async () => {
  const built = await build(await fixture({ ownFr: 'extName: "R"\nextDescription: "E."\ncmdToggleRecording: "B"\nextra: "x"\n' }));
  expect(built.errors).toContainEqual(expect.stringContaining("locales/fr.yaml: missing hello"));
  expect(built.errors).toContainEqual(expect.stringContaining("extra is not in locales/en.yaml"));
});

test("a placeholder that differs from English fails", async () => {
  const built = await build(await fixture({ ownFr: FR_OK.replace("{name}", "{nom}") }));
  expect(built.errors).toContainEqual(expect.stringContaining("fr: hello has placeholders {nom} where English has {name}"));
});

test("a message that is not valid ICU fails", async () => {
  const built = await build(await fixture({ ownFr: FR_OK.replace("{name}", "{name") }));
  expect(built.errors).toContainEqual(expect.stringContaining("fr: hello is not valid ICU MessageFormat"));
});

test("a manifest message with a placeholder fails", async () => {
  const built = await build(await fixture({ ownEn: "extName:\n  message: R\n  description: d\nextDescription:\n  message: Record {what}.\n  description: d\ncmdToggleRecording:\n  message: Toggle\n  description: d\n" }));
  expect(built.errors).toContainEqual(expect.stringContaining("en: extDescription is used by the manifest"));
});

test("an own key without a description, or one the desktop catalog has, fails", async () => {
  const built = await build(await fixture({ ownEn: "extName:\n  message: R\n  description: d\nextDescription:\n  message: R.\ncmdToggleRecording:\n  message: T\n  description: d\nsaved:\n  message: S\n  description: d\n" }));
  expect(built.errors).toContainEqual(expect.stringContaining("extDescription needs a message and a description"));
  expect(built.errors).toContainEqual(expect.stringContaining("saved is also in apps/reel/locales/en.yaml"));
});

test("a language the desktop app does not have fails", async () => {
  const d = await fixture({});
  await writeFile(join(d.locales, "xx.yaml"), "");
  expect((await build(d)).errors).toContainEqual(expect.stringContaining("xx is not one of the desktop app's languages"));
});

// ---- Runtime ----

test("matchLang picks a supported language for the browser's", () => {
  const langs = ["en", "zh-Hans", "zh-Hant", "pt-BR", "ja", "fr"];
  expect(matchLang("ja", langs)).toBe("ja");
  expect(matchLang("fr-CA", langs)).toBe("fr");
  expect(matchLang("zh-CN", langs)).toBe("zh-Hans");
  expect(matchLang("zh", langs)).toBe("zh-Hans");
  expect(matchLang("zh-TW", langs)).toBe("zh-Hant");
  expect(matchLang("zh-HK", langs)).toBe("zh-Hant");
  expect(matchLang("zh-Hant-CN", langs)).toBe("zh-Hant");
  expect(matchLang("zh-Hans-TW", langs)).toBe("zh-Hans");
  expect(matchLang("pt-PT", langs)).toBe("pt-BR");
  expect(matchLang("pt_BR", langs)).toBe("pt-BR");
  expect(matchLang("de", langs)).toBe("en");
  expect(matchLang("", langs)).toBe("en");
});

test("translator formats ICU messages with values", () => {
  const t = translator("en", { settingsShortcutLabel: "Shortcut {keys}", appName: "Reel" } as Messages);
  expect(t("settingsShortcutLabel", { keys: "Alt+Shift+E" })).toBe("Shortcut Alt+Shift+E");
  expect(t("appName")).toBe("Reel");
});
