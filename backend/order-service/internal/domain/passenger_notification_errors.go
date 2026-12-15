package domain

import "errors"

// F6: kosakata kegagalan untuk pemberitahuan penumpang.
//
// Error ini tinggal di domain karena dua lapisan yang berbeda harus sepakat
// tentangnya: penyalur kanal (infrastructure) melaporkannya, dan aturan
// pemberitahuan (service) memutuskan apa artinya. Kalau masing-masing paket
// mendefinisikan error sendiri, `errors.Is` tidak akan pernah cocok dan "penumpang
// tidak punya akun" akan terbaca sebagai kegagalan biasa — persis kesalahan yang
// menghasilkan laporan palsu bahwa penumpang sudah diberi tahu.

var (
	// ErrNotifierUnavailable menandakan kanal pemberitahuan belum dikonfigurasi.
	// Ini soal wiring, bukan soal jaringan: pengiriman tidak pernah dicoba.
	ErrNotifierUnavailable = errors.New("passenger notification channel is not configured")

	// ErrPassengerNoAccount menandakan penumpang tidak punya akun, sehingga tidak
	// ada tujuan pemberitahuan.
	//
	// Ini keadaan yang SAH, bukan kegagalan: penumpang yang tidak membuka aplikasi
	// justru inti fitur memesan untuk orang lain. Yang tidak boleh terjadi adalah
	// melaporkannya sebagai "sudah diberi tahu".
	ErrPassengerNoAccount = errors.New("passenger has no account to notify")

	// ErrNoNotificationChannel menandakan tidak ada satu pun kanal yang berhasil
	// menyampaikan pemberitahuan. Pemanggil tidak boleh menandai penumpang sudah
	// diberi tahu ketika ini terjadi.
	ErrNoNotificationChannel = errors.New("no notification channel delivered the message")
)
