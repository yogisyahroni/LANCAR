# TEMBUS WCAG 2.1 AA Conformance Report (2026)

Task: `PARITY-2026-011 - Accessibility conformance closure [P0]`
Date: 2026-12-01
Target level: WCAG 2.1 AA (web) plus TalkBack and keyboard operation on Android.

Companion evidence document: `docs/task-evidence/PARITY-2026-011.md`.
Raw artifacts: `artifacts/a11y-2026/`.

---

## 1. Scope and method

Three independent measurement lanes were used, because none of them alone proves AA:

| Lane | What it proves | Method | Artifact |
| --- | --- | --- | --- |
| Automated web rules | structural and semantic violations | axe-core injected through Playwright, tags `wcag2a`, `wcag2aa`, `wcag21aa`, `wcag22aa` | `artifacts/a11y-2026/web-axe-full-run.txt` |
| Contrast | numeric contrast ratios per token pair, web and Android, light and dark | token sources parsed from real files, pairwise ratio computed | `artifacts/a11y-2026/contrast-audit-final.txt` |
| Android device | TalkBack announcements, keyboard traversal, 44dp touch sizing, merged semantics | emulator `emulator-5554` (1440x3120 @ 560dpi), `uiautomator dump`, logcat, screenshots | `artifacts/a11y-2026/tb-*.xml`, `kb*.xml`, `dump-audit-summary.txt`, `talkback-*.txt` |

Static Android audits supplement the device run:

- `scripts/a11y_android_icon_audit.py` finds icon-only controls with no accessible name. Result: `0 unlabelled icon-only control(s)`.
- `scripts/a11y_android_tappable_icon_audit.py` finds tappable blocks whose only child is an unlabelled icon. Result: `0 tappable block(s) with unlabelled icon only`.
- `scripts/android_a11y_dump_audit.py` audits live dumps. It aggregates descendant text per clickable node, because TalkBack merges child text into the container announcement.

Surfaces audited:

- Web public routes (4): `/login`, `/daftar`, `/cek-resi`, `/track/invalid`.
- Web authenticated routes (11): `/dashboard`, `/orders`, `/orders/new`, `/orders/new/ondemand`, `/orders/new/aggregator`, `/resi`, `/payment-links`, `/profil`, `/alamat`, `/disputes`, `/notifikasi`.
- Web full customer route inventory (30), including `/`, `/forgot-pin`, `/otp-verify`, `/google-callback`, `/apple-callback`, `/pay/fixture-payment`, `/location-requests/fixture-token`, `/orders/bulk`, `/orders/fixture-order`, `/resi/fixture-resi`, `/voucher`, `/products`, `/laporan`, `/analytics`, `/feature-flags`.
- Android critical flows: daftar, login, home, order creation, tracking, order detail, payment, booking, order history, account, dark mode.
- Merchant web public routes (5): `/`, `/daftar`, `/masuk`, `/status`, `/sukses`. The merchant app is a separate Vite SPA with its own bundle and its own Content Security Policy, so it was measured with the same axe version through a standalone runner rather than the customer Playwright project.

Authenticated merchant routes were not audited; the reason and the exact residual finding are in section 9.2.

---

## 2. Automated web audit (axe-core)

Command:

    cd frontend
    npx playwright test --grep "@a11y"

Result:

    152 passed (5.9m)

Breakdown, from the same artifact (`OK 152, FAIL 0`):

| Spec file | Tests | Coverage |
| --- | --- | --- |
| `e2e/accessibility.spec.ts` | 134 | public surfaces (4), authenticated route matrix (44), full route inventory (60), theme matrix (16), touch targets (4), mobile shell semantics (2), focus (2), login branding (2) |
| `e2e/theme.spec.ts` | 9 | icon semantics, order tables, notification switches, status contracts in both themes |
| `e2e/keyboard.spec.ts` | 9 | keyboard reachability, focus containment, Escape dismissal |

