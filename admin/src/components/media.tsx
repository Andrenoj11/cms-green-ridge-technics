import { useRef, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { FileText, Search, Upload } from "lucide-react";
import { ApiError, mediaQuery, uploadMedia, type MediaType } from "../lib/api";
import type { Media } from "../lib/types";
import { cn, formatBytes } from "../lib/utils";
import { Button, ErrorState, Input, Modal, Spinner, useToast } from "./ui";

const IMAGES = "image/jpeg,image/png,image/webp,image/gif";
const accepts: Record<MediaType, string> = { "": `${IMAGES},application/pdf`, image: IMAGES, pdf: "application/pdf" };
const hints: Record<MediaType, string> = {
  "": "JPG, PNG, WebP, GIF, atau PDF · maks. 15 MB · gambar otomatis diperkecil & dikompres",
  image: "JPG, PNG, WebP, GIF · maks. 15 MB · otomatis diperkecil & dikompres",
  pdf: "PDF · maks. 15 MB · disimpan apa adanya, jadi tutup dulu data pribadi di dalamnya",
};
const nouns: Record<MediaType, string> = { "": "file", image: "gambar", pdf: "PDF" };
export const isPdf = (m: Media) => m.mime === "application/pdf";

export function useUploader(type: MediaType, onUploaded?: (m: Media) => void) {
  const qc = useQueryClient();
  const toast = useToast();
  const [busy, setBusy] = useState(0);
  const upload = async (files: FileList | File[]) => {
    const list = Array.from(files).filter(f => accepts[type].split(",").includes(f.type));
    if (!list.length) {
      toast("error", type === "pdf" ? "Pilih file PDF." : `Pilih file gambar (JPG, PNG, WebP, atau GIF)${type ? "" : " atau PDF"}.`);
      return;
    }
    setBusy(n => n + list.length);
    for (const file of list) {
      try {
        const m = await uploadMedia(file);
        onUploaded?.(m);
        toast("success", `${file.name} diunggah.`);
      } catch (e) {
        toast("error", `${file.name}: ${e instanceof ApiError ? e.message : "gagal diunggah."}`);
      } finally {
        setBusy(n => n - 1);
      }
    }
    await qc.invalidateQueries({ queryKey: ["media"] });
  };
  return { upload, busy };
}

export function UploadZone({ onUploaded, compact, type = "" }: { onUploaded?: (m: Media) => void; compact?: boolean; type?: MediaType }) {
  const input = useRef<HTMLInputElement>(null);
  const [over, setOver] = useState(false);
  const { upload, busy } = useUploader(type, onUploaded);
  return (
    <div
      onDragOver={e => { e.preventDefault(); setOver(true); }}
      onDragLeave={() => setOver(false)}
      onDrop={e => { e.preventDefault(); setOver(false); void upload(e.dataTransfer.files); }}
      className={cn("flex flex-col items-center justify-center gap-2 rounded-xl border-2 border-dashed text-center transition-colors", compact ? "p-4" : "p-8", over ? "border-forest bg-lime/20" : "border-line bg-white")}
    >
      <Upload className="size-6 text-muted" aria-hidden />
      <p className="text-sm text-ink">{busy > 0 ? `Mengunggah ${busy} file…` : `Tarik & lepas ${nouns[type]} ke sini, atau`}</p>
      <Button size="sm" variant="secondary" loading={busy > 0} onClick={() => input.current?.click()}>Pilih file</Button>
      <p className="text-xs text-muted">{hints[type]}</p>
      <input ref={input} type="file" accept={accepts[type]} multiple className="hidden" onChange={e => { if (e.target.files) void upload(e.target.files); e.target.value = ""; }} />
    </div>
  );
}

export function MediaGrid({ items, onPick, selectedId }: { items: Media[]; onPick: (m: Media) => void; selectedId?: number }) {
  if (!items.length) return <p className="py-10 text-center text-sm text-muted">Belum ada file.</p>;
  return (
    <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5">
      {items.map(m => (
        <li key={m.id}>
          <button type="button" onClick={() => onPick(m)} className={cn("group w-full overflow-hidden rounded-xl border bg-white text-left transition hover:shadow-md", selectedId === m.id ? "border-forest ring-2 ring-forest" : "border-line")}>
            <div className="aspect-[4/3] overflow-hidden bg-paper">
              {isPdf(m)
                ? <div className="flex size-full flex-col items-center justify-center gap-1 text-forest"><FileText className="size-9" aria-hidden /><span className="text-[11px] font-semibold">PDF</span></div>
                : <img src={m.url} alt={m.alt?.id ?? ""} loading="lazy" className="size-full object-cover transition group-hover:scale-[1.02]" />}
            </div>
            <div className="px-2.5 py-2">
              <p className="truncate text-xs font-medium text-ink" title={m.filename}>{m.filename}</p>
              <p className="text-[11px] text-muted">{!isPdf(m) && `${m.width}×${m.height} · `}{formatBytes(m.size)}</p>
            </div>
          </button>
        </li>
      ))}
    </ul>
  );
}

export function MediaPicker({ type, open, onClose, onSelect }: { type: "image" | "pdf"; open: boolean; onClose: () => void; onSelect: (m: Media) => void }) {
  const [q, setQ] = useState("");
  const query = useQuery({ ...mediaQuery(q, type), enabled: open });
  return (
    <Modal open={open} onClose={onClose} title={`Pilih ${nouns[type]}`} size="xl">
      <div className="space-y-4">
        <UploadZone compact type={type} onUploaded={onSelect} />
        <div className="relative">
          <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted" aria-hidden />
          <Input className="pl-9" placeholder="Cari nama file atau teks alt…" value={q} onChange={e => setQ(e.target.value)} aria-label="Cari media" />
        </div>
        {query.isPending ? <Spinner /> : query.isError ? <ErrorState error={query.error} onRetry={() => query.refetch()} /> : <MediaGrid items={query.data.items} onPick={onSelect} />}
      </div>
    </Modal>
  );
}
