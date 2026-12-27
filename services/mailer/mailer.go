package mailer

import (
	"context"
	"crypto/tls"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/VaalaCat/frp-panel/models"
)

var smtpTimeout = 10 * time.Second

const (
	EncryptionSSLTTLS  = "ssl_tls"
	EncryptionStartTLS = "starttls"
	EncryptionNone     = "none"
)

// resolveEncryptionMode 决定 SMTP 连接加密方式，兼容旧的 UseTLS 字段。
func resolveEncryptionMode(cfg models.SmtpConfig) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(cfg.Encryption)) {
	case EncryptionSSLTTLS:
		return EncryptionSSLTTLS, true
	case EncryptionStartTLS:
		return EncryptionStartTLS, false
	case EncryptionNone:
		return EncryptionNone, false
	case "":
		if cfg.UseTLS {
			return EncryptionSSLTTLS, false
		}
		// 旧配置未指定加密方式时保持原有行为：明文连接，服务器支持则升级 STARTTLS。
		return "", false
	default:
		return EncryptionSSLTTLS, true
	}
}

// SendVerificationCode 通过运行时 SMTP 配置发送验证码，保持既有签名。
func SendVerificationCode(ctx context.Context, cfg models.SmtpConfig, to, code string) error {
	subject := "FRP Panel Email Verification Code"
	body := "Your verification code is: " + code + "\r\n"
	return sendMail(ctx, cfg, to, subject, body, false)
}

// SendTestEmail 发送测试邮件，用于系统设置中验证 SMTP 配置。
func SendTestEmail(ctx context.Context, cfg models.SmtpConfig, to string) error {
	subject := "FRP Panel SMTP Test Email"
	body := "This is a test email sent from FRP Panel to verify your SMTP settings.\r\n"
	return sendMail(ctx, cfg, to, subject, body, true)
}

// SendMail 使用运行时 SMTP 配置发送纯文本邮件。
func SendMail(ctx context.Context, cfg models.SmtpConfig, to, subject, body string) error {
	return sendMail(ctx, cfg, to, subject, body, true)
}

// buildMessage 组装纯文本邮件报文：Subject 按 RFC 2047 编码，正文保持 UTF-8。
func buildMessage(to, subject, body string) []byte {
	var msg strings.Builder
	msg.WriteString("To: " + to + "\r\n")
	msg.WriteString("Subject: " + mime.QEncoding.Encode("UTF-8", subject) + "\r\n")
	msg.WriteString("MIME-Version: 1.0\r\n")
	msg.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	msg.WriteString("Content-Transfer-Encoding: 8bit\r\n")
	msg.WriteString("\r\n")
	msg.WriteString(body)
	return []byte(msg.String())
}

func sendMail(ctx context.Context, cfg models.SmtpConfig, to, subject, body string, enforceMode bool) error {
	host := strings.TrimSpace(cfg.Host)
	if host == "" {
		return fmt.Errorf("smtp is not configured")
	}
	to = strings.TrimSpace(to)
	if to == "" {
		return fmt.Errorf("recipient email is required")
	}
	from := strings.TrimSpace(cfg.FromAddress)
	if from == "" {
		return fmt.Errorf("smtp from address is not configured")
	}
	port := cfg.Port
	if port == 0 {
		port = 587
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	mode, implicitTLS := resolveEncryptionMode(cfg)

	dialer := &net.Dialer{Timeout: smtpTimeout}
	var conn net.Conn
	var err error
	if implicitTLS {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(smtpTimeout))

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer client.Close()

	if !implicitTLS {
		ok, _ := client.Extension("STARTTLS")
		switch mode {
		case EncryptionStartTLS:
			if !ok {
				return fmt.Errorf("smtp server does not support STARTTLS")
			}
			if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
				return err
			}
		case EncryptionNone:
			// 明确不加密。
		default:
			if ok || !enforceMode {
				if ok {
					if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
						return err
					}
				}
			}
		}
	}
	if cfg.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", cfg.Username, cfg.Password, host)); err != nil {
			return err
		}
	}
	if err := client.Mail(cfg.FromAddress); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	msg := buildMessage(to, subject, body)
	if _, err := writer.Write(msg); err != nil {
		_ = writer.Close()
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return client.Quit()
}