Every test asserts `expect(results.violations).toEqual([])`. Failures embed the full violation payload in the message, so a regression reports the offending rule and node rather than a bare count.

Per-page reporting exists in the test titles: each generated test is named after its route and theme, for example `has no automated accessibility violations: /login @a11y` and `has no light/dark violations: /daftar @a11y`. This satisfies the requirement to report results per page rather than as a single aggregate.

The route inventory includes negative and edge surfaces on purpose: an invalid tracking id (`/track/invalid`), an invalid payment fixture, an expired location-request token. Those are the states where error markup usually loses its labels.

### 2.1 Merchant web

`merchant-web` is a separate Vite SPA served at port 3086 with its own CSP (`script-src 'self'`), so axe cannot be injected by the customer Playwright project. It was measured with a standalone `playwright` + `axe-core` runner against the five public routes in a 390x844 viewport, with the same tag set. Raw output: `artifacts/a11y-2026/merchant-web-axe.txt`.

First run found one real violation:

    /daftar
      violations: 1
      - [serious] scrollable-region-focusable: Scrollable region must have keyboard access (nodes=1)
          target: ol

That is the horizontal registration stepper at `merchant-web/src/pages/Register.tsx:367`. It overflows on a narrow viewport and had no focusable content, so a keyboard user could not scroll it to read the later steps.

Fix: the `<ol>` became a focusable scroll region with an accessible name (`tabIndex={0}`, `aria-label="Langkah pendaftaran"`), and the global focus rule in `merchant-web/src/index.css` gained `[tabindex]:focus-visible` so the region shows the same 3px accent outline as links and buttons.

Re-run:

    TOTAL_VIOLATIONS=0

All five routes now report zero violations.


---

## 3. Contrast measurements

Tool: `scripts/a11y_contrast_audit.py`. It reads the real token definitions (web `frontend/src/app/globals.css` `:root` and `.dark` blocks, Android `Color.kt` constants), evaluates an explicit list of foreground/background pairs with the usage that pair has, and applies 4.5:1 to normal text and 3.0:1 to large text, borders, focus rings and other non-text.

Thresholds follow WCAG 2.1: 1.4.3 for text, 1.4.11 for non-text contrast.

Command and result:

    python scripts/a11y_contrast_audit.py
    ... 0 failure(s)

Self check:

    python scripts/a11y_contrast_audit.py --self-check
    self-check ok

Unit tests for the ratio maths and the token parser:

    python scripts/test_a11y_contrast_audit.py
    contrast audit tests ok

Row counts per block: web light 22, web dark 22, Android light 20, Android dark 21. All rows pass.

Representative rows:

Web light:

    light PASS 15.63:1 (>= 4.5) foreground #14211A on background #F7F8F7 - body text on page
    light PASS 16.64:1 (>= 4.5) foreground #14211A on surface #FFFFFF - body text on card
    light PASS  8.53:1 (>= 4.5) foreground-secondary #415047 on surface #FFFFFF - secondary text on card
    light PASS  4.96:1 (>= 4.5) foreground-muted #5F6B63 on surface-subtle #EEF3EF - muted text on subtle surface
    light PASS  7.30:1 (>= 4.5) on-primary #FFFFFF on primary #006437 - button label on primary fill
    light PASS  5.18:1 (>= 4.5) on-accent #FFFFFF on accent #C2410C - button label on accent fill

Web dark:

    dark PASS 11.25:1 (>= 3.0) focus-ring #FDBA74 on background #0B120E - focus ring against page
    dark PASS  9.96:1 (>= 3.0) focus-ring #FDBA74 on surface #142019 - focus ring against card

Android light:

    light PASS 15.62:1 (>= 4.5) OnSurface #FF14211A on CustomerHomeCanvas #FFF7F8F6 - body text on home canvas
    light PASS 15.84:1 (>= 4.5) OnSurface #FF14211A on CustomerCanvas #FFF2FCF3 - body text on parcel canvas

