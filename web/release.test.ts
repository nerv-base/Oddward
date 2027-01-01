import { expect, spyOn, test } from 'bun:test';
import { selectRelease, type Release } from './release';
import worker, { originRequest } from './cdn/origin';

const repo = 'https://github.com/nerv-base/Oddward';
const cdn = 'https://dl.oddward.org/releases/';
const download = 'https://api.oddward.org/v1/download/releases/';
const china = 'https://download.nerv-base.com/oddward/releases/';
const bytes = new TextEncoder().encode('Oddward');
const hash = new Bun.CryptoHasher('sha256').update(bytes).digest('hex');

test('EdgeOne 只按 Oddward 安装包路径回源，保留断点续传并强制全球线路', () => {
  const base = 'https://origin-dl.nerv-base.com/oddward/releases/';
  const path = 'v1.10.0/' + hash + '/oddward-1.10.0-setup.exe';
  const request = originRequest(new Request(base + path + '?mirror=cn', {
    headers: { Range: 'bytes=20-35', 'If-Range': '"abc"', Cookie: 'x=1' },
  }));
  expect(request?.url).toBe(cdn + path + '?mirror=global');
  expect(request?.headers.get('Range')).toBe('bytes=20-35');
  expect(request?.headers.get('If-Range')).toBe('"abc"');
  expect(request?.headers.has('Cookie')).toBe(false);
  expect(originRequest(new Request(base + path, { method: 'HEAD' }))?.method).toBe('HEAD');
  expect(originRequest(new Request(base + path, { method: 'PUT' }))).toBeNull();
  expect(originRequest(new Request(base + 'other/file'))).toBeNull();
  expect(originRequest(new Request(base + path + '/extra'))).toBeNull();
});

test('EdgeOne 条件请求返回 304 时仍保留不可变缓存，错误响应不缓存', async () => {
  const path = 'https://origin-dl.nerv-base.com/oddward/releases/v1.10.0/' + hash + '/oddward-1.10.0-setup.exe';
  const request = new Request(path, { headers: { 'If-None-Match': '"abc"' } });
  const upstream = spyOn(globalThis, 'fetch');
  try {
    for (const status of [200, 206, 304, 404, 502]) {
      upstream.mockResolvedValueOnce(new Response(null, { status, headers: { ETag: '"abc"' } }));
      const response = await worker.fetch(request);
      expect(response.status).toBe(status);
      expect(response.headers.get('ETag')).toBe('"abc"');
      expect(response.headers.get('Cache-Control')).toBe(status < 400 ? 'public, max-age=31536000, immutable' : 'no-store');
    }
  } finally {
    upstream.mockRestore();
  }
});

const latestURL = 'https://dl.oddward.org/updates/latest.json';
const edgeOrigin = 'https://origin-dl.nerv-base.com/oddward/updates/';
const edgeDownload = 'https://download.nerv-base.com/oddward/updates/';

test('清单只在公共入口分流，国内回源不重定向，拒绝任意路径和写入', async () => {
  const now = spyOn(Date, 'now').mockReturnValue(120000 * 15000000 + 119999);
  try {
    const redirect = await worker.fetch(new Request(latestURL + '?mirror=cn'));
    expect(redirect.status).toBe(302);
    expect(redirect.headers.get('Location')).toBe(edgeDownload + '15000000/latest.json');
    expect(redirect.headers.get('Cache-Control')).toBe('no-store');
    now.mockReturnValue(120000 * 15000001);
    const cn = Object.assign(new Request(latestURL), { cf: { country: 'CN' } });
    expect((await worker.fetch(cn)).headers.get('Location')).toBe(edgeDownload + '15000001/latest.json');
    expect((await worker.fetch(new Request(edgeOrigin + '14999999/latest.json'))).status).toBe(404);
  } finally {
    now.mockRestore();
  }
  for (const request of [new Request(latestURL + '/other'), new Request(latestURL, { method: 'POST' }),
    new Request('https://other.invalid/updates/latest.json')]) {
    expect((await worker.fetch(request)).status).toBe(404);
  }
});

