import { UserManager, WebStorageStateStore } from 'oidc-client-ts';
import { apiURL } from './apiBase';
import type { User } from 'oidc-client-ts';

type AuthConfig = { mode: 'local' | 'cognito'; issuer?: string; client_id?: string; domain?: string };
export type Session = { config: AuthConfig; manager?: UserManager; user: User | null };

let session: Session | undefined;
let initialization: Promise<Session> | undefined;
export const sessionEvents = new EventTarget();

export function initializeAuth(): Promise<Session> {

  initialization ??= loadSession();
  return initialization;
}

async function loadSession(): Promise<Session> {
  const response = await fetch(apiURL('/auth/config'), { cache: 'no-store' });
  if (!response.ok) throw new Error('Kunde inte hämta inloggningskonfigurationen.');
  const config: AuthConfig = await response.json();
  if (config.mode === 'local') {
    session = { config, user: null };
    return session;
  }
  if (config.mode !== 'cognito' || !config.issuer || !config.client_id || !config.domain) {
    throw new Error('Inloggningen är inte korrekt konfigurerad.');
  }
  const manager = new UserManager({
    authority: config.issuer,
    client_id: config.client_id,
    redirect_uri: `${window.location.origin}/`,
    response_type: 'code',
    scope: 'openid',
    loadUserInfo: false,
    automaticSilentRenew: false,
    userStore: new WebStorageStateStore({ store: window.sessionStorage }),
    stateStore: new WebStorageStateStore({ store: window.sessionStorage }),
    metadata: {
      issuer: config.issuer,
      authorization_endpoint: `${config.domain}/oauth2/authorize`,
      token_endpoint: `${config.domain}/oauth2/token`,
    },
  });
  session = { config, manager, user: null };
  manager.events.addAccessTokenExpired(() => { void clearSession(); });
  const query = new URLSearchParams(window.location.search);
  if (query.has('code') || query.has('error')) {
    try {
      const user = await manager.signinRedirectCallback(window.location.href);
      const state = user.state as { returnHash?: string } | undefined;
      const hash = state?.returnHash && /^#kiosk\/[1-9]\d*$/.test(state.returnHash) ? state.returnHash : '';

      window.history.replaceState(null, '', `/${hash}`);
      window.dispatchEvent(new HashChangeEvent('hashchange'));
      user.refresh_token = undefined;
      await manager.storeUser(user);
      session.user = user;
    } catch {
      window.history.replaceState(null, '', '/');
      await manager.removeUser();
      sessionEvents.dispatchEvent(new Event('login-error'));
    }
  } else {
    const user = await manager.getUser();
    if (user && !user.expired) session.user = user;
    else await manager.removeUser();
  }
  await manager.clearStaleState();
  return session;
}

export function accessToken(): string | undefined {
  return session?.user && !session.user.expired ? session.user.access_token : undefined;
}

export async function clearSession() {
  if (session?.config.mode !== 'cognito') return;
  session.user = null;
  sessionEvents.dispatchEvent(new Event('signed-out'));
  await session.manager?.removeUser();
}

export async function login() {
  await session?.manager?.signinRedirect({
    state: { returnHash: window.location.hash },
    nonce: crypto.randomUUID(),
  });
}

export async function logout() {
  const config = session?.config;
  await clearSession();
  if (config?.domain && config.client_id) {

    const query = new URLSearchParams({ client_id: config.client_id, logout_uri: `${window.location.origin}/` });
    window.location.assign(`${config.domain}/logout?${query}`);
  }
}
