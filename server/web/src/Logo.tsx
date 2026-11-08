// The TouchHub mark: a speaker cone seen from the front, offset rings for
// sound, in the accent color. Same drawing as public/icon.svg.
export function Logo({ size = 32 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 64 64" aria-hidden="true">
      <rect width="64" height="64" rx="16" fill="var(--accent)" />
      <circle cx="32" cy="32" r="17" fill="none" stroke="var(--on-accent)" strokeWidth="4" opacity="0.55" />
      <circle cx="32" cy="32" r="9" fill="var(--on-accent)" />
      <circle cx="32" cy="32" r="3.2" fill="var(--accent)" />
    </svg>
  );
}
