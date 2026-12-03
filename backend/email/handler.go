package email

import (
	"errors"
	"fmt"
	"html"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/resend/resend-go/v4"
	"gorm.io/gorm"

	"semtik.id/backend/model"
)

const (
	defaultFrom         = "SEMTIK Admin <admin@semtik.id>"
	defaultEventName    = "SEMTIK"
	defaultGroupContact = "Narahubung Panitia SEMTIK"
	emailSubject       = "QR Code Presensi SEMTIK"
	onlineEmailSubject = "Informasi Link Live Streaming YouTube SEMTIK"
	groupEmailSubject  = "Informasi Grup WhatsApp Peserta SEMTIK"
	batchLimit         = 100
)

type Handler struct {
	db           *gorm.DB
	client       *resend.Client
	from         string
	waGroupURL   string
	eventName    string
	groupContact string
	youtubeURL   string
}

func NewHandler(db *gorm.DB, client *resend.Client, from, waGroupURL, eventName, groupContact, youtubeURL string) *Handler {
	if from == "" {
		from = defaultFrom
	}
	if eventName == "" {
		eventName = defaultEventName
	}
	if groupContact == "" {
		groupContact = defaultGroupContact
	}
	return &Handler{
		db:           db,
		client:       client,
		from:         from,
		waGroupURL:   strings.TrimSpace(waGroupURL),
		eventName:    strings.TrimSpace(eventName),
		groupContact: strings.TrimSpace(groupContact),
		youtubeURL:   strings.TrimSpace(youtubeURL),
	}
}

func NewClient(apiKey string) *resend.Client {
	return resend.NewClient(apiKey)
}

type recipient struct {
	Nama           string
	Email          string
	QRCode         string
	JenisKehadiran string
}

func (h *Handler) participantInfo(email string) (string, string, error) {
	var mahasiswa model.PesertaMahasiswa
	err := h.db.Where("email = ?", email).First(&mahasiswa).Error
	if err == nil {
		return mahasiswa.Nama, mahasiswa.JenisKehadiran, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", "", err
	}

	var umkm model.PesertaUMKM
	err = h.db.Where("email = ?", email).First(&umkm).Error
	if err == nil {
		return umkm.Nama, umkm.JenisKehadiran, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", "", nil
	}
	return "", "", err
}

func (h *Handler) participantName(email string) (string, error) {
	nama, _, err := h.participantInfo(email)
	return nama, err
}

func (h *Handler) participants() ([]recipient, error) {
	var mahasiswa []model.PesertaMahasiswa
	if err := h.db.Where("is_email_sent = ?", false).Find(&mahasiswa).Error; err != nil {
		return nil, err
	}

	participants := make([]recipient, 0, len(mahasiswa))
	for _, p := range mahasiswa {
		participants = append(participants, recipient{
			Nama:           p.Nama,
			Email:          p.Email,
			QRCode:         p.QRCode,
			JenisKehadiran: p.JenisKehadiran,
		})
	}
	return participants, nil
}

