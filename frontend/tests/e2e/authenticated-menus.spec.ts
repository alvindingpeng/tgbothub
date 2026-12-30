import { expect, test, type Page, type Route } from '@playwright/test';

const routes = ['/CN/health-center', '/CN/tasks', '/CN/bots', '/CN/bots/e2e-bot', '/CN/groups', '/CN/skills', '/CN/skills/config/e2e-bot/e2e-chat', '/CN/commands', '/CN/automation', '/CN/studio/e2e-bot/e2e-chat', '/CN/analytics', '/CN/team', '/CN/profile', '/CN/settings', '/CN/upgrade'];

function payload(url: string): unknown {
  if (url.includes('/ops/tasks')) return {items:[],failed:0,active:0,total:0};
  if (url.includes('/auth/me')) return { id: 'e2e-user', email: 'e2e@example.com', name: 'E2E', role: 'admin', plan: 'pro' };
  if (url.includes('/interaction/versions')) return [];
  if (url.includes('/interaction')) return { schema_version: 1, bot_id: 'e2e-bot', chat_id: 1, meta: {}, commands: [], menus: [], settings: { menu_button: { type: 'commands', text: '', web_app_url: '' }, callback_ttl_hours: 24, fallback: { enabled: false, text: '' } } };
  if (url.includes('/dashboard/stats')) return { bots: 0, groups: 0, messages: 0, active_bots: 0 };
  if (url.includes('/profile/usage')) return { plan: 'pro', bots: 0, groups: 0, messages: 0 };
  if (url.includes('/rule-schemas')) return { schema_version: 1, triggers: [], conditions: [], actions: [] };
  if (url.includes('/plans')) return [];
  return [];
}

async function mockAuthenticatedAPI(page: Page) {
  await page.route('**/api/**', async (route: Route) => {
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(payload(route.request().url())) });
  });
}

function studioConfig(commands: Record<string, unknown>[], menus: Record<string, unknown>[] = []) {
  return {
    schema_version: 1,
    bot_id: 'e2e-bot',
    chat_id: 1,
    meta: {},
    commands,
    menus,
    settings: {
      menu_button: { type: 'commands', text: '', web_app_url: '' },
      callback_ttl_hours: 24,
      fallback: { enabled: false, text: '' },
    },
  };
}

const impactCommand = {
  id: 'cmd-1', name: 'help', enabled: false, order: 1,
  description: 'Help', description_en: 'Help',
  scope: { visibility: 'all', visible: true, in_menu: true, admin_only: false },
  params: [], param_mode: 'none',
  rate_limit: { count: 10, window_seconds: 60 },
  actions: [], skill_enabled: true,
};

const impactMenu = {
  id: 'menu-1', parent_id: null, order: 1, title: 'Main', title_en: 'Main', enabled: true,
  header: { mode: 'none', text: '', parse_mode: '', media_url: '' },
  layout: { columns: 1, pagination: { enabled: false, page_size: 8 }, show_back: false, show_close: false },
  buttons: [{ id: 'btn-1', text: 'Help', text_en: 'Help', enabled: true, row: 0, col: 0, behavior: { type: 'command', command: { command_id: 'cmd-1', command_name: 'help', args: '' } } }],
  on_enter: [],
  access: { visibility: 'all', whitelist_user_ids: [], denied_text: '' },
};

test.beforeEach(async ({ page }) => mockAuthenticatedAPI(page));

test('failed automation writes preserve server state', async ({page})=>{
  const rule={id:'review',name:'Daily fixture',enabled:true,trigger:{type:'message'},conditions:[],actions:[{type:'reply',config:{text:'Welcome'}}]};
  await page.route('**/api/rules',r=>r.fulfill({json:[rule]}));
  await page.route('**/api/rules/review**',r=>r.fulfill({status:403,json:{error:'Review denied'}}));
  await page.goto('/CN/automation');
  await page.getByTitle('暂停',{exact:true}).click();
  await expect(page.getByText('Review denied').first()).toBeVisible();
  await expect(page.getByTitle('暂停',{exact:true})).toBeEnabled();
  page.once('dialog',d=>d.accept());
  await page.getByTitle('删除',{exact:true}).click();
  await expect(page.getByTitle('删除',{exact:true})).toBeEnabled();
  await expect(page.getByText(rule.name)).toBeVisible();
});

