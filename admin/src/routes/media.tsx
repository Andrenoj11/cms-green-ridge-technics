import { useEffect, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Copy, FileText, Search, Trash2 } from "lucide-react";
import { ApiError, api, mediaQuery, schemaQuery } from "../lib/api";
import type { Media, MediaUsage } from "../lib/types";
import { formatBytes, formatDate, localeNames } from "../lib/utils";
import { MediaGrid, UploadZone, isPdf } from "../components/media";
import { Button, ErrorState, FormField, Input, Modal, PageHeader, Spinner, useToast } from "../components/ui";

export function MediaPage() {
  const [q, setQ] = useState("");
  const [selected, setSelected] = useState<Media | null>(null);
  const query = useQuery(mediaQuery(q));
  return (
    <div className="space-y-6">
      <PageHeader title="Media" description="Semua gambar dan PDF website. Gambar otomatis diperkecil (maks. 2400 px), dikompres, dan metadata lokasinya dihapus. PDF disimpan apa adanya." />
      <UploadZone />
      <div className="relative max-w-md">
        <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted" aria-hidden />
        <Input className="pl-9" placeholder="Cari nama file atau teks alt…" value={q} onChange={e => setQ(e.target.value)} aria-label="Cari media" />
      </div>
      {query.isPending ? <Spinner /> : query.isError ? <ErrorState error={query.error} onRetry={() => query.refetch()} /> : (
        <>
          <p className="text-xs text-muted">{query.data.total} file</p>
          <MediaGrid items={query.data.items} onPick={setSelected} />
        </>
      )}
      <MediaDetail media={selected} onClose={() => setSelected(null)} />
    </div>
  );
}

function MediaDetail({ media, onClose }: { media: Media | null; onClose: () => void }) {
  const { data: schema } = useQuery(schemaQuery);
  const [alt, setAlt] = useState<Record<string, string>>({});
  const [usedBy, setUsedBy] = useState<MediaUsage[] | null>(null);
  const qc = useQueryClient();
  const toast = useToast();
  useEffect(() => { setAlt(media?.alt ?? {}); setUsedBy(null); }, [media]);

  const save = useMutation({
    mutationFn: () => api.patch<Media>(`/api/media/${media!.id}`, { alt }),
    onSuccess: async () => { toast("success", "Teks alt disimpan."); await qc.invalidateQueries({ queryKey: ["media"] }); onClose(); },
    onError: e => toast("error", e instanceof ApiError ? e.message : "Gagal menyimpan."),
  });
  const remove = useMutation({
    mutationFn: () => api.del(`/api/media/${media!.id}`),
    onSuccess: async () => { toast("success", "File dihapus."); await qc.invalidateQueries({ queryKey: ["media"] }); onClose(); },
    onError: e => {
      if (e instanceof ApiError && e.status === 409) setUsedBy(e.usedBy as MediaUsage[]);
      else toast("error", e instanceof ApiError ? e.message : "Gagal menghapus.");
    },
  });

  const copy = async () => {
    await navigator.clipboard.writeText(media!.url).then(() => toast("success", "URL disalin."), () => toast("error", "Tidak bisa menyalin."));
  };

  return (
    <Modal open={!!media} onClose={onClose} title="Detail file" size="lg" footer={media && <>
      <Button variant="danger" className="mr-auto" loading={remove.isPending} onClick={() => remove.mutate()}><Trash2 className="size-4" /> Hapus</Button>
      <Button variant="secondary" onClick={onClose}>Tutup</Button>
      {!isPdf(media) && <Button loading={save.isPending} onClick={() => save.mutate()}>Simpan alt</Button>}
    </>}>
      {media && (
        <div className="grid gap-5 md:grid-cols-[1fr_1fr]">
          <div className="space-y-3">
            {isPdf(media)
              ? <a href={media.url} target="_blank" rel="noopener noreferrer" className="flex aspect-[4/3] w-full flex-col items-center justify-center gap-2 rounded-lg bg-paper text-sm text-forest ring-1 ring-line hover:underline"><FileText className="size-12" aria-hidden />Buka PDF</a>
              : <img src={media.url} alt="" className="w-full rounded-lg bg-paper object-contain ring-1 ring-line" />}
            <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-xs">
              <dt className="text-muted">File</dt><dd className="truncate">{media.filename}</dd>
              <dt className="text-muted">Ukuran</dt><dd>{!isPdf(media) && `${media.width}×${media.height} · `}{formatBytes(media.size)}</dd>
              <dt className="text-muted">Diunggah</dt><dd>{formatDate(media.createdAt)}{media.createdBy && ` oleh ${media.createdBy}`}</dd>
            </dl>
            <Button size="sm" variant="secondary" onClick={copy}><Copy className="size-4" /> Salin URL</Button>
          </div>
          <div className="space-y-4">
            <p className="text-sm text-muted">{isPdf(media) ? "Nama dokumen yang tampil di situs diatur di entri yang memakainya." : "Teks alt dibaca mesin pencari dan pembaca layar. Jelaskan isi gambar secara singkat."}</p>
            {!isPdf(media) && schema!.locales.map(l => (
              <FormField key={l} label={`Alt (${localeNames[l]})`} htmlFor={`alt-${l}`}>
                <Input id={`alt-${l}`} dir={l === "ar" ? "rtl" : "ltr"} lang={l} maxLength={300} value={alt[l] ?? ""} onChange={e => setAlt(a => ({ ...a, [l]: e.target.value }))} />
              </FormField>
            ))}
            {usedBy && (
              <div className="rounded-lg bg-amber-50 p-3 text-sm text-amber-900 ring-1 ring-amber-200" role="alert">
                <p className="font-medium">File masih dipakai di:</p>
                <ul className="mt-1 list-disc pl-5">
                  {usedBy.map(u => (
                    <li key={u.id}>
                      <Link to={schema!.collections.find(c => c.key === u.collection)?.kind === "singleton" ? "/s/$collection" : "/c/$collection/$id"} params={{ collection: u.collection, id: String(u.id) }} onClick={onClose} className="underline">{u.label}: {u.title}</Link>
                    </li>
                  ))}
                </ul>
                <p className="mt-1 text-xs">Ganti filenya di sana (termasuk versi yang sudah tayang), lalu hapus lagi.</p>
              </div>
            )}
          </div>
        </div>
      )}
    </Modal>
  );
}
