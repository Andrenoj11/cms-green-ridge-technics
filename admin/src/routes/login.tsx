import { useState, type FormEvent } from "react";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { useQueryClient } from "@tanstack/react-query";
import { ApiError, api, qk } from "../lib/api";
import type { User } from "../lib/types";
import { Button, FormField, Input } from "../components/ui";

export function LoginPage() {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const qc = useQueryClient();
  const navigate = useNavigate();
  const search = useSearch({ strict: false }) as { next?: string };

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError("");
    setLoading(true);
    try {
      const user = await api.post<User>("/api/auth/login", { email, password });
      qc.setQueryData(qk.me, user);
      const next = search.next && search.next.startsWith("/") && !search.next.startsWith("//") ? search.next : "/";
      await navigate({ to: next });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Login gagal.");
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="grid min-h-dvh lg:grid-cols-2">
      <div className="relative hidden overflow-hidden bg-forest-dark p-12 text-white lg:flex lg:flex-col lg:justify-between">
        <div className="flex items-center gap-2">
          <span className="flex size-9 items-center justify-center rounded-lg bg-lime font-black text-forest-dark">GR</span>
          <span className="font-semibold">Green Ridge Technics</span>
        </div>
        <div>
          <p className="text-sm uppercase tracking-widest text-lime">Content Manager</p>
          <h1 className="mt-3 max-w-md text-4xl font-semibold leading-tight">Kelola isi website dalam empat bahasa, dari satu tempat.</h1>
        </div>
        <p className="text-xs text-white/40">Testing · Inspection · Commissioning</p>
        <div className="pointer-events-none absolute -bottom-24 -right-24 size-96 rounded-full border-[40px] border-white/5" aria-hidden />
      </div>
      <div className="flex items-center justify-center p-6">
        <form onSubmit={submit} className="w-full max-w-sm space-y-5" noValidate>
          <div>
            <h2 className="text-2xl font-semibold tracking-tight">Masuk</h2>
            <p className="mt-1 text-sm text-muted">Gunakan akun yang diberikan Admin.</p>
          </div>
          {error && <p className="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700 ring-1 ring-red-200" role="alert">{error}</p>}
          <FormField label="Email" htmlFor="email">
            <Input id="email" type="email" autoComplete="username" required autoFocus value={email} onChange={e => setEmail(e.target.value)} />
          </FormField>
          <FormField label="Password" htmlFor="password">
            <Input id="password" type="password" autoComplete="current-password" required value={password} onChange={e => setPassword(e.target.value)} />
          </FormField>
          <Button type="submit" className="w-full" loading={loading} disabled={!email || !password}>Masuk</Button>
        </form>
      </div>
    </div>
  );
}
