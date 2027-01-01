# Review queue - DOKU c8cbdfa checkout signing

- task: DOKU c8cbdfa align DOKU checkout signing and payload
- tags: [REVIEW:money]
- reason: Changes outbound DOKU signing to the official multi-line component (`Client-Id`, `Request-Id`, `Request-Timestamp`, `Request-Target`, `Digest`) and narrows the checkout payload/due date. Verifier must re-check the signing component matches `dokuSignatureComponent` in payment-service, that rejected requests return bounded error bodies without credentials or signed headers, and that `doku_provider_test.go` covers the signature construction.
- tests: `cd backend/integration-gateway && go test ./internal/provider/... -count=1`
- evidence: docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md
