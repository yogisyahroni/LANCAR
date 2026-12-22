import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

import {
  REQUIRED_DSNS,
  auditWorkflow,
  helperPolicyProblems,
  readWorkflow,
} from "./dsn-second-run-guard.mjs";

// Guard ini harus dibuktikan dua arah, sama seperti guard PREPARE dan ratchet:
//
//   - workflow yang kehilangan DSN / assertion -> TERTANGKAP;
//   - workflow yang sah                        -> LOLOS.
//
// Tanpa arah pertama, guard hanya menghias; tanpa arah kedua, ia akan merah
// pada keadaan yang benar dan cepat atau lambat dilonggarkan orang.

const realWorkflow = readWorkflow();

test("workflow nyata lolos: kedua step membawa DSN dan assertion", () => {
  const result = auditWorkflow(realWorkflow);
  assert.deepEqual(result.problems, [], `masalah: ${result.problems.join("; ")}`);
  assert.equal(result.ok, true);
});

test("workflow nyata benar-benar memuat dua step yang diperiksa", () => {
  // Menjaga agar nama step di guard ikut berubah bila step-nya diganti nama;
  // kalau tidak, guard akan lolos karena "step tidak ditemukan" dianggap wajar.
  const result = auditWorkflow(realWorkflow);
  const names = result.steps.map((step) => step.name);
  assert.ok(
    names.some((name) => name.includes("Measure Go statement coverage")),
    "step pengukuran coverage tidak ditemukan",
  );
  assert.ok(
    names.some((name) => name.includes("second run")),
    "step run kedua tidak ditemukan",
  );
});

test("DSN yang dihapus dari step run kedua tertangkap", () => {
  let broken = realWorkflow;
  for (const variable of REQUIRED_DSNS) {
    // Hapus hanya baris ke-2 dan seterusnya agar step pertama tetap utuh.
    const occurrences = [...broken.matchAll(new RegExp(`^\\s*${variable}\\s*:.*$`, "gm"))];
    const last = occurrences.at(-1);
    assert.ok(last, `${variable} harus muncul minimal dua kali di workflow`);
    broken =
      broken.slice(0, last.index) +
      `          # ${variable} sengaja dihapus oleh test` +
      broken.slice(last.index + last[0].length);
  }

  const result = auditWorkflow(broken);
  assert.equal(result.ok, false, "guard harus gagal bila DSN run kedua hilang");
  for (const variable of REQUIRED_DSNS) {
    assert.ok(
      result.problems.some((problem) => problem.includes(variable) && problem.includes("run kedua")),
      `harus melaporkan ${variable} hilang pada run kedua`,
    );
  }
});

test("assertion yang dihapus tertangkap meski DSN masih ada", () => {
  // Kasus ini penting: env bisa benar hari ini sementara pemeriksaannya hilang,
  // dan justru itu yang membuat BUG-CI-SECOND-RUN-DSN-001 dulu tak terlihat.
  const broken = realWorkflow.replace(
    /^\s*:\s*"\$\{TEMBUS_TEST_DATABASE_URL:\?[^}]*\}"\s*$/m,
    "          # assertion sengaja dihapus oleh test",
  );
  assert.notEqual(broken, realWorkflow, "pola assertion harus ditemukan untuk test ini");

  const result = auditWorkflow(broken);
  assert.equal(result.ok, false);
  assert.ok(
    result.problems.some(
      (problem) => problem.includes("TEMBUS_TEST_DATABASE_URL") && problem.includes("assertion"),
    ),
    `masalah aktual: ${result.problems.join("; ")}`,
  );
});

test("workflow tanpa step run kedua sama sekali tertangkap", () => {
  const broken = realWorkflow.replace(
    /Integration suites, second run on the same database/g,
    "Integration suites (nama step dihapus test)",
  );
  const result = auditWorkflow(broken);
  assert.equal(result.ok, false);
  assert.ok(
    result.problems.some((problem) => problem.includes("tidak ditemukan")),
    `masalah aktual: ${result.problems.join("; ")}`,
  );
});

test("helper test yang mematikan suite lokal ditolak", () => {
  const tanpaSkip = `
func requireDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEMBUS_TEST_DATABASE_URL")
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("database DSN is required in CI")
		}
		return ""
	}
	return dsn
}`;
  const problems = helperPolicyProblems("helper_buruk_test.go", tanpaSkip);
  assert.ok(problems.length > 0, "harus menolak helper tanpa jalur t.Skip");
});

test("helper test tanpa gerbang CI sama sekali ditolak", () => {
  const tanpaGerbang = `
func requireDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEMBUS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatalf("DSN wajib")
	}
	return dsn
}`;
  const problems = helperPolicyProblems("helper_buruk2_test.go", tanpaGerbang);
  assert.ok(
    problems.some((problem) => problem.includes("tanpa gerbang CI")),
    `masalah aktual: ${problems.join("; ")}`,
  );
});

test("helper test yang sudah benar diterima", () => {
  // Bentuk nyata dari backend/auth-service/.../postgres_courier_status_test.go.
  const benar = `
func openCourierStatusDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEMBUS_TEST_DATABASE_URL")
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("database DSN is required in CI for the courier status regression test")
		}
		t.Skip("skip: butuh TEMBUS_TEST_DATABASE_URL")
	}
	return nil
}`;
  assert.deepEqual(helperPolicyProblems("helper_benar_test.go", benar), []);
});

test("helper yang tidak memakai DSN diabaikan", () => {
  const polos = `
func TestSomething(t *testing.T) {
	if got := 1 + 1; got != 2 {
		t.Fatalf("matematika rusak")
	}
}`;
  assert.deepEqual(helperPolicyProblems("biasa_test.go", polos), []);
});
