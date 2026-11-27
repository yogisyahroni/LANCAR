import crypto from 'crypto';
import fs from 'fs';
import os from 'os';
import path from 'path';
import sharp from 'sharp';
import { ensureDerivative } from './uploads.controller';

describe('ensureDerivative', () => {
  let dir: string;

  beforeEach(() => {
    dir = fs.mkdtempSync(path.join(os.tmpdir(), 'tembus-derivative-'));
  });

  afterEach(() => {
    // libvips can still hold a handle on a freshly written file on Windows.
    try {
      fs.rmSync(dir, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 });
    } catch {
      // Left for OS temp cleanup; never fail the assertion on this.
    }
  });

  it('writes a narrower WebP variant once and reuses it afterwards', async () => {
    const original = path.join(dir, 'proof.webp');
    const raw = crypto.randomBytes(1600 * 1200 * 3);
    await sharp(raw, { raw: { width: 1600, height: 1200, channels: 3 } })
      .webp({ quality: 90 })
      .toFile(original);

    const derivative = await ensureDerivative(original, 320);
    expect(derivative).toBe(path.join(dir, 'proof.w320.webp'));
    expect(fs.existsSync(derivative as string)).toBe(true);
    expect((await sharp(derivative as string).metadata()).width).toBe(320);

    const firstWrite = fs.statSync(derivative as string).mtimeMs;
    expect(await ensureDerivative(original, 320)).toBe(derivative);
    expect(fs.statSync(derivative as string).mtimeMs).toBe(firstWrite);
  });

  it('leaves non-WebP files and images already narrower than the request alone', async () => {
    const png = path.join(dir, 'proof.png');
    await sharp({ create: { width: 800, height: 600, channels: 3, background: '#336699' } })
      .png()
      .toFile(png);
    expect(await ensureDerivative(png, 320)).toBeNull();

    const small = path.join(dir, 'small.webp');
    await sharp({ create: { width: 200, height: 150, channels: 3, background: '#336699' } })
      .webp()
      .toFile(small);
    expect(await ensureDerivative(small, 320)).toBeNull();
  });
});
