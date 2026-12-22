import { test, expect } from '@playwright/test';
import type { APIRequestContext } from '@playwright/test';


let ids: number[] = [];
test.beforeEach(() => { ids = []; });
test.afterEach(async ({ request }) => {
  for (const id of ids) {
    const response = await request.delete(`/api/kiosks/${id}`);
    expect(response.status()).toBe(204);
  }
});

async function create(request: APIRequestContext, name: string, status = 'active') {
  const response = await request.post('/api/kiosks', { data: { name, location: name, status } });
  expect(response.status()).toBe(201);
  const kiosk = await response.json();
  ids.push(kiosk.id);
  return kiosk;
}

test('skapa, validera, ändra, registrera historik och arkivera i webbläsaren', async ({ page }) => {
  const name = `Webbprov ${Date.now()}`;
  await page.goto('/');
  const createForm = page.getByRole('form', { name: 'Ny kiosk', exact: true });
  await createForm.getByLabel('Namn', { exact: true }).fill('   ');
  await createForm.getByLabel('Plats', { exact: true }).fill('Göteborg, entré A');
  await createForm.getByRole('button', { name: 'Skapa kiosk' }).click();

  await expect(createForm.getByRole('alert')).toBeVisible();
  await expect(createForm.getByLabel('Plats', { exact: true })).toHaveValue('Göteborg, entré A');
  await createForm.getByLabel('Namn', { exact: true }).fill(name);
  const created = page.waitForResponse(r => r.url().endsWith('/api/kiosks') && r.request().method() === 'POST' && r.status() === 201);
  await createForm.getByRole('button', { name: 'Skapa kiosk' }).click();
  const kiosk = await (await created).json();
  ids.push(kiosk.id);
  await expect(page).toHaveURL(new RegExp(`#kiosk/${kiosk.id}$`));
  await expect(page.getByRole('heading', { name, exact: true })).toBeVisible();
  await expect(page.getByText('Inga händelser registrerade.')).toBeVisible();

  const editForm = page.getByRole('form', { name: 'Redigera kiosk', exact: true });
  await editForm.getByRole('combobox', { name: 'Status', exact: true }).selectOption('maintenance');
  await editForm.getByRole('button', { name: 'Spara ändringar' }).click();
  await expect(page.getByText('Kiosken sparades.')).toBeVisible();
  await expect(editForm.getByRole('combobox', { name: 'Status', exact: true })).toHaveValue('maintenance');

  const eventForm = page.getByRole('form', { name: 'Ny händelse', exact: true });
  await eventForm.getByLabel('Beskrivning').fill('Skärm bytt');
  await eventForm.getByLabel('Händelsetyp').selectOption('component_replacement');
  await eventForm.getByLabel('Tidpunkt').fill('2026-10-08T14:30');
  await eventForm.getByRole('button', { name: 'Lägg till händelse' }).click();
  await expect(page.locator('.history')).toContainText('Skärm bytt');
  await expect(page.locator('.history time')).toHaveAttribute('datetime', '2026-10-08T12:30:00Z');
  await expect(eventForm.getByLabel('Beskrivning')).toHaveValue('');

  await eventForm.getByLabel('Beskrivning').fill('Tidigare service');
  await eventForm.getByLabel('Händelsetyp').selectOption('service');
  await eventForm.getByLabel('Tidpunkt').fill('2026-10-07T09:00');
  await eventForm.getByRole('button', { name: 'Lägg till händelse' }).click();
  await expect(page.locator('.history li').first()).toContainText('Tidigare service');

  page.once('dialog', dialog => dialog.accept());
  await page.getByRole('button', { name: 'Arkivera kiosk', exact: true }).click();
  await expect(page.getByText('Kiosken är arkiverad.')).toBeVisible();
  await expect(editForm).toHaveCount(0);
  await expect(eventForm).toHaveCount(0);
  await page.reload();
  await expect(page.locator('.history li')).toHaveCount(2);
  await expect(page.getByText('Kiosken är arkiverad.')).toBeVisible();
  await page.getByRole('link', { name: 'Alla kiosker' }).click();
  await page.getByLabel('Sök namn eller plats').fill(name);
  await page.getByRole('button', { name: 'Sök', exact: true }).click();
  await expect(page.getByText('Inga kiosker hittades.')).toBeVisible();
});

