import test from "node:test";
import assert from "node:assert/strict";
import {
  artifactReason,
  classify,
  collectSqlLiterals,
  dynamicReason,
  isMultiStatement,
  looksLikeSql,
  rewriteNamedParams,
} from "./prepare-all-guard.mjs";

// Gate ini mem-PREPARE setiap literal SQL statis ke Postgres. Karena itu ia
// harus dibuktikan dalam dua arah, persis seperti guard placeholder:
//
//   - SQL yang rusak harus TERTANGKAP, bukan lolos;
//   - SQL yang sah, dan string yang BUKAN SQL, harus LEWAT.
//
// Setiap kegagalan gate versi pertama berasal dari satu kelas artefak yang
// sekarang diuji di bawah: pesan galat ber-verb Go yang diawali kata kunci SQL
// (159 temuan palsu), parameter bernama sqlx (35), matcher sqlmock (52), dan
// fragmen konkatenasi (105).

const lit = (sql, extra = {}) => ({ file: "x.go", line: 1, sql, ...extra });

test("menerima SQL sah dari berbagai bentuk", () => {
  const valid = [
    "SELECT id FROM orders WHERE id = $1",
    "UPDATE orders SET status = $1 WHERE id = $2",
    "INSERT INTO users (id) VALUES ($1)",
    "DELETE FROM sessions WHERE id = $1",
    "WITH t AS (SELECT 1 AS n) SELECT n FROM t",
    "SELECT now()",
  ];
  for (const sql of valid) {
    assert.ok(looksLikeSql(sql), `harus dikenali sebagai SQL: ${sql}`);
    assert.equal(classify(lit(sql)).kind, "prepare", sql);
  }
});

test("menolak pesan galat Go yang diawali kata kunci SQL", () => {
  // Ke-159 temuan palsu gate versi pertama berasal dari sini.
  const notSql = [
    "insert POS order delivery: %w",
    "commit POS order delivery: %w",
    "delete variants lama: %w",
    "update developer rate limit: %w",
    "select nothing here: %s",
  ];
  for (const sql of notSql) {
    assert.equal(looksLikeSql(sql), false, `bukan SQL: ${sql}`);
  }
});

test("menolak UPDATE tanpa SET, INSERT tanpa INTO, DELETE tanpa FROM", () => {
  assert.equal(looksLikeSql("UPDATE something else entirely"), false);
  assert.equal(looksLikeSql("INSERT the values here"), false);
  assert.equal(looksLikeSql("DELETE this row"), false);
});

test("mengecualikan konkatenasi berdasarkan POSISI literal, bukan isinya", () => {
  // Query sah yang kebetulan berakhir dengan $1 TIDAK boleh dikecualikan:
  // versi pertama menebaknya dari isi dan diam-diam melewatkan 42P08.
  const plain = lit("SELECT id FROM orders WHERE id = $1");
  assert.equal(dynamicReason(plain.sql, plain), null);

  const concatenated = lit("SELECT id FROM orders WHERE id = $1", { concatenated: true });
  assert.match(dynamicReason(concatenated.sql, concatenated), /konkatenasi/);
});

test("menerjemahkan parameter bernama sqlx menjadi $n, bukan dikecualikan", () => {
  // Sebelumnya literal sqlx DILEWATI gate hanya karena berisi `:name`, sehingga
  // UpdatePreferences dan sejenisnya tidak pernah diperiksa sama sekali. Driver
  // sqlx sendiri menulis ulang `:name` menjadi `$N` sebelum pernyataan mencapai
  // Postgres, jadi gate harus menirunya - bukan menyerah.
  const out = rewriteNamedParams(
    "INSERT INTO t (user_id, email_enabled) VALUES (:user_id, :email_enabled)",
  );
  assert.equal(out, "INSERT INTO t (user_id, email_enabled) VALUES ($1, $2)");
  assert.equal(artifactReason(out), null, "SQL hasil terjemahan harus siap di-PREPARE");
});

