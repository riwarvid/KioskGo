import { accessToken, clearSession } from './auth';
import { apiURL } from './apiBase';

export async function api<T>(path: string, options: RequestInit = {}): Promise<T> {
  let response: Response;
  const headers = new Headers(options.headers);
  headers.set('Content-Type', 'application/json');
  const token = accessToken();
  if (token) headers.set('Authorization', `Bearer ${token}`);
  try {
    response = await fetch(apiURL(path), {
      ...options,
      headers,
    });
  } catch (error) {

    if (options.signal?.aborted) throw error;
    throw new Error('Kunde inte nå servern. Kontrollera att API:et körs.');
  }
  if (!response.ok) {
    if (response.status === 401) await clearSession();
    const body = await response.json().catch(() => null);
    throw new Error(body?.error?.message || 'Anropet misslyckades. Försök igen.');
  }
  if (response.status === 204) return undefined as T;
  return response.json() as Promise<T>;
}

export function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : 'Ett oväntat fel inträffade.';
}
