export type Locale = string;
export type Localized = Record<Locale, string>;

export type FieldType = "string" | "textarea" | "number" | "date" | "select" | "image" | "file" | "boolean" | "list" | "group";

export interface Field {
  key: string;
  label: string;
  type: FieldType;
  localized?: boolean;
  required?: boolean;
  help?: string;
  format?: "email" | "url";
  options?: { value: string; label: string }[];
  integer?: boolean;
  min?: number;
  max?: number;
  maxItems?: number;
  of?: Field;
  fields?: Field[];
  itemLabel?: string;
}

export interface Collection {
  key: string;
  label: string;
  kind: "collection" | "singleton";
  icon: string;
  description?: string;
  hasSlug?: boolean;
  slugHelp?: string;
  titleField?: string;
  imageField?: string;
  fields: Field[];
}

export interface Schema {
  locales: Locale[];
  defaultLocale: Locale;
  collections: Collection[];
}

export type Role = "admin" | "editor";

export interface User {
  id: number;
  email: string;
  name: string;
  role: Role;
  active: boolean;
  createdAt: string;
  lastLoginAt: string | null;
}

export type EntryStatus = "draft" | "published" | "changed";
export type Data = Record<string, unknown>;

export interface Entry {
  id: number;
  collection: string;
  slug: string;
  position: number;
  data: Data;
  /** Draft compared with production. */
  status: EntryStatus;
  /** Draft compared with the development site. */
  devStatus: EntryStatus;
  /** Development and production differ. */
  pending: boolean;
  createdAt: string;
  updatedAt: string;
  publishedAt: string | null;
  updatedBy: string;
  publishedBy: string;
}

export interface EntrySummary {
  id: number;
  slug: string;
  title: string;
  image: string;
  /** Draft compared with production. */
  status: EntryStatus;
  /** Draft compared with the development site. */
  devStatus: EntryStatus;
  /** Development and production differ. */
  pending: boolean;
  position: number;
  updatedAt: string;
  updatedBy: string;
  publishedAt: string | null;
  expired?: boolean;
}

export interface Media {
  id: number;
  url: string;
  filename: string;
  mime: string;
  size: number;
  width: number;
  height: number;
  alt: Localized;
  createdAt: string;
  createdBy: string;
}

export interface AuditEntry {
  id: number;
  userId: number | null;
  userName: string;
  action: string;
  target: string;
  detail: string;
  createdAt: string;
}

export interface SyncStatus {
  configured: boolean;
  lastOk: string | null;
  lastError: string;
  lastTried: string | null;
}

export interface PendingEntry {
  id: number;
  collection: string;
  label: string;
  title: string;
  image: string;
  change: "new" | "changed" | "removed";
  devAt: string | null;
}

export interface PendingRelease {
  entries: PendingEntry[];
  orders: { collection: string; label: string }[];
}

export interface Dashboard {
  collections: { key: string; total: number; published: number; draft: number; changed: number }[];
  mediaCount: number;
  storage: string;
  pending: number;
  revalidate: SyncStatus;
  development: SyncStatus;
  developmentEnabled: boolean;
  recent: AuditEntry[] | null;
}

export interface MediaUsage {
  id: number;
  collection: string;
  label: string;
  title: string;
}