test('automation drafts can be rejected, resubmitted, published and restored', async ({page}) => {
  const definition = {name:'Review fixture',trigger:{type:'message'},conditions:[],actions:[{type:'reply',config:{text:'Hello'}}]};
  let status = 'draft', review = '', restored = false;
  await page.route('**/api/rules', r => r.fulfill({json:[{...definition,id:'flow',enabled:true,has_pending:review==='pending',published_version:restored?3:status==='published'?2:1}]}));
  await page.route('**/api/automations/flow/versions',r=>r.fulfill({json:[
    ...(restored?[{version:3,status:'published',definition}]:[]),
    {version:2,status,definition:{...definition,name:'Second'},review_status:review,review_id:'ticket',rejection_reason:review==='rejected'?'Fix timing':''},
    {version:1,status:status==='draft'?'published':'superseded',definition},
  ]}));
  await page.route('**/api/automations/flow/approvals', r=>{
    expect(r.request().postDataJSON().version).toBe(2);
    review='pending'; return r.fulfill({json:{id:'ticket'}});
  });
  await page.route('**/api/automation-approvals/ticket', r=>{
    const body=r.request().postDataJSON();
    if(body.status==='rejected') expect(body.reason).toBe('Fix timing');
    review=body.status; return r.fulfill({json:{}});
  });
  await page.route('**/api/automations/flow/versions/2/publish',r=>{status='published';return r.fulfill({json:{published_version:2}});});
  await page.route('**/api/automations/flow/versions/1/rollback',r=>{status='superseded';restored=true;return r.fulfill({json:{published_version:3}});});
  await page.goto('/CN/automation');
  await page.getByTitle('编辑',{exact:true}).click();
  const click=(name:string)=>page.getByRole('button',{name,exact:true}).click();
  await click('提交审批'); await click('驳回');
  await expect(page.getByRole('button',{name:'确认驳回'})).toBeDisabled();
  await page.getByLabel('驳回理由').fill('Fix timing'); await click('确认驳回');
  await expect(page.getByText('Fix timing')).toBeVisible();
  await click('提交审批'); await click('审批通过');
  page.once('dialog',d=>d.accept()); await click('发布版本');
  await expect(page.getByText(/v2 · 运行版本/)).toBeVisible();
  page.once('dialog',d=>d.accept()); await click('回滚至此版');
  await expect(page.getByText(/v3 · 运行版本/)).toBeVisible();
});

test('unknown automation delivery requires explicit confirmation and current version', async ({page}) => {
  let retries=0;
  const items=['current','obsolete'].map(id=>({id,kind:'scheduled',source:'automation',state:'failed',status:'unknown',attempts:1,updated_at:'2026-12-25'}));
  await page.route('**/api/ops/tasks?*',r=>r.fulfill({json:{items,total:2,failed:2,active:0}}));
  await page.route('**/api/ops/tasks/automation/*',r=>r.fulfill({json:{current:r.request().url().endsWith('/current'),version:1,due_at:'2026-12-25',reason:'delivery_unknown',steps:[{node:'action-1',action:'send_to_chat',ms:50,status:'unknown'}]}}));
  await page.route('**/api/ops/tasks/automation/current/retry?confirm_not_received=true',r=>{retries++;return r.fulfill({json:{}});});
  await page.goto('/CN/tasks');
  await expect(page.getByText('执行步骤')).toHaveCount(2);
  for(const row of await page.getByText('执行步骤').all()) await row.click();
  await expect(page.getByText(/版本已变更/)).toBeVisible();
  const retry=page.getByRole('button',{name:'确认未收到并补发'});
  await expect(retry).toHaveCount(1);
  page.once('dialog',d=>d.dismiss()); await retry.click(); expect(retries).toBe(0);
  page.once('dialog',d=>d.accept()); await retry.click(); await expect.poll(()=>retries).toBe(1);
});

test('skill dry run excludes credentials and invalidates stale results', async ({page}) => {
  await page.route('**/api/skills', r => r.fulfill({json:[{id:'ai-assistant',name:'问答样例',name_en:'AI fixture',category:'content',tier:'free',enabled:true,commands_meta:[],secret_fields:['api_key'],config_schema:[{key:'api_key',label:'API Key',type:'text',default:''}]}]}));
  await page.route('**/chats/-123/skills', r => r.fulfill({json:[]}));
  await page.route('**/skills/ai-assistant/**', async r => {
    expect(r.request().url()).toMatch(/simulate$/);
    expect(r.request().postDataJSON()).toEqual({config:{},text:'/ai hello'});
    await r.fulfill({json:{outputs:['hello']}});
  });
  await page.goto('/CN/skills/config/e2e-bot/-123');
  await page.getByText(/问答样例|AI fixture/).first().click();
  await page.locator('input[type=password]').fill('test-only');
  const field = page.getByRole('textbox',{name:/测试消息|Test message/});
  await field.fill('/ai hello');
  await page.getByRole('button',{name:/^试运行$|^Run preview$/}).click();
  const match = page.getByRole('status').filter({hasText:'hello'});
  await expect(match).toBeVisible();
  await field.fill('/ai changed');
  await expect(match).toHaveCount(0);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});

