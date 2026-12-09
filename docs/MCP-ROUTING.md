# Kebijakan Routing MCP — LANCAR

Tujuan: setiap task memakai tool MCP yang **tepat dan sama** di setiap sesi, tanpa agent menebak-nebak.

Konfigurasi:
- Global (semua project): `~/.free-pi/agent/mcp.json` — 38 server hasil impor dari Codex + Claude Code.
- Project ini: `.pi/mcp.json` — menyalakan hanya yang relevan, mematikan sisanya.

Setelah mengubah konfigurasi MCP: jalankan **`/reload`** di sesi (atau restart CLI). Project config dibaca setelah project trust disetujui.

---

## 1. Tabel routing (aturan utama)

| Jenis task | MCP yang dipakai | Jangan pakai |
|---|---|---|
| QA/inspeksi UI web (frontend, merchant-web, admin-dashboard) | `chrome-devtools` — `navigate_page`, `take_screenshot`, `list_console_messages`, `list_network_requests`, `lighthouse_audit` | jangan buka browser manual |
| E2E web berulang (login → checkout) | `automatalabs-playwright-server` | — |
| Debug endpoint publik / cek status HTTP pihak ketiga | `fetch` | jangan `curl` kalau butuh parsing/redirect berlapis |
| Baca/tulis file terstruktur dalam jumlah banyak | `filesystem` (`read_multiple_files`, `directory_tree`, `search_files`) | tool `read`/`ls` tetap dipakai untuk file tunggal (lebih murah) |
| Desain layar baru / design system | `stitch` (`generate_screen_from_text`, `create_design_system`) | — |
| Diagram arsitektur / alur untuk dokumentasi | `mermaid` | — |
| Catatan lintas sesi (keputusan, konteks) | `memory` | jangan simpan secret |
| Repo/PR di Bitbucket (bila mirror dipakai) | `bitbucket` | GitHub tetap lewat `gh` CLI |
| QA aplikasi Android di emulator | **bukan MCP** — pakai `adb` + `uiautomator dump` + Maestro (sudah terbukti) | `android-mcp` nonaktif (timeout) |
| Query database | **bukan MCP** — `docker compose exec -T db psql` | `dbhub` nonaktif |

## 2. Urutan panggil tool (hemat konteks)

1. **Tool bawaan dulu** untuk hal sederhana: `read`, `grep`, `find`, `bash`. Ini paling murah.
2. **MCP** dipakai ketika butuh kapabilitas yang tidak dimiliki tool bawaan (browser, design system, diagram).
3. **Selalu discover dulu** sebelum memanggil: di `codemode`, pakai `await searchTools("<kata kunci>")` atau `await describeNamespace("<server>")` untuk melihat nama tool yang benar.
4. Satu task = satu MCP yang relevan. Jangan menyalakan `rea` (229 tool) atau code-graph kecuali diminta eksplisit.

## 3. Cara menyalakan server yang dimatikan

`.pi/mcp.json` hanya berisi override `enabled`. Untuk menyalakan sementara:

```
/mcp            # di dalam sesi: pilih server → enable / reconnect
```

Atau ubah `.pi/mcp.json` (`"enabled": true`) lalu `/reload`.

## 4. Batasan yang perlu diingat

- Tool MCP **tidak** muncul sebagai tool bawaan; dipanggil lewat `codemode` (`await tools.<nama_tool>({...})`).
- Server yang butuh kredensial (Sentry, Neon, Railway, MongoDB, HuggingFace, n8n, Figma) gagal konek sampai env/token tersedia. Kegagalan itu **bukan** bug LANCAR.
- MCP dirutekan karena **aturan di dokumen ini**, bukan karena model menebak. Kalau muncul task baru yang butuh MCP lain, tambahkan barisnya di tabel §1.