func (h *Handler) Send(c *gin.Context) {
	if h.client == nil || h.client.ApiKey == "" {
		fail(c, http.StatusInternalServerError, "RESEND_API_KEY is not configured in worker environment")
		return
	}

	var body struct {
		Email  string `json:"email"`
		QRCode string `json:"qrCode"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, http.StatusBadRequest, "Invalid request body")
		return
	}

	to := strings.TrimSpace(body.Email)
	qrCode := strings.TrimSpace(body.QRCode)
	if to == "" || qrCode == "" {
		fail(c, http.StatusBadRequest, "Email and qrCode are required")
		return
	}

	nama, jenisKehadiran, err := h.participantInfo(to)
	if err != nil {
		fail(c, http.StatusInternalServerError, "Internal server error")
		return
	}
	if nama == "" {
		nama = "Peserta"
	}

	subject, htmlBody := h.buildAttendanceEmail(nama, qrCode, jenisKehadiran)
	params := &resend.SendEmailRequest{
		From:    h.from,
		To:      []string{to},
		Subject: subject,
		Html:    htmlBody,
	}

	sent, err := h.client.Emails.SendWithContext(c.Request.Context(), params)
	if err != nil {
		log.Printf("email: failed to send email to %s: %v", to, err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": fmt.Sprintf("Gagal mengirim email: %v", err),
		})
		return
	}

	h.markSent([]string{to})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Email sent successfully",
		"data":    sent,
	})
}

func (h *Handler) SendAll(c *gin.Context) {
	if h.client == nil || h.client.ApiKey == "" {
		fail(c, http.StatusInternalServerError, "RESEND_API_KEY is not configured in worker environment")
		return
	}

	participants, err := h.participants()
	if err != nil {
		fail(c, http.StatusInternalServerError, "Internal server error")
		return
	}
	if len(participants) == 0 {
		c.JSON(http.StatusOK, gin.H{"success": true, "message": "Semua peserta sudah menerima email."})
		return
	}

	var allResponses []resend.SendEmailResponse
	sentEmails := make([]string, 0, len(participants))

	for start := 0; start < len(participants); start += batchLimit {
		end := min(start+batchLimit, len(participants))
		chunk := participants[start:end]

		batchParams := make([]*resend.SendEmailRequest, len(chunk))
		chunkEmails := make([]string, len(chunk))
		for i, p := range chunk {
			subject, htmlBody := h.buildAttendanceEmail(p.Nama, p.QRCode, p.JenisKehadiran)
			batchParams[i] = &resend.SendEmailRequest{
				From:    h.from,
				To:      []string{p.Email},
				Subject: subject,
				Html:    htmlBody,
			}
			chunkEmails[i] = p.Email
		}

		batchResp, err := h.client.Batch.SendWithContext(c.Request.Context(), batchParams)
		if err != nil {
			log.Printf("email: batch send failed at chunk %d-%d: %v", start, end, err)
			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": fmt.Sprintf("Gagal mengirim email batch: %v", err),
			})
			return
		}

		h.markSent(chunkEmails)
		allResponses = append(allResponses, batchResp.Data...)
		sentEmails = append(sentEmails, chunkEmails...)
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": fmt.Sprintf("Emails sent successfully to %d participants", len(sentEmails)),
		"data":    allResponses,
	})
}

func (h *Handler) markSent(emails []string) {
	if len(emails) == 0 {
		return
	}
	now := time.Now()
	if err := h.db.Model(&model.PesertaMahasiswa{}).
		Where("email IN ?", emails).
		Updates(map[string]any{"is_email_sent": true, "email_sent_at": now}).Error; err != nil {
		log.Printf("email: failed to update sent status: %v", err)
	}
}

func (h *Handler) markGroupSent(emails []string) {
	if len(emails) == 0 {
		return
	}
	now := time.Now()
	updates := map[string]any{"is_group_email_sent": true, "group_email_sent_at": now}
	if err := h.db.Model(&model.PesertaMahasiswa{}).Where("email IN ?", emails).Updates(updates).Error; err != nil {
		log.Printf("email: failed to update mahasiswa group sent status: %v", err)
	}
	if err := h.db.Model(&model.PesertaUMKM{}).Where("email IN ?", emails).Updates(updates).Error; err != nil {
		log.Printf("email: failed to update umkm group sent status: %v", err)
	}
}

func (h *Handler) groupRecipients(target string) ([]recipient, error) {
	var recipients []recipient

	if target == "semua" || target == "mahasiswa" {
		var mahasiswa []model.PesertaMahasiswa
		if err := h.db.Where("is_group_email_sent = ? AND email <> ''", false).Find(&mahasiswa).Error; err != nil {
			return nil, err
		}
		for _, p := range mahasiswa {
			recipients = append(recipients, recipient{Nama: p.Nama, Email: p.Email})
		}
	}

	if target == "semua" || target == "umkm" {
		var umkm []model.PesertaUMKM
		if err := h.db.Where("is_group_email_sent = ? AND email <> ''", false).Find(&umkm).Error; err != nil {
			return nil, err
		}
		for _, p := range umkm {
			recipients = append(recipients, recipient{Nama: p.Nama, Email: p.Email})
		}
	}

	return recipients, nil
}

func (h *Handler) SendGroup(c *gin.Context) {
	if h.client == nil || h.client.ApiKey == "" {
		fail(c, http.StatusInternalServerError, "RESEND_API_KEY is not configured in worker environment")
		return
	}
	if !isValidHTTPURL(h.waGroupURL) {
		fail(c, http.StatusInternalServerError, "WHATSAPP_GROUP_URL is not configured or invalid in worker environment")
		return
	}

	var body struct {
		Email string `json:"email"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, http.StatusBadRequest, "Invalid request body")
		return
	}

	to := strings.TrimSpace(body.Email)
	if to == "" {
		fail(c, http.StatusBadRequest, "Email is required")
		return
	}

	nama, err := h.participantName(to)
	if err != nil {
		fail(c, http.StatusInternalServerError, "Internal server error")
		return
	}
	if nama == "" {
		nama = "Peserta"
	}

	params := &resend.SendEmailRequest{
		From:    h.from,
		To:      []string{to},
		Subject: groupEmailSubject,
		Html:    groupEmailHTML(nama, h.eventName, h.waGroupURL, h.groupContact),
	}

	sent, err := h.client.Emails.SendWithContext(c.Request.Context(), params)
	if err != nil {
		log.Printf("email: failed to send group email to %s: %v", to, err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": fmt.Sprintf("Gagal mengirim email grup: %v", err),
		})
		return
	}

	h.markGroupSent([]string{to})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Email grup berhasil dikirim",
		"data":    sent,
	})
}

