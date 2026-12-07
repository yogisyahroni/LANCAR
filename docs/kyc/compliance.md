# KYC Data Protection Notes (OPS-2026-004)

Companion to `provider-evaluation.md`. Describes what the courier KTP flow does with personal
data, and what still needs a legal review before production.

Regulatory basis: Undang-Undang No. 27 Tahun 2022 tentang Pelindungan Data Pribadi (UU PDP).
Under Article 4 the law separates general personal data (including data combined to identify a
person) from specific personal data (including biometric data). A KTP image contains general
personal data (NIK, name, birth date, address) and the face on it is biometric data, so the
flow touches both categories.

## 1. What the flow collects

| Data | Source | Stored where |
| --- | --- | --- |
| KTP photo | Android capture (`KtpScannerScreen.kt`) | Object storage, referenced by `courier_documents.file_url` |
| Selfie photo | Android capture | Sent to the face-match provider in the same request. Not stored by this flow |
| NIK, name, birth date | Provider OCR response | Not persisted in clear. Used in memory for the Dukcapil match |
| NIK dedupe key | Application | `courier_profiles.nik_hash`: HMAC-SHA256 of the NIK keyed by `NIK_HASH_PEPPER`. Not reversible without the pepper |
| Verification verdict | Provider response | `courier_documents.document_status`, `verification_source`, `is_verified`, `verified_at` |
| Face verdict and score | Face-match provider response | `courier_face_verifications` (status, score, provider, reason, metadata) and the face fields on `courier_profiles` |
| Provider, document id, reason | Application | `audit_logs.payload`. No NIK, masked or otherwise |

## 2. Consent and purpose

Courier onboarding already captures a signed `mitra_agreement` per courier
(`AgreementService`, PDF + `agreements` record) which states the documents required to become a
partner. KTP verification serves that stated purpose only: confirming the uploaded KTP belongs
to the person registering as a courier, so the platform can gate courier activation.

Consent for biometric processing is the open item: the current agreement text was written for
document submission, not for a Dukcapil lookup. Before production, the agreement template needs
an explicit clause naming the identity provider and the Dukcapil check. That is a legal/text
change, tracked below, not a code change.

## 3. Data minimisation

- The full NIK is never written to a database column, a log line, or an API response. The only
  stored derivation is `courier_profiles.nik_hash`, an HMAC-SHA256 keyed by `NIK_HASH_PEPPER`, used
  to enforce one NIK per courier account. Without the pepper the hash cannot be reversed by
  brute-forcing the 16-digit NIK space.
- `KTPVerificationResult` marks `NIK`, `Name` and `BirthDate` as `json:"-"`, so an accidental
  encode of the struct cannot leak them.
- The HTTP handler returns only `verified`, `provider`, `reason` and `review_required`.
- Face match stores the verdict, the score, the provider and a reason. It does not store another
  copy of the KTP image or the selfie; the images are streamed to the provider and dropped.
- Provider error bodies are read for `error_code` only, capped at 4 KiB, because a provider error
  can echo the submitted identity data.
- The audit payload now holds only `provider`, `document_id` and `reason`. The earlier masked NIK
  entry was removed in RH-010.

## 4. Access control

- `POST /api/v1/couriers/verify-ktp` sits behind `middleware.MobileAuthIntegrityChain`, the same
  chain as the existing liveness route, so the caller must hold a valid courier session.
- The verification writes only to the caller's own KTP document, resolved from the session user
  through `GetProfileByUserID`.
- Admin visibility reuses the existing courier document and face-verification surfaces, which
  require `PermManageCouriers`.

## 5. Retention and deletion

`courier_documents` already carries `retention_expired_at`, `revoked_at` and `deleted_at`, and
`courier_profile_documents_eligible` treats a document in those states as ineligible. Deletion
of the KTP image follows the existing courier document lifecycle; this flow adds no new copy of
the image and no new retention rule.

`courier_profiles.identity_verification_cache` holds the provider name, the verified flag, the
face score and the verification timestamp, so a retry does not spend another vendor call. It holds
no image and no NIK.

Open item: the retention period for KTP images is a policy decision (UU PDP requires destruction
once the retention period ends or the purpose is served), not a number this task may invent.

## 6. Third-party processing

The KTP image and the extracted identity fields are sent to Verihubs for OCR and Dukcapil
matching. The KTP image and the selfie are sent to the face-match endpoint for the liveness match.
Verihubs therefore acts as a processor for this data. Requirements before production:

1. A data processing agreement with Verihubs covering NIK, KTP images and selfie images.
2. Confirmation of the provider's retention for submitted images and reference IDs.
3. A record of the cross-border transfer if provider storage leaves Indonesia.
4. Confirmation of the face-match endpoint contract: the evaluated Verihubs documentation does not
   document a face-compare route, so `VERIHUBS_FACE_MATCH_URL` is a placeholder until Verihubs
   confirms the endpoint, the request shape and the score semantics.

## 7. Audit and incident response

- Every attempt writes `audit_logs` with action `ktp_verification_success`,
  `ktp_verification_failed`, `ktp_verification_duplicate_nik` or
  `ktp_verification_review_required`, the provider, the document id and the reason. No NIK, masked
  or otherwise. The audit write is best-effort: a failure there does not undo a verified document,
  matching the existing `UploadCourierDocument` behaviour.
- A provider outage or credential failure surfaces as a 500 with a generic message; the courier
  can retry and no document state changes. An exhausted quota surfaces as 503 `ERR_PROVIDER_QUOTA`
  and a rejected image quality as 422 `ERR_IMAGE_QUALITY`, both without a document state change.
- After three failed attempts the profile is flagged `identity_review_required` and the fourth
  attempt goes to manual review without a vendor call.
- UU PDP breach notification (3x24 hours to the authority and affected subjects) is handled by
  the existing incident process, not by this service.

## 8. Open items before production

Status as of RH-010. The code side is done; each item below is a legal or policy decision the
task may not invent.

1. Add the biometric and Dukcapil clause to the `mitra_agreement` template. OPEN, owner/legal.
2. Sign the Verihubs data processing agreement, now covering face-match images too. OPEN, owner/legal.
3. Decide and document the KTP image retention period. OPEN, owner/legal.
4. Confirm whether the flow needs a separate consent record per verification attempt, or whether
   the onboarding agreement covers it. OPEN, owner/legal.
5. Confirm the face-match provider contract (endpoint, request, score threshold semantics). OPEN,
   provider. Until confirmed the face-match threshold and route are `UNVERIFIED`.
