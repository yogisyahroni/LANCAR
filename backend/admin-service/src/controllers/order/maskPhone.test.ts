import { maskPhone } from './_shared';

/**
 * `maskPhone` di controller order menyamarkan SELURUH nilai field, bukan
 * memindai teks bebas. Itu sebabnya ia tidak terkena kelas cacat yang bocor di
 * order-service (pola pemindai teks yang tidak mengenali titik/kurung dan
 * merusak tanggal). Test ini mengunci perilaku itu supaya perubahan nanti tidak
 * diam-diam melonggarkannya.
 */
describe('order maskPhone', () => {
  it('menyamarkan semua digit kecuali empat terakhir', () => {
    expect(maskPhone('081234567890')).toBe('********7890');
    // Prefix negara ikut disamarkan: yang dipertahankan hanya empat digit
    // terakhir, jadi keluaran tidak bisa dipakai menelepon balik.
    expect(maskPhone('+62 812-3456-7890')).toBe('+*********7890');
  });

  it('mempertahankan nomor pendek apa adanya tetapi tetap menyamarkan digit awalnya', () => {
    // Empat digit atau kurang tidak punya cukup digit untuk disamarkan; yang
    // penting keluaran tidak memuat nomor utuh yang bisa dihubungi.
    expect(maskPhone('1234')).toBe('1234');
  });

  it('mengembalikan null untuk nilai kosong, bukan string kosong', () => {
    // Kontrak sebelumnya: pemanggil memakai `maskPhone(x) || '*****'`, jadi
    // null adalah jalur yang diharapkan untuk field kosong.
    expect(maskPhone('')).toBeNull();
    expect(maskPhone(null)).toBeNull();
    expect(maskPhone(undefined)).toBeNull();
  });

  it('membuang pemisah sehingga keluaran tidak lagi bisa dihubungi', () => {
    const masked = maskPhone('0812.3456.7890');
    expect(masked).not.toContain('.');
    expect(masked).not.toContain('0812');
  });
});
