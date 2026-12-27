package mailer

import (
	"bufio"
	"context"
	"fmt"
	"mime"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/models"
	"github.com/stretchr/testify/require"
)

func startFakeSMTPServer(t *testing.T) (int, <-chan string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	received := make(chan string, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		reader := bufio.NewReader(conn)
		var body strings.Builder
		inData := false
		_, _ = fmt.Fprintf(conn, "220 test-smtp ESMTP\r\n")
		for {
			line, readErr := reader.ReadString('\n')
			if readErr != nil {
				return
			}
			trimmed := strings.TrimRight(line, "\r\n")
			if inData {
				if trimmed == "." {
					inData = false
					_, _ = fmt.Fprintf(conn, "250 queued\r\n")
					continue
				}
				body.WriteString(trimmed + "\n")
				continue
			}
			switch {
			case strings.HasPrefix(trimmed, "EHLO"), strings.HasPrefix(trimmed, "HELO"):
				_, _ = fmt.Fprintf(conn, "250 test-smtp\r\n")
			case strings.HasPrefix(trimmed, "MAIL FROM"):
				_, _ = fmt.Fprintf(conn, "250 ok\r\n")
			case strings.HasPrefix(trimmed, "RCPT TO"):
				_, _ = fmt.Fprintf(conn, "250 ok\r\n")
			case trimmed == "DATA":
				inData = true
				_, _ = fmt.Fprintf(conn, "354 end with .\r\n")
			case trimmed == "QUIT":
				received <- body.String()
				_, _ = fmt.Fprintf(conn, "221 bye\r\n")
				return
			default:
				_, _ = fmt.Fprintf(conn, "250 ok\r\n")
			}
		}
	}()
	return listener.Addr().(*net.TCPAddr).Port, received
}

func TestSendVerificationCode(t *testing.T) {
	port, received := startFakeSMTPServer(t)
	err := SendVerificationCode(context.Background(), models.SmtpConfig{
		Host: "127.0.0.1", Port: port, FromAddress: "bot@example.com",
	}, "user@example.com", "482910")
	require.NoError(t, err)
	select {
	case msg := <-received:
		require.Contains(t, msg, "482910")
		require.Contains(t, msg, "user@example.com")
		require.Contains(t, msg, "Subject: FRP Panel Email Verification Code\n")
		require.Contains(t, msg, "MIME-Version: 1.0\n")
		require.Contains(t, msg, "Content-Type: text/plain; charset=UTF-8\n")
		require.Contains(t, msg, "Content-Transfer-Encoding: 8bit\n")
	case <-time.After(2 * time.Second):
		t.Fatal("fake smtp server did not receive message")
	}

	// 未配置 SMTP 主机时直接报错，不发起连接。
	err = SendVerificationCode(context.Background(), models.SmtpConfig{}, "user@example.com", "482910")
	require.Error(t, err)
}

func TestBuildMessageRFC2047SubjectAndUTF8Body(t *testing.T) {
	subject := "【FRP Panel】流量已用尽 - 测试隧道"
	body := "隧道「测试隧道」本周期出站用量：1 MB\r\n"
	raw := string(buildMessage("user@example.com", subject, body))
	head, gotBody, ok := strings.Cut(raw, "\r\n\r\n")
	require.True(t, ok)
	require.Equal(t, body, gotBody)
	require.Contains(t, head, "To: user@example.com\r\n")
	require.Contains(t, head, "MIME-Version: 1.0\r\n")
	require.Contains(t, head, "Content-Type: text/plain; charset=UTF-8\r\n")
	require.Contains(t, head, "Content-Transfer-Encoding: 8bit")

	var encodedSubject string
	for _, line := range strings.Split(head, "\r\n") {
		if value, found := strings.CutPrefix(line, "Subject: "); found {
			encodedSubject = value
		}
	}
	require.NotEmpty(t, encodedSubject)
	require.NotContains(t, encodedSubject, "流量")
	for i := 0; i < len(encodedSubject); i++ {
		require.Less(t, encodedSubject[i], byte(128), "subject header must be 7-bit clean")
	}
	decoded, err := new(mime.WordDecoder).DecodeHeader(encodedSubject)
	require.NoError(t, err)
	require.Equal(t, subject, decoded)
}

func TestBuildMessageASCIIKeepsSubjectAndHeaders(t *testing.T) {
	raw := string(buildMessage("user@example.com", "FRP Panel SMTP Test Email", "ASCII body\r\n"))
	require.Contains(t, raw, "Subject: FRP Panel SMTP Test Email\r\n")
	require.Contains(t, raw, "MIME-Version: 1.0\r\n")
	require.Contains(t, raw, "Content-Type: text/plain; charset=UTF-8\r\n")
	require.Contains(t, raw, "Content-Transfer-Encoding: 8bit\r\n")
	require.True(t, strings.HasSuffix(raw, "\r\n\r\nASCII body\r\n"))
}

func TestSendMailEncodesChineseSubjectOverSMTP(t *testing.T) {
	port, received := startFakeSMTPServer(t)
	subject := "【FRP Panel】流量已用尽 - 隧道A"
	body := "中文正文：额度已用尽\r\n"
	err := SendMail(context.Background(), models.SmtpConfig{
		Host: "127.0.0.1", Port: port, FromAddress: "bot@example.com",
	}, "user@example.com", subject, body)
	require.NoError(t, err)
	select {
	case msg := <-received:
		require.Contains(t, msg, "MIME-Version: 1.0\n")
		require.Contains(t, msg, "Content-Type: text/plain; charset=UTF-8\n")
		require.Contains(t, msg, "Content-Transfer-Encoding: 8bit\n")
		require.Contains(t, msg, "中文正文：额度已用尽")
		var encodedSubject string
		for _, line := range strings.Split(msg, "\n") {
			if value, found := strings.CutPrefix(line, "Subject: "); found {
				encodedSubject = value
			}
		}
		require.NotEmpty(t, encodedSubject)
		require.NotContains(t, encodedSubject, "流量")
		for i := 0; i < len(encodedSubject); i++ {
			require.Less(t, encodedSubject[i], byte(128), "subject header must be 7-bit clean")
		}
		decoded, err := new(mime.WordDecoder).DecodeHeader(encodedSubject)
		require.NoError(t, err)
		require.Equal(t, subject, decoded)
	case <-time.After(2 * time.Second):
		t.Fatal("fake smtp server did not receive message")
	}
}

func TestSendVerificationCodeTimesOutOnUnresponsiveServer(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr == nil {
			defer conn.Close()
			<-make(chan struct{}) // 永不返回 SMTP banner，由发送方超时断开。
		}
	}()

	original := smtpTimeout
	smtpTimeout = 150 * time.Millisecond
	t.Cleanup(func() { smtpTimeout = original })

	port := listener.Addr().(*net.TCPAddr).Port
	start := time.Now()
	err = SendVerificationCode(context.Background(), models.SmtpConfig{
		Host: "127.0.0.1", Port: port, FromAddress: "bot@example.com",
	}, "user@example.com", "123456")
	require.Error(t, err)
	require.Less(t, time.Since(start), 2*time.Second)
}
