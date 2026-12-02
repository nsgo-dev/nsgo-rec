// How the extension writes lengths of time.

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
