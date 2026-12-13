package mailer

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/models"
	"github.com/stretchr/testify/require"
)

func TestSendVerificationCode(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()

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

	port := listener.Addr().(*net.TCPAddr).Port
	err = SendVerificationCode(context.Background(), models.SmtpConfig{
		Host: "127.0.0.1", Port: port, FromAddress: "bot@example.com",
	}, "user@example.com", "482910")
	require.NoError(t, err)
	select {
	case msg := <-received:
		require.Contains(t, msg, "482910")
		require.Contains(t, msg, "user@example.com")
	case <-time.After(2 * time.Second):
		t.Fatal("fake smtp server did not receive message")
	}

	// 未配置 SMTP 主机时直接报错，不发起连接。
	err = SendVerificationCode(context.Background(), models.SmtpConfig{}, "user@example.com", "482910")
	require.Error(t, err)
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
