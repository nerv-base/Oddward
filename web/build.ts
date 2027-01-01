import { resolve } from 'node:path';
import { readdir, rm } from 'node:fs/promises';

const outdir = resolve(import.meta.dir, 'dist');
await rm(outdir, { recursive: true, force: true });
const result = await Bun.build({
  entrypoints: ['./index.html'],
  outdir,
  // 文档站也从官网读取这两个入口，更新内容时无需重新部署入口页。
  naming: { chunk: 'site.[ext]', asset: '[name].[ext]' },
  target: 'browser',
  minify: true,
  metafile: true,
  define: { 'process.env.NODE_ENV': '"production"' },
});
if (!result.success) throw new AggregateError(result.logs);
if (!result.metafile) throw new Error('构建缺少依赖清单，无法收集许可声明');
for (const name of ['site.js', 'site.css', 'icon.svg']) {
  if (!await Bun.file(resolve(outdir, name)).exists()) throw new Error('缺少站点入口 ' + name);
}

// 按实际构建输入收集声明，只打包这一版用到的文件。
const packages = new Set<string>();
for (const filename of Object.keys(result.metafile.inputs)) {
  const match = filename.replaceAll('\\','/').match(/^node_modules\/((?:@[^/]+\/)?[^/]+)\//);
  if (match) packages.add(match[1]);
}
const notices = [await Bun.file('registry-LICENSE.txt').text(), await Bun.file('Sunbeam-LICENSE.txt').text()];
for (const name of [...packages].sort()) {
  const dir = resolve('node_modules', name);
  const pkg = await Bun.file(dir + '/package.json').json();
  const texts = (await readdir(dir)).filter(n => /^(license|licence|notice|copying)(\.|$)/i.test(n));
  if (!texts.length) throw new Error('缺少许可声明 ' + name);
  notices.push(name + ' ' + pkg.version);
  for (const file of texts) notices.push(await Bun.file(dir + '/' + file).text());
}
await Bun.write(outdir + '/THIRD_PARTY_NOTICES.txt', notices.join('\n\n'));
await Bun.write(outdir + '/LICENSE', Bun.file('../LICENSE'));
console.log('网页资源', result.outputs.length, '个，依赖声明', packages.size, '份');
