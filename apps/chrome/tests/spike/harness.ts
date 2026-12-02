// Launches Playwright's Chrome for Testing with the spike extension, a probe page and a browser-level CDP session, and records each probe's findings in spike-results/<platform>/ for ARCHITECTURE.md and CI artifacts.

import { cp, mkdir, readFile, rm, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { chromium, type BrowserContext, type CDPSession, type Page } from "playwright";

export const DIST = join(import.meta.dir, "../../dist/spike");
export const RESULTS = join(import.meta.dir, "../../spike-results");
export const PLATFORM = `${process.platform}-${process.arch}`;

export type Manifest = { permissions: string[]; optional_permissions?: string[]; commands?: Record<string, unknown>; [key: string]: unknown };

export async function manifest(): Promise<Manifest> {
  return JSON.parse(await readFile(join(DIST, "manifest.json"), "utf8"));
}

// A copy of the built extension with its manifest edited, for probes that compare permissions.
export async function variant(name: string, edit: (m: Manifest) => void): Promise<string> {
  const dir = join(RESULTS, "ext", name);
  await rm(dir, { recursive: true, force: true });
  await cp(DIST, dir, { recursive: true });
  const m = await manifest();
  edit(m);
  await writeFile(join(dir, "manifest.json"), JSON.stringify(m, null, 2));
  return dir;
}

export type Launched = {
  ctx: BrowserContext;
  id: string;
  probe: Page;
  browser: CDPSession;
  close(): Promise<void>;
};

export type LaunchOptions = {
  ext?: string;
  userDataDir?: string;
  // Accept every permission prompt and picker, as --use-fake-ui-for-media-stream does.
  fakeUi?: boolean;
  // A real window, for the pickers and the shortcut; headless otherwise.
  headed?: boolean;
  args?: string[];
};

export async function launch(o: LaunchOptions = {}): Promise<Launched> {
  const ext = o.ext ?? DIST;
  const ctx = await chromium.launchPersistentContext(o.userDataDir ?? "", {
    channel: "chromium",
    headless: !o.headed,
    // Playwright mutes audio by default; a muted tab would hand tabCapture silence.
    ignoreDefaultArgs: ["--mute-audio"],
    args: [
      `--disable-extensions-except=${ext}`,
      `--load-extension=${ext}`,
      "--enable-unsafe-extension-debugging",
      "--use-fake-device-for-media-stream",
      ...(o.fakeUi ? ["--use-fake-ui-for-media-stream"] : []),
      "--autoplay-policy=no-user-gesture-required",
      // A fake audio sink: sound is rendered and captured, but nothing reaches the speakers of the machine running the probes.
      "--disable-audio-output",
      "--enable-precise-memory-info",
      // The UI language on Windows and Linux; Chrome on macOS follows the system's languages instead.
      "--lang=en-US",
      ...(o.args ?? []),
    ],
  });
  try {
    const sw = ctx.serviceWorkers()[0] ?? (await ctx.waitForEvent("serviceworker"));
    const id = new URL(sw.url()).host;
    const probe = await ctx.newPage();
    await probe.goto(`chrome-extension://${id}/probe.html`);
    await probe.waitForFunction(() => document.title === "ready");
    const browser = await ctx.browser()!.newBrowserCDPSession();
    return { ctx, id, probe, browser, close: () => ctx.close() };
  } catch (e) {
    await ctx.close();
    throw e;
  }
}

// The page to record: an animation and a 440 Hz tone, so a capture has both moving video and audible sound.
export function serveContent(): { url: string; stop(): void } {
  const html = `<!doctype html><title>content</title><canvas id=c width=640 height=360></canvas><script>
const g = c.getContext("2d"); let i = 0;
(function draw(){ g.fillStyle="#fff"; g.fillRect(0,0,640,360); g.fillStyle="#E11D48"; g.fillRect((i+=4)%560,140,80,80); requestAnimationFrame(draw); })();
const ac = new AudioContext(); const o = ac.createOscillator(); const v = ac.createGain(); v.gain.value = 0.5; o.connect(v).connect(ac.destination); o.start();
</script>`;
  const server = Bun.serve({ port: 0, fetch: () => new Response(html, { headers: { "content-type": "text/html" } }) });
  return { url: `http://127.0.0.1:${server.port}/`, stop: () => server.stop(true) };
}

// Clicks the extension's toolbar action on the tab showing `page`, through CDP's Extensions.triggerAction (needs --enable-unsafe-extension-debugging).
export async function clickAction(l: Launched, page: Page): Promise<void> {
  const { targetInfos } = (await l.browser.send("Target.getTargets", { filter: [{ type: "tab" }] } as never)) as { targetInfos: { targetId: string; url: string }[] };
  const tab = targetInfos.find((t) => t.url === page.url());
  if (!tab) throw new Error(`no tab target for ${page.url()}`);
  await l.browser.send("Extensions.triggerAction" as never, { id: l.id, targetId: tab.targetId } as never);
}

export async function waitFor<T>(read: () => Promise<T | undefined>, ms = 15_000): Promise<T | undefined> {
  const end = Date.now() + ms;
  for (;;) {
    const v = await read();
    if (v !== undefined || Date.now() > end) return v;
    await new Promise((r) => setTimeout(r, 200));
  }
}

export async function probeResult(l: Launched, name: string, ms?: number): Promise<Record<string, unknown> | undefined> {
  return waitFor(async () => (await l.probe.evaluate(() => window.spike.local()))[`probe:${name}`] as Record<string, unknown> | undefined, ms);
}

export async function save(name: string, data: unknown): Promise<void> {
  const dir = join(RESULTS, PLATFORM);
  await mkdir(dir, { recursive: true });
  await writeFile(join(dir, `${name}.json`), JSON.stringify(data, null, 2));
  console.log(`[${PLATFORM}] ${name}: ${JSON.stringify(data)}`);
}

export const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

async function run(cmd: string[]): Promise<string> {
  const p = Bun.spawn(cmd, { stdout: "pipe", stderr: "pipe" });
  const [out, err, code] = await Promise.all([new Response(p.stdout).text(), new Response(p.stderr).text(), p.exited]);
  return `${cmd[0]} exit ${code} ${out.trim()} ${err.trim()}`.trim();
}

// Presses Alt+Shift+E through the operating system rather than CDP, whose synthetic keys never reach Chrome's accelerators and so never fire an extension command. For the headed CI run: on Linux xdotool under Xvfb, on Windows WScript's SendKeys, on macOS System Events.
export async function osShortcut(title: string): Promise<string> {
  if (process.platform === "linux") {
    const p = Bun.spawn(["xdotool", "search", "--onlyvisible", "--name", title], { stdout: "pipe" });
    const win = (await new Response(p.stdout).text()).trim().split("\n")[0] ?? "";
    return run(["xdotool", "windowfocus", "--sync", win, "key", "--clearmodifiers", "alt+shift+e"]);
  }
  if (process.platform === "win32") {
    return run(["powershell", "-NoProfile", "-Command", `$w = New-Object -ComObject WScript.Shell; [void]$w.AppActivate('${title}'); Start-Sleep -Milliseconds 300; $w.SendKeys('%+e')`]);
  }
  return run([
    "osascript",
    "-e",
    'tell application "System Events" to set frontmost of (first process whose name contains "Chrom") to true',
    "-e",
    "delay 0.3",
    "-e",
    'tell application "System Events" to keystroke "e" using {option down, shift down}',
  ]);
}

// The whole screen, to see which picker Chrome put up; best effort, the result says how it went.
export async function screenshot(name: string): Promise<string> {
  const dir = join(RESULTS, PLATFORM);
  await mkdir(dir, { recursive: true });
  const file = join(dir, `${name}.png`);
  if (process.platform === "linux") return run(["import", "-window", "root", file]);
  if (process.platform === "darwin") return run(["screencapture", "-x", file]);
  return run([
    "powershell",
    "-NoProfile",
    "-Command",
    `Add-Type -AssemblyName System.Windows.Forms,System.Drawing; $b = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds; $i = New-Object System.Drawing.Bitmap $b.Width, $b.Height; $g = [System.Drawing.Graphics]::FromImage($i); $g.CopyFromScreen($b.Location, [System.Drawing.Point]::Empty, $b.Size); $i.Save('${file}')`,
  ]);
}
