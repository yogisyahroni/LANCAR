package service

import "testing"

// setTestJWTSecret menyiapkan JWT_SECRET untuk test yang menerbitkan token.
//
// Nilainya SENGAJA bukan bentuk kredensial: pemindai rahasia (GitLeaks) menandai
// string panjang yang menyerupai API key, dan itu membuat pipeline merah hanya
// karena data uji. Yang dibutuhkan kode produksi hanyalah variabel ini terisi —
// `utils.GenerateToken` menolak bila kosong, tanpa memeriksa panjang atau bentuk.
//
// Dipusatkan di satu tempat supaya tidak ada sembilan salinan yang harus diubah
// setiap kali pemindai memperbarui aturannya.
func setTestJWTSecret(t *testing.T) {
	t.Helper()
	t.Setenv("JWT_SECRET", "unit-test")
}
