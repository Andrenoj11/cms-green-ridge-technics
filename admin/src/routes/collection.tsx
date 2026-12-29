import { Link, useParams } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowDown, ArrowUp, ImageIcon, Plus } from "lucide-react";
import { ApiError, api, entriesQuery, entryQuery, qk, schemaQuery, singletonQuery } from "../lib/api";
import type { EntrySummary } from "../lib/types";
import { formatDate } from "../lib/utils";
import { EntryEditor } from "../components/entry-editor";
import { Badge, Button, Card, ErrorState, PageHeader, SiteBadges, Spinner, useToast } from "../components/ui";

function useCollection(key: string) {
  const { data: schema } = useQuery(schemaQuery);
  return schema!.collections.find(c => c.key === key);
}

export function CollectionPage() {
  const { collection: key } = useParams({ strict: false }) as { collection: string };
  const collection = useCollection(key);
  const q = useQuery({ ...entriesQuery(key), enabled: collection?.kind === "collection" });
  const qc = useQueryClient();
  const toast = useToast();

  const reorder = useMutation({
    mutationFn: (ids: number[]) => api.put(`/api/collections/${key}/order`, { ids }),
    onMutate: async ids => {
      await qc.cancelQueries({ queryKey: qk.entries(key) });
      const prev = qc.getQueryData<EntrySummary[]>(qk.entries(key));
      if (prev) qc.setQueryData(qk.entries(key), ids.map(id => prev.find(e => e.id === id)!));
      return { prev };
    },
    onError: (e, _ids, c) => {
      if (c?.prev) qc.setQueryData(qk.entries(key), c.prev);
      toast("error", e instanceof ApiError ? e.message : "Gagal mengubah urutan.");
    },
    onSuccess: () => {
      toast("success", "Urutan disimpan di Development.");
      void qc.invalidateQueries({ queryKey: qk.release });
    },
  });

  if (!collection || collection.kind !== "collection") return <ErrorState error={new Error("Koleksi tidak ditemukan.")} />;
  const move = (list: EntrySummary[], i: number, d: number) => {
    const ids = list.map(e => e.id);
    [ids[i], ids[i + d]] = [ids[i + d], ids[i]];
    reorder.mutate(ids);
  };

  return (
    <div>
      <PageHeader
        title={collection.label}
        description={collection.description}
        actions={<Link to="/c/$collection/$id" params={{ collection: key, id: "new" }}><Button><Plus className="size-4" /> Tambah</Button></Link>}
      />
      {q.isPending ? <Spinner /> : q.isError ? <ErrorState error={q.error} onRetry={() => q.refetch()} /> : q.data.length === 0 ? (
        <Card className="flex flex-col items-center gap-3 py-16 text-center">
          <p className="text-sm text-muted">Belum ada entri di {collection.label}.</p>
          <Link to="/c/$collection/$id" params={{ collection: key, id: "new" }}><Button variant="secondary"><Plus className="size-4" /> Buat entri pertama</Button></Link>
        </Card>
      ) : (
        <Card>
          <ul className="divide-y divide-line">
            {q.data.map((e, i) => {
              const preview = /^https?:\/\//.test(e.image);
              return (
                <li key={e.id} className="flex items-center gap-3 px-3 py-3 sm:px-4">
                  <div className="flex flex-col">
                    <button type="button" className="rounded p-1 text-muted hover:bg-black/5 disabled:opacity-25" disabled={i === 0 || reorder.isPending} onClick={() => move(q.data, i, -1)} aria-label={`Naikkan ${e.title}`}><ArrowUp className="size-3.5" /></button>
                    <button type="button" className="rounded p-1 text-muted hover:bg-black/5 disabled:opacity-25" disabled={i === q.data.length - 1 || reorder.isPending} onClick={() => move(q.data, i, 1)} aria-label={`Turunkan ${e.title}`}><ArrowDown className="size-3.5" /></button>
                  </div>
                  {collection.imageField && (
                    <div className="flex size-14 shrink-0 items-center justify-center overflow-hidden rounded-lg bg-paper ring-1 ring-line">
                      {e.image && preview ? <img src={e.image} alt="" className="size-full object-cover" loading="lazy" /> : <ImageIcon className="size-5 text-muted/50" />}
                    </div>
                  )}
                  <Link to="/c/$collection/$id" params={{ collection: key, id: String(e.id) }} className="min-w-0 flex-1 group">
                    <p className="truncate font-medium group-hover:text-forest group-hover:underline">{e.title || <span className="italic text-muted">Tanpa judul</span>}</p>
                    <p className="truncate text-xs text-muted">
                      {e.slug && <span className="font-mono">/{e.slug} · </span>}
                      Diubah {formatDate(e.updatedAt)}{e.updatedBy && ` oleh ${e.updatedBy}`}
                    </p>
                  </Link>
                  {e.expired && <Badge tone="red">Kedaluwarsa</Badge>}
                  <SiteBadges status={e.status} devStatus={e.devStatus} className="hidden justify-end sm:flex" />
                </li>
              );
            })}
          </ul>
        </Card>
      )}
      {q.data && q.data.length > 1 && <p className="mt-3 text-xs text-muted">Urutan ini langsung berlaku di Development. Untuk Production, terapkan lewat <Link to="/release" className="text-forest underline">Rilis ke Production</Link>.</p>}
    </div>
  );
}

export function EntryPage() {
  const { collection: key, id } = useParams({ strict: false }) as { collection: string; id: string };
  const collection = useCollection(key);
  const isNew = id === "new";
  const q = useQuery({ ...entryQuery(Number(id)), enabled: !isNew && Number(id) > 0 });
  if (!collection || collection.kind !== "collection") return <ErrorState error={new Error("Koleksi tidak ditemukan.")} />;
  if (isNew) return <EntryEditor key="new" collection={collection} entry={null} />;
  if (q.isPending) return <Spinner />;
  if (q.isError) return <ErrorState error={q.error} onRetry={() => q.refetch()} />;
  if (q.data.collection !== key) return <ErrorState error={new Error("Entri tidak ditemukan di koleksi ini.")} />;
  return <EntryEditor key={q.data.id} collection={collection} entry={q.data} />;
}

export function SingletonPage() {
  const { collection: key } = useParams({ strict: false }) as { collection: string };
  const collection = useCollection(key);
  const q = useQuery({ ...singletonQuery(key), enabled: collection?.kind === "singleton" });
  if (!collection || collection.kind !== "singleton") return <ErrorState error={new Error("Halaman tidak ditemukan.")} />;
  if (q.isPending) return <Spinner />;
  if (q.isError) return <ErrorState error={q.error} onRetry={() => q.refetch()} />;
  return <EntryEditor key={key} collection={collection} entry={q.data} />;
}
