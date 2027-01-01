import { expect, test } from 'bun:test';
import { chromium } from 'playwright-core';

const site = 'https://oddward.org/';
const docs = 'https://docs.oddward.org/';
const installer = 'https://github.com/nerv-base/Oddward/releases/download/v1.0.0/oddward-1.0.0-setup.exe';

// 两个独立的 Pages 来源都指向本地构建，避免测试误读线上旧资源。
test('首页与文档跨域跳转，章节可直达，图片从官网加载', async () => {
  const browser = await chromium.launch({ channel: Bun.env.BROWSER_CHANNEL || 'msedge' });
  const page = await browser.newPage({ reducedMotion: 'reduce' });
  page.setDefaultTimeout(4500);
  const errors: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.route('**/*', async route => {
    // 验证浏览器确实发起了下载请求，用本地响应代替安装包。
    if (route.request().url() === installer) return route.fulfill({ status: 204 });
    const url = new URL(route.request().url());
    const folder = url.origin + '/' === site ? 'dist' : 'docs';
    const path = folder + (url.pathname === '/' ? '/index.html' : url.pathname);
    if (![site, docs].includes(url.origin + '/') || !(await Bun.file(path).exists())) {
      errors.push(url.href);
      return route.abort();
    }
    return route.fulfill({ path, headers: {'Access-Control-Allow-Origin':'*'} });
  });
  try {
    await page.goto(site);
    await page.locator('#navigation').getByText('使用文档').click();
    await page.locator('.reader h1').waitFor();
    expect(page.url()).toBe(docs + '#docs/start');
    await page.goto(docs);
    expect(await page.locator('.reader h1').innerText()).toBe('快速开始');
    await Promise.all([
      page.waitForRequest(installer),
      page.locator('.downloads').getByText('Windows').click(),
    ]);
    await page.locator('header .brand').click();
    await page.locator('#name').waitFor();
    expect(page.url()).toBe(site);
    await page.goto(docs);
    await page.locator('#guide-menu a[href="#docs/preload"]').click();
    await page.locator('#outline a[href="#docs/preload/rebuild"]').click();
    await page.waitForURL(docs + '#docs/preload/rebuild');
    await page.reload();
    await page.locator('[id="docs/preload/rebuild"]:focus').waitFor();
    const shot = page.locator('article figure img');
    await shot.evaluate(img => (img as HTMLImageElement).decode());
    expect(await shot.evaluate(img => (img as HTMLImageElement).currentSrc)).toStartWith(site);
    await page.locator('header .brand').click();
    await page.locator('#name').waitFor();
    expect(page.url()).toBe(site);
    await page.locator('footer').getByText('开发者文档').click();
    await page.locator('[id="docs/build/setup"]').waitFor();
    expect(page.url()).toBe(docs + '#docs/build');
    expect(errors).toEqual([]);
  } finally {
    await browser.close();
  }
}, 20000);
