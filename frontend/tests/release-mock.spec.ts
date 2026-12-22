import { test, expect } from '@playwright/test';

test.skip(process.env.VITE_API_BASE_URL !== 'https://api.example.test', 'Run with VITE_API_BASE_URL=https://api.example.test');

test('CRUD UI uses configured HTTPS API origin with an isolated API double', async ({ page }) => {
  const methods: string[] = [];
  let kiosk = { id: 1, name: 'Provkiosk', location: 'Test', status: 'active', created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z', archived_at: null as string | null };
  await page.route('https://api.example.test/api/**', async route => {
    const request = route.request(), method = request.method(), path = new URL(request.url()).pathname;
    const headers = { 'Access-Control-Allow-Origin': 'http://127.0.0.1:5173', 'Access-Control-Allow-Headers': 'authorization,content-type', 'Access-Control-Allow-Methods': 'GET,HEAD,POST,PATCH,DELETE,OPTIONS' };
    if (method === 'OPTIONS') { await route.fulfill({ status: 204, headers }); return; }
    methods.push(method);
    if (path === '/api/auth/config') { await route.fulfill({ headers, json: { mode: 'local' } }); return; }
    if (path === '/api/kiosks' && method === 'POST') { kiosk = { ...kiosk, ...request.postDataJSON() }; await route.fulfill({ status: 201, headers, json: kiosk }); return; }
    if (path === '/api/kiosks') { await route.fulfill({ headers, json: { items: [], limit: 11, offset: 0 } }); return; }
    if (path.endsWith('/events')) { await route.fulfill({ headers, json: { items: [], limit: 11, offset: 0 } }); return; }
    if (method === 'PATCH') kiosk = { ...kiosk, ...request.postDataJSON() };
    if (method === 'DELETE') { kiosk.archived_at = '2026-01-02T00:00:00Z'; await route.fulfill({ status: 204, headers }); return; }
    await route.fulfill({ headers, json: kiosk });
  });
  await page.goto('/');
  const form = page.getByRole('form', { name: 'Ny kiosk', exact: true });
  await form.getByLabel('Namn', { exact: true }).fill('Provkiosk');
  await form.getByLabel('Plats', { exact: true }).fill('Test');
  await form.getByRole('button', { name: 'Skapa kiosk' }).click();
  await expect(page.getByRole('heading', { name: 'Provkiosk', exact: true })).toBeVisible();
  const edit = page.getByRole('form', { name: 'Redigera kiosk', exact: true });
  await edit.getByRole('combobox', { name: 'Status', exact: true }).selectOption('maintenance');
  await edit.getByRole('button', { name: 'Spara ändringar' }).click();
  await expect(page.getByText('Kiosken sparades.')).toBeVisible();
  page.once('dialog', dialog => dialog.accept());
  await page.getByRole('button', { name: 'Arkivera kiosk', exact: true }).click();
  await expect(page.getByText('Kiosken är arkiverad.')).toBeVisible();
  for (const method of ['GET', 'POST', 'PATCH', 'DELETE']) expect(methods).toContain(method);
});
