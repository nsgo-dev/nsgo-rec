// How the extension writes lengths of time.
import type { Translate } from "./i18n";

// ms as minutes and seconds, "mm:ss", or "h:mm:ss" from an hour on: desktop Reel's ui.Clock (apps/reel/ui/tray.go), used for a recording's length in the popup and its messages.
export function clock(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000));
  const two = (n: number) => String(n).padStart(2, "0");
  if (s >= 3600) return `${Math.floor(s / 3600)}:${two(Math.floor(s / 60) % 60)}:${two(s % 60)}`;
  return `${two(Math.floor(s / 60))}:${two(s % 60)}`;
}

// ms for the toolbar badge, which shows about four characters: "m:ss" for the first ten minutes, then whole minutes ("12m") and from 100 minutes on whole hours ("2h").
export function badgeClock(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000));
  if (s < 600) return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
  if (s < 6000) return `${Math.floor(s / 60)}m`;
  return `${Math.floor(s / 3600)}h`;
}

// How long before now `at` was, in t's language, for the popup's recent recordings: "Just now", "5 min ago", "2 hr ago" the same day, "Yesterday", then "3 days ago", as desktop Reel's relativeTime (apps/reel/ui/panel.go). Recordings are kept for a day, so the dates that follow a week there are not needed.
export function relativeTime(t: Translate, now: number, at: number): string {
  const d = now - at;
  if (d < 60_000) return t("panelJustNow");
  if (d < 3_600_000) return t("panelMinutesAgo", { minutes: Math.floor(d / 60_000) });
  const n = new Date(now);
  const midnight = new Date(n.getFullYear(), n.getMonth(), n.getDate()).getTime();
  if (at >= midnight) return t("panelHoursAgo", { hours: Math.floor(d / 3_600_000) });
  const days = Math.floor((midnight - at) / 86_400_000) + 1;
  return days === 1 ? t("panelYesterday") : t("panelDaysAgo", { days });
}
