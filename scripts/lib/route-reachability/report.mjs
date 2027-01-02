// Perakitan baris hasil, render laporan, dan pemeriksaan baseline.
import { existsSync, readFileSync, writeFileSync, mkdirSync } from 'node:fs';
import path from 'node:path';
import { ROOT, REPORT, BASELINE } from './paths.mjs';
import { NO_ROUTE_GATEWAY, normalize } from './services.mjs';

export const STATUSES = ['TERJANGKAU', 'TIDAK_TERJANGKAU', 'UNKNOWN'];

export function buildRows(calls, model, classify) {
  const rows = calls.map((call) => {
    const { status, gateway, elsewhere, reason, handlers } = classify(
      call.routePath,
      model,
      call.method,
    );
    return {
      client: call.client,
      method: call.method,
      path: normalize(call.routePath),
      gateway,
      status,
      elsewhere,
      handlers: handlers || [],
      reason: reason || '',
      sources: [...call.sources].sort().slice(0, 3),
    };
  });

  rows.sort(
    (a, b) =>
      a.client.localeCompare(b.client) ||
      a.path.localeCompare(b.path) ||
      a.method.localeCompare(b.method),
  );
  return rows;
}

export function summarize(rows) {
  const byStatus = rows.reduce((acc, r) => ((acc[r.status] = (acc[r.status] || 0) + 1), acc), {});
  const offenders = rows.filter((r) => r.status === 'TIDAK_TERJANGKAU');
  const unknown = rows.filter((r) => r.status === 'UNKNOWN');
  return { byStatus, offenders, unknown };
}

export function offenderKeys(offenders) {
  return offenders.map((r) => `${r.client} ${r.method} ${r.path}`).sort();
}

export function renderReport(rows, { byStatus, offenders, unknown }) {
  const lines = [];
  lines.push('# ROUTE REACHABILITY - panggilan klien vs jalur gateway ke service');
  lines.push('');
  lines.push('Dibangkitkan `scripts/route_reachability.mjs`. **Jangan disunting tangan.**');
  lines.push('');
  lines.push(`Total panggilan unik: **${rows.length}**.`);
  lines.push('');
  lines.push('| Status | Jumlah |');
  lines.push('|---|---|');
  for (const key of STATUSES) lines.push(`| ${key} | ${byStatus[key] || 0} |`);
  lines.push('');

  // Dua kelas kegagalan TIDAK_TERJANGKAU, dipisah karena tindakannya berbeda:
  // yang pertama perbaikan aturan gateway, yang kedua pekerjaan backend.
  const elsewhereRows = offenders.filter((r) => r.elsewhere.length > 0);
  const missingRows = offenders.filter((r) => r.elsewhere.length === 0);
  lines.push('Kelas kegagalan:');
  lines.push('');
  lines.push('| Kelas | Jumlah | Tindakan |');
  lines.push('|---|---|---|');
  lines.push(
    `| Gateway mengarah ke service yang salah (handler ada di service lain) | ${elsewhereRows.length} | ` +
      'perbaiki policy gateway / pindahkan handler |',
  );
  lines.push(
    `| Handler tidak ada di service mana pun | ${missingRows.length} | ` +
      'bangun endpoint atau matikan pemanggilnya |',
  );
  lines.push('');
  lines.push('## TIDAK TERJANGKAU (gateway menuju service yang tidak mendaftarkan path)');
  lines.push('');
  if (offenders.length === 0) {
    lines.push('Tidak ada.');
  } else {
    lines.push('| Klien | Metode | Path | Gateway | Terdaftar di | Sumber |');
    lines.push('|---|---|---|---|---|---|');
    for (const r of offenders) {
      const elsewhere = r.elsewhere.length > 0 ? r.elsewhere.join(', ') : '**tidak ada di mana pun**';
      lines.push(
        `| ${r.client} | ${r.method} | \`${r.path}\` | ${r.gateway} | ${elsewhere} | \`${r.sources[0] || ''}\` |`,
      );
    }
  }
  lines.push('');
  lines.push('## UNKNOWN (butuh penyelesaian tertulis)');
  lines.push('');
  if (unknown.length === 0) {
    lines.push('Tidak ada.');
  } else {
    lines.push('| Klien | Metode | Path | Gateway | Handler terdaftar di | Penyelesaian |');
    lines.push('|---|---|---|---|---|---|');
    for (const r of unknown) {
      const handlerText =
        r.gateway === NO_ROUTE_GATEWAY
          ? r.handlers.length > 0
            ? r.handlers.join(', ')
            : '**tidak ada di mana pun**'
          : '-';
      lines.push(
        `| ${r.client} | ${r.method} | \`${r.path}\` | ${r.gateway} | ${handlerText} | ${r.reason} |`,
      );
    }
  }
  lines.push('');
  lines.push('## Rincian per klien');
  lines.push('');
  const clients = [...new Set(rows.map((r) => r.client))].sort();
  for (const client of clients) {
    const subset = rows.filter((r) => r.client === client);
    const ok = subset.filter((r) => r.status === 'TERJANGKAU').length;
    lines.push(`### ${client} - ${ok}/${subset.length} TERJANGKAU`);
    lines.push('');
    const bad = subset.filter((r) => r.status !== 'TERJANGKAU');
    if (bad.length === 0) {
      lines.push('Semua panggilan terjangkau.');
    } else {
      lines.push('| Metode | Path | Gateway | Status |');
      lines.push('|---|---|---|---|');
      for (const r of bad.slice(0, 40)) {
        lines.push(`| ${r.method} | \`${r.path}\` | ${r.gateway} | ${r.status} |`);
      }
      if (bad.length > 40) lines.push(`| … | (${bad.length - 40} baris lagi) | | |`);
    }
    lines.push('');
  }

  return lines.join('\n') + '\n';
}

