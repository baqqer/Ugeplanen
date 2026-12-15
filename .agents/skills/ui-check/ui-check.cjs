#!/usr/bin/env node
// UI check for Ugeplanen: builds and starts the server against a throwaway
// plan file, seeds it, screenshots every page across languages, viewports
// (tablet first: it is the primary target; phones must work well too),
// color schemes and setting modes, runs the main interactions, and reports
// console errors, failed requests, layout problems and persistence mismatches.
//
// Usage (from the repository root):
//   node .agents/skills/ui-check/ui-check.cjs [--quick] [--out DIR] [--skip-interactions]
//
// Requires Go and the `playwright` Node package with a Chromium browser.
// Playwright is a local tool only; it is not a project dependency.
// Exit code: 0 = no issues, 1 = issues found, 2 = setup failure.

'use strict';

const { spawn, execFileSync } = require('child_process');
const fs = require('fs');
const os = require('os');
const path = require('path');

let chromium, devices;
try {
  ({ chromium, devices } = require('playwright'));
} catch (e) {
  console.error('The `playwright` package is not available. Install it outside this repo (e.g. `npm i -g playwright && npx playwright install chromium`).');
  process.exit(2);
}

// iPadOS 13+ Safari's default ("Request Desktop Website") user agent.
const IPADOS_DESKTOP_UA = 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15';

// ---------------------------------------------------------------- options --
const args = process.argv.slice(2);
const opt = {
  quick: args.includes('--quick'),
  skipInteractions: args.includes('--skip-interactions'),
  out: (() => {
    const i = args.indexOf('--out');
    if (i !== -1 && args[i + 1]) return path.resolve(args[i + 1]);
    const stamp = new Date().toISOString().replace(/[:.]/g, '-');
    return path.join(os.tmpdir(), `ugeplanen-ui-check-${stamp}`);
  })(),
};

const PORT = 9000; // hardcoded in main.go
const MIN_TOUCH_TARGET = 40; // px, smallest acceptable tap target on tablets and phones
const BASE = `http://localhost:${PORT}`;
const REPO = process.cwd();
const DAYS = ['monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday', 'sunday'];
const DAY_NAMES = {
  monday: ['Mandag', 'Monday'], tuesday: ['Tirsdag', 'Tuesday'], wednesday: ['Onsdag', 'Wednesday'],
  thursday: ['Torsdag', 'Thursday'], friday: ['Fredag', 'Friday'], saturday: ['Lørdag', 'Saturday'],
  sunday: ['Søndag', 'Sunday'],
};
const ESCAPE_TITLE = '<b>escape-test</b>';
// Next week is folded away by default; open it so screenshots and interactions can see it.
const OPEN_NEXT_WEEK = () => { try { localStorage.setItem('ugeplanen.nextWeekOpen', '1'); } catch (e) {} };
const LONG_TITLE = 'A very long task title that should wrap nicely inside the day card without overflowing the layout on narrow screens';

const DEFAULT_SETTINGS = {
  language: 'da', desktop_layout: 'horizontal', mobile_layout: 'vertical',
  show_passed_days: true, highlight_today: true, show_dates: true, show_week_number: true,
  auto_reset_week: false, days_shown: 0,
  completion_widgets: [], widgets_include_adhoc: true,
  motivation_enabled: false, motivation_mode: 'mix', motivation_messages: [],
};
const ALL_WIDGETS = ['all', 'default', 'red', 'green', 'blue', 'yellow', 'purple'];


const issues = [];
const notes = [];
const screenshots = [];
const issue = (where, msg) => { issues.push({ where, msg }); console.log(`  ISSUE [${where}] ${msg}`); };

// ---------------------------------------------------------------- helpers --
async function http(method, urlPath, body) {
  const res = await fetch(BASE + urlPath, {
    method,
    headers: body ? { 'Content-Type': 'application/json' } : undefined,
    body: body ? JSON.stringify(body) : undefined,
    redirect: 'manual',
  });
  return res;
}