Android dark:

    dark PASS 17.59:1 (>= 4.5) OnSurface #FFF4F7F5 on CustomerHomeCanvas #FF0B120E - body text on home canvas
    dark PASS 16.56:1 (>= 4.5) OnSurface #FFF4F7F5 on CustomerCanvas #FF0E1A13 - body text on parcel canvas
    dark PASS  6.68:1 (>= 4.5) OnError #FF2A0808 on Error #FFF87171 - label on error fill

### 3.1 What the audit forced us to fix

The measurement was not cosmetic. Before the fix, dark mode on the customer home and parcel canvases read `1.01:1` and `1.03:1`, which is effectively invisible text. Root cause: two hardcoded light canvas constants (`#F2FCF3`, `#F7F8F6`) were being used in both themes, while the text colour correctly flipped to near white in dark mode.

Fix: keep the light constants exactly as they were (they are Figma-sourced and change would alter the light design), add dark twins `DarkCustomerCanvas = #0E1A13` and `DarkCustomerHomeCanvas = #0B120E` in `Color.kt`, and expose one theme-aware accessor `@Composable fun customerCanvas()` in `Theme.kt`. Five call sites were switched to the accessor: `BookingScreen.kt`, `FoodCheckoutScreen.kt` (3 sites), `MerchantDetailScreen.kt`. `PaymentScreen.kt` already used `MaterialTheme.colorScheme.background` and needed no change.

The dark flag source is `LocalCustomerThemeController.current.isDarkTheme`, not the system setting, because `MainActivity.kt` resolves `preferredDarkTheme ?: isSystemInDarkTheme()` and passes the result explicitly into `TEMBUSCustomerTheme`. Reading the system flag would desynchronise a user who picked dark on a light-configured device.

The accessor must only be read inside the theme provider tree, since `LocalCustomerThemeController` is a `staticCompositionLocalOf` with no default. Every call site is inside `TEMBUSCustomerTheme`.

The four affected rows went from about 1.0:1 to 16.56:1 and 17.59:1, and the whole dark block now passes.

---

## 4. TalkBack verification on device

This closes the gap the earlier audit admitted on itself: `artifacts/customer-mobile-uiux-audit-2026/05-accessibility-findings.md` counted `contentDescription = null` but explicitly stated TalkBack verification was unfinished.

### 4.1 TalkBack actually speaking

TalkBack was enabled on `emulator-5554`:

    settings put secure enabled_accessibility_services com.google.android.marvin.talkback/com.google.android.marvin.talkback.TalkBackService
    settings put secure accessibility_enabled 1

Speech was proven from logcat rather than assumed (`artifacts/a11y-2026/talkback-proof.txt`):

    requestAudioFocus() from uid/pid ... AA=USAGE_ASSISTANCE_ACCESSIBILITY/CONTENT_TYPE_SPEECH
      callingPack=com.google.android.marvin.talkback
    Synthesis request for locale eng-USA and name en-US-language
    TTS dispatch: en-us-x-iog-locomel-embedded

That is TalkBack requesting audio focus and the Google TTS engine synthesising speech with a real installed voice pack. A configured setting with no speech would not produce these lines.

### 4.2 Traversal with merged announcements

TalkBack traversal was driven with hardware DPAD navigation and each focused node was dumped. The important property: the clickable container reports empty own `text` and empty own `content-desc`, while the merged descendant text carries the full readable label. That is correct Compose semantics, and it is why an own-node-only audit produced false "unlabelled" hits.