test('load prior skill config and preview a team batch before applying', async ({page}) => {
  await page.route('**/api/skills', r => r.fulfill({json:[{id:'checkin',name:'积分样例',name_en:'Points fixture',category:'engagement',tier:'free',enabled:true,commands_meta:[],config_schema:[{key:'rank_size',label:'排名',type:'number',default:10}]}]}));
  await page.route('**/bots/e2e-bot/chats', r => r.fulfill({json:[{id:-123,title:'Here'},{id:-124,title:'Target'}]}));
  await page.route('**/chats/-123/skills', r => r.fulfill({json:[{skill_id:'checkin',enabled:true,config:{rank_size:11}}]}));
  await page.route('**/checkin/versions', r => r.fulfill({json:[{id:'1',name:'',schema_version:1,created_at:'2026-01-01',config:{rank_size:8}}]}));
  let applied = 0;
  await page.route('**/checkin/batch', async r => {
    const body = r.request().postDataJSON();
    expect(body.chat_ids).toEqual([-124]);
    expect(body.config.rank_size).toBe(8);
    if (body.revisions) applied++;
    await r.fulfill({json:body.revisions ? {updated:1} : {revisions:{'-124':'new'},changes:{'-124':['rank_size']}}});
  });
  await page.goto('/CN/skills/config/e2e-bot/-123');
  await page.getByText(/积分样例|Points fixture/).first().click();
  await page.locator('summary').filter({hasText:/版本、模板|Versions, templates/}).click();
  await page.getByRole('button',{name:/^载入$|^Load$/}).click();
  await expect(page.getByRole('spinbutton')).toHaveValue('8');
  await page.getByRole('checkbox',{name:/Target/}).check();
  await page.getByRole('button',{name:/预览批量|Preview bulk/}).click();
  await expect(page.getByText(/-124: 排名/)).toBeVisible();
  expect(applied).toBe(0);
  await page.getByRole('button',{name:/确认批量|Confirm bulk/}).click();
  await expect(page.getByText(/已更新群组数|Updated chats/)).toBeVisible();
  expect(applied).toBe(1);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});

test('missing Telegram rights block activation before mutation', async ({ page }) => {
  let writes = 0;
  await page.route('**/api/skills', r => r.fulfill({json:[{id:'captcha',name:'验证',name_en:'Captcha',category:'moderation',tier:'free',enabled:true,commands_meta:[],config_schema:[]}]}));
  await page.route('**/chats/-123/skills', r => r.fulfill({json:[]}));
  await page.route('**/skills/captcha/impact', r => r.fulfill({json:{commands:[],tasks:0,preflight:{permissions:['can_restrict_members'],missing:['can_restrict_members']}}}));
  await page.route('**/skills/captcha/toggle', r => { writes++; return r.abort(); });
  await page.goto('/CN/skills/config/e2e-bot/-123');
  await page.getByRole('switch', {name:/验证|Captcha/}).click();
  await expect(page.getByRole('alert').filter({hasText:/限制成员|Restrict members/})).toBeVisible();
  await expect(page.getByRole('button',{name:/确认启用|Enable skill/})).toBeDisabled();
  expect(writes).toBe(0);
});

test('skill impact must be confirmed before pausing a skill', async ({ page }) => {
  let writes = 0;
  const instance = { skill_id: 'checkin', enabled: true, config: {} };
  await page.route('**/api/skills', r => r.fulfill({json: [{id:'checkin',name:'签到',name_en:'Checkin',category:'engagement',tier:'free',enabled:true,commands_meta:[],config_schema:[]}]}));
  await page.route('**/chats/-123/skills', r => r.fulfill({json: [instance]}));
  await page.route('**/skills/checkin/impact', r => r.fulfill({json:{ commands:['/checkin'], tasks:1, published:['Main / Checkin'] }}));
  await page.route('**/skills/checkin/toggle', async r => {
    writes++;
    expect(r.request().postDataJSON().enabled).toBe(false);
    await r.fulfill({json:{...instance,enabled:false}});
  });
  await page.goto('/CN/skills/config/e2e-bot/-123');
  const toggle = page.getByRole('switch', { name:/签到|Checkin/ });
  await toggle.click();
  await expect(page.getByText(/Main \/ Checkin/)).toBeVisible();
  await page.getByRole('button',{name:/取消|Cancel/}).click();
  expect(writes).toBe(0);
  await toggle.click();
  await page.getByRole('button',{name:/确认暂停|Pause skill/}).click();
  await expect(toggle).toHaveAttribute('aria-checked','false');
  expect(writes).toBe(1);
});

