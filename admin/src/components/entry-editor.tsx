import { useEffect, useMemo, useRef, useState } from "react";
import { Link, useBlocker, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, CloudUpload, EyeOff, RotateCcw, Save, Trash2 } from "lucide-react";
import { ApiError, api, qk, schemaQuery } from "../lib/api";
import type { Collection, Data, Entry } from "../lib/types";
import { cn, emptyData, formatDate, localeNames, localeShort, missingTranslations, slugify, statusInfo, localizedText } from "../lib/utils";
import { Fields, type FormCtx } from "./fields";
import { Badge, Button, Card, ConfirmModal, FormField, Input, useToast } from "./ui";

type Action = "save" | "publish" | "unpublish" | "discard" | "delete";

export function EntryEditor({ collection, entry }: { collection: Collection; entry: Entry | null }) {
  const { data: schema } = useQuery(schemaQuery);
  const locales = schema!.locales;
  const defaultLocale = schema!.defaultLocale;
  const isNew = entry === null;
  const isSingleton = collection.kind === "singleton";

  const initial = useMemo(() => ({
    slug: entry?.slug ?? "",
    data: { ...emptyData(collection.fields, locales), ...(entry?.data ?? {}) } as Data,
  }), [entry, collection, locales]);

  const [slug, setSlug] = useState(initial.slug);
  const [slugTouched, setSlugTouched] = useState(!isNew);
  const [data, setData] = useState<Data>(initial.data);
  const [baseline, setBaseline] = useState(() => JSON.stringify(initial));
  const [locale, setLocale] = useState(defaultLocale);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [confirm, setConfirm] = useState<Action | null>(null);
  const skipBlock = useRef(false);

  // Reset the form when another entry is loaded or the server returns a new version.
  useEffect(() => {
    setSlug(initial.slug);
    setData(initial.data);
    setBaseline(JSON.stringify(initial));
    setErrors({});
  }, [initial]);

  const dirty = JSON.stringify({ slug, data }) !== baseline;
  const qc = useQueryClient();
  const toast = useToast();
  const navigate = useNavigate();

  useBlocker({
    shouldBlockFn: () => {
      if (!dirty || skipBlock.current) return false;
      return !window.confirm("Ada perubahan yang belum disimpan. Tinggalkan halaman ini?");
    },
    enableBeforeUnload: () => dirty && !skipBlock.current,
  });

  const title = localizedText(collection.titleField ? data[collection.titleField] : "", defaultLocale) || (isNew ? `${collection.label} baru` : collection.label);

  // Suggest a slug from the title for new entries until the user edits it.
  useEffect(() => {
    if (collection.hasSlug && !slugTouched && collection.titleField) {
      setSlug(slugify(localizedText(data[collection.titleField], defaultLocale, "en")));
    }
  }, [data, slugTouched, collection, defaultLocale]);

  const afterChange = async (saved?: Entry) => {
    if (saved) qc.setQueryData(qk.entry(saved.id), saved);
    if (saved && isSingleton) qc.setQueryData(qk.singleton(collection.key), saved);
    await Promise.all([
      qc.invalidateQueries({ queryKey: qk.entries(collection.key) }),
      qc.invalidateQueries({ queryKey: qk.dashboard }),
    ]);
  };

  const mutation = useMutation({
    mutationFn: async (action: Action): Promise<Entry | null> => {
      const body = { slug, data };
      if (isNew) {
        const created = await api.post<Entry>(`/api/collections/${collection.key}/entries`, body);
        if (action === "publish") return api.post<Entry>(`/api/entries/${created.id}/publish`, body).catch(async e => {
          // Created as draft but could not be published: open it so the user can fix the errors.
          await afterChange(created);
          skipBlock.current = true;
          await navigate({ to: "/c/$collection/$id", params: { collection: collection.key, id: String(created.id) }, replace: true });
          skipBlock.current = false;
          throw e;
        });
        return created;
      }
      switch (action) {
        case "save": return api.put<Entry>(`/api/entries/${entry!.id}`, body);
        case "publish": return api.post<Entry>(`/api/entries/${entry!.id}/publish`, body);
        case "unpublish": return api.post<Entry>(`/api/entries/${entry!.id}/unpublish`);
        case "discard": return api.post<Entry>(`/api/entries/${entry!.id}/discard`);
        case "delete": await api.del(`/api/entries/${entry!.id}`); return null;
      }
    },
    onSuccess: async (saved, action) => {
      setErrors({});
      setConfirm(null);
      const messages: Record<Action, string> = {
        save: "Draft tersimpan.", publish: "Berhasil dipublish. Situs akan diperbarui dalam beberapa detik.",
        unpublish: "Entri ditarik dari situs.", discard: "Perubahan draft dibatalkan.", delete: "Entri dihapus.",
      };
      toast("success", messages[action]);
      await afterChange(saved ?? undefined);
      if (action === "delete" || isNew) {
        skipBlock.current = true;
        if (action === "delete") await navigate({ to: "/c/$collection", params: { collection: collection.key } });
        else await navigate({ to: "/c/$collection/$id", params: { collection: collection.key, id: String(saved!.id) }, replace: true });
        skipBlock.current = false;
      }
    },
    onError: (e: unknown) => {
      setConfirm(null);
      if (e instanceof ApiError) {
        setErrors(e.fields);
        const bad = Object.keys(e.fields).map(k => k.split(".").pop()!).find(l => locales.includes(l));
        if (bad && !Object.keys(e.fields).some(k => k.endsWith(`.${locale}`))) setLocale(bad);
        toast("error", e.message);
      } else toast("error", "Terjadi kesalahan.");
    },
  });

  // Ctrl/Cmd+S saves the draft.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "s") {
        e.preventDefault();
        if (!mutation.isPending) mutation.mutate("save");
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [mutation]);

  const missing = missingTranslations(collection.fields, data, locales, defaultLocale);
  const errorLocales = new Set(Object.keys(errors).map(k => k.split(".").pop()!).filter(l => locales.includes(l)));
  const ctx: FormCtx = { locale, locales, defaultLocale, errors };
  const status = entry ? statusInfo[entry.status] : null;
  const busy = mutation.isPending ? mutation.variables : null;

  return (
    <div>
      <div className="mb-4">
        {!isSingleton && (
          <Link to="/c/$collection" params={{ collection: collection.key }} className="mb-3 inline-flex items-center gap-1.5 text-sm text-muted hover:text-ink">
            <ArrowLeft className="size-4" /> {collection.label}
          </Link>
        )}
        <div className="flex flex-wrap items-center gap-3">
          <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
          {status && <Badge tone={status.tone}>{status.label}</Badge>}
          {dirty && <Badge tone="amber">Belum disimpan</Badge>}
        </div>
        {isSingleton && collection.description && <p className="mt-1 text-sm text-muted">{collection.description}</p>}
        {entry && (
          <p className="mt-1 text-xs text-muted">
            Diubah {formatDate(entry.updatedAt)}{entry.updatedBy && ` oleh ${entry.updatedBy}`}
            {entry.publishedAt && <> · Tayang sejak {formatDate(entry.publishedAt)}{entry.publishedBy && ` oleh ${entry.publishedBy}`}</>}
          </p>
        )}
      </div>

      <div className="sticky top-14 z-20 -mx-4 mb-6 border-y border-line bg-paper/95 px-4 py-3 backdrop-blur sm:-mx-6 sm:px-6 lg:top-0 lg:-mx-10 lg:px-10">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div role="tablist" aria-label="Bahasa" className="flex gap-1 rounded-lg bg-white p-1 ring-1 ring-line">
            {locales.map(l => (
              <button
                key={l}
                role="tab"
                type="button"
                aria-selected={locale === l}
                title={localeNames[l]}
                onClick={() => setLocale(l)}
                className={cn("relative rounded-md px-3 py-1.5 text-xs font-semibold transition-colors", locale === l ? "bg-forest text-white" : "text-muted hover:bg-paper")}
              >
                {localeShort[l] ?? l}
                {errorLocales.has(l) ? (
                  <span className="absolute -right-1 -top-1 size-2.5 rounded-full bg-red-500 ring-2 ring-white" aria-label="ada kesalahan" />
                ) : missing[l] > 0 ? (
                  <span className="absolute -right-1.5 -top-1.5 min-w-4 rounded-full bg-amber-400 px-1 text-[10px] leading-4 text-ink ring-2 ring-white" title={`${missing[l]} teks belum diterjemahkan`}>{missing[l]}</span>
                ) : null}
              </button>
            ))}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {entry?.status === "changed" && (
              <Button variant="ghost" size="sm" onClick={() => setConfirm("discard")} disabled={!!busy}><RotateCcw className="size-4" /> Batalkan perubahan</Button>
            )}
            {!isSingleton && entry && entry.status !== "draft" && (
              <Button variant="ghost" size="sm" onClick={() => setConfirm("unpublish")} disabled={!!busy}><EyeOff className="size-4" /> Unpublish</Button>
            )}
            {!isSingleton && entry && (
              <Button variant="ghost" size="sm" className="text-red-700" onClick={() => setConfirm("delete")} disabled={!!busy}><Trash2 className="size-4" /> Hapus</Button>
            )}
            <Button variant="secondary" onClick={() => mutation.mutate("save")} loading={busy === "save"} disabled={!!busy || (!dirty && !isNew)} title="Ctrl/Cmd + S">
              <Save className="size-4" /> Simpan draft
            </Button>
            <Button variant="primary" onClick={() => mutation.mutate("publish")} loading={busy === "publish"} disabled={!!busy || (!dirty && entry?.status === "published")}>
              <CloudUpload className="size-4" /> Publish
            </Button>
          </div>
        </div>
        {locale !== defaultLocale && (
          <p className="mt-2 text-xs text-muted">Mengedit versi {localeNames[locale]}. Teks kosong otomatis memakai versi Bahasa Indonesia di situs.</p>
        )}
      </div>

      <div className="space-y-6">
        {collection.hasSlug && (
          <Card className="p-5">
            <FormField label="Slug (URL)" required error={errors.slug} help={collection.slugHelp} htmlFor="slug">
              <Input id="slug" value={slug} invalid={!!errors.slug} onChange={e => { setSlugTouched(true); setSlug(e.target.value.toLowerCase()); }} className="font-mono" spellCheck={false} />
            </FormField>
          </Card>
        )}
        <Card className="p-5 sm:p-6">
          <Fields fields={collection.fields} value={data} onChange={setData} path="" ctx={ctx} />
        </Card>
      </div>

      <ConfirmModal
        open={confirm === "delete"} danger title="Hapus entri?" confirmLabel="Hapus permanen" loading={busy === "delete"}
        message={<>Entri <strong>{title}</strong> akan dihapus permanen{entry?.status !== "draft" && " dan hilang dari situs"}. Tindakan ini tidak bisa dibatalkan.</>}
        onConfirm={() => mutation.mutate("delete")} onClose={() => setConfirm(null)}
      />
      <ConfirmModal
        open={confirm === "unpublish"} title="Tarik dari situs?" confirmLabel="Unpublish" loading={busy === "unpublish"}
        message={<>Entri <strong>{title}</strong> tidak akan tampil lagi di situs. Datanya tetap tersimpan sebagai draft.</>}
        onConfirm={() => mutation.mutate("unpublish")} onClose={() => setConfirm(null)}
      />
      <ConfirmModal
        open={confirm === "discard"} danger title="Batalkan perubahan draft?" confirmLabel="Kembalikan ke versi tayang" loading={busy === "discard"}
        message="Semua perubahan yang belum dipublish akan dibuang dan isi kembali seperti versi yang sedang tayang."
        onConfirm={() => mutation.mutate("discard")} onClose={() => setConfirm(null)}
      />
    </div>
  );
}
