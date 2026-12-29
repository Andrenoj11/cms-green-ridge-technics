import { createContext, useCallback, useContext, useEffect, useId, useRef, useState, type ButtonHTMLAttributes, type InputHTMLAttributes, type ReactNode, type SelectHTMLAttributes, type TextareaHTMLAttributes } from "react";
import { CheckCircle2, Loader2, TriangleAlert, X } from "lucide-react";
import type { EntryStatus } from "../lib/types";
import { cn, statusInfo } from "../lib/utils";

type ButtonVariant = "primary" | "secondary" | "ghost" | "danger" | "lime";
const buttonStyles: Record<ButtonVariant, string> = {
  primary: "bg-forest text-white hover:bg-forest-dark disabled:bg-forest/50",
  lime: "bg-lime text-forest-dark hover:bg-[#b9e47c] disabled:opacity-50",
  secondary: "bg-white text-ink border border-line hover:bg-paper disabled:opacity-50",
  ghost: "text-ink hover:bg-black/5 disabled:opacity-50",
  danger: "bg-white text-red-700 border border-red-200 hover:bg-red-50 disabled:opacity-50",
};

export function Button({ variant = "primary", size = "md", loading, className, children, disabled, ...props }: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: ButtonVariant; size?: "sm" | "md"; loading?: boolean }) {
  return (
    <button
      type="button"
      {...props}
      disabled={disabled || loading}
      className={cn(
        "inline-flex items-center justify-center gap-2 rounded-lg font-medium transition-colors disabled:cursor-not-allowed whitespace-nowrap",
        size === "sm" ? "h-8 px-3 text-sm" : "h-10 px-4 text-sm",
        buttonStyles[variant],
        className,
      )}
    >
      {loading && <Loader2 className="size-4 animate-spin" aria-hidden />}
      {children}
    </button>
  );
}

const inputBase = "w-full rounded-lg border bg-white px-3 text-sm text-ink placeholder:text-muted/70 transition-colors focus:outline-none focus:ring-2 focus:ring-forest/25 disabled:bg-paper";

export function Input({ invalid, className, ...props }: InputHTMLAttributes<HTMLInputElement> & { invalid?: boolean }) {
  return <input {...props} aria-invalid={invalid || undefined} className={cn(inputBase, "h-10", invalid ? "border-red-400" : "border-line focus:border-forest", className)} />;
}

