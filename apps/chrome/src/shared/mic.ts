// The microphone permission. The offscreen document cannot ask for it (getUserMedia fails at once with "Permission dismissed"), so the permission page, a visible extension tab, asks once; the extension's origin then holds it for every context. A block only Chrome's site settings undo (ARCHITECTURE.md, Chrome extension, 3).

export const PERMISSION_PAGE = "src/permission/index.html";

// The extension's own entry in Chrome's site settings, where a blocked microphone is allowed again; only an extension page can open it, through chrome.tabs.create.
export function micSettingsUrl(origin = location.origin): string {
  return `chrome://settings/content/siteDetails?site=${encodeURIComponent(origin)}`;
}

export async function micPermission(): Promise<PermissionState> {
  return (await navigator.permissions.query({ name: "microphone" as PermissionName })).state;
}
