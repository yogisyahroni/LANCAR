// Package knowledge is the curated tier-1 support corpus. Every article is
// operator-owned text with a stable id and a public source URL, which is what
// makes citation-checkable answers possible without a vector database.
package knowledge

import (
	"sort"
	"strings"
	"unicode"

	"tembus/support-ai-service/internal/domain"
)

// Article is one curated knowledge base entry.
type Article struct {
	ID          string
	Title       string
	SourceURL   string
	ServiceCode string
	Keywords    []string
	Body        string
}

// Hit is one retrieval result with its normalized relevance score.
type Hit struct {
	Article Article
	Score   float64
}

// Articles is the seed corpus. It is compiled in on purpose: tier-1 policy is
// reviewed text, not a mutable runtime table. Extending the corpus means
// extending this list, which keeps every answer auditable against a release.
var Articles = []Article{
	{
		ID:          "KB-001",
		Title:       "Cara melacak status pesanan",
		SourceURL:   "https://help.tembus.id/kb/status-pesanan",
		ServiceCode: "general",
		Keywords:    []string{"status", "pesanan", "tracking", "lacak", "dimana", "order", "pesan"},
		Body:        "Buka menu Pesanan lalu pilih pesanan aktif. Status menampilkan tahap terakhir yang tercatat: menunggu pembayaran, diproses merchant, mencari kurir, kurir menuju merchant, dalam perjalanan, atau selesai. Status diperbarui dari sistem, jadi tidak perlu menghubungi merchant untuk memastikan.",
	},
	{
		ID:          "KB-002",
		Title:       "Metode pembayaran yang tersedia",
		SourceURL:   "https://help.tembus.id/kb/metode-pembayaran",
		ServiceCode: "payment",
		Keywords:    []string{"pembayaran", "bayar", "metode", "payment", "transfer", "virtual", "account", "ewallet", "cod"},
		Body:        "Pembayaran dapat diselesaikan melalui metode yang tampil pada layar pembayaran untuk kota Anda. Metode dapat berbeda antar wilayah dan antar merchant. Jika metode yang Anda inginkan tidak muncul, periksa kode kota pada alamat pengiriman lalu muat ulang layar pembayaran.",
	},
	{
		ID:          "KB-003",
		Title:       "Kapan pesanan dijemput dan diantar",
		SourceURL:   "https://help.tembus.id/kb/estimasi-pengantaran",
		ServiceCode: "general",
		Keywords:    []string{"estimasi", "eta", "lama", "berapa", "jemput", "antar", "pengantaran", "delivery"},
		Body:        "Estimasi pengantaran dihitung dari waktu merchant menerima pesanan, jarak kurir ke merchant, lalu jarak merchant ke alamat tujuan. Kemacetan, cuaca dan antrean merchant dapat menambah waktu. Estimasi tampil pada halaman pelacakan dan diperbarui selama perjalanan.",
	},
	{
		ID:          "KB-004",
		Title:       "Kebijakan pembatalan pesanan",
		SourceURL:   "https://help.tembus.id/kb/pembatalan-pesanan",
		ServiceCode: "general",
		Keywords:    []string{"batalkan", "batal", "cancel", "pembatalan", "salah", "pesan"},
		Body:        "Pembatalan dapat diajukan selama pesanan belum diproses merchant. Setelah merchant mulai menyiapkan pesanan, pembatalan perlu persetujuan merchant dan dapat dikenakan biaya bahan. Keputusan pembatalan dan pengembalian dana dijalankan oleh agen manusia, bukan oleh asisten otomatis.",
	},
	{
		ID:          "KB-005",
		Title:       "Cara menghubungi agen manusia",
		SourceURL:   "https://help.tembus.id/kb/agen-manusia",
		ServiceCode: "general",
		Keywords:    []string{"agen", "manusia", "customer", "service", "bantuan", "cs", "hubungi", "komplain"},
		Body:        "Jika pertanyaan Anda membutuhkan tindakan pada akun, pembayaran, pengembalian dana, atau laporan keamanan, asisten akan membuat tiket dukungan. Agen manusia menindaklanjuti tiket tersebut pada antrean dukungan resmi dan menghubungi Anda melalui pusat notifikasi.",
	},
	{
		ID:          "KB-006",
		Title:       "Keamanan akun dan kode verifikasi",
		SourceURL:   "https://help.tembus.id/kb/keamanan-akun",
		ServiceCode: "account",
		Keywords:    []string{"akun", "keamanan", "otp", "verifikasi", "password", "sandi", "hack", "dibajak", "login"},
		Body:        "Kode verifikasi bersifat rahasia dan hanya dikirim ke nomor atau email akun Anda. Tim TEMBUS tidak pernah meminta kode verifikasi melalui chat. Jika Anda menerima permintaan kode, hentikan percakapan dan buat tiket keamanan agar agen manusia meninjau akun Anda.",
	},
	{
		ID:          "KB-007",
		Title:       "Cara memakai voucher dan promo",
		SourceURL:   "https://help.tembus.id/kb/voucher-promo",
		ServiceCode: "promo",
		Keywords:    []string{"voucher", "promo", "diskon", "kupon", "potongan", "kode"},
		Body:        "Voucher dapat dipilih pada layar checkout sebelum pembayaran. Syarat minimum belanja, merchant yang berlaku, dan masa berlaku tampil pada detail voucher. Satu pesanan hanya dapat memakai satu voucher kecuali dinyatakan lain pada detail promo.",
	},
	{
		ID:          "KB-008",
		Title:       "Barang kurang atau tidak sesuai",
		SourceURL:   "https://help.tembus.id/kb/barang-tidak-sesuai",
		ServiceCode: "general",
		Keywords:    []string{"kurang", "hilang", "salah", "rusak", "tidak", "sesuai", "barang", "item"},
		Body:        "Simpan foto kemasan dan isi pesanan saat diterima. Laporkan barang kurang, salah, atau rusak melalui tiket dukungan dengan menyertakan nomor pesanan dan foto. Agen manusia memverifikasi laporan dengan merchant sebelum mengambil keputusan pengembalian dana.",
	},
}

