// Only the development platform embeds the Code-OSS web workbench.
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { existsSync, mkdtempSync, readFileSync, readdirSync, renameSync, rmSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('../web/vscode-web/', import.meta.url));
const version = readFileSync(join(root, 'VERSION'), 'utf8').trim();
const integrity = 'kzrbnxxmAmBDBLcTXQBM5Ehucdf35MI4pX1DHMPa6SFFg4IVKd18Qn6TrdG+VT4O4fk6nySovNP22GHky3nD8Q==';
const main = 'out/vs/workbench/workbench.web.main.js';
const tmp = mkdtempSync(join(root, '../.ide-'));
try {
  let archive = process.env.LOOPFORGE_IDE_ARCHIVE;
  if (archive) {
    archive = resolve(archive);
  } else {
    execFileSync('npm', ['pack', 'vscode-web@' + version, '--ignore-scripts', '--prefer-offline', '--silent'], {cwd: tmp});
    archive = join(tmp, 'vscode-web-' + version + '.tgz');
  }
  if (createHash('sha512').update(readFileSync(archive)).digest('base64') !== integrity) {
    throw new Error('Code-OSS archive failed SHA-512 verification');
  }
  execFileSync('tar', ['-xzf', archive, 'package/dist'], {cwd: tmp});
  const dist = join(tmp, 'package/dist');
  const entries = readdirSync(dist);
  if (!existsSync(join(dist, main))) throw new Error('Incomplete Code-OSS archive');
  // Never overwrite a developer's local changes or remove the license files.
  for (const name of entries) {
    const target = join(root, name);
    if (existsSync(target)) {
      execFileSync('diff', ['-qr', join(dist, name), target], {stdio: 'inherit'});
    }
  }
  for (const name of entries) {
    const target = join(root, name);
    if (!existsSync(target)) renameSync(join(dist, name), target);
  }
} finally {
  rmSync(tmp, {recursive: true, force: true});
}
