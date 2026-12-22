// Guard untuk BUG-CI-SECOND-RUN-DSN-001.
//
// Kegagalan aslinya bukan test yang salah, melainkan step run kedua yang tidak
// membawa DSN: GitHub Actions tidak mewarisi env antar-step, jadi step kedua
// berhenti di "DSN tidak diset" dan gate melaporkan 13 FAIL yang terlihat
// seperti sisa data. Perbaikannya sudah ada di coverage-gate.yml - DSN diset di
// kedua step dan masing-masing punya assertion `: "${VAR:?}"`.
//
// Yang belum ada adalah penjaga terhadap penghapusan. Satu baris yang hilang di
// step kedua akan mengembalikan gejala yang sama, dan gejalanya menyesatkan.
// Guard ini memeriksa teks workflow sebagai data, bukan menjalankan YAML parser
// (repo belum punya dependensi itu), dengan dua arah yang harus terbukti:
//
//   - DSN hilang / assertion hilang  -> tertangkap;
//   - workflow yang sah              -> lolos.

import { readFileSync } from "node:fs";

export const FIRST_RUN_STEP = "Measure Go statement coverage";
export const SECOND_RUN_STEP = "Integration suites, second run on the same database";
export const REQUIRED_DSNS = [
  "TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL",
  "TEMBUS_TEST_DATABASE_URL",
];

// Memecah blok `- name:` menjadi {name, body}. Sengaja sederhana: yang dibaca
// hanya indentasi dan baris `- name:`, cukup untuk file yang kita kendalikan.
export function extractSteps(yaml) {
  const lines = String(yaml).split(/\r?\n/);
  const steps = [];
  let current = null;
  let currentIndent = 0;
  for (const line of lines) {
    const match = /^(\s*)-\s+name:\s*(.+?)\s*$/.exec(line);
    if (match) {
      if (current) steps.push(current);
      currentIndent = match[1].length;
      current = { name: match[2].replace(/^["']|["']$/g, ""), body: [] };
      continue;
    }
    if (current) {
      const indent = /^\s*/.exec(line)[0].length;
      // Blok berakhir ketika ada baris berisi yang indentasinya tidak lebih
      // dalam dari `- name:` miliknya.
      if (line.trim() !== "" && indent <= currentIndent) {
        steps.push(current);
        current = null;
        continue;
      }
      current.body.push(line);
    }
  }
  if (current) steps.push(current);
  return steps;
}

export function findStep(steps, name) {
  return steps.find((step) => step.name.includes(name)) ?? null;
}

export function hasDsn(step, variable) {
  if (!step) return false;
  const pattern = new RegExp(`(^|\\s)${variable}\\s*:`, "m");
  return pattern.test(step.body.join("\n"));
}

// Assertion yang dimaksud adalah bentuk shell parameter expansion
// `: "${VAR:?...}"`, bukan sekadar penyebutan nama variabel.
export function hasAssertion(step, variable) {
  if (!step) return false;
  const pattern = new RegExp(`:\\s*"\\$\\{${variable}:\\?[^}]*\\}"`);
  return pattern.test(step.body.join("\n"));
}

// Audit utama. Mengembalikan daftar masalah supaya pemanggil bisa mencetaknya
// apa adanya, bukan sekadar boolean yang menyembunyikan penyebabnya.
export function auditWorkflow(yaml) {
  const steps = extractSteps(yaml);
  const problems = [];

  for (const [label, stepName] of [
    ["run pertama", FIRST_RUN_STEP],
    ["run kedua", SECOND_RUN_STEP],
  ]) {
    const step = findStep(steps, stepName);
    if (!step) {
      problems.push(`${label}: step "${stepName}" tidak ditemukan`);
      continue;
    }
    for (const variable of REQUIRED_DSNS) {
      if (!hasDsn(step, variable)) {
        problems.push(`${label}: ${variable} tidak diset`);
      }
      if (!hasAssertion(step, variable)) {
        problems.push(`${label}: assertion ": \\"\${${variable}:?}\\"" tidak ada`);
      }
    }
  }

  return { ok: problems.length === 0, problems, steps };
}

// Policy skip lokal untuk helper test Go: berkas yang mematikan test saat DSN
// kosong dengan pesan "CI" harus juga punya jalur `t.Skip`, kecuali ia memang
// hanya berjalan di belakang gerbang eksplisit (openDisposableDB) - gerbang itu
// sendiri sudah memakai t.Skipf lebih dulu.
export function helperPolicyProblems(filename, source) {
  const text = String(source);
  const fatalNearDsn = /t\.Fatalf\([^)]*(?:DSN|DATABASE_URL)/i.test(text);
  if (!fatalNearDsn) return [];
  const hasCiGuard = /os\.Getenv\("CI"\)/.test(text);
  if (!hasCiGuard) {
    return [`${filename}: t.Fatalf soal DSN tanpa gerbang CI; suite lokal akan mati`];
  }
  const hasSkip = /t\.Skip[f]?\(/.test(text);
  if (!hasSkip) {
    return [`${filename}: t.Fatalf soal DSN tanpa jalur t.Skip untuk lokal`];
  }
  return [];
}

export function readWorkflow(path = ".github/workflows/coverage-gate.yml") {
  return readFileSync(path, "utf8");
}
