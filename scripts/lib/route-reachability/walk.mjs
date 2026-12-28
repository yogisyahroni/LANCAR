// Penelusuran berkas sumber per klien dan per service.
import { existsSync, readdirSync } from 'node:fs';
import path from 'node:path';

// Artefak build tidak dipindai: yang dibaca adalah sumber, bukan hasil build.
const SKIP_DIRS = new Set(['node_modules', 'dist', 'build']);

export function walk(dir, exts) {
  const out = [];
  if (!existsSync(dir)) return out;
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      if (SKIP_DIRS.has(entry.name)) continue;
      out.push(...walk(full, exts));
    } else if (exts.some((e) => entry.name.endsWith(e))) {
      out.push(full);
    }
  }
  return out;
}
