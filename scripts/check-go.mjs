import { spawnSync } from 'node:child_process';
import { readdirSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { requireSQLCipher, sqlcipherEnv } from './lib/sqlcipher-build.mjs';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const mode = process.argv[2];
const extra = process.argv.slice(3);
const skipKeyboard = extra.length === 1 && extra[0] === '--skip-keyboard' && mode === 'desktop';
if (extra.length && !skipKeyboard) throw new Error('Only desktop accepts --skip-keyboard.');
if (!['core', 'desktop', 'format', 'format-check', 'sync', 'updates'].includes(mode)) throw new Error('Use core, desktop, format, format-check, sync, or updates');
const modules = mode === 'format' || mode === 'format-check' ? ['packages/core', 'models', 'apps/desktop', 'services/sync', 'services/updates'] : mode === 'core' ? ['packages/core', 'models'] : mode === 'sync' ? ['services/sync'] : mode === 'updates' ? ['services/updates'] : ['apps/desktop'];
function sourceFiles(directory) {
  return readdirSync(directory, { withFileTypes: true }).flatMap(entry => {
    if (['build', 'dist'].includes(entry.name)) return [];
    const name = path.join(directory, entry.name);
    return entry.isDirectory() ? sourceFiles(name) : entry.name.endsWith('.go') ? [name] : [];
  });
}
function run(command, args, cwd, env, capture = false) {
  const result = spawnSync(command, args, { cwd, env, encoding: 'utf8', stdio: capture ? 'pipe' : 'inherit' });
  if (result.error) throw result.error;
  if (result.status !== 0) {
    if (capture) console.error(result.stderr);
    process.exit(result.status ?? 1);
  }
  return result.stdout ?? '';
}
for (const module of modules) {
  const cwd = path.join(root, module);
  const desktop = module === 'apps/desktop';
  if (mode === 'desktop' && desktop) requireSQLCipher(root);
  // Portable modules build without the workspace; the desktop links cgo speech runtimes.
  let env = desktop ? { ...process.env, CGO_ENABLED: '1' } : { ...process.env, GOWORK: 'off' };
  if (mode === 'desktop' && desktop) env = sqlcipherEnv(env);
  // Relative paths keep Windows formatting commands within its command-line limit.
  const files = sourceFiles(cwd).map(file => path.relative(cwd, file));
  if (mode === 'format') run('gofmt', ['-w', ...files], cwd, env);
  else if (mode === 'format-check') {
    const unformatted = run('gofmt', ['-l', ...files], cwd, env, true).trim();
    if (unformatted) { console.error(`Unformatted Go files:\n${unformatted}`); process.exit(1); }
  } else {
    const unformatted = run('gofmt', ['-l', ...files], cwd, env, true).trim();
    if (unformatted) { console.error(`Unformatted Go files:\n${unformatted}`); process.exit(1); }
    // Cache compilation, but execute every desktop test on each native CI run.
    const tags = mode === 'desktop' ? ['-tags', 'sqlcipher'] : [];
    run('go', ['test', ...tags, ...(mode === 'desktop' ? ['-count=1'] : []), './...'], cwd, env);
    run('go', ['vet', ...tags, './...'], cwd, env);
  }
}
if (mode === 'desktop' && process.platform === 'darwin') {
  run(process.execPath, [path.join(root, 'scripts/test-macos-hold.mjs')], root, process.env);
  if (!skipKeyboard) run(process.execPath, [path.join(root, 'scripts/check-keyboard.mjs')], root, process.env);
}
