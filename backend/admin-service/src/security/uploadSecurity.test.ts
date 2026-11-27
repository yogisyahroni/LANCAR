import crypto from 'crypto';
import fs from 'fs';
import os from 'os';
import path from 'path';
import express, { Request, Response } from 'express';
import request from 'supertest';
import sharp from 'sharp';
import { detectUploadMime, saveSecureUploadBuffer, secureUploadSingle } from './uploadSecurity';

const pngBuffer = Buffer.from([
  0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
  0x00, 0x00, 0x00, 0x0d,
]);

// Random pixels: photographic entropy, so a PNG is much larger than the same
// pixels encoded as WebP and the size assertion is meaningful.
const makeNoisyPng = async (width: number, height: number) => {
  const raw = crypto.randomBytes(width * height * 3);
  return sharp(raw, { raw: { width, height, channels: 3 } }).png().toBuffer();
};

const buildUploadApp = (profile: Parameters<typeof secureUploadSingle>[1]) => {
  const app = express();
  app.post(
    '/upload',
    secureUploadSingle('file', profile),
    (req: Request, res: Response) => {
      const file = req.file as Express.Multer.File;
      res.status(201).json({
        detectedMimeType: file.detectedMimeType,
        safeExtension: file.safeExtension,
        size: file.size,
        bytes: file.buffer.toString('base64'),
      });
    }
  );
  return app;
};

describe('uploadSecurity', () => {
  const originalUploadDir = process.env.UPLOAD_PRIVATE_DIR;

  afterEach(() => {
    if (originalUploadDir === undefined) {
      delete process.env.UPLOAD_PRIVATE_DIR;
    } else {
      process.env.UPLOAD_PRIVATE_DIR = originalUploadDir;
    }
  });

  it('detects allowed content by magic bytes instead of trusting the extension', () => {
    expect(detectUploadMime(Buffer.from('MZfake executable'), 'invoice.pdf', 'application/pdf')).toBeNull();
    expect(detectUploadMime(pngBuffer, 'invoice.exe', 'application/octet-stream')).toEqual({
      mimeType: 'image/png',
      extension: '.png',
    });
  });

  it('rejects HTML disguised as CSV', () => {
    const disguisedHtml = Buffer.from('<!doctype html><script>alert(1)</script>');
    expect(detectUploadMime(disguisedHtml, 'orders.csv', 'text/csv')).toBeNull();
  });

  it('writes validated uploads to private storage using server-side filenames', () => {
    const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'tembus-upload-'));
    process.env.UPLOAD_PRIVATE_DIR = tempRoot;

    const file = {
      buffer: pngBuffer,
      detectedMimeType: 'image/png',
      safeExtension: '.png',
      safeFileName: 'server-generated.png',
      originalname: 'attacker.php',
      mimetype: 'application/x-php',
      size: pngBuffer.length,
    } as Express.Multer.File;

    const saved = saveSecureUploadBuffer(file, 'orders');

    expect(saved.fileUrl).toBe('/uploads/orders/server-generated.png');
    expect(saved.absolutePath.startsWith(tempRoot)).toBe(true);
    expect(fs.existsSync(saved.absolutePath)).toBe(true);
    expect(fs.existsSync(path.join(tempRoot, 'attacker.php'))).toBe(false);
  });

  it('re-encodes raster uploads to WebP before they are stored', async () => {
    const original = await makeNoisyPng(1200, 900);

    const response = await request(buildUploadApp('safetyEvidence'))
      .post('/upload')
      .attach('file', original, { filename: 'photo.png', contentType: 'image/png' });

    expect(response.status).toBe(201);
    expect(response.body.detectedMimeType).toBe('image/webp');
    expect(response.body.safeExtension).toBe('.webp');
    expect(response.body.size).toBeLessThan(original.length);

    const stored = Buffer.from(response.body.bytes, 'base64');
    expect(stored.subarray(0, 4).toString('ascii')).toBe('RIFF');
    expect(stored.subarray(8, 12).toString('ascii')).toBe('WEBP');
    expect(detectUploadMime(stored)?.mimeType).toBe('image/webp');

    const metadata = await sharp(stored).metadata();
    expect(metadata.format).toBe('webp');
    expect(metadata.width).toBe(1200);
    expect(metadata.height).toBe(900);
  });

  it('caps image dimensions instead of storing the original resolution', async () => {
    const original = await makeNoisyPng(3000, 1500);

    const response = await request(buildUploadApp('safetyEvidence'))
      .post('/upload')
      .attach('file', original, { filename: 'banner.png', contentType: 'image/png' });

    expect(response.status).toBe(201);
    const metadata = await sharp(Buffer.from(response.body.bytes, 'base64')).metadata();
    expect(metadata.width).toBe(2000);
    expect(metadata.height).toBe(1000);
  });

  it('leaves PDF uploads byte-identical', async () => {
    const pdf = Buffer.from('%PDF-1.4\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n');

    const response = await request(buildUploadApp('courierDocument'))
      .post('/upload')
      .attach('file', pdf, { filename: 'document.pdf', contentType: 'application/pdf' });

    expect(response.status).toBe(201);
    expect(response.body.detectedMimeType).toBe('application/pdf');
    expect(response.body.safeExtension).toBe('.pdf');
    expect(Buffer.from(response.body.bytes, 'base64').equals(pdf)).toBe(true);
  });

  it('rejects image bytes that cannot be decoded', async () => {
    const response = await request(buildUploadApp('profileImage'))
      .post('/upload')
      .attach('file', pngBuffer, { filename: 'broken.png', contentType: 'image/png' });

    expect(response.status).toBe(415);
    expect(response.body.error).toMatch(/could not be decoded/);
  });
});
