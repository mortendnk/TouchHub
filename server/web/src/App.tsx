import { useCallback, useEffect, useState } from "react";
import { Download, LogIn, LogOut, Moon, MoreVertical, Sun, SunMoon } from "lucide-react";
import { get, post, setUnauthorizedHandler, type AuthStatus, type Device } from "./api";
import { connect, disconnect, putDevice, useLive } from "./live";
import { setLang, useT, type Key } from "./i18n";
import { Dialog, IconButton, Toasts, run } from "./ui";
import { Login, LoginForm, Setup } from "./Auth";
import { Logo } from "./Logo";
import { useInstall } from "./install";
import { navigate, setRole, usePath } from "./session";
import { PlayerBar } from "./PlayerBar";
import { ControlPage } from "./control/ControlPage";
import { ManagePage } from "./manage/ManagePage";
import { MusicPage } from "./music/MusicPage";
import { RoomsPage } from "./rooms/RoomsPage";
import { SpeakerPage } from "./speaker/SpeakerPage";

type Theme = "auto" | "light" | "dark";

function useTheme(): [Theme, () => void] {
  const [theme, setTheme] = useState<Theme>(() => {
    try {
      return (localStorage.getItem("th.theme") as Theme) || "auto";
    } catch {
      return "auto";
    }
  });
  useEffect(() => {
    const el = document.documentElement;
    if (theme === "auto") el.removeAttribute("data-theme");
    else el.setAttribute("data-theme", theme);
    try {
      localStorage.setItem("th.theme", theme);
    } catch {
      /* storage blocked */
    }
  }, [theme]);
  const next = () => setTheme((t) => (t === "auto" ? "light" : t === "light" ? "dark" : "auto"));
  return [theme, next];
}

type Section = "control" | "music" | "rooms" | "manage" | "speaker";

function sectionOf(path: string): Section {
  for (const s of ["music", "rooms", "manage", "speaker"] as const) {
    if (path === `/${s}` || path.startsWith(`/${s}/`)) return s;
  }
  return "control";
}

const NAV: { id: Section; label: Key; admin?: boolean }[] = [
  { id: "control", label: "listen" },
  { id: "music", label: "music" },
  { id: "rooms", label: "rooms" },
  { id: "manage", label: "manage", admin: true },
];

