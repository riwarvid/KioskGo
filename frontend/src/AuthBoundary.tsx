import { useEffect, useState } from 'react';
import type { ReactNode } from 'react';
import { initializeAuth, login, logout, sessionEvents } from './auth';
import type { Session } from './auth';


export default function AuthBoundary({ children }: { children: ReactNode }) {
  const [session, setSession] = useState<Session>();
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let active = true;
    const onSignOut = () => {
      if (active) {
        setSession(current => current ? { ...current, user: null } : current);
        setError('Du är utloggad. Logga in för att fortsätta.');
      }
    };
    const onLoginError = () => { if (active) setError('Inloggningen misslyckades. Försök igen.'); };
    sessionEvents.addEventListener('signed-out', onSignOut);
    sessionEvents.addEventListener('login-error', onLoginError);
    initializeAuth().then(value => { if (active) setSession({ ...value }); })
      .catch(() => { if (active) setError('Kunde inte starta inloggningen. Kontrollera API-konfigurationen och ladda om sidan.'); });
    return () => {
      active = false;
      sessionEvents.removeEventListener('signed-out', onSignOut);
      sessionEvents.removeEventListener('login-error', onLoginError);
    };
  }, []);

  async function act(action: () => Promise<void>) {
    setBusy(true);
    setError('');
    try { await action(); }
    catch { setError('Anropet misslyckades. Försök igen.'); }
    finally { setBusy(false); }
  }

  if (!session) return error ? <p role="alert">{error}</p> : <p role="status">Kontrollerar inloggning…</p>;
  if (session.config.mode === 'local') return <><p>Lokalt utvecklingsläge – inloggning avstängd.</p>{children}</>;
  if (!session.user) return (
    <section>
      <h2>Logga in</h2>
      <p>Logga in för att öppna kioskregistret.</p>
      {error && <p role="alert">{error}</p>}
      <button disabled={busy} onClick={() => void act(login)}>Logga in med Cognito</button>
    </section>
  );
  return <><p>Inloggad <button disabled={busy} onClick={() => void act(logout)}>Logga ut</button></p>{error && <p role="alert">{error}</p>}{children}</>;
}
