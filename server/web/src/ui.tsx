import { useEffect, useRef, useState, type ButtonHTMLAttributes, type ReactNode } from "react";
import { X } from "lucide-react";
import { useT } from "./i18n";

type Variant = "primary" | "secondary" | "ghost" | "danger";

export function Button({
  variant = "secondary",
  className = "",
  busy,
  children,
  ...rest
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant; busy?: boolean }) {
  const styles: Record<Variant, string> = {
    primary: "bg-accent text-on-accent hover:brightness-110",
    secondary: "bg-surface2 text-text hover:brightness-95 dark:hover:brightness-125",
    ghost: "bg-transparent text-text hover:bg-surface2",
    danger: "bg-transparent text-danger border border-danger/40 hover:bg-danger/10",
  };
  return (
    <button
      className={`inline-flex min-h-11 shrink-0 items-center justify-center gap-2 rounded-full px-4 text-sm font-semibold whitespace-nowrap transition disabled:opacity-50 ${styles[variant]} ${className}`}
      {...rest}
      disabled={busy || rest.disabled}
      aria-busy={busy || undefined}
    >
      {busy && <span className="h-4 w-4 animate-spin rounded-full border-2 border-current border-t-transparent" />}
      {children}
    </button>
  );
}

export function IconButton({
  label,
  className = "",
  active,
  children,
  ...rest
}: ButtonHTMLAttributes<HTMLButtonElement> & { label: string; active?: boolean }) {
  return (
    <button
      aria-label={label}
      title={label}
      className={`inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-full transition disabled:opacity-40 ${
        active ? "bg-accent text-on-accent" : "bg-surface2 text-text hover:brightness-95 dark:hover:brightness-125"
      } ${className}`}
      {...rest}
    >
      {children}
    </button>
  );
}

export function Card({ title, actions, children, className = "" }: { title?: ReactNode; actions?: ReactNode; children: ReactNode; className?: string }) {
  return (
    <section className={`rounded-card border border-line bg-surface p-4 sm:p-5 ${className}`}>
      {(title || actions) && (
        <header className="mb-3 flex items-center justify-between gap-3">
          {title && <h2 className="text-base font-semibold">{title}</h2>}
          {actions && <div className="flex items-center gap-2">{actions}</div>}
        </header>
      )}
      {children}
    </section>
  );
}

export function Field({ label, children, hint }: { label: string; children: ReactNode; hint?: string }) {
  return (
    <label className="flex flex-col gap-1.5 text-sm">
      <span className="font-medium">{label}</span>
      {children}
      {hint && <span className="text-xs text-muted">{hint}</span>}
    </label>
  );
}

export const inputClass =
  "min-h-11 w-full rounded-tile border border-line bg-bg px-3 text-[15px] text-text placeholder:text-muted focus:border-accent focus:outline-none";

// Slider changes only when the thumb is dragged (or with the keyboard).
// Tapping the track does nothing: on phones a tap while scrolling must
// never make a speaker jump to a high volume. Dragging is relative to where
// the finger started, so even a sloppy grab cannot jump.
export function Slider({
  value,
  min = 0,
  max = 100,
  step = 1,
  onCommit,
  label,
  disabled,
}: {
  value: number;
  min?: number;
  max?: number;
  step?: number;
  onCommit: (v: number) => void;
  label: string;
  disabled?: boolean;
}) {
  const [v, setV] = useState(value);
  const track = useRef<HTMLDivElement>(null);
  const drag = useRef<{ id: number; x: number; start: number } | null>(null);
  const timer = useRef<number | undefined>(undefined);

  useEffect(() => {
    if (!drag.current) setV(value);
  }, [value]);

  const clampV = (n: number) => {
    const s = Math.max(1, step);
    return Math.min(max, Math.max(min, min + Math.round((n - min) / s) * s));
  };
  const pct = max === min ? 0 : ((v - min) / (max - min)) * 100;

  const commitSoon = (n: number) => {
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => onCommit(n), 150);
  };

  const onDown = (e: React.PointerEvent<HTMLDivElement>) => {
    if (disabled) return;
    e.stopPropagation();
    e.currentTarget.setPointerCapture(e.pointerId);
    drag.current = { id: e.pointerId, x: e.clientX, start: v };
  };

  const onMove = (e: React.PointerEvent<HTMLDivElement>) => {
    const d = drag.current;
    if (!d || d.id !== e.pointerId || !track.current) return;
    const width = track.current.getBoundingClientRect().width || 1;
    const n = clampV(d.start + ((e.clientX - d.x) / width) * (max - min));
    if (n !== v) {
      setV(n);
      commitSoon(n);
    }
  };

  const onUp = (e: React.PointerEvent<HTMLDivElement>) => {
    if (drag.current?.id === e.pointerId) drag.current = null;
  };

  const onKey = (e: React.KeyboardEvent) => {
    const steps: Record<string, number> = { ArrowRight: 1, ArrowUp: 1, ArrowLeft: -1, ArrowDown: -1, PageUp: 5, PageDown: -5 };
    const stepSize = step;
    const dir = steps[e.key];
    if (dir === undefined || disabled) return;
    e.preventDefault();
    const n = clampV(v + dir * Math.max(1, stepSize));
    setV(n);
    commitSoon(n);
  };

  return (
    <div className={`relative flex h-11 w-full items-center ${disabled ? "opacity-40" : ""}`} style={{ touchAction: "pan-y" }}>
      <div ref={track} className="relative h-2.5 w-full rounded-full bg-surface2">
        <div className="absolute inset-y-0 left-0 rounded-full bg-accent" style={{ width: `${pct}%` }} />
        <div
          role="slider"
          tabIndex={disabled ? -1 : 0}
          aria-label={label}
          aria-valuemin={min}
          aria-valuemax={max}
          aria-valuenow={v}
          aria-disabled={disabled}
          onKeyDown={onKey}
          onPointerDown={onDown}
          onPointerMove={onMove}
          onPointerUp={onUp}
          onPointerCancel={onUp}
          className="absolute top-1/2 flex h-11 w-11 -translate-x-1/2 -translate-y-1/2 cursor-grab items-center justify-center active:cursor-grabbing"
          style={{ left: `${pct}%`, touchAction: "none" }}
        >
          <span className="h-7 w-7 rounded-full border-2 border-accent bg-surface shadow" />
        </div>
      </div>
    </div>
  );
}

