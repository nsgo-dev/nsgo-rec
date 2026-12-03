// The failures the extension words for the user instead of showing the browser's own English message: Chrome refused to capture (the system's screen recording permission is off), the page is one Chrome never lets an extension capture (chrome://, the Chrome Web Store, other extensions), the disk is full, the browser has no encoder for the recording or export, or Chrome's picker shared a tab when a window or the screen was asked for. Anything else keeps the browser's message, as desktop Reel's errorRecord does.
export type ErrorKind = "permission" | "page" | "diskFull" | "encoder" | "surface";

// The kind of failure a message describes, "Name: message" as describe() writes errors, or null for one without its own words.
export function classify(detail: string): ErrorKind | null {
  if (/QuotaExceededError|NoSpaceError|not enough space|disk is full/i.test(detail)) return "diskFull";
  if (/Chrome pages cannot be captured|has not been invoked for the current page|Cannot capture a tab|cannot be captured/i.test(detail)) return "page";
  if (/denied by system/i.test(detail)) return "permission";
  if (/^WrongSurfaceError\b/.test(detail)) return "surface";
  if (/NotSupportedError|EncodingError|not supported|no encoder|Unsupported codec/i.test(detail)) return "encoder";
  return null;
}

// The message key each kind is worded by.
export const ERROR_KEYS = { permission: "errorPermission", page: "errorPage", diskFull: "errorDiskFull", encoder: "errorEncoder", surface: "errorSurface" } as const satisfies Record<ErrorKind, string>;
