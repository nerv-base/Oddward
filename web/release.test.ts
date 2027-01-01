import { expect, test } from 'bun:test';
import { selectRelease, type Release } from './release';

const repo = 'https://github.com/nerv-base/Oddward';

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
    assets: names.map(name => ({ name, state: 'uploaded', size: 128, browser_download_url: repo + '/releases/download/' + tag + '/' + name })),
  };
}

test('正式版取 GitHub 公布的实际五包地址、更新日志和封面署名', () => {
  const latest = published('1.10.0');
  const history = [latest, published('1.9.0'), published('1.8.1'), published('1.8.0')];
  const result = selectRelease(latest, history, () => true);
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

test('拒绝草稿、预发布、带后缀的标签和非本仓库的链接', () => {
  const latest = published('2.3.4');
  for (const bad of [{ draft: true }, { prerelease: true }, { tag_name: 'v2.3.4-rc.1' }, { html_url: 'https://example.org/' }]) {
    expect(() => selectRelease({ ...latest, ...bad }, [], () => true)).toThrow(/正式版/);
  }
});

test('缺包、上传未完成、空包、版本混用与重复包都中止部署', () => {
  const latest = published('2.3.4');
  for (let index = 0; index < 5; index++) {
    const assets = latest.assets.filter((_, i) => i !== index);
    expect(() => selectRelease({ ...latest, assets }, [], () => true)).toThrow(/安装包/);
  }
  const setup = latest.assets[0];
  for (const changes of [{ state: 'open' }, { size: 0 }, { browser_download_url: 'https://example.org/other.exe' }, published('2.3.3').assets[0]]) {
    const assets = [{ ...setup, ...changes }, ...latest.assets.slice(1)];
    expect(() => selectRelease({ ...latest, assets }, [], () => true)).toThrow(/安装包/);
  }
  expect(() => selectRelease({ ...latest, assets: [...latest.assets, setup] }, [], () => true)).toThrow(/安装包/);
});

test('无新封面时沿用真实的历史署名，草稿和预发布的封面不展示', () => {
  const latest = { ...published('1.3.0'), body: null };
  const history = [
    { ...published('1.2.9'), draft: true }, { ...published('1.2.8'), prerelease: true },
    published('1.2.7'), { ...published('1.2.6'), body: '缺少署名' },
    published('1.2.5'), published('1.2.4'), published('1.2.3'),
  ];
  const result = selectRelease(latest, history, file => !file.includes('v1.2.7'));
  expect(result.version).toBe('1.3.0');
  expect(result.covers.map(cover => cover.version)).toEqual(['1.2.5', '1.2.4', '1.2.3']);
});
