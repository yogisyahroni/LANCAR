const assert = require('assert');
const express = require('express');
const {
  paymentWebhookGuard,
  PAYMENT_WEBHOOK_BODY_LIMIT_BYTES,
} = require('../dist/routes/paymentWebhookGuard');

const app = express();
app.use('/hook', paymentWebhookGuard);
app.post('/hook', (req, res) => {
  res.json({ isBuffer: Buffer.isBuffer(req.body), length: req.body.length });
});

const server = app.listen(0, async () => {
  const { port } = server.address();
  const url = `http://127.0.0.1:${port}/hook`;
  try {
    const getResponse = await fetch(url);
    assert.strictEqual(getResponse.status, 405);
    assert.strictEqual(getResponse.headers.get('allow'), 'POST');

    const smallBody = '{"order":{"invoice_number":"TOPUP-1"}}';
    const postResponse = await fetch(url, { method: 'POST', body: smallBody });
    assert.strictEqual(postResponse.status, 200);
    const payload = await postResponse.json();
    assert.strictEqual(payload.isBuffer, true);
    assert.strictEqual(payload.length, Buffer.byteLength(smallBody));

    assert.strictEqual(PAYMENT_WEBHOOK_BODY_LIMIT_BYTES, 1024 * 1024);
    const huge = Buffer.alloc(1024 * 1024 + 1, 0x61);
    const hugeResponse = await fetch(url, { method: 'POST', body: huge });
    assert.strictEqual(hugeResponse.status, 413);

    console.log('payment webhook guard tests passed');
  } catch (err) {
    console.error(err);
    process.exitCode = 1;
  } finally {
    server.close();
  }
});
