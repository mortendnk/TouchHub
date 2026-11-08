import { useCallback, useEffect, useState } from "react";
import { Download, LogOut, Moon, Sun, SunMoon } from "lucide-react";
import { get, post, setUnauthorizedHandler, type AuthStatus, type Device } from "./api";
import { connect, disconnect, putDevice, useLive } from "./live";
import { setLang, useT } from "./i18n";
import { IconButton, Toasts, run } from "./ui";
import { Login, Setup } from "./Auth";
import { Logo } from "./Logo";
import { useInstall } from "./install";
import { ControlPage } from "./control/ControlPage";
import { ManagePage } from "./manage/ManagePage";
import { MusicPage } from "./music/MusicPage";

type Theme = "auto" | "light" | "dark";

function useRoute(): [string, (to: string) => void] {
  const [path, setPath] = useState(location.pathname);
  useEffect(() => {
    const on = () => setPath(location.pathname);
    addEventListener("popstate", on);
    return () => removeEventListener("popstate", on);
  }, []);
  const navigate = useCallback((to: string) => {
    if (to !== location.pathname) history.pushState(null, "", to);
    setPath(to);
    scrollTo(0, 0);
  }, []);
  return [path, navigate];
}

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

export function App() {
  const { t, lang } = useT();
  const [path, navigate] = useRoute();
  const [theme, nextTheme] = useTheme();
  const [auth, setAuth] = useState<AuthStatus | null>(null);
  const live = useLive();
  const install = useInstall();

  const checkAuth = useCallback(() => {
    get<AuthStatus>("/auth/status")
      .then(setAuth)
      .catch(() => setAuth({ setup_required: false, authenticated: false, version: "" }));
  }, []);

  useEffect(() => {
    checkAuth();
    setUnauthorizedHandler(() => setAuth((a) => (a ? { ...a, authenticated: false } : a)));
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

  const section = path.startsWith("/manage") ? "manage" : path.startsWith("/music") ? "music" : "control";
  const deviceId = path.startsWith("/control/") ? decodeURIComponent(path.slice("/control/".length)) : undefined;

  const logout = async () => {
    await run(() => post("/auth/logout"));
    disconnect();
    checkAuth();
  };

  const ThemeIcon = theme === "light" ? Sun : theme === "dark" ? Moon : SunMoon;
  const themeName = theme === "light" ? t("themeLight") : theme === "dark" ? t("themeDark") : t("themeAuto");

  return (
    <div className="mx-auto max-w-7xl px-4 pb-16 sm:px-6">
      <header className="sticky top-0 z-30 -mx-4 mb-4 flex items-center gap-2 bg-bg/90 px-4 py-3 backdrop-blur sm:-mx-6 sm:gap-3 sm:px-6">
        <a
          href="/control"
          onClick={(e) => {
            e.preventDefault();
            navigate("/control");
          }}
          className="flex items-center gap-2.5"
        >
          <Logo size={34} />
          <span className="hidden text-lg font-semibold tracking-tight sm:inline">{t("appName")}</span>
        </a>

        <nav className="flex rounded-full bg-surface2 p-1 text-sm sm:ml-2">
          {(["control", "music", "manage"] as const).map((s) => (
            <a
              key={s}
              href={`/${s}`}
              onClick={(e) => {
                e.preventDefault();
                navigate(`/${s}`);
              }}
              aria-current={section === s ? "page" : undefined}
              className={`flex min-h-9 items-center rounded-full px-3 font-medium sm:px-4 ${section === s ? "bg-surface shadow-sm" : "text-muted"}`}
            >
              {t(s)}
            </a>
          ))}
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
          <button
            onClick={() => setLang(lang === "de" ? "en" : "de")}
            className="h-11 min-w-9 rounded-full px-1.5 text-sm font-semibold text-muted hover:bg-surface2 sm:min-w-11"
            aria-label={t("language")}
            title={t("language")}
          >
            {lang === "de" ? "EN" : "DE"}
          </button>
          <IconButton label={`${t("theme")}: ${themeName}`} onClick={nextTheme} className="w-9! bg-transparent! sm:w-11!">
            <ThemeIcon size={18} />
          </IconButton>
          <IconButton label={t("logout")} onClick={logout} className="w-9! bg-transparent! sm:w-11!">
            <LogOut size={18} />
          </IconButton>
        </div>
      </header>

      <main>{section === "manage" ? <ManagePage /> : section === "music" ? <MusicPage /> : <ControlPage deviceId={deviceId} navigate={navigate} />}</main>
      <Toasts />
    </div>
  );
}
