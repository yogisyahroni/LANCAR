// Test untuk golangci-pin-guard.
//
// Dua arah yang wajib terbukti, karena guard yang hanya menangkap satu arah
// mudah dilonggarkan tanpa ketahuan:
//
//   - workflow tanpa pin / pin di jalur modul v1  -> tertangkap;
//   - workflow yang di-pin ke v2 dengan versi sama -> lolos.

import assert from "node:assert/strict";
import { test } from "node:test";

import {
  PINNED_VERSION,
  PINNED_MODULE,
  lintInstalls,
  findViolations,
} from "./golangci-pin-guard.mjs";

test("PINNED_VERSION adalah tag v2 yang eksplisit, bukan 'latest'", () => {
  assert.match(PINNED_VERSION, /^v2\.\d+\.\d+$/);
  assert.equal(PINNED_VERSION.includes("latest"), false);
});

test("jalur modul yang di-pin berada di modul /v2", () => {
  assert.equal(PINNED_MODULE.startsWith("github.com/golangci/golangci-lint/v2"), true);
});

test("instalasi @latest tanpa versi dilaporkan", () => {
  const yaml = [
    "      - name: Run golangci-lint",
    "        run: |",
    "          go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest",
    "          golangci-lint run ./... --timeout=5m",
  ].join("\n");
  const installs = lintInstalls(yaml);
  assert.equal(installs.length, 1);
  assert.equal(installs[0].version, "latest");
  assert.equal(installs[0].module, "github.com/golangci/golangci-lint/cmd/golangci-lint");

  const violations = findViolations(yaml, "staging.yml");
  assert.equal(violations.length, 1);
  assert.match(violations[0], /staging\.yml/);
  assert.match(violations[0], /latest/);
});

test("pin di jalur modul v1 dilaporkan walau versinya tag eksplisit", () => {
  const yaml =
    "          go install github.com/golangci/golangci-lint/cmd/golangci-lint@v1.64.8";
  const violations = findViolations(yaml, "production.yml");
  assert.equal(violations.length, 1);
  assert.match(violations[0], /production\.yml/);
  assert.match(violations[0], /v1|modul/i);
});

test("pin v2 dengan versi yang sama seperti lokal lolos", () => {
  const yaml = `          go install ${PINNED_MODULE}@${PINNED_VERSION}`;
  assert.deepEqual(findViolations(yaml, "staging.yml"), []);
});

test("pin v2 dengan versi berbeda dari lokal dilaporkan", () => {
  const yaml = "          go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.1.0";
  const violations = findViolations(yaml, "staging.yml");
  assert.equal(violations.length, 1);
  assert.match(violations[0], /v2\.1\.0/);
  assert.match(violations[0], new RegExp(PINNED_VERSION.replace(/\./g, "\\.")));
});

test("teks tanpa instalasi golangci-lint tidak menghasilkan temuan", () => {
  assert.deepEqual(findViolations("run: go test ./...", "staging.yml"), []);
});

test("root workflow yang sah tidak dilaporkan", async () => {
  const { readFileSync } = await import("node:fs");
  const { fileURLToPath } = await import("node:url");
  const { dirname, join } = await import("node:path");
  const here = dirname(fileURLToPath(import.meta.url));
  const root = join(here, "..", "..");

  for (const name of ["staging.yml", "production.yml"]) {
    const text = readFileSync(join(root, ".github", "workflows", name), "utf8");
    assert.deepEqual(findViolations(text, name), [], `${name} masih memakai pin yang salah`);
  }
});
