import type { MetadataRoute } from 'next';
import { tembusTokens } from '@/lib/generated/tembusTokens';

// PWA manifest colors are consumed by the OS/browser, which cannot resolve CSS
// variables, so they are read from the generated design-token source.
export default function manifest(): MetadataRoute.Manifest {
  return {
    name: 'TEMBUS Customer Portal',
    short_name: 'TEMBUS',
    description: 'Kirim dan lacak paket, pantau kurir, dan kelola order Anda.',
    start_url: '/',
    scope: '/',
    display: 'standalone',
    orientation: 'portrait',
    lang: 'id',
    dir: 'ltr',
    background_color: tembusTokens.themes.light.color.surface,
    theme_color: tembusTokens.themes.light.color.primary,
    icons: [
      { src: '/icons/icon-192.png', sizes: '192x192', type: 'image/png', purpose: 'any' },
      { src: '/icons/icon-512.png', sizes: '512x512', type: 'image/png', purpose: 'any' },
      { src: '/icons/icon-maskable-512.png', sizes: '512x512', type: 'image/png', purpose: 'maskable' },
    ],
  };
}
