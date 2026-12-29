import { useId, useState } from "react";
import { ArrowDown, ArrowUp, ChevronDown, ChevronRight, ExternalLink, FileText, ImageIcon, Plus, Trash2 } from "lucide-react";
import type { Data, Field, Localized } from "../lib/types";
import { cn, emptyValue, isLocalizedText, localeShort, localizedText } from "../lib/utils";
import { Button, FormField, Input, Select, Textarea } from "./ui";
import { MediaPicker } from "./media";

export interface FormCtx {
  locale: string;
  locales: string[];
  defaultLocale: string;
  errors: Record<string, string>;
}

const errorUnder = (errors: Record<string, string>, path: string) =>
  Object.keys(errors).some(k => k === path || k.startsWith(path + "."));

export function Fields({ fields, value, onChange, path, ctx }: { fields: Field[]; value: Data; onChange: (v: Data) => void; path: string; ctx: FormCtx }) {
  return (
    <div className="space-y-5">
      {fields.map(f => (
        <FieldEditor
          key={f.key}
          field={f}
          value={value?.[f.key]}
          onChange={v => onChange({ ...value, [f.key]: v })}
          path={path ? `${path}.${f.key}` : f.key}
          ctx={ctx}
        />
      ))}
    </div>
  );
}

export function FieldEditor({ field, value, onChange, path, ctx, label }: { field: Field; value: unknown; onChange: (v: unknown) => void; path: string; ctx: FormCtx; label?: string }) {
  const id = useId();
  const title = label ?? field.label;

  if (isLocalizedText(field)) {
    const m = (value ?? {}) as Localized;
    const loc = ctx.locale;
    const err = ctx.errors[`${path}.${loc}`] ?? ctx.errors[path];
    const otherErr = !err && errorUnder(ctx.errors, path) ? "Ada isian yang perlu diperbaiki di bahasa lain." : undefined;
    const ref = loc !== ctx.defaultLocale ? m[ctx.defaultLocale] : "";
    const props = {
      id, value: m[loc] ?? "", invalid: !!err,
      dir: loc === "ar" ? "rtl" : "ltr", lang: loc,
      onChange: (e: { target: { value: string } }) => onChange({ ...m, [loc]: e.target.value }),
    } as const;
    return (
      <FormField label={<>{title} <span className="ml-1 rounded bg-paper px-1.5 py-0.5 text-[10px] font-semibold text-muted ring-1 ring-line">{localeShort[loc] ?? loc}</span></>} required={field.required && loc === ctx.defaultLocale} error={err ?? otherErr} help={field.help} htmlFor={id}>
        {field.type === "textarea" ? <Textarea {...props} /> : <Input {...props} />}
        {ref && (
          <p className="line-clamp-2 text-xs text-muted" title={ref}><span className="font-semibold">ID:</span> {ref}</p>
        )}
      </FormField>
    );
  }

  const err = ctx.errors[path];
  switch (field.type) {
    case "string":
    case "date":
      return (
        <FormField label={title} required={field.required} error={err} help={field.help} htmlFor={id}>
          <Input id={id} type={field.type === "date" ? "date" : field.format === "email" ? "email" : field.format === "url" ? "url" : "text"} value={(value as string) ?? ""} invalid={!!err} onChange={e => onChange(e.target.value)} />
        </FormField>
      );
    case "textarea":
      return (
        <FormField label={title} required={field.required} error={err} help={field.help} htmlFor={id}>
          <Textarea id={id} value={(value as string) ?? ""} invalid={!!err} onChange={e => onChange(e.target.value)} />
        </FormField>
      );
    case "number":
      return (
        <FormField label={title} required={field.required} error={err} help={field.help} htmlFor={id}>
          <Input id={id} type="number" inputMode="numeric" className="max-w-40" min={field.min} max={field.max} step={field.integer ? 1 : "any"} value={value === null || value === undefined ? "" : String(value)} invalid={!!err}
            onChange={e => onChange(e.target.value === "" ? null : Number(e.target.value))} />
        </FormField>
      );
    case "select":
      return (
        <FormField label={title} required={field.required} error={err} help={field.help} htmlFor={id}>
          <Select id={id} className="max-w-sm" value={(value as string) ?? ""} invalid={!!err} onChange={e => onChange(e.target.value)}>
            <option value="">— Pilih —</option>
            {field.options?.map(o => <option key={o.value} value={o.value}>{o.label}</option>)}
          </Select>
        </FormField>
      );
    case "boolean":
      return (
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" className="size-4 accent-forest" checked={!!value} onChange={e => onChange(e.target.checked)} /> {title}
        </label>
      );
    case "image":
      return (
        <FormField label={title} required={field.required} error={err} help={field.help}>
          <ImageInput value={(value as string) ?? ""} onChange={onChange} invalid={!!err} />
        </FormField>
      );
    case "file":
      return (
        <FormField label={title} required={field.required} error={err} help={field.help}>
          <FileInput value={(value as string) ?? ""} onChange={onChange} invalid={!!err} />
        </FormField>
      );
    case "group":
      return (
        <fieldset className={cn("rounded-xl border p-4", errorUnder(ctx.errors, path) ? "border-red-300" : "border-line")}>
          <legend className="px-1 text-sm font-semibold text-ink">{title}</legend>
          <Fields fields={field.fields ?? []} value={(value as Data) ?? {}} onChange={onChange} path={path} ctx={ctx} />
        </fieldset>
      );
    case "list":
      return <ListEditor field={field} value={(value as unknown[]) ?? []} onChange={onChange} path={path} ctx={ctx} />;
  }
}

