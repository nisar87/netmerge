import { test, expect, navigate, waitForRead } from '../fixtures/browser.mjs';

const advice = { process: 'ms-teams.exe', app: 'Microsoft Teams', target: 'link:Wi-Fi', from: 'Wi-Fi', fromLabel: 'Backup Wi-Fi', to: 'Ethernet', toLabel: 'Home fibre', jumps: 3, worst: 1631 };

async function teamsHeldOnWiFi(page, fixture) {
  const st = await fixture.read('state');
  await waitForRead(page, 'state', () => fixture.patch({ state: {
    settings: { appRules: [...st.settings.appRules, { process: 'ms-teams.exe', target: 'link:Wi-Fi' }] },
    snap: { callAdvice: advice } } }));
}

test('a call held on an unsteady line by your rule is shown, and "Let NetMerge choose" removes the rule', async ({ page, fixture }) => {
  await navigate(page, 'overview');
  const box = page.locator('#callAdvice');
  await expect(box).toBeHidden();
  await teamsHeldOnWiFi(page, fixture);
  await expect(box).toBeVisible();
  await expect(box.locator('h3')).toHaveText('Microsoft Teams is on an unsteady line');
  await expect(box).toContainText('Backup Wi-Fi');
  await expect(box).toContainText('jumped 3 times');
  await expect(box).toContainText('up to 1.6 s');
  await expect(box).toContainText('Home fibre has been steady');
  await box.getByRole('button', { name: 'Let NetMerge choose' }).click();
  await expect(box).toBeHidden();
  const s = (await fixture.read('state')).settings;
  expect(s.appRules.map(r => r.process)).toEqual(['mstsc.exe']);
  await navigate(page, 'apps/rules');
  await expect(page.locator('#rulesTbl')).not.toContainText('ms-teams.exe');
});

test('"Keep" keeps the rule and NetMerge is told not to ask again', async ({ page, fixture }) => {
  await navigate(page, 'overview');
  await teamsHeldOnWiFi(page, fixture);
  const box = page.locator('#callAdvice');
  await box.getByRole('button', { name: 'Keep Backup Wi-Fi' }).click();
  await expect(box).toBeHidden();
  const s = (await fixture.read('state')).settings;
  expect(s.appRules.some(r => r.process === 'ms-teams.exe')).toBe(true);
  expect(s.callKeep).toEqual(['ms-teams.exe>link:Wi-Fi']);
});

test('the Apps page says when a rule turns call protection off', async ({ page, fixture }) => {
  await navigate(page, 'apps/rules');
  await expect(page.locator('[data-call-note]')).toHaveCount(0); // Remote Desktop is not a call app
  const st = await fixture.read('state');
  await waitForRead(page, 'state', () => fixture.patch({ state: { settings: { appRules: [...st.settings.appRules, { process: 'ms-teams.exe', target: 'link:Wi-Fi' }] } } }));
  await navigate(page, 'apps/rules');
  await expect(page.locator('[data-call-note="ms-teams.exe"]')).toContainText('keeps them on this line even when it is unsteady');
});