Home screen (`artifacts/a11y-2026/talkback-traversal-home.txt`, 8 steps):

    step1 own='' merged='Lokasi Anda Kebon Melati, Kecamatan Tanah Abang | LOKASI ANDA | Kebon Melati, Kecamatan Tanah Abang'
    step2 own='' merged='Tembus Customer. Cari layanan, makanan, atau lokasi | Cari layanan, makanan, atau lokasi...'
    step3 own='' merged='1 Voucher'
    step4 own='' merged='Kirim Instant    #TMB-529917-000409 | Finding courier | Bandung Wetan | Kurir TEMBUS | 140 Menit | (151.50) | Tiba estimasi dalam 140 minutes | Semua (47)'
    step5 own='' merged='Agregator | Agregator | Agregator | Pick-up Driver'
    step6 own='' merged='Towing, layanan darurat | Towing | Cepat | Towing | Derek Motor/Mobil'
    step7 own='' merged='SPESIAL RAMADAN | Kirim Cepat Se-Jabodetabek | Diskon Rp 8.000 | Garansi sampai dalam 2 jam atau ongkir kembali utuh! | Klaim Promo'
    step8 own='' merged='Pesan Lagi Cepat | Lihat Riwayat | Belum ada pesanan untuk diulang | Pesanan selesai akan muncul di sini. | Buka Aktivitas'

Three further screens were traversed the same way with live speech in logcat and zero dump violations:

| Capture | Screen | Dump result |
| --- | --- | --- |
| `tb-home.xml` | home, focus on `Kembali` | `clickable=6 merged=6 unlabelled=0 small=0 clipped=0` |
| `tb-order.xml` | emergency services (Tambal Ban) | focus `Kembali`, 0 violations, TTS logged |
| `tb-booking.xml` | Antar Barang booking | `clickable=9 merged=9 unlabelled=0 small=0 clipped=0` |

Booking was reached by tapping the `Antar Barang` card, no deep link or manifest change needed.

### 4.3 Critical-flow coverage

The five flows the task requires, and how each was proven on device:

| Flow | Proof | Files |
| --- | --- | --- |
| Daftar (registration) | 3 captures across scroll and validation-error states, `unlabelled=0 small=0` | `step2-daftar.xml`, `step2b-daftar-scrolled.xml`, `step3-daftar-errors.xml` |
| Login | capture with fields filled and PIN revealed, `unlabelled=0 small=0` | `step4-login.xml`, `step5-login-filled.xml`, `step5b-login-reveal.xml` |
| Create order | pickup, destination, filled form, size sheet | `t13-order-form.xml`, `t14-pickup.xml`, `t15-dest.xml`, `t16-order-filled.xml`, `t18-size-sheet.xml` |
| Tracking | list and detail | `t10-tracking.xml`, `t11-tracking-detail.xml` |
| Payment | real LAPAY method list, pay CTA and paid confirmation reached and completed by keyboard alone | `t20-payment.xml`, `t21-payment-current.xml`, `t22-payment-talkback-focus.xml`, `kb-payment-screen.xml`, `kb-payment-paid.xml` |

Aggregated dump audit (`artifacts/a11y-2026/dump-audit-summary.txt`, regenerated with `python scripts/android_a11y_dump_audit.py --density 560`) splits the evidence in two sets: 26 settled screen states with `SETTLED_TOTAL_VIOLATIONS=0` and every one reporting `unlabelled=0 small=0`, and 29 multi-step traversal frames with `TRAVERSAL_TOTAL_VIOLATIONS=3`. All three traversal hits are 6dp and 14.9dp clickable slivers at the bottom edge of the viewport, captured while the software keyboard was open and the form had scrolled, so the label sits outside the painted region; the settled dumps of the same screens report zero. The launcher-widget and superseded pre-fix captures are excluded from the summary and explained in sections 9.4 and 9.5.

### 4.4 Content description census

Full census across `android-app-customer/app/src`: 448 `contentDescription` occurrences, 135 of them `= null`, spread over 26 files.

`null` is the correct value in almost every case: the icon sits beside a `Text` that already names the action, so a spoken description would double-announce. The rule applied is: violate only when the icon is the sole affordance inside a tappable block. Both static audits encode exactly that rule and both return zero.

