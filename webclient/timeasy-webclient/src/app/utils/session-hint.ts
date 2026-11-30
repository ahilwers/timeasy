/**
 * Non-sensitive hint that this browser recently had a Keycloak session.
 *
 * It only decides whether the app tries to restore an existing SSO session on
 * startup. Without it, anonymous visitors would be redirected to the login
 * server before they could see the public landing page (which also means
 * crawlers and reviewers never see the site content). The cookie carries no
 * credentials; the actual session lives in Keycloak.
 */
const SESSION_HINT_COOKIE = 'session_hint';
const SESSION_HINT_MAX_AGE_SECONDS = 60 * 60 * 24 * 365;

function cookieAttributes(): string {
  const secure = typeof location !== 'undefined' && location.protocol === 'https:' ? '; Secure' : '';
  return `; Path=/; SameSite=Lax${secure}`;
}

function readCookie(name: string): string | null {
  if (typeof document === 'undefined') {
    return null;
  }
  const match = document.cookie.split('; ').find((entry) => entry.startsWith(`${name}=`));
  return match ? match.substring(name.length + 1) : null;
}

/** True when this browser may still have a Keycloak session. */
export function hasSessionHint(): boolean {
  return readCookie(SESSION_HINT_COOKIE) === '1';
}

/** Remember that this browser has a session, so the next visit restores it. */
export function rememberSessionHint(): void {
  if (typeof document === 'undefined') {
    return;
  }
  document.cookie = `${SESSION_HINT_COOKIE}=1; Max-Age=${SESSION_HINT_MAX_AGE_SECONDS}${cookieAttributes()}`;
}

/** Forget the hint, e.g. after logout or when no session was restored. */
export function forgetSessionHint(): void {
  if (typeof document === 'undefined') {
    return;
  }
  document.cookie = `${SESSION_HINT_COOKIE}=; Max-Age=0${cookieAttributes()}`;
}
