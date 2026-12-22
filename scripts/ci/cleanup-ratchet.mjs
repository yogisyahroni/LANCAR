// Ratchet untuk pembersihan fixture yang menelan galatnya.
//
// Masalahnya nyata dan sudah terbukti di repo ini: fixture refund memakai
// `_, _ = db.Exec(...)` sehingga kegagalan pembersihan (FK RESTRICT, trigger
// imutabilitas, urutan keliru) tidak pernah terlihat, dan suite baru merah pada
// run KEDUA - jauh dari penyebabnya (BUG-REFUND-FIXTURE-CLEANUP-001).
//
// Ratchet ini bukan pembersih: ia hanya memastikan jumlahnya TIDAK BERTAMBAH.
// Angka yang turun adalah kemajuan dan selalu lulus.
//
// Baseline diambil dari pengukuran nyata, bukan dari tebakan: saat diukur,
// repo berisi 205 pemanggilan (40 `Exec(` + 165 `ExecContext(`) di 51 berkas.
// Catatan: tugas menyebut angka 177, yang tidak cocok dengan pengukuran apa pun
// setelah pola dihitung lengkap; baseline memakai angka terukur dan selisihnya
// dicatat sebagai utang di docs/task-evidence/DX-2026-003.md.

import { readFileSync, readdirSync, statSync, writeFileSync } from "node:fs";
import { join, relative } from "node:path";

/** Pola pembersihan yang menelan galat. */
export const SWALLOW_PATTERN = /\b_,\s*_\s*=\s*(?:db|tx)\.Exec(?:Context)?\s*\(/;

const SKIP_DIRS = new Set(["node_modules", ".git", "vendor", "dist", "build"]);

function walkGoTests(root) {
  const out = [];
  const walk = (dir) => {
    let entries;
    try {
      entries = readdirSync(dir);
    } catch {
      return;
    }
    for (const entry of entries) {
      if (SKIP_DIRS.has(entry)) continue;
      const full = join(dir, entry);
      let st;
      try {
        st = statSync(full);
      } catch {
        continue;
      }
      if (st.isDirectory()) walk(full);
      else if (entry.endsWith("_test.go")) out.push(full);
    }
  };
  walk(root);
  return out;
}

/**
 * Hitung kemunculan pola penelan galat.
 *
 * @param {Array<{file: string, src: string}>|null} sources null = baca dari disk
 * @param {string} root direktori akar pencarian
 */
export function countSwallowed(sources = null, root = "backend") {
  const items =
    sources ??
    walkGoTests(root).map((full) => ({
      file: relative(process.cwd(), full).replace(/\\/g, "/"),
      src: readFileSync(full, "utf8"),
    }));

  const files = {};
  let total = 0;
  for (const { file, src } of items) {
    let n = 0;
    for (const line of src.split("\n")) {
      if (SWALLOW_PATTERN.test(line)) n += 1;
    }
    if (n > 0) {
      files[file] = (files[file] ?? 0) + n;
      total += n;
    }
  }
  return { total, files };
}

/**
 * Bandingkan hasil sekarang dengan baseline.
 *
 * Lulus bila total sekarang <= baseline.total DAN tidak ada berkas yang
 * jumlahnya naik di atas baseline-nya. Pemeriksaan per berkas penting: total
 * bisa tetap sama sementara satu berkas bertambah dan berkas lain berkurang,
 * dan itu tetap tanda pembersihan baru yang menelan galat.
 */
export function compareToBaseline(current, baseline) {
  if (current.total > baseline.total) {
    const rows = Object.entries(current.files)
      .filter(([file, n]) => n > (baseline.files?.[file] ?? 0))
      .map(([file, n]) => `  ${file}: ${baseline.files?.[file] ?? 0} -> ${n}`);
    return {
      ok: false,
      message:
        `jumlah pembersihan yang menelan galat NAIK: ${baseline.total} -> ${current.total}\n` +
        (rows.length ? `berkas yang bertambah:\n${rows.join("\n")}` : ""),
    };
  }

  const grown = Object.entries(current.files).filter(
    ([file, n]) => n > (baseline.files?.[file] ?? 0),
  );
  if (grown.length > 0) {
    return {
      ok: false,
      message:
        "sebagian berkas bertambah walau total tidak naik:\n" +
        grown.map(([file, n]) => `  ${file}: ${baseline.files?.[file] ?? 0} -> ${n}`).join("\n"),
    };
  }

  return { ok: true, message: `OK: ${current.total} <= baseline ${baseline.total}` };
}

const isMain = process.argv[1] && process.argv[1].endsWith("cleanup-ratchet.mjs");

if (isMain) {
  const baselinePath = process.env.CLEANUP_RATCHET_BASELINE ?? "ci/cleanup-ratchet-baseline.json";
  const write = process.argv.includes("--write");
  const current = countSwallowed();

  if (write) {
    // Baseline hanya boleh turun. Menuliskan angka yang lebih besar akan
    // melemahkan ratchet diam-diam, jadi itu ditolak.
    let previous = null;
    try {
      previous = JSON.parse(readFileSync(baselinePath, "utf8"));
    } catch {
      previous = null;
    }
    if (previous && current.total > previous.total) {
      console.error(
        `menolak menaikkan baseline: ${previous.total} -> ${current.total} (ratchet hanya boleh turun)`,
      );
      process.exit(1);
    }
    writeFileSync(baselinePath, JSON.stringify(current, null, 2) + "\n");
    console.log(`baseline ditulis: ${current.total} di ${Object.keys(current.files).length} berkas`);
    process.exit(0);
  }

  let baseline;
  try {
    baseline = JSON.parse(readFileSync(baselinePath, "utf8"));
  } catch {
    console.error(
      `baseline tidak terbaca: ${baselinePath}. Jalankan: node scripts/ci/cleanup-ratchet.mjs --write`,
    );
    process.exit(1);
  }

  const res = compareToBaseline(current, baseline);
  if (!res.ok) {
    console.error(res.message);
    console.error(
      "\nPerbaiki: bungkus pembersihan dengan testdb.Cleanup (backend/pkg/testdb) atau periksa galatnya " +
        "lewat t.Errorf. Jangan menaikkan baseline.",
    );
    process.exit(1);
  }
  console.log(res.message);
}