test('短缓存同一组清单与签名，保留原文，回源失败时不缓存', async () => {
  const manifest = '{\n  "notes": "测试"\n}';
  const signature = 'test\n';
  const upstream = spyOn(globalThis, 'fetch');
  const cache = new Map<string, Response>();
  Object.defineProperty(globalThis, 'caches', { configurable: true, value: { open: async () => ({
    match: async (key: string) => cache.get(key)?.clone(),
    put: async (key: string, value: Response) => cache.set(key, value),
  }) } });
  try {
    upstream.mockResolvedValue(new Response(null, { status: 503 }));
    const error = await worker.fetch(new Request(latestURL));
    expect(error.status).toBe(502);
    expect(error.headers.get('Cache-Control')).toBe('no-store');
    expect(cache.size).toBe(0);
    upstream.mockClear();
    upstream.mockImplementation(Object.assign(async (input: RequestInfo | URL) => {
      if (input === repo + '/releases/latest/download/update.json') return new Response(manifest);
      if (input === repo + '/releases/latest/download/update.json.sig') return new Response(signature);
      throw new Error('来源地址不符');
    }, { preconnect: fetch.preconnect }));
    const global = Object.assign(new Request(latestURL + '?mirror=global'), { cf: { country: 'CN' } });
    const response = await worker.fetch(global);
    expect(response.status).toBe(200);
    expect(response.headers.get('Cache-Control')).toBe('public, max-age=120');
    expect(await response.json()).toEqual({ manifest, signature });
    const head = await worker.fetch(new Request(latestURL, { method: 'HEAD' }));
    expect(head.status).toBe(200);
    expect(head.body).toBeNull();
    expect(upstream).toHaveBeenCalledTimes(2);
    const window = Math.floor(Date.now() / 120000);
    for (const slot of [window, window - 1]) {
      const origin = await worker.fetch(new Request(edgeOrigin + slot + '/latest.json?mirror=cn'));
      expect(await origin.json()).toEqual({ manifest, signature });
    }
  } finally {
    Reflect.deleteProperty(globalThis, 'caches');
    upstream.mockRestore();
  }
});

function published(version: string): Release {
  const tag = 'v' + version;
  const names = [
    'oddward-' + version + '-setup.exe',
    'Oddward-' + version + '-x86_64.AppImage',
    'oddward_' + version + '_amd64.deb',
    'oddward-' + version + '-2.x86_64.rpm',
    'oddward-' + version + '-linux-amd64.tar.gz',
    'oddward-' + version + '-app.zip',
  ];
  return {
    tag_name: tag,
    html_url: repo + '/releases/tag/' + tag,
    draft: false,
    prerelease: false,
    body: '![封面](https://raw.githubusercontent.com/nerv-base/Oddward/' + tag + '/docs/screenshots/oddward-' + tag + '-cover.png)\n\n*头图插画：[@示例作者](https://www.pixiv.net/users/123)。*',
    assets: names.map(name => ({ name, state: 'uploaded', size: bytes.length, digest: 'sha256:' + hash,
      browser_download_url: repo + '/releases/download/' + tag + '/' + name })),
  };
}

test('正式版取 GitHub 公布的实际五包地址、更新日志和封面署名', async () => {
  const latest = published('1.10.0');
  const history = [latest, published('1.9.0'), published('1.8.1'), published('1.8.0')];
  const result = await selectRelease(latest, history, () => true);
  expect(result.version).toBe('1.10.0');
  expect(result.release).toBe(latest.html_url);
  expect(result.packages).toEqual({
    setup: latest.assets[0].browser_download_url,
    appImage: latest.assets[1].browser_download_url,
    deb: latest.assets[2].browser_download_url,
    rpm: latest.assets[3].browser_download_url,
    archive: latest.assets[4].browser_download_url,
  });
  expect(result.covers.map(cover => cover.version)).toEqual(['1.10.0', '1.9.0', '1.8.1']);
  expect(result.covers[0]).toMatchObject({ artist: '示例作者', pixiv: '123' });
});