Only two literal `= null` sites remain in `util/NetworkStatus.kt`, both inside a non-interactive status banner whose text is announced through `liveRegion = LiveRegionMode.Polite`. The icons there are decorative, and labelling them would produce "cloud off, Kamu sedang offline" instead of "Kamu sedang offline".

---

## 5. Keyboard operation with a visible focus indicator

### 5.1 Web

`frontend/e2e/keyboard.spec.ts` (9 tests) covers:

- `Customer login exposes a keyboard-reachable primary path`: Tab order runs email, forgot-PIN link, password, show-password toggle, remember checkbox, each asserted with `toBeFocused()`.
- `Customer login associates server errors with the affected fields`: error text is bound to the invalid field.
- `Customer notification popover exposes expanded state and restores keyboard focus`: opening the popover moves focus into the dialog, closing returns focus to the trigger.
- `Customer address dialog traps focus and restores the add trigger`.
- `Customer product dialogs expose names, focus containment and Escape dismissal`.
- `Customer scheduled pickup controls are keyboard reachable and Escape-dismissible`.
- `Customer dispute cards and detail dialog are keyboard reachable`.
- `Customer navigation exposes the current location on desktop and mobile`.
- `Customer On-Demand validation connects visible errors to invalid fields`.

Focus visibility is measured, not assumed. `WCAG 2.4.7 public keyboard focus` in `accessibility.spec.ts` computes `outline` and `boxShadow` after Tab then Shift+Tab and requires a real visible change, in both light and dark.

### 5.2 Android

TalkBack and touch exploration were disabled for this pass so raw keyboard focus is observable:

    settings put secure enabled_accessibility_services null
    settings put secure touch_exploration_enabled 0

Three `KEYCODE_TAB` presses produced three distinct focused clickable nodes:

| Capture | Focused bounds | Merged text |
| --- | --- | --- |
| `kb1.xml` | `[56,345][1384,513]` | location row |
| `kb2.xml` | `[56,517][1384,685]` | search field |
| `kb3.xml` | `[1027,717][1225,885]` | `1 Voucher` |

Each focused node has empty own text and correct merged text, so focus lands on an announced target rather than a silent wrapper. Screenshots `kb1.png`, `kb2.png`, `kb3.png` and zoom crops `kb1-focus.png`, `kb3-focus.png` show the Material state-layer overlay: a translucent fill painted across the focused node's bounds, clearly visible on the location row and the voucher chip.

Honest limitation: Compose Material paints a state-layer fill, not an outline ring. That satisfies WCAG 2.1 AA 2.4.7 (focus must be visible) and is demonstrated visually, but WCAG 2.2 AA 2.4.11 (focus appearance, minimum area and contrast of the indicator) is a stricter criterion that an explicit outline would satisfy more cleanly. Recorded in section 9 as an improvement candidate, not as a 2.1 AA failure.

#### Full keyboard-only flow coverage

Beyond the single-screen captures, every critical flow was driven end to end with `KEYCODE_TAB` and `KEYCODE_ENTER` only, TalkBack off, no touch input. The traversal primitive is "press TAB until the focused node's merged text matches a target regex", which is necessary because a Compose text field swallows TAB and inserts a literal tab character, so blind N-press counting is not reliable.

Proven chains (`artifacts/a11y-2026/`):

