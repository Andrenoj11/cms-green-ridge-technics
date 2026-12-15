import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import { ApiError, api, meQuery, qk, usersQuery } from "../lib/api";
import type { Role, User } from "../lib/types";
import { formatDate } from "../lib/utils";
import { Badge, Button, Card, ConfirmModal, ErrorState, FormField, Input, Modal, PageHeader, Select, Spinner, useToast } from "../components/ui";

const roleHelp = "Admin: semua konten + kelola pengguna & log. Editor: edit dan publish konten serta media.";

export function UsersPage() {
  const q = useQuery(usersQuery);
  const { data: me } = useQuery(meQuery);
  const [editing, setEditing] = useState<User | "new" | null>(null);
  return (
    <div>
      <PageHeader title="Pengguna" description={roleHelp} actions={<Button onClick={() => setEditing("new")}><Plus className="size-4" /> Tambah pengguna</Button>} />
      {q.isPending ? <Spinner /> : q.isError ? <ErrorState error={q.error} onRetry={() => q.refetch()} /> : (
        <Card className="overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-line text-xs uppercase tracking-wider text-muted">
              <tr><th className="px-4 py-3 font-medium">Nama</th><th className="px-4 py-3 font-medium">Peran</th><th className="px-4 py-3 font-medium">Status</th><th className="px-4 py-3 font-medium">Login terakhir</th><th /></tr>
            </thead>
            <tbody className="divide-y divide-line">
              {q.data.map(u => (
                <tr key={u.id}>
                  <td className="px-4 py-3"><p className="font-medium">{u.name}{u.id === me?.id && <span className="ml-1 text-xs text-muted">(Anda)</span>}</p><p className="text-xs text-muted">{u.email}</p></td>
                  <td className="px-4 py-3"><Badge tone={u.role === "admin" ? "forest" : "gray"}>{u.role === "admin" ? "Admin" : "Editor"}</Badge></td>
                  <td className="px-4 py-3">{u.active ? <Badge tone="green">Aktif</Badge> : <Badge tone="red">Nonaktif</Badge>}</td>
                  <td className="px-4 py-3 text-xs text-muted">{formatDate(u.lastLoginAt)}</td>
                  <td className="px-4 py-3 text-right"><Button size="sm" variant="secondary" onClick={() => setEditing(u)}>Ubah</Button></td>
                </tr>
              ))}
            </tbody>
          </table>
        </Card>
      )}
      <UserModal user={editing} self={me ?? null} onClose={() => setEditing(null)} />
    </div>
  );
}

function UserModal({ user, self, onClose }: { user: User | "new" | null; self: User | null; onClose: () => void }) {
  const isNew = user === "new";
  const existing = user && user !== "new" ? user : null;
  const [form, setForm] = useState({ email: "", name: "", role: "editor" as Role, active: true, password: "" });
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [confirmDelete, setConfirmDelete] = useState(false);
  const qc = useQueryClient();
  const toast = useToast();

  useEffect(() => {
    setErrors({});
    setForm(existing ? { email: existing.email, name: existing.name, role: existing.role, active: existing.active, password: "" } : { email: "", name: "", role: "editor", active: true, password: "" });
  }, [user]); // eslint-disable-line react-hooks/exhaustive-deps

  const onError = (e: unknown) => {
    if (e instanceof ApiError) { setErrors(e.fields); toast("error", e.message); } else toast("error", "Terjadi kesalahan.");
  };
  const done = async (msg: string) => { toast("success", msg); await qc.invalidateQueries({ queryKey: qk.users }); onClose(); };

  const save = useMutation({
    mutationFn: () => isNew
      ? api.post<User>("/api/users", { email: form.email, name: form.name, role: form.role, password: form.password })
      : api.patch<User>(`/api/users/${existing!.id}`, { name: form.name, role: form.role, active: form.active, ...(form.password ? { password: form.password } : {}) }),
    onSuccess: () => done(isNew ? "Pengguna dibuat." : "Pengguna diperbarui."),
    onError,
  });
  const remove = useMutation({
    mutationFn: () => api.del(`/api/users/${existing!.id}`),
    onSuccess: () => { setConfirmDelete(false); return done("Pengguna dihapus."); },
    onError: e => { setConfirmDelete(false); onError(e); },
  });
  const isSelf = existing?.id === self?.id;

  return (
    <>
      <Modal open={!!user} onClose={onClose} title={isNew ? "Tambah pengguna" : `Ubah ${existing?.name ?? ""}`} footer={<>
        {existing && !isSelf && <Button variant="danger" className="mr-auto" onClick={() => setConfirmDelete(true)}>Hapus</Button>}
        <Button variant="secondary" onClick={onClose}>Batal</Button>
        <Button loading={save.isPending} onClick={() => save.mutate()}>Simpan</Button>
      </>}>
        <form className="space-y-4" onSubmit={e => { e.preventDefault(); save.mutate(); }}>
          <FormField label="Email" required error={errors.email} htmlFor="u-email">
            <Input id="u-email" type="email" value={form.email} disabled={!isNew} invalid={!!errors.email} onChange={e => setForm({ ...form, email: e.target.value })} />
          </FormField>
          <FormField label="Nama" required error={errors.name} htmlFor="u-name">
            <Input id="u-name" value={form.name} invalid={!!errors.name} onChange={e => setForm({ ...form, name: e.target.value })} />
          </FormField>
          <FormField label="Peran" error={errors.role} help={isSelf ? "Anda tidak bisa mengubah peran sendiri." : roleHelp} htmlFor="u-role">
            <Select id="u-role" value={form.role} disabled={isSelf} onChange={e => setForm({ ...form, role: e.target.value as Role })}>
              <option value="editor">Editor</option>
              <option value="admin">Admin</option>
            </Select>
          </FormField>
          {existing && !isSelf && (
            <label className="flex items-center gap-2 text-sm">
              <input type="checkbox" className="size-4 accent-forest" checked={form.active} onChange={e => setForm({ ...form, active: e.target.checked })} />
              Akun aktif (nonaktifkan untuk memblokir login tanpa menghapus)
            </label>
          )}
          <FormField label={isNew ? "Password" : "Reset password"} required={isNew} error={errors.password} help={isNew ? "Minimal 10 karakter. Sampaikan ke pengguna lewat jalur aman." : "Kosongkan jika tidak diubah. Pengguna akan keluar dari semua perangkat."} htmlFor="u-pass">
            <Input id="u-pass" type="password" autoComplete="new-password" value={form.password} invalid={!!errors.password} onChange={e => setForm({ ...form, password: e.target.value })} />
          </FormField>
          <button type="submit" className="hidden" />
        </form>
      </Modal>
      <ConfirmModal open={confirmDelete} danger title="Hapus pengguna?" confirmLabel="Hapus" loading={remove.isPending}
        message={<>Akun <strong>{existing?.email}</strong> akan dihapus. Riwayat aktivitasnya tetap tersimpan di log.</>}
        onConfirm={() => remove.mutate()} onClose={() => setConfirmDelete(false)} />
    </>
  );
}
