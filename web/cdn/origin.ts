// 只接管共享下载源上的 Oddward 目录。回源强制全球线路，避免大陆请求循环跳转。
export function originRequest(request: Request) {
  if (request.method !== 'GET' && request.method !== 'HEAD') return null;
  const { pathname } = new URL(request.url);
  if (!/^\/oddward\/releases\/v\d+\.\d+\.\d+\/[0-9a-f]{64}\/[Oo]ddward[-_][A-Za-z0-9._-]+$/.test(pathname)) return null;
  const headers = new Headers();
  for (const name of ['Range', 'If-Range', 'If-None-Match', 'If-Modified-Since']) {
    const value = request.headers.get(name);
    if (value) headers.set(name, value);
  }
  const url = 'https://dl.oddward.org' + pathname.slice('/oddward'.length) + '?mirror=global';
  return new Request(url, { method: request.method, headers, redirect: 'manual' });
}

const latest = '/updates/latest.json';
const updateTTL = 120;
const github = 'https://github.com/nerv-base/Oddward/releases/latest/download/';

// 共享 EdgeOne 节点可能覆盖源站的缓存期。每个时间段换一个路径，避免持续返回旧清单。
function edgePath(slot: number) {
  return '/oddward/updates/' + slot + '/latest.json';
}

async function readAsset(name: string, limit: number) {
  const response = await fetch(github + name, {
    headers: { 'User-Agent': 'Oddward-Updates' }, redirect: 'follow', signal: AbortSignal.timeout(8000),
  });
  if (response.status !== 200 || Number(response.headers.get('Content-Length')) > limit) throw new Error(name);
  const bytes = await response.arrayBuffer();
  if (!bytes.byteLength || bytes.byteLength > limit) throw new Error(name);
  return new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(bytes);
}

// 清单与签名一起缓存。保留原始文本，客户端按原协议验签，避免重新序列化清单。
async function latestUpdate(request: Request, url: URL) {
  const cache = await caches.open('oddward-updates');
  const key = url.origin + url.pathname;
  let result = await cache.match(key);
  if (!result) {
    try {
      const [manifest, signature] = await Promise.all([
        readAsset('update.json', 256 << 10), readAsset('update.json.sig', 1024),
      ]);
      result = Response.json({ manifest, signature }, { headers: { 'Cache-Control': 'public, max-age=' + updateTTL } });
    } catch {
      return new Response(null, { status: 502, headers: { 'Cache-Control': 'no-store' } });
    }
    await cache.put(key, result.clone());
  }
  return request.method === 'HEAD' ? new Response(null, result) : result;
}

export default {
  async fetch(request: Request & { cf?: { country?: string } }) {
    const url = new URL(request.url);
    const slot = Math.floor(Date.now() / (updateTTL * 1000));
    if (request.method !== 'GET' && request.method !== 'HEAD') return new Response(null, { status: 404 });
    if (url.hostname === 'dl.oddward.org' && url.pathname === latest) {
      if (url.search === '?mirror=cn' || (request.cf?.country === 'CN' && url.search !== '?mirror=global')) {
        return new Response(null, { status: 302, headers: {
          Location: 'https://download.nerv-base.com' + edgePath(slot), 'Cache-Control': 'no-store',
        } });
      }
      return latestUpdate(request, url);
    }
    if (url.hostname !== 'origin-dl.nerv-base.com') return new Response(null, { status: 404 });
    // 允许刚跨过时间边界的重定向完成回源。
    if (url.pathname === edgePath(slot) || url.pathname === edgePath(slot - 1)) return latestUpdate(request, url);
    const origin = originRequest(request);
    if (!origin) return new Response(null, { status: 404 });
    const upstream = await fetch(origin);
    const response = new Response(upstream.body, upstream);
    // 304 会更新缓存对象的响应头，沿用完整文件的缓存期。
    const cacheable = upstream.ok || upstream.status === 304;
    response.headers.set('Cache-Control', cacheable ? 'public, max-age=31536000, immutable' : 'no-store');
    return response;
  },
};