test('镜像五种安装包和自更新 ZIP，下载菜单只列安装包，第二次同步复用已验证的对象', async () => {
  const latest = published('1.10.0');
  const history = [published('1.9.0'), published('1.8.0')];
  const objects = new Map<string, Uint8Array>();
  const uploads: string[] = [];
  const mirror = {
    async get(url: string) {
      if (latest.assets.some(asset => asset.browser_download_url === url)) return new Response(bytes);
      const object = objects.get(url.replace(china, cdn).split('?')[0]);
      return object ? new Response(object.slice()) : new Response(null, { status: 404 });
    },
    async put(key: string, body: Uint8Array) {
      uploads.push(key);
      objects.set('https://dl.oddward.org/' + key, body);
    },
  };
  const names = latest.assets.slice(0, 5).map(asset => asset.name);
  for (let run = 0; run < 2; run++) {
    const result = await selectRelease(latest, history, () => true, mirror);
    expect(Object.values(result.packages)).toEqual(names.map(name => download + 'v1.10.0/' + hash + '/' + name));
    expect(uploads.sort()).toEqual(latest.assets.map(asset => 'releases/v1.10.0/' + hash + '/' + asset.name).sort());
    expect(result.release).toBe(latest.html_url);
  }
});

test('只读构建逐包校验，缺失、错误内容、重定向和网络故障回退原始地址', async () => {
  const latest = published('1.10.0');
  const [setup, appImage, deb, rpm, archive] = latest.assets;
  const history = [published('1.9.0'), published('1.8.0')];
  const result = await selectRelease(latest, history, () => true, {
    async get(url: string) {
      const path = new URL(url).pathname;
      if (path.endsWith(setup.name)) return new Response(bytes);
      if (path.endsWith(appImage.name)) return new Response(null, { status: 404 });
      if (path.endsWith(deb.name)) return new Response('oddward');
      if (path.endsWith(rpm.name)) return Response.redirect(rpm.browser_download_url);
      throw new Error('timeout');
    },
  });
  expect(result.packages).toEqual({
    setup: download + 'v1.10.0/' + hash + '/' + setup.name,
    appImage: appImage.browser_download_url, deb: deb.browser_download_url,
    rpm: rpm.browser_download_url, archive: archive.browser_download_url,
  });
});

test('大陆节点校验失败时只给该文件固定全球线路，绕过地区跳转', async () => {
  const latest = published('1.10.0');
  const history = [published('1.9.0'), published('1.8.0')];
  const result = await selectRelease(latest, history, () => true, {
    async get(url: string) {
      if (url.startsWith(china) && url.endsWith('.exe')) return new Response('oddward');
      if (url.startsWith(cdn) && !url.endsWith('?mirror=global')) throw new Error('可能重定向');
      return new Response(bytes);
    },
  });
  expect(result.packages.setup).toBe(download + 'v1.10.0/' + hash + '/' + latest.assets[0].name + '?mirror=global');
  expect(result.packages.appImage).toBe(download + 'v1.10.0/' + hash + '/' + latest.assets[1].name);
});

test('大陆线路首次读取超时时重试一次，连续超时只回退受影响的包', async () => {
  const latest = published('1.10.0');
  const history = [published('1.9.0'), published('1.8.0')];
  let setupAttempts = 0;
  let debAttempts = 0;
  const result = await selectRelease(latest, history, () => true, {
    async get(url: string) {
      if (url.startsWith(china)) {
        if (url.endsWith('.exe') && ++setupAttempts === 1) throw new DOMException('timeout', 'TimeoutError');
        if (url.endsWith('.deb')) {
          debAttempts++;
          throw new DOMException('timeout', 'TimeoutError');
        }
      }
      return new Response(bytes);
    },
  });
  expect(setupAttempts).toBe(2);
  expect(debAttempts).toBe(2);
  expect(result.packages.setup).toEndWith('.exe');
  expect(result.packages.deb).toEndWith('.deb?mirror=global');
});

