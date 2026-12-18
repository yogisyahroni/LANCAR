import { Client } from 'pg';

/**
 * Butir 5 AUD-009 ("rekonsiliasi wallet vs ledger") sebelumnya hanya terbukti
 * KEBERADAAN berkasnya. Perilakunya belum pernah diuji, dan ternyata salah:
 * sepuluh query pembanding di controller mem-SUM kolom induk bersamaan dengan
 * SUM kolom anak dalam satu hasil join. Satu order dengan dua pembayaran membuat
 * o.total_price_idr terhitung dua kali, sehingga dashboard melaporkan selisih
 * padahal pembukuan seimbang — dan sebaliknya, selisih nyata bisa tertutup.
 *
 * Test ini menjalankan query ASLI dari controller terhadap Postgres nyata, di
 * dalam transaksi yang selalu di-rollback. Mock tidak dipakai justru karena
 * cacatnya berada di SQL: query palsu tidak akan pernah menangkapnya.
 *
 * Aktif hanya bila ADMIN_SERVICE_TEST_DATABASE_URL diisi, supaya `npm test`
 * tanpa database tetap jalan. Melewati test ini berarti BUKTI BELUM ADA,
 * bukan lulus.
 */
const TEST_DB_URL = process.env.ADMIN_SERVICE_TEST_DATABASE_URL || '';
const describeWithDb = TEST_DB_URL ? describe : describe.skip;

const mockClientHolder: { client: Client | null } = { client: null };

jest.mock('../db', () => ({
  db: {
    query: async (sql: string, params?: unknown[]) => {
      if (!mockClientHolder.client) throw new Error('klien test belum disiapkan');
      return mockClientHolder.client.query(sql, params as any[]);
    },
  },
  readDb: {
    query: async (sql: string, params?: unknown[]) => {
      if (!mockClientHolder.client) throw new Error('klien test belum disiapkan');
      return mockClientHolder.client.query(sql, params as any[]);
    },
  },
}));

jest.mock('../security/logRedaction', () => ({
  securityLog: { error: jest.fn(), warn: jest.fn(), info: jest.fn() },
}));

jest.mock('../utils/authUtils', () => ({
  getActorId: () => '00000000-0000-0000-0000-000000000001',
}));

import { getReconciliationSummary } from './walletReconciliation.controller';

type Row = {
  name: string;
  expected_idr: number;
  actual_idr: number;
  discrepancy_idr: number;
  status: string;
  matched_count: number;
};

const runSummary = async (): Promise<Row[]> => {
  const req: any = { query: {} };
  let payload: any = null;
  const res: any = {
    json: (body: any) => {
      payload = body;
    },
    status: () => res,
  };
  await getReconciliationSummary(req, res);
  if (!payload || !payload.success) {
    throw new Error(`rekonsiliasi gagal: ${JSON.stringify(payload)}`);
  }
  return payload.data as Row[];
};

