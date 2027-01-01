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

export default {
  async fetch(request: Request) {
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
