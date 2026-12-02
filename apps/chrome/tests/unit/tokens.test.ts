// The extension's colors are the desktop app's: every color of apps/reel/ui/theme.go is in src/ui/tokens.css under its name in kebab case with the same value, tokens.css has no color of its own, and the website's tokens (apps/website/src/styles.css) that name a theme color agree with both.
import { expect, test } from "bun:test";
import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { REC } from "../../src/shared/colors";

const root = join(import.meta.dir, "../..");

// "0A1418" or "0A2832", 0.28 → "rgba(10,40,50,0.28)"; opaque colors as lowercase "#rrggbb".
function norm(hex: string, alpha?: number): string {
  const h = hex.toLowerCase().replace(/^#|^0x/, "");
  if (alpha === undefined || alpha === 1) return `#${h}`;
  const [r, g, b] = [0, 2, 4].map((i) => parseInt(h.slice(i, i + 2), 16));
  return `rgba(${r},${g},${b},${alpha})`;
}

function normCss(value: string): string {
  const v = value.trim().toLowerCase().replace(/\s+/g, "");
  const rgba = /^rgba\((\d+),(\d+),(\d+),([\d.]+)\)$/.exec(v);
  if (rgba) {
    const alpha = Number(rgba[4]);
    const hex = [rgba[1], rgba[2], rgba[3]].map((c) => Number(c).toString(16).padStart(2, "0")).join("");
    return norm(hex, alpha);
  }
  return v;
}

const kebab = (name: string) => name.replace(/([a-z0-9])([A-Z])/g, "$1-$2").toLowerCase();

// The `name = core.RGB(0x…)` and `core.RGBA(0x…, a)` colors of theme.go's color block, by name; aliases of another color (recordingRed = rec) are left out.
async function themeColors(): Promise<Map<string, string>> {
  const src = await readFile(join(root, "../reel/ui/theme.go"), "utf8");
  const block = /\/\/ ---- Colors ----[\s\S]*?\nvar \(([\s\S]*?)\n\)/.exec(src)?.[1] ?? "";
  const colors = new Map<string, string>();
  for (const m of block.matchAll(/^\s*(\w+)\s*=\s*core\.RGBA?\(0x([0-9A-Fa-f]{6})(?:,\s*([\d.]+))?\)/gm)) colors.set(m[1]!, norm(m[2]!, m[3] === undefined ? undefined : Number(m[3])));
  return colors;
}

async function cssColors(file: string): Promise<Map<string, string>> {
  const css = await readFile(file, "utf8");
  const colors = new Map<string, string>();
  for (const m of css.matchAll(/--color-([\w-]+):\s*([^;]+);/g)) if (m[1] !== "*") colors.set(m[1]!, normCss(m[2]!));
  return colors;
}

test("theme.go's colors are read", async () => {
  const theme = await themeColors();
  // ink, the four accents and rec are the palette's anchors; the parse must find them and every other color.
  expect(theme.get("ink")).toBe("#0a1418");
  expect(theme.get("accent")).toBe("#0b5e73");
  expect(theme.get("rec")).toBe("#e11d48");
  expect(theme.get("scrim")).toBe("rgba(10,40,50,0.28)");
  expect(theme.size).toBeGreaterThanOrEqual(25);
});

test("tokens.css has every theme.go color, with the same value, and no other", async () => {
  const theme = await themeColors();
  const tokens = await cssColors(join(root, "src/ui/tokens.css"));
  const want = Object.fromEntries([...theme].map(([name, value]) => [kebab(name), value]));
  expect(Object.fromEntries(tokens)).toEqual(want);
});

test("the website's theme colors agree with theme.go", async () => {
  const theme = await themeColors();
  const site = await cssColors(join(root, "../website/src/styles.css"));
  // The website names some theme colors its own way (styles.css); its other tokens (gradient blobs, the mock window's) are not in theme.go.
  const same: Record<string, string> = { bg: "surface", ink: "ink", muted: "text2", accent: "accent", soft: "accentSoft", soft2: "accentTint", rec: "rec" };
  for (const [web, go] of Object.entries(same)) expect({ web, value: site.get(web) }).toEqual({ web, value: theme.get(go) });
});

test("the badge color in scripts is theme.go's rec", async () => {
  expect(norm(REC)).toBe((await themeColors()).get("rec")!);
});
