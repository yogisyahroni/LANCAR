/**
 * Generates the PWA icons in `public/icons/` from the canonical white wordmark
 * (`tembus-logo-dark.svg`) on the brand green used by `--token-primary`.
 * Run with: node scripts/generate-pwa-icons.cjs
 */
const sharp = require('sharp');
const fs = require('fs');

const LOGO = 'public/tembus-logo-dark.svg';
const BACKGROUND = '#006437';

async function renderLogo(width) {
  return sharp(LOGO, { density: 1200 }).resize({ width }).png().toBuffer();
}

async function main() {
  fs.mkdirSync('public/icons', { recursive: true });

  const base = () =>
    sharp({ create: { width: 512, height: 512, channels: 4, background: BACKGROUND } });

  await base()
    .composite([{ input: await renderLogo(384), gravity: 'center' }])
    .png()
    .toFile('public/icons/icon-512.png');

  await sharp('public/icons/icon-512.png').resize(192, 192).png().toFile('public/icons/icon-192.png');

  await base()
    .composite([{ input: await renderLogo(256), gravity: 'center' }])
    .png()
    .toFile('public/icons/icon-maskable-512.png');

  for (const file of ['icon-192.png', 'icon-512.png', 'icon-maskable-512.png']) {
    const meta = await sharp(`public/icons/${file}`).metadata();
    console.log(file, meta.width, meta.height, meta.format, fs.statSync(`public/icons/${file}`).size);
  }
}

main().catch((error) => {
  console.error(error);
  process.exit(1);
});
