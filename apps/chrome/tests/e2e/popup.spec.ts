// Loads the packed extension, artifacts/reel-chrome-<version>.zip as CI uploads it, into Playwright's Chrome for Testing and opens its popup, both as a page and from the toolbar action. Run bun run build && bun run zip first (bun run e2e does not build). Set E2E_SCREENSHOTS to a directory to keep a screenshot of the popup there.
import { afterAll, beforeAll, expect, test } from "bun:test";
import { mkdtemp, readdir, readFile, rm, stat } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { chromium, type BrowserContext, type CDPSession, type Page } from "playwright";
import { matchLang } from "../../src/shared/i18n";
import { chromeLocale } from "../../tools/i18n";

const root = join(import.meta.dir, "../..");

let dir: string;
let ctx: BrowserContext | undefined;
let id: string;
let browser: CDPSession;
let server: ReturnType<typeof Bun.serve> | undefined;

beforeAll(async () => {
  const { version } = JSON.parse(await readFile(join(root, "package.json"), "utf8"));
  const zip = join(root, "artifacts", `reel-chrome-${version}.zip`);
  if (!(await stat(zip).catch(() => undefined))) throw new Error(`${zip} is missing; run bun run build && bun run zip first`);
  dir = await mkdtemp(join(tmpdir(), "reel-chrome-e2e-"));
  const ext = join(dir, "extension");
  const unzip = Bun.spawnSync(["unzip", "-q", zip, "-d", ext], { stderr: "inherit" });
  if (unzip.exitCode !== 0) throw new Error(`unzip exited with ${unzip.exitCode}`);
  ctx = await chromium.launchPersistentContext(join(dir, "profile"), {
    channel: "chromium",
    headless: process.env.E2E_HEADED !== "1",
    viewport: { width: 480, height: 320 },
    args: [`--disable-extensions-except=${ext}`, `--load-extension=${ext}`, "--enable-unsafe-extension-debugging", "--lang=en-US"],
  });
  const sw = ctx.serviceWorkers()[0] ?? (await ctx.waitForEvent("serviceworker"));
  id = new URL(sw.url()).host;
  browser = await ctx.browser()!.newBrowserCDPSession();
  // The tests read the popup's English words; Chrome's own language is the system's on macOS and Windows whatever --lang says.
  const page = await ctx.newPage();
  await page.goto(`chrome-extension://${id}/src/popup/index.html`);
  await page.evaluate(() => chrome.storage.local.set({ "settings.v1": { language: "en" } }));
  await page.close();
  server = Bun.serve({ port: 0, fetch: () => new Response("<!doctype html><title>page</title><p>page", { headers: { "content-type": "text/html" } }) });
});

afterAll(async () => {
  await ctx?.close();
  server?.stop(true);
  if (dir) await rm(dir, { recursive: true, force: true });
});

async function openPopupPage(): Promise<Page> {
  const page = await ctx!.newPage();
  await page.goto(`chrome-extension://${id}/src/popup/index.html`);
  await page.locator("main h1").waitFor();
  return page;
}

test("the zip carries the manifest, the English messages and the notices", async () => {
  const ext = join(dir, "extension");
  const manifest = JSON.parse(await readFile(join(ext, "manifest.json"), "utf8"));
  expect(manifest.manifest_version).toBe(3);
  expect(manifest.action.default_popup).toBe("src/popup/index.html");
  const messages = JSON.parse(await readFile(join(ext, "_locales/en/messages.json"), "utf8"));
  expect(messages.appName.message).toBe("Reel");
  expect(messages.extName.message).toBe("Reel - Screen Recorder");
  // Chrome's words for the extension in all 16 languages, under Chrome's locale names.
  expect((await readdir(join(ext, "_locales"))).sort()).toEqual(["de", "en", "es", "fr", "id", "it", "ja", "ko", "pl", "pt_BR", "ru", "th", "tr", "vi", "zh_CN", "zh_TW"]);
  expect(manifest.options_ui).toEqual({ page: "src/options/index.html", open_in_tab: true });
  const notices = await readFile(join(ext, "THIRD_PARTY_NOTICES.txt"), "utf8");
  for (const name of ["react", "react-dom", "intl-messageformat", "mediabunny", "gifenc"]) expect(notices).toContain(`==== ${name} `);
  expect((await stat(join(ext, "LICENSE"))).isFile()).toBe(true);
});

