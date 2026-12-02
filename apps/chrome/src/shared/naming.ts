// A saved recording's file name, ported from desktop Reel's output.FileName and output.CleanName (apps/reel/output/output.go) so a title saves under the same name from either. tests/unit/naming.test.ts checks every case of apps/reel/output/testdata/naming-golden.json, which the Go side generates. Names that are taken are numbered by Chrome ("Name (1).webm"), not as desktop Reel's " 2".

// The most UTF-8 bytes of a user's title fileName keeps, as output.MaxNameBytes.
export const MAX_NAME_BYTES = 200;

// The characters a macOS, Windows or Linux file name cannot hold or Finder and Explorer reserve, as CleanName drops them along with control characters.
const RESERVED_CHARS = '/\\:*?"<>|';

// Go's unicode.IsSpace, which strings.TrimSpace trims: unlike String.prototype.trim it includes U+0085 and excludes U+FEFF.
const GO_SPACE = /[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]/;

function trimGoSpace(s: string): string {
  const chars = [...s];
  let start = 0;
  let end = chars.length;
  while (start < end && GO_SPACE.test(chars[start]!)) start++;
  while (end > start && GO_SPACE.test(chars[end - 1]!)) end--;
  return chars.slice(start, end).join("");
}

function trimRightChars(s: string, set: string): string {
  let end = s.length;
  while (end > 0 && set.includes(s[end - 1]!)) end--;
  return s.slice(0, end);
}

// s cut to at most max UTF-8 bytes, between characters.
function cutBytes(s: string, max: number): string {
  let bytes = 0;
  let out = "";
  for (const ch of s) {
    const n = new TextEncoder().encode(ch).length;
    if (bytes + n > max) break;
    bytes += n;
    out += ch;
  }
  return out;
}

// Whether base, a file name before its first dot, names a device on Windows: CON, PRN, AUX, NUL, COM0–COM9, LPT0–LPT9 and COM or LPT with ¹, ² or ³, in any case.
function reservedName(base: string): boolean {
  const u = base.toUpperCase();
  if (u === "CON" || u === "PRN" || u === "AUX" || u === "NUL") return true;
  const port = u.startsWith("COM") || u.startsWith("LPT") ? u.slice(3) : null;
  return port !== null && (/^[0-9]$/.test(port) || port === "¹" || port === "²" || port === "³");
}

// A user's title made to fit a file name on every platform, as CleanName: without control characters and `/ \ : * ? " < > |`, trimmed, at most MAX_NAME_BYTES bytes, without the trailing dots and spaces Windows strips, and with "_" after a name Windows reserves for a device.
export function cleanName(name: string): string {
  // Go ranges over the string's UTF-8, where a lone surrogate is invalid and reads as U+FFFD; a leading U+FEFF is a character like any other (ignoreBOM).
  const valid = new TextDecoder("utf-8", { ignoreBOM: true }).decode(new TextEncoder().encode(name));
  let s = trimGoSpace([...valid].filter((ch) => ch.codePointAt(0)! >= 0x20 && ch !== "\x7f" && !RESERVED_CHARS.includes(ch)).join(""));
  if (new TextEncoder().encode(s).length > MAX_NAME_BYTES) s = cutBytes(s, MAX_NAME_BYTES);
  s = trimRightChars(s, ". ");
  const dot = s.indexOf(".");
  const base = trimRightChars(dot < 0 ? s : s.slice(0, dot), " ");
  if (reservedName(base)) s = base + "_" + s.slice(base.length);
  return s;
}

const two = (n: number) => String(n).padStart(2, "0");

// The name a recording made at `at` gets without a title, as "Recording 2026-12-01 at 10.39.27", in local time.
export function defaultTitle(at: Date): string {
  return `Recording ${at.getFullYear()}-${two(at.getMonth() + 1)}-${two(at.getDate())} at ${two(at.getHours())}.${two(at.getMinutes())}.${two(at.getSeconds())}`;
}

// A saved recording's name with extension ext (".webm"): the user's title cleaned by cleanName, or when that is empty the default name for the recording's time, as FileName.
export function fileName(name: string, at: Date, ext: string): string {
  const clean = cleanName(name);
  return (clean !== "" ? clean : defaultTitle(at)) + ext;
}