async function serverUp() {
  try { return (await fetch(BASE + '/')).ok; } catch { return false; }
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

function readPlan(planPath) {
  return JSON.parse(fs.readFileSync(planPath, 'utf8'));
}

// Desktop browsers show the week grid only with the vertical layout (horizontal
// gets the swipe view), so the grid interactions switch to it with this.
let layoutOverride = {};

async function saveSettings(overrides) {
  const res = await http('POST', '/api/save', { ...DEFAULT_SETTINGS, ...layoutOverride, ...overrides });
  if (!res.ok) throw new Error(`/api/save returned ${res.status}`);
}

function seedTemplate() {
  const plan = {};
  DAYS.forEach((d, i) => {
    plan[d] = {
      day_name_da: DAY_NAMES[d][0],
      day_name_en: DAY_NAMES[d][1],
      tasks: [
        { id: `seed_${d}_1`, time: '07:30', title: 'Morgenmad', done: false, color: 'green' },
        { id: `seed_${d}_2`, time: '17:00', title: i === 0 ? LONG_TITLE : 'Aftensmad', done: false, color: ['default', 'red', 'blue', 'yellow', 'purple', 'green', 'default'][i] },
      ],
    };
  });
  plan.monday.tasks.push({ id: 'seed_monday_3', time: '', title: ESCAPE_TITLE, done: false, color: 'default' });
  plan.sunday.tasks = []; // one empty day to show the "no tasks" state
  return plan;
}

// ------------------------------------------------------------ page checks --
async function checkPage(page, where, { kind, vpName, language, isDashboard }) {
  const lang = await page.getAttribute('html', 'lang');
  if (lang !== language) issue(where, `<html lang> is "${lang}", expected "${language}"`);

  const result = await page.evaluate((MIN) => {
    const doc = document.documentElement;
    const controls = document.querySelector('.controls');
    return {
      isMobileClass: document.body.classList.contains('is-mobile'),
      isTabletClass: document.body.classList.contains('is-tablet'),
      controlsDirection: controls ? getComputedStyle(controls).flexDirection : null,
      overflowX: doc.scrollWidth - doc.clientWidth,
      overflowCulprit: (() => {
        // Outermost element that extends past the right edge of the viewport.
        const W = doc.clientWidth;
        for (const el of document.querySelectorAll('body *')) {
          const r = el.getBoundingClientRect();
          if (r.width > 0 && r.right > W + 1) {
            return `${el.tagName.toLowerCase()}${el.id ? '#' + el.id : ''}${[...el.classList].map((c) => '.' + c).join('')}`;
          }
        }
        return null;
      })(),
      boldEscape: [...document.querySelectorAll('b')].some((b) => b.textContent === 'escape-test'),
      literalEscape: document.body.innerText.includes('<b>escape-test</b>'),
      smallTargets: (() => {
        // Visible interactive elements smaller than the minimum tap size.
        // Checkboxes and radios are measured by their label, which is what gets tapped.
        const sel = 'a.btn, button, input:not([type=checkbox]):not([type=radio]), select, label.checkbox-container, label.quick-add-kind-option, label.quick-add-color';
        const small = [];
        for (const el of document.querySelectorAll(sel)) {
          // A task's checkbox sits inside its row, and the whole row is the tap target.
          if (el.closest('.task-item') && el.matches('label.checkbox-container')) continue;
          const r = el.getBoundingClientRect();
          if (r.width === 0 || r.height === 0 || getComputedStyle(el).visibility === 'hidden') continue;
          if (Math.min(r.width, r.height) < MIN) {
            small.push(`${el.tagName.toLowerCase()}${[...el.classList].map((c) => '.' + c).join('')} ${Math.round(r.width)}x${Math.round(r.height)}`);
          }
        }
        return small;
      })(),
    };
  }, MIN_TOUCH_TARGET);

  const deviceClass = result.isMobileClass ? 'is-mobile' : result.isTabletClass ? 'is-tablet' : 'none';
  notes.push(`${vpName}: device class ${deviceClass}`);
  if (kind === 'tablet') {
    if (result.isMobileClass) issue(where, 'body.is-mobile (phone layout) was set on a tablet');
    if (!result.isTabletClass) issue(where, 'body.is-tablet was not set on a tablet');
    if (result.controlsDirection && result.controlsDirection !== 'row') {
      issue(where, `.controls flex-direction is "${result.controlsDirection}" on a tablet, expected "row"`);
    }
  }
  if (kind === 'desktop' && (result.isMobileClass || result.isTabletClass)) {
    issue(where, `body.${deviceClass} was set on desktop`);
  }
  if (kind === 'phone') {
    if (!result.isMobileClass) issue(where, 'body.is-mobile was not set on a phone');
    if (result.controlsDirection && result.controlsDirection !== 'row') {
      issue(where, `.controls flex-direction is "${result.controlsDirection}" on mobile, expected "row"`);
    }
  }
  if (kind !== 'desktop' && result.smallTargets.length) {
    const unique = [...new Set(result.smallTargets.map((t) => t.replace(/ \d+x\d+$/, '')))];
    issue(where, `${result.smallTargets.length} tap target(s) under ${MIN_TOUCH_TARGET}px: ${unique.slice(0, 6).join(', ')}${unique.length > 6 ? ', ...' : ''}`);
  }
  if (result.overflowX > 1) {
    issue(where, `page scrolls horizontally by ${result.overflowX}px` + (result.overflowCulprit ? ` (widest: ${result.overflowCulprit})` : ''));
  }
  if (isDashboard) {
    if (result.boldEscape) issue(where, 'task title HTML was rendered as markup (escaping broken)');
    if (!result.literalEscape) issue(where, 'escape-test task title not shown literally');
  }
}

function watchPage(page, whereRef) {
  page.on('console', (msg) => { if (msg.type() === 'error') issue(whereRef.where, `console error: ${msg.text()}`); });
  page.on('pageerror', (err) => issue(whereRef.where, `uncaught JS error: ${err.message}`));
  page.on('requestfailed', (req) => issue(whereRef.where, `request failed: ${req.url()} (${req.failure()?.errorText})`));
  page.on('response', (res) => { if (res.status() >= 400) issue(whereRef.where, `HTTP ${res.status()} for ${res.url()}`); });
}

// ------------------------------------------------------------ screenshots --
async function runMatrix(browser) {
  const languages = opt.quick ? ['da'] : ['da', 'en'];
  const schemes = opt.quick ? ['light'] : ['light', 'dark'];
  const modes = opt.quick ? ['default'] : ['default', 'widgets', 'days3'];
  // Tablets are the primary target; phones must work well; desktop must work.
  const viewports = [
    { name: 'tablet-landscape', context: { ...devices['iPad (gen 7) landscape'] }, kind: 'tablet' },
    { name: 'tablet-portrait', context: { ...devices['iPad (gen 7)'] }, kind: 'tablet' },
    { name: 'android-tablet', context: { ...devices['Galaxy Tab S4'] }, kind: 'tablet' },
    // iPadOS 13+ Safari sends a desktop Mac user agent; it must still count as a tablet.
    { name: 'ipados-desktop-ua', context: { ...devices['iPad (gen 7) landscape'], userAgent: IPADOS_DESKTOP_UA }, kind: 'tablet' },
    { name: 'phone', context: { ...devices['iPhone 13'] }, kind: 'phone' },
    { name: 'desktop', context: { viewport: { width: 1366, height: 900 } }, kind: 'desktop' },
  ];
  const pages = [
    { name: 'dashboard', path: '/', isDashboard: true },
    { name: 'settings', path: '/settings' },
    { name: 'templates', path: '/templates' },
  ];

  for (const language of languages) {
    for (const mode of modes) {
      // days3: the dashboard shows 3 days starting today instead of two weeks.
      // widgets and days3 also turn on every completion widget and the motivational
      // messages at the top of the dashboard.
      await saveSettings({ language, days_shown: mode === 'days3' ? 3 : 0, completion_widgets: mode === 'default' ? [] : ALL_WIDGETS, motivation_enabled: mode !== 'default' });
      for (const vp of viewports) {
        for (const scheme of schemes) {
          const context = await browser.newContext({ ...vp.context, colorScheme: scheme });
          await context.addInitScript(OPEN_NEXT_WEEK);
          const page = await context.newPage();
          const whereRef = { where: '' };
          watchPage(page, whereRef);
          for (const p of pages) {
            const name = `${p.name}_${language}_${vp.name}_${scheme}_${mode}`;
            whereRef.where = name;
            const res = await page.goto(BASE + p.path, { waitUntil: 'networkidle' });
            if (!res || res.status() !== 200) issue(name, `page returned ${res && res.status()}`);
            await checkPage(page, name, { kind: vp.kind, vpName: vp.name, language, isDashboard: p.isDashboard });
            const file = path.join(opt.out, `${name}.png`);
            await page.screenshot({ path: file, fullPage: true });
            screenshots.push(file);
          }
          await context.close();
        }
      }
    }
  }
}

// ----------------------------------------------------------- interactions --
async function runInteractions(browser, planPath) {
  console.log('Interactions:');
  layoutOverride = { desktop_layout: 'vertical' };
  await saveSettings({ language: 'da' });
  // The week grid only exists in desktop browsers now (phones and tablets get the
  // swipe view, checked further down), so the grid actions run in desktop Safari:
  // an Apple user agent, so the quick-add form gets the native time picker.
  const context = await browser.newContext({ ...devices['Desktop Safari'] });
  await context.addInitScript(OPEN_NEXT_WEEK);
  const page = await context.newPage();
  const whereRef = { where: 'interactions' };
  watchPage(page, whereRef);
  page.on('dialog', (d) => d.accept());

  const step = async (name, fn) => {
    whereRef.where = `interaction:${name}`;
    try { await fn(); console.log(`  ok   ${name}`); } catch (e) { issue(whereRef.where, e.message); }
  };
  const currentDay = (plan, day) => plan.week_plan[day].tasks;

  await page.goto(BASE + '/', { waitUntil: 'networkidle' });

  await step('toggle task checkbox', async () => {
    // The real input is visually hidden behind a custom checkmark; click what a user clicks.
    const row = page.locator('#day-next-monday .task-item').first();
    const id = await row.locator('.task-checkbox').getAttribute('data-task-id');
    // Wait and click together: a fast response can arrive before a later wait starts.
    await Promise.all([page.waitForResponse((r) => r.url().endsWith('/api/toggle-task')), row.locator('.checkmark').click()]);
    await sleep(200);
    const t = readPlan(planPath).next_week_plan.monday.tasks.find((x) => x.id === id);
    if (!t || !t.done) throw new Error('task not saved as done in plan.json');
  });

  await step('completion widgets follow a toggle', async () => {
    await saveSettings({ language: 'da', completion_widgets: ['all', 'green'] });
    await page.goto(BASE + '/', { waitUntil: 'networkidle' });
    const read = async (key) => {
      const w = page.locator(`.completion-widget[data-widget="${key}"]`);
      return { done: Number(await w.getAttribute('data-done')), total: Number(await w.getAttribute('data-total')), text: await w.getAttribute('title'), complete: await w.evaluate((el) => el.classList.contains('is-complete')), value: await w.locator('.completion-widget-value').textContent() };
    };
    const allBefore = await read('all');
    const greenBefore = await read('green');
    // The circles count today's tasks only: a task on another day must not move them.
    const todayCard = '.day-card.is-today[id^="day-current-"]';
    const otherId = await page.locator('.week-section .day-card:not(.is-today)[id^="day-current-"] .task-item:not(.is-done)').first().getAttribute('data-task-id');
    const other = page.locator(`.week-section .task-item[data-task-id="${otherId}"]`);
    // Wait for the response together with the click: a fast server can answer before a later wait starts.
    await Promise.all([page.waitForResponse((r) => r.url().endsWith('/api/toggle-task')), other.locator('.checkmark').click()]);
    if ((await read('all')).done !== allBefore.done) throw new Error('a task on another day moved the circles');
    // Wait for the response together with the click: a fast server can answer before a later wait starts.
    await Promise.all([page.waitForResponse((r) => r.url().endsWith('/api/toggle-task')), other.locator('.checkmark').click()]);
    const id = await page.locator(`${todayCard} .task-item.color-green:not(.is-done)`).first().getAttribute('data-task-id');
    const row = page.locator(`${todayCard} .task-item[data-task-id="${id}"]`);
    // Wait for the response together with the click: a fast server can answer before a later wait starts.
    await Promise.all([page.waitForResponse((r) => r.url().endsWith('/api/toggle-task')), row.locator('.checkmark').click()]);
    const allAfter = await read('all');
    const greenAfter = await read('green');
    if (allAfter.done !== allBefore.done + 1 || greenAfter.done !== greenBefore.done + 1) throw new Error(`widgets did not count the toggle: all ${allBefore.done}->${allAfter.done}, green ${greenBefore.done}->${greenAfter.done}`);
    const want = `Grøn: ${greenAfter.done} / ${greenAfter.total} (${Math.floor(greenAfter.done * 100 / greenAfter.total)}%)`;
    if (greenAfter.text !== want) throw new Error(`green widget says ${greenAfter.text}, want ${want}`);
    if (greenAfter.complete !== (greenAfter.done === greenAfter.total)) throw new Error('green circle filled state is wrong');
    if (greenAfter.value !== `${Math.floor(greenAfter.done * 100 / greenAfter.total)}%`) throw new Error(`green circle shows ${greenAfter.value}`);
    await page.reload({ waitUntil: 'networkidle' });
    const reloaded = await read('green');
    if (reloaded.done !== greenAfter.done || reloaded.total !== greenAfter.total) throw new Error('server count differs from the live count after reload');
    // Wait for the response together with the click: a fast server can answer before a later wait starts.
    await Promise.all([page.waitForResponse((r) => r.url().endsWith('/api/toggle-task')), row.locator('.checkmark').click()]);
    await saveSettings({ language: 'da' });
    await page.goto(BASE + '/', { waitUntil: 'networkidle' });
  });

  await step('cancel quick-add', async () => {
    const card = page.locator('#day-next-tuesday');
    const form = card.locator('.quick-add-task-form');
    await card.locator('.btn-toggle-quick-add').click();
    if (!(await form.isVisible())) throw new Error('quick-add form did not open');
    await card.locator('.quick-add-title').fill('ui-check cancelled');
    await card.locator('.btn-quick-cancel').click();
    if (await form.isVisible()) throw new Error('quick-add form still open after Cancel');
    await card.locator('.btn-toggle-quick-add').click();
    if ((await card.locator('.quick-add-title').inputValue()) !== '') throw new Error('Cancel did not clear the title');
    await page.keyboard.press('Escape');
    if (await form.isVisible()) throw new Error('quick-add form still open after Escape');
    if (readPlan(planPath).next_week_plan.tuesday.tasks.some((x) => x.title === 'ui-check cancelled')) {
      throw new Error('cancelled task was saved');
    }
  });

  await step('quick-add recurring task', async () => {
    const card = page.locator('#day-next-tuesday');
    await card.locator('.btn-toggle-quick-add').click();
    await card.locator('.quick-add-task-form .quick-add-kind-option:has(input[value=recurring])').click();
    const placeholder = await card.locator('.quick-add-title').getAttribute('placeholder');
    if (placeholder !== 'Tilføj opgave hver tirsdag') throw new Error(`unexpected recurring placeholder: ${placeholder}`);
    await card.locator('.quick-add-title').fill('ui-check recurring');
    await Promise.all([page.waitForNavigation({ waitUntil: 'networkidle' }), card.locator('.btn-quick-add').click()]);
    const plan = readPlan(planPath);
    for (const week of ['template_plan', 'week_plan', 'next_week_plan']) {
      const t = plan[week].tuesday.tasks.find((x) => x.title === 'ui-check recurring');
      if (!t || t.adhoc) throw new Error(`recurring task not saved as a template task in ${week}`);
    }
  });

  await step('edit and delete a task on one day', async () => {
    const card = page.locator('#day-next-tuesday');
    await card.locator('.btn-toggle-edit').click();
    if ((await card.locator('.btn-toggle-edit').getAttribute('aria-pressed')) !== 'true') throw new Error('edit button not pressed');
    await card.locator('.task-item', { hasText: 'ui-check recurring' }).click();
    const form = card.locator('.task-edit-form');
    if (!(await form.isVisible())) throw new Error('edit form did not open');
    if ((await form.locator('.task-edit-title').inputValue()) !== 'ui-check recurring') throw new Error('edit form not filled in');
    if (readPlan(planPath).next_week_plan.tuesday.tasks.find((x) => x.title === 'ui-check recurring').done) {
      throw new Error('tapping in edit mode ticked the task');
    }
    await form.locator('.task-edit-title').fill('ui-check edited');
    await form.locator('.quick-add-color:has(input[value=purple])').click();
    await form.locator('.quick-add-time').fill('09:00'); // Apple: native time input
    await Promise.all([page.waitForNavigation({ waitUntil: 'networkidle' }), form.locator('.btn-task-save').click()]);
    let plan = readPlan(planPath);
    const t = plan.next_week_plan.tuesday.tasks.find((x) => x.title === 'ui-check edited');
    if (!t || t.color !== 'purple' || t.time !== '09:00') throw new Error(`edit not saved: ${JSON.stringify(t)}`);
    if (!plan.template_plan.tuesday.tasks.some((x) => x.title === 'ui-check recurring')) throw new Error('editing on the dashboard changed the template');
    if (!plan.week_plan.tuesday.tasks.some((x) => x.title === 'ui-check recurring')) throw new Error('editing next week changed this week');

    await card.locator('.btn-toggle-edit').click();
    await card.locator('.task-item', { hasText: 'ui-check edited' }).click();
    await Promise.all([page.waitForNavigation({ waitUntil: 'networkidle' }), card.locator('.task-edit-form .btn-task-delete').click()]);
    plan = readPlan(planPath);
    if (plan.next_week_plan.tuesday.tasks.some((x) => x.title === 'ui-check edited')) throw new Error('task not deleted');
    if (!plan.template_plan.tuesday.tasks.some((x) => x.title === 'ui-check recurring')) throw new Error('deleting on the dashboard changed the template');
  });

  await step('time picker and clear button (Apple)', async () => {
    const card = page.locator('#day-next-tuesday');
    await card.locator('.btn-toggle-quick-add').click();
    const time = card.locator('.quick-add-task-form .quick-add-time');
    if ((await time.getAttribute('type')) !== 'time') throw new Error('Apple browser did not get a native time input');
    if (!(await card.locator('.quick-add-task-form .quick-add-time-hint').isVisible())) throw new Error('"Tid (valgfri)" hint not shown on the empty time field');
    if (await card.locator('.quick-add-task-form .btn-clear-time').isVisible()) throw new Error('clear button shown before a time is set');
    await time.fill('07:15');
    if (!(await card.locator('.quick-add-task-form .btn-clear-time').isVisible())) throw new Error('clear button not shown after setting a time');
    await card.locator('.quick-add-task-form .btn-clear-time').click();
    if ((await time.inputValue()) !== '') throw new Error('clear button did not remove the time');
    if (await card.locator('.quick-add-task-form .btn-clear-time').isVisible()) throw new Error('clear button still shown after clearing');
    await card.locator('.btn-quick-cancel').click();
  });

  await step('quick-add ad-hoc task', async () => {
    const card = page.locator('#day-next-tuesday');
    await card.locator('.btn-toggle-quick-add').click();
    const placeholder = await card.locator('.quick-add-title').getAttribute('placeholder');
    if (placeholder !== 'Tilføj opgave til denne dag') throw new Error(`unexpected ad-hoc placeholder: ${placeholder}`);
    await card.locator('.quick-add-task-form .quick-add-time').fill('12:00');
    await card.locator('.quick-add-title').fill('ui-check ad-hoc');
    await card.locator('.quick-add-task-form .quick-add-color:has(input[value=red])').click();
    await Promise.all([page.waitForNavigation({ waitUntil: 'networkidle' }), card.locator('.btn-quick-add').click()]);
    const t = readPlan(planPath).next_week_plan.tuesday.tasks.find((x) => x.title === 'ui-check ad-hoc');
    if (!t || !t.adhoc) throw new Error('ad-hoc task not saved in plan.json');
    if (t.color !== 'red') throw new Error(`chosen color not saved (got ${t.color})`);
    if (!(await page.locator('#day-next-tuesday .adhoc-task-item.color-red', { hasText: 'ui-check ad-hoc' }).count())) {
      throw new Error('ad-hoc task not shown in red after reload');
    }
    if (!(await page.locator('#day-next-tuesday .adhoc-task-item', { hasText: 'ui-check ad-hoc' }).count())) {
      throw new Error('ad-hoc task not shown after reload');
    }
  });

  await step('delete ad-hoc task (edit mode)', async () => {
    const card = page.locator('#day-next-tuesday');
    const item = card.locator('.adhoc-task-item', { hasText: 'ui-check ad-hoc' });
    if (await item.locator('button').count()) throw new Error('ad-hoc task still has its own delete button');
    await card.locator('.btn-toggle-edit').click();
    await item.click();
    await Promise.all([page.waitForNavigation({ waitUntil: 'networkidle' }), card.locator('.task-edit-form .btn-task-delete').click()]);
    if (readPlan(planPath).next_week_plan.tuesday.tasks.some((x) => x.title === 'ui-check ad-hoc')) {
      throw new Error('ad-hoc task still in plan.json after delete');
    }
    if (await item.count()) throw new Error('ad-hoc task still shown after delete');
  });

  await step('row tap toggles task', async () => {
    await page.goto(BASE + '/', { waitUntil: 'networkidle' });
    const row = page.locator('#day-next-wednesday .task-item').first();
    const id = await row.locator('.task-checkbox').getAttribute('data-task-id');
    await Promise.all([page.waitForResponse((r) => r.url().endsWith('/api/toggle-task')), row.locator('.task-title').click()]);
    await sleep(200);
    const t = readPlan(planPath).next_week_plan.wednesday.tasks.find((x) => x.id === id);
    if (!t || !t.done) throw new Error('row tap did not save task as done');
  });

  await step('save settings page', async () => {
    await page.goto(BASE + '/settings', { waitUntil: 'networkidle' });
    await page.locator('label.checkbox-container:has(#settings-show-dates)').click();
    if (await page.locator('#settings-show-dates').isChecked()) throw new Error('clicking the label did not uncheck show_dates');
    await page.locator('label.checkbox-container:has(.settings-widget[value=red])').click();
    await page.locator('label.checkbox-container:has(.settings-widget[value=all])').click();
    await page.locator('label.checkbox-container:has(#settings-widgets-include-adhoc)').click();
    await page.locator('label.checkbox-container:has(#settings-motivation-enabled)').click();
    await page.locator('#settings-motivation-mode').selectOption('own');
    await page.locator('#settings-motivation-messages').fill('  Bliv ved!  \n\nDu kan godt\n');
    await Promise.all([
      page.waitForResponse((r) => r.url().endsWith('/api/save')),
      page.locator('#btn-save-settings').click(),
    ]);
    await sleep(200);
    const s = readPlan(planPath).settings;
    if (s.show_dates !== false) throw new Error('show_dates not saved as false');
    if (s.language !== 'da' || s.show_week_number !== true) throw new Error('other settings changed unexpectedly');
    if ((s.completion_widgets || []).join(',') !== 'all,red') throw new Error(`widgets saved as ${JSON.stringify(s.completion_widgets)}, want all,red`);
    if (s.widgets_include_adhoc !== false) throw new Error('widgets_include_adhoc not saved as false');
    if (s.motivation_enabled !== true || s.motivation_mode !== 'own') throw new Error('motivation settings not saved');
    if ((s.motivation_messages || []).join('|') !== 'Bliv ved!|Du kan godt') throw new Error(`own messages saved as ${JSON.stringify(s.motivation_messages)}`);
    await page.goto(BASE + '/', { waitUntil: 'networkidle' });
    const shown = await page.locator('header .motivation-text').textContent();
    if (!['Bliv ved!', 'Du kan godt'].includes(shown)) throw new Error(`header shows ${shown}, want one of the own messages`);
    await saveSettings({ language: 'da' });
  });

  await step('save template editor unchanged (round-trip)', async () => {
    const before = readPlan(planPath).template_plan;
    await page.goto(BASE + '/templates', { waitUntil: 'networkidle' });
    await Promise.all([
      page.waitForResponse((r) => r.url().endsWith('/api/save-template')),
      page.locator('#btn-save-template-form').click(),
    ]);
    await sleep(300);
    const after = readPlan(planPath).template_plan;
    for (const d of DAYS) {
      // The editor sorts tasks by time on save, so compare contents, not order.
      const a = before[d].tasks.map((t) => `${t.time}|${t.title}|${t.color}`).sort().join(',');
      const b = after[d].tasks.map((t) => `${t.time}|${t.title}|${t.color}`).sort().join(',');
      if (a !== b) throw new Error(`template for ${d} changed on save: [${a}] -> [${b}]`);
    }
  });

  await step('saving the template keeps done marks', async () => {
    await page.goto(BASE + '/', { waitUntil: 'networkidle' });
    const row = page.locator('#day-next-wednesday .task-item:not(.adhoc-task-item)').first();
    const id = await row.locator('.task-checkbox').getAttribute('data-task-id');
    if (!readPlan(planPath).next_week_plan.wednesday.tasks.find((x) => x.id === id).done) {
      await row.locator('.checkbox-container').click();
      await page.waitForResponse((r) => r.url().endsWith('/api/toggle-task'));
      await sleep(200);
    }
    await page.goto(BASE + '/templates', { waitUntil: 'networkidle' });
    await Promise.all([
      page.waitForResponse((r) => r.url().endsWith('/api/save-template')),
      page.locator('#btn-save-template-form').click(),
    ]);
    await sleep(300);
    const t = readPlan(planPath).next_week_plan.wednesday.tasks.find((x) => x.id === id);
    if (!t || !t.done) throw new Error('saving the template un-ticked a done task');
  });

  await step('reset this week from settings', async () => {
    await page.goto(BASE + '/settings', { waitUntil: 'networkidle' });
    await Promise.all([page.waitForNavigation({ waitUntil: 'networkidle' }), page.locator('.btn-reset-week').click()]);
    if (new URL(page.url()).pathname !== '/') throw new Error(`reset did not return to the dashboard: ${page.url()}`);
    const plan = readPlan(planPath);
    for (const d of DAYS) {
      if (plan.week_plan[d].tasks.some((x) => !x.adhoc && x.done)) throw new Error(`template task on ${d} still done after reset`);
    }
  });

  await step('pick a color with the swatches in the template editor', async () => {
    await page.goto(BASE + '/templates', { waitUntil: 'networkidle' });
    const body = page.locator('#tasks-body-wednesday');
    const row = body.locator('.task-row', { has: page.locator('.input-title[value="Morgenmad"]') });
    if ((await row.locator('.quick-add-color input:checked').getAttribute('value')) !== 'green') {
      throw new Error('saved color not shown as the checked swatch');
    }
    await row.locator('.quick-add-color:has(input[value=yellow])').click();
    // A new row gets its own swatch group, starting at the default color
    await page.locator('.btn-add-task[data-day=wednesday]').click();
    const newRow = body.locator('.task-row').last();
    if ((await newRow.locator('.quick-add-color input:checked').getAttribute('value')) !== 'default') {
      throw new Error('a new row does not start at the default color');
    }
    if ((await row.locator('.quick-add-color input:checked').getAttribute('value')) !== 'yellow') {
      throw new Error('adding a row changed another row\'s color');
    }
    await newRow.locator('.input-title').fill('ui-check swatch');
    await newRow.locator('.quick-add-color:has(input[value=red])').click();
    await Promise.all([
      page.waitForResponse((r) => r.url().endsWith('/api/save-template')),
      page.locator('#btn-save-template-form').click(),
    ]);
    await sleep(300);
    const tasks = readPlan(planPath).template_plan.wednesday.tasks;
    if (tasks.find((t) => t.title === 'Morgenmad').color !== 'yellow') throw new Error('changed color not saved');
    if ((tasks.find((t) => t.title === 'ui-check swatch') || {}).color !== 'red') throw new Error('new row color not saved');
  });

  await context.close();

  // Devices other than Apple's type the time, and it is checked.
  const android = await browser.newContext({ ...devices['Desktop Chrome'] });
  await android.addInitScript(OPEN_NEXT_WEEK);
  const apage = await android.newPage();
  watchPage(apage, whereRef);
  await step('typed time is checked (non-Apple browser)', async () => {
    await apage.goto(`${BASE}/`, { waitUntil: 'networkidle' });
    const card = apage.locator('#day-next-wednesday');
    await card.locator('.btn-toggle-quick-add').click();
    const time = card.locator('.quick-add-task-form .quick-add-time');
    if ((await time.getAttribute('type')) === 'time') throw new Error('a non-Apple browser got the native time input');
    await card.locator('.quick-add-title').fill('ui-check typed time');
    await time.fill('25:00');
    await card.locator('.btn-quick-add').click();
    await sleep(300);
    if (!(await card.locator('.quick-add-task-form .quick-add-time-field.is-invalid').count())) throw new Error('invalid time not marked');
    if (readPlan(planPath).next_week_plan.wednesday.tasks.some((x) => x.title === 'ui-check typed time')) {
      throw new Error('task with an invalid time was saved');
    }
    await time.fill('730');
    if (!(await card.locator('.quick-add-task-form .btn-clear-time').isVisible())) throw new Error('clear button not shown after typing a time');
    await Promise.all([apage.waitForNavigation({ waitUntil: 'networkidle' }), card.locator('.btn-quick-add').click()]);
    const t = readPlan(planPath).next_week_plan.wednesday.tasks.find((x) => x.title === 'ui-check typed time');
    if (!t || t.time !== '07:30') throw new Error(`typed time not saved as 07:30 (got ${t && t.time})`);
  });
  await android.close();

  layoutOverride = {};
  await saveSettings({ language: 'da' });

  // Phones and tablets get the swipe view: it opens on today (this week's passed
  // days, shown by default, sit before it on tablets), as many days side by side
  // as fit (at most 5), today plus 7 days in all. With short titles the count comes
  // from the width alone; a title that can't be shown nicely (more than 4 lines,
  // or a word wider than its column) takes one day off at a time.
  const shortTitles = seedTemplate();
  // The long title and the escape test (one long "word") both force fewer days.
  shortTitles.monday.tasks.forEach((t) => { if (t.title === LONG_TITLE || t.title === ESCAPE_TITLE) t.title = 'Aftensmad'; });
  const swipeState = () => {
    const track = document.querySelector('.swipe-day-track');
    const box = track.getBoundingClientRect();
    const cards = [...track.children];
    const titles = [...track.querySelectorAll('.task-title')].filter((el) => el.getClientRects().length);
    return {
      shown: getComputedStyle(document.getElementById('week-swipe')).display !== 'none',
      gridHidden: [...document.querySelectorAll('.week-section')].every((el) => getComputedStyle(el).display === 'none'),
      total: cards.length,
      passed: cards.filter((c) => c.dataset.passed === 'true').length,
      inView: cards.filter((c) => { const b = c.getBoundingClientRect(); return b.left >= box.left - 1 && b.right <= box.right + 1; }).length,
      activeTabs: document.querySelectorAll('.swipe-day-tab.is-active').length,
      maxLines: Math.max(...titles.map((el) => Math.round(el.getBoundingClientRect().height / parseFloat(getComputedStyle(el).lineHeight)))),
    };
  };
  for (const [name, dev, want] of [
    ['iPad landscape', devices['iPad (gen 7) landscape'], 5],
    ['iPad portrait', devices['iPad (gen 7)'], 4],
    ['Android tablet', devices['Galaxy Tab S4'], 3],
    ['phone', devices['iPhone 13'], 1],
  ]) {
    const ctx = await browser.newContext({ ...dev });
    const spage = await ctx.newPage();
    watchPage(spage, whereRef);
    await step(`swipe view shows ${want} day(s) (${name})`, async () => {
      let res = await http('POST', '/api/save-template', shortTitles);
      if (res.status !== 200) throw new Error(`saving short titles failed: ${res.status}`);
      await spage.goto(`${BASE}/`, { waitUntil: 'networkidle' });
      const r = await spage.evaluate(swipeState);
      if (!r.shown || !r.gridHidden) throw new Error('swipe view not shown instead of the week grid');
      // Today plus 7 days, after this week's passed days (show_passed_days is on; phones leave them out).
      if (r.total - r.passed !== 8) throw new Error(`swipe view has ${r.total - r.passed} days from today, want 8`);
      if (name === 'phone' && r.passed) throw new Error('the phone shows passed days');
      if (r.inView !== want) throw new Error(`${r.inView} days side by side, want ${want}`);
      if (r.activeTabs !== want) throw new Error(`${r.activeTabs} tabs highlighted, want ${want}`);
      // Tapping the last tab brings the last day on screen.
      await spage.locator('.swipe-day-tab').last().click();
      await sleep(800);
      if (!(await spage.locator('.swipe-day-tab').last().evaluate((el) => el.classList.contains('is-active')))) throw new Error('last tab did not scroll its day into view');

      // Back to the seed with its long titles on Monday (always within the 8 days).
      res = await http('POST', '/api/save-template', seedTemplate());
      if (res.status !== 200) throw new Error(`restoring the seed failed: ${res.status}`);
      await spage.goto(`${BASE}/`, { waitUntil: 'networkidle' });
      const l = await spage.evaluate(swipeState);
      if (l.inView > want) throw new Error(`${l.inView} days side by side with a long title, more than ${want}`);
      if (l.inView > 1 && l.maxLines > 4) throw new Error(`a title takes ${l.maxLines} lines with ${l.inView} days side by side`);
      if (l.activeTabs !== l.inView) throw new Error(`${l.activeTabs} tabs highlighted for ${l.inView} days on screen`);
      console.log(`       ${name}: ${want} day(s) with short titles, ${l.inView} with the long titles`);
    });
    if (name === 'iPad landscape') {
      await step('toggle a task in the swipe view (iPad)', async () => {
        await spage.goto(`${BASE}/`, { waitUntil: 'networkidle' });
        // The first open task on the days on screen (today may have none).
        const row = spage.locator('.swipe-day-track > .day-card:not([data-passed]) .task-item:not(.is-done)').first();
        const cb = row.locator('.task-checkbox');
        const [id, day, target] = [await cb.getAttribute('data-task-id'), await cb.getAttribute('data-day'), await cb.getAttribute('data-week-target')];
        await Promise.all([spage.waitForResponse((res) => res.url().endsWith('/api/toggle-task')), row.locator('.checkmark').click()]);
        await sleep(200);
        const plan = readPlan(planPath);
        const t = (target === 'next' ? plan.next_week_plan : plan.week_plan)[day].tasks.find((x) => x.id === id);
        if (!t || !t.done) throw new Error('task not saved as done in plan.json');
      });
    }
    await ctx.close();
  }

  // The phone view shows one day at a time; edit a task there.
  const phone = await browser.newContext({ ...devices['iPhone 13'] });
  const ppage = await phone.newPage();
  watchPage(ppage, whereRef);
  ppage.on('dialog', (d) => d.accept());
  await step('edit a task in the phone view', async () => {
    await ppage.goto(`${BASE}/`, { waitUntil: 'networkidle' });
    const today = ['sunday', 'monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday'][new Date().getDay()];
    const card = ppage.locator(`#swipe-day-current-${today}`);
    await card.locator('.btn-toggle-edit').click();
    await card.locator('.task-item', { hasText: 'Morgenmad' }).click();
    const form = card.locator('.task-edit-form');
    if (!(await form.isVisible())) throw new Error('edit form did not open in the phone view');
    await form.locator('.task-edit-title').fill('ui-check phone edit');
    await Promise.all([ppage.waitForNavigation({ waitUntil: 'networkidle' }), form.locator('.btn-task-save').click()]);
    const plan = readPlan(planPath);
    if (!plan.week_plan[today].tasks.some((x) => x.title === 'ui-check phone edit')) throw new Error('phone edit not saved');
    if (plan.template_plan[today].tasks.some((x) => x.title === 'ui-check phone edit')) throw new Error('this-day-only edit changed the template');
  });
  await phone.close();

  // Desktop with the horizontal layout: the swipe view with the day tabs, about
  // 240px a day (at most 5), moved only with the tabs and the arrow buttons.
  const desk = await browser.newContext({ viewport: { width: 1366, height: 900 } });
  const dpage = await desk.newPage();
  watchPage(dpage, whereRef);
  await step('desktop horizontal layout uses the swipe view with arrows', async () => {
    let res = await http('POST', '/api/save-template', shortTitles);
    if (res.status !== 200) throw new Error(`saving short titles failed: ${res.status}`);
    await dpage.goto(`${BASE}/`, { waitUntil: 'networkidle' });
    const r = await dpage.evaluate(swipeState);
    if (!r.shown || !r.gridHidden) throw new Error('swipe view not shown instead of the week grid');
    if (r.inView < 3 || r.inView > 5) throw new Error(`${r.inView} days side by side at 1366px, want 3 to 5`);
    // The arrows sit in the day bar, never over a day.
    const overlap = await dpage.evaluate(() => { const a = document.querySelector('.swipe-arrow-next').getBoundingClientRect(); const t = document.querySelector('.swipe-day-track').getBoundingClientRect(); return a.bottom > t.top; });
    if (overlap) throw new Error('the arrow buttons overlap the days');
    // Day headers keep their buttons on the name's row.
    const wrapped = await dpage.evaluate(() => [...document.querySelectorAll('.swipe-day-track .day-header')].some((h) => { const a = h.querySelector('.day-actions').getBoundingClientRect(); const n = h.querySelector('.day-name').getBoundingClientRect(); return a.top >= n.bottom; }));
    if (wrapped) throw new Error('a day header put its buttons below the day name');
    const left = () => dpage.evaluate(() => document.querySelector('.swipe-day-track').scrollLeft);
    // It opens on today: the "today" tab is the first one highlighted. The
    // earlier-days arrow is greyed out unless this week's passed days sit before it.
    const firstActive = await dpage.evaluate(() => document.querySelector('.swipe-day-tab.is-active').dataset.today === 'true');
    if (!firstActive) throw new Error('the view did not open on today');
    if ((await dpage.locator('.swipe-arrow-prev').isDisabled()) !== (r.passed === 0)) throw new Error(`the earlier-days arrow is ${r.passed ? 'greyed out with passed days before today' : 'not greyed out on today'}`);
    const start = await left();
    // A mouse wheel (sideways too) must not move the days.
    await dpage.mouse.move(683, 400);
    await dpage.mouse.wheel(400, 0);
    await sleep(300);
    if ((await left()) !== start) throw new Error('the mouse wheel scrolled the days');
    await dpage.locator('.swipe-arrow-next').click();
    await sleep(800);
    const later = await left();
    if (later <= start) throw new Error('the later-days arrow did not move the days');
    if (!(await dpage.locator('.swipe-day-tab').last().evaluate((el) => el.classList.contains('is-active')))) throw new Error('the last day is not on screen after the arrow');
    if (!(await dpage.locator('.swipe-arrow-next').isDisabled())) throw new Error('the later-days arrow is not greyed out on the last day');
    await dpage.locator('.swipe-arrow-prev').click();
    await sleep(800);
    if ((await left()) >= later) throw new Error('the earlier-days arrow did not move the days back');
    console.log(`       desktop 1366px: ${r.inView} day(s) side by side`);
    res = await http('POST', '/api/save-template', seedTemplate());
    if (res.status !== 200) throw new Error(`restoring the seed failed: ${res.status}`);
  });
  await desk.close();
}

// ------------------------------------------------------------------- main --
(async () => {
  if (!fs.existsSync(path.join(REPO, 'main.go')) || !fs.existsSync(path.join(REPO, 'templates'))) {
    console.error('Run this from the repository root.');
    process.exit(2);
  }
  if (await serverUp()) {
    console.error(`Something is already listening on port ${PORT}. Stop it first; this script starts its own server with a throwaway plan file.`);
    process.exit(2);
  }

  fs.mkdirSync(opt.out, { recursive: true });
  const work = fs.mkdtempSync(path.join(os.tmpdir(), 'ugeplanen-ui-'));
  const planPath = path.join(work, 'plan.json');
  const bin = path.join(work, 'ugeplanen');

  console.log('Building server...');
  execFileSync('go', ['build', '-o', bin, '.'], { cwd: REPO, stdio: 'inherit' });

  const logFile = path.join(opt.out, 'server.log');
  const log = fs.openSync(logFile, 'w');
  const server = spawn(bin, [], { cwd: REPO, env: { ...process.env, PLAN_PATH: planPath }, stdio: ['ignore', log, log] });
  let exitCode = 2;
  try {
    for (let i = 0; i < 50 && !(await serverUp()); i++) await sleep(100);
    if (!(await serverUp())) throw new Error(`server did not start, see ${logFile}`);

    // Seed data: a template (copied into both weeks) and one ad-hoc task.
    let res = await http('POST', '/api/save-template', seedTemplate());
    if (!res.ok) throw new Error(`seeding template failed: ${res.status}`);
    res = await http('POST', '/api/add-task', { day: 'monday', time: '10:00', title: 'Ad-hoc example', week_target: 'next' });
    if (!res.ok) throw new Error(`seeding ad-hoc task failed: ${res.status}`);

    const browser = await chromium.launch();
    try {
      console.log('Screenshots:');
      await runMatrix(browser);
      console.log(`  ${screenshots.length} screenshots`);
      if (!opt.skipInteractions) await runInteractions(browser, planPath);
    } finally {
      await browser.close();
    }

    const report = [
      '# Ugeplanen UI check',
      '',
      `Screenshots: ${screenshots.length} in ${opt.out}`,
      `Issues: ${issues.length}`,
      '',
      ...issues.map((i) => `- [${i.where}] ${i.msg}`),
      '',
      '## Notes',
      '',
      ...[...new Set(notes)].map((n) => `- ${n}`),
      '',
    ].join('\n');
    fs.writeFileSync(path.join(opt.out, 'report.md'), report);
    fs.writeFileSync(path.join(opt.out, 'report.json'), JSON.stringify({ screenshots, issues, notes }, null, 2));
    console.log(`\n${issues.length} issue(s). Report: ${path.join(opt.out, 'report.md')}`);
    exitCode = issues.length ? 1 : 0;
  } catch (e) {
    console.error(`Setup failed: ${e.message}`);
  } finally {
    server.kill();
    fs.rmSync(work, { recursive: true, force: true });
  }
  process.exit(exitCode);
})();
