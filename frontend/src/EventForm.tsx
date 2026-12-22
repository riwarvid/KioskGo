import { useState } from 'react';
import type { FormEvent } from 'react';
import { errorMessage } from './api';
import { eventLabels } from './types';
import type { EventInput, EventType } from './types';


function localNow() {
  const now = new Date();
  return new Date(now.getTime() - now.getTimezoneOffset() * 60_000).toISOString().slice(0, 16);
}

type Props = { disabled: boolean; onSave: (input: EventInput) => Promise<void> };

export default function EventForm({ disabled, onSave }: Props) {
  const [type, setType] = useState<EventType>('fault');
  const [description, setDescription] = useState('');
  const [occurredAt, setOccurredAt] = useState(localNow);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  async function submit(event: FormEvent) {
    event.preventDefault();
    setSaving(true);
    setError('');
    try {
      await onSave({ type, description: description.trim(), occurred_at: new Date(occurredAt).toISOString() });
      setDescription('');
      setOccurredAt(localNow());
    } catch (error) {
      setError(errorMessage(error));
    } finally {
      setSaving(false);
    }
  }

  return (
    <form onSubmit={submit} aria-label="Ny händelse">
      <fieldset disabled={disabled || saving}>
        <legend>Ny händelse</legend>
        <label>Händelsetyp
          <select value={type} onChange={e => setType(e.target.value as EventType)}>
            {Object.entries(eventLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
          </select>
        </label>
        <label>Beskrivning<textarea required maxLength={4000} rows={3} value={description} onChange={e => setDescription(e.target.value)} /></label>
        <label>Tidpunkt<input required type="datetime-local" value={occurredAt} onChange={e => setOccurredAt(e.target.value)} /></label>
        <button type="submit">{saving ? 'Sparar…' : 'Lägg till händelse'}</button>
      </fieldset>
      {error && <p role="alert">{error}</p>}
    </form>
  );
}
