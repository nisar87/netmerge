import { test, expect, navigate, waitForRead } from '../fixtures/browser.mjs';

test('Activity › Outages lists each outage with how long it lasted, and per-line totals', async ({ page }) => {
  await navigate(page, 'activity/outages');
  await expect(page.locator('#subnav [aria-current=page]')).toHaveText('Outages');
  const rows = page.locator('#outBox tbody tr');
  await expect(rows).toHaveCount(2);
  await expect(rows.nth(0)).toContainText('Home fibre');
  await expect(rows.nth(0)).toContainText('1 min');
  await expect(rows.nth(0)).toContainText('No internet (still connected to the PC)');
  // NetMerge closed during this one: when it came back is not known
  await expect(rows.nth(1)).toContainText('or later');
  await expect(rows.nth(1)).toContainText('at least 15 min');
  const fibre = page.locator('.out-card[data-line="Ethernet"]');
  await expect(fibre).toContainText('99.90% up');
  await expect(fibre).toContainText('1 outage in 30 days');
  // filter to one line
  await page.locator('#outLine').selectOption('Wi-Fi');
  await expect(rows).toHaveCount(1);
  await expect(page.locator('.out-card')).toHaveCount(1);
});

test('a line that is down shows how long on Overview, with no stale response time or share', async ({ page, fixture }) => {
  await navigate(page, 'overview');
  const fibre = page.locator('.lk[data-n="Ethernet"]');
  await expect(fibre.locator('[data-f=ping]')).toHaveText('14 ms');
  const links = (await fixture.read('state')).snap.links;
  const now = Math.floor(await page.evaluate(() => Date.now()) / 1000);
  await waitForRead(page, 'state', () => fixture.patch({ state: { snap: { links: links.map((l, i) => i ? l : { ...l, healthy: false, delay: 93, outage: { ...l.outage, downSince: now - 4560 } }) } } }));
  await expect(fibre.locator('[data-f=status]')).toHaveText('No internet for 1 h 16 min');
  await expect(fibre.locator('[data-f=ping]')).toHaveText('—');
  await expect(fibre.locator('[data-f=tshare]')).toHaveText('—');
  await expect(fibre.locator('[data-f=q]')).toBeHidden();
  await expect(page.locator('.lk[data-n="Wi-Fi"] [data-f=tshare]')).toHaveText('100%');
});

test('Connections shows each line\'s reliability and opens its outages', async ({ page }) => {
  await navigate(page, 'connections');
  const row = page.locator('#connFound [data-rel="Ethernet"]');
  await expect(row).toContainText('99.90% up');
  await expect(row).toContainText('Last outage:');
  await expect(row).toContainText('1 min');
  await expect(page.locator('#connFound [data-rel="Wi-Fi"]')).toContainText('15 min');
  await row.click();
  await expect(page).toHaveURL(/#\/activity\/outages$/);
  await expect(page.locator('#outLine')).toHaveValue('Ethernet');
  await expect(page.locator('#outBox tbody tr')).toHaveCount(1);
});