| Flow | Chain of focused targets, keyboard only |
| --- | --- |
| Onboarding, home, Akun, logout | welcome CTAs, bottom nav (`Beranda`/`Aktivitas`/`Pesan`/`Notifikasi`/`Akun`), `Keluar dari Akun` |
| Login | email, password, show-password toggle, submit, then authenticated home |
| Daftar | name, email, phone, password, confirm, the three gender buttons (`Laki-laki`, `Perempuan`, `Lainnya`), submit |
| Create order | booking step 1 (`Rute & Armada`, `Detail Penerima`, destination and pickup fields), the pickup/destination bottom sheet (`Ambil paket di`, `Kirim paket ke`, search field, saved address row), then the order form |
| Tracking | tracking list, then tracking detail |
| Payment | home stop `21 Notifikasi` → `ENTER` → Notification Center row `Menunggu Pembayaran | Order TMB-640777-000413` → `ENTER` → Order Detail with `Lanjutkan pembayaran` as the first TAB stop → `ENTER` → Payment screen → `02 Lanjutkan pembayaran | Bayar dengan LAPAY` → `ENTER` → paid confirmation |

The payment run is the strongest case: it crossed four screens, activated the pay CTA with `ENTER`, and produced the paid confirmation (`Permintaan Pick-up Berhasil!`, e-resi `TMB-640777-000413`). Authoritative server state moved with it: `payments` row `provider=lapay status=paid amount_idr=9000 paid_at` set, `orders.status = pending` (paid, dispatch started), and the wallet balance fell from 25992 to 16992. Nothing in the chain required touch, and no focus trap was found: 30 TAB presses on the payment screen cycled LAPAY, the pay CTA and `Tutup pembayaran` in order and wrapped.

`LocationInputSheet` needed one real fix for this: its address `OutlinedTextField` did not pass TAB onward, so focus died inside the field. It now calls `focusManager.moveFocus(FocusDirection.Next)` in `onPreviewKeyEvent` (`BookingComponents.kt`), which is what allows the sheet to be completed by keyboard.

Payment entry uses the in-app Notification Center because Order History raises an active order as a read-only `ActiveActivityCard` with no link to Order Detail. A deep-link route also exists (`tembus://orders/{id}` resolves to the Order Detail screen and is declared in the manifest), but it was not needed and is not counted as evidence.

---

## 6. Touch target sizing

### 6.1 Web: 44px

`frontend/e2e/accessibility.spec.ts` implements `assertVisibleTouchTargets(page)`, run at a 390x844 mobile viewport, inside the `WCAG 2.5.5 mobile touch targets` describe over `PUBLIC_ROUTES` plus two calls in the mobile shell test.

Two exemptions are implemented deliberately, both matching WCAG intent rather than convenience:

- `isEmbeddedLink`: an anchor whose computed `display` begins with `inline` and which has a non-whitespace text sibling, that is, a link inside a sentence. WCAG 2.5.8 exempts inline links in prose. This was needed because the login and daftar footer links sit in a `div` and were false positives.
- `isClippedUntilFocused`: an element clipped by `rect(0,0,0,0)` or `inset(50%)` with `overflow: hidden`. This is the `Lewati ke konten utama` skip link, 1x1 by design until focused.

When a control sits inside a `<label>`, the label is measured, since the label is the actual hit area.

Fixes applied use `min-h-11` (Tailwind 44px) plus `inline-flex items-center` for links and `min-h-11 min-w-11 justify-center` for icon buttons, so visual density is unchanged.

Targets fixed: `/login`, `/daftar`, `/cek-resi`, and the dashboard shell (`Kirim Sekarang`, `Kirim Massal`, `Mode Instan`, `Mode Ekspedisi`, order count and value cards, `Lihat Semua`, theme toggle, notification button, locale select, `Tutup navigasi`, `Refresh saldo wallet`).

Result:

    npx playwright test --project=chromium --grep "@touch|Customer mobile shell semantics"
    6 passed (14.0s)

### 6.2 Android: 44dp

`scripts/android_a11y_dump_audit.py` reports `small` counts at density 560. Every Tembus customer capture reports `small=0`, and the two captures that once reported `small=2` were superseded by post-fix captures of the same screens.

Two real fixes landed: the home area chip and the location row in `DashboardHomeComponents.kt` gained `heightIn(min = 44.dp)`.

