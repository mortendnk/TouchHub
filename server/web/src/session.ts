// Route and role, shared by all components (no router library).
import { useSyncExternalStore } from "react";

type Role = "admin" | "household" | "";

let path = location.pathname;
let role: Role = "";
const listeners = new Set<() => void>();
const emit = () => listeners.forEach((l) => l());

addEventListener("popstate", () => {
  path = location.pathname;
  emit();
});

export function navigate(to: string) {
  if (to !== location.pathname) history.pushState(null, "", to);
  path = to;
  scrollTo(0, 0);
  emit();
}

export function setRole(r: Role) {
  role = r;
  emit();
}

function subscribe(l: () => void) {
  listeners.add(l);
  return () => listeners.delete(l);
}

export function usePath(): string {
  return useSyncExternalStore(subscribe, () => path);
}

export function useRole(): Role {
  return useSyncExternalStore(subscribe, () => role);
}

/** True when configuration may be changed (admin login or API key). */
export function useIsAdmin(): boolean {
  return useRole() === "admin";
}
