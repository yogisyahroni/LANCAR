// Guard untuk BUG-CI-LINT-VERSION-SKEW-001.
//
// Gejala aslinya bukan job merah, melainkan job yang hijau tanpa memeriksa:
// kedua workflow menginstal
//
//   go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
//
// Jalur modul itu adalah **v1**, dan `@latest` di sana hanya pernah menjadi
// v1.64.8 — sementara pengembang memakai v2.16.0 dari jalur `/v2`. Binari v1
// dan v2 memakai set linter bawaan dan aturan yang berbeda, jadi "hijau di CI"
// tidak berarti "bersih di lokal". Itu terbukti pada laporan
// BUG-DEFER-ROWS-AGREEMENT-001: tiga temuan `defer rows.Close()` tidak pernah
// muncul di CI.
//
// `@latest` juga berarti CI dapat berubah perilaku tanpa satu pun commit —
// kegagalan yang tidak bisa di-bisect.
//
// Guard ini membaca teks workflow sebagai data (repo belum punya YAML parser)
// dan memeriksa setiap instalasi golangci-lint. Dua arah harus terbukti:
//
//   - `@latest`            -> tertangkap;
//   - jalur modul v1       -> tertangkap walau versinya tag eksplisit;
//   - versi v2 yang beda   -> tertangkap (lokal dan CI harus sama);
//   - pin yang sah         -> lolos.

import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

// Naikkan HANYA bersamaan dengan kenaikan versi di mesin pengembang, supaya
// yang diuji lokal dan yang dijaga CI tetap satu binari.
export const PINNED_VERSION = "v2.16.0";
export const PINNED_MODULE = "github.com/golangci/golangci-lint/v2/cmd/golangci-lint";
export const LEGACY_MODULE = "github.com/golangci/golangci-lint/cmd/golangci-lint";

const INSTALL_PATTERN =
  /go\s+install\s+(github\.com\/golangci\/golangci-lint(?:\/v2)?\/cmd\/golangci-lint)@(\S+)/g;

// lintInstalls mengembalikan setiap instalasi golangci-lint di teks: modul apa
// yang dipakai dan versi apa yang diminta (termasuk literal `latest`).
export function lintInstalls(text) {
  const installs = [];
  for (const match of String(text).matchAll(INSTALL_PATTERN)) {
    installs.push({ module: match[1], version: match[2] });
  }
  return installs;
}

// findViolations mengembalikan satu pesan per instalasi yang tidak sesuai pin.
// Nama berkas ikut dibawa supaya pesannya bisa langsung ditindak.
export function findViolations(text, label) {
  const violations = [];
  for (const install of lintInstalls(text)) {
    if (install.version === "latest" || !/^v\d/.test(install.version)) {
      violations.push(
        `${label}: golangci-lint diinstal dengan "${install.version}" — versi harus di-pin ke ${PINNED_VERSION}`,
      );
      continue;
    }
    if (install.module === LEGACY_MODULE) {
      violations.push(
        `${label}: golangci-lint diinstal dari modul v1 (${install.module}) — pakai ${PINNED_MODULE}`,
      );
      continue;
    }
    if (install.version !== PINNED_VERSION) {
      violations.push(
        `${label}: golangci-lint di-pin ke ${install.version}, sedangkan lokal ${PINNED_VERSION}`,
      );
    }
  }
  return violations;
}

export function checkWorkflows(workflows) {
  return workflows.flatMap(({ label, text }) => findViolations(text, label));
}

function main() {
  const here = dirname(fileURLToPath(import.meta.url));
  const root = join(here, "..", "..");
  const names = ["staging.yml", "production.yml"];
  const workflows = names.map((name) => ({
    label: `.github/workflows/${name}`,
    text: readFileSync(join(root, ".github", "workflows", name), "utf8"),
  }));

  const violations = checkWorkflows(workflows);
  if (violations.length > 0) {
    for (const violation of violations) console.error(`  ❌ ${violation}`);
    console.error(`\n❌ golangci-lint tidak di-pin ke ${PINNED_VERSION} di semua workflow`);
    process.exit(1);
  }
  console.log(`✅ golangci-lint di-pin ke ${PINNED_VERSION} di ${names.length} workflow`);
}

if (process.argv[1] && import.meta.url === `file://${process.argv[1].replace(/\\/g, "/")}`) {
  main();
}
