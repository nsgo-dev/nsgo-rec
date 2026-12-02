// Bundles the spike extension into dist/spike. The real extension is built with Vite and CRXJS from M1 on; the spike only needs three entry points, so Bun's bundler does.
import { cp, mkdir, rm } from "node:fs/promises";
import { join } from "node:path";

const src = join(import.meta.dir, "ext");
const out = join(import.meta.dir, "..", "dist", "spike");

await rm(out, { recursive: true, force: true });
await mkdir(out, { recursive: true });
const result = await Bun.build({
  entrypoints: ["background.ts", "offscreen.ts", "probe.ts", "gif.worker.ts", "opfs.worker.ts"].map((f) => join(src, f)),
  outdir: out,
  target: "browser",
  format: "esm",
  minify: false,
});
if (!result.success) {
  for (const log of result.logs) console.error(log);
  process.exit(1);
}
for (const f of ["manifest.json", "offscreen.html", "probe.html"]) await cp(join(src, f), join(out, f));
console.log(`spike extension built in ${out}`);