func (h *Handler) SendGroupAll(c *gin.Context) {
	if h.client == nil || h.client.ApiKey == "" {
		fail(c, http.StatusInternalServerError, "RESEND_API_KEY is not configured in worker environment")
		return
	}
	if !isValidHTTPURL(h.waGroupURL) {
		fail(c, http.StatusInternalServerError, "WHATSAPP_GROUP_URL is not configured or invalid in worker environment")
		return
	}

	var body struct {
		Target string `json:"target"`
	}
	_ = c.ShouldBindJSON(&body)

	target := strings.ToLower(strings.TrimSpace(body.Target))
	if target == "" {
		target = "semua"
	}
	if target != "semua" && target != "mahasiswa" && target != "umkm" {
		fail(c, http.StatusBadRequest, "Target harus semua, mahasiswa, atau umkm")
		return
	}

	recipients, err := h.groupRecipients(target)
	if err != nil {
		fail(c, http.StatusInternalServerError, "Internal server error")
		return
	}
	if len(recipients) == 0 {
		c.JSON(http.StatusOK, gin.H{"success": true, "message": "Semua peserta sudah menerima email grup."})
		return
	}

	var allResponses []resend.SendEmailResponse
	sentEmails := make([]string, 0, len(recipients))

	for start := 0; start < len(recipients); start += batchLimit {
		end := min(start+batchLimit, len(recipients))
		chunk := recipients[start:end]

		batchParams := make([]*resend.SendEmailRequest, len(chunk))
		chunkEmails := make([]string, len(chunk))
		for i, p := range chunk {
			batchParams[i] = &resend.SendEmailRequest{
				From:    h.from,
				To:      []string{p.Email},
				Subject: groupEmailSubject,
				Html:    groupEmailHTML(p.Nama, h.eventName, h.waGroupURL, h.groupContact),
			}
			chunkEmails[i] = p.Email
		}

		batchResp, err := h.client.Batch.SendWithContext(c.Request.Context(), batchParams)
		if err != nil {
			log.Printf("email: group batch send failed at chunk %d-%d: %v", start, end, err)
			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": fmt.Sprintf("Gagal mengirim email grup batch: %v", err),
			})
			return
		}

		h.markGroupSent(chunkEmails)
		allResponses = append(allResponses, batchResp.Data...)
		sentEmails = append(sentEmails, chunkEmails...)
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": fmt.Sprintf("Email grup berhasil dikirim ke %d peserta", len(sentEmails)),
		"data":    allResponses,
	})
}