for (const path of routes) {
  test(`${path} renders authenticated shell without a fatal error`, async ({ page }) => {
    await page.goto(path);
    await expect(page.locator('main')).toBeVisible();
    await expect(page.locator('body')).not.toContainText('Application error');
    await expect(page).not.toHaveURL(/\/login$/);
  });
}

test('admin page enforces role-based access', async ({ page }) => {
  await page.unroute('**/api/**');
  await page.route('**/api/**', async route => {
    const body = route.request().url().includes('/auth/me')
      ? { id: 'member', email: 'member@example.com', name: 'Member', role: 'user', plan: 'free' }
      : [];
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(body) });
  });
  await page.goto('/CN/admin');
  await expect(page.locator('body')).toContainText(/permission|权限|无权|鏉冮檺/i);
});

test('request failures expose request ID instead of an alert dialog', async ({ page }) => {
  await page.unroute('**/api/**');
  await page.route('**/api/**', async route => {
    if (route.request().url().includes('/auth/me')) {
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(payload(route.request().url())) });
    }
    return route.fulfill({ status: 500, headers: { 'X-Request-ID': 'e2e-request-500' }, contentType: 'application/json', body: JSON.stringify({ error: 'synthetic failure', request_id: 'e2e-request-500' }) });
  });
  page.on('dialog', dialog => { throw new Error(`unexpected dialog: ${dialog.message()}`); });
  await page.goto('/CN/bots');
  await expect(page.getByText('e2e-request-500').first()).toBeVisible();
});

test('studio shows failed worker and Telegram deployment details', async ({ page }) => {
  await page.unroute('**/api/**');
  await page.route('**/api/**', async route => {
    const url = route.request().url();
    if (url.includes('/interaction/versions')) {
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify([{
        version: 7,
        status: 'superseded',
        note: 'failed release',
        created_by: 'e2e-user',
        created_at: '2026-08-11T00:00:00Z',
        published_at: '2026-08-11T00:00:00Z',
        checksum: 'bad-checksum',
        deployment_status: 'failed',
        worker_applied_at: null,
        telegram_synced_at: null,
        sync_error: 'Telegram setMyCommands rejected the request',
      }]) });
    }
    return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(payload(url)) });
  });
  await page.goto('/CN/studio/e2e-bot/1');
  await expect(page.getByText('同步失败，已恢复旧版本')).toBeVisible();
  await expect(page.getByText('Telegram setMyCommands rejected the request')).toBeVisible();
});

test('quick-button publish validation shows the field reason instead of a generic error', async ({ page }) => {
  const quickMenu = {
    ...impactMenu,
    buttons: [{
      ...impactMenu.buttons[0],
      behavior: { type: 'run_actions', run_actions: { actions: [{ type: 'call_skill', config: { command: 'rules' } }] } },
    }],
  };
  const issuePath = 'menus[0].buttons[0].behavior.run_actions.actions';
  const issueMessage = '该按钮引用的技能未在当前群组启用';
  const config = studioConfig([], [quickMenu]);
  const pageErrors: Error[] = [];
  page.on('pageerror', error => pageErrors.push(error));
  await page.route('**/api/**', async route => {
    const url = route.request().url();
    if (url.endsWith('/interaction/publish')) {
      return route.fulfill({ status: 422, json: { error: 'interaction validation failed', issues: [{ severity: 'error', code: 'skill_unavailable', path: issuePath, message: issueMessage, message_en: 'The skill used by this button is not enabled in this group' }] } });
    }
    if (url.endsWith('/interaction')) return route.fulfill({ status: 200, json: config });
    return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(payload(url)) });
  });
  await page.goto('/CN/studio/e2e-bot/1');
  await page.getByRole('tab', { name: /^菜单 \d+$/ }).click();
  await page.getByText('Main', { exact: true }).click();
  await page.getByRole('button', { name: 'expand' }).click();
  await page.getByText('按钮文字（中文）').locator('..').locator('input').fill('更新后的按钮');
  await page.getByRole('button', { name: /发布|Publish/ }).click();
  await expect(page.getByText(issuePath, { exact: true })).toBeVisible();
  await expect(page.getByText(issueMessage, { exact: true })).toBeVisible();
  await expect(page.getByText('interaction validation failed', { exact: true })).toHaveCount(0);
  expect(pageErrors).toEqual([]);
});

