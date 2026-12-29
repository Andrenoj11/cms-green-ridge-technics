import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowDownUp, CheckCircle2, CloudUpload, ImageIcon } from "lucide-react";
import { ApiError, api, qk, releaseQuery, schemaQuery } from "../lib/api";
import type { PendingEntry } from "../lib/types";
import { formatDate } from "../lib/utils";
import { Badge, Button, Card, ConfirmModal, ErrorState, PageHeader, Spinner, useToast } from "../components/ui";

const changes = {
  new: { label: "Baru", tone: "green" },
  changed: { label: "Berubah", tone: "amber" },
  removed: { label: "Akan ditarik dari Production", tone: "red" },
} as const;

/** Everything that differs between the two sites, with a choice of what goes to production. */
export function ReleasePage() {
  const { data: schema } = useQuery(schemaQuery);
  const q = useQuery(releaseQuery);
  const qc = useQueryClient();
  const toast = useToast();
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [confirm, setConfirm] = useState(false);

  const entries = q.data?.entries ?? [];
  const orders = q.data?.orders ?? [];
  const keys = [...entries.map(e => `e${e.id}`), ...orders.map(o => `o${o.collection}`)];
  const chosen = keys.filter(k => picked.has(k));
  const toggle = (k: string) => setPicked(p => {
    const next = new Set(p);
    if (!next.delete(k)) next.add(k);
    return next;
  });

  const release = useMutation({
    mutationFn: () => api.post("/api/release", {
      entries: entries.filter(e => picked.has(`e${e.id}`)).map(e => ({ id: e.id, devAt: e.devAt })),
      orders: orders.filter(o => picked.has(`o${o.collection}`)).map(o => o.collection),
    }),
    onSuccess: () => {
      toast("success", "Berhasil dirilis ke Production.");
      setPicked(new Set());
    },
    onError: e => toast("error", e instanceof ApiError ? e.message : "Terjadi kesalahan."),
    onSettled: async () => {
      setConfirm(false);
      await Promise.all([qk.release, qk.dashboard, ["entries"], ["entry"], ["singleton"]].map(queryKey => qc.invalidateQueries({ queryKey })));
    },
  });

  const groups = new Map<string, PendingEntry[]>();
  for (const e of entries) groups.set(e.label, [...(groups.get(e.label) ?? []), e]);
  const removed = entries.filter(e => e.change === "removed" && picked.has(`e${e.id}`)).length;

  return (
    <div>
      <PageHeader
        title="Rilis ke Production"
        description="Konten di Development yang berbeda dari situs utama. Pilih yang sudah dicek, lalu rilis bersamaan."
        actions={keys.length > 0 && (
          <Button onClick={() => setConfirm(true)} disabled={chosen.length === 0}><CloudUpload className="size-4" /> Rilis {chosen.length > 0 && `${chosen.length} perubahan`}</Button>
        )}
      />
      {q.isPending ? <Spinner /> : q.isError ? <ErrorState error={q.error} onRetry={() => q.refetch()} /> : keys.length === 0 ? (
        <Card className="flex flex-col items-center gap-3 py-16 text-center">
          <CheckCircle2 className="size-8 text-emerald-600" aria-hidden />
          <p className="text-sm text-muted">Development dan Production sudah sama.</p>
        </Card>
      ) : (
        <div className="space-y-6">
          <label className="flex items-center gap-3 px-4 text-sm font-medium">
            <input type="checkbox" className="size-4 accent-forest" checked={chosen.length === keys.length} onChange={e => setPicked(new Set(e.target.checked ? keys : []))} />
            Pilih semua ({keys.length})
          </label>
          {[...groups].map(([label, items]) => (
            <section key={label}>
              <h2 className="mb-2 text-sm font-semibold uppercase tracking-wider text-muted">{label}</h2>
              <Card>
                <ul className="divide-y divide-line">
                  {items.map(e => {
                    const singleton = schema!.collections.find(c => c.key === e.collection)?.kind === "singleton";
                    return (
                      <li key={e.id} className="flex items-center gap-3 px-4 py-3">
                        <input type="checkbox" className="size-4 shrink-0 accent-forest" checked={picked.has(`e${e.id}`)} onChange={() => toggle(`e${e.id}`)} aria-label={`Pilih ${e.title}`} />
                        {!singleton && (
                          <span className="flex size-12 shrink-0 items-center justify-center overflow-hidden rounded-lg bg-paper ring-1 ring-line">
                            {/^https?:\/\//.test(e.image) ? <img src={e.image} alt="" className="size-full object-cover" loading="lazy" /> : <ImageIcon className="size-5 text-muted/50" />}
                          </span>
                        )}
                        <div className="min-w-0 flex-1">
                          <Link
                            to={singleton ? "/s/$collection" : "/c/$collection/$id"}
                            params={{ collection: e.collection, id: String(e.id) } as never}
                            className="block truncate font-medium hover:text-forest hover:underline"
                          >{e.title}</Link>
                          {e.devAt && <p className="text-xs text-muted">Di Development sejak {formatDate(e.devAt)}</p>}
                        </div>
                        <Badge tone={changes[e.change].tone}>{changes[e.change].label}</Badge>
                      </li>
                    );
                  })}
                </ul>
              </Card>
            </section>
          ))}
          {orders.length > 0 && (
            <section>
              <h2 className="mb-2 text-sm font-semibold uppercase tracking-wider text-muted">Urutan</h2>
              <Card>
                <ul className="divide-y divide-line">
                  {orders.map(o => (
                    <li key={o.collection}>
                      <label className="flex items-center gap-3 px-4 py-3">
                        <input type="checkbox" className="size-4 accent-forest" checked={picked.has(`o${o.collection}`)} onChange={() => toggle(`o${o.collection}`)} />
                        <ArrowDownUp className="size-4 text-muted" aria-hidden /> <span className="font-medium">Urutan {o.label}</span>
                      </label>
                    </li>
                  ))}
                </ul>
              </Card>
            </section>
          )}
        </div>
      )}
      <ConfirmModal
        open={confirm} title="Rilis ke Production?" confirmLabel="Rilis ke Production" loading={release.isPending}
        message={<><strong>{chosen.length} perubahan</strong> akan langsung tampil di situs utama yang dilihat pengunjung.{removed > 0 && <> {removed} di antaranya akan <strong>ditarik</strong> dari situs utama.</>}</>}
        onConfirm={() => release.mutate()} onClose={() => setConfirm(false)}
      />
    </div>
  );
}
