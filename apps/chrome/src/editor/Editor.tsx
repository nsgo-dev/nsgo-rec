// The editor page, laid out as desktop Reel's processing panel (apps/reel/ui/editor.go): the title that names the saved file, the preview, the timeline with its trim handles, and the export row with the format, the GIF's options, the size, Save As and Save. It holds only the drag in progress; main.tsx keeps the rest.
import { useEffect, useRef, type KeyboardEvent, type PointerEvent, type RefObject } from "react";
import type { Translate } from "../shared/i18n";
import { GIF_FPS, GIF_SCALES, type Format } from "../shared/settings";
import { clock } from "../shared/time";
import { Button, Segmented } from "../ui/kit";
import { CODEC_NAMES, type Codecs, type Probe } from "./export";
import { clampTo, frameStep, moveHandle, percent, timeAt, type Range } from "./trim";

export type EditorActions = {
  rename: (name: string) => void;
  // The title field lost focus: the title is stored with the recording.
  commitName: () => void;
  setRange: (r: Range) => void;
  // Shows time t in the preview.
  seek: (t: number) => void;
  togglePlay: () => void;
  setFormat: (f: Format) => void;
  setGifFPS: (fps: number) => void;
  setGifScale: (scale: number) => void;
  save: (saveAs: boolean) => void;
  cancel: () => void;
  showInFolder: () => void;
};

export type EditorProps = {
  t: Translate;
  // What the title field holds, and the default title it shows when empty.
  name: string;
  defaultName: string;
  probe: Probe;
  // The recording's blob URL for the preview.
  src: string;
  videoRef?: RefObject<HTMLVideoElement | null>;
  range: Range;
  // The preview's time, in seconds.
  position: number;
  playing: boolean;
  format: Format;
  gifFPS: number;
  gifScale: number;
  // The codecs the chosen video format would be written with, null when the browser can encode none; undefined for a GIF or while they are checked.
  codecs?: Codecs | null;
  // The export's size, exact once it was made, else an estimate ("≈ 4.8 MB").
  size: string;
  // The estimate of a GIF too large to export without a second thought, else null.
  gifLarge: string | null;
  // The export under way: how much is done, from 0 to 1.
  progress: number | null;
  // The folder the last save went to, once it is complete.
  saved: string | null;
  error: string | null;
  actions: EditorActions;
  onVideoTime?: () => void;
  onVideoError?: () => void;
};

// Alternating cells stand in for the recording's thumbnails, as desktop Reel's timelineCells.
const CELLS = 12;

export function Editor(p: EditorProps) {
  const { t, probe, actions } = p;
  const busy = p.progress !== null;
  const save = useRef<HTMLButtonElement>(null);
  const saveAs = useRef<HTMLButtonElement>(null);
  const cancel = useRef<HTMLButtonElement>(null);
  // Which button started the export, to give it focus back.
  const started = useRef<RefObject<HTMLButtonElement | null>>(save);
  const wasBusy = useRef(busy);
  // An export swaps Save As and Save for the progress bar and Cancel and back, which would drop keyboard focus to the page twice: it moves to Cancel, then back to the button that started the export, unless the user moved it elsewhere meanwhile.
  useEffect(() => {
    if (busy === wasBusy.current) return;
    wasBusy.current = busy;
    const lost = !document.activeElement || document.activeElement === document.body;
    if (lost) (busy ? cancel : started.current).current?.focus();
  }, [busy]);
  const startSave = (as: boolean) => {
    started.current = as ? saveAs : save;
    actions.save(as);
  };
  const formats = [
    { value: "webm" as Format, label: "WebM" },
    { value: "mp4" as Format, label: "MP4" },
    { value: "gif" as Format, label: "GIF" },
  ];
  return (
    <main className="mx-auto flex min-h-screen max-w-[1040px] flex-col gap-4 px-8 py-6">
      <header className="flex items-center gap-3">
        <img src="/icons/icon-48.png" alt="" width={28} height={28} />
        <input
          type="text"
          value={p.name}
          placeholder={p.defaultName}
          aria-label={t("editorTitleLabel")}
          data-testid="title"
          spellCheck={false}
          onChange={(e) => actions.rename(e.currentTarget.value)}
          onBlur={actions.commitName}
          className="h-10 min-w-0 flex-1 rounded-s border border-transparent bg-transparent px-2 text-[17px] font-semibold tracking-tight text-ink placeholder:text-ink hover:border-border focus:border-accent focus:bg-card focus:outline-none"
        />
        <span className="shrink-0 font-mono text-[12px] text-muted" data-testid="meta">
          {t("editorMeta", { width: probe.width, height: probe.height, fps: Math.round(probe.fps) })}
        </span>
      </header>

      <Preview {...p} />
      <Timeline {...p} />

      <section className="flex flex-col gap-3 rounded-m border border-line bg-card p-4">
        <div className="flex flex-wrap items-center gap-3">
          <span className="font-mono text-[12px] text-muted" data-testid="size">
            {p.size}
          </span>
          <div className="flex-1" />
          {p.format === "gif" && (
            <>
              <div className="w-44">
                <Segmented label={t("settingsGIFFPS")} value={p.gifFPS} options={GIF_FPS.map((v) => ({ value: v as number, label: t("settingsFPS", { fps: v }) }))} onChange={actions.setGifFPS} testId="gif-fps" />
              </div>
              <div className="w-56">
                <Segmented label={t("settingsGIFSize")} value={p.gifScale} options={GIF_SCALES.map((v) => ({ value: v as number, label: t("gifScale", { scale: v / 100 }) }))} onChange={actions.setGifScale} testId="gif-scale" />
              </div>
            </>
          )}
          <div className="w-52">
            <Segmented label={t("editorFormat")} value={p.format} options={formats} onChange={actions.setFormat} testId="format" />
          </div>
        </div>
        <Notes {...p} />
        <div className="flex items-center justify-end gap-2">
          {p.saved !== null && !busy && (
            <p className="mr-auto flex items-center gap-1 text-[13px] text-ok" role="status" data-testid="saved">
              {t("noticeSaved", { folder: p.saved })}
              <Button kind="link" onClick={actions.showInFolder} testId="show-in-folder">
                {t("editorShowInFolder")}
              </Button>
            </p>
          )}
          {busy ? (
            <>
              <div
                role="progressbar"
                aria-label={t("editorExporting")}
                aria-valuemin={0}
                aria-valuemax={100}
                aria-valuenow={Math.round(p.progress! * 100)}
                data-testid="progress"
                className="h-2 flex-1 overflow-hidden rounded-full bg-track"
              >
                <div className="h-full rounded-full bg-accent transition-[width]" style={{ width: `${p.progress! * 100}%` }} />
              </div>
              <span className="w-10 text-right font-mono text-[12px] text-muted">{Math.round(p.progress! * 100)}%</span>
              <Button ref={cancel} onClick={actions.cancel} testId="cancel">
                {t("cancel")}
              </Button>
            </>
          ) : (
            <>
              <Button ref={saveAs} onClick={() => startSave(true)} testId="save-as" disabled={p.codecs === null}>
                {t("editorSaveAs")}
              </Button>
              <Button ref={save} kind="primary" onClick={() => startSave(false)} testId="save" disabled={p.codecs === null}>
                {t("editorSave")}
              </Button>
            </>
          )}
        </div>
      </section>
      {p.error && (
        <p role="alert" data-testid="error" className="rounded-s bg-warn-bg px-3.5 py-2.5 text-[13px] text-warn-fg">
          {p.error}
        </p>
      )}
    </main>
  );
}

