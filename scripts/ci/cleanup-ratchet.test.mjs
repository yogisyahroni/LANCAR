import test from "node:test";
import assert from "node:assert/strict";
import { countSwallowed, compareToBaseline, SWALLOW_PATTERN } from "./cleanup-ratchet.mjs";

// Ratchet ini menjaga jumlah pembersihan fixture yang menelan galat agar tidak
// bertambah. Ia TIDAK boleh gagal hanya karena angkanya turun - turun itu
// kemajuan - dan tidak boleh lulus hanya karena polanya tidak terbaca.

test("menghitung pola penelan galat yang sebenarnya dipakai repo", () => {
  const src = [
    "func cleanup() {",
    "\t_, _ = db.Exec(`DELETE FROM a`)",
    "\t_, _ = db.ExecContext(ctx, `DELETE FROM b`)",
    "\tif _, err := db.ExecContext(ctx, `DELETE FROM c`); err != nil {}",
    "\t_, _ = db.Exec(`DELETE FROM d`)",
    "}",
  ].join("\n");
  // Tiga yang menelan galat; yang memeriksa err tidak dihitung.
  assert.equal(countSwallowed([{ file: "x_test.go", src }]).total, 3);
});

test("menghitung Exec pada receiver selain db (mis. tx)", () => {
  const src = "\t_, _ = tx.Exec(`DELETE FROM a`)\n\t_, _ = tx.ExecContext(ctx, `DELETE FROM b`)";
  assert.equal(countSwallowed([{ file: "x_test.go", src }]).total, 2);
});

test("baseline: kenaikan gagal, penurunan lulus", () => {
  const baseline = { total: 10, files: {} };
  assert.equal(compareToBaseline({ total: 10, files: {} }, baseline).ok, true);
  assert.equal(compareToBaseline({ total: 9, files: {} }, baseline).ok, true);

  const grown = compareToBaseline({ total: 11, files: {} }, baseline);
  assert.equal(grown.ok, false);
  assert.match(grown.message, /naik/i);
});

test("baseline: kenaikan pada satu berkas dilaporkan dengan nama berkasnya", () => {
  const baseline = { total: 10, files: { "a_test.go": 6, "b_test.go": 4 } };
  const current = { total: 11, files: { "a_test.go": 7, "b_test.go": 4 } };
  const res = compareToBaseline(current, baseline);
  assert.equal(res.ok, false);
  assert.match(res.message, /a_test\.go/);
});

test("pola tidak cocok dengan pembersihan yang memeriksa galat", () => {
  assert.equal(SWALLOW_PATTERN.test("_, _ = db.Exec(`x`)"), true);
  assert.equal(SWALLOW_PATTERN.test("if _, err := db.Exec(`x`); err != nil { t.Errorf(\"%v\", err) }"), false);
});
