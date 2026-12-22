import { useEffect, useState } from 'react';
import { api, errorMessage } from './api';
import KioskForm from './KioskForm';
import EventForm from './EventForm';
import { eventLabels, formatTime, statusLabels } from './types';
import type { EventInput, Kiosk, KioskEvent, KioskInput, Page } from './types';

const pageSize = 10;

export default function KioskDetail({ id }: { id: string }) {
  const [kiosk, setKiosk] = useState<Kiosk | null>(null);
  const [events, setEvents] = useState<KioskEvent[]>([]);
  const [offset, setOffset] = useState(0);
  const [hasMore, setHasMore] = useState(false);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [message, setMessage] = useState('');
  const [revision, setRevision] = useState(0);
  const path = `/kiosks/${id}`;

  useEffect(() => {
    const controller = new AbortController();
    setLoading(true);
    setError('');
    Promise.all([
      api<Kiosk>(path, { signal: controller.signal }),
      api<Page<KioskEvent>>(`${path}/events?limit=${pageSize + 1}&offset=${offset}`, { signal: controller.signal }),
    ]).then(([item, page]) => {
      if (controller.signal.aborted) return;
      setKiosk(item);
      setEvents(page.items.slice(0, pageSize));
      setHasMore(page.items.length > pageSize);
    }).catch(error => {
      if (!controller.signal.aborted) setError(errorMessage(error));
    }).finally(() => {
      if (!controller.signal.aborted) setLoading(false);
    });
    return () => controller.abort();
  }, [path, offset, revision]);

  async function saveKiosk(input: KioskInput) {
    if (!kiosk) return;

    const patch: Partial<KioskInput> = {};
    if (input.name !== kiosk.name) patch.name = input.name;
    if (input.location !== kiosk.location) patch.location = input.location;
    if (input.status !== kiosk.status) patch.status = input.status;
    if (Object.keys(patch).length === 0) {
      setMessage('Inga ändringar att spara.');
      return;
    }
    setBusy(true);
    setMessage('');
    try {
      const saved = await api<Kiosk>(path, { method: 'PATCH', body: JSON.stringify(patch) });
      setKiosk(saved);
      setMessage('Kiosken sparades.');
    } finally {
      setBusy(false);
    }
  }

  async function saveEvent(input: EventInput) {
    setBusy(true);
    setMessage('');
    try {
      await api<KioskEvent>(`${path}/events`, { method: 'POST', body: JSON.stringify(input) });
      setOffset(0);

      setRevision(v => v + 1);
      setMessage('Händelsen registrerades.');
    } finally {
      setBusy(false);
    }
  }

  async function archive() {
    if (!kiosk || !window.confirm('Arkivera kiosken? Historiken bevaras.')) return;
    setBusy(true);
    setError('');
    setMessage('');
    try {
      await api<void>(path, { method: 'DELETE' });

      setKiosk({ ...kiosk, archived_at: new Date().toISOString() });
      setRevision(v => v + 1);
      setMessage('Kiosken arkiverades. Historiken finns kvar.');
    } catch (error) {
      setError(errorMessage(error));
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <p><a href="#">← Alla kiosker</a></p>
      {message && <p role="status">{message}</p>}
      {error && <div><p role="alert">{error}</p><button disabled={busy} onClick={() => setRevision(v => v + 1)}>Försök igen</button></div>}
      {!kiosk && loading && <p role="status">Hämtar kiosk…</p>}
      {kiosk && (
        <>
          <section>
            <h2>{kiosk.name}</h2>
            <p>{kiosk.location} · {statusLabels[kiosk.status]}</p>
            <p>Skapad: {formatTime(kiosk.created_at)}</p>
            {kiosk.archived_at ? <p><strong>Kiosken är arkiverad.</strong></p> : (
              <>

                <KioskForm key={kiosk.updated_at} kiosk={kiosk} disabled={loading || busy} onSave={saveKiosk} />
                <button className="archive" disabled={loading || busy} onClick={archive}>Arkivera kiosk</button>
              </>
            )}
          </section>
          <section>
            <h2>Historik</h2>
            <p>Äldsta händelsen först. Tidpunkter visas i din lokala tid.</p>
            {loading ? <p role="status">Hämtar historik…</p> : !error && (
              events.length === 0 ? <p>Inga händelser registrerade.</p> : (
                <ol className="history" start={offset + 1}>
                  {events.map(event => (
                    <li key={event.id}>
                      <strong>{eventLabels[event.type]}</strong> · <time dateTime={event.occurred_at}>{formatTime(event.occurred_at)}</time>
                      <p className="description">{event.description}</p>
                      <small>Registrerad: {formatTime(event.created_at)}</small>
                    </li>
                  ))}
                </ol>
              )
            )}
            <nav aria-label="Sidor i historiken" className="actions">
              <button disabled={loading || busy || !!error || offset === 0} onClick={() => setOffset(v => Math.max(0, v - pageSize))}>Föregående</button>
              <span>Sida {Math.floor(offset / pageSize) + 1}</span>
              <button disabled={loading || busy || !!error || !hasMore} onClick={() => setOffset(v => v + pageSize)}>Nästa</button>
            </nav>
          </section>
          {!kiosk.archived_at && <section><EventForm disabled={loading || busy} onSave={saveEvent} /></section>}
        </>
      )}
    </>
  );
}