function ImageInput({ value, onChange, invalid }: { value: string; onChange: (v: string) => void; invalid?: boolean }) {
  const [open, setOpen] = useState(false);
  const previewable = /^https?:\/\//.test(value);
  return (
    <div className={cn("flex items-center gap-4 rounded-xl border bg-white p-3", invalid ? "border-red-400" : "border-line")}>
      <div className="flex size-24 shrink-0 items-center justify-center overflow-hidden rounded-lg bg-paper ring-1 ring-line">
        {value && previewable ? <img src={value} alt="" className="size-full object-cover" /> : <ImageIcon className="size-7 text-muted/60" aria-hidden />}
      </div>
      <div className="min-w-0 flex-1 space-y-2">
        <p className="truncate text-xs text-muted" title={value}>{value ? value.split("/").pop() : "Belum ada gambar"}</p>
        {value && !previewable && <p className="text-xs text-amber-700">Gambar lama dari situs (bukan dari Media). Ganti agar tersimpan di storage.</p>}
        <div className="flex gap-2">
          <Button size="sm" variant="secondary" onClick={() => setOpen(true)}>{value ? "Ganti gambar" : "Pilih gambar"}</Button>
          {value && <Button size="sm" variant="ghost" onClick={() => onChange("")}>Hapus</Button>}
        </div>
      </div>
      <MediaPicker type="image" open={open} onClose={() => setOpen(false)} onSelect={m => { onChange(m.url); setOpen(false); }} />
    </div>
  );
}

function FileInput({ value, onChange, invalid }: { value: string; onChange: (v: string) => void; invalid?: boolean }) {
  const [open, setOpen] = useState(false);
  return (
    <div className={cn("flex items-center gap-4 rounded-xl border bg-white p-3", invalid ? "border-red-400" : "border-line")}>
      <div className="flex size-14 shrink-0 items-center justify-center rounded-lg bg-paper ring-1 ring-line">
        <FileText className={cn("size-6", value ? "text-forest" : "text-muted/60")} aria-hidden />
      </div>
      <div className="min-w-0 flex-1 space-y-2">
        <p className="truncate text-xs text-muted" title={value}>{value ? value.split("/").pop() : "Belum ada PDF"}</p>
        <div className="flex flex-wrap items-center gap-2">
          <Button size="sm" variant="secondary" onClick={() => setOpen(true)}>{value ? "Ganti PDF" : "Pilih PDF"}</Button>
          {value && <Button size="sm" variant="ghost" onClick={() => onChange("")}>Hapus</Button>}
          {value && <a href={value} target="_blank" rel="noopener noreferrer" className="inline-flex items-center gap-1 text-xs text-forest underline">Buka PDF <ExternalLink className="size-3" aria-hidden /></a>}
        </div>
      </div>
      <MediaPicker type="pdf" open={open} onClose={() => setOpen(false)} onSelect={m => { onChange(m.url); setOpen(false); }} />
    </div>
  );
}

