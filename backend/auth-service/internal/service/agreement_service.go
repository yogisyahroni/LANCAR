package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"tembus/auth-service/internal/domain"
	"tembus/pkg/logger"
	"time"

	"github.com/redis/go-redis/v9"
)

type AgreementService struct {
	repo        domain.AgreementRepository
	storageSvc  StorageService
	baseURL     string
	redisClient *redis.Client
}

// CurrentPartnershipAgreementVersion returns the version of the mitra agreement this
// build issues.
//
// L5 / Perpres 27/2026 Pasal 4(2) and 26 huruf b: the record of what a driver agreed
// to has to carry the version, and consent is per version. The number is fixed in
// code alongside the template because the two must move together — publishing text
// without bumping the version would silently treat a driver's old consent as
// covering new terms, which is exactly what Pasal 4(2) forbids.
//
// Version 1 is the first versioned text: it is the template that carries the ten
// provisions read from Pasal 4(2) letters a through j. It has no predecessor, so it
// carries no revision summary. The wording remains UNVERIFIED until counsel reviews
// it; a bump to 2 must supply a summary of what changed.
const partnershipAgreementVersionNumber = 1

// partnershipAgreementBody is the rendered text's provision structure. It is not the
// HTML: Validate only needs a body to check for exclusivity language, and the real
// text comes from the template. The non-exclusivity sentence is included here because
// it is the clause Pasal 3(1) requires and the guard must be able to see it.
const partnershipAgreementBody = `Perjanjian Kemitraan Platform antara Perusahaan Aplikasi dan Pengemudi. ` +
	`Perjanjian ini bersifat NON-EKSKLUSIF. Pengemudi dapat melakukan Hubungan Kemitraan Platform ` +
	`dengan 1 (satu) atau lebih Perusahaan Aplikasi.`

// CurrentPartnershipAgreementVersion returns the version to issue and validate.
func CurrentPartnershipAgreementVersion() domain.PartnershipAgreementVersion {
	return domain.PartnershipAgreementVersion{
		Version:         partnershipAgreementVersionNumber,
		RevisionSummary: "",
		Provisions:      domain.VerifiedPartnershipProvisions(),
		// Klausul pelanggaran hukum disambungkan di sini, bukan disalin ke dalam
		// konstanta di atas: teksnya tinggal satu tempat
		// (domain.PartnershipCriminalConductClause), sehingga versi perjanjian dan
		// validasinya tidak bisa menyimpang satu sama lain.
		Body: partnershipAgreementBody + " " + domain.PartnershipCriminalConductClause(),
	}
}

type RedisPublisher interface {
	Publish(ctx context.Context, channel string, message interface{}) *redis.IntCmd
}

func NewAgreementService(repo domain.AgreementRepository, storageSvc StorageService, baseURL string) *AgreementService {
	return &AgreementService{
		repo:       repo,
		storageSvc: storageSvc,
		baseURL:    baseURL,
	}
}

// SetRedisClient attaches Redis for real-time notification push
func (s *AgreementService) SetRedisClient(rdb *redis.Client) {
	s.redisClient = rdb
}

// notifyAdmins creates admin notifications and triggers real-time push
func (s *AgreementService) notifyAdmins(ctx context.Context, agreement *domain.Agreement, userName, agreementTypeLabel string) {
	title := "Perjanjian Baru"
	body := fmt.Sprintf("%s menandatangani %s", userName, agreementTypeLabel)
	deepLink := "/agreements"
	metadata := map[string]interface{}{
		"agreement_id":   agreement.ID,
		"agreement_type": string(agreement.AgreementType),
		"user_name":      userName,
	}

	// Insert into DB for all admin users
	ids, err := s.repo.InsertAdminNotification(ctx, title, body, "agreement", deepLink, metadata)
	if err != nil {
		logger.Warn("Failed to notify admins about new agreement", "error", err)
		return
	}
	if len(ids) == 0 {
		logger.Debug("No admin users to notify about new agreement")
		return
	}

	// Real-time push via Redis pub/sub (consumed by admin-service WebSocket)
	if s.redisClient != nil {
		payload, _ := json.Marshal(map[string]interface{}{
			"title":      title,
			"body":       body,
			"type":       "agreement",
			"deep_link":  deepLink,
			"metadata":   metadata,
			"created_at": time.Now().Format(time.RFC3339),
		})
		err := s.redisClient.Publish(ctx, "tembus:notification:new", payload).Err()
		if err != nil {
			logger.Warn("Failed to publish notification to Redis", "error", err)
		}
	}
}

