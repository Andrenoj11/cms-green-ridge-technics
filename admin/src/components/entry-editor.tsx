import { useEffect, useMemo, useRef, useState } from "react";
import { Link, useBlocker, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, CloudUpload, EyeOff, FlaskConical, RotateCcw, Save, Trash2 } from "lucide-react";
import { ApiError, api, qk, schemaQuery } from "../lib/api";
import type { Collection, Data, Entry } from "../lib/types";
import { cn, emptyData, formatDate, localeNames, localeShort, missingTranslations, slugify, localizedText } from "../lib/utils";
import { Fields, type FormCtx } from "./fields";
import { Badge, Button, Card, ConfirmModal, FormField, Input, Modal, SiteBadges, useToast } from "./ui";

type Site = "development" | "production";
type Action = "save" | "delete" | `publish-${Site}` | `unpublish-${Site | "all"}` | `discard-${Site}`;
type Dialog = "delete" | "unpublish" | "discard" | "publish";
const siteLabel = { development: "Development", production: "Production" };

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
  const [confirm, setConfirm] = useState<Dialog | null>(null);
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
      qc.invalidateQueries({ queryKey: qk.release }),
    ]);
  };

  const mutation = useMutation({
    mutationFn: async (action: Action): Promise<Entry | null> => {
      const body = { slug, data };
      if (isNew) {
        const created = await api.post<Entry>(`/api/collections/${collection.key}/entries`, body);
        if (action.startsWith("publish-")) return api.post<Entry>(`/api/entries/${created.id}/publish?target=${action.slice(8)}`, body).catch(async e => {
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
        case "delete": await api.del(`/api/entries/${entry!.id}`); return null;
      }
      const [verb, target] = action.split("-");
      return api.post<Entry>(`/api/entries/${entry!.id}/${verb}?target=${target}`, verb === "publish" ? body : undefined);
    },
    onSuccess: async (saved, action) => {
      setErrors({});
      setConfirm(null);
      const messages: Record<Action, string> = {
        save: "Draft tersimpan.", delete: "Entri dihapus.",
        "publish-development": "Dipublish ke Development. Production tidak berubah.",
        "publish-production": "Dipublish ke Production dan Development.",
        "unpublish-development": "Ditarik dari Development.", "unpublish-production": "Ditarik dari Production.",
        "unpublish-all": "Ditarik dari kedua situs.",
        "discard-development": "Draft kembali ke versi Development.", "discard-production": "Draft kembali ke versi Production.",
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
  // Undo goes back to the closest version: development first, then production.
  const undoTo: Site | null = entry?.devStatus === "changed" ? "development" : entry?.status === "changed" ? "production" : null;
  const onDev = !!entry && entry.devStatus !== "draft";
  const onLive = !!entry && entry.status !== "draft";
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
          {entry && <SiteBadges status={entry.status} devStatus={entry.devStatus} />}
          {dirty && <Badge tone="amber">Belum disimpan</Badge>}
        </div>
        {isSingleton && collection.description && <p className="mt-1 text-sm text-muted">{collection.description}</p>}
        {entry && (
          <p className="mt-1 text-xs text-muted">
            Diubah {formatDate(entry.updatedAt)}{entry.updatedBy && ` oleh ${entry.updatedBy}`}
            {entry.publishedAt && <> · Di Production sejak {formatDate(entry.publishedAt)}{entry.publishedBy && ` oleh ${entry.publishedBy}`}</>}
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
            {undoTo && (
              <Button variant="ghost" size="sm" onClick={() => setConfirm("discard")} disabled={!!busy}><RotateCcw className="size-4" /> Batalkan perubahan</Button>
            )}
            {!isSingleton && (onDev || onLive) && (
              <Button variant="ghost" size="sm" onClick={() => setConfirm("unpublish")} disabled={!!busy}><EyeOff className="size-4" /> Tarik dari situs</Button>
            )}
            {!isSingleton && entry && (
              <Button variant="ghost" size="sm" className="text-red-700" onClick={() => setConfirm("delete")} disabled={!!busy}><Trash2 className="size-4" /> Hapus</Button>
            )}
            <Button variant="secondary" onClick={() => mutation.mutate("save")} loading={busy === "save"} disabled={!!busy || (!dirty && !isNew)} title="Ctrl/Cmd + S">
              <Save className="size-4" /> Simpan draft
            </Button>
            <Button variant="lime" onClick={() => mutation.mutate("publish-development")} loading={busy === "publish-development"} disabled={!!busy || (!dirty && entry?.devStatus === "published")}>
              <FlaskConical className="size-4" /> Publish ke Development
            </Button>
            <Button variant="primary" onClick={() => setConfirm("publish")} disabled={!!busy || (!dirty && entry?.status === "published" && entry.devStatus === "published")}>
              <CloudUpload className="size-4" /> Publish ke Production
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
        message={<>Entri <strong>{title}</strong> akan dihapus permanen{(onDev || onLive) && <> dan hilang dari <strong>{[onDev && "Development", onLive && "Production"].filter(Boolean).join(" dan ")}</strong></>}. Tindakan ini tidak bisa dibatalkan.</>}
        onConfirm={() => mutation.mutate("delete")} onClose={() => setConfirm(null)}
      />
      <ConfirmModal
        open={confirm === "publish"} title="Publish ke Production?" confirmLabel="Publish ke Production" loading={busy === "publish-production"}
        message={<><strong>{title}</strong> akan langsung tampil di situs utama yang dilihat pengunjung, dan juga di Development.</>}
        onConfirm={() => mutation.mutate("publish-production")} onClose={() => setConfirm(null)}
      />
      <Modal open={confirm === "unpublish"} onClose={() => setConfirm(null)} title="Tarik dari situs mana?">
        <p className="mb-4 text-sm">Data <strong>{title}</strong> tetap tersimpan di CMS sebagai draft.</p>
        <div className="flex flex-col gap-2">
          {onDev && <Button variant="secondary" loading={busy === "unpublish-development"} disabled={!!busy} onClick={() => mutation.mutate("unpublish-development")}>{onLive ? "Development saja" : "Tarik dari Development"}</Button>}
          {onLive && <Button variant="secondary" loading={busy === "unpublish-production"} disabled={!!busy} onClick={() => mutation.mutate("unpublish-production")}>{onDev ? "Production saja" : "Tarik dari Production"}</Button>}
          {onDev && onLive && <Button variant="danger" loading={busy === "unpublish-all"} disabled={!!busy} onClick={() => mutation.mutate("unpublish-all")}>Development dan Production</Button>}
        </div>
      </Modal>
      {undoTo && (
        <ConfirmModal
          open={confirm === "discard"} danger title="Batalkan perubahan draft?" confirmLabel={`Kembalikan ke versi ${siteLabel[undoTo]}`} loading={busy === `discard-${undoTo}`}
          message={`Perubahan yang belum dipublish akan dibuang, dan isi kembali seperti versi di ${siteLabel[undoTo]}.`}
          onConfirm={() => mutation.mutate(`discard-${undoTo}`)} onClose={() => setConfirm(null)}
        />
      )}
    </div>
  );
}