func isValidHTTPURL(raw string) bool {
	u, err := url.ParseRequestURI(raw)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func groupEmailHTML(nama, eventName, whatsappURL, contact string) string {
	nama = html.EscapeString(nama)
	eventName = html.EscapeString(eventName)
	safeURL := html.EscapeString(whatsappURL)
	contact = html.EscapeString(contact)
	return fmt.Sprintf(`
      <div style="font-family: 'Segoe UI', Arial, sans-serif; max-width: 540px; margin: 0 auto; padding: 32px 24px; background: #ffffff; color: #1f2937; line-height: 1.6; font-size: 14px;">
        <p style="margin: 0 0 16px;">Halo <strong>%s</strong>,</p>
        <p style="margin: 0 0 16px;">Terima kasih telah mendaftar sebagai peserta <strong>%s</strong>.</p>
        <p style="margin: 0 0 20px;">Untuk memudahkan koordinasi, pembagian informasi terbaru, serta materi terkait kegiatan, silakan bergabung ke grup peserta melalui tautan berikut:</p>
        <div style="padding: 20px; background: #f9fafb; border-radius: 12px; border: 1px solid #e5e7eb; text-align: center; margin-bottom: 20px;">
          <p style="margin: 0 0 12px; font-size: 13px; color: #374151; font-weight: 600;">Tautan Grup</p>
          <a href="%s" style="display: inline-block; background: #16a34a; color: #ffffff; text-decoration: none; font-weight: 600; font-size: 14px; padding: 12px 24px; border-radius: 8px;">
            Gabung Grup WhatsApp
          </a>
          <p style="color: #6b7280; font-size: 12px; margin: 12px 0 0; word-break: break-all;">%s</p>
        </div>
        <p style="margin: 0 0 16px;">Setelah bergabung, mohon pastikan Anda membaca informasi yang disematkan pada deskripsi grup.</p>
        <p style="margin: 0 0 16px;">Jika mengalami kendala saat bergabung atau memiliki pertanyaan lebih lanjut, silakan balas email ini atau hubungi kami melalui %s.</p>
        <p style="margin: 0 0 20px;">Sampai jumpa di kegiatan nanti!</p>
        <p style="margin: 0;">Salam hangat,<br/><strong>Tim Panitia</strong></p>
      </div>
    `, nama, eventName, safeURL, safeURL, contact)
}

func (h *Handler) buildAttendanceEmail(nama, qrCode, jenisKehadiran string) (string, string) {
	if strings.EqualFold(strings.TrimSpace(jenisKehadiran), "online") {
		return onlineEmailSubject, onlineEmailHTML(nama, h.youtubeURL)
	}
	return emailSubject, qrEmailHTML(nama, qrCode)
}

func onlineEmailHTML(nama, youtubeURL string) string {
	nama = html.EscapeString(nama)
	linkBlock := `<p style="font-size: 14px; font-weight: 600; color: #374151; margin: 0;">Link YouTube akan menyusul dan diinformasikan kembali.</p>`
	if isValidHTTPURL(youtubeURL) {
		safeURL := html.EscapeString(youtubeURL)
		linkBlock = fmt.Sprintf(`
          <a href="%s" style="display: inline-block; background: #dc2626; color: #ffffff; text-decoration: none; font-weight: 600; font-size: 14px; padding: 12px 24px; border-radius: 8px;">
            Tonton Live Streaming YouTube
          </a>
          <p style="color: #6b7280; font-size: 12px; margin: 12px 0 0; word-break: break-all;">%s</p>
        `, safeURL, safeURL)
	}
	return fmt.Sprintf(`
      <div style="font-family: 'Segoe UI', Arial, sans-serif; max-width: 520px; margin: 0 auto; padding: 32px 24px; background: #ffffff;">
        <div style="text-align: center; margin-bottom: 24px;">
          <h2 style="color: #1a1a2e; margin: 0 0 8px;">Halo %s, Selamat Datang di SEMTIK!</h2>
          <p style="color: #6b7280; font-size: 14px; margin: 0;">Anda terdaftar sebagai peserta dengan kehadiran <strong>Online (Daring)</strong>.</p>
        </div>
        <div style="text-align: center; padding: 24px; background: #f9fafb; border-radius: 12px; border: 1px solid #e5e7eb;">
          %s
        </div>
        <p style="text-align: center; color: #6b7280; font-size: 13px; margin-top: 20px;">
          Simpan email ini dan pastikan Anda bergabung tepat waktu saat acara berlangsung.
        </p>
      </div>
    `, nama, linkBlock)
}

func qrImageURL(qrCode string) string {
	return "https://api.qrserver.com/v1/create-qr-code/?size=250x250&data=" + url.QueryEscape(qrCode)
}

func qrEmailHTML(nama, qrCode string) string {
	imageURL := qrImageURL(qrCode)
	nama = html.EscapeString(nama)
	qrCode = html.EscapeString(qrCode)
	return fmt.Sprintf(`
      <div style="font-family: 'Segoe UI', Arial, sans-serif; max-width: 520px; margin: 0 auto; padding: 32px 24px; background: #ffffff;">
        <div style="text-align: center; margin-bottom: 24px;">
          <h2 style="color: #1a1a2e; margin: 0 0 8px;">Halo %s, Selamat Datang di SEMTIK!</h2>
          <p style="color: #6b7280; font-size: 14px; margin: 0;">Berikut adalah QR Code Anda untuk keperluan presensi (Check-in).</p>
        </div>
        <div style="text-align: center; padding: 24px; background: #f9fafb; border-radius: 12px; border: 1px solid #e5e7eb;">
          <img src="%s" alt="QR Code Presensi" width="200" height="200" style="display: block; margin: 0 auto 16px;" />
          <p style="font-size: 13px; font-weight: 600; color: #374151; background: #e5e7eb; padding: 8px 16px; display: inline-block; border-radius: 6px; font-family: monospace; letter-spacing: 1px;">
            %s
          </p>
        </div>
        <p style="text-align: center; color: #6b7280; font-size: 13px; margin-top: 20px;">
          Tunjukkan QR Code ini kepada panitia atau scan melalui sistem presensi kami.
        </p>
      </div>
    `, nama, imageURL, qrCode)
}

func fail(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"success": false, "message": message})
}
