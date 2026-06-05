package services

import (
	"book-app/config"
	"bytes"
	"crypto/tls"
	"fmt"
	"html/template"
	"net/smtp"
	"strings"
)

type Mailer struct {
	cfg *config.Config
}

func NewMailer(cfg *config.Config) *Mailer {
	return &Mailer{cfg: cfg}
}

func (m *Mailer) Enabled() bool {
	return strings.TrimSpace(m.cfg.MailHost) != ""
}

// SendPasswordReset delivers an HTML password-reset email.
func (m *Mailer) SendPasswordReset(to, name, resetURL string, ttlMinutes int) error {
	subject := "Password Reset Request"

	textBody := fmt.Sprintf(
		"Hello %s,\n\nReset your password here:\n%s\n\nExpires in %d minutes.\n\nIgnore this email if you didn't request a reset.",
		name, resetURL, ttlMinutes,
	)

	htmlBody, err := renderResetEmail(resetEmailData{Name: name, URL: resetURL, TTL: ttlMinutes})
	if err != nil {
		return fmt.Errorf("failed to render email template: %w", err)
	}

	return m.sendMIME(to, subject, textBody, htmlBody)
}

// Send delivers a plain-text email.
func (m *Mailer) Send(to, subject, body string) error {
	return m.sendMIME(to, subject, body, "")
}

func (m *Mailer) sendMIME(to, subject, textBody, htmlBody string) error {
	if !m.Enabled() {
		return fmt.Errorf("mail is not configured")
	}

	from := fmt.Sprintf("%s <%s>", m.cfg.MailSenderName, m.cfg.MailUsername)
	msg := buildMIMEMessage(from, to, subject, textBody, htmlBody)
	addr := fmt.Sprintf("%s:%s", m.cfg.MailHost, m.cfg.MailPort)
	auth := smtp.PlainAuth("", m.cfg.MailUsername, m.cfg.MailPassword, m.cfg.MailHost)

	conn, err := smtp.Dial(addr)
	if err != nil {
		return fmt.Errorf("failed to connect to smtp server: %w", err)
	}
	defer conn.Close()

	if ok, _ := conn.Extension("STARTTLS"); ok {
		if err := conn.StartTLS(&tls.Config{ServerName: m.cfg.MailHost}); err != nil {
			return fmt.Errorf("failed to start tls: %w", err)
		}
	}

	if err := conn.Auth(auth); err != nil {
		return fmt.Errorf("smtp auth failed: %w", err)
	}
	if err := conn.Mail(m.cfg.MailUsername); err != nil {
		return fmt.Errorf("failed to set sender: %w", err)
	}
	if err := conn.Rcpt(to); err != nil {
		return fmt.Errorf("failed to set recipient: %w", err)
	}

	wc, err := conn.Data()
	if err != nil {
		return fmt.Errorf("failed to open message writer: %w", err)
	}
	if _, err := wc.Write(msg); err != nil {
		_ = wc.Close()
		return fmt.Errorf("failed to write message: %w", err)
	}
	if err := wc.Close(); err != nil {
		return fmt.Errorf("failed to close message writer: %w", err)
	}

	return conn.Quit()
}

const mimeBoundary = "UMS_MIME_BOUNDARY_001"

func buildMIMEMessage(from, to, subject, textBody, htmlBody string) []byte {
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "From: %s\r\n", from)
	fmt.Fprintf(&buf, "To: %s\r\n", to)
	fmt.Fprintf(&buf, "Subject: %s\r\n", subject)
	fmt.Fprintf(&buf, "MIME-Version: 1.0\r\n")

	if htmlBody == "" {
		fmt.Fprintf(&buf, "Content-Type: text/plain; charset=UTF-8\r\n\r\n")
		fmt.Fprintf(&buf, "%s\r\n", textBody)
		return buf.Bytes()
	}

	fmt.Fprintf(&buf, "Content-Type: multipart/alternative; boundary=%s\r\n\r\n", mimeBoundary)

	fmt.Fprintf(&buf, "--%s\r\n", mimeBoundary)
	fmt.Fprintf(&buf, "Content-Type: text/plain; charset=UTF-8\r\n\r\n")
	fmt.Fprintf(&buf, "%s\r\n\r\n", textBody)

	fmt.Fprintf(&buf, "--%s\r\n", mimeBoundary)
	fmt.Fprintf(&buf, "Content-Type: text/html; charset=UTF-8\r\n\r\n")
	fmt.Fprintf(&buf, "%s\r\n\r\n", htmlBody)

	fmt.Fprintf(&buf, "--%s--\r\n", mimeBoundary)
	return buf.Bytes()
}

type resetEmailData struct {
	Name string
	URL  string
	TTL  int
}

var resetEmailTmpl = template.Must(template.New("reset").Parse(`<!DOCTYPE html>
<html>
<body style="margin:0;padding:0;font-family:Arial,sans-serif;background:#f4f4f5">
  <table width="100%" cellpadding="0" cellspacing="0" style="padding:40px 0">
    <tr><td align="center">
      <table width="560" cellpadding="0" cellspacing="0"
             style="background:#fff;border-radius:8px;padding:40px;box-shadow:0 2px 8px rgba(0,0,0,.08)">
        <tr><td style="padding-bottom:24px">
          <h2 style="margin:0;font-size:22px;color:#111827">Password Reset</h2>
        </td></tr>
        <tr><td style="color:#374151;font-size:15px;line-height:1.6;padding-bottom:24px">
          <p style="margin:0 0 12px">Hello {{.Name}},</p>
          <p style="margin:0">Click the button below to reset your password.
             This link expires in <strong>{{.TTL}} minutes</strong>.</p>
        </td></tr>
        <tr><td style="padding-bottom:24px">
          <a href="{{.URL}}"
             style="display:inline-block;background:#4F46E5;color:#fff;padding:12px 28px;
                    border-radius:6px;text-decoration:none;font-size:15px;font-weight:600">
            Reset Password
          </a>
        </td></tr>
        <tr><td style="color:#6B7280;font-size:13px;border-top:1px solid #E5E7EB;padding-top:20px">
          <p style="margin:0 0 8px">If you didn&#39;t request this, you can safely ignore this email.</p>
          <p style="margin:0">Or copy this link: <a href="{{.URL}}" style="color:#4F46E5">{{.URL}}</a></p>
        </td></tr>
      </table>
    </td></tr>
  </table>
</body>
</html>`))

func renderResetEmail(data resetEmailData) (string, error) {
	var buf bytes.Buffer
	if err := resetEmailTmpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}