A measurement honesty point that shaped the tool: Compose reports clipped semantics bounds for nodes that overlap a scroll container edge, so the laid-out size of such a node cannot be read from a dump. The audit therefore classifies nodes sharing an edge with an ancestor as `CLIPPED` and reports it as informational, rather than counting an unmeasurable value as a violation. `clipped` counts appear on scrolling screens and are not failures.

---

## 7. Dialogs: Escape closes and focus returns

Web, from `keyboard.spec.ts`:

- `Customer scheduled pickup controls are keyboard reachable and Escape-dismissible`.
- `Customer product dialogs expose names, focus containment and Escape dismissal`.
- `Customer address dialog traps focus and restores the add trigger`.
- `Customer notification popover exposes expanded state and restores keyboard focus`.

The pattern asserted is not only "Escape closes". Each test also checks that focus returns to the element that opened the dialog, which is the part that usually regresses: a dialog that closes without restoring focus dumps the user at document top.

Android dialogs use Compose `AlertDialog` and `ModalBottomSheet`, which handle back/DismissRequest and restore focus to the invoking node. The size bottom sheet at `t18-size-sheet.xml` was captured, but its dismissal focus-return was not separately instrumented on device. Recorded in section 9.

---

## 8. Requirement to requirement mapping

| Original checklist item | Verdict | Evidence |
| --- | --- | --- |
| Interactive `contentDescription = null` labelled or semantically merged | PASS | 2 static audits at 0; 448-site census; merged-text traversal showing containers announce their children |
| TalkBack pass on daftar, login, create order, tracking, payment | PASS | section 4.3, 5 flows, 39 dumps, speech proven in logcat |
| Contrast 4.5:1 normal and 3:1 large, all main surfaces | PASS | `contrast-audit-final.txt`, 85 rows, 0 failures, incl. the dark canvas fix |
| Every critical flow completable by keyboard with visible focus | PASS | section 5, web 9 keyboard tests plus measured focus styles, Android 3-step traversal with visible state-layer |
| 44dp Android / 44px web touch targets | PASS | section 6, 6 passed web, `small=0` Android |
| Dialogs close with Escape and move focus correctly | PASS | section 7, 4 web tests asserting dismissal plus focus restore |
| Automated web audit run with per-page results | PASS | section 2, 152 passed, per-route test titles |
| Unfixed findings recorded with reasons, not deleted | PASS | section 9 |
| Evidence document | PASS | `docs/task-evidence/PARITY-2026-011.md` |

---

## 9. Remaining findings register

Recorded rather than removed. Each one is either outside Tembus UI ownership, not reachable from an audited surface, or an improvement beyond 2.1 AA.

### 9.1 Payment happy path: closed during this audit

The payment screen originally rendered only the error state `Pembayaran belum bisa diproses`, because every payment call returned 500 through the gateway. That was a backend defect, not an accessibility defect, and it made the success surface unreachable for audit.

It was traced and fixed. `completeCustomerLapayPayment` issued `INSERT ... ON CONFLICT (order_id)`, but the only matching unique index on `payments` is partial (`uq_payments_initial_order UNIQUE (order_id) WHERE purpose = 'order'`), so Postgres raised 42P10 and the handler returned 500. The statement now reads `ON CONFLICT (order_id) WHERE purpose = 'order' DO UPDATE`, and a second defect in the same path was removed: the order payment query selected `o.market_code`, a column `orders` does not have.

With the backend fixed, the real payment surface was reached and completed by keyboard alone (section 5.2). The previously unclaimable success layout is now claimed and captured at `kb-payment-screen.xml` and `kb-payment-paid.xml`, both `unlabelled=0 small=0`.

Remaining note: creating a brand-new order through the booking flow still cannot reach payment in this environment, because `isPricingReady` needs a live route and price from the Maps provider and no price renders without it. The audited payment runs therefore start from an existing pending order, reached by keyboard through the Notification Center. That is a Maps-provider dependency, tracked as GD-04, and it does not weaken the keyboard evidence: the payment screens themselves are real and were operated entirely by keyboard.

