import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { CheckCircle2, CircleAlert, FileText, Images } from "lucide-react";
import { dashboardQuery, meQuery, schemaQuery } from "../lib/api";
import { formatDate } from "../lib/utils";
import { collectionIcons } from "../components/layout";
import { Badge, Card, ErrorState, PageHeader, Spinner } from "../components/ui";
import { actionLabel } from "./audit";

export function DashboardPage() {
  const { data: schema } = useQuery(schemaQuery);
  const { data: me } = useQuery(meQuery);
  const q = useQuery(dashboardQuery);
  if (q.isPending) return <Spinner />;
  if (q.isError) return <ErrorState error={q.error} onRetry={() => q.refetch()} />;
  const d = q.data;
  const pending = d.collections.reduce((n, c) => n + c.draft + c.changed, 0);

  return (
    <div className="space-y-8">
      <PageHeader title={`Halo, ${me?.name?.split(" ")[0] ?? ""}`} description="Ringkasan konten website Green Ridge Technics." />

      <div className="grid gap-4 sm:grid-cols-3">
        <Card className="p-5">
          <p className="text-sm text-muted">Belum tayang</p>
          <p className="mt-1 text-3xl font-semibold">{pending}</p>
          <p className="mt-1 text-xs text-muted">draft atau perubahan yang belum dipublish</p>
        </Card>
        <Card className="p-5">
          <p className="text-sm text-muted">Media</p>
          <p className="mt-1 text-3xl font-semibold">{d.mediaCount}</p>
          <p className="mt-1 text-xs text-muted">gambar di storage {d.storage === "r2" ? "Cloudflare R2" : "lokal"}</p>
        </Card>
        <Card className="p-5">
          <p className="text-sm text-muted">Sinkron ke website</p>
          {!d.revalidate.configured ? (
            <p className="mt-2 flex items-center gap-2 text-sm text-amber-700"><CircleAlert className="size-4" /> Belum dikonfigurasi</p>
          ) : d.revalidate.lastError ? (
            <p className="mt-2 flex items-start gap-2 text-sm text-red-700"><CircleAlert className="mt-0.5 size-4 shrink-0" /> Gagal: {d.revalidate.lastError}</p>
          ) : (
            <p className="mt-2 flex items-center gap-2 text-sm text-emerald-700"><CheckCircle2 className="size-4" /> {d.revalidate.lastOk ? `Terakhir ${formatDate(d.revalidate.lastOk)}` : "Siap"}</p>
          )}
          <p className="mt-1 text-xs text-muted">situs diperbarui otomatis setelah publish</p>
        </Card>
      </div>

      <section>
        <h2 className="mb-3 text-sm font-semibold uppercase tracking-wider text-muted">Konten</h2>
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {schema!.collections.map(c => {
            const st = d.collections.find(x => x.key === c.key);
            const Icon = collectionIcons[c.icon] ?? FileText;
            const to = c.kind === "singleton" ? "/s/$collection" : "/c/$collection";
            return (
              <Link key={c.key} to={to} params={{ collection: c.key }} className="group">
                <Card className="flex h-full items-start gap-3 p-4 transition group-hover:border-forest/40 group-hover:shadow-sm">
                  <span className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-paper text-forest ring-1 ring-line"><Icon className="size-4" /></span>
                  <div className="min-w-0 flex-1">
                    <p className="font-medium">{c.label}</p>
                    <div className="mt-1 flex flex-wrap gap-1.5">
                      {c.kind === "collection" && <Badge>{st?.total ?? 0} entri</Badge>}
                      {st && st.changed > 0 && <Badge tone="amber">{st.changed} berubah</Badge>}
                      {st && st.draft > 0 && <Badge>{st.draft} draft</Badge>}
                      {c.kind === "singleton" && st?.total === 0 && <Badge tone="amber">Belum diisi</Badge>}
                    </div>
                  </div>
                </Card>
              </Link>
            );
          })}
          <Link to="/media" className="group">
            <Card className="flex h-full items-center gap-3 p-4 transition group-hover:border-forest/40 group-hover:shadow-sm">
              <span className="flex size-9 items-center justify-center rounded-lg bg-paper text-forest ring-1 ring-line"><Images className="size-4" /></span>
              <p className="font-medium">Media</p>
            </Card>
          </Link>
        </div>
      </section>

      {d.recent && d.recent.length > 0 && (
        <section>
          <div className="mb-3 flex items-center justify-between">
            <h2 className="text-sm font-semibold uppercase tracking-wider text-muted">Aktivitas terbaru</h2>
            <Link to="/audit" className="text-sm text-forest hover:underline">Lihat semua</Link>
          </div>
          <Card>
            <ul className="divide-y divide-line">
              {d.recent.map(a => (
                <li key={a.id} className="flex flex-wrap items-baseline justify-between gap-2 px-4 py-3 text-sm">
                  <span><strong className="font-medium">{a.userName}</strong> {actionLabel(a.action)} <span className="text-muted">{a.target}</span></span>
                  <span className="text-xs text-muted">{formatDate(a.createdAt)}</span>
                </li>
              ))}
            </ul>
          </Card>
        </section>
      )}
    </div>
  );
}