export function Textarea({ invalid, className, ...props }: TextareaHTMLAttributes<HTMLTextAreaElement> & { invalid?: boolean }) {
  const ref = useRef<HTMLTextAreaElement>(null);
  // Grow with content so long paragraphs stay readable.
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(el.scrollHeight + 2, 520)}px`;
  }, [props.value]);
  return <textarea ref={ref} rows={3} {...props} aria-invalid={invalid || undefined} className={cn(inputBase, "py-2 leading-relaxed resize-y", invalid ? "border-red-400" : "border-line focus:border-forest", className)} />;
}

export function Select({ invalid, className, children, ...props }: SelectHTMLAttributes<HTMLSelectElement> & { invalid?: boolean }) {
  return <select {...props} aria-invalid={invalid || undefined} className={cn(inputBase, "h-10", invalid ? "border-red-400" : "border-line focus:border-forest", className)}>{children}</select>;
}

export function FormField({ label, help, error, required, children, htmlFor, aside }: { label: ReactNode; help?: ReactNode; error?: string; required?: boolean; children: ReactNode; htmlFor?: string; aside?: ReactNode }) {
  return (
    <div className="space-y-1.5">
      <div className="flex items-baseline justify-between gap-3">
        <label htmlFor={htmlFor} className="text-sm font-medium text-ink">
          {label}
          {required && <span className="ml-0.5 text-red-600" aria-hidden>*</span>}
        </label>
        {aside}
      </div>
      {children}
      {error ? <p className="text-xs text-red-600" role="alert">{error}</p> : help ? <p className="text-xs text-muted">{help}</p> : null}
    </div>
  );
}

const badgeTones = {
  gray: "bg-gray-100 text-gray-700",
  green: "bg-emerald-50 text-emerald-800 ring-1 ring-emerald-200",
  amber: "bg-amber-50 text-amber-800 ring-1 ring-amber-200",
  red: "bg-red-50 text-red-700 ring-1 ring-red-200",
  forest: "bg-forest text-lime",
};
export function Badge({ tone = "gray", children, className }: { tone?: keyof typeof badgeTones; children: ReactNode; className?: string }) {
  return <span className={cn("inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-xs font-medium", badgeTones[tone], className)}>{children}</span>;
}

/** Where an entry is live: one badge per site. */
export function SiteBadges({ status, devStatus, className }: { status: EntryStatus; devStatus: EntryStatus; className?: string }) {
  const dev = statusInfo[devStatus], live = statusInfo[status];
  return (
    <span className={cn("flex flex-wrap gap-1.5", className)}>
      <Badge tone={dev.tone}>Development: {dev.label}</Badge>
      <Badge tone={live.tone}>Production: {live.label}</Badge>
    </span>
  );
}

export function Card({ children, className }: { children: ReactNode; className?: string }) {
  return <div className={cn("rounded-xl border border-line bg-white", className)}>{children}</div>;
}

export function Spinner({ label = "Memuat…" }: { label?: string }) {
  return (
    <div className="flex items-center justify-center gap-2 py-16 text-sm text-muted" role="status">
      <Loader2 className="size-5 animate-spin" aria-hidden /> {label}
    </div>
  );
}

export function ErrorState({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  return (
    <div className="flex flex-col items-center gap-3 py-16 text-center" role="alert">
      <TriangleAlert className="size-8 text-amber-600" aria-hidden />
      <p className="text-sm text-ink">{error instanceof Error ? error.message : "Terjadi kesalahan."}</p>
      {onRetry && <Button variant="secondary" size="sm" onClick={onRetry}>Coba lagi</Button>}
    </div>
  );
}

export function PageHeader({ title, description, actions, children }: { title: ReactNode; description?: ReactNode; actions?: ReactNode; children?: ReactNode }) {
  return (
    <div className="mb-6 flex flex-wrap items-start justify-between gap-4">
      <div className="min-w-0">
        {children}
        <h1 className="text-2xl font-semibold tracking-tight text-ink">{title}</h1>
        {description && <p className="mt-1 max-w-2xl text-sm text-muted">{description}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
    </div>
  );
}

/** Accessible modal built on the native <dialog> element. */
export function Modal({ open, onClose, title, children, footer, size = "md" }: { open: boolean; onClose: () => void; title: ReactNode; children: ReactNode; footer?: ReactNode; size?: "md" | "lg" | "xl" }) {
  const ref = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    if (open && !el.open) el.showModal();
    if (!open && el.open) el.close();
  }, [open]);
  const width = size === "xl" ? "max-w-5xl" : size === "lg" ? "max-w-3xl" : "max-w-lg";
  return (
    <dialog
      ref={ref}
      aria-labelledby={titleId}
      onCancel={e => { e.preventDefault(); onClose(); }}
      onClick={e => { if (e.target === e.currentTarget) onClose(); }}
      className={cn("m-auto w-[calc(100%-2rem)] rounded-2xl bg-white p-0 text-ink shadow-2xl", width)}
    >
      {open && (
        <div className="flex max-h-[85vh] flex-col">
          <div className="flex items-center justify-between border-b border-line px-5 py-4">
            <h2 id={titleId} className="text-base font-semibold">{title}</h2>
            <button type="button" onClick={onClose} className="rounded-md p-1 text-muted hover:bg-black/5" aria-label="Tutup"><X className="size-5" /></button>
          </div>
          <div className="overflow-y-auto px-5 py-4">{children}</div>
          {footer && <div className="flex justify-end gap-2 border-t border-line px-5 py-3">{footer}</div>}
        </div>
      )}
    </dialog>
  );
}

export function ConfirmModal({ open, title, message, confirmLabel = "Ya, lanjutkan", danger, loading, onConfirm, onClose }: { open: boolean; title: string; message: ReactNode; confirmLabel?: string; danger?: boolean; loading?: boolean; onConfirm: () => void; onClose: () => void }) {
  return (
    <Modal open={open} onClose={onClose} title={title} footer={<>
      <Button variant="secondary" onClick={onClose}>Batal</Button>
      <Button variant={danger ? "danger" : "primary"} loading={loading} onClick={onConfirm} autoFocus>{confirmLabel}</Button>
    </>}>
      <div className="text-sm text-ink">{message}</div>
    </Modal>
  );
}

type Toast = { id: number; tone: "success" | "error"; message: string };
const ToastContext = createContext<(tone: Toast["tone"], message: string) => void>(() => {});
export const useToast = () => useContext(ToastContext);

export function ToastProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<Toast[]>([]);
  const push = useCallback((tone: Toast["tone"], message: string) => {
    const id = Date.now() + Math.random();
    setToasts(t => [...t.slice(-3), { id, tone, message }]);
    setTimeout(() => setToasts(t => t.filter(x => x.id !== id)), tone === "error" ? 7000 : 3500);
  }, []);
  return (
    <ToastContext.Provider value={push}>
      {children}
      <div className="pointer-events-none fixed bottom-4 right-4 z-50 flex w-80 flex-col gap-2" aria-live="polite">
        {toasts.map(t => (
          <div key={t.id} className={cn("pointer-events-auto flex items-start gap-2 rounded-xl px-4 py-3 text-sm shadow-lg", t.tone === "success" ? "bg-forest text-white" : "bg-red-700 text-white")}>
            {t.tone === "success" ? <CheckCircle2 className="mt-0.5 size-4 shrink-0 text-lime" /> : <TriangleAlert className="mt-0.5 size-4 shrink-0" />}
            <span>{t.message}</span>
          </div>
        ))}
      </div>
    </ToastContext.Provider>
  );
}
