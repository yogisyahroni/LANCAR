// Label zona untuk tampilan. Sumber kebenarannya adalah timezone IANA dari
// entitas (financial_context.timezone), bukan zona perangkat pengguna: merchant
// di Makassar yang membuka portal dari laptop bermesin WIB tetap harus melihat
// WITA. Karena itu fungsi ini tidak pernah membaca zona peramban.
const INDONESIAN_ZONE_LABELS: Record<string, string> = {
  'Asia/Jakarta': 'WIB',
  'Asia/Pontianak': 'WIB',
  'Asia/Makassar': 'WITA',
  'Asia/Jayapura': 'WIT',
}

// Mengembalikan label pendek bila dikenali, atau nama IANA apa adanya supaya
// zona yang belum dipetakan tetap tampil jujur, bukan ditebak jadi "WIB".
export function zoneShortLabel(timezone?: string | null): string {
  const zone = (timezone || '').trim()
  if (!zone) return ''
  return INDONESIAN_ZONE_LABELS[zone] || zone
}

// Jam lokal entitas untuk sebuah instant. Bila timezone tidak tersedia, null
// dikembalikan agar pemanggil bisa menampilkan "zona tidak diketahui" alih-alih
// diam-diam memakai zona perangkat.
export function localHourLabel(instant: Date | string | null | undefined, timezone?: string | null): string | null {
  const zone = (timezone || '').trim()
  if (!zone || instant === null || instant === undefined || instant === '') return null
  const date = instant instanceof Date ? instant : new Date(instant)
  if (Number.isNaN(date.getTime())) return null
  try {
    return new Intl.DateTimeFormat('en-GB', {
      timeZone: zone,
      hour: '2-digit',
      minute: '2-digit',
      hour12: false,
    }).format(date)
  } catch {
    // Zona IANA yang tidak dikenali runtime: jangan menebak, kembalikan null.
    return null
  }
}
