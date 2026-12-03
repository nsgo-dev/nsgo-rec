// The settings page rendered to markup with the English messages, the language names checked against desktop Reel's, the privacy policy's address per language and the error classes.
import { expect, test } from "bun:test";
import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { renderToStaticMarkup } from "react-dom/server";
import en from "../../src/i18n/en.json";
import { LANGS, type Messages } from "../../src/i18n";
import { Options, type OptionsActions } from "../../src/options/Options";
import { classify } from "../../src/shared/errors";
import { translator } from "../../src/shared/i18n";
import { LANGUAGE_NAMES, privacyUrl, sitePath } from "../../src/shared/languages";
import { defaults, LANGUAGES, type Settings } from "../../src/shared/settings";

const t = translator("en", en as Messages);
const noop = () => undefined;
const actions: OptionsActions = { change: noop, enableMic: noop, openMicSettings: noop, openShortcuts: noop, openPrivacy: noop };

function render(settings: Partial<Settings> = {}, o: { mic?: PermissionState; shortcut?: string | null } = {}): string {
  return renderToStaticMarkup(<Options t={t} settings={{ ...defaults(), ...settings }} micPermission={o.mic ?? "prompt"} shortcut={o.shortcut === undefined ? "Alt+Shift+E" : o.shortcut} actions={actions} />);
}

const text = (html: string) => html.replace(/<option[^>]*>[^<]*<\/option>/g, " ").replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/\s+/g, " ").trim();

test("every setting of the issue: language, countdown, sound, microphone, quality, format, GIF options, shortcut and privacy", () => {
  expect(text(render())).toBe(
    "Reel Settings General Language Recording Countdown Off 3 s 5 s Tab or system audio Microphone Quality High is sharper and makes bigger files. Standard High Saving Default format WebM MP4 GIF GIF frame rate 10 fps 15 fps 24 fps GIF size 100% 75% 50% 25% Shortcut Start / stop recording Alt+Shift+E Change About Privacy policy Recordings stay on this computer. Nothing is uploaded. reel.nsgo.dev",
  );
});

test("the language picker offers Chrome's language and the 16 languages in their own names, labelled", () => {
  const html = render({ language: "ja" });
  expect(html).toContain('<label for="language"');
  expect(html).toContain('<select id="language" data-testid="language"');
  const options = [...html.matchAll(/<option value="([^"]*)"[^>]*>([^<]*)<\/option>/g)].map((m) => [m[1], m[2]]);
  expect(options).toEqual([["", "Same as Chrome"], ...LANGUAGES.map((l) => [l, LANGUAGE_NAMES[l]])]);
  expect(html).toMatch(/<option value="ja" lang="ja" selected="">/);
});

test("each choice reflects the settings, one Tab stop per group", () => {
  const html = render({ countdown: 5, bitrate: "high", format: "gif", gifFPS: 24, gifScale: 25, tabAudio: false });
  for (const [group, label] of [["countdown", "5 s"], ["bitrate", "High"], ["format", "GIF"], ["gif-fps", "24 fps"], ["gif-scale", "25%"]]) {
    const at = html.indexOf(`data-testid="${group}"`);
    const part = html.slice(at, html.indexOf("</div>", at));
    expect({ group, checked: part.match(/aria-checked="true" tabindex="0"[^>]*>([^<]*)</)?.[1] }).toEqual({ group, checked: label });
  }
  expect(html).toContain('role="switch" aria-checked="false" data-testid="tab-audio"');
});

test("the microphone is on only with the permission, and a block points to Chrome's settings", () => {
  expect(render({ microphone: true }, { mic: "granted" })).toContain('aria-checked="true" data-testid="microphone"');
  expect(render({ microphone: true }, { mic: "prompt" })).toContain('aria-checked="false" data-testid="microphone"');
  expect(text(render({}, { mic: "denied" }))).toContain("The microphone is blocked for Reel. Open settings");
});

test("the privacy link shows the site and is named by its row's label and that address", () => {
  const html = render();
  expect(html).toContain('<span id="privacy-label" class="text-[13px] text-ink">Privacy policy</span>');
  expect(html).toMatch(/<button id="privacy-link"[^>]* aria-labelledby="privacy-label privacy-link" aria-describedby="privacy-sub"[^>]*>reel\.nsgo\.dev<\/button>/);
  expect(html).not.toMatch(/<button id="privacy-link"[^>]* aria-label=/);
});

test("without a shortcut the row says so and offers to set one", () => {
  expect(text(render({}, { shortcut: null }))).toContain("Start / stop recording No shortcut Set a shortcut");
});

test("the language names are desktop Reel's (apps/reel/settings/settings.go), for every language the extension ships", async () => {
  const go = await readFile(join(import.meta.dir, "../../../reel/settings/settings.go"), "utf8");
  const desktop: Record<string, string> = Object.fromEntries([...go.matchAll(/\{Tag: "([^"]+)", Name: "([^"]+)"\}/g)].map((m) => [m[1]!, m[2]!]));
  expect(LANGUAGE_NAMES).toEqual(desktop);
  expect([...LANGS].sort() as string[]).toEqual(Object.keys(desktop).sort());
  expect(LANGUAGES).toEqual(Object.keys(desktop));
});

test("the privacy policy is the website's page in the chosen language", async () => {
  expect(privacyUrl("en")).toBe("https://reel.nsgo.dev/privacy/");
  expect(privacyUrl("zh-Hans")).toBe("https://reel.nsgo.dev/zh/privacy/");
  expect(privacyUrl("pt-BR")).toBe("https://reel.nsgo.dev/pt-br/privacy/");
  // Every language's page exists in the website's language list.
  const langs = await readFile(join(import.meta.dir, "../../../website/src/i18n/langs.ts"), "utf8");
  const paths = [...langs.matchAll(/path: '([^']+)'/g)].map((m) => m[1]!);
  expect(LANGS.map(sitePath).sort()).toEqual(paths.sort());
});

test("errors are told apart by the browser's message", () => {
  expect(classify("NotAllowedError: Permission denied by system")).toBe("permission");
  expect(classify("Error: Cannot capture a tab with an active stream.")).toBe("page");
  expect(classify("QuotaExceededError: storage quota")).toBe("diskFull");
  expect(classify("EncodingError: Encoder failed")).toBe("encoder");
  expect(classify("WrongSurfaceError: a tab was shared for window")).toBe("surface");
  expect(classify("NotAllowedError: Permission denied")).toBeNull();
  expect(classify("NotFoundError: Requested device not found")).toBeNull();
});
