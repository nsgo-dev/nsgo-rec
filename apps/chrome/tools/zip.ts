// Packs the built extension (dist/extension, from bun run build) into artifacts/reel-chrome-<version>.zip, the file CI uploads and the Chrome Web Store takes. Before packing it adds Reel's LICENSE and THIRD_PARTY_NOTICES.txt with the license text of every package the extension bundles: the runtime dependencies in package.json and theirs. It needs the zip command (preinstalled on macOS and GitHub's Ubuntu runners).
import { copyFile, mkdir, readFile, readdir, rm, stat, writeFile } from "node:fs/promises";
import { join } from "node:path";

const root = join(import.meta.dir, "..");
const dist = join(root, "dist/extension");
const modules = join(root, "node_modules");

type Pkg = { name: string; version: string; license?: string; dependencies?: Record<string, string> };

async function pkg(dir: string): Promise<Pkg> {
  return JSON.parse(await readFile(join(dir, "package.json"), "utf8"));
}

// The runtime dependencies of package.json and theirs, by name; type packages ship no code.
export async function bundled(): Promise<Pkg[]> {
  const seen = new Map<string, Pkg>();
  const visit = async (deps: Record<string, string> | undefined) => {
    for (const name of Object.keys(deps ?? {}).sort()) {
      if (seen.has(name) || name.startsWith("@types/")) continue;
      const p = await pkg(join(modules, name));
      seen.set(name, p);
      await visit(p.dependencies);
    }
  };
  await visit((await pkg(root)).dependencies);
  return [...seen.values()].sort((a, b) => a.name.localeCompare(b.name));
}

async function licenseText(name: string): Promise<string> {
  const dir = join(modules, name);
  const file = (await readdir(dir)).find((f) => /^(licen[cs]e|copying)(\.(md|txt))?$/i.test(f));
  if (!file) throw new Error(`${name} has no license file in node_modules`);
  return (await readFile(join(dir, file), "utf8")).trim();
}

export async function notices(): Promise<string> {
  const parts = [
    "Reel for Chrome third-party notices",
    "Reel for Chrome is licensed under the Apache License 2.0 (LICENSE). It bundles the following packages, each under its own license, reproduced below. Mediabunny is under the Mozilla Public License 2.0; its unmodified source is at https://github.com/Vanilagy/mediabunny.",
  ];
  for (const p of await bundled()) parts.push(`==== ${p.name} ${p.version} (${p.license ?? "see below"}) ====`, await licenseText(p.name));
  return parts.join("\n\n") + "\n";
}

if (import.meta.main) {
  const { version } = await pkg(root);
  if (!(await stat(join(dist, "manifest.json")).catch(() => undefined))) throw new Error("dist/extension has no manifest.json; run bun run build first");
  await copyFile(join(root, "../../LICENSE"), join(dist, "LICENSE"));
  await writeFile(join(dist, "THIRD_PARTY_NOTICES.txt"), await notices());
  const out = join(root, "artifacts", `reel-chrome-${version}.zip`);
  await mkdir(join(root, "artifacts"), { recursive: true });
  await rm(out, { force: true });
  // -X leaves out extra file attributes, so the archive depends only on the files.
  const zip = Bun.spawnSync(["zip", "-r", "-X", "-q", out, "."], { cwd: dist, stdout: "inherit", stderr: "inherit" });
  if (zip.exitCode !== 0) process.exit(zip.exitCode ?? 1);
  console.log(`${out}: ${(await stat(out)).size} bytes`);
}
