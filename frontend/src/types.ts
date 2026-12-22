export const statusLabels = {
  active: 'Aktiv',
  faulty: 'Fel',
  maintenance: 'Service',
  inactive: 'Inaktiv',
} as const;

export const eventLabels = {
  fault: 'Fel',
  service: 'Service',
  configuration_change: 'Konfigurationsändring',
  component_replacement: 'Komponentbyte',
} as const;

export type Status = keyof typeof statusLabels;
export type EventType = keyof typeof eventLabels;
export type KioskInput = { name: string; location: string; status: Status };
export type Kiosk = KioskInput & {
  id: number;
  created_at: string;
  updated_at: string;
  archived_at: string | null;
};
export type EventInput = { type: EventType; description: string; occurred_at: string };
export type KioskEvent = EventInput & { id: number; kiosk_id: number; created_at: string };
export type Page<T> = { items: T[]; limit: number; offset: number };

export function formatTime(value: string) {
  return new Date(value).toLocaleString('sv-SE');
}