func tokenize(value string) []string {
	fields := strings.FieldsFunc(strings.ToLower(value), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	tokens := make([]string, 0, len(fields))
	for _, field := range fields {
		if len([]rune(field)) >= 3 {
			tokens = append(tokens, field)
		}
	}
	return tokens
}

// Retrieve scores the corpus against the customer question. Scoring is a plain
// token match plus a service tag bonus, deliberately simple so the confidence
// number stays explainable in an audit.
func Retrieve(query, serviceCode string, limit int) []Hit {
	tokens := tokenize(query)
	if len(tokens) == 0 || limit <= 0 {
		return nil
	}
	serviceCode = strings.ToLower(strings.TrimSpace(serviceCode))
	seen := map[string]bool{}
	unique := tokens[:0]
	for _, token := range tokens {
		if !seen[token] {
			seen[token] = true
			unique = append(unique, token)
		}
	}
	tokens = unique

	var hits []Hit
	for _, article := range Articles {
		matched := countMatched(tokens, article)
		if matched == 0 {
			continue
		}
		score := 0.75 * (float64(matched) / float64(len(tokens)))
		if article.ServiceCode == serviceCode && serviceCode != "" {
			score += 0.25
		} else if article.ServiceCode == "general" {
			score += 0.10
		}
		if score > 1 {
			score = 1
		}
		hits = append(hits, Hit{Article: article, Score: score})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Score == hits[j].Score {
			return hits[i].Article.ID < hits[j].Article.ID
		}
		return hits[i].Score > hits[j].Score
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

// countMatched counts how many distinct query tokens appear in an article.
func countMatched(tokens []string, article Article) int {
	matched := 0
	for _, token := range tokens {
		for _, keyword := range article.Keywords {
			if strings.Contains(keyword, token) || strings.Contains(token, keyword) {
				matched++
				break
			}
		}
	}
	return matched
}

// Citations projects retrieval hits onto the public citation shape.
func Citations(hits []Hit) []domain.Citation {
	citations := make([]domain.Citation, 0, len(hits))
	for _, hit := range hits {
		citations = append(citations, domain.Citation{
			ArticleID: hit.Article.ID,
			Title:     hit.Article.Title,
			SourceURL: hit.Article.SourceURL,
			Score:     hit.Score,
		})
	}
	return citations
}

// Context renders retrieval hits for a provider call.
func Context(hits []Hit) []domain.ProviderContext {
	context := make([]domain.ProviderContext, 0, len(hits))
	for _, hit := range hits {
		context = append(context, domain.ProviderContext{
			ArticleID: hit.Article.ID,
			Title:     hit.Article.Title,
			Body:      hit.Article.Body,
		})
	}
	return context
}