test('kombinera sökning och status, bläddra och visa tomma resultat', async ({ page, request }) => {
  const prefix = `Sidprov ${Date.now()}`;
  for (let i = 0; i < 11; i++) await create(request, `${prefix} ${i}`);
  const faulty = await create(request, `${prefix} Fel`, 'faulty');
  await page.goto('/');
  await page.getByLabel('Sök namn eller plats').fill(prefix.toLowerCase());
  await page.getByLabel('Filtrera status').selectOption('active');
  await page.getByRole('button', { name: 'Sök', exact: true }).click();
  const rows = page.locator('tbody tr');
  await expect(rows).toHaveCount(10);
  const pages = page.getByRole('navigation', { name: 'Sidor i kiosklistan' });
  await expect(pages.getByRole('button', { name: 'Föregående' })).toBeDisabled();
  await pages.getByRole('button', { name: 'Nästa' }).click();
  await expect(rows).toHaveCount(1);
  await expect(pages).toContainText('Sida 2');
  await expect(pages.getByRole('button', { name: 'Nästa' })).toBeDisabled();
  await page.getByLabel('Filtrera status').selectOption('faulty');
  await page.getByRole('button', { name: 'Sök', exact: true }).click();
  await expect(rows).toHaveCount(1);
  await expect(rows.first()).toContainText(faulty.name);
  await expect(pages).toContainText('Sida 1');
  await page.getByLabel('Sök namn eller plats').fill(`${prefix} saknas`);
  await page.getByRole('button', { name: 'Sök', exact: true }).click();
  await expect(page.getByText('Inga kiosker hittades.')).toBeVisible();
});

test('historiken visar tio händelser per sida', async ({ page, request }) => {
  const kiosk = await create(request, `Historikprov ${Date.now()}`);
  for (let i = 0; i < 11; i++) {
    const response = await request.post(`/api/kiosks/${kiosk.id}/events`, {
      data: { type: 'service', description: `Service ${i}`, occurred_at: `2026-10-08T10:${String(i).padStart(2, '0')}:00Z` },
    });
    expect(response.status()).toBe(201);
  }
  await page.goto(`/#kiosk/${kiosk.id}`);
  const history = page.locator('.history li');
  await expect(history).toHaveCount(10);
  const pages = page.getByRole('navigation', { name: 'Sidor i historiken' });
  await pages.getByRole('button', { name: 'Nästa' }).click();
  await expect(history).toHaveCount(1);
  await expect(history.first()).toContainText('Service 10');
  await expect(pages.getByRole('button', { name: 'Nästa' })).toBeDisabled();
  await pages.getByRole('button', { name: 'Föregående' }).click();
  await expect(history).toHaveCount(10);
  await expect(history.first()).toContainText('Service 0');
});

test('visa API-fel, försök igen och läs sidan på mobilbredd', async ({ page }) => {
  const errors: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.setViewportSize({ width: 390, height: 844 });
  const path = '**/api/kiosks?*';
  await page.route(path, route => route.fulfill({
    status: 503, contentType: 'application/json',
    body: JSON.stringify({ error: { code: 'unavailable', message: 'Tillfälligt testfel.' } }),
  }));
  await page.goto('/');
  await expect(page.getByRole('alert')).toHaveText('Tillfälligt testfel.');
  await page.unroute(path);
  await page.getByRole('button', { name: 'Försök igen' }).click();
  await expect(page.getByRole('alert')).toHaveCount(0);
  await expect(page.getByText('Hämtar kiosker…')).toHaveCount(0);
  expect(await page.evaluate(() => document.body.scrollWidth <= window.innerWidth)).toBe(true);
  expect(errors).toEqual([]);
});
