import { expect, test } from '@playwright/test';

test('skill composition preview, apply and safe revert', async ({page}) => {
  const composition = {
    id: 'member-onboarding', name: '新成员引导', name_en: 'Member onboarding',
    description: '验证、确认群规后欢迎成员', description_en: 'Verify, confirm rules and welcome members in order', skills: ['captcha', 'rules', 'welcome'],
  };
  const item = {id:'captcha',name:'入群验证',name_en:'Captcha',enabled:false,commands:['/captcha_status'],required_permissions:['can_restrict_members'],missing:[]};
  let activeRun: {id:string;composition_id:string;created_at:string;reverted_at:string|null}|null = null;
  let applyAttempts = 0;
  await page.route('**/api/**', async route => {
    const body = route.request().url().includes('/auth/me')
      ? {id:'e2e-user',email:'e2e@example.com',name:'E2E',role:'admin',plan:'pro'}
      : [];
    await route.fulfill({status:200,contentType:'application/json',body:JSON.stringify(body)});
  });
  await page.route('**/api/skills', r => r.fulfill({json:[
    {id:'captcha',name:'入群验证',name_en:'Captcha',category:'moderation',tier:'free',enabled:true,commands_meta:[],config_schema:[]},
    {id:'welcome',name:'欢迎',name_en:'Welcome',category:'member',tier:'free',enabled:true,commands_meta:[],config_schema:[]},
    {id:'rules',name:'群规',name_en:'Rules',category:'content',tier:'free',enabled:true,commands_meta:[],config_schema:[]},
  ]}));
  await page.route('**/skill-compositions', r => r.fulfill({json:[composition]}));
  await page.route('**/skill-compositions/runs', r => r.fulfill({json:activeRun ? [activeRun] : []}));
  await page.route('**/skill-compositions/member-onboarding/preview', r => r.fulfill({json:{composition,revisions:{captcha:'new',rules:'rules:1',welcome:'new'},skills:[item,{...item,id:'rules',name:'群规',name_en:'Rules',enabled:true,commands:[],required_permissions:['can_restrict_members']},{...item,id:'welcome',name:'欢迎',name_en:'Welcome',commands:[],required_permissions:null}],missing:[],can_apply:true}}));
  await page.route('**/skill-compositions/member-onboarding/apply', async r => {
    expect(r.request().postDataJSON()).toEqual({revisions:{captcha:'new',rules:'rules:1',welcome:'new'},captcha_timeout:180});
    applyAttempts++;
    if (applyAttempts === 1) {
      await r.fulfill({status:409,json:{error:'技能状态已变化，请重新预检',request_id:'composition-conflict'}});
      return;
    }
    activeRun = {id:'run-1',composition_id:composition.id,created_at:'2026-12-28T00:00:00Z',reverted_at:null};
    await r.fulfill({json:{run_id:'run-1',composition_id:composition.id,enabled:composition.skills}});
  });
  await page.route('**/skill-compositions/runs/run-1/revert', async r => {
    activeRun = {...activeRun!,reverted_at:'2026-12-28T00:01:00Z'};
    await r.fulfill({json:{reverted:true,run_id:'run-1'}});
  });
  await page.goto('/CN/skills/config/e2e-bot/-123');
  await page.getByRole('button',{name:/预检方案|Preview composition/}).click();
  await expect(page.getByText(/命令: \/captcha_status|Commands: \/captcha_status/)).toBeVisible();
  await expect(page.getByText(/3 \/ 3/)).toBeVisible();
  const timeout = page.getByRole('spinbutton',{name:/验证超时|Verification timeout/});
  await timeout.fill('5');
  const apply = page.getByRole('button',{name:/确认应用组合|Apply composition/});
  await expect(apply).toBeDisabled();
  await timeout.fill('180');
  await apply.click();
  await expect(apply).toBeVisible();
  await expect(page.getByRole('status').filter({hasText:/操作未完成|action did not complete/})).toBeVisible();
  await apply.click();
  const revert = page.getByRole('button',{name:/撤销组合|Revert composition/});
  await expect(revert).toBeVisible();
  await revert.click();
  await expect(revert).toHaveCount(0);
  await expect(page.getByText(/已撤销|Reverted/)).toBeVisible();
  await expect(page.getByRole('status').filter({hasText:/组合已安全撤销|Composition safely reverted/})).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});