// The preview takes the recording's own shape, at most the column's width and 62 % of the window's height, so no part of the box shows beside or above the video.
export function previewBox(width: number, height: number): { aspectRatio: string; width: string } {
  return { aspectRatio: `${width} / ${height}`, width: `min(100%, calc(62vh * ${width} / ${height}))` };
}

function Preview({ t, src, probe, videoRef, playing, actions, onVideoTime, onVideoError }: EditorProps) {
  return (
    <button
      type="button"
      aria-label={t("editorPreview")}
      aria-pressed={playing}
      data-testid="preview"
      onClick={actions.togglePlay}
      style={previewBox(probe.width, probe.height)}
      className="group relative mx-auto flex cursor-pointer items-center justify-center overflow-hidden rounded-m bg-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
    >
      <video ref={videoRef} src={src} playsInline preload="auto" onTimeUpdate={onVideoTime} onError={onVideoError} className="size-full object-contain" />
      {!playing && (
        <span aria-hidden className="absolute flex size-14 items-center justify-center rounded-full bg-hud-fill shadow-[0_4px_16px_rgba(10,40,50,0.25)] group-hover:brightness-105">
          <svg width="20" height="22" viewBox="0 0 20 22" className="ml-1 fill-ink">
            <path d="M2 1.5v19a1 1 0 0 0 1.5.87l16-9.5a1 1 0 0 0 0-1.74l-16-9.5A1 1 0 0 0 2 1.5Z" />
          </svg>
        </span>
      )}
    </button>
  );
}