function ListEditor({ field, value, onChange, path, ctx }: { field: Field; value: unknown[]; onChange: (v: unknown[]) => void; path: string; ctx: FormCtx }) {
  const of = field.of!;
  const isGroup = of.type === "group";
  const [collapsed, setCollapsed] = useState<Record<number, boolean>>({});
  const err = ctx.errors[path];
  const limit = field.maxItems ?? 100;

  const move = (i: number, d: number) => {
    const next = [...value];
    [next[i], next[i + d]] = [next[i + d], next[i]];
    onChange(next);
  };
  const remove = (i: number) => onChange(value.filter((_, j) => j !== i));
  const update = (i: number, v: unknown) => onChange(value.map((x, j) => (j === i ? v : x)));

  const itemTitle = (item: unknown, i: number) => {
    if (!isGroup || !field.itemLabel) return `${of.label} ${i + 1}`;
    const t = localizedText((item as Data)?.[field.itemLabel], ctx.locale, ctx.defaultLocale);
    return t || `${of.label} ${i + 1}`;
  };

  const controls = (i: number) => (
    <div className="flex shrink-0 items-center">
      <button type="button" className="rounded p-1.5 text-muted hover:bg-black/5 disabled:opacity-30" disabled={i === 0} onClick={() => move(i, -1)} aria-label="Naikkan"><ArrowUp className="size-4" /></button>
      <button type="button" className="rounded p-1.5 text-muted hover:bg-black/5 disabled:opacity-30" disabled={i === value.length - 1} onClick={() => move(i, 1)} aria-label="Turunkan"><ArrowDown className="size-4" /></button>
      <button type="button" className="rounded p-1.5 text-red-600 hover:bg-red-50" onClick={() => remove(i)} aria-label="Hapus item"><Trash2 className="size-4" /></button>
    </div>
  );

  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between">
        <span className="text-sm font-medium text-ink">{field.label} <span className="font-normal text-muted">({value.length})</span></span>
      </div>
      {err && <p className="text-xs text-red-600" role="alert">{err}</p>}
      <div className="space-y-2">
        {value.map((item, i) => {
          const itemPath = `${path}.${i}`;
          const hasErr = errorUnder(ctx.errors, itemPath);
          if (isGroup) {
            const isCollapsed = collapsed[i];
            return (
              <div key={i} className={cn("rounded-xl border bg-white", hasErr ? "border-red-300" : "border-line")}>
                <div className="flex items-center gap-2 px-3 py-2">
                  <button type="button" className="flex min-w-0 flex-1 items-center gap-2 text-left text-sm font-medium" onClick={() => setCollapsed(c => ({ ...c, [i]: !c[i] }))} aria-expanded={!isCollapsed}>
                    {isCollapsed ? <ChevronRight className="size-4 shrink-0 text-muted" /> : <ChevronDown className="size-4 shrink-0 text-muted" />}
                    <span className="truncate">{itemTitle(item, i)}</span>
                  </button>
                  {controls(i)}
                </div>
                {!isCollapsed && (
                  <div className="border-t border-line p-4">
                    <Fields fields={of.fields ?? []} value={(item as Data) ?? {}} onChange={v => update(i, v)} path={itemPath} ctx={ctx} />
                  </div>
                )}
              </div>
            );
          }
          return (
            <div key={i} className="flex items-start gap-2">
              <span className="mt-2.5 w-6 shrink-0 text-right text-xs tabular-nums text-muted">{i + 1}.</span>
              <div className="min-w-0 flex-1"><InlineItem field={of} value={item} onChange={v => update(i, v)} path={itemPath} ctx={ctx} /></div>
              <div className="mt-1">{controls(i)}</div>
            </div>
          );
        })}
      </div>
      {value.length < limit && (
        <Button size="sm" variant="secondary" onClick={() => onChange([...value, emptyValue(of, ctx.locales)])}>
          <Plus className="size-4" /> Tambah {of.label.toLowerCase()}
        </Button>
      )}
    </div>
  );
}

/** A compact list item without its own label. */
function InlineItem({ field, value, onChange, path, ctx }: { field: Field; value: unknown; onChange: (v: unknown) => void; path: string; ctx: FormCtx }) {
  const loc = ctx.locale;
  if (isLocalizedText(field)) {
    const m = (value ?? {}) as Localized;
    const err = ctx.errors[`${path}.${loc}`];
    const otherErr = !err && errorUnder(ctx.errors, path);
    const props = { value: m[loc] ?? "", invalid: !!err || otherErr, dir: loc === "ar" ? "rtl" : "ltr", lang: loc, "aria-label": `${field.label} (${localeShort[loc]})`, onChange: (e: { target: { value: string } }) => onChange({ ...m, [loc]: e.target.value }) } as const;
    const ref = loc !== ctx.defaultLocale ? m[ctx.defaultLocale] : "";
    return (
      <div className="space-y-1">
        {field.type === "textarea" ? <Textarea rows={2} {...props} /> : <Input {...props} />}
        {ref && <p className="line-clamp-1 text-xs text-muted" title={ref}><span className="font-semibold">ID:</span> {ref}</p>}
        {(err || otherErr) && <p className="text-xs text-red-600">{err ?? "Periksa bahasa lain."}</p>}
      </div>
    );
  }
  const err = ctx.errors[path];
  return (
    <div className="space-y-1">
      {field.type === "textarea"
        ? <Textarea rows={2} value={(value as string) ?? ""} invalid={!!err} onChange={e => onChange(e.target.value)} aria-label={field.label} />
        : <Input value={(value as string) ?? ""} invalid={!!err} onChange={e => onChange(e.target.value)} aria-label={field.label} />}
      {err && <p className="text-xs text-red-600">{err}</p>}
    </div>
  );
}