test('同步回退报告具体原因，上传错误只展示错误码', async () => {
  const latest = published('1.10.0');
  const history = [published('1.9.0'), published('1.8.0')];
  const warnings = spyOn(console, 'warn').mockImplementation(() => {});
  try {
    await selectRelease(latest, history, () => true, {
      async get(url: string) {
        if (url.startsWith(repo)) return new Response(bytes);
        const path = new URL(url).pathname;
        if (path.endsWith('.exe')) return new Response(null, { status: 502 });
        if (path.endsWith('.deb')) return new Response('oddward');
        if (path.endsWith('.rpm')) throw new DOMException('timeout', 'TimeoutError');
        return new Response(null, { status: 404 });
      },
      async put() { throw Object.assign(new Error('private request details'), { code: 'AccessDenied' }); },
    });
    const log = warnings.mock.calls.flat().join(' ');
    expect(log).toContain('HTTP 502');
    expect(log).toContain('SHA-256 不一致');
    expect(log).toContain('TimeoutError');
    expect(log).toContain('AccessDenied');
    expect(log).not.toContain('private request details');
  } finally {
    warnings.mockRestore();
  }
});

test('源文件缺摘要、大小或哈希不符时不上传，上传后仍须验证 CDN 内容', async () => {
  const latest = published('1.10.0');
  const [setup, appImage, deb, rpm] = latest.assets;
  const history = [published('1.9.0'), published('1.8.0')];
  setup.digest = null;
  appImage.size++;
  const uploads: string[] = [];
  const result = await selectRelease(latest, history, () => true, {
    async get(url: string) {
      if (url.startsWith(cdn)) return new Response(null, { status: 404 });
      return new Response(url.endsWith(deb.name) ? 'oddward' : bytes);
    },
    async put(key: string) {
      uploads.push(key);
      if (key.endsWith(rpm.name)) throw new Error('upload');
    },
  });
  expect(uploads.sort()).toEqual(latest.assets.slice(3).map(a => 'releases/v1.10.0/' + hash + '/' + a.name).sort());
  expect(Object.values(result.packages)).toEqual(latest.assets.slice(0, 5).map(a => a.browser_download_url));
});

test('拒绝草稿、预发布、带后缀的标签和非本仓库的链接', async () => {
  const latest = published('2.3.4');
  for (const bad of [{ draft: true }, { prerelease: true }, { tag_name: 'v2.3.4-rc.1' }, { html_url: 'https://example.org/' }]) {
    await expect(selectRelease({ ...latest, ...bad }, [], () => true)).rejects.toThrow(/正式版/);
  }
});

test('缺包、上传未完成、空包、版本混用与重复包都中止部署', async () => {
  const latest = published('2.3.4');
  for (let index = 0; index < latest.assets.length; index++) {
    const assets = latest.assets.filter((_, i) => i !== index);
    await expect(selectRelease({ ...latest, assets }, [], () => true)).rejects.toThrow(/安装包/);
  }
  const setup = latest.assets[0];
  for (const changes of [{ state: 'open' }, { size: 0 }, { browser_download_url: 'https://example.org/other.exe' }, published('2.3.3').assets[0]]) {
    const assets = [{ ...setup, ...changes }, ...latest.assets.slice(1)];
    await expect(selectRelease({ ...latest, assets }, [], () => true)).rejects.toThrow(/安装包/);
  }
  await expect(selectRelease({ ...latest, assets: [...latest.assets, setup] }, [], () => true)).rejects.toThrow(/安装包/);
});

test('无新封面时沿用真实的历史署名，草稿和预发布的封面不展示', async () => {
  const latest = { ...published('1.3.0'), body: null };
  const history = [
    { ...published('1.2.9'), draft: true }, { ...published('1.2.8'), prerelease: true },
    published('1.2.7'), { ...published('1.2.6'), body: '缺少署名' },
    published('1.2.5'), published('1.2.4'), published('1.2.3'),
  ];
  const result = await selectRelease(latest, history, file => !file.includes('v1.2.7'));
  expect(result.version).toBe('1.3.0');
  expect(result.covers.map(cover => cover.version)).toEqual(['1.2.5', '1.2.4', '1.2.3']);
});
