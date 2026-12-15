import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import React from 'react';
import { OrderServiceBadge } from '@/components/orders/OrderServiceBadge';
import I18nProvider from '@/components/i18n/I18nProvider';

// RH-031: web customer hanya perlu TIDAK RUSAK untuk order ride.
//
// Kriteria penerimaannya bukan "web bisa memesan ride" — keputusan 2.20 menunda
// pemesanan lewat web. Yang harus dibuktikan adalah: order ride yang muncul di
// riwayat dan detail tidak memecahkan render, dan layanannya tetap terbaca jelas.
//
// Test presentasi (`orderPresentation.test.ts`) sudah membuktikan PEMETAAN
// kategori. Itu belum cukup: pemetaan yang benar bisa tetap menghasilkan layar
// rusak saat dirender (ikon tak dikenal, label kosong, elemen tak terpasang).
// Test ini merender komponen yang benar-benar dipakai halaman riwayat dan detail
// order, sehingga kegagalan render tertangkap di sini.

function renderBadge(order: Record<string, unknown>) {
  return render(
    <I18nProvider initialLocale="id-ID">
      <OrderServiceBadge {...order} />
    </I18nProvider>,
  );
}

describe('order ride di web customer (RH-031)', () => {
  it('renders a ride order from history without crashing', () => {
    const { container } = renderBadge({
      id: 'order-ride-1',
      model: 'ride_hailing',
      service_category: 'ride_hailing',
      total_price_idr: 18000,
    });

    // Bukti render benar-benar menghasilkan markup, bukan layar kosong.
    expect(container).toBeTruthy();
    expect(container.querySelector('[data-service-badge="true"]')).not.toBeNull();
  });

  it('labels the ride as TEMBUS Ride for the passenger', () => {
    renderBadge({ model: 'ride_hailing', service_category: 'ride_hailing' });

    // Label yang dilihat penumpang di riwayat. Bila kategori ride tidak dikenali,
    // label jatuh ke "Layanan belum teridentifikasi" dan test ini gagal.
    expect(screen.getByText('TEMBUS Ride')).toBeInTheDocument();
    expect(screen.queryByText('Layanan belum teridentifikasi')).toBeNull();
  });

  it('keeps the canonical category authoritative over a legacy model hint', () => {
    // Order ride yang model-nya masih nama lama tetapi kategorinya kanonik harus
    // tetap tampil sebagai ride, bukan jatuh ke label generik.
    renderBadge({ model: 'can_ride', service_category: 'ride_hailing' });
    expect(screen.getByText('TEMBUS Ride')).toBeInTheDocument();
  });

  it('does not offer web booking controls on a ride history entry', () => {
    // Keputusan 2.20: pemesanan lewat web ditunda. Riwayat harus tetap read-only,
    // jadi tidak boleh ada tombol yang mengesankan pemesanan bisa dilakukan.
    renderBadge({ model: 'ride_hailing', service_category: 'ride_hailing' });

    expect(screen.queryByRole('button', { name: /pesan/i })).toBeNull();
    expect(screen.queryByRole('link', { name: /pesan/i })).toBeNull();
  });
});
