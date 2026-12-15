// Desktop builds pass -tags sqlcipher and refuse to compile when the
// prepared amalgamation is absent. This module does not download it.
import { existsSync } from 'node:fs';
import path from 'node:path';

export function requireSQLCipher(root) {
  const directory = path.join(root, 'third_party', 'sqlcipher');
  const missing = ['sqlite3.c', 'sqlite3.h'].filter(name => !existsSync(path.join(directory, name)));
  if (missing.length) {
    throw new Error(`SQLCipher source ${missing.join(' and ')} is missing from third_party/sqlcipher. Prepare it locally with node third_party/prepare-sqlcipher.mjs <archive> before building the desktop app. Desktop builds do not download SQLCipher.`);
  }
}

export function sqlcipherEnv(env) {
  const fields = (env.GOFLAGS ?? '').split(/\s+/).filter(Boolean);
  let tagged = false;
  const next = fields.map(field => {
    const bare = field.replace(/^-+/, '');
    if (!bare.startsWith('tags=')) return field;
    tagged = true;
    const tags = bare.slice('tags='.length).split(',').filter(Boolean);
    if (!tags.includes('sqlcipher')) tags.push('sqlcipher');
    const prefix = field.startsWith('--') ? '--' : '-';
    return `${prefix}tags=${tags.join(',')}`;
  });
  if (!tagged) next.push('-tags=sqlcipher');
  return { ...env, GOFLAGS: next.join(' ') };
}
