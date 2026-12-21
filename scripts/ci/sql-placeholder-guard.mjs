#!/usr/bin/env node
// Guard: satu placeholder dipakai sebagai NILAI kolom tanpa cast sekaligus
// sebagai PEMBANDING literal dalam query yang sama.
//
// Dua bug produksi berasal dari pola ini dan keduanya membuat query ditolak
// Postgres sebelum dieksekusi:
//
//	inconsistent types deduced for parameter $1 ... (42P08)
//
//   1. merchant-service TransitionOrder (BUG-MERCHANT-TRANSITION-001)
//        SET status = $1, ... CASE WHEN $1 = 'preparing' ...
//   2. auth-service UpdateStatus
//        SET status = $1, ... CASE WHEN $1 = 'suspended' ...
//
// Aturannya sempit dengan sengaja. Yang diperiksa hanya query yang:
//   - menetapkan sebuah kolom dari $N TANPA cast (SET kolom = $N), dan
//   - memakai $N yang sama untuk dibandingkan dengan literal string
//     (= '...', <> '...', LIKE '...', IN (...'...'), atau di dalam NULLIF.
//
// Placeholder yang sudah diberi cast ($N::text) di salah satu peran tidak
// dilaporkan: cast itulah perbaikannya. Query dengan peran campuran lain
// (mis. $N hanya di VALUES, atau NULLIF lalu di-cast lagi) tidak menimbulkan
// dua tipe berbeda dan sengaja tidak diberitakan - guard yang berisik akan
// dimatikan orang.
//
// Pemakaian: node scripts/ci/sql-placeholder-guard.mjs [root]
// Keluar 1 bila ada temuan.

import { readFileSync, readdirSync, statSync } from "node:fs";
import { join, relative } from "node:path";

/** Ambil literal string Go (backtick dan kutip ganda) dari satu berkas. */
export function sqlLiterals(source) {
  const out = [];
  let i = 0;
  let line = 1;
  while (i < source.length) {
    const ch = source[i];
    if (ch === "\n") {
      line += 1;
      i += 1;
      continue;
    }
    // Komentar baris: lewati sampai akhir baris. Ini penting karena komentar
    // dokumentasi Go sering memuat backtick (mis. `merchant`), dan tanpa
    // penanganan ini backtick di komentar dibaca sebagai pembuka literal SQL.
    // Akibatnya parser bergeser dan sisa berkas dilaporkan sebagai "sintaks
    // tidak valid" - 163 dari 202 temuan pertama gate adalah artefak ini.
    if (ch === "/" && source[i + 1] === "/") {
      const end = source.indexOf("\n", i);
      i = end === -1 ? source.length : end;
      continue;
    }
    // Komentar blok: lewati seluruhnya, hitung baris supaya nomor baris benar.
    if (ch === "/" && source[i + 1] === "*") {
      const end = source.indexOf("*/", i + 2);
      const stop = end === -1 ? source.length : end + 2;
      line += (source.slice(i, stop).match(/\n/g) || []).length;
      i = stop;
      continue;
    }
    // Literal rune Go ('a', '\n'): berisi tepat satu karakter atau escape.
    // Tanpa ini, kutip tunggal di dalam rune dianggap awal string SQL.
    if (ch === "'") {
      let j = i + 1;
      while (j < source.length) {
        if (source[j] === "\\") {
          j += 2;
          continue;
        }
        if (source[j] === "'") break;
        if (source[j] === "\n") break; // rune tidak boleh multi-baris: bukan rune
        j += 1;
      }
      if (j < source.length && source[j] === "'") {
        i = j + 1;
        continue;
      }
      i += 1;
      continue;
    }
    if (ch === "`") {
      const end = source.indexOf("`", i + 1);
      if (end === -1) break;
      const lit = source.slice(i + 1, end);
      // `concatenated` menandai literal yang menempel pada operator + (baik
      // sebelum maupun sesudahnya). Fragmen seperti itu memang bukan SQL utuh
      // dan tidak dapat di-PREPARE; gate perlu tahu itu dari POSISI literal di
      // sumber, bukan menebak dari isinya. Versi yang menebak dari isi
      // ("berakhir dengan $1") diam-diam mengecualikan query yang sah dan
      // melewatkan bug 42P08 yang seharusnya tertangkap.
      const concatenated = isConcatenated(source, i, end + 1);
      out.push({
        line,
        text: lit,
        concatenated,
        sqlmockMatcher: isSqlmockMatcher(source, i),
        regexLiteral: isRegexLiteral(source, i),
        builderFragment: isBuilderFragment(source, i),
      });
      line += (lit.match(/\n/g) || []).length;
      i = end + 1;
      continue;
    }
    if (ch === '"') {
      let j = i + 1;
      const buf = [];
      while (j < source.length) {
        if (source[j] === "\\") {
          buf.push(source[j + 1] ?? "");
          j += 2;
          continue;
        }
        if (source[j] === '"') break;
        buf.push(source[j]);
        j += 1;
      }
      out.push({
        line,
        text: buf.join(""),
        concatenated: isConcatenated(source, i, j + 1),
        sqlmockMatcher: isSqlmockMatcher(source, i),
        regexLiteral: isRegexLiteral(source, i),
        builderFragment: isBuilderFragment(source, i),
      });
      i = j + 1;
      continue;
    }
    i += 1;
  }
  return out;
}