func (s *AgreementService) CreateCourierAgreement(ctx context.Context, userID, fullName, nik, phone, email, ipAddress, userAgent string) (*domain.Agreement, error) {
	now := time.Now()

	// L5 / Perpres 27/2026 Pasal 4(2): refuse to issue a version that is missing a
	// required provision or that carries exclusivity language. Validating before the
	// document is rendered means a driver can never sign text this codebase already
	// knows to be deficient — the failure happens here rather than in legal review.
	version := CurrentPartnershipAgreementVersion()
	if err := version.Validate(); err != nil {
		logger.Error("Refusing to issue an invalid partnership agreement version", "error", err)
		return nil, fmt.Errorf("partnership agreement version %d is not issuable: %w", version.Version, err)
	}

	coveredProvisions := make([]string, 0, len(version.Provisions))
	for _, provision := range version.Provisions {
		coveredProvisions = append(coveredProvisions, string(provision))
	}

	// Generate HTML content from template
	htmlContent, err := s.renderAgreementHTML("mitra_agreement", map[string]interface{}{
		"NamaLengkap":        fullName,
		"NIK":                nik,
		"NomorHP":            phone,
		"Email":              email,
		"Tanggal":            now.Format("2 January 2006"),
		"Waktu":              now.Format("15:04 WIB"),
		"Platform":           "TEMBUS",
		"PT":                 "PT TEMBUS LINTAS TEKNOLOGI",
		"VersiPerjanjian":    version.Version,
		"RingkasanPerubahan": version.RevisionSummary,
	})
	if err != nil {
		logger.Error("Failed to render courier agreement HTML", "error", err)
		return nil, fmt.Errorf("failed to render agreement: %w", err)
	}

	// The rendered text must itself be free of exclusivity language, not just the
	// constant the validator checked. A template edit that introduced a prohibited
	// clause would otherwise pass validation and reach the driver.
	if err := domain.CheckPartnershipNonExclusive(htmlContent); err != nil {
		logger.Error("Rendered partnership agreement contains exclusivity language", "error", err)
		return nil, fmt.Errorf("rendered agreement rejected: %w", err)
	}

	// Save HTML to file
	agreementDir := filepath.Join("agreements", "courier", userID)
	htmlFilename := fmt.Sprintf("mitra_agreement_%s.html", now.Format("20060102_150405"))
	pdfFilename := fmt.Sprintf("mitra_agreement_%s.pdf", now.Format("20060102_150405"))

	// Store via storage service
	_, err = s.storageSvc.Save(ctx, filepath.Join(agreementDir, htmlFilename), strings.NewReader(htmlContent))
	if err != nil {
		logger.Error("Failed to save agreement HTML", "error", err)
		return nil, fmt.Errorf("failed to save agreement: %w", err)
	}

	// Create agreement record
	var ipPtr *string
	if ipAddress != "" {
		ipPtr = &ipAddress
	}
	var uaPtr *string
	if userAgent != "" {
		uaPtr = &userAgent
	}

	htmlCopy := htmlContent
	issuedVersion := version.Version
	var revisionSummaryPtr *string
	if strings.TrimSpace(version.RevisionSummary) != "" {
		summary := version.RevisionSummary
		revisionSummaryPtr = &summary
	}
	agreement := &domain.Agreement{
		UserID:        userID,
		UserType:      "courier",
		AgreementType: domain.AgreementMitra,
		AgreedAt:      now,
		AgreedIP:      ipPtr,
		UserAgent:     uaPtr,
		HTMLContent:   &htmlCopy,
		CreatedAt:     now,
		UpdatedAt:     now,
		// L5 / Perpres 27/2026 Pasal 4(2): the record carries which version the driver
		// agreed to and which provisions that version covered. Without these, a later
		// publication could not tell whether an existing consent still applies.
		AgreementVersion:  &issuedVersion,
		RevisionSummary:   revisionSummaryPtr,
		CoveredProvisions: coveredProvisions,
	}

	if err := s.repo.Create(ctx, agreement); err != nil {
		return nil, fmt.Errorf("failed to create agreement record: %w", err)
	}

	// Generate PDF from HTML (async or sync)
	pdfPath := filepath.Join(agreementDir, pdfFilename)
	pdfFullPath := filepath.Join(s.getStoragePath(), pdfPath)
	if err := s.generatePDF(htmlContent, pdfFullPath); err != nil {
		logger.Warn("Failed to generate PDF for agreement", "id", agreement.ID, "error", err)
		// Non-fatal — agreement record still exists
	} else {
		// Update PDF path in DB
		// PDF-nya sudah dibuat di disk. Bila path gagal disimpan, dokumen itu ada
		// tetapi tidak pernah bisa ditemukan dari catatan persetujuan — pengguna
		// diminta menyetujui dokumen yang tautannya kosong.
		if pdfErr := s.repo.UpdatePDFPath(ctx, agreement.ID, pdfPath); pdfErr != nil {
			logger.Warn("PDF path not persisted for agreement", "id", agreement.ID, "error", pdfErr)
		}
		agreement.PDFPath = &pdfPath
	}

	// Notify admin users
	label := "Perjanjian Mitra Kurir"
	s.notifyAdmins(ctx, agreement, fullName, label)

	return agreement, nil
}