describeWithDb('getReconciliationSummary terhadap Postgres nyata', () => {
  let client: Client;
  let orderId: string;
  let courierId: string;
  let customerId: string;

  beforeAll(async () => {
    client = new Client({ connectionString: TEST_DB_URL });
    await client.connect();
    mockClientHolder.client = client;
  });

  afterAll(async () => {
    mockClientHolder.client = null;
    await client.end();
  });

  beforeEach(async () => {
    await client.query('BEGIN');
    // orders.customer_id punya foreign key ke users, jadi pengguna uji dibuat
    // lebih dulu di transaksi yang sama dan ikut ter-rollback.
    customerId = (await client.query(`
      INSERT INTO users (phone_number, full_name, role)
      VALUES ('+6280000' || substr(replace(gen_random_uuid()::text, '-', ''), 1, 9), 'Uji Rekonsiliasi', 'customer')
      RETURNING id
    `)).rows[0].id;
    courierId = (await client.query(`
      INSERT INTO users (phone_number, full_name, role)
      VALUES ('+6281000' || substr(replace(gen_random_uuid()::text, '-', ''), 1, 9), 'Kurir Uji', 'courier')
      RETURNING id
    `)).rows[0].id;
    orderId = (await client.query(`
      INSERT INTO orders (
        order_number, customer_id, model, status,
        pickup_location, pickup_address, dropoff_location, dropoff_address,
        base_price_idr, total_price_idr, ppn_idr, mdr_idr, discount_idr
      ) VALUES (
        'RC' || substr(replace(gen_random_uuid()::text, '-', ''), 1, 20),
        $1, 'parcel', 'completed',
        ST_SetSRID(ST_MakePoint(106.8, -6.2), 4326)::geography, 'Jl. Uji 1',
        ST_SetSRID(ST_MakePoint(106.9, -6.3), 4326)::geography, 'Jl. Uji 2',
        100000, 100000, 0, 0, 30000
      ) RETURNING id
    `, [customerId])).rows[0].id;
  });

  /**
   * Endpoint ini menjumlahkan SELURUH order di database, dan database uji
   * berisi data lain. Karena itu asersi memakai selisih terhadap baseline yang
   * diambil di dalam transaksi yang sama, bukan nilai absolut — kalau tidak,
   * test akan gagal hanya karena ada data lain, bukan karena cacat logika.
   */
  const baseline = async (): Promise<Record<string, Row>> => {
    const rows = await runSummary();
    return Object.fromEntries(rows.map((r) => [r.name, r]));
  };

  afterEach(async () => {
    await client.query('ROLLBACK');
  });

  const insertPayment = async (amount: number, status = 'paid') => {
    await client.query(
      `INSERT INTO payments (
         order_id, payment_number, provider, amount_idr, mdr_amount_idr,
         ppn_amount_idr, weather_reserve_idr, net_operational_idr, status, expires_at
       ) VALUES ($1, 'PAY-' || gen_random_uuid()::text, 'midtrans', $2, 0, 0, 0, 0, $3, NOW() + INTERVAL '1 hour')`,
      [orderId, amount, status],
    );
  };

  /**
   * Anak yang dipakai untuk membuktikan fan-out adalah voucher_usages, bukan
   * payments: satu order dengan beberapa baris pembayaran menyentuh trigger
   * (mis. "roadside payment requires verified provider evidence"), sehingga
   * fixture-nya menguji hal lain. voucher_usages hanya unik per
   * (voucher_id, order_id), jadi satu order boleh memakai dua voucher berbeda —
   * dan itu persis bentuk yang menggandakan SUM(o.discount_idr) pada query lama.
   */
  const insertVoucherUsage = async (amount: number, customerId: string) => {
    const voucherId = (await client.query(
      `INSERT INTO vouchers (code, name, type, value)
       VALUES ('V-' || substr(replace(gen_random_uuid()::text, '-', ''), 1, 16), 'Voucher Uji', 'fixed', $1)
       RETURNING id`,
      [amount],
    )).rows[0].id;
    await client.query(
      `INSERT INTO voucher_usages (voucher_id, order_id, user_id, discount_idr)
       VALUES ($1, $2, $3, $4)`,
      [voucherId, orderId, customerId, amount],
    );
  };

  it('dua voucher pada satu order tidak melipatgandakan nilai expected', async () => {
    const before = await baseline();
    // Order sudah membawa discount_idr = 30000. Dua pemakaian voucher
    // masing-masing 15000 mewakili satu order yang memakai dua voucher.
    await insertVoucherUsage(15000, customerId);
    await insertVoucherUsage(15000, customerId);

    const after = await baseline();
    const base = before['voucher_discount_vs_usage'];
    const row = after['voucher_discount_vs_usage'];

    // SUM(o.discount_idr) adalah properti ORDER, jadi tidak boleh tersentuh
    // jumlah pemakaian voucher. Pada kode lama join meleburkan induk dan anak
    // dalam satu baris, sehingga expected bertambah 30000 (30000 x 2 baris).
    expect(row.expected_idr - base.expected_idr).toBe(0);
    expect(row.actual_idr - base.actual_idr).toBe(30000);
  });

  it('penggandaan tidak kembali saat pemakaian voucher bertambah jadi tiga', async () => {
    const before = await baseline();
    await insertVoucherUsage(10000, customerId);
    await insertVoucherUsage(10000, customerId);
    await insertVoucherUsage(10000, customerId);

    const after = await baseline();
    const base = before['voucher_discount_vs_usage'];
    const row = after['voucher_discount_vs_usage'];

    // Bila perbaikan hanya menambal kasus dua baris, tiga baris akan menggandakan
    // lagi menjadi 90000. Yang diuji adalah invarian: expected milik induk.
    expect(row.expected_idr - base.expected_idr).toBe(0);
    expect(row.actual_idr - base.actual_idr).toBe(30000);
  });

  it('selisih nyata tetap terdeteksi, bukan ikut tertutup perbaikan', async () => {
    const before = await baseline();
    // Pembayaran kurang dari nilai order: ini ketidakcocokan sungguhan.
    await insertPayment(70000);

    const after = await baseline();
    const base = before['payment_vs_order'];
    const row = after['payment_vs_order'];

    expect(row.expected_idr - base.expected_idr).toBe(0);
    expect(row.actual_idr - base.actual_idr).toBe(70000);
    // discrepancy = actual - expected, jadi bertambah tepat sebesar pembayaran
    // yang masuk. Yang penting: selisih nyata TETAP terlihat, bukan tertutup.
    expect(row.discrepancy_idr - base.discrepancy_idr).toBe(70000);
  });
});
