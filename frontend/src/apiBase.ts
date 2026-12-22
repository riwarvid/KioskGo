
const configured = (import.meta.env.VITE_API_BASE_URL ?? '').replace(/\/$/, '');
if (configured) {
  const url = new URL(configured);
  if (url.protocol !== 'https:' || url.username || url.password || url.pathname !== '/' || url.search || url.hash) {
    throw new Error('VITE_API_BASE_URL måste vara en HTTPS-origin utan sökväg.');
  }
}
export function apiURL(path: string): string {
  return `${configured}/api${path}`;
}
