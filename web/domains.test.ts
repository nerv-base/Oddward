import { expect, test } from 'bun:test';
import { chromium } from 'playwright-core';
import { covers, edition } from '../artifacts/website/release';

const site = 'https://oddward.org/';
const docs = 'https://docs.oddward.org/';
const repo = 'https://github.com/nerv-base/Oddward';

// 两个独立的 Pages 来源都指向本地构建，避免测试误读线上旧资源。
test('首页与文档跨域跳转，章节可直达，图片从官网加载', async () => {
  const browser = await chromium.launch({ channel: Bun.env.BROWSER_CHANNEL || 'msedge' });
  const page = await browser.newPage({ reducedMotion: 'reduce' });
  page.setDefaultTimeout(4500);
  page.setDefaultNavigationTimeout(15000);
  const errors: string[] = [];
  const { setup: installer, appImage } = edition.packages;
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
    const badge = page.locator('.meta a').first();
    const { release, version } = edition;
    expect(await badge.innerText()).toBe('v' + version + ' 正式版');
    expect(await badge.getAttribute('href')).toBe(release);
    expect(await page.getByText('更新日志').getAttribute('href')).toBe(release);
    expect(await page.locator('footer').innerText()).toContain('Oddward ' + version);
    expect(await page.locator('.download .primary').getAttribute('href')).toBe(installer);
    const links = await page.locator('#packages a').evaluateAll(items => items.map(a => (a as HTMLAnchorElement).href));
    const downloads = links.filter(link => link.startsWith(repo + '/releases/download/v' + version + '/')
      || link.startsWith('https://api.oddward.org/v1/download/releases/v' + version + '/'));
    expect(downloads.sort()).toEqual(Object.values(edition.packages).sort());
    expect(await page.locator('#packages').getByText('GitHub 备用下载').getAttribute('href')).toBe(release);
    expect(await page.locator('#edition').innerText()).toBe('v' + covers[0].version + ' 封面');
    expect(await page.locator('.flips a').innerText()).toBe('@' + covers[0].artist);
    await page.locator('.cover').evaluateAll(images => Promise.all(images.map(img => (img as HTMLImageElement).decode())));
    expect(await page.locator('footer .primary').getAttribute('href')).toBe(installer);
    expect(await page.locator('footer .secondary').getAttribute('href')).toBe(appImage);
    await page.locator('#navigation').getByText('使用文档').click();
    await page.locator('.reader h1').waitFor();
    expect(page.url()).toBe(docs + '#docs/start');
    await page.goto(docs);
    expect(await page.locator('.reader h1').innerText()).toBe('快速开始');
    expect(await page.locator('.breadcrumb a').innerText()).toBe('Oddward ' + version);
    expect(await page.locator('.reader').getByText('GitHub 备用下载').getAttribute('href')).toBe(release);
    await Promise.all([
      page.waitForRequest(installer),
      page.locator('.downloads').getByText('Windows').click(),
    ]);
    await page.locator('header .brand').click();
    await page.locator('#name').waitFor();
    expect(page.url()).toBe(site);
    await page.goto(docs);
    await page.locator('#guide-menu a[href="#docs/linux"]').click();
    const linux = page.locator('.reader');
    expect(await linux.getByText('x86_64 AppImage').getAttribute('href')).toBe(appImage);
    for (const label of ['deb', 'rpm', 'archive'] as const) {
      expect(await linux.locator('a[href="' + edition.packages[label] + '"]').count()).toBe(1);
    }
    expect(await linux.locator('pre code').first().innerText()).toContain('./' + new URL(appImage).pathname.split('/').pop());
    expect(await linux.getByText('发行页').getAttribute('href')).toBe(release);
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
}, 60000);
