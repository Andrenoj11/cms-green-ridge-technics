import type { Data, EntryStatus, Field, Localized } from "./types";

export const cn = (...classes: (string | false | null | undefined)[]) => classes.filter(Boolean).join(" ");

export const localeNames: Record<string, string> = { id: "Indonesia", en: "English", ar: "العربية", zh: "中文" };
export const localeShort: Record<string, string> = { id: "ID", en: "EN", ar: "AR", zh: "ZH" };

const dateFmt = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" });
export const formatDate = (iso?: string | null) => (iso ? dateFmt.format(new Date(iso)) : "—");

export function formatBytes(n: number) {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(0)} KB`;
  return `${(n / 1024 / 1024).toFixed(1)} MB`;
}

export function slugify(s: string) {
  return s
    .normalize("NFKD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 80)
    .replace(/-+$/, "");
}

export const statusInfo: Record<EntryStatus, { label: string; tone: "gray" | "green" | "amber" }> = {
  draft: { label: "Draft", tone: "gray" },
  published: { label: "Tayang", tone: "green" },
  changed: { label: "Ada perubahan belum tayang", tone: "amber" },
};

export function emptyValue(field: Field, locales: string[]): unknown {
  if (field.localized && (field.type === "string" || field.type === "textarea")) {
    return Object.fromEntries(locales.map(l => [l, ""]));
  }
  switch (field.type) {
    case "number": return null;
    case "boolean": return false;
    case "list": return [];
    case "group": return emptyData(field.fields ?? [], locales);
    default: return "";
  }
}

export function emptyData(fields: Field[], locales: string[]): Data {
  return Object.fromEntries(fields.map(f => [f.key, emptyValue(f, locales)]));
}

export const isLocalizedText = (f: Field) => !!f.localized && (f.type === "string" || f.type === "textarea");

export function localizedText(v: unknown, locale: string, fallback = "id"): string {
  const m = (v ?? {}) as Localized;
  if (typeof v === "string") return v;
  return m[locale] || m[fallback] || "";
}

/** Counts localized fields that are empty for each locale, but filled in the default locale. */
export function missingTranslations(fields: Field[], data: Data, locales: string[], def: string): Record<string, number> {
  const counts: Record<string, number> = Object.fromEntries(locales.map(l => [l, 0]));
  const walk = (f: Field, v: unknown) => {
    if (isLocalizedText(f)) {
      const m = (v ?? {}) as Localized;
      for (const l of locales) if (l !== def && (m[def] ?? "").trim() && !(m[l] ?? "").trim()) counts[l]++;
      if (f.required && !(m[def] ?? "").trim()) counts[def]++;
      return;
    }
    if (f.type === "group") for (const sub of f.fields ?? []) walk(sub, (v as Data | undefined)?.[sub.key]);
    if (f.type === "list" && f.of) for (const item of (v as unknown[]) ?? []) walk(f.of, item);
  };
  for (const f of fields) walk(f, data[f.key]);
  return counts;
}