export function Dialog({ open, title, onClose, children }: { open: boolean; title: string; onClose: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  const { t } = useT();

  useEffect(() => {
    const d = ref.current;
    if (!d) return;
    if (open && !d.open) d.showModal();
    if (!open && d.open) d.close();
  }, [open]);

  return (
    <dialog
      ref={ref}
      onClose={onClose}
      onClick={(e) => e.target === ref.current && onClose()}
      className="m-auto w-[min(32rem,calc(100vw-2rem))] rounded-card border border-line bg-surface p-0 text-text backdrop:bg-black/50"
    >
      {open && (
        <div className="p-5">
          <header className="mb-4 flex items-center justify-between gap-3">
            <h2 className="text-lg font-semibold">{title}</h2>
            <IconButton label={t("close")} onClick={onClose}>
              <X size={18} />
            </IconButton>
          </header>
          {children}
        </div>
      )}
    </dialog>
  );
}

// Toasts for errors and confirmations.
type Toast = { id: number; text: string; kind: "ok" | "error" };
let toasts: Toast[] = [];
const toastListeners = new Set<(t: Toast[]) => void>();
let nextId = 1;

export function toast(text: string, kind: "ok" | "error" = "ok") {
  const item = { id: nextId++, text, kind };
  toasts = [...toasts, item];
  toastListeners.forEach((l) => l(toasts));
  setTimeout(() => {
    toasts = toasts.filter((x) => x.id !== item.id);
    toastListeners.forEach((l) => l(toasts));
  }, kind === "error" ? 6000 : 2500);
}

export function Toasts() {
  const [list, setList] = useState<Toast[]>(toasts);
  useEffect(() => {
    toastListeners.add(setList);
    return () => {
      toastListeners.delete(setList);
    };
  }, []);
  return (
    <div aria-live="polite" className="pointer-events-none fixed inset-x-0 bottom-4 z-50 flex flex-col items-center gap-2 px-4">
      {list.map((x) => (
        <div
          key={x.id}
          className={`pointer-events-auto max-w-md rounded-tile px-4 py-3 text-sm shadow-lg ${
            x.kind === "error" ? "bg-danger text-white" : "bg-text text-bg"
          }`}
        >
          {x.text}
        </div>
      ))}
    </div>
  );
}

// run wraps an async action with error toasts.
export async function run<T>(fn: () => Promise<T>): Promise<T | undefined> {
  try {
    return await fn();
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), "error");
    return undefined;
  }
}

export function StationLogo({ src, name, size = 48 }: { src?: string; name: string; size?: number }) {
  const [failed, setFailed] = useState(false);
  useEffect(() => setFailed(false), [src]);
  const initials = name
    .replace(/[^\p{L}\p{N} ]/gu, "")
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((w) => w[0]?.toUpperCase())
    .join("");
  return (
    <div
      className="flex shrink-0 items-center justify-center overflow-hidden rounded-tile bg-accent-soft font-semibold text-accent"
      style={{ width: size, height: size, fontSize: size * 0.34 }}
    >
      {src && !failed ? (
        <img src={src} alt="" className="h-full w-full object-contain" loading="lazy" onError={() => setFailed(true)} />
      ) : (
        <span aria-hidden>{initials || "♪"}</span>
      )}
    </div>
  );
}

export function Badge({ tone = "muted", children }: { tone?: "ok" | "warn" | "danger" | "muted" | "accent"; children: ReactNode }) {
  const map = {
    ok: "bg-ok/15 text-ok",
    warn: "bg-warn/15 text-warn",
    danger: "bg-danger/15 text-danger",
    muted: "bg-surface2 text-muted",
    accent: "bg-accent-soft text-accent",
  };
  return <span className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-semibold ${map[tone]}`}>{children}</span>;
}

export function Empty({ children }: { children: ReactNode }) {
  return <p className="rounded-tile bg-surface2/60 px-4 py-6 text-center text-sm text-muted">{children}</p>;
}
