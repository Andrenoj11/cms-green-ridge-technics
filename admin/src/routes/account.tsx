import { useState, type FormEvent } from "react";
import { useMutation } from "@tanstack/react-query";
import { ApiError, api } from "../lib/api";
import { Button, Card, FormField, Input, PageHeader, useToast } from "../components/ui";

export function AccountPage() {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [repeat, setRepeat] = useState("");
  const [errors, setErrors] = useState<Record<string, string>>({});
  const toast = useToast();
  const m = useMutation({
    mutationFn: () => api.post("/api/auth/password", { current, new: next }),
    onSuccess: () => {
      setCurrent(""); setNext(""); setRepeat(""); setErrors({});
      toast("success", "Password diganti. Perangkat lain sudah dikeluarkan.");
    },
    onError: e => { if (e instanceof ApiError) { setErrors(e.fields); toast("error", e.message); } },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (next !== repeat) { setErrors({ repeat: "Password baru tidak sama." }); return; }
    m.mutate();
  };
  return (
    <div className="max-w-lg">
      <PageHeader title="Akun & password" />
      <Card className="p-6">
        <form onSubmit={submit} className="space-y-4">
          <FormField label="Password saat ini" error={errors.current} htmlFor="cur"><Input id="cur" type="password" autoComplete="current-password" value={current} invalid={!!errors.current} onChange={e => setCurrent(e.target.value)} /></FormField>
          <FormField label="Password baru" error={errors.new} help="Minimal 10 karakter." htmlFor="new"><Input id="new" type="password" autoComplete="new-password" value={next} invalid={!!errors.new} onChange={e => setNext(e.target.value)} /></FormField>
          <FormField label="Ulangi password baru" error={errors.repeat} htmlFor="rep"><Input id="rep" type="password" autoComplete="new-password" value={repeat} invalid={!!errors.repeat} onChange={e => setRepeat(e.target.value)} /></FormField>
          <Button type="submit" loading={m.isPending} disabled={!current || !next}>Ganti password</Button>
        </form>
      </Card>
    </div>
  );
}
