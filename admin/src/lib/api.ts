import { queryOptions } from "@tanstack/react-query";
import type { AuditEntry, Dashboard, Entry, EntrySummary, Media, PendingRelease, Schema, User } from "./types";

export class ApiError extends Error {
  status: number;
  fields: Record<string, string>;
  usedBy: unknown;
  constructor(status: number, message: string, fields: Record<string, string> = {}, usedBy?: unknown) {
    super(message);
    this.status = status;
    this.fields = fields;
    this.usedBy = usedBy;
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const init: RequestInit = { method, credentials: "same-origin", headers: {} };
  if (body instanceof FormData) init.body = body;
  else if (body !== undefined) {
    init.body = JSON.stringify(body);
    (init.headers as Record<string, string>)["Content-Type"] = "application/json";
  }
  let res: Response;
  try {
    res = await fetch(path, init);
  } catch {
    throw new ApiError(0, "Tidak dapat terhubung ke server. Periksa koneksi Anda.");
  }
  if (res.status === 204) return undefined as T;
  const json = await res.json().catch(() => ({}));
  if (!res.ok) {
    if (res.status === 401 && !path.startsWith("/api/auth/")) onUnauthorized?.();
    throw new ApiError(res.status, json.error ?? `Permintaan gagal (${res.status}).`, json.fields ?? {}, json.usedBy);
  }
  return json as T;
}

let onUnauthorized: (() => void) | undefined;
export const setUnauthorizedHandler = (fn: () => void) => { onUnauthorized = fn; };

export const api = {
  get: <T>(path: string) => request<T>("GET", path),
  post: <T>(path: string, body?: unknown) => request<T>("POST", path, body),
  put: <T>(path: string, body?: unknown) => request<T>("PUT", path, body),
  patch: <T>(path: string, body?: unknown) => request<T>("PATCH", path, body),
  del: <T = void>(path: string) => request<T>("DELETE", path),
};

export const qk = {
  me: ["me"] as const,
  schema: ["schema"] as const,
  dashboard: ["dashboard"] as const,
  entries: (collection: string) => ["entries", collection] as const,
  entry: (id: number) => ["entry", id] as const,
  singleton: (collection: string) => ["singleton", collection] as const,
  media: (q: string, type: MediaType) => ["media", type, q] as const,
  users: ["users"] as const,
  release: ["release"] as const,
};

export const meQuery = queryOptions({
  queryKey: qk.me,
  queryFn: async () => {
    try {
      return await api.get<User>("/api/auth/me");
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) return null;
      throw e;
    }
  },
  staleTime: 5 * 60_000,
});

export const schemaQuery = queryOptions({ queryKey: qk.schema, queryFn: () => api.get<Schema>("/api/schema"), staleTime: Infinity });
export const dashboardQuery = queryOptions({ queryKey: qk.dashboard, queryFn: () => api.get<Dashboard>("/api/dashboard") });
export const entriesQuery = (c: string) => queryOptions({ queryKey: qk.entries(c), queryFn: () => api.get<EntrySummary[]>(`/api/collections/${c}/entries`) });
export const entryQuery = (id: number) => queryOptions({ queryKey: qk.entry(id), queryFn: () => api.get<Entry>(`/api/entries/${id}`) });
export const singletonQuery = (c: string) => queryOptions({ queryKey: qk.singleton(c), queryFn: () => api.get<Entry>(`/api/singletons/${c}`) });
export type MediaType = "" | "image" | "pdf";
export const mediaQuery = (q: string, type: MediaType = "") => queryOptions({
  queryKey: qk.media(q, type),
  queryFn: () => api.get<{ items: Media[]; total: number }>(`/api/media?limit=200&type=${type}&q=${encodeURIComponent(q)}`),
});
export const releaseQuery = queryOptions({ queryKey: qk.release, queryFn: () => api.get<PendingRelease>("/api/release"), staleTime: 0 });
export const usersQuery = queryOptions({ queryKey: qk.users, queryFn: () => api.get<User[]>("/api/users") });
export const auditPage = (before: number) => api.get<AuditEntry[]>(`/api/audit?before=${before}`);

export function uploadMedia(file: File) {
  const form = new FormData();
  form.append("file", file);
  return api.post<Media>("/api/media", form);
}