export function App() {
  const { t, lang } = useT();
  const path = usePath();
  const [theme, nextTheme] = useTheme();
  const [auth, setAuth] = useState<AuthStatus | null>(null);
  const [loginOpen, setLoginOpen] = useState(false);
  const [menu, setMenu] = useState(false);
  const live = useLive();
  const install = useInstall();

  const checkAuth = useCallback(() => {
    get<AuthStatus>("/auth/status")
      .then((a) => {
        setAuth(a);
        setRole(a.role ?? (a.authenticated ? "admin" : ""));
      })
      .catch(() => setAuth({ setup_required: false, authenticated: false, version: "" }));
  }, []);

  useEffect(() => {
    checkAuth();
    setUnauthorizedHandler(checkAuth);
  }, [checkAuth]);

  useEffect(() => {
    if (!auth?.authenticated) return;
    run(() => get<Device[]>("/devices")).then((list) => list?.forEach(putDevice));
    connect();
    return () => disconnect();
  }, [auth?.authenticated]);

  if (!auth) return null;
  if (auth.setup_required) return <Setup onDone={checkAuth} />;
  if (!auth.authenticated) return <Login onDone={checkAuth} />;

  const admin = auth.role !== "household";
  let section = sectionOf(path);
  if (section === "manage" && !admin) section = "control";
  const rest = path.split("/").slice(2).map(decodeURIComponent);

  const logout = async () => {
    await run(() => post("/auth/logout"));
    disconnect();
    checkAuth();
  };

  const ThemeIcon = theme === "light" ? Sun : theme === "dark" ? Moon : SunMoon;
  const themeName = theme === "light" ? t("themeLight") : theme === "dark" ? t("themeDark") : t("themeAuto");

  const extras = (
    <>
      <button
        onClick={() => setLang(lang === "de" ? "en" : "de")}
        className="h-11 min-w-11 rounded-full px-1.5 text-sm font-semibold text-muted hover:bg-surface2"
        aria-label={t("language")}
        title={t("language")}
      >
        {lang === "de" ? "EN" : "DE"}
      </button>
      <IconButton label={`${t("theme")}: ${themeName}`} onClick={nextTheme} className="bg-transparent!">
        <ThemeIcon size={18} />
      </IconButton>
      {admin ? (
        <IconButton label={t("logout")} onClick={logout} className="bg-transparent!">
          <LogOut size={18} />
        </IconButton>
      ) : (
        <IconButton label={t("adminLogin")} onClick={() => setLoginOpen(true)} className="bg-transparent!">
          <LogIn size={18} />
        </IconButton>
      )}
    </>
  );

  return (
    <div className="mx-auto max-w-7xl px-4 pb-40 sm:px-6 sm:pb-28">
      <header className="sticky top-0 z-30 -mx-4 mb-4 flex items-center gap-2 bg-bg/90 px-4 py-3 backdrop-blur sm:-mx-6 sm:gap-3 sm:px-6">
        <a
          href="/control"
          onClick={(e) => {
            e.preventDefault();
            navigate("/control");
          }}
          className="flex items-center gap-2.5"
        >
          <Logo size={30} />
          <span className="hidden text-lg font-semibold tracking-tight lg:inline">{t("appName")}</span>
        </a>

        <nav className="flex overflow-x-auto rounded-full bg-surface2 p-1 text-sm [scrollbar-width:none] sm:ml-2">
          {NAV.filter((n) => admin || !n.admin).map((n) => {
            const active = section === n.id || (n.id === "control" && section === "speaker");
            return (
              <a
                key={n.id}
                href={`/${n.id}`}
                onClick={(e) => {
                  e.preventDefault();
                  navigate(`/${n.id}`);
                }}
                aria-current={active ? "page" : undefined}
                className={`flex min-h-9 shrink-0 items-center rounded-full px-2.5 font-medium sm:px-4 ${active ? "bg-surface shadow-sm" : "text-muted"}`}
              >
                {t(n.label)}
              </a>
            );
          })}
        </nav>

        <div className="ml-auto flex items-center sm:gap-1.5">
          {!live.connected && (
            <span className="mr-1 hidden items-center gap-1.5 text-xs text-muted md:flex" role="status">
              <span className="h-2 w-2 animate-pulse rounded-full bg-warn" /> {t("liveOff")}
            </span>
          )}
          {install.canPrompt && (
            <IconButton label={t("install")} onClick={install.prompt} className="w-9! bg-transparent! text-accent sm:w-11!">
              <Download size={18} />
            </IconButton>
          )}
          <div className="hidden items-center sm:flex sm:gap-1.5">{extras}</div>
          <div className="relative sm:hidden">
            <IconButton label={t("more")} onClick={() => setMenu((m) => !m)} className="w-9! bg-transparent!">
              <MoreVertical size={18} />
            </IconButton>
            {menu && (
              <div className="absolute top-12 right-0 z-50 flex items-center gap-1 rounded-card border border-line bg-surface p-1 shadow-lg" onClick={() => setMenu(false)}>
                {extras}
              </div>
            )}
          </div>
        </div>
      </header>

      <main>
        {section === "manage" ? (
          <ManagePage tab={rest[0]} />
        ) : section === "music" ? (
          <MusicPage />
        ) : section === "rooms" ? (
          <RoomsPage />
        ) : section === "speaker" && rest[0] ? (
          <SpeakerPage id={rest[0]} />
        ) : (
          <ControlPage deviceId={rest[0]} />
        )}
      </main>

      <PlayerBar />
      <Toasts />

      <Dialog open={loginOpen} title={t("adminLogin")} onClose={() => setLoginOpen(false)}>
        <p className="mb-4 text-sm text-muted">{t("adminLoginHint")}</p>
        <LoginForm
          onDone={() => {
            setLoginOpen(false);
            checkAuth();
          }}
        />
      </Dialog>
    </div>
  );
}
