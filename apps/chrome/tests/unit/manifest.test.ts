// The manifest asks for the permissions ARCHITECTURE.md's Chrome extension section settles and nothing more: no host permissions, content scripts, scripting or tabs, which would add install warnings or a deeper Chrome Web Store review.
import { expect, test } from "bun:test";
import { readFile, stat } from "node:fs/promises";
import { join } from "node:path";
import manifest from "../../manifest.config";
import { build } from "../../tools/i18n";
import { TOGGLE_RECORDING } from "../../src/shared/shortcut";

const root = join(import.meta.dir, "../..");
const m = manifest as unknown as Record<string, unknown> & chrome.runtime.ManifestV3;

test("the permissions are exactly the settled ones", () => {
  expect([...(m.permissions ?? [])].sort()).toEqual(["activeTab", "downloads", "offscreen", "storage", "tabCapture", "unlimitedStorage"]);
  for (const key of ["host_permissions", "optional_permissions", "optional_host_permissions", "content_scripts", "content_security_policy", "web_accessible_resources", "externally_connectable"]) expect({ key, value: m[key] }).toEqual({ key, value: undefined });
});

test("Manifest V3 for Chrome 116 and later, at package.json's version", async () => {
  const pkg = JSON.parse(await readFile(join(root, "package.json"), "utf8"));
  expect(m.manifest_version).toBe(3);
  expect(m.minimum_chrome_version).toBe("116");
  expect(m.version).toBe(pkg.version);
});

test("the recording shortcut suggests Alt+Shift+E, not desktop Reel's Alt+Shift+R", () => {
  const command = m.commands?.[TOGGLE_RECORDING];
  expect(command?.suggested_key).toEqual({ default: "Alt+Shift+E" });
  expect(m.commands?._execute_action).toBeUndefined();
});

test("every __MSG_*__ the manifest names is an English message", async () => {
  const en = (await build()).messages.get("en")!;
  const names = [...JSON.stringify(m).matchAll(/__MSG_(\w+)__/g)].map((x) => x[1]!);
  expect(names.length).toBeGreaterThanOrEqual(3);
  for (const name of names) expect({ name, ok: name in en }).toEqual({ name, ok: true });
  expect(m.default_locale).toBe("en");
});

test("every icon the manifest names exists", async () => {
  const icons = { ...(m.icons ?? {}), ...((m.action?.default_icon as Record<string, string>) ?? {}) };
  expect(Object.keys(m.icons ?? {}).sort()).toEqual(["128", "16", "32", "48"]);
  for (const file of Object.values(icons) as string[]) expect((await stat(join(root, "public", file))).isFile()).toBe(true);
});
