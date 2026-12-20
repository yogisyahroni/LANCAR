import test from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtempSync, writeFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { findAmbiguousPlaceholders, scanDirectory } from "./sql-placeholder-guard.mjs";

// The guard exists because two production queries were rejected by Postgres
// before executing (42P08): one placeholder used both as an assigned value and
// as the right-hand side of a text comparison. A guard that never fires would
// be worse than none, so these tests pin both directions:
//
//   - the exact queries that broke must be reported;
//   - the fixes, and legitimate queries that merely look similar, must not be.
//
// The two "must be reported" cases are the real queries from
// BUG-MERCHANT-TRANSITION-001 (merchant order transition) and the auth-service
// courier status update, copied verbatim from the broken versions.

const BROKEN_MERCHANT_ORDER = `UPDATE orders
	SET status = $1,
	    merchant_accepted_at = CASE WHEN $1 = 'preparing' THEN COALESCE(merchant_accepted_at, NOW()) ELSE merchant_accepted_at END,
	    food_ready_at = CASE
	        WHEN $1 = 'preparing' THEN NOW() + (COALESCE(prep_time_minutes, 15) * INTERVAL '1 minute')
	        WHEN $1 = 'searching' THEN NOW()
	        ELSE food_ready_at
	    END,
	    updated_at = NOW()
	WHERE id = $4`;

const BROKEN_COURIER_STATUS = `UPDATE courier_profiles
	SET status = $1,
	    onboarding_status = CASE WHEN $1 = 'suspended' THEN 'SUSPENDED' ELSE onboarding_status END,
	    verification_status = CASE WHEN $1 = 'suspended' THEN 'suspended' ELSE verification_status END,
	    updated_at = $2
	WHERE id = $3`;

const FIXED_MERCHANT_ORDER = BROKEN_MERCHANT_ORDER
  .replace("SET status = $1,", "SET status = $1::text,")
  .replace(/\$1 = '/g, "$1::text = '");

const FIXED_COURIER_STATUS = BROKEN_COURIER_STATUS
  .replace("SET status = $1,", "SET status = $1::text,")
  .replace(/\$1 = '/g, "$1::text = '");

// Legitimate shapes that must NOT be reported: comparison only in WHERE (no
// assignment), assignment with a cast, and NULLIF over a parameter that is
// never assigned from the same placeholder.
const WHERE_ONLY_COMPARISON = `SELECT COUNT(*) FROM orders
	WHERE merchant_id = $1 AND ($2 = '' OR status = $2)`;

const ASSIGNED_WITH_CAST = `UPDATE orders SET status = $1::text
	WHERE id = $2 AND ($1::text = 'delivered' OR status <> 'cancelled')`;

const NULLIF_WITHOUT_ASSIGNMENT = `SELECT id FROM webhook_deliveries
	WHERE response_status = NULLIF($1, 0)`;

test("menangkap bug merchant order transition (BUG-MERCHANT-TRANSITION-001)", () => {
  const findings = findAmbiguousPlaceholders(BROKEN_MERCHANT_ORDER);
  assert.equal(findings.length, 1, "query yang dulu gagal harus dilaporkan");
  assert.equal(findings[0].placeholder, 1);
  assert.ok(findings[0].assigned.includes("status"));
});

test("menangkap bug auth-service courier status", () => {
  const findings = findAmbiguousPlaceholders(BROKEN_COURIER_STATUS);
  assert.equal(findings.length, 1);
  assert.equal(findings[0].placeholder, 1);
});

test("tidak melaporkan query yang sudah diperbaiki dengan cast", () => {
  assert.deepEqual(findAmbiguousPlaceholders(FIXED_MERCHANT_ORDER), []);
  assert.deepEqual(findAmbiguousPlaceholders(FIXED_COURIER_STATUS), []);
});

test("tidak melaporkan perbandingan di WHERE tanpa penetapan SET", () => {
  // Versi pertama guard melaporkan query ini - 13 positif palsu lahir dari
  // kesalahan yang sama: `AND status = $2` dibaca sebagai penetapan.
  assert.deepEqual(findAmbiguousPlaceholders(WHERE_ONLY_COMPARISON), []);
});

test("tidak melaporkan penetapan yang sudah di-cast", () => {
  assert.deepEqual(findAmbiguousPlaceholders(ASSIGNED_WITH_CAST), []);
});

test("tidak melaporkan NULLIF atas parameter yang bukan nilai kolom", () => {
  assert.deepEqual(findAmbiguousPlaceholders(NULLIF_WITHOUT_ASSIGNMENT), []);
});

test("literal tanpa SET tidak diperiksa", () => {
  assert.deepEqual(findAmbiguousPlaceholders("SELECT 1"), []);
});

test("seluruh backend bersih dari pola ini", () => {
  const findings = scanDirectory("backend");
  assert.deepEqual(
    findings,
    [],
    `guard menemukan pola berbahaya: ${JSON.stringify(findings, null, 2)}`,
  );
});

test("skrip guard keluar 0 pada repository dan 1 pada kueri rusak", () => {
  // Repo bersih.
  const ok = execFileSync("node", ["scripts/ci/sql-placeholder-guard.mjs", "backend"], {
    encoding: "utf8",
  });
  assert.match(ok, /OK:/);

  // Berkas rusak sementara, dijalankan dari direktori uji.
  const dir = mkdtempSync(join(tmpdir(), "guard-fixture-"));
  try {
    writeFileSync(
      join(dir, "broken.go"),
      "package x\n\nconst q = `" + BROKEN_COURIER_STATUS + "`\n",
      "utf8",
    );
    assert.throws(
      () =>
        execFileSync("node", ["scripts/ci/sql-placeholder-guard.mjs", dir], {
          encoding: "utf8",
          stdio: "pipe",
        }),
      (err) => {
        assert.equal(err.status, 1, "harus keluar 1 saat ada temuan");
        assert.match(String(err.stderr), /DITEMUKAN 1 placeholder/);
        return true;
      },
    );
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});
