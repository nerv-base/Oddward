import { existsSync } from 'node:fs';
import { rename } from 'node:fs/promises';
import { resolve } from 'node:path';
import { packageUrl, websiteMirror, type Asset, type Mirror } from './mirror';

const project = 'nerv-base/Oddward';
const repo = 'https://github.com/' + project;
const snapshots = resolve(import.meta.dir, '../docs/screenshots');
const output = resolve(import.meta.dir, '../artifacts/website/release.ts');

export interface Release {
  tag_name: string;
  html_url: string;
  draft: boolean;
  prerelease: boolean;
  body: string | null;
  assets: Asset[];
}

function stable(item: Release) {
  return item.draft === false && item.prerelease === false && /^v\d+\.\d+\.\d+$/.test(item.tag_name)
    && item.html_url === repo + '/releases/tag/' + item.tag_name;
}

// 只公开本仓库这个标签下已上传的实际文件，缺件时阻止整站替换。
function downloads(item: Release) {
  const version = item.tag_name.slice(1);
  const prefix = repo + '/releases/download/' + item.tag_name + '/';
  function find(name: string | RegExp) {
    const matches = item.assets.filter(asset => typeof name === 'string' ? asset.name === name : name.test(asset.name));
    const asset = matches[0];
    if (matches.length !== 1 || asset.state !== 'uploaded' || !(asset.size > 0) || asset.browser_download_url !== prefix + asset.name) {
      throw new Error(item.tag_name + ' 安装包缺失或无效 ' + name);
    }
    return asset;
  }
  return {
    setup: find('oddward-' + version + '-setup.exe'),
    appImage: find('Oddward-' + version + '-x86_64.AppImage'),
    deb: find('oddward_' + version + '_amd64.deb'),
    rpm: find(new RegExp('^oddward-' + version.replaceAll('.', '[.]') + '-[0-9]+[.]x86_64[.]rpm$')),
    archive: find('oddward-' + version + '-linux-amd64.tar.gz'),
    update: find('oddward-' + version + '-app.zip'),
  };
}

export async function selectRelease(latest: Release, history: Release[], hasCover: (file: string) => boolean, mirror?: Mirror) {
  if (!stable(latest)) throw new Error('需要已发布的 Oddward 正式版');
  const { update, ...files } = downloads(latest);
  const covers: { version: string; file: string; artist: string; pixiv: string; alt: string }[] = [];
  // 公告提供署名，图片只从仓库中同一标签对应的文件打包。
  for (const item of [latest, ...history]) {
    if (!stable(item)) continue;
    const version = item.tag_name.slice(1);
    if (covers.some(cover => cover.version === version)) continue;
    const file = 'oddward-' + item.tag_name + '-cover.png';
    const credit = item.body?.match(/\[@([^\]\r\n]+)\]\(https:\/\/www\.pixiv\.net\/users\/(\d+)\/?\)/);
    if (!credit || !item.body?.includes('/docs/screenshots/' + file) || !hasCover(file)) continue;
    const [, artist, pixiv] = credit;
    covers.push({ version, file, artist, pixiv, alt: 'Oddward ' + version + ' 封面插画，作者 ' + artist });
    if (covers.length === 3) break;
  }
  if (covers.length < 3) throw new Error('找不到三张带作者署名的发行封面');
  // 所有来源校验通过后逐个处理，限制同时驻留内存的安装包数量。
  // 优先同步启动器使用的 ZIP，其地址由客户端按签名清单构造。
  await packageUrl(update, latest.tag_name, mirror);
  const packages = {} as Record<keyof typeof files, string>;
  for (const key of Object.keys(files) as (keyof typeof files)[]) {
    const url = await packageUrl(files[key], latest.tag_name, mirror);
    // 镜像校验直连，只有面向访客的 CDN 链接经过计数入口。回退包归 GitHub 统计。
    packages[key] = url.replace('https://dl.oddward.org/', 'https://api.oddward.org/v1/download/');
  }
  return { version: latest.tag_name.slice(1), release: latest.html_url, packages, covers };
}

async function readGitHub<T>(path: string): Promise<T> {
  const headers = new Headers({ 'User-Agent': 'Oddward-Website', Accept: 'application/vnd.github+json' });
  if (Bun.env.GH_TOKEN) headers.set('Authorization', 'Bearer ' + Bun.env.GH_TOKEN);
  const response = await fetch('https://api.github.com/repos/' + project + '/releases' + path, {
    headers, signal: AbortSignal.timeout(20000),
  });
  if (!response.ok) throw new Error('读取 GitHub Releases 失败 HTTP ' + response.status);
  return response.json();
}

async function sync() {
  const [latest, history] = await Promise.all([readGitHub<Release>('/latest'), readGitHub<Release[]>('?per_page=100')]);
  const { covers, ...edition } = await selectRelease(latest, history, file => existsSync(resolve(snapshots, file)), websiteMirror());
  // 用静态导入让 Bun 在本地预览和发布时使用同一批封面。只写入网站需要的公开字段。
  const imports = covers.map(({ file }, i) =>
    "import cover" + i + " from '../../docs/screenshots/" + file + "' with { type: 'file' };");
  const images = covers.map(({ file, ...credit }, i) =>
    '  { src: cover' + i + ', ...' + JSON.stringify(credit) + ' },');
  const module = [...imports, 'export const edition = ' + JSON.stringify(edition) + ';',
    'export const covers = [', ...images, '];', ''].join('\n');
  const temp = output + '.' + process.pid;
  await Bun.write(temp, module);
  await rename(temp, output);
  console.log('官网与文档站', latest.tag_name, '封面', covers.map(c => c.version).join('、'));
}

if (import.meta.main && (!Bun.argv.includes('--if-missing') || !existsSync(output))) await sync();