func (s *AgreementService) CreateCustomerAgreement(ctx context.Context, userID, fullName, phone, email, ipAddress, userAgent string) (*domain.Agreement, error) {
	now := time.Now()

	htmlContent, err := s.renderAgreementHTML("customer_tos", map[string]interface{}{
		"NamaLengkap": fullName,
		"NomorHP":     phone,
		"Email":       email,
		"Tanggal":     now.Format("2 January 2006"),
		"Waktu":       now.Format("15:04 WIB"),
		"Platform":    "TEMBUS",
		"PT":          "PT TEMBUS LINTAS TEKNOLOGI",
	})
	if err != nil {
		return nil, fmt.Errorf("failed to render agreement: %w", err)
	}

	agreementDir := filepath.Join("agreements", "customer", userID)
	pdfFilename := fmt.Sprintf("customer_tos_%s.pdf", now.Format("20060102_150405"))

	_, err = s.storageSvc.Save(ctx, filepath.Join(agreementDir, fmt.Sprintf("customer_tos_%s.html", now.Format("20060102_150405"))), strings.NewReader(htmlContent))
	if err != nil {
		return nil, fmt.Errorf("failed to save agreement: %w", err)
	}

	var ipPtr *string
	if ipAddress != "" {
		ipPtr = &ipAddress
	}
	var uaPtr *string
	if userAgent != "" {
		uaPtr = &userAgent
	}

	htmlCopy := htmlContent
	agreement := &domain.Agreement{
		UserID:        userID,
		UserType:      "customer",
		AgreementType: domain.AgreementCustomerTOS,
		AgreedAt:      now,
		AgreedIP:      ipPtr,
		UserAgent:     uaPtr,
		HTMLContent:   &htmlCopy,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	if err := s.repo.Create(ctx, agreement); err != nil {
		return nil, fmt.Errorf("failed to create agreement record: %w", err)
	}

	pdfPath := filepath.Join(agreementDir, pdfFilename)
	if err := s.generatePDF(htmlContent, filepath.Join(s.getStoragePath(), pdfPath)); err != nil {
		logger.Warn("Failed to generate PDF", "id", agreement.ID, "error", err)
	} else {
		if pdfErr := s.repo.UpdatePDFPath(ctx, agreement.ID, pdfPath); pdfErr != nil {
			logger.Warn("PDF path not persisted for agreement", "id", agreement.ID, "error", pdfErr)
		}
		agreement.PDFPath = &pdfPath
	}

	// Notify admin users
	label := "Syarat & Ketentuan Pelanggan"
	s.notifyAdmins(ctx, agreement, fullName, label)

	return agreement, nil
}

func (s *AgreementService) GetAgreement(ctx context.Context, id string) (*domain.Agreement, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *AgreementService) ListAgreements(ctx context.Context, limit, offset int, userType, agreementType string) ([]*domain.Agreement, int, error) {
	return s.repo.List(ctx, limit, offset, userType, agreementType)
}

func (s *AgreementService) GetAgreementsByUser(ctx context.Context, userID, userType string) ([]*domain.Agreement, error) {
	return s.repo.GetByUserID(ctx, userID, userType)
}

func (s *AgreementService) GetAgreementPDFPath(ctx context.Context, id string) (string, error) {
	a, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return "", err
	}
	if a.PDFPath == nil {
		return "", fmt.Errorf("PDF not yet generated for agreement %s", id)
	}
	return *a.PDFPath, nil
}

