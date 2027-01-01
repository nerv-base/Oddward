import { afterAll, beforeAll, expect, test } from "bun:test";
import { chromium, type Browser } from "playwright-core";

import landing from "./index.html";

let browser: Browser;
let server: ReturnType<typeof Bun.serve> | undefined;
let url = Bun.env.LANDING_URL || "";

beforeAll(async () => {
  if (!url) {
    server = Bun.serve({ hostname: "127.0.0.1", port: 0, routes: { "/": landing } });
    url = server.url.href;
  }
  browser = await chromium.launch({ channel: Bun.env.BROWSER_CHANNEL || "msedge" });
}, 120000);

afterAll(async () => {
  await browser?.close();
  server?.stop(true);
});

for (const width of [390, 1280]) {
  test(`原生截图、进度定位与放大查看，宽度 ${width}`, async () => {
    const page = await browser.newPage({
      viewport: { width, height: 800 },
      reducedMotion: width === 390 ? "reduce" : "no-preference",
    });
    try {
      page.setDefaultTimeout(3500);
      // Windows CI 首次导航还要等待本地资源打包和浏览器冷启动。
      await page.goto(url, { timeout: 15000 });
      const frames = page.locator(".shots img");
      expect(await frames.count()).toBe(7);
      const sources = await frames.evaluateAll(async images => Promise.all(images.map(async image => {
        const shot = image as HTMLImageElement;
        await shot.decode();
        return [shot.currentSrc, shot.naturalWidth, shot.naturalHeight, shot.alt] as const;
      })));
      expect(new Set(sources.map(([src]) => src)).size).toBe(sources.length);
      for (const [, w, h, alt] of sources) {
        expect([w, h]).toEqual([1280, 720]);
        expect(alt).toBeTruthy();
      }

      const active = page.locator(".shots img.active");
      const panel = page.locator('.player');
      const initialHeight = await panel.evaluate(element => element.clientHeight);
      const seek = page.getByRole("slider", { name: "演示进度" });
      await page.click("#tour");
      expect(await page.locator("#playback").getAttribute("aria-label")).toBe("暂停演示");
      await seek.press("End");
      expect(await active.getAttribute("alt")).toContain("时长");
      expect(await page.locator("#playback").getAttribute("aria-label")).toBe("播放演示");
      await seek.hover();
      const box = (await seek.boundingBox())!;
      const y = box.y + box.height / 2;
      await page.mouse.move(box.x + box.width * 0.35, y);
      expect(await page.locator(".seek-hint").innerText()).toContain("预下载");
      expect(await active.getAttribute("alt")).toContain("时长");
      await page.mouse.down();
      await page.mouse.move(box.x + box.width * 0.2, y, { steps: 4 });
      await page.mouse.up();
      expect(await active.getAttribute("alt")).toContain("账号");
      await seek.press("ArrowRight");
      expect(await active.getAttribute("alt")).toContain("预下载");
      await page.click("#back");
      await page.click("#forward");
      await page.locator(".chapters button").last().click();
      await page.locator('#info-time a').waitFor({ state: 'visible' });
      await panel.evaluate(async el => {
        await Promise.allSettled(el.getAnimations({ subtree: true }).map(animation => animation.finished));
      });
      expect(await panel.evaluate(element => element.clientHeight)).toBe(initialHeight);
      await page.click("#forward");
      expect(await active.getAttribute("alt")).toContain("首页");

      await page.click("#playback");
      await page.click(".shots");
      const dialog = page.getByRole("dialog");
      expect(await dialog.isVisible()).toBe(true);
      expect(await dialog.locator("img").evaluate(el => (el as HTMLImageElement).src)).toBe(sources[0][0]);
      await page.keyboard.press("ArrowRight");
      expect(await dialog.locator("img").getAttribute("alt")).toContain("账号");
      if (width === 390) {
        await dialog.locator("#zoom").click();
        const viewer = dialog.locator(".viewer");
        expect(await viewer.evaluate(el => el.scrollLeft)).toBeGreaterThan(800);
        await page.keyboard.press("ArrowRight");
        expect(await viewer.evaluate(el => el.scrollLeft)).toBeGreaterThan(800);
      }
      await page.keyboard.press("Escape");
      expect(await dialog.isVisible()).toBe(false);
      expect(await page.locator("#playback").getAttribute("aria-label")).toBe("播放演示");
      const bench = page.locator("#bench");
      expect(await bench.textContent()).not.toContain("安装包");
      expect(await bench.locator("figcaption").allTextContents()).toEqual([
        expect.stringContaining("进程冷启动"),
        expect.stringContaining("首页内存"),
        expect.stringContaining("首页 CPU"),
      ]);
      expect(await bench.locator(".measure").count()).toBe(6);
      await page.locator("#bench summary").click();
      const tables = bench.locator("table");
      expect(await tables.count()).toBe(1);
      await tables.last().waitFor({ state: "visible" });
      expect(await bench.locator('a[href*="/commit/"]').innerText()).toContain("main");
      const startup = await tables.first().locator("tbody tr").evaluateAll(rows =>
        rows.map(row => [...row.querySelectorAll("td")].map(cell => cell.textContent.split("/").map(Number)))
      );
      expect(startup).toHaveLength(5);
      const figures = bench.locator("figure");
      for (const [metric, digits] of [3, 1, 2].entries()) {
        const labels = await figures.nth(metric).locator("b").allTextContents();
        for (const product of [0, 1]) {
          const samples = startup.map(row => row[metric][product]).sort((a, b) => a - b);
          expect(samples.every(value => Number.isFinite(value) && value > 0)).toBe(true);
          expect(labels[product]).toBe(samples[2].toFixed(digits) + (metric === 2 ? "%" : ""));
        }
      }
      expect(await bench.innerText()).toContain("Windows 文件缓存");
      expect(await bench.textContent()).not.toContain("游戏更新");
      expect(await page.locator(".pipeline").count()).toBe(0);
      if (width === 390) {
        expect(await page.evaluate(() => document.getAnimations().length)).toBe(0);
      }
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width);
    } finally {
      await page.close();
    }
  }, 35000);
}

