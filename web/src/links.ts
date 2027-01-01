import { edition } from '../../artifacts/website/release';

export const repo = 'https://github.com/nerv-base/Oddward';
export const { version, release, packages } = edition;
export const source = repo + '/blob/v' + version + '/';

// 本地预览在一个端口内切换，正式站点通过两个域名共享同一份构建。
export const docsHost = location.hostname === 'docs.oddward.org';
export const home = docsHost ? 'https://oddward.org/' : '#home';

export function guide(path: string) {
  const origin = location.hostname === 'oddward.org' ? 'https://docs.oddward.org/' : '';
  return origin + '#docs/' + path;
}

// 文档入口和脚本位于不同域名，静态文件相对于脚本加载。
export function asset(path: string) {
  return docsHost ? new URL(path, import.meta.url).href : path;
}
