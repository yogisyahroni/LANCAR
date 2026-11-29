import type { Metadata } from 'next';
import Link from 'next/link';
import { WifiOff } from 'lucide-react';

export const metadata: Metadata = {
  title: 'Offline - TEMBUS',
  description: 'Halaman cadangan saat koneksi internet terputus.',
};

export default function OfflinePage() {
  return (
    <main className="flex min-h-screen flex-col items-center justify-center gap-4 bg-background px-6 py-16 text-center text-foreground">
      <WifiOff className="h-12 w-12 text-warning" aria-hidden="true" />
      <h1 className="text-xl font-semibold">Anda sedang offline</h1>
      <p className="max-w-md text-sm text-muted-foreground">
        Halaman ini dimuat dari cache. Pesan chat yang Anda kirim akan disimpan dan dikirim otomatis
        setelah koneksi kembali. Data pelacakan terakhir tetap dapat dilihat.
      </p>
      <Link
        href="/orders"
        className="inline-flex min-h-11 items-center justify-center rounded-xl bg-primary px-5 py-2.5 text-sm font-semibold text-on-primary transition-colors hover:bg-primary/90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus-ring"
      >
        Coba buka order
      </Link>
    </main>
  );
}