for (const width of [390, 1280]) {
  test(`从功能演示进入文档、检索并返回，宽度 ${width}`, async () => {
    const page = await browser.newPage({ viewport: { width, height: 820 }, reducedMotion: "reduce" });
    try {
      page.setDefaultTimeout(2500);
      await page.goto(url);
      await page.locator('.chapters button').last().click();
      await page.locator('#features a[href="#docs/time"]:visible').click();
      await page.locator('#guide h1:visible').waitFor();
      expect(await page.locator('#guide h1:visible').innerText()).toBe('游玩时长');
      await page.keyboard.press('Control+k');
      const search = page.getByRole('searchbox');
      await search.fill('提前重建');
      await search.press('Enter');
      await page.waitForURL('**/#docs/preload/rebuild');
      await page.reload();
      await page.locator('#guide h2:visible').first().waitFor();
      expect(await page.locator('#guide h1:visible').innerText()).toContain('预下载');
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width);
      if (width < 760) await page.click('#open-guide-menu');
      await page.locator('#guide-menu a[href="#docs/start"]').click();
      await page.waitForURL('**/#docs/start');
      // hash 先于 React 提交变化，等当前文章的首节挂载后再读取标题。
      await page.locator('[id="docs/start/download"]').waitFor();
      expect(await page.locator('#guide h1:visible').innerText()).toBe('快速开始');
      await page.click('#guide-search');
      await search.fill('不存在的内容');
      expect(await page.locator('#results').innerText()).toContain('没有找到');
      await search.fill('提前准备游戏文件');
      expect(await page.locator('#results [aria-selected=true]').getAttribute('href')).toBe('#docs/preload/rebuild');
      await search.press('Escape');
      expect(await search.isVisible()).toBe(false);
      await page.click('.brand:visible');
      await page.locator('#name').waitFor();
    } finally {
      await page.close();
    }
  }, 15000);
}

