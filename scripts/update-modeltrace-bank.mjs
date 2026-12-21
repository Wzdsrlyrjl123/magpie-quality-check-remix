// Refresh the bundled ModelTrace candidate bank from the Dubias reference
// library at lm.ikale.io (source repository: Ikaleio/dubias).
//
// Usage: npm run update:modeltrace-bank [-- --source <url|file>] [-- --force]
import { readFile, writeFile } from 'node:fs/promises';
import { createHash } from 'node:crypto';
import path from 'node:path';

const root = path.resolve(import.meta.dirname, '..');
const target = path.join(root, 'internal/check/web/modeltrace/unified_bank.json');
const defaultSources = [
  'https://raw.githubusercontent.com/Ikaleio/dubias/main/data/unified_bank.json',
  'https://cdn.jsdelivr.net/gh/Ikaleio/dubias@main/data/unified_bank.json',
];

const args = process.argv.slice(2);
const sourceIndex = args.indexOf('--source');
const sources = sourceIndex >= 0 ? [args[sourceIndex + 1]] : defaultSources;
const force = args.includes('--force');

function summarize(data) {
  const bank = JSON.parse(data);
  if (bank.schema !== 'robust-number-fingerprint-bank') throw Error(`不是 ModelTrace 指纹库（schema=${bank.schema}）`);
  if (!bank.built_at || !Array.isArray(bank.models) || !bank.models.length) throw Error('指纹库缺少 built_at 或 models');
  bank.models.forEach((model, index) => {
    if (!model.id || !Array.isArray(model.counts) || model.counts.length !== 355) throw Error(`第 ${index + 1} 个候选不完整`);
  });
  const families = new Set(bank.models.map(model => model.family || model.family_name));
  return { built_at: bank.built_at, model_count: bank.models.length, family_count: families.size, sha256: createHash('sha256').update(data).digest('hex') };
}

async function load(source) {
  if (/^https?:\/\//i.test(source)) {
    const response = await fetch(source);
    if (!response.ok) throw Error(`HTTP ${response.status}`);
    return Buffer.from(await response.arrayBuffer());
  }
  return readFile(source);
}

let data, info, errors = [];
for (const source of sources) {
  try { data = await load(source); info = summarize(data); break; }
  catch (error) { errors.push(`${source}（${error.message}）`); data = undefined; }
}
if (!data) { console.error('指纹库下载失败：' + errors.join('；')); process.exit(1); }
let current;
try { current = summarize(await readFile(target)); } catch {}
if (current?.sha256 === info.sha256) {
  console.log(`已是最新指纹库：${info.built_at}，${info.model_count} 个候选 / ${info.family_count} 个家族`);
  process.exit(0);
}
if (current && current.built_at === info.built_at && !force) {
  console.log(`built_at 相同（${info.built_at}），内容有差异；如确需覆盖请加 --force`);
  process.exit(0);
}
await writeFile(target, data);
console.log(`已更新 ${target}\n${info.built_at}，${info.model_count} 个候选 / ${info.family_count} 个家族，sha256=${info.sha256}`);
console.log('重新构建并发布五个平台二进制后生效：node scripts/build-release.mjs');