test("Chrome loads the extension with its localized name and permissions", async () => {
  const page = await openPopupPage();
  try {
    const info = await page.evaluate(async () => ({
      name: chrome.runtime.getManifest().name,
      ui: chrome.i18n.getUILanguage(),
      title: await chrome.action.getTitle({}),
      permissions: (await chrome.permissions.getAll()).permissions?.sort(),
      badge: await chrome.action.getBadgeBackgroundColor({}),
    }));
    // The store name and the toolbar's title are Chrome's own words for the extension, in Chrome's language: "Reel - Screen Recorder" in English.
    const locale = chromeLocale(matchLang(info.ui));
    const messages = JSON.parse(await readFile(join(dir, "extension", "_locales", locale, "messages.json"), "utf8"));
    expect(info.name).toBe(messages.extName.message);
    expect(info.name).toStartWith("Reel - ");
    expect(info.title).toBe("Reel");
    expect(info.permissions).toEqual(["activeTab", "downloads", "offscreen", "storage", "tabCapture", "unlimitedStorage"]);
    // The worker sets the badge to the rec color on install.
    expect(info.badge).toEqual([225, 29, 72, 255]);
  } finally {
    await page.close();
  }
});

test("the popup shows Reel and the bound recording shortcut", async () => {
  const page = await openPopupPage();
  try {
    expect(await page.locator("main h1").textContent()).toBe("Reel");
    const shortcut = await page.evaluate(async () => (await chrome.commands.getAll()).find((c) => c.name === "toggle-recording")?.shortcut);
    expect(shortcut === "Alt+Shift+E" || shortcut === "⌥⇧E").toBe(true);
    expect(await page.getByTestId("shortcut").textContent()).toBe(`Shortcut ${shortcut}`);
    expect(await page.getByRole("button", { name: "Change" }).isVisible()).toBe(true);
    expect(await page.getByRole("button", { name: "Change" }).getAttribute("aria-describedby")).toBe("shortcut");
    // The popup is 360 pixels wide, as Chrome shows it.
    expect((await page.locator("main").boundingBox())?.width).toBe(360);
    if (process.env.E2E_SCREENSHOTS) await page.locator("main").screenshot({ path: join(process.env.E2E_SCREENSHOTS, "popup.png") });
  } finally {
    await page.close();
  }
});

test("clicking the toolbar action opens the popup", async () => {
  const tab = await ctx!.newPage();
  const ext = await openPopupPage();
  try {
    await tab.goto(`http://127.0.0.1:${server!.port}/`);
    await tab.bringToFront();
    const { targetInfos } = (await browser.send("Target.getTargets", { filter: [{ type: "tab" }] } as never)) as { targetInfos: { targetId: string; url: string }[] };
    const target = targetInfos.find((t) => t.url === tab.url());
    expect(target).toBeDefined();
    // CDP's Extensions.triggerAction clicks the action on that tab (it needs --enable-unsafe-extension-debugging); Playwright does not attach to action popups, so an extension page reads the popup through chrome.extension.getViews.
    await browser.send("Extensions.triggerAction" as never, { id, targetId: target!.targetId } as never);
    const heading = await ext.evaluate(async () => {
      for (let i = 0; i < 75; i++) {
        const popup = chrome.extension.getViews({ type: "popup" })[0];
        const h1 = popup?.document.querySelector("main h1");
        if (h1) return h1.textContent;
        await new Promise((r) => setTimeout(r, 200));
      }
      return null;
    });
    expect(heading).toBe("Reel");
  } finally {
    await ext.close();
    await tab.close();
  }
});