// Ratchet: baseline hanya boleh turun. Drift yang MENYUSUT juga gagal, supaya
// angka lama tidak tertinggal sebagai izin yang tidak lagi dibutuhkan.
//
// `baselinePath` bisa diarahkan ke berkas lain supaya gerbang ini punya kanari:
// test memberi masukan sengaja rusak dan menuntut exit 1 (§31.1). Gerbang yang
// tidak pernah terbukti bisa gagal bukan gerbang.
export function checkAgainstBaseline(currentKeys, baselinePath = BASELINE) {
  if (!existsSync(baselinePath)) {
    console.error('baseline belum ada; jalankan tanpa --check untuk membuatnya');
    return 1;
  }
  const baseline = JSON.parse(readFileSync(baselinePath, 'utf8'));
  const baselineKeys = (baseline.offenders || []).slice().sort();
  const added = currentKeys.filter((k) => !baselineKeys.includes(k));
  const removed = baselineKeys.filter((k) => !currentKeys.includes(k));

  if (added.length > 0) {
    console.error(`TIDAK TERJANGKAU baru (${added.length}):\n  ` + added.slice(0, 10).join('\n  '));
    return 1;
  }
  if (removed.length > 0) {
    console.error(
      `drift menyusut (${removed.length}). Turunkan baseline agar ratchet tidak longgar:\n  ` +
        removed.slice(0, 10).join('\n  '),
    );
    return 1;
  }
  console.log('route reachability: baseline cocok');
  return 0;
}

export function writeArtifacts(
  rendered,
  currentKeys,
  { reportFile = REPORT, baselineFile = BASELINE } = {},
) {
  if (!existsSync(path.dirname(reportFile))) mkdirSync(path.dirname(reportFile), { recursive: true });
  writeFileSync(reportFile, rendered, 'utf8');
  // Baseline hanya boleh turun: offender baru tetap dilaporkan, tetapi tidak
  // pernah masuk baseline tanpa persetujuan LEAD.
  const previous = existsSync(baselineFile)
    ? JSON.parse(readFileSync(baselineFile, 'utf8')).offenders || []
    : currentKeys;
  const kept = currentKeys.filter((key) => previous.includes(key));
  const added = currentKeys.filter((key) => !previous.includes(key));
  if (added.length > 0) {
    console.warn(
      `baseline tidak dinaikkan; ${added.length} offender baru dicatat di laporan saja`,
    );
  }
  writeFileSync(
    baselineFile,
    JSON.stringify(
      { _comment: 'Diisi scripts/route_reachability.mjs; hanya boleh turun.', offenders: kept },
      null,
      2,
    ) + '\n',
    'utf8',
  );
  return { kept, added };
}

export function reportPath() {
  return path.relative(ROOT, REPORT);
}
