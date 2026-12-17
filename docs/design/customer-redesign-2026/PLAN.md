# Customer App Redesign 2026 - Program Plan

Goal (owner, 2026-12-18): redesign every customer app screen + animations, keeping the TEMBUS
color system. Scope includes login and every feature flow (ride motor/mobil, towing, tambal ban,
food delivery, on-demand package, aggregator) end to end.

Working rules:
- One slice per commit. Every slice: audit -> redesign -> build -> emulator check -> evidence -> push.
- Design references: DESIGN.md (tokens), antislop / antislop-ui / mobile-design / mobile-android-design.
- Animation vocabulary: https://animations.dev/vocabulary, limited by DESIGN.md §25.
- No fabricated data: prices, places and drivers stay server-owned.

## Slices

| ID | Scope | Status |
|---|---|---|
| REDES-HOME | Home shell (header, grid, order card, promo, nav) | DONE (UX-HOME-2026-005) |
| REDES-RIDE-BOOK | Ride booking screen: map, pickup prefill, sticky CTA | DONE (UX-RIDE-2026-003) |
| REDES-RIDE-CLASS | Ride class selection cards (vehicle, capacity, selected price) | IN PROGRESS |
| REDES-RIDE-CONFIRM | Ride confirmation + payment + book-for-other | TODO |
| REDES-RIDE-TRIP | Searching, driver found, in trip, complete, safety toolkit | TODO |
| REDES-AUTH | Splash, onboarding, login, register, OTP | TODO |
| REDES-PARCEL | Kirim Paket + Aggregator flows | TODO |
| REDES-FOOD | Food home, merchant, cart, checkout, tracking | TODO |
| REDES-ROADSIDE | Tambal ban + towing flows | TODO |
| REDES-ACCOUNT | Activity, messages, notifications, profile, wallet, support | TODO |
| REDES-MOTION | Motion pass across slices (press, transitions, sheet, skeleton) | TODO |

## Notes
- Vehicle preselect from Home tiles is a navigation follow-up (needs route argument).
- Map pin picker, saved places and per-class prices need backend/data support.
