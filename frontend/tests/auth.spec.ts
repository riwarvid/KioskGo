import { createHash } from 'node:crypto';
import { test, expect } from '@playwright/test';
import type { Page } from '@playwright/test';


const domain = 'https://kioskgo-test.auth.eu-north-1.amazoncognito.com';
const issuer = 'https://cognito-idp.eu-north-1.amazonaws.com/eu-north-1_Test';
const clientID = 'webbtestclient';
const accessToken = 'test-access-token';

function jwt(payload: object) {
  const encode = (value: object) => Buffer.from(JSON.stringify(value)).toString('base64url');
  return `${encode({ alg: 'RS256', typ: 'JWT' })}.${encode(payload)}.test-signature`;
}

async function provider(page: Page, lifetime = 300) {
  let authorization: URLSearchParams;
  let exchanges = 0;
  await page.route('**/api/auth/config', route => route.fulfill({ json: {
    mode: 'cognito', issuer, client_id: clientID, domain,
  } }));
  await page.route(`${domain}/oauth2/authorize?*`, async route => {
    authorization = new URL(route.request().url()).searchParams;
    expect(authorization.get('response_type')).toBe('code');
    expect(authorization.get('client_id')).toBe(clientID);
    expect(authorization.get('code_challenge_method')).toBe('S256');
    expect(authorization.get('nonce')).toBeTruthy();
    expect(authorization.get('client_secret')).toBeNull();
    const callback = new URL(authorization.get('redirect_uri')!);
    callback.searchParams.set('code', 'single-use-test-code');
    callback.searchParams.set('state', authorization.get('state')!);
    await route.fulfill({ contentType: 'text/html; charset=utf-8', body: `<a href="${callback.toString().replaceAll('&', '&amp;')}">Fortsätt inloggningen</a>` });
  });
  await page.route(`${domain}/oauth2/token`, async route => {
    const body = new URLSearchParams(route.request().postData()!);
    expect(body.get('grant_type')).toBe('authorization_code');
    expect(body.get('code')).toBe('single-use-test-code');
    expect(body.get('client_secret')).toBeNull();
    const verifier = body.get('code_verifier')!;
    expect(createHash('sha256').update(verifier).digest('base64url')).toBe(authorization.get('code_challenge'));
    exchanges++;
    const now = Math.floor(Date.now() / 1000);
    await route.fulfill({
      headers: { 'Access-Control-Allow-Origin': '*' },
      json: {
        access_token: accessToken, token_type: 'Bearer', expires_in: lifetime,
        refresh_token: 'test-refresh-token', scope: 'openid',
        id_token: jwt({ iss: issuer, aud: clientID, sub: 'test-user', iat: now, exp: now + lifetime, nonce: authorization.get('nonce') }),
      },
    });
  });
  return { exchanges: () => exchanges };
}

async function signIn(page: Page) {
  await page.getByRole('button', { name: 'Logga in med Cognito' }).click();
  await page.getByRole('link', { name: 'Fortsätt inloggningen' }).click();
  await expect(page.getByRole('button', { name: 'Logga ut', exact: true })).toBeVisible();
}

test('inloggning med PKCE, återöppnad detalj, Bearer-token och utloggning', async ({ page }) => {
  const oidc = await provider(page);
  const tokens: (string | undefined)[] = [];
  await page.route('**/api/kiosks/3**', async route => {
    tokens.push(route.request().headers()['authorization']);
    await route.fulfill({ json: new URL(route.request().url()).pathname.endsWith('/events')
      ? { items: [], limit: 11, offset: 0 }
      : { id: 3, name: 'Inloggningsprov', location: 'Testplats', status: 'active',
          created_at: '2026-10-08T12:00:00Z', updated_at: '2026-10-08T12:00:00Z', archived_at: '2026-10-08T13:00:00Z' },
    });
  });
  await page.goto('/#kiosk/3');
  await expect(page.getByRole('heading', { name: 'Logga in', exact: true })).toBeVisible();
  expect(tokens).toEqual([]);
  await signIn(page);
  await expect(page).toHaveURL(/\/#kiosk\/3$/);
  await expect(page.getByRole('heading', { name: 'Historik', exact: true })).toBeVisible();
  expect(tokens.length).toBeGreaterThan(0);
  expect(tokens.every(value => value === `Bearer ${accessToken}`)).toBe(true);
  expect(oidc.exchanges()).toBe(1);
  const storage = await page.evaluate(() => ({ local: JSON.stringify(localStorage), session: JSON.stringify(sessionStorage) }));
  expect(storage.local).not.toContain(accessToken);
  expect(storage.session).toContain(accessToken);
  expect(storage.session).not.toContain('test-refresh-token');
  await page.reload();
  await expect(page.getByRole('heading', { name: 'Historik', exact: true })).toBeVisible();
  expect(oidc.exchanges()).toBe(1);

  await page.route(`${domain}/logout?*`, async route => {
    const query = new URL(route.request().url()).searchParams;
    expect(query.get('client_id')).toBe(clientID);
    await route.fulfill({ status: 302, headers: { Location: query.get('logout_uri')! }, body: '' });
  });
  await page.getByRole('button', { name: 'Logga ut', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Logga in', exact: true })).toBeVisible();
  expect(await page.evaluate(() => JSON.stringify(sessionStorage))).not.toContain(accessToken);
  await expect(page.getByRole('heading', { name: 'Historik', exact: true })).toHaveCount(0);
});

test('felaktig callback-state avvisas utan kodutbyte eller kioskanrop', async ({ page }) => {
  const oidc = await provider(page);
  let kioskReads = 0;
  page.on('request', request => { if (request.url().includes('/api/kiosks')) kioskReads++; });
  await page.goto('/?code=stolen-code&state=unknown-state');
  await expect(page.getByRole('alert')).toHaveText('Inloggningen misslyckades. Försök igen.');
  await expect(page.getByRole('button', { name: 'Logga in med Cognito' })).toBeEnabled();
  expect(oidc.exchanges()).toBe(0);
  expect(kioskReads).toBe(0);
  await expect(page).toHaveURL('http://127.0.0.1:5173/');
});

test('401 rensar sessionen och kräver ny inloggning', async ({ page }) => {
  await provider(page);
  await page.route('**/api/kiosks?*', route => route.fulfill({ status: 401, json: { error: { code: 'unauthorized', message: 'Logga in igen.' } } }));
  await page.goto('/');
  await page.getByRole('button', { name: 'Logga in med Cognito' }).click();
  await page.getByRole('link', { name: 'Fortsätt inloggningen' }).click();
  await expect(page.getByRole('button', { name: 'Logga in med Cognito' })).toBeVisible();
  await expect(page.getByRole('table')).toHaveCount(0);
  expect(await page.evaluate(() => JSON.stringify(sessionStorage))).not.toContain(accessToken);
});

test('utgången session tar bort verksamhetsvyn', async ({ page }) => {
  await provider(page, 3);
  await page.goto('/');
  await signIn(page);
  await expect(page.getByRole('heading', { name: 'Kiosker', exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Logga in med Cognito' })).toBeVisible({ timeout: 10000 });
  await expect(page.getByRole('heading', { name: 'Kiosker', exact: true })).toHaveCount(0);
});