test("terjemahan sqlx: nama berulang memakai nomor yang sama", () => {
  // sqlx mengikat satu parameter per NAMA, bukan per kemunculan. Kalau gate
  // memberi nomor baru untuk setiap kemunculan, PREPARE menuntut parameter yang
  // tidak pernah dikirim runtime dan hasilnya berbeda dari produksi.
  const out = rewriteNamedParams(
    "UPDATE t SET a = :v, updated_at = NOW() WHERE b = :v AND c = :w",
  );
  assert.equal(out, "UPDATE t SET a = $1, updated_at = NOW() WHERE b = $1 AND c = $2");
});

test("terjemahan sqlx tidak merusak cast, string, dan komentar", () => {
  // `::` adalah cast Postgres; tanpa penjagaan ini `id::text` menjadi `id:$1text`.
  assert.equal(
    rewriteNamedParams("SELECT id::text FROM orders WHERE id = :id"),
    "SELECT id::text FROM orders WHERE id = $1",
  );
  // Titik dua di dalam string bukan parameter.
  assert.equal(
    rewriteNamedParams("SELECT ':bukan' AS label FROM t WHERE id = :id"),
    "SELECT ':bukan' AS label FROM t WHERE id = $1",
  );
  // Titik dua di dalam komentar bukan parameter.
  assert.equal(
    rewriteNamedParams("SELECT id FROM t -- catatan: bukan param\nWHERE id = :id"),
    "SELECT id FROM t -- catatan: bukan param\nWHERE id = $1",
  );
});

test("mengecualikan fragmen literal", () => {
  assert.match(artifactReason("SELECT item.id, item.merchant_id,"), /berakhir dengan koma/);
  assert.match(artifactReason("SELECT item.id, item.merchant_id"), /daftar kolom terpotong/);
  // Query sah tanpa FROM tidak boleh dianggap fragmen.
  assert.equal(artifactReason("SELECT now()"), null);
  assert.equal(artifactReason("SELECT 1"), null);
  // Cast Postgres bukan parameter bernama.
  assert.equal(artifactReason("SELECT id::text FROM orders WHERE id = $1"), null);
});

test("mengecualikan matcher sqlmock dan literal multi-statement", () => {
  const mock = lit("INSERT INTO ledger_entries (id) VALUES ($1);", { sqlmockMatcher: true });
  assert.match(classify(mock).reason, /sqlmock/);

  assert.equal(isMultiStatement("SELECT 1; SELECT 2"), true);
  assert.equal(classify(lit("SELECT 1; SELECT 2")).kind, "excluded");
});

test("mengecualikan DDL yang tidak dapat di-PREPARE", () => {
  assert.equal(classify(lit("CREATE TABLE t (id int)")).kind, "excluded");
  assert.equal(classify(lit("ALTER TABLE t ADD COLUMN c int")).kind, "excluded");
});

test("ekstraktor menemukan literal di seluruh backend dan tidak nol", () => {
  // Gate kosong harus gagal, jadi test ini memastikan ekstraktor memang melihat
  // kode - bukan lulus dengan tenang pada daftar kosong.
  const found = collectSqlLiterals("backend");
  assert.ok(found.length > 500, `ekstraktor terlalu sedikit menemukan: ${found.length}`);
  assert.ok(
    found.some((l) => l.sql.includes("SELECT") && l.sql.includes("FROM")),
    "harus ada SELECT ... FROM yang nyata",
  );
  // Setiap entri harus punya lokasi.
  for (const l of found.slice(0, 50)) {
    assert.ok(l.file && l.line > 0, "setiap literal butuh berkas dan baris");
  }
});

test("setiap pengecualian punya alasan yang terbaca", () => {
  const found = collectSqlLiterals("backend");
  for (const l of found) {
    const verdict = classify(l);
    if (verdict.kind === "excluded") {
      assert.ok(
        typeof verdict.reason === "string" && verdict.reason.length > 8,
        `alasan terlalu pendek untuk ${l.file}:${l.line}`,
      );
    }
  }
});