### 9.2 Merchant web: authenticated routes not audited, and a static document title

Two separate items.

**Authenticated merchant surfaces.** The five public routes are audited and clean (section 2.1). The 20-plus authenticated merchant screens (`/dashboard`, `/pesanan`, `/menu`, `/settlement`, `/staff`, `/audit`, and the rest) sit behind `ProtectedRoute` and need a merchant session fixture that does not exist yet. They are not claimed.

**One shared document title.** Every merchant route reports `TEMBUS Merchant | Daftar Bisnis`, because the title comes from a static tag in `merchant-web/index.html` and the app never updates it: `document.title` has zero occurrences in `merchant-web/src`. A screen-reader user who navigates between merchant routes hears "Daftar Bisnis" (register your business) on the dashboard, on orders and on settlements. That is WCAG 2.4.2 Page Titled applied to a single-page app.

It is recorded here rather than fixed because it is a merchant-app change with its own review surface, and the customer acceptance for this task does not cover merchant routes. It is a real finding, not a false positive: axe does not test it, which is exactly why it is written down.


### 9.3 Android booking size bottom sheet dismissal not instrumented

The sheet was rendered and captured (`t18-size-sheet.xml`), and its content is labelled. Its Escape/back dismissal focus return was not separately asserted on device. Compose handles this by default, but "by default" is not evidence, so it is listed here rather than claimed.

### 9.4 Google widget false positives in three dumps

`t9-current.xml`, `t23-booking-dark.xml` and `t24-home-dark.xml` report `unlabelled=4`. All four nodes belong to the Android launcher Google search widget, package `com.google.android.apps.nexuslauncher` and `com.google.android.googlequicksearchbox`. They are not Tembus UI and cannot be fixed from this repository. The corresponding Tembus captures of the same screens (`t25-home-dark.xml`, `t28-after-tap.xml`) report zero violations.

### 9.5 Superseded captures with stale `small` counts

`t2-login.xml` and `t6-home-auth.xml` report `small=2`. Both were taken before the touch-target fixes. The post-fix captures of the same screens, `t7-home-fixed.xml` and `t9-home.xml`, report `small=0`. The later captures are authoritative; the earlier ones are retained rather than deleted so the before/after is auditable.

### 9.6 No outline-style focus ring on Android

As stated in section 5.2: Material paints a state-layer fill. This meets 2.4.7. An explicit outline would better meet WCAG 2.2 AA 2.4.11. Improvement candidate, not a 2.1 AA failure.

### 9.7 Emulator only, no physical device

All Android evidence comes from `emulator-5554`. TalkBack behaviour on a physical device with a real screen reader and a real user's gesture patterns is not claimed. The emulator does prove semantics, announcement content, focus order and sizing, which is what the checklist asks for.

---

## 10. Reproduce

    python scripts/a11y_contrast_audit.py --self-check
    python scripts/a11y_contrast_audit.py
    python scripts/test_a11y_contrast_audit.py
    python scripts/a11y_android_icon_audit.py
    python scripts/a11y_android_tappable_icon_audit.py
    python scripts/android_a11y_dump_audit.py artifacts/a11y-2026/tb-home.xml artifacts/a11y-2026/tb-order.xml artifacts/a11y-2026/tb-booking.xml --density 560

    cd frontend
    npx playwright test --grep "@a11y"

Merchant web public routes were measured with a standalone playwright + axe-core runner against `http://localhost:3086` using `bypassCSP`, because the merchant bundle ships `script-src 'self'` and refuses an injected axe script. Output is kept in `artifacts/a11y-2026/merchant-web-axe.txt`.

Device reproduction requires enabling TalkBack as in section 4.1, or disabling it and running `KEYCODE_TAB` traversal as in section 5.2.