function Timeline({ t, probe, range, position, actions }: EditorProps) {
  const track = useRef<HTMLDivElement>(null);
  const d = probe.duration;
  const at = (e: PointerEvent) => {
    const r = track.current!.getBoundingClientRect();
    return timeAt(e.clientX - r.left, r.width, d);
  };
  const seekTrack = (e: PointerEvent<HTMLDivElement>) => {
    if ((e.target as HTMLElement).closest("[role=slider]")) return;
    actions.seek(clampTo(range, at(e)));
  };
  return (
    <section className="flex flex-col gap-2">
      <div ref={track} aria-label={t("editorTimeline")} role="group" data-testid="timeline" onPointerDown={seekTrack} className="relative h-12 cursor-pointer touch-none select-none">
        <div className="pointer-events-none absolute inset-0 overflow-hidden rounded-m bg-track p-1">
          <div className="flex size-full overflow-hidden rounded-[14px]">
            {Array.from({ length: CELLS }, (_, i) => (
              <div key={i} className={`flex-1 opacity-55 ${i % 2 ? "bg-border" : "bg-toggle-off"}`} />
            ))}
          </div>
          <div className="absolute inset-y-0 left-0 bg-card/78" style={{ width: `${percent(range.start, d)}%` }} />
          <div className="absolute inset-y-0 right-0 bg-card/78" style={{ width: `${100 - percent(range.end, d)}%` }} />
        </div>
        <div className="pointer-events-none absolute inset-y-0 rounded-xs border-2 border-accent" style={{ left: `${percent(range.start, d)}%`, width: `${percent(range.end, d) - percent(range.start, d)}%` }} />
        <div className="pointer-events-none absolute -inset-y-1.5 -ml-px w-0.5 rounded-[1px] bg-card shadow-[0_0_0_1px_rgba(10,40,50,0.18),0_1px_3px_rgba(10,40,50,0.3)]" style={{ left: `${percent(position, d)}%` }} data-testid="playhead" />
        <Handle which="start" label={t("editorTrimStart")} {...{ range, d, fps: probe.fps, actions, at }} />
        <Handle which="end" label={t("editorTrimEnd")} {...{ range, d, fps: probe.fps, actions, at }} />
      </div>
      <div className="flex items-center text-[12px] text-muted">
        <span className="min-w-0 shrink">{t("editorTrimHint")}</span>
        <span className="min-w-3 flex-1" />
        <span className="shrink-0 whitespace-pre font-mono">
          <span data-testid="range">
            {clock(range.start * 1000)} – {clock(range.end * 1000)}
          </span>
          {" · "}
          <span data-testid="kept">{t("editorKeep", { duration: clock((range.end - range.start) * 1000) })}</span>
        </span>
      </div>
    </section>
  );
}

type HandleProps = { which: "start" | "end"; label: string; range: Range; d: number; fps: number; actions: EditorActions; at: (e: PointerEvent) => number };

// A trim handle: dragged, or moved a frame at a time with the arrow keys (a second with Shift or Page Up and Page Down), and to the start or end of the recording with Home and End, as far as the other handle lets it; the preview shows its time while it moves, and the range's start once the drag ends.
function Handle({ which, label, range, d, fps, actions, at }: HandleProps) {
  const dragging = useRef(false);
  const value = which === "start" ? range.start : range.end;
  const move = (to: number) => {
    const next = moveHandle(range, which, to, d, fps);
    actions.setRange(next);
    actions.seek(which === "start" ? next.start : next.end);
  };
  const onKeyDown = (e: KeyboardEvent) => {
    const step = e.shiftKey ? 1 : frameStep(fps);
    const to: Record<string, number> = { ArrowLeft: value - step, ArrowDown: value - step, ArrowRight: value + step, ArrowUp: value + step, PageDown: value - 1, PageUp: value + 1, Home: 0, End: d };
    if (!(e.key in to)) return;
    e.preventDefault();
    move(to[e.key]!);
  };
  return (
    <div
      role="slider"
      tabIndex={0}
      aria-label={label}
      aria-valuemin={0}
      aria-valuemax={Math.round(d * 1000) / 1000}
      aria-valuenow={Math.round(value * 1000) / 1000}
      aria-valuetext={clock(value * 1000)}
      data-testid={`trim-${which}`}
      onKeyDown={onKeyDown}
      onPointerDown={(e) => {
        e.currentTarget.setPointerCapture(e.pointerId);
        dragging.current = true;
      }}
      onPointerMove={(e) => dragging.current && move(at(e))}
      onPointerUp={() => {
        dragging.current = false;
        actions.seek(range.start);
      }}
      className="absolute inset-y-0 -ml-2 flex w-4 cursor-col-resize items-center justify-center rounded-[5px] bg-accent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
      style={{ left: `${percent(value, d)}%` }}
    >
      <span className="pointer-events-none h-4 w-0.5 rounded-[1px] bg-card" />
    </div>
  );
}

function Notes({ t, format, codecs, gifLarge }: EditorProps) {
  if (format === "gif")
    return gifLarge ? (
      <p className="rounded-s bg-warn-bg px-3 py-2 text-[12px] text-warn-fg" data-testid="gif-large">
        {t("editorGifLarge", { size: gifLarge })}
      </p>
    ) : null;
  if (codecs === undefined) return null;
  if (codecs === null)
    return (
      <p className="rounded-s bg-warn-bg px-3 py-2 text-[12px] text-warn-fg" data-testid="no-encoder">
        {t("editorNoEncoder", { format: format === "mp4" ? "MP4" : "WebM" })}
      </p>
    );
  const names = [codecs.video, codecs.audio].filter((c) => c !== null).map((c) => CODEC_NAMES[c] ?? c);
  return (
    <div className="flex flex-col gap-2">
      <p className="text-right font-mono text-[12px] text-muted" data-testid="codecs">
        {names.join(" · ")}
      </p>
      {format === "mp4" && codecs.audio === "opus" && (
        <p className="rounded-s bg-warn-bg px-3 py-2 text-[12px] text-warn-fg" data-testid="opus-notice">
          {t("editorOpusNotice")}
        </p>
      )}
    </div>
  );
}
