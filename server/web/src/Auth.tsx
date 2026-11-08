import { useState, type FormEvent } from "react";
import { post } from "./api";
import { useT } from "./i18n";
import { Button, Field, inputClass } from "./ui";
import { Logo } from "./Logo";

function Frame({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <main className="flex min-h-dvh items-center justify-center p-4">
      <div className="w-full max-w-sm rounded-card border border-line bg-surface p-6">
        <div className="mb-5 flex items-center gap-3">
          <Logo size={40} />
          <h1 className="text-xl font-semibold">{title}</h1>
        </div>
        {children}
      </div>
    </main>
  );
}

export function LoginForm({ onDone }: { onDone: () => void }) {
  const { t } = useT();
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await post("/auth/login", { password });
      onDone();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
    setBusy(false);
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <Field label={t("password")}>
        <input type="password" autoComplete="current-password" autoFocus className={inputClass} value={password} onChange={(e) => setPassword(e.target.value)} />
      </Field>
      {error && <p className="text-sm text-danger">{error}</p>}
      <Button type="submit" variant="primary" busy={busy} disabled={!password}>
        {t("login")}
      </Button>
    </form>
  );
}

export function Login({ onDone }: { onDone: () => void }) {
  const { t } = useT();

  return (
    <Frame title={t("loginTitle")}>
      <LoginForm onDone={onDone} />
    </Frame>
  );
}

export function Setup({ onDone }: { onDone: () => void }) {
  const { t } = useT();
  const [apiKey, setApiKey] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await post("/auth/setup", { api_key: apiKey.trim(), password });
      onDone();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
    setBusy(false);
  };

  return (
    <Frame title={t("setupTitle")}>
      <p className="mb-4 text-sm text-muted">{t("setupIntro")}</p>
      <form onSubmit={submit} className="flex flex-col gap-4">
        <Field label={t("apiKey")}>
          <input className={inputClass} autoComplete="off" spellCheck={false} value={apiKey} onChange={(e) => setApiKey(e.target.value)} placeholder="th_…" />
        </Field>
        <Field label={t("passwordNew")} hint={t("passwordMin")}>
          <input type="password" autoComplete="new-password" minLength={8} className={inputClass} value={password} onChange={(e) => setPassword(e.target.value)} />
        </Field>
        {error && <p className="text-sm text-danger">{error}</p>}
        <Button type="submit" variant="primary" busy={busy} disabled={!apiKey || password.length < 8}>
          {t("save")}
        </Button>
      </form>
    </Frame>
  );
}
