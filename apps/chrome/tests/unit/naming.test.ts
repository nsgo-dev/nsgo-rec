// A saved recording's name matches desktop Reel's for every case of the golden fixture apps/reel/output/testdata/naming-golden.json, which TestNamingGolden in apps/reel/output generates from output.FileName (CI regenerates it and fails when it changes).
import { expect, test } from "bun:test";
import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { cleanName, defaultTitle, fileName, MAX_NAME_BYTES } from "../../src/shared/naming";

type Case = { name: string; time: string; ext: string; want: string };

const golden = JSON.parse(await readFile(join(import.meta.dir, "../../../reel/output/testdata/naming-golden.json"), "utf8")) as Case[];

test("the fixture covers the default name, reserved names and the byte cut", () => {
  expect(golden.length).toBeGreaterThan(30);
  expect(golden.some((c) => c.name === "" && c.want.startsWith("Recording "))).toBe(true);
  expect(golden.some((c) => /_/.test(c.want) && /^(con|prn|aux|nul|com|lpt)/i.test(c.name))).toBe(true);
  expect(golden.some((c) => new TextEncoder().encode(c.name).length > MAX_NAME_BYTES)).toBe(true);
});

for (const c of golden) {
  test(`fileName(${JSON.stringify(c.name.length > 24 ? c.name.slice(0, 24) + "…" : c.name)}, ${c.time}, ${c.ext}) = desktop's`, () => {
    // The fixture's time has no zone; both sides read it as local time.
    expect(fileName(c.name, new Date(c.time), c.ext)).toBe(c.want);
  });
}

test("the default title is the recording's local time", () => {
  expect(defaultTitle(new Date(2026, 11, 2, 9, 5, 7))).toBe("Recording 2026-12-02 at 09.05.07");
});

test("a lone surrogate reads as U+FFFD, as Go reads invalid UTF-8", () => {
  expect(cleanName("a\ud800b")).toBe("a�b");
});
