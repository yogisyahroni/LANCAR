#!/usr/bin/env node
// Gate: setiap literal SQL statis di backend/**/*.go harus lolos PREPARE.
//
// Latar belakang. Sapuan sebelumnya (scripts/ci/sql-placeholder-guard.mjs) hanya
// mencari SATU pola: placeholder yang dipakai sebagai nilai kolom dan sekaligus
// pembanding teks. Itu menangkap lima query yang gagal dengan 42P08, tetapi
// pola sempit itu tidak akan pernah menemukan query yang menyebut kolom atau
// tabel yang tidak ada (42703 / 42P01), tipe yang tidak cocok pada cast (42804),
// atau parameter yang tipenya tak dapat disimpulkan (42P18).
//
// Gate ini lebih luas: ekstrak SEMUA literal string yang berbentuk SQL, lalu
// minta Postgres mem-parsing-nya lewat PREPARE pada database yang sudah
// dimigrasi penuh. Yang gagal adalah bug nyata, bukan selera penulisan.
//
// Pengecualian harus TERTULIS. Literal dinamis (fmt.Sprintf, konkatenasi),
// DDL, dan literal multi-statement tidak dapat di-PREPARE; masing-masing
// dicatat dengan alasan di daftar pengecualian yang dihasilkan gate ini dan di
// docs/bug-sweep/PREPARE-ALL.md. Tidak ada yang diabaikan diam-diam.
//
// Pemakaian:
//   PREPARE_ALL_DSN=postgres://... node scripts/ci/prepare-all-guard.mjs [--json]
//
// Keluar 1 bila: ada galat nyata, tidak ada DSN, atau ekstraktor menemukan nol
// literal (gate kosong harus gagal, bukan lulus dengan tenang).