test('强制颜色模式下搜索结果有可见选中框，弹窗使用不透明遮罩', async () => {
  const page = await browser.newPage({ forcedColors: 'active', reducedMotion: 'reduce' });
  try {
    page.setDefaultTimeout(3500);
    await page.goto(url + '#docs/start');
    await page.click('#guide-search');
    await page.getByRole('searchbox').press('ArrowDown');
    const current = page.getByRole('option', { selected: true });
    expect(await current.getAttribute('id')).toBe('match-1');
    expect(await current.evaluate(el => getComputedStyle(el).outlineStyle)).toBe('solid');
    expect(await page.locator('.modal-backdrop').evaluate(el => getComputedStyle(el).opacity)).toBe('1');
  } finally {
    await page.close();
  }
}, 12000);

test('电台配色、唱片翻面和章节转场响应系统动效设置', async () => {
  const page = await browser.newPage({ viewport: { width: 1360, height: 880 }, colorScheme: 'light' });
  try {
    page.setDefaultTimeout(3000);
    await page.goto(url);
    const colors = () => page.evaluate(() => [
      getComputedStyle(document.body).backgroundColor,
      getComputedStyle(document.querySelector('.primary')!).backgroundColor,
    ]);
    expect(await colors()).toEqual(['rgb(15, 20, 30)', 'rgb(120, 232, 197)']);
    const theme = page.locator('.theme');
    await theme.click();
    await page.reload();
    expect((await colors())[0]).not.toBe('rgb(15, 20, 30)');
    await theme.click();
    const playing = (selector: string) => page.locator(selector).evaluate(el =>
      el.getAnimations({ subtree: true }).some(animation => animation.playState === 'running'));
    const editions = await page.locator('.cover').evaluateAll(images => images.map(img => img.getAttribute('data-version')));
    expect(new Set(editions).size).toBe(3);
    await page.locator('.album').click();
    expect(await page.locator('#edition').innerText()).toBe('v' + editions[1] + ' 封面');
    expect(await playing('.vinyl canvas')).toBe(true);
    expect(await playing('#name .station-wave')).toBe(true);
    await page.locator('.chapters button').last().click();
    expect(await playing('.shots img.active')).toBe(true);
    await page.locator('#features a[href="#docs/time"]').click();
    await page.locator('.reader:visible').waitFor();
    expect(await playing('.reader')).toBe(true);
    await page.emulateMedia({ reducedMotion: 'reduce' });
    await page.locator('#guide-menu a[href="#docs/start"]').click();
    await page.waitForURL('**/#docs/start');
    await page.locator('.brand:visible').click();
    await page.locator('.album').click();
    expect(await page.locator('#edition').innerText()).toBe('v' + editions[2] + ' 封面');
    expect(await page.evaluate(() => document.getAnimations().length)).toBe(0);
  } finally {
    await page.close();
  }
}, 16000);

test('开发者可从架构追踪到实现、复制测试命令并找到回退测试', async () => {
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
  // 在页面内验证复制的完整命令，避免测试改写系统剪贴板。
  await page.addInitScript(() => {
    let copied = '';
    Object.defineProperty(navigator, 'clipboard', { value: {
      writeText: async (text: string) => { copied = text; },
      readText: async () => copied,
    } });
  });
  try {
    page.setDefaultTimeout(3000);
    await page.goto(url + '#docs/build');
    const reader = page.locator('.reader');
    await reader.waitFor();
    expect(await reader.innerText()).toContain('-data-dir');
    await reader.getByRole('button', { name: '复制命令' }).first().click();
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(await reader.locator('pre code').first().innerText());
    await page.locator('#guide-menu a[href="#docs/architecture"]').click();
    await page.waitForURL('**/#docs/architecture');
    await reader.locator('[id="docs/architecture/entry"]').waitFor();
    expect(await reader.innerText()).toContain('Shell.Dispatch');
    await page.locator('.paging [rel=next]').click();
    await page.waitForURL('**/#docs/playtime-dev');
    const go = reader.locator('pre[data-language="Go"] code').first();
    expect(await go.innerText()).toContain('EffectPlayTimeUndo');
    await reader.getByRole('button', { name: '复制代码' }).first().click();
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(await go.innerText());
    await page.keyboard.press('Control+k');
    await page.getByRole('searchbox').fill('TestRollbackAcrossSQLiteVersions');
    await page.keyboard.press('Enter');
    await page.waitForURL('**/#docs/storage/rollback');
    await reader.locator('[id="docs/storage/rollback"]:focus').waitFor();
    expect(await reader.innerText()).toContain('ConfirmSchema');
  } finally {
    await page.close();
  }
}, 14000);

