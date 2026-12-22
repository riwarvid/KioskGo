import { useState } from 'react';
import type { FormEvent } from 'react';
import { errorMessage } from './api';
import { statusLabels } from './types';
import type { Kiosk, KioskInput, Status } from './types';

type Props = { kiosk?: Kiosk; disabled?: boolean; onSave: (input: KioskInput) => Promise<void> };

export default function KioskForm({ kiosk, disabled = false, onSave }: Props) {
  const [name, setName] = useState(kiosk?.name ?? '');
  const [location, setLocation] = useState(kiosk?.location ?? '');
  const [status, setStatus] = useState<Status>(kiosk?.status ?? 'inactive');
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  async function submit(event: FormEvent) {
    event.preventDefault();
    setSaving(true);
    setError('');
    try {
      await onSave({ name: name.trim(), location: location.trim(), status });
    } catch (error) {
      setError(errorMessage(error));
    } finally {
      setSaving(false);
    }
  }

  return (
    <form onSubmit={submit} aria-label={kiosk ? 'Redigera kiosk' : 'Ny kiosk'}>
      <fieldset disabled={disabled || saving}>


        <legend>{kiosk ? 'Redigera kiosk' : 'Ny kiosk'}</legend>

        <label>Namn<input required maxLength={120} value={name} onChange={e => setName(e.target.value)} /></label>
        <label>Plats<input required maxLength={255} value={location} onChange={e => setLocation(e.target.value)} /></label>
        <label>Status
          <select value={status} onChange={e => setStatus(e.target.value as Status)}>
            {Object.entries(statusLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
          </select>
        </label>
        <button type="submit">{saving ? 'Sparar…' : kiosk ? 'Spara ändringar' : 'Skapa kiosk'}</button>
      </fieldset>
      {error && <p role="alert">{error}</p>}
    </form>
  );
}