import { spawnSync } from "node:child_process";
import { readFileSync, readdirSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import { sqlLiterals } from "./sql-placeholder-guard.mjs";

/** Kode galat Postgres yang dianggap bukti bug, bukan ketidakcocokan setup. */
export const FAILING_CODES = {
  "42P08": "inconsistent types deduced for parameter",
  "42P18": "indeterminate datatype for parameter",
  "42804": "datatype mismatch (column vs expression)",
  "42703": "undefined column",
  "42P01": "undefined table",
  "42601": "syntax error",
};

// Kata kunci pembuka yang menandai sebuah literal sebagai kandidat SQL.
const SQL_START = /^\s*\(?\s*(SELECT|WITH|INSERT|UPDATE|DELETE|MERGE|VALUES|CREATE|ALTER|DROP|TRUNCATE|BEGIN|COMMIT|ROLLBACK|SET|CALL|DO|GRANT|COMMENT|VACUUM|ANALYZE|LOCK|REFRESH|EXPLAIN)\b/i;

/**
 * Apakah literal benar-benar SQL, bukan pesan galat yang kebetulan diawali
 * kata kunci SQL?
 *
 * Versi pertama hanya memeriksa kata pertama, sehingga pesan galat Go seperti
 * `"insert POS order delivery: %w"` atau `"delete variants lama: %w"` ikut
 * diekstrak - 159 dari 202 temuan pertama gate adalah artefak ini, bukan bug.
 * Bukti struktural di bawah ini menutupnya: pernyataan SQL dengan kata kunci
 * itu wajib memuat klausa pasangannya.
 */
export function looksLikeSql(sql) {
  // Verb format Go menandakan pesan galat/log, bukan SQL.
  if (/%[-+ #0-9.*]*[a-zA-Z]/.test(sql) && !/LIKE\s+.*%/.test(sql)) return false;

  const head = sql.match(/^\s*\(?\s*([A-Za-z]+)/);
  if (!head) return false;
  const keyword = head[1].toUpperCase();
  const body = sql.toUpperCase();

  switch (keyword) {
    case "UPDATE":
      // Perlu assignment, bukan sekadar kata SET: prefiks yang dipakai sebagai
      // pola sqlmock ("UPDATE customer_wallets SET balance") tidak lengkap dan
      // akan muncul sebagai 42601 palsu di gate.
      return /\bSET\s+[A-Za-z_][A-Za-z0-9_]*\s*=/.test(sql);
    case "INSERT":
      // INSERT butuh sumber data; "INSERT INTO tabel" saja adalah prefiks.
      return /\bINTO\b/.test(body) && /\b(VALUES|SELECT|DEFAULT\s+VALUES)\b/.test(body);
    case "DELETE":
      return /\bFROM\b/.test(body);
    case "MERGE":
      return /\bINTO\b/.test(body);
    case "SELECT":
    case "WITH":
      return /\bFROM\b|\bSELECT\b/.test(body);
    case "VALUES":
      return /\(/.test(sql);
    default:
      return SQL_START.test(sql);
  }
}

// Pernyataan yang tidak dapat di-PREPARE. Postgres hanya menerima
// SELECT / INSERT / UPDATE / DELETE / MERGE / VALUES.
const NON_PREPARABLE = /^\s*\(?\s*(CREATE|ALTER|DROP|TRUNCATE|BEGIN|COMMIT|ROLLBACK|SET|CALL|DO|GRANT|COMMENT|VACUUM|ANALYZE|LOCK|REFRESH|EXPLAIN)\b/i;

/**
 * Literal dinamis: format string (fmt.Sprintf) atau fragmen konkatenasi.
 *
 * Konkatenasi dideteksi dari POSISI literal di sumber (literal.concatenated),
 * bukan dari bentuk isinya. Versi pertama menebak dari isi ("berakhir dengan
 * $1 dan tanpa titik koma") dan itu mengecualikan query yang sah - termasuk
 * kasus 42P08 yang justru harus tertangkap. Menebak isi juga tidak stabil:
 * setiap query baru berpotensi salah klasifikasi.
 */
export function dynamicReason(sql, literal) {
  if (/%[-+ #0-9.*]*[sdvqtx]/.test(sql)) return "format-string (fmt.Sprintf)";
  if (literal?.concatenated) return "fragmen konkatenasi (literal menempel pada operator +)";
  return null;
}

/**
 * Artefak yang bukan SQL mentah untuk Postgres, dengan alasan tertulis.
 *
 * Dua kelas ini terbukti dari dump gate: keduanya dilaporkan sebagai "galat
 * sintaks" padahal kodenya benar, dan keduanya bukan bug.
 *
 *  1. Fragmen literal: potongan yang memang dirangkai belakangan (berakhir
 *     dengan koma, atau tidak punya klausa penutup). Ini berbeda dari
 *     konkatenasi `+`: fragmen bisa muncul sebagai literal utuh yang disambung
 *     lewat strings.Builder atau variabel, yang tidak terlihat dari posisi
 *     literal.
 */
export function artifactReason(sql) {
  const trimmed = sql.trim().replace(/\s+/g, " ");
  if (/,$/.test(trimmed)) return "fragmen literal (berakhir dengan koma)";
  // SELECT tanpa FROM hanya dianggap fragmen bila isinya memang daftar kolom
  // yang dipotong (mengandung koma). `SELECT now()` atau `SELECT 1` adalah
  // query sah dan harus tetap di-PREPARE - versi pertama menolak keduanya
  // sebagai "SELECT tanpa FROM" dan test-nya menangkap kesalahan itu.
  if (
    /^SELECT\b/i.test(trimmed) &&
    !/\bFROM\b/i.test(trimmed) &&
    /,/.test(trimmed.replace(/\([^)]*\)/g, ""))
  ) {
    return "fragmen literal (daftar kolom terpotong tanpa FROM)";
  }
  return null;
}

/**
 * Terjemahkan parameter bernama sqlx (`:name`) menjadi posisional (`$n`).
 *
 * Kenapa gate perlu melakukan ini sendiri: driver jmoiron/sqlx menulis ulang
 * `:name` menjadi `$N` sebelum pernyataan mencapai Postgres (lewat
 * NamedExecContext / NamedQueryContext). Sebelumnya gate mengecualikan literal
 * seperti ini dengan alasan "sqlx menulis ulang sendiri" - padahal justru
 * karena itu gate bisa menirunya, dan mengecualikannya berarti query produksi
 * seperti UpdatePreferences tidak pernah diperiksa sama sekali.
 *
 * Aturan penomoran mengikuti sqlx: satu NOMOR PER NAMA, bukan per kemunculan.
 * `:v` yang muncul dua kali menjadi `$1` di kedua tempat, karena runtime hanya
 * mengirim satu nilai untuk satu nama. Penomoran per kemunculan akan meminta
 * parameter yang tidak pernah dikirim produksi.
 *
 * Titik dua yang BUKAN parameter dilewati, dan ini bukan detail sepele - tanpa
 * penjagaan ini gate merusak SQL yang sah lalu melaporkan galatnya sebagai bug:
 *
 *   - `::` cast Postgres (`id::text` tidak boleh menjadi `id:$1text`).
 *   - isi string berkutip tunggal.
 *   - identifier berkutip ganda ("weird:name").
 *   - komentar baris (`--`) dan blok.
 *   - badan dollar-quote ($$...$$, $tag$...$tag$) yang lazim di blok DO.
 */
export function rewriteNamedParams(sql) {
  const numbers = new Map();
  let out = "";
  let i = 0;
  const n = sql.length;

  const isIdentStart = (c) => /[A-Za-z_]/.test(c);
  const isIdentPart = (c) => /[A-Za-z0-9_]/.test(c);

  while (i < n) {
    const ch = sql[i];
    const next = sql[i + 1];

    // Komentar baris: salin apa adanya sampai akhir baris.
    if (ch === "-" && next === "-") {
      const end = sql.indexOf("\n", i);
      const stop = end === -1 ? n : end;
      out += sql.slice(i, stop);
      i = stop;
      continue;
    }
    // Komentar blok.
    if (ch === "/" && next === "*") {
      const end = sql.indexOf("*/", i + 2);
      const stop = end === -1 ? n : end + 2;
      out += sql.slice(i, stop);
      i = stop;
      continue;
    }
    // String berkutip tunggal, termasuk escape '' di dalamnya.
    if (ch === "'") {
      let j = i + 1;
      while (j < n) {
        if (sql[j] === "'" && sql[j + 1] === "'") {
          j += 2;
          continue;
        }
        if (sql[j] === "'") break;
        j += 1;
      }
      const stop = Math.min(j + 1, n);
      out += sql.slice(i, stop);
      i = stop;
      continue;
    }
    // Identifier berkutip ganda.
    if (ch === '"') {
      let j = i + 1;
      while (j < n) {
        if (sql[j] === '"' && sql[j + 1] === '"') {
          j += 2;
          continue;
        }
        if (sql[j] === '"') break;
        j += 1;
      }
      const stop = Math.min(j + 1, n);
      out += sql.slice(i, stop);
      i = stop;
      continue;
    }
    // Dollar-quote: $tag$ ... $tag$ (tag boleh kosong).
    if (ch === "$") {
      const m = /^\$[A-Za-z0-9_]*\$/.exec(sql.slice(i));
      if (m) {
        const tag = m[0];
        const end = sql.indexOf(tag, i + tag.length);
        const stop = end === -1 ? n : end + tag.length;
        out += sql.slice(i, stop);
        i = stop;
        continue;
      }
    }
    // Cast Postgres `::type` - salin kedua titik dua beserta namanya.
    if (ch === ":" && next === ":") {
      out += "::";
      i += 2;
      continue;
    }
    // Parameter bernama.
    if (ch === ":" && isIdentStart(next ?? "")) {
      let j = i + 1;
      while (j < n && isIdentPart(sql[j])) j += 1;
      const name = sql.slice(i + 1, j);
      if (!numbers.has(name)) numbers.set(name, numbers.size + 1);
      out += `$${numbers.get(name)}`;
      i = j;
      continue;
    }
    out += ch;
    i += 1;
  }

  return out;
}

/** Literal yang memuat lebih dari satu pernyataan. */
export function isMultiStatement(sql) {
  // Titik koma di dalam kutip tunggal atau komentar bukan pemisah.
  const stripped = sql
    .replace(/--[^\n]*/g, "")
    .replace(/\/\*[\s\S]*?\*\//g, "")
    .replace(/'(?:[^']|'')*'/g, "''");
  const parts = stripped.split(";").map((p) => p.trim()).filter(Boolean);
  return parts.length > 1;
}

/** Ekstrak semua literal SQL beserta lokasinya. */
export function collectSqlLiterals(root) {
  const found = [];
  const walk = (dir) => {
    for (const entry of readdirSync(dir)) {
      if (entry === "vendor" || entry === "node_modules" || entry.startsWith(".")) continue;
      const full = join(dir, entry);
      const st = statSync(full);
      if (st.isDirectory()) {
        walk(full);
        continue;
      }
      if (!entry.endsWith(".go")) continue;
      const src = readFileSync(full, "utf8");
      for (const lit of sqlLiterals(src)) {
        const text = lit.text.trim();
        if (!SQL_START.test(text)) continue;
        if (!looksLikeSql(text)) continue;
        found.push({
          file: relative(root, full).replace(/\\/g, "/"),
          line: lit.line,
          sql: text,
          isTest: entry.endsWith("_test.go"),
          // Wajib diteruskan: tanpa ini gate tidak bisa membedakan literal
          // tunggal dari fragmen konkatenasi, dan penyaring konkatenasi tidak
          // pernah aktif (bug yang sempat terjadi di versi pertama).
          concatenated: lit.concatenated,
          // Matcher sqlmock adalah pola regex untuk mock, bukan query yang
          // pernah mencapai Postgres. Tanpa penanda ini, semua string
          // ExpectExec/ExpectQuery di _test.go ikut di-PREPARE dan menghasilkan
          // kegagalan sintaks yang bukan bug.
          sqlmockMatcher: lit.sqlmockMatcher,
          // Dua kelas artefak yang sama sifatnya: literal yang bukan SQL utuh.
          // Tanpa diteruskan di sini, penyaring di classify tidak pernah aktif -
          // persis bug yang dulu terjadi pada `concatenated`.
          regexLiteral: lit.regexLiteral,
          builderFragment: lit.builderFragment,
        });
      }
    }
  };
  walk(root);
  return found;
}

/** Klasifikasi satu literal: diproses PREPARE atau dikecualikan dengan alasan. */
export function classify(literal) {
  const dyn = dynamicReason(literal.sql, literal);
  if (dyn) return { kind: "excluded", reason: dyn };
  // Matcher sqlmock: pola regex untuk mock, tidak pernah mencapai Postgres.
  // Kegagalan `syntax error at or near ";"` yang berulang di _test.go berasal
  // dari sini, bukan dari kode produksi.
  if (literal.sqlmockMatcher) {
    return { kind: "excluded", reason: "matcher sqlmock (regex untuk mock, bukan query)" };
  }
  // Literal argumen regexp.MustCompile: teksnya kebetulan diawali SELECT, tetapi
  // tidak pernah dikirim ke Postgres. Dikenali dari konteks pemanggilan.
  if (literal.regexLiteral) {
    return { kind: "excluded", reason: "regex Go (regexp.MustCompile, bukan query)" };
  }
  // Potongan yang dirakit strings.Builder: bukan pernyataan utuh, jadi PREPARE
  // menolaknya dengan galat sintaks yang bukan bug.
  if (literal.builderFragment) {
    return { kind: "excluded", reason: "fragmen strings.Builder (dirakit belakangan)" };
  }
  const artifact = artifactReason(literal.sql);
  if (artifact) return { kind: "excluded", reason: artifact };
  if (isMultiStatement(literal.sql)) return { kind: "excluded", reason: "multi-statement literal" };
  if (NON_PREPARABLE.test(literal.sql)) return { kind: "excluded", reason: "DDL/transaction (not preparable)" };
  // Query ber-parameter sqlx (`:name`) TIDAK dikecualikan lagi, melainkan
  // diterjemahkan lebih dulu. Sebelumnya literal seperti ini dilewati seluruhnya,
  // sehingga UpdatePreferences dan sejenisnya tidak pernah diperiksa gate mana
  // pun - celah verifikasi yang menutupi galat kolom/tabel.
  return { kind: "prepare", sql: rewriteNamedParams(literal.sql) };
}

/**
 * Jalankan PREPARE untuk sekumpulan literal, kembalikan galat per indeks.
 *
 * Memakai spawnSync, bukan execFileSync. Versi pertama memakai execFileSync dan
 * HANYA membaca stdout: psql mengirim ERROR ke stderr dan tetap keluar dengan
 * kode 0 karena ON_ERROR_STOP=0, sehingga tidak pernah throw dan tidak pernah
 * terbaca. Gate-nya "lulus" karena tidak melihat apa pun - gate yang tidak bisa
 * menyala. spawnSync mengembalikan stdout dan stderr tanpa bergantung pada exit
 * code, jadi galat selalu terlihat.
 */
export function runPrepare(dsn, literals, { chunkSize = 40 } = {}) {
  const errors = new Map();
  for (let start = 0; start < literals.length; start += chunkSize) {
    const chunk = literals.slice(start, start + chunkSize);
    const lines = [];
    chunk.forEach((lit, i) => {
      const idx = start + i;
      // \\warn, bukan \\echo: psql menulis error ke stderr, dan stdout/stderr
      // adalah dua aliran terpisah yang digabung belakangan. Dengan \\echo,
      // semua penanda muncul lebih dulu lalu semua error menumpuk di akhir,
      // sehingga setiap error tampak milik literat TERAKHIR - gate melaporkan
      // satu kegagalan padahal tiga statement gagal. \\warn menulis ke stderr,
      // jadi penanda dan error berada di satu aliran dan urutannya benar.
      lines.push(`\\warn @@PREPARE ${idx}`);
      // Nama unik per literal supaya PREPARE ulang tidak menabrak nama lama.
      //
      // Newline sebelum titik koma WAJIB: bila literal diakhiri komentar `--`,
      // titik koma penutup ikut tertelan komentar dan psql menggabungkan
      // pernyataan berikutnya, menghasilkan
      // "syntax error at or near p<N>" yang bukan bug SQL sama sekali.
      lines.push(`PREPARE p${idx} AS ${lit.sql.replace(/;\s*$/, "")}\n;`);
    });
    const script = lines.join("\n") + "\n";
    // VERBOSITY verbose menyertakan SQLSTATE di setiap ERROR; tanpa itu gate
    // tidak bisa mengelompokkan galat per kode dan semua temuan tercatat
    // "unknown".
    const proc = spawnSync("psql", [dsn, "-v", "ON_ERROR_STOP=0", "-v", "VERBOSITY=verbose", "-q", "-X", "-f", "-"], {
      input: script,
      encoding: "utf8",
      maxBuffer: 32 * 1024 * 1024,
    });
    // -a (echo all) membuat psql mencetak setiap pernyataan yang dijalankan,
    // sehingga galat bisa dipetakan ke literal yang menyebabkannya walau
    // penanda echo tidak sempat tercetak.
    // Hanya stderr: di sanalah penanda maupun error berada, sehingga urutannya
    // terjaga. stdout tetap dibaca untuk mendeteksi psql yang tidak ada.
    const out = `${proc.stderr ?? ""}\n${proc.stdout ?? ""}`;
    let current = null;
    let pendingSql = null;
    for (const raw of out.split(/\r?\n/)) {
      const marker = raw.match(/@@PREPARE (\d+)/);
      if (marker) {
        current = Number(marker[1]);
        pendingSql = null;
        continue;
      }
      const err = raw.match(/ERROR:\s+(.*)$/);
      if (err && !errors.has(current ?? -1)) {
        const codeHit = raw.match(/\b(42P08|42P18|42804|42703|42P01|42601)\b/);
        const key = current === null ? -1 : current;
        if (!errors.has(key)) errors.set(key, { message: err[1].trim(), code: codeHit ? codeHit[1] : null });
      }
    }
    if (proc.error) {
      errors.set(-1, { message: `psql tidak dapat dijalankan: ${proc.error.message}`, code: null });
    }
  }
  return errors;
}

function main() {
  const dsn = process.env.PREPARE_ALL_DSN ?? "";
  const root = process.argv.includes("--root")
    ? process.argv[process.argv.indexOf("--root") + 1]
    : "backend";
  const asJson = process.argv.includes("--json");
  const baselinePath = process.env.PREPARE_ALL_BASELINE ?? "";

  if (!dsn) {
    console.error("PREPARE_ALL_DSN tidak diset; gate butuh database yang sudah dimigrasi penuh.");
    return 1;
  }

  const literals = collectSqlLiterals(root);
  if (literals.length === 0) {
    console.error(`Ekstraktor menemukan 0 literal SQL di ${root}. Gate kosong harus gagal.`);
    return 1;
  }

  const toPrepare = [];
  const excluded = [];
  for (const lit of literals) {
    const verdict = classify(lit);
    // `verdict.sql` adalah bentuk yang benar-benar dikirim driver: parameter
    // sqlx sudah menjadi $n. Yang di-PREPARE harus bentuk itu, bukan literal
    // mentah - kalau tidak, terjemahannya sia-sia dan PREPARE menolak SQL sah.
    // Lokasi asli (file/line) tetap dibawa supaya temuan bisa ditunjuk.
    if (verdict.kind === "prepare") toPrepare.push({ ...lit, sql: verdict.sql ?? lit.sql });
    else excluded.push({ ...lit, reason: verdict.reason });
  }

  const errors = runPrepare(dsn, toPrepare);
  const byCode = {};
  const failures = [];
  toPrepare.forEach((lit, i) => {
    const err = errors.get(i);
    if (!err) return;
    // Hanya kode yang diakui yang dihitung bug; galat lain dilaporkan
    // terpisah supaya tidak diam-diam dianggap lulus.
    const code = err.code ?? "unknown";
    byCode[code] = (byCode[code] ?? 0) + 1;
    failures.push({
      file: lit.file,
      line: lit.line,
      code,
      message: err.message,
      identity: identityOf(lit, code, err.message),
    });
  });

  // Ratchet terhadap baseline.
  //
  // Gate ini dipasang ketika 23 literal masih gagal karena skema memang belum
  // punya kolom/tabel yang dirujuk (mis. orders.courier_id, tabel couriers).
  // Menutup semuanya sekaligus berarti menulis 23 migrasi dan 23 test dalam
  // satu ronde; membiarkannya tanpa gate berarti tidak ada yang mencegah
  // kegagalan baru. Baseline tertulis adalah jalan tengahnya: kegagalan yang
  // SUDAH diketahui dicatat, gate GAGAL pada kegagalan BARU, dan daftar itu
  // tidak boleh bertambah - setiap perbaikan harus menghapus entrinya.
  const baseline = baselinePath ? readBaseline(baselinePath) : null;
  const known = new Set(baseline?.known ?? []);
  const newFailures = failures.filter((f) => !known.has(f.identity));
  const fixedSinceBaseline = baseline
    ? [...known].filter((k) => !failures.some((f) => f.identity === k))
    : [];

  const report = {
    total: literals.length,
    prepared: toPrepare.length,
    excluded: excluded.length,
    failing: failures.length,
    byCode,
    failures,
    newFailures,
    baseline: baseline ? { path: baselinePath, known: known.size, fixedSinceBaseline } : null,
    exclusions: excluded.map((e) => ({ file: e.file, line: e.line, reason: e.reason })),
  };

  if (asJson) {
    console.log(JSON.stringify(report, null, 2));
  } else {
    console.log(`literal SQL diekstrak : ${report.total}`);
    console.log(`di-PREPARE            : ${report.prepared}`);
    console.log(`dikecualikan (tertulis): ${report.excluded}`);
    for (const [code, n] of Object.entries(byCode)) {
      console.log(`  ${code} (${FAILING_CODES[code] ?? "unclassified"}): ${n}`);
    }
    if (baseline) {
      console.log(
        `baseline             : ${known.size} diketahui, ${fixedSinceBaseline.length} sudah diperbaiki, ${newFailures.length} BARU`,
      );
      if (fixedSinceBaseline.length) {
        console.log("  entri baseline yang sudah tidak gagal (hapus dari baseline):");
        for (const id of fixedSinceBaseline) console.log(`    - ${id}`);
      }
    }
    if (newFailures.length) {
      console.log("");
      for (const f of newFailures) console.error(`GAGAL ${f.code} ${f.file}:${f.line}  ${f.message}`);
    }
  }

  if (newFailures.length) {
    console.error("");
    console.error(`${newFailures.length} literal SQL gagal PREPARE dan tidak ada di baseline.`);
    return 1;
  }
  if (failures.length) {
    // Jangan pernah mencetak "semua lolos" selama masih ada kegagalan yang
    // diketahui: itu klaim yang menyesatkan dan membuat baseline terlihat
    // seperti keberhasilan.
    console.log("");
    console.log(
      `OK (ratchet): tidak ada kegagalan BARU. ${failures.length} kegagalan lama masih tercatat di baseline dan harus disusutkan.`,
    );
    return 0;
  }
  console.log("");
  console.log("OK: semua literal SQL statis lolos PREPARE.");
  return 0;
}

/**
 * Identitas stabil satu kegagalan: berkas + kode + pesan ternormalisasi.
 *
 * Line number sengaja TIDAK dipakai: setiap penyuntingan berkas menggeser baris
 * dan akan membuat seluruh baseline terlihat "baru" (gate merah) atau "sudah
 * diperbaiki" (diam-diam hilang). Pesan dinormalisasi dengan membuang angka dan
 * identifier berkuota supaya posisi parameter tidak mengubah identitas.
 */
function identityOf(literal, code, message) {
  // Nama kolom/tabel di dalam kutip DIPERTAHANKAN. Versi pertama mengganti
  // setiap kutipan dengan "…", sehingga `column "a"` dan `column "b"` di berkas
  // yang sama menjadi identitas yang sama - kegagalan baru bisa menyamar
  // sebagai entri baseline lama dan lolos tanpa terdeteksi. Hanya angka yang
  // dinormalisasi, karena posisi parameter bergeser saat query disunting.
  // Nama PREPARE yang dibuat gate (`p1517`) memuat nomor urut yang bergeser
  // setiap kali literal ditambah atau dihapus. Tanpa normalisasi ini, identitas
  // yang sama terlihat "sudah diperbaiki" di satu sisi dan "baru" di sisi lain
  // pada run berikutnya - persis yang membuat CI 8bae4677 merah.
  const normalized = message
    .replace(/\bp\d+\b/g, "pN")
    .replace(/\b\d+\b/g, "N")
    .slice(0, 120);
  return `${literal.file}#${code}#${normalized}`;
}

function readBaseline(path) {
  try {
    return JSON.parse(readFileSync(path, "utf8"));
  } catch {
    return { known: [] };
  }
}

const invokedDirectly = process.argv[1] && process.argv[1].endsWith("prepare-all-guard.mjs");
if (invokedDirectly) {
  process.exit(main());
}
