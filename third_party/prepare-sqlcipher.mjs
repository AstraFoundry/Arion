import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { copyFileSync, cpSync, mkdirSync, mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const destination = fileURLToPath(new URL('.', import.meta.url));
const pins = JSON.parse(readFileSync(new URL('./sqlcipher-upstream-sha256.json', import.meta.url)));
const [sqlcipherArchive, libtomcryptArchive, windowsCompiler] = process.argv.slice(2);
if (!sqlcipherArchive || Boolean(libtomcryptArchive) !== Boolean(windowsCompiler)) {
  throw new Error('Usage: node third_party/prepare-sqlcipher.mjs SQLCIPHER_ARCHIVE [LIBTOMCRYPT_ARCHIVE MINGW_PREFIX]');
}

const temporary = mkdtempSync(path.join(tmpdir(), 'arion-sqlcipher-'));
function unpack(name, archive) {
  const source = path.join(temporary, name);
  const bytes = readFileSync(archive);
  const checksum = createHash('sha256').update(bytes).digest('hex');
  if (checksum !== pins[name].sha256) throw new Error(`Archive checksum mismatch for ${name}`);
  mkdirSync(source);
  execFileSync('tar', ['-xzf', '-', '--strip-components', '1', '-C', source], { input: bytes });
  return source;
}

try {
  const sqlcipher = unpack('sqlcipher', sqlcipherArchive);
  const libtomcrypt = libtomcryptArchive ? unpack('libtomcrypt', libtomcryptArchive) : null;
  execFileSync('sh', ['./configure', '--disable-tcl', '--enable-fts5', '--with-tempstore=yes'], {
    cwd: sqlcipher, stdio: 'inherit',
  });
  execFileSync('make', ['sqlite3.c', 'sqlite3.h'], { cwd: sqlcipher, stdio: 'inherit' });
  if (libtomcrypt) {
    execFileSync('make', ['libtomcrypt.a', `CROSS_COMPILE=${windowsCompiler}-`, `CC=${windowsCompiler}-gcc`], {
      cwd: libtomcrypt, stdio: 'inherit',
    });
  }
  const sqlcipherDirectory = path.join(destination, 'sqlcipher');
  mkdirSync(sqlcipherDirectory, { recursive: true });
  for (const file of ['sqlite3.c', 'sqlite3.h', 'LICENSE.md']) {
    copyFileSync(path.join(sqlcipher, file), path.join(sqlcipherDirectory, file));
  }
  if (libtomcrypt) {
    const libtomcryptDirectory = path.join(destination, 'libtomcrypt');
    mkdirSync(path.join(libtomcryptDirectory, 'src'), { recursive: true });
    cpSync(path.join(libtomcrypt, 'src', 'headers'), path.join(libtomcryptDirectory, 'src', 'headers'), { recursive: true });
    for (const file of ['libtomcrypt.a', 'LICENSE']) {
      copyFileSync(path.join(libtomcrypt, file), path.join(libtomcryptDirectory, file));
    }
  }
} finally {
  rmSync(temporary, { recursive: true, force: true });
}
