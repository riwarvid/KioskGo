import { useEffect, useState } from 'react';
import type { FormEvent } from 'react';
import { api, errorMessage } from './api';
import KioskForm from './KioskForm';
import { statusLabels } from './types';
import type { Kiosk, KioskInput, Page } from './types';

const pageSize = 10;

export default function KioskList() {
  const [search, setSearch] = useState('');
  const [status, setStatus] = useState('');

  const [filters, setFilters] = useState({ q: '', status: '' });
  const [offset, setOffset] = useState(0);
  const [items, setItems] = useState<Kiosk[]>([]);
  const [hasMore, setHasMore] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [revision, setRevision] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    setLoading(true);
    setError('');
    const query = new URLSearchParams({ ...filters, limit: String(pageSize + 1), offset: String(offset) });
    api<Page<Kiosk>>(`/kiosks?${query}`, { signal: controller.signal })
      .then(page => {
        if (controller.signal.aborted) return;

        setItems(page.items.slice(0, pageSize));
        setHasMore(page.items.length > pageSize);
      })
      .catch(error => { if (!controller.signal.aborted) setError(errorMessage(error)); })
      .finally(() => { if (!controller.signal.aborted) setLoading(false); });

    return () => controller.abort();
  }, [filters, offset, revision]);

  function searchKiosks(event: FormEvent) {
    event.preventDefault();
    setOffset(0);
    setFilters({ q: search, status });
  }

  async function createKiosk(input: KioskInput) {
    const kiosk = await api<Kiosk>('/kiosks', { method: 'POST', body: JSON.stringify(input) });
    window.location.hash = `kiosk/${kiosk.id}`;
  }

  return (
    <>
      <section>
        <h2>Kiosker</h2>
        <form onSubmit={searchKiosks} aria-label="Sök kiosker">
          <label>Sök namn eller plats<input maxLength={255} value={search} onChange={e => setSearch(e.target.value)} /></label>
          <label>Filtrera status
            <select value={status} onChange={e => setStatus(e.target.value)}>
              <option value="">Alla statusar</option>
              {Object.entries(statusLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
            </select>
          </label>
          <div className="actions">
            <button type="submit">Sök</button>
            <button type="button" onClick={() => {
              setSearch(''); setStatus(''); setFilters({ q: '', status: '' }); setOffset(0);
            }}>Rensa filter</button>
          </div>
        </form>
        {loading ? <p role="status">Hämtar kiosker…</p> : error ? (
          <div><p role="alert">{error}</p><button onClick={() => setRevision(v => v + 1)}>Försök igen</button></div>
        ) : items.length === 0 ? <p>Inga kiosker hittades.</p> : (
          <div className="table-scroll">
            <table>
              <caption>Kiosklista</caption>
              <thead><tr><th>Namn</th><th>Plats</th><th>Status</th><th>Detaljer</th></tr></thead>
              <tbody>{items.map(kiosk => (
                <tr key={kiosk.id}>
                  <td>{kiosk.name}</td><td>{kiosk.location}</td><td>{statusLabels[kiosk.status]}</td>
                  <td><a href={`#kiosk/${kiosk.id}`} aria-label={`Visa ${kiosk.name}`}>Visa</a></td>
                </tr>
              ))}</tbody>
            </table>
          </div>
        )}
        <nav aria-label="Sidor i kiosklistan" className="actions">
          <button disabled={loading || !!error || offset === 0} onClick={() => setOffset(v => Math.max(0, v - pageSize))}>Föregående</button>
          <span>Sida {Math.floor(offset / pageSize) + 1}</span>
          <button disabled={loading || !!error || !hasMore} onClick={() => setOffset(v => v + pageSize)}>Nästa</button>
        </nav>
      </section>
      <section><KioskForm onSave={createKiosk} /></section>
    </>
  );
}
