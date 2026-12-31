# LANCAR UAT credential mapping (no secrets)

This file intentionally contains **no email addresses or passwords**.
Store values in Windows Credential Manager and use the target names below.

## Windows Credential Manager targets

| Role | Target |
|---|---|
| Admin / super admin | `LANCAR/UAT/admin` |
| Customer 01 | `LANCAR/UAT/customer-01` |
| Customer 02 | `LANCAR/UAT/customer-02` |
| Customer 03 | `LANCAR/UAT/customer-03` |
| Customer mobile | `LANCAR/UAT/customer-mobile` |
| Courier roadside 01 | `LANCAR/UAT/courier-roadside-01` |
| Courier roadside 02 | `LANCAR/UAT/courier-roadside-02` |
| Courier towing 01 | `LANCAR/UAT/courier-towing-01` |
| Courier towing 02 | `LANCAR/UAT/courier-towing-02` |
| Merchant demo | `LANCAR/UAT/merchant-demo` |
| Merchant browser test | `LANCAR/UAT/merchant-browser` |

## Non-secret service URLs

- API: `https://api.bawain.my.id`
- Customer web: `https://app.bawain.my.id`
- Admin: `https://admin.bawain.my.id`
- Landing: `https://bawain.my.id`
- Merchant: `https://merchant.bawain.my.id`
- DOKU webhook: `https://api.bawain.my.id/api/v1/payments/doku`

## Manual setup

1. Open **Windows Credential Manager**.
2. Choose **Windows Credentials** → **Add a generic credential**.
3. Use one target from the table above.
4. Set the username to the test account email.
5. Set the password to the test account password.
6. Never paste credentials into this repository or commit them.

## Automation contract

Automation should resolve a target from the OS credential store by exact name,
then use the returned username/password only in memory. It must never print,
write, or attach the password to logs, screenshots, evidence, or test reports.

After UAT, rotate any credential that was pasted into chat or exposed elsewhere.
