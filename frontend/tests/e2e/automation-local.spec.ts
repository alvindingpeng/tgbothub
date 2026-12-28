import { randomUUID } from 'node:crypto';
import { expect, test } from '@playwright/test';

test('isolated API: create draft, approve, edit and restore without changing the live rule early', async ({page,baseURL}) => {
  const api = process.env.E2E_TEST_API_URL;
  test.skip(!api, 'requires an isolated local backend with registration enabled');
  for (const url of [api,baseURL]) expect(url).toMatch(/^http:\/\/127\.0\.0\.1:\d+$/);
  const registered = await page.request.post(api + '/api/auth/register', {
    data: {name:'QA', email: randomUUID()+'@example.invalid', password:randomUUID()},
  });
  expect(registered.status()).toBe(201);
  // Forward the UI requests to the isolated server exactly as the production proxy would.
  await page.route('**/api/**', async route => {
    const {pathname,search} = new URL(route.request().url());
    const response = await route.fetch({url:api + pathname + search});
    await route.fulfill({response});
  });
  const button = (name:string) => page.getByRole('button',{name,exact:true});
  const live = async () => (await (await page.request.get(api + '/api/rules')).json())[0];
  await page.goto('/CN/automation');
  await button('创建规则').click();
  const name = page.getByPlaceholder('例如：广告链接自动删除');
  await name.fill('Original');
  await page.getByTitle('删除条件').click();
  await button('保存为草稿').click();
  await expect(page.getByText('v1 · 草稿',{exact:true})).toBeVisible();
  expect(await live()).toMatchObject({name:'Original',enabled:false,lifecycle_status:'draft'});
  for (const version of [1,2]) {
    if (version===2) {
      await name.fill('Changed');
      await button('保存为草稿').click();
      await expect(page.getByText('v2 · 草稿',{exact:true})).toBeVisible();
      expect(await live()).toMatchObject({name:'Original',enabled:true,published_version:1});
    }
    await button('提交审批').click();
    await button('审批通过').click();
    page.once('dialog', d => d.accept());
    await button('发布版本').click();
    await expect(page.getByText('v'+version+' · 运行版本',{exact:true})).toBeVisible();
    expect(await live()).toMatchObject({published_version:version,enabled:true,name:version===1?'Original':'Changed'});
  }
  page.once('dialog', d => d.accept());
  await button('回滚至此版').click();
  await expect(page.getByText('v3 · 运行版本',{exact:true})).toBeVisible();
  expect(await live()).toMatchObject({published_version:3,enabled:true,name:'Original'});
  expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBeTruthy();
});
