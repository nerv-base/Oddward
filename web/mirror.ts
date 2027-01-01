import { S3Client } from 'bun';

export interface Asset {
  name: string;
  state: string;
  size: number;
  digest?: string | null;
  browser_download_url: string;
}

export interface Mirror {
  get(url: string): Promise<Response>;
  put?(key: string, body: Uint8Array): Promise<void>;
}

const globalOrigin = 'https://dl.oddward.org/';
const chinaOrigin = 'https://download.nerv-base.com/oddward/';

export function websiteMirror(): Mirror {
  const mirror: Mirror = {
    get: url => fetch(url, {
      // 只有 GitHub 的发布附件需要跟随临时下载链接，镜像必须直接返回文件。
      redirect: url.startsWith('https://github.com/') ? 'follow' : 'manual',
      signal: AbortSignal.timeout(60000),
    }),
  };
  const account = Bun.env.ODDWARD_R2_ACCOUNT_ID;
  const accessKeyId = Bun.env.ODDWARD_R2_ACCESS_KEY_ID;
  const secretAccessKey = Bun.env.ODDWARD_R2_SECRET_ACCESS_KEY;
  if (!account || !accessKeyId || !secretAccessKey) return mirror;

  mirror.put = async (key, body) => {
    const bucket = new S3Client({
      endpoint: 'https://' + account + '.r2.cloudflarestorage.com',
      bucket: 'oddward-dl', region: 'auto', accessKeyId, secretAccessKey,
    });
    await bucket.write(key, body, { type: 'application/octet-stream', contentDisposition: 'attachment' });
  };
  return mirror;
}

async function verified(response: Response, asset: Asset) {
  if (response.status !== 200) throw new Error('HTTP ' + response.status);
  const bytes = await response.bytes();
  if (bytes.length !== asset.size) throw new Error('文件长度不一致');
  const hash = new Bun.CryptoHasher('sha256').update(bytes).digest('hex');
  if ('sha256:' + hash !== asset.digest) throw new Error('SHA-256 不一致');
  return bytes;
}

export async function packageUrl(asset: Asset, tag: string, mirror?: Mirror) {
  const source = asset.browser_download_url;
  if (!mirror) return source;
  const hash = asset.digest?.match(/^sha256:([0-9a-f]{64})$/)?.[1];
  if (!hash) {
    console.warn(asset.name, '缺少 SHA-256，使用 GitHub');
    return source;
  }
  // 同一标签替换附件后也要换缓存键。先验证全球线路，再允许按地区分流。
  const key = 'releases/' + tag + '/' + hash + '/' + asset.name;
  const url = globalOrigin + key;
  const globalUrl = url + '?mirror=global';
  let stage = '读取全球镜像';
  try {
    let response = await mirror.get(globalUrl);
    if (response.status === 404 && mirror.put) {
      stage = '下载和校验 GitHub 附件';
      const body = await verified(await mirror.get(source), asset);
      stage = '上传 R2';
      await mirror.put(key, body);
      stage = '回读全球镜像';
      response = await mirror.get(globalUrl);
    }
    stage = '校验全球镜像';
    await verified(response, asset);
  } catch {
    console.warn(asset.name, stage + '失败，使用 GitHub');
    return source;
  }
  try {
    await verified(await mirror.get(chinaOrigin + key), asset);
    console.log(asset.name, 'Cloudflare 和 EdgeOne 校验通过');
    return url;
  } catch {
    console.warn(asset.name, '大陆镜像校验失败，使用全球线路');
    return globalUrl;
  }
}