test('用键盘在演示章节之间移动焦点，关闭大图后返回原按钮', async () => {
  const page = await browser.newPage({ reducedMotion: 'reduce' });
  try {
    page.setDefaultTimeout(2500);
    await page.goto(url);
    const buttons = page.locator('.chapters button');
    await buttons.first().press('ArrowDown');
    await page.waitForFunction(() => document.activeElement?.getAttribute('data-name') === '切号');
    await page.keyboard.press('Enter');
    expect(await page.locator('.shots img.active').getAttribute('alt')).toContain('账号');
    await page.locator('.shots').press('Enter');
    await page.getByRole('dialog').waitFor();
    await page.keyboard.press('Escape');
    await page.waitForFunction(() => document.activeElement?.classList.contains('shots'));
  } finally {
    await page.close();
  }
}, 10000);

test('性能图按真实轮次联动，常见问题能用键盘展开', async () => {
  const page = await browser.newPage({ viewport: { width: 1320, height: 850 }, reducedMotion: 'reduce' });
  try {
    page.setDefaultTimeout(2000);
    await page.goto(url);
    await page.locator('#bench').scrollIntoViewIfNeeded();
    const rounds = page.getByRole('group', { name: '选择实测轮次' });
    await rounds.getByRole('button', { name: '第 3 轮' }).click();
    expect(await page.locator('.measure b').allTextContents()).toEqual(['0.170', '2.444', '129.9', '343.3', '0.06%', '0.55%']);
    await rounds.getByRole('button', { name: '中位数' }).click();
    expect(await page.locator('.measure b').first().textContent()).toBe('0.208');
    expect(await page.locator('#bench svg[role=img]').count()).toBe(6);
    const first = page.getByRole('button', { name: '支持哪些平台和服务器？' });
    await first.press('Enter');
    expect(await first.getAttribute('aria-expanded')).toBe('true');
    await first.press('Space');
    expect(await first.getAttribute('aria-expanded')).toBe('false');
  } finally {
    await page.close();
  }
}, 12000);

for (const width of [375,1280]) {
  test('页脚下载、开发指南和回到顶部，宽度 ' + width, async () => {
    const page = await browser.newPage({ viewport: {width, height:820}, reducedMotion:'reduce' });
    try {
      page.setDefaultTimeout(2200);
      await page.goto(url + '#linux');
      const footer = page.getByRole('contentinfo');
      const mascot = footer.getByRole('img', {name:/妮夏/});
      await mascot.evaluate(async image => { await (image as HTMLImageElement).decode(); });
      const position = (await mascot.boundingBox())!;
      expect(position.x).toBeGreaterThanOrEqual(0);
      expect(position.x + position.width).toBeLessThanOrEqual(width);
      expect(new URL((await footer.locator('.secondary').getAttribute('href'))!).pathname).toEndWith('.AppImage');
      expect(new URL((await footer.locator('.primary').getAttribute('href'))!).pathname).toEndWith('-setup.exe');
      await footer.getByRole('link', {name:'回到顶部'}).click();
      await page.waitForFunction(() => window.scrollY === 0);
      await footer.getByRole('link', {name:'开发者文档'}).click();
      await page.waitForURL('**/#docs/build');
      expect(await page.locator('.reader').innerText()).toContain('go1.27.3');
      if (width < 760) await page.locator('#open-guide-menu').click();
      const menu = page.locator('#guide-menu');
      expect(await menu.locator('h2:visible').allTextContents()).toContain('测试与调试');
      expect(await menu.locator('a[href="#docs/start"]').isVisible()).toBe(width < 760);
      if (width > 880) expect(await menu.locator('a:visible').count()).toBe(8);
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width);
    } finally { await page.close(); }
  }, 11000);
}