test('automation exposes the Studio validation lab', async ({ page }) => {
  await page.goto('/CN/automation');
  await page.getByRole('button', { name: /create|新建|创建/i }).first().click();
  await expect(page.getByTestId('studio-lab')).toBeVisible();
  await expect(page.getByText(/Sanitized samples|样本脱敏/)).toBeVisible();
  await expect(page.getByRole('button', { name: /Run regression|运行样本回归/ })).toBeVisible();
});

test('global command palette supports keyboard search and navigation', async ({ page }) => {
  await page.goto('/CN/bots');
  await page.keyboard.press('Control+K');
  const search = page.getByRole('textbox', { name: /搜索页面和功能|Search pages and features/ });
  await expect(search).toBeFocused();
  await search.fill('Studio');
  await page.keyboard.press('Enter');
  await expect(page).toHaveURL(/\/CN\/automation$/);
});

test('guided setup uses real account milestones', async ({ page }) => {
  await page.goto('/CN/bots');
  await expect(page.getByRole('region', { name: /首次使用引导|Getting started/ })).toBeVisible();
  await expect(page.getByText('0/5')).toBeVisible();
});

test('notification centre exposes a complete empty state', async ({ page }) => {
  await page.goto('/CN/bots');
  await page.getByRole('button', { name: /^通知|^Notifications/ }).click();
  await expect(page.getByText(/暂无通知|You are all caught up/)).toBeVisible();
  await expect(page.getByRole('button', { name: /刷新|Refresh/ })).toBeVisible();
});

test('mobile shell uses a dismissible navigation drawer', async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== 'mobile-chrome', 'mobile-only interaction');
  await page.goto('/CN/bots');
  await page.getByRole('button', { name: 'Menu' }).click();
  await expect(page.locator('aside:visible')).toBeVisible();
  await page.getByRole('button', { name: 'Close menu', exact: true }).click();
  await expect(page.locator('aside:visible')).toHaveCount(0);
});

test('mobile Studio route has no document-level horizontal overflow', async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== 'mobile-chrome', 'mobile-only layout check');
  await page.goto('/CN/studio/e2e-bot/e2e-chat');
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth + 1);
  expect(overflow).toBeFalsy();
});

test('command inspector surfaces impact of a referenced command', async ({ page }) => {
  await page.unroute('**/api/**');
  await page.route('**/api/**', async route => {
    const url = route.request().url();
    if (url.includes('/auth/me')) return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(payload(url)) });
    if (url.includes('/interaction/versions')) return route.fulfill({ status: 200, contentType: 'application/json', body: '[]', headers: { 'X-Request-ID': 'e2e-versions' } });
    if (url.includes('/interaction')) {
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(studioConfig([impactCommand], [impactMenu])) });
    }
    return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify([]) });
  });
  await page.goto('/CN/studio/e2e-bot/1');
  await page.getByText('/help', { exact: true }).first().click();
  await expect(page.getByText(/变更影响预览|Change impact preview/)).toBeVisible();
});

test('operations center validates repairs and replays on tablet', async ({page})=>{
  await page.setViewportSize({width:768,height:1024});
  let repairs=0, retries=0;
  await page.route('**/api/ops/health',r=>r.fulfill({json:[{id:'fixture',status:'active',node:'local',node_online:true,worker_online:true,webhook:'ok',chats:[{chat_id:'-123',title:'Probe',version:2,fresh:true,user_menu:'drift',admin_menu:'ok'}]}]}));
  await page.route('**/api/bots/fixture/chats/-123/health/repair',r=>{repairs++;return r.fulfill({json:{}});});
  await page.goto('/CN/health-center');
  page.once('dialog',d=>d.accept());
  await page.getByRole('button',{name:/修复菜单|Repair menus/}).click();
  await expect.poll(()=>repairs).toBe(1);
  await page.route('**/api/ops/tasks?*',r=>r.fulfill({json:{items:[{id:'example',source:'alert',state:'failed',status:'dead',attempts:5,updated_at:'2026-12-25'}],total:1,failed:1,active:0}}));
  await page.route('**/api/ops/tasks/alert/example/retry',r=>{retries++;return r.fulfill({json:{}});});
  await page.goto('/CN/tasks');
  await page.getByRole('combobox',{name:/来源|Source/}).selectOption('alert');
  const retry=page.getByRole('button',{name:/重试|Retry/});
  page.once('dialog',d=>d.dismiss());await retry.click();expect(retries).toBe(0);
  page.once('dialog',d=>d.accept());await retry.click();await expect.poll(()=>retries).toBe(1);
  expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBeTruthy();
});