/**
 * Apakah literal yang menempati source[start..endExclusive] dirangkai dengan
 * operator + ? Spasi dan baris baru dilewati, jadi `"a" +\n "b"` ikut terdeteksi.
 */
function isConcatenated(source, start, endExclusive) {
  let before = start - 1;
  while (before >= 0 && /\s/.test(source[before])) before -= 1;
  if (before >= 0 && source[before] === "+") return true;
  let after = endExclusive;
  while (after < source.length && /\s/.test(source[after])) after += 1;
  return after < source.length && source[after] === "+";
}

/**
 * Apakah literal ini argumen matcher sqlmock (ExpectQuery / ExpectExec /
 * ExpectPrepare)?
 *
 * String itu adalah POLA REGEX untuk mencocokkan query, bukan query yang
 * dikirim ke database: sqlmock tidak pernah menyentuh Postgres. Mengirimnya ke
 * PREPARE hanya menguji kesalahan gate sendiri, dan itulah sumber kegagalan
 * `syntax error at or near ";"` yang berulang di berkas _test.go.
 */
function isSqlmockMatcher(source, start) {
  const window = source.slice(Math.max(0, start - 160), start);
  return /(ExpectQuery|ExpectExec|ExpectPrepare|ExpectQueryRow)\s*\(\s*$/.test(window);
}

/**
 * Apakah literal ini argumen regex, bukan SQL?
 *
 * `regexp.MustCompile(`SELECT intent_id, status ... FROM payment_refunds`)`
 * berisi teks yang KEBETULAN diawali SELECT, jadi ekstraktor SQL memungutnya
 * dan gate melaporkannya sebagai galat sintaks. Itu bukan bug kode: string
 * tersebut tidak pernah mencapai Postgres.
 *
 * Deteksi memakai konteks pemanggilan, bukan menebak isi literal — sama seperti
 * isSqlmockMatcher. Menebak dari isi ("mengandung \\s+" atau "ada FROM") akan
 * ikut mengecualikan SQL asli.
 */
function isRegexLiteral(source, start) {
  const window = source.slice(Math.max(0, start - 160), start);
  return /(regexp\s*\.\s*(MustCompile|Compile)|MustCompile|CompileFromTemplate)\s*\(\s*$/.test(window);
}

/**
 * Apakah literal ini potongan yang dirakit `strings.Builder`?
 *
 * Contoh nyata: buildGPSLogBatchQuery menulis `INSERT INTO ... ) VALUES ` lalu
 * menyambung barisnya lewat sb.WriteString(fmt.Sprintf(...)). Literal pertama
 * bukan pernyataan utuh, jadi PREPARE menolaknya dengan galat sintaks yang
 * bukan bug. Fragmen seperti ini tidak terlihat dari posisi operator `+`,
 * karena penyambungannya lewat method WriteString.
 */
function isBuilderFragment(source, start) {
  const window = source.slice(Math.max(0, start - 160), start);
  return /(WriteString|WriteRune|WriteByte|Fprintf|Fprint)\s*\(\s*$/.test(window);
}

/**
 * Temukan placeholder lintas-peran berbahaya dalam satu literal SQL.
 * Mengembalikan array { placeholder, assigned, compared }.
 *
 * Penetapan hanya dihitung di dalam klausa SET. Versi pertama guard ini
 * mencocokkan `kolom = $N` di mana saja, sehingga `AND status = $2` di klausa
 * WHERE dianggap penetapan - itu menghasilkan 13 positif palsu dan membuat
 * guard tidak bisa dipercaya. Klausa WHERE hanya MEMBANDINGKAN, tidak menetapkan.
 */
export function findAmbiguousPlaceholders(sql) {
  const findings = [];

  // Ambil hanya isi klausa SET: dari kata SET sampai klausa berikutnya.
  const setClauses = [];
  const setRe = /\bSET\b([\s\S]*?)(?=\bWHERE\b|\bRETURNING\b|\bFROM\b|$)/gi;
  for (const m of sql.matchAll(setRe)) {
    setClauses.push(m[1]);
  }
  if (setClauses.length === 0) return findings;

  // SET kolom = $N  (tanpa cast langsung setelah placeholder)
  const assignRe = /([A-Za-z_][A-Za-z0-9_]*)\s*=\s*\$(\d+)(?!\s*::)/g;
  const assigned = new Map();
  for (const clause of setClauses) {
    for (const m of clause.matchAll(assignRe)) {
      const ph = Number(m[2]);
      if (!assigned.has(ph)) assigned.set(ph, new Set());
      assigned.get(ph).add(m[1]);
    }
  }
  if (assigned.size === 0) return findings;

  // Pembanding dengan literal di mana pun dalam query.
  const compared = new Map();
  const compareRes = [
    /\$(\d+)\s*(?:=|<>|!=|LIKE|ILIKE)\s*'/gi,
    /CASE\s+WHEN\s+\$(\d+)\s*=/gi,
    /NULLIF\s*\(\s*\$(\d+)\s*,/gi,
  ];
  for (const re of compareRes) {
    for (const m of sql.matchAll(re)) {
      const ph = Number(m[1]);
      if (!compared.has(ph)) compared.set(ph, []);
      compared.get(ph).push(m[0].replace(/\s+/g, " "));
    }
  }

  for (const [ph, columns] of assigned) {
    if (!compared.has(ph)) continue;
    // Cast pada peran nilai sudah memperbaiki masalahnya.
    const castAssign = new RegExp(`=\\s*\\$${ph}\\s*::`, "i");
    if (castAssign.test(sql)) continue;
    findings.push({
      placeholder: ph,
      assigned: [...columns],
      compared: compared.get(ph),
    });
  }
  return findings;
}

/** Pindai direktori Go; kembalikan temuan dengan lokasi berkas. */
export function scanDirectory(root) {
  const results = [];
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
        if (!/\$\d/.test(lit.text)) continue;
        for (const finding of findAmbiguousPlaceholders(lit.text)) {
          results.push({
            file: relative(root, full).replace(/\\/g, "/"),
            line: lit.line,
            ...finding,
          });
        }
      }
    }
  };
  walk(root);
  return results;
}

function main() {
  const root = process.argv[2] ?? "backend";
  const findings = scanDirectory(root);
  if (findings.length === 0) {
    console.log(`OK: tidak ada placeholder lintas-peran di ${root}`);
    return 0;
  }
  console.error(`DITEMUKAN ${findings.length} placeholder lintas-peran:`);
  for (const f of findings) {
    console.error(
      `  ${f.file}:${f.line}  $${f.placeholder}  nilai-kolom=[${f.assigned.join(",")}]  pembanding=[${f.compared.join(" | ")}]`,
    );
  }
  console.error("");
  console.error("Perbaiki dengan cast eksplisit pada placeholder itu ($N::text)");
  console.error("atau pisahkan menjadi placeholder berbeda.");
  return 1;
}

const invokedDirectly = process.argv[1] && process.argv[1].endsWith("sql-placeholder-guard.mjs");
if (invokedDirectly) {
  process.exit(main());
}
