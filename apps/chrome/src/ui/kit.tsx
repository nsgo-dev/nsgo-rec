// The controls the extension's pages share, drawn with the design tokens of tokens.css.
import type { KeyboardEvent, ReactNode, Ref } from "react";

type ButtonProps = {
  kind?: "rec" | "primary" | "secondary" | "link";
  onClick: () => void;
  children: ReactNode;
  className?: string;
  testId?: string;
  describedBy?: string;
  // The accessible name, when the visible text alone does not say what the button does.
  label?: string;
  // The ids of the elements that name the button, for a name that has to keep its visible text (WCAG 2.5.3) and add the row's label to it.
  labelledBy?: string;
  id?: string;
  disabled?: boolean;
  ref?: Ref<HTMLButtonElement>;
};

const BUTTON: Record<NonNullable<ButtonProps["kind"]>, string> = {
  rec: "rounded-s bg-rec px-4 font-semibold text-card hover:brightness-110 active:brightness-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-rec",
  primary: "h-9 rounded-s bg-accent px-3.5 font-medium text-card hover:bg-accent-hover active:bg-accent-pressed focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent",
  secondary: "h-9 rounded-s border border-border bg-card px-3.5 font-medium text-ink hover:bg-hover-tint focus-visible:outline-2 focus-visible:outline-accent",
  link: "shrink-0 rounded-xs px-1.5 py-0.5 font-medium text-accent hover:bg-accent-soft focus-visible:outline-2 focus-visible:outline-accent active:text-accent-pressed",
};

export function Button({ kind = "secondary", onClick, children, className = "", testId, describedBy, label, labelledBy, id, disabled, ref }: ButtonProps) {
  return (
    <button ref={ref} id={id} type="button" onClick={onClick} data-testid={testId} aria-label={label} aria-labelledby={labelledBy} aria-describedby={describedBy} disabled={disabled} className={`cursor-pointer text-[13px] disabled:cursor-default disabled:opacity-45 ${BUTTON[kind]} ${className}`}>
      {children}
    </button>
  );
}

type SegmentedProps<T extends string | number> = {
  label: string;
  value: T;
  options: readonly { value: T; label: string }[];
  onChange: (value: T) => void;
  testId?: string;
  // Sized to its labels rather than to the space it is given, each option at least as wide as its words.
  fit?: boolean;
};

// The arrow keys that move a radio group's choice, and by how many options.
const ARROWS: Record<string, number> = { ArrowLeft: -1, ArrowUp: -1, ArrowRight: 1, ArrowDown: 1 };

// A row of mutually exclusive choices, a radio group to assistive technology: one Tab stop, the checked option (the first when none is), and the arrow keys move the choice, wrapping around.
export function Segmented<T extends string | number>({ label, value, options, onChange, testId, fit }: SegmentedProps<T>) {
  const checked = options.findIndex((o) => o.value === value);
  const focusable = checked < 0 ? 0 : checked;
  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    const step = ARROWS[e.key];
    if (step === undefined || options.length === 0) return;
    e.preventDefault();
    // From the focused option, not the value: the value comes back only after the settings were saved, so two quick presses would both start from the old one.
    const at = Array.prototype.indexOf.call(e.currentTarget.children, e.target);
    const next = ((at < 0 ? focusable : at) + step + options.length) % options.length;
    onChange(options[next]!.value);
    (e.currentTarget.children[next] as HTMLElement | undefined)?.focus();
  };
  return (
    <div role="radiogroup" aria-label={label} data-testid={testId} onKeyDown={onKeyDown} className="flex rounded-s bg-track p-0.5">
      {options.map((o, i) => {
        const on = o.value === value;
        return (
          <button
            key={String(o.value)}
            type="button"
            role="radio"
            aria-checked={on}
            tabIndex={i === focusable ? 0 : -1}
            onClick={() => onChange(o.value)}
            className={`h-8 flex-1 cursor-pointer rounded-[10px] text-[13px] font-medium ${fit ? "px-3 whitespace-nowrap" : ""} focus-visible:outline-2 focus-visible:outline-accent ${on ? "bg-card text-ink shadow-[0_1px_2px_rgba(10,40,50,0.12)]" : "text-muted hover:text-ink"}`}
          >
            {o.label}
          </button>
        );
      })}
    </div>
  );
}

type SwitchProps = { label: string; checked: boolean; onChange: (checked: boolean) => void; testId?: string };

// A labelled on/off switch filling its row.
export function Switch({ label, checked, onChange, testId }: SwitchProps) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      data-testid={testId}
      onClick={() => onChange(!checked)}
      className="flex h-9 w-full cursor-pointer items-center justify-between rounded-xs px-1 text-[13px] text-ink focus-visible:outline-2 focus-visible:outline-accent"
    >
      <span>{label}</span>
      <span aria-hidden className={`relative h-5 w-9 rounded-full transition-colors ${checked ? "bg-accent" : "bg-toggle-off"}`}>
        <span className={`absolute top-0.5 size-4 rounded-full bg-card shadow transition-[left] ${checked ? "left-[18px]" : "left-0.5"}`} />
      </span>
    </button>
  );
}