test('从开发环境进入可复制的 Go 练习并按症状查找排障步骤', async () => {
  const page = await browser.newPage({ reducedMotion:'reduce' });
  try {
    page.setDefaultTimeout(2400);
    await page.goto(url+'#docs/build');
    const article = page.locator('.reader');
    await article.locator('a[href="#docs/playtime-dev"]').first().click();
    await page.waitForURL('**/#docs/playtime-dev');
    const go = article.locator('pre[data-language="Go"] code').first();
    expect(await go.textContent()).toContain('func TestPlayTimeUndoAtDeadline');
    expect(await go.textContent()).toContain('EffectPlayTimeUndo');
    expect(await article.getByRole('button',{ name:'复制代码' }).count()).toBeGreaterThan(0);
    await page.keyboard.press('Control+k');
    const search = page.getByRole('searchbox');
    await search.fill('删除后按钮一直灰');
    await search.press('Enter');
    await page.waitForURL('**/#docs/debug/busy');
    await article.locator('[id="docs/debug/busy"]:focus').waitFor();
    expect(await article.innerText()).toContain('ActionRequest');
    await page.goto(url + '#docs/storage/schema');
    await article.locator('[id="docs/storage/schema"]').waitFor();
    expect(await article.locator('table').first().innerText()).toContain('user_version');
  } finally { await page.close(); }
}, 14000);

test('搜索后滚动到目标小节，从教程后退返回演示位置', async () => {
  const page = await browser.newPage({ viewport: { width: 1320, height: 820 } });
  try {
    page.setDefaultTimeout(2500);
    await page.goto(url + '#home');
    await page.locator('.chapters button').last().click();
    await page.locator('#info-time a').waitFor();
    await page.locator('#features').evaluate(element => element.scrollIntoView({behavior:'instant'}));
    // 键鼠模拟会为点击再滚动页面，以链接实际激活时的位置为准。
    await page.locator('#info-time a').evaluate(link => {
      link.addEventListener('click', () => sessionStorage.setItem('entryY', String(window.scrollY)), {once:true});
    });
    await page.locator('#info-time a').click();
    await page.locator('.reader').waitFor();
    await page.goBack();
    await page.locator('#features').waitFor();
    const [before, after] = await page.evaluate(() => [Number(sessionStorage.getItem('entryY')), window.scrollY]);
    expect(before).toBeGreaterThan(0);
    expect(after).toBe(before);
    await page.locator('#info-time a').click();
    await page.locator('#guide-search').click();
    const box = page.getByRole('searchbox');
    await box.fill('提前重建');
    expect(await page.evaluate(() => window.scrollY)).toBe(0);
    await box.press('Enter');
    await page.waitForURL('**/#docs/preload/rebuild');
    await page.locator('.reader').evaluate(async el => {
      await Promise.allSettled(el.getAnimations().map(animation => animation.finished));
    });
    expect(await page.evaluate(() => document.activeElement?.id)).toBe('docs/preload/rebuild');
    expect(await page.locator('#outline [aria-current]').getAttribute('href')).toBe('#docs/preload/rebuild');
    expect((await page.locator('[id="docs/preload/rebuild"]').boundingBox())!.y).toBeLessThan(150);
  } finally {
    await page.close();
  }
}, 12000);