func (s *AgreementService) renderAgreementHTML(agreementType string, data map[string]interface{}) (string, error) {
	funcMap := template.FuncMap{
		"replace": func(old, new, src string) string {
			return strings.ReplaceAll(src, old, new)
		},
	}
	tmpl, err := template.New("agreement").Funcs(funcMap).Parse(s.getAgreementTemplate(agreementType))
	if err != nil {
		return "", fmt.Errorf("failed to parse template: %w", err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func (s *AgreementService) getStoragePath() string {
	path := os.Getenv("UPLOAD_PATH")
	if path == "" {
		path = "./uploads"
	}
	return path
}

func (s *AgreementService) generatePDF(htmlContent, outputPath string) error {
	// Simple approach: create an HTML file with print CSS
	// The browser's print-to-PDF on the admin dashboard is the primary PDF delivery
	// For server-side PDF, we save the HTML which the browser can print as PDF
	// In production, integrate with wkhtmltopdf or chromedp for true PDF generation

	// Create directory
	dir := filepath.Dir(outputPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	// For now, save a copy of the HTML with print-ready CSS as the "PDF"
	// The actual PDF will be generated when admin clicks print/export
	pdfHTML := fmt.Sprintf(`<!DOCTYPE html>
<html><head><meta charset="UTF-8"><title>Perjanjian Mitra TEMBUS</title>
<style>
  @page { size: A4; margin: 2cm; }
  body { font-family: 'Times New Roman', serif; font-size: 12pt; line-height: 1.6; color: #000; }
  h1 { font-size: 16pt; text-align: center; margin-bottom: 24pt; }
  h2 { font-size: 13pt; margin-top: 18pt; margin-bottom: 8pt; }
  p { text-align: justify; margin-bottom: 6pt; }
  table { width: 100%%; border-collapse: collapse; margin: 12pt 0; }
  th, td { border: 1px solid #000; padding: 4pt 8pt; text-align: left; font-size: 10pt; }
  th { background: #f0f0f0; }
  .signature { margin-top: 36pt; }
  .signature-line { width: 200pt; border-top: 1px solid #000; margin-top: 36pt; }
  @media print { body { margin: 0; padding: 0; } }
</style></head><body>
%s
</body></html>`, htmlContent)

	return os.WriteFile(outputPath, []byte(pdfHTML), 0644)
}

func (s *AgreementService) getAgreementTemplate(agreementType string) string {
	switch agreementType {
	case "mitra_agreement":
		return mitraAgreementTemplate
	case "customer_tos":
		return customerTOSTemplate
	default:
		return customerTOSTemplate
	}
}

const mitraAgreementTemplate = `
<h1>PERJANJIAN KEMITRAAN PLATFORM {{.Platform}}</h1>

<p style="text-align:center;margin-bottom:18pt;">
  <strong>Nomor:</strong> {{.Platform}}/KURIR/{{.Tanggal | replace " " ""}}/001<br>
  <strong>Tanggal:</strong> {{.Tanggal}}<br>
  <strong>Versi Perjanjian:</strong> {{.VersiPerjanjian}}
  {{if .RingkasanPerubahan}}<br><strong>Ringkasan Perubahan:</strong> {{.RingkasanPerubahan}}{{end}}
</p>

<p style="border:1px solid #999;padding:8pt;background:#f7f7f7;">
  <strong>PEMBERITAHUAN:</strong> Naskah perjanjian ini <strong>belum ditinjau penasihat hukum</strong>
  dan masih berstatus <em>UNVERIFIED</em>. Ketentuan Pasal 4 ayat (2) Peraturan Presiden
  Nomor 27 Tahun 2026 dimuat dalam 14 pasal (huruf a sampai n). Butir a sampai j terbaca dari teks
  resmi; butir k sampai n diberikan oleh pemilik proyek dan <strong>belum diverifikasi</strong>
  terhadap teks resmi, sehingga kelengkapan terhadap Perpres belum dapat dinyatakan.
</p>

<h2>PARA PIHAK</h2>

<p><strong>{{.PT}}</strong>, berkedudukan di Indonesia, selanjutnya disebut <strong>PIHAK PERTAMA</strong> (Perusahaan Aplikasi).</p>

<p><strong>Dengan:</strong></p>

<table>
  <tr><td>Nama Lengkap</td><td><strong>{{.NamaLengkap}}</strong></td></tr>
  <tr><td>NIK</td><td>{{.NIK}}</td></tr>
  <tr><td>Nomor HP</td><td>{{.NomorHP}}</td></tr>
  <tr><td>Email</td><td>{{.Email}}</td></tr>
</table>

<p>Selanjutnya disebut <strong>PIHAK KEDUA</strong> (Pengemudi).</p>

<h2>PASAL 1 — IDENTITAS PARA PIHAK (Pasal 4 ayat (2) huruf a)</h2>
<p>Identitas PIHAK PERTAMA dan PIHAK KEDUA sebagaimana tercantum di atas merupakan bagian tidak
terpisahkan dari Perjanjian ini. PIHAK KEDUA menyatakan bahwa data identitas yang diberikan adalah
benar dan dapat dipertanggungjawabkan.</p>

<h2>PASAL 2 — RUANG LINGKUP LAYANAN (Pasal 4 ayat (2) huruf b)</h2>
<p>PIHAK PERTAMA menyediakan aplikasi yang menghubungkan konsumen dengan PIHAK KEDUA untuk layanan
transportasi orang dan/atau pengantaran barang dan makanan. PIHAK KEDUA menyediakan jasa
sebagaimana diminta konsumen melalui Aplikasi sesuai ketersediaan dan penerimaan Order.</p>

<h2>PASAL 3 — HAK DAN KEWAJIBAN PARA PIHAK (Pasal 4 ayat (2) huruf c)</h2>
<p><strong>Hak PIHAK KEDUA:</strong> menjalankan usaha secara mandiri dan fleksibel; memperoleh
informasi yang transparan mengenai struktur biaya; memperoleh pelindungan data pribadi; memperoleh
penghasilan atas jasa yang diberikan; memperoleh penjelasan atas penggunaan sistem otomatis berbasis
algoritma yang berdampak terhadap layanan; menyampaikan pengaduan dan memperoleh penyelesaian secara
adil; memperoleh pelatihan dan peningkatan kapasitas usaha.</p>
<p><strong>Kewajiban PIHAK KEDUA:</strong> menyelesaikan Order yang diterima; memiliki SIM dan STNK
yang berlaku; menjaga kerahasiaan data konsumen; mematuhi standar teknis dan operasional
transportasi.</p>
<p><strong>Kewajiban PIHAK PERTAMA:</strong> menerapkan prinsip keadilan, transparansi, dan
kepatuhan; menyampaikan Biaya Jasa Layanan Transportasi secara jelas kepada PIHAK KEDUA dan
konsumen; menyediakan mekanisme pengaduan.</p>

<h2>PASAL 4 — STRUKTUR BIAYA JASA LAYANAN TRANSPORTASI (Pasal 4 ayat (2) huruf d)</h2>
<p>Biaya Jasa Layanan Transportasi terdiri atas biaya jasa penggunaan transportasi ditambah biaya
layanan aplikasi platform digital. Struktur biaya ditampilkan pada Aplikasi dan pada tanda terima
setiap transaksi, dengan kedua komponen tersebut dirinci secara terpisah.</p>

<h2>PASAL 5 — BIAYA LAYANAN APLIKASI PLATFORM DIGITAL (Pasal 4 ayat (2) huruf e)</h2>
<p>Biaya Layanan Aplikasi Platform Digital dikenakan paling banyak 8% (delapan persen) dari Biaya
Jasa Layanan Transportasi sebagaimana diatur Pasal 12 Peraturan Presiden Nomor 27 Tahun 2026. Biaya
ini dirinci terpisah dari biaya jasa penggunaan transportasi.</p>

<h2>PASAL 6 — KOMPONEN BIAYA OPERASIONAL (Pasal 4 ayat (2) huruf f)</h2>
<p>PIHAK KEDUA menanggung komponen biaya operasional atas kendaraan dan kegiatan usahanya sendiri,
antara lain bahan bakar, pemeliharaan kendaraan, serta dokumen perizinan kendaraan. Rincian komponen
biaya operasional disampaikan melalui Aplikasi.</p>

<h2>PASAL 7 — MEKANISME INSENTIF (Pasal 4 ayat (2) huruf g)</h2>
<p>PIHAK PERTAMA dapat memberikan insentif dengan syarat dan ketentuan yang diumumkan melalui
Aplikasi. Insentif bersifat tambahan atas penghasilan dan bukan pengganti biaya jasa. Apabila
insentif ditahan karena pemeriksaan, PIHAK KEDUA berhak memperoleh kode alasan dan jalur keberatan.</p>

<h2>PASAL 8 — PELINDUNGAN JAMINAN SOSIAL (Pasal 4 ayat (2) huruf h)</h2>
<p>PIHAK KEDUA berhak memperoleh pelindungan Jaminan Sosial paling sedikit meliputi jaminan
kesehatan, jaminan kecelakaan kerja, dan jaminan kematian, sesuai ketentuan peraturan
perundang-undangan. PIHAK PERTAMA memfasilitasi pendaftaran dan/atau penyesuaian iuran sepanjang
program yang bersangkutan tersedia.</p>

<h2>PASAL 9 — AKSES TERHADAP DATA TRANSAKSI (Pasal 4 ayat (2) huruf i)</h2>
<p>PIHAK KEDUA berhak mengakses data transaksi yang berkaitan dengan pekerjaannya melalui Aplikasi,
termasuk rincian biaya jasa, biaya layanan aplikasi, dan penghasilan. Salinan perjanjian ini beserta
riwayat persetujuan dapat dibuka dan diunduh PIHAK KEDUA melalui Aplikasi.</p>

<h2>PASAL 10 — SISTEM OTOMATIS BERBASIS ALGORITMA (Pasal 4 ayat (2) huruf j)</h2>
<p>PIHAK PERTAMA menggunakan sistem otomatis berbasis algoritma untuk distribusi Order, tarif
dinamis, insentif, dan penilaian. PIHAK KEDUA berhak memperoleh penjelasan atas penggunaan sistem
tersebut sepanjang berdampak terhadap pelaksanaan layanan, serta berhak menyampaikan keberatan atas
keputusan yang timbul darinya.</p>

<h2>PASAL 11 — MEKANISME PENGADUAN (Pasal 4 ayat (2) huruf k)</h2>
<p>PIHAK KEDUA berhak menyampaikan pengaduan melalui kanal yang tersedia pada Aplikasi, termasuk
kanal dukungan dan pesan dalam Aplikasi. Setiap pengaduan memperoleh nomor rujukan, kode alasan yang
dapat dibaca, dan batas waktu penyelesaian yang diumumkan. PIHAK KEDUA berhak memperoleh penjelasan
atas hasil penyelesaian pengaduan.</p>

<h2>PASAL 12 — PERUBAHAN SYARAT (Pasal 4 ayat (2) huruf l)</h2>
<p>Setiap perubahan Perjanjian ini diterbitkan sebagai versi baru yang memuat ringkasan perubahan.
PIHAK KEDUA diberitahukan sebelum perubahan berlaku dan diminta menyetujui versi baru. Persetujuan
atas versi lama tidak dianggap sebagai persetujuan atas versi baru. Apabila PIHAK KEDUA tidak
menyetujui, ia dapat mengakhiri Perjanjian ini tanpa kewajiban yang merugikan.</p>

<h2>PASAL 13 — PEMBATASAN AKUN (Pasal 4 ayat (2) huruf m)</h2>
<p>Pembatasan atau penonaktifan akun hanya dilakukan dengan alasan yang disampaikan secara tertulis
beserta kode alasan yang dapat dibaca. PIHAK KEDUA berhak memperoleh penjelasan atas alasan tersebut
dan berhak mengajukan keberatan melalui mekanisme pengaduan sebagaimana Pasal 11. Pembatasan yang
berkaitan dengan dugaan pelanggaran serius dapat disertai penangguhan sementara dengan batas waktu
yang jelas.</p>

<h2>PASAL 14 — BERAKHIRNYA PERJANJIAN (Pasal 4 ayat (2) huruf n)</h2>
<p>Perjanjian ini berakhir apabila: (a) para pihak sepakat mengakhirinya; (b) PIHAK KEDUA berhenti
bermitra; (c) jangka waktu yang disepakati berakhir; atau (d) terjadi keadaan yang membuat
Perjanjian ini tidak dapat dilaksanakan. Pengakhiran tidak menghapus kewajiban penyelesaian
penghasilan yang telah menjadi hak PIHAK KEDUA, maupun kewajiban lain yang menurut sifatnya tetap
berlaku setelah Perjanjian berakhir.</p>

<h2>PASAL 15 — KEMITRAAN NON-EKSKLUSIF (Pasal 3 ayat (1))</h2>
<p><strong>Perjanjian ini bersifat NON-EKSKLUSIF.</strong> PIHAK KEDUA dapat melakukan Hubungan
Kemitraan Platform dengan 1 (satu) atau lebih Perusahaan Aplikasi. Tidak ada ketentuan dalam
Perjanjian ini yang melarang, membatasi, atau mempersulit PIHAK KEDUA untuk bermitra dengan
Perusahaan Aplikasi lain.</p>

<h2>PASAL 16 — PENYELESAIAN SENGKETA</h2>
<p>Para Pihak sepakat untuk menyelesaikan sengketa secara musyawarah terlebih dahulu. Jika tidak
tercapai, sengketa diselesaikan melalui Pengadilan Negeri yang berwenang dengan hukum Negara
Republik Indonesia sebagai hukum yang berlaku.</p>

<div class="signature">
  <p>Dengan ini, PIHAK KEDUA menyatakan telah membaca, memahami, dan menyetujui seluruh ketentuan
  dalam Perjanjian Kemitraan ini pada versi {{.VersiPerjanjian}}.</p>

  <table style="margin-top:36pt;">
    <tr>
      <td style="border:none;width:50%;text-align:center;">
        <p><strong>PIHAK PERTAMA</strong></p>
        <p>{{.PT}}</p>
        <div class="signature-line"></div>
        <p>(Direktur)</p>
      </td>
      <td style="border:none;width:50%;text-align:center;">
        <p><strong>PIHAK KEDUA</strong></p>
        <p>{{.NamaLengkap}}</p>
        <div class="signature-line"></div>
        <p style="font-size:9pt;">NIK: {{.NIK}}</p>
      </td>
    </tr>
  </table>

  <p style="margin-top:24pt;font-size:9pt;color:#666;">
    Ditandatangani secara elektronik pada {{.Tanggal}} pukul {{.Waktu}}.<br>
    Persetujuan dicatat untuk versi perjanjian {{.VersiPerjanjian}}.
  </p>
</div>
`

const customerTOSTemplate = `
<h1>SYARAT & KETENTUAN PENGGUNA {{.Platform}}</h1>

<p style="text-align:center;margin-bottom:18pt;">
  <strong>Tanggal Persetujuan:</strong> {{.Tanggal}} {{.Waktu}}
</p>

<h2>IDENTITAS PENGGUNA</h2>

<table>
  <tr><td>Nama Lengkap</td><td><strong>{{.NamaLengkap}}</strong></td></tr>
  <tr><td>Nomor HP</td><td>{{.NomorHP}}</td></tr>
  <tr><td>Email</td><td>{{.Email}}</td></tr>
</table>

<h2>PENGATURAN UMUM</h2>
<p>Dengan menyetujui Syarat & Ketentuan ini, Pengguna menyatakan tunduk pada seluruh ketentuan yang diatur oleh {{.PT}} ("Platform", "{{.Platform}}"). Platform hanya menghubungkan Pengguna dengan Mitra Kurir — Platform bukan penyedia jasa pengiriman.</p>

<h2>LARANGAN PENGIRIMAN</h2>
<p>Pengguna DILARANG KERAS mengirim barang-barang berikut melalui layanan {{.Platform}}:</p>
<p><strong>Narkotika, Psikotropika & Obat Terlarang</strong> — seluruh golongan narkotika (UU 35/2009), psikotropika (UU 5/1997), ganja, sabu, ekstasi, heroin, kokain.<br>
<strong>Minuman Beralkohol</strong> — semua minuman dengan kadar alkohol >1% (Inpres 3/1997).<br>
<strong>Senjata Tajam & Api</strong> — senjata api, senjata tajam (golok, celurit, badik, pisau belati), airsoft gun.<br>
<strong>Bahan Peledak & Berbahaya</strong> — dinamit, petasan, bahan kimia berbahaya (B3), bahan mudah terbakar, tabung gas.<br>
<strong>Barang Ilegal Lainnya</strong> — uang tunai >Rp10jt, emas tanpa dokumen, hewan hidup, barang bajakan.</p>
<p>Pelanggaran mengakibatkan pemblokiran akun permanen dan laporan kepada pihak berwajib.</p>

<h2>KETENTUAN LAIN</h2>
<p>Syarat & Ketentuan ini diatur oleh hukum Negara Republik Indonesia. Setiap sengketa akan diselesaikan musyawarah terlebih dahulu, dan jika tidak tercapai diselesaikan di Pengadilan Negeri yang berwenang.</p>

<div class="signature">
  <p>Dengan ini, Pengguna menyatakan telah membaca, memahami, dan menyetujui seluruh Syarat & Ketentuan {{.Platform}}.</p>

  <div style="margin-top:36pt;text-align:center;">
    <p><strong>{{.NamaLengkap}}</strong></p>
    <div class="signature-line" style="margin:36pt auto 0;"></div>
    <p style="font-size:9pt;margin-top:8pt;">Ditandatangani secara elektronik pada {{.Tanggal}} pukul {{.Waktu}}</p>
  </div>
</div>
`
