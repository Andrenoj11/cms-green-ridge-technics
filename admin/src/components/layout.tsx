import { useState, type ReactNode } from "react";
import { Link, Outlet, useNavigate } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Award,
  Briefcase, Building2, FileText, Gauge, History, Home, Images, Info, KeyRound, LayoutDashboard, LogOut, Menu,
  Newspaper, Rocket, Settings, UsersRound, Wrench, X, type LucideIcon,
} from "lucide-react";
import { api, meQuery, schemaQuery } from "../lib/api";
import { cn } from "../lib/utils";
import { ErrorState, Spinner } from "./ui";

export const collectionIcons: Record<string, LucideIcon> = {
  award: Award, building: Building2, home: Home, info: Info, wrench: Wrench, newspaper: Newspaper, settings: Settings,
  briefcase: Briefcase, images: Images, gauge: Gauge, "file-text": FileText,
};

function NavItem({ to, params, icon: Icon, children, exact, onClick }: { to: string; params?: Record<string, string>; icon: LucideIcon; children: ReactNode; exact?: boolean; onClick?: () => void }) {
  return (
    <Link
      to={to}
      params={params as never}
      onClick={onClick}
      activeOptions={{ exact }}
      className="flex items-center gap-3 rounded-lg px-3 py-2 text-sm text-white/75 transition-colors hover:bg-white/10 hover:text-white"
      activeProps={{ className: "!bg-lime !text-forest-dark font-semibold" }}
    >
      <Icon className="size-4 shrink-0" aria-hidden />
      <span className="truncate">{children}</span>
    </Link>
  );
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="space-y-0.5">
      <p className="px-3 pb-1 pt-4 text-[11px] font-semibold uppercase tracking-wider text-white/40">{title}</p>
      {children}
    </div>
  );
}

export function AppShell() {
  const { data: me } = useQuery(meQuery);
  const schema = useQuery(schemaQuery);
  const [open, setOpen] = useState(false);
  const qc = useQueryClient();
  const navigate = useNavigate();
  const close = () => setOpen(false);

  const logout = async () => {
    await api.post("/api/auth/logout").catch(() => {});
    qc.clear();
    await navigate({ to: "/login" });
  };

  const singletons = schema.data?.collections.filter(c => c.kind === "singleton") ?? [];
  const collections = schema.data?.collections.filter(c => c.kind === "collection") ?? [];

  const sidebar = (
    <nav className="flex h-full flex-col bg-forest-dark px-3 py-4 text-white" aria-label="Navigasi utama">
      <div className="flex items-center gap-2 px-3 pb-2">
        <span className="flex size-8 items-center justify-center rounded-lg bg-lime text-sm font-black text-forest-dark">GR</span>
        <div className="leading-tight">
          <p className="text-sm font-semibold">Green Ridge</p>
          <p className="text-[11px] text-white/50">Content Manager</p>
        </div>
      </div>
      <div className="flex-1 overflow-y-auto">
        <div className="pt-3"><NavItem to="/" icon={LayoutDashboard} exact onClick={close}>Dashboard</NavItem><NavItem to="/release" icon={Rocket} onClick={close}>Rilis ke Production</NavItem></div>
        <Section title="Halaman">
          {singletons.map(c => <NavItem key={c.key} to="/s/$collection" params={{ collection: c.key }} icon={collectionIcons[c.icon] ?? FileText} onClick={close}>{c.label}</NavItem>)}
        </Section>
        <Section title="Koleksi">
          {collections.map(c => <NavItem key={c.key} to="/c/$collection" params={{ collection: c.key }} icon={collectionIcons[c.icon] ?? FileText} onClick={close}>{c.label}</NavItem>)}
          <NavItem to="/media" icon={Images} onClick={close}>Media</NavItem>
        </Section>
        {me?.role === "admin" && (
          <Section title="Admin">
            <NavItem to="/users" icon={UsersRound} onClick={close}>Pengguna</NavItem>
            <NavItem to="/audit" icon={History} onClick={close}>Log aktivitas</NavItem>
          </Section>
        )}
      </div>
      <div className="mt-3 border-t border-white/10 pt-3">
        <div className="px-3 pb-2">
          <p className="truncate text-sm font-medium">{me?.name}</p>
          <p className="truncate text-xs text-white/50">{me?.email} · {me?.role === "admin" ? "Admin" : "Editor"}</p>
        </div>
        <NavItem to="/account" icon={KeyRound} onClick={close}>Akun & password</NavItem>
        <button type="button" onClick={logout} className="flex w-full items-center gap-3 rounded-lg px-3 py-2 text-sm text-white/75 hover:bg-white/10 hover:text-white">
          <LogOut className="size-4" aria-hidden /> Keluar
        </button>
      </div>
    </nav>
  );

  return (
    <div className="min-h-dvh lg:grid lg:grid-cols-[260px_1fr]">
      <aside className="sticky top-0 hidden h-dvh lg:block">{sidebar}</aside>
      <div className={cn("fixed inset-0 z-40 lg:hidden", open ? "" : "pointer-events-none")}>
        <div className={cn("absolute inset-0 bg-black/40 transition-opacity", open ? "opacity-100" : "opacity-0")} onClick={close} />
        <div className={cn("absolute inset-y-0 left-0 w-72 transition-transform", open ? "translate-x-0" : "-translate-x-full")}>
          {sidebar}
          <button type="button" className="absolute right-3 top-4 rounded p-1 text-white/70" onClick={close} aria-label="Tutup menu"><X className="size-5" /></button>
        </div>
      </div>
      <div className="min-w-0">
        <header className="sticky top-0 z-30 flex h-14 items-center gap-3 border-b border-line bg-white/90 px-4 backdrop-blur lg:hidden">
          <button type="button" onClick={() => setOpen(true)} className="rounded p-1.5 hover:bg-black/5" aria-label="Buka menu"><Menu className="size-5" /></button>
          <span className="text-sm font-semibold">Green Ridge CMS</span>
        </header>
        <main className="mx-auto max-w-6xl px-4 py-6 sm:px-6 lg:px-10 lg:py-10">
          {schema.isPending ? <Spinner /> : schema.isError ? <ErrorState error={schema.error} onRetry={() => schema.refetch()} /> : <Outlet />}
        </main>
      </div>
    </div>
  );
}
