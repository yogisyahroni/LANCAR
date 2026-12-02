// Live proof for PARITY-2026-009 (dine-in table reservations).
// Run: node scripts/e2e/parity009/prove.mjs > scripts/e2e/parity009/proof.txt
import crypto from 'node:crypto';

const ORDER = 'http://127.0.0.1:18083';
const MERCHANT = 'http://127.0.0.1:18085';
const CUSTOMER_ID = 'f567a612-8272-4c04-b42b-8f1f80817018';
const MERCHANT_ID = '40c418c3-04a5-4a69-8364-391a363da3a0';
const BRANCH_ID = '22f5861c-14a0-483a-9d7f-90c8122f43ca';
const MERCHANT_USER = '7487889b-537a-4821-9827-52970db00889';
const DATE = process.env.PROOF_DATE || '2026-12-06';
const PAST_RESERVATION = process.env.PROOF_PAST_ID || 'a9000000-0000-4000-8000-00000000a901';

const b64 = (o) => Buffer.from(JSON.stringify(o)).toString('base64url');
const h = b64({ alg: 'HS256', typ: 'JWT' });
const p = b64({ user_id: CUSTOMER_ID, role: 'customer', exp: Math.floor(Date.now() / 1000) + 86400 });
const sig = crypto.createHmac('sha256', 'changeme_in_production_min32chars').update(`${h}.${p}`).digest('base64url');
const jwt = `${h}.${p}.${sig}`;

const customer = { Authorization: `Bearer ${jwt}`, 'Content-Type': 'application/json' };
const merchant = {
  'X-User-ID': MERCHANT_USER,
  'X-Merchant-Branch-ID': BRANCH_ID,
  'Content-Type': 'application/json',
};
const internal = { 'X-Internal-Api-Key': 'dev-internal-api-key-local-only', 'Content-Type': 'application/json' };

async function call(label, url, method, headers, body) {
  const res = await fetch(url, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
  const text = await res.text();
  console.log(`=== ${label} | ${method} ${url}`);
  console.log(`HTTP ${res.status}`);
  console.log(text.slice(0, 1200));
  console.log('');
  let json = null;
  try { json = JSON.parse(text); } catch { /* not json */ }
  return { status: res.status, json };
}

await call(
  'customer availability (order-service)',
  `${ORDER}/api/v1/dining/availability?merchant_id=${MERCHANT_ID}&branch_id=${BRANCH_ID}&date=${DATE}`,
  'GET', customer,
);

await call(
  'availability without auth is rejected',
  `${ORDER}/api/v1/dining/availability?merchant_id=${MERCHANT_ID}&branch_id=${BRANCH_ID}&date=${DATE}`,
  'GET', { 'Content-Type': 'application/json' },
);

const created = await call(
  'create reservation T01',
  `${ORDER}/api/v1/dining/reservations`,
  'POST', customer,
  { merchant_id: MERCHANT_ID, branch_id: BRANCH_ID, table_id: 'f9000000-0000-4000-8000-00000000f901', slot_start: `${DATE}T11:00:00+07:00`, party_size: 2 },
);
const reservationID = created.json?.id;

await call(
  'duplicate same slot',
  `${ORDER}/api/v1/dining/reservations`,
  'POST', customer,
  { merchant_id: MERCHANT_ID, branch_id: BRANCH_ID, table_id: 'f9000000-0000-4000-8000-00000000f901', slot_start: `${DATE}T11:00:00+07:00`, party_size: 2 },
);

if (reservationID) {
  await call('cancel reservation', `${ORDER}/api/v1/dining/reservations/${reservationID}/cancel`, 'POST', customer, { reason: 'customer berubah rencana' });
}

const rebooked = await call(
  'rebook after cancel',
  `${ORDER}/api/v1/dining/reservations`,
  'POST', customer,
  { merchant_id: MERCHANT_ID, branch_id: BRANCH_ID, table_id: 'f9000000-0000-4000-8000-00000000f901', slot_start: `${DATE}T11:00:00+07:00`, party_size: 2 },
);
const rebookedID = rebooked.json?.id;

const future = await call(
  'create future reservation for no-show guard',
  `${ORDER}/api/v1/dining/reservations`,
  'POST', customer,
  { merchant_id: MERCHANT_ID, branch_id: BRANCH_ID, table_id: 'f9000000-0000-4000-8000-00000000f902', slot_start: `${DATE}T19:00:00+07:00`, party_size: 3 },
);
if (future.json?.id) {
  await call(
    'no-show too early (internal)',
    `${ORDER}/api/v1/internal/dining/reservations/${future.json.id}/no-show?merchant_id=${MERCHANT_ID}&branch_id=${BRANCH_ID}`,
    'POST', internal, { reason: 'terlalu awal' },
  );
}

await call(
  'no-show on past-slot reservation (internal)',
  `${ORDER}/api/v1/internal/dining/reservations/${PAST_RESERVATION}/no-show?merchant_id=${MERCHANT_ID}&branch_id=${BRANCH_ID}`,
  'POST', internal, { reason: 'tamu tidak datang' },
);

if (rebookedID) {
  const order = await call('dine-in order from reservation', `${ORDER}/api/v1/dining/reservations/${rebookedID}/order`, 'POST', customer, {});
  await call('second order on same reservation', `${ORDER}/api/v1/dining/reservations/${rebookedID}/order`, 'POST', customer, {});
  console.log(`DINE_IN_ORDER_ID=${order.json?.order_id ?? order.json?.id ?? 'n/a'}`);
}

// Merchant surface through the merchant-service proxy.
await call('merchant list tables', `${MERCHANT}/api/v1/merchant/dining/tables`, 'GET', merchant);
await call('merchant list tables without auth is rejected', `${MERCHANT}/api/v1/merchant/dining/tables`, 'GET', { 'Content-Type': 'application/json' });
const tableCode = `P${Date.now().toString().slice(-4)}`;
const newTable = await call('merchant create table', `${MERCHANT}/api/v1/merchant/dining/tables`, 'POST', merchant, { table_code: tableCode, capacity: 4 });
if (newTable.json?.id) {
  await call('merchant patch table capacity', `${MERCHANT}/api/v1/merchant/dining/tables/${newTable.json.id}`, 'PATCH', merchant, { capacity: 6, is_active: true });
}
await call('merchant duplicate table code', `${MERCHANT}/api/v1/merchant/dining/tables`, 'POST', merchant, { table_code: tableCode, capacity: 4 });
await call('merchant availability', `${MERCHANT}/api/v1/merchant/dining/availability?date=${DATE}&merchant_id=${MERCHANT_ID}&branch_id=${BRANCH_ID}`, 'GET', merchant);
