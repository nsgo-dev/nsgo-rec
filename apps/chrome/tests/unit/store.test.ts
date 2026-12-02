// The Chrome Web Store listing (store/listing.md) matches the extension: a justification for every permission the manifest asks for and no other, the name and summary as the package's English messages, the privacy policy's address, and every image tools/store.ts makes.
import { expect, test } from "bun:test";
import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { PERMISSIONS } from "../../manifest.config";
import { privacyUrl } from "../../src/shared/languages";
import { build } from "../../tools/i18n";
import { STORE_IMAGES } from "../../tools/store";

const listing = await readFile(join(import.meta.dir, "../../store/listing.md"), "utf8");

// The rows of the markdown table under heading.
function table(heading: string): string[][] {
  const at = listing.indexOf(heading);
  expect(at).toBeGreaterThan(-1);
  const rows: string[][] = [];
  for (const line of listing.slice(at).split("\n").slice(1)) {
    if (line.startsWith("#")) break;
    if (!line.startsWith("|") || /^\|\s*-/.test(line)) continue;
    rows.push(line.split("|").slice(1, -1).map((c) => c.trim()));
  }
  return rows.slice(1);
}

test("every permission the manifest asks for has a justification, and no other", () => {
  const rows = table("### Permission justifications");
  expect(rows.map((r) => r[0]!.replace(/`/g, "")).sort()).toEqual([...PERMISSIONS].sort());
  for (const [name, why] of rows) expect({ name, long: why!.length > 60 }).toEqual({ name, long: true });
});

test("the name, summary and single purpose are the package's English words", async () => {
  const en = (await build()).messages.get("en")!;
  expect(listing).toContain(`- **Name**: ${en.extName}\n`);
  expect(listing).toContain(`- **Summary**: ${en.extDescription}\n`);
  expect(listing).toContain(`### Single purpose\n\n${en.extDescription}\n`);
});

test("the privacy policy is the website's English page", () => {
  expect(listing).toContain(`### Privacy policy\n\n${privacyUrl("en")}\n`);
});

test("the description fits the store's limit", () => {
  const description = listing.slice(listing.indexOf("### Description") + 16, listing.indexOf("### Images")).trim();
  expect(description.length).toBeGreaterThan(500);
  expect(description.length).toBeLessThanOrEqual(16_000);
});

test("the images table lists what tools/store.ts makes, at the store's sizes", () => {
  const rows = table("### Images").map((r) => [r[0]!.replace(/`/g, ""), r[2]]);
  expect(rows).toEqual(STORE_IMAGES.map((i) => [i.file, `${i.width}×${i.height}`]));
});
