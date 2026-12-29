import { useInfiniteQuery } from "@tanstack/react-query";
import { auditPage } from "../lib/api";
import { formatDate } from "../lib/utils";
import { Button, Card, ErrorState, PageHeader, Spinner } from "../components/ui";

const labels: Record<string, string> = {
  login: "login",
  "password.change": "mengganti password",
  "entry.create": "membuat",
  "entry.save": "menyimpan draft",
  "entry.publish": "mempublish",
  "entry.unpublish": "menarik dari situs",
  "entry.release": "merilis ke Production",
  "entry.discard": "membatalkan perubahan",
  "entry.delete": "menghapus",
  "entry.reorder": "mengubah urutan",
  "media.upload": "mengunggah",
  "media.update": "mengubah alt",
  "media.delete": "menghapus gambar",
  "user.create": "membuat pengguna",
  "user.update": "mengubah pengguna",
  "user.delete": "menghapus pengguna",
  "user.bootstrap": "membuat admin pertama",
  seed: "mengimpor konten awal",
  import: "mengimpor",
};
export const actionLabel = (a: string) => labels[a] ?? a;

export function AuditPage() {
  const q = useInfiniteQuery({
    queryKey: ["audit"],
    queryFn: ({ pageParam }) => auditPage(pageParam),
    initialPageParam: 0,
    getNextPageParam: last => (last.length === 50 ? last[last.length - 1].id : undefined),
  });
  return (
    <div>
      <PageHeader title="Log aktivitas" description="Siapa mengubah apa, dan kapan." />
      {q.isPending ? <Spinner /> : q.isError ? <ErrorState error={q.error} onRetry={() => q.refetch()} /> : (
        <>
          <Card>
            <ul className="divide-y divide-line">
              {q.data.pages.flat().map(a => (
                <li key={a.id} className="flex flex-wrap items-baseline justify-between gap-2 px-4 py-3 text-sm">
                  <span>
                    <strong className="font-medium">{a.userName}</strong> {actionLabel(a.action)} <span className="text-muted">{a.target}</span>
                    {a.detail && <span className="ml-1 text-xs text-muted">({a.detail})</span>}
                  </span>
                  <span className="text-xs text-muted">{formatDate(a.createdAt)}</span>
                </li>
              ))}
            </ul>
          </Card>
          {q.hasNextPage && <div className="mt-4 text-center"><Button variant="secondary" loading={q.isFetchingNextPage} onClick={() => q.fetchNextPage()}>Muat lebih banyak</Button></div>}
        </>
      )}
    </div>
  );
}
