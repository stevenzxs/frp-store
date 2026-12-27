package admin

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/crypto/ssh"
)

type sshTarget struct {
	Host     string
	Port     int
	User     string
	Password string
}

// remoteCommandRunner 抽象远端命令执行，便于在单测中替换为 fake SSH 执行器。
type remoteCommandRunner interface {
	Run(ctx context.Context, command string, stdin io.Reader) (string, error)
	Close() error
}

// adminInstallSSHConnector 建立 SSH 连接，测试可替换以避免依赖真实 SSH。
var adminInstallSSHConnector = connectSSH

type sshClientRunner struct {
	client *ssh.Client
}

// synchronizedBuffer 安全承接 x/crypto/ssh 并发写入的 stdout/stderr 拷贝。
// session.Stdout 与 session.Stderr 会由独立 goroutine 并行 io.Copy 到目标 Writer，
// bytes.Buffer 本身不是并发安全的，必须串行化 Write/String。
type synchronizedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *synchronizedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *synchronizedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (r *sshClientRunner) Close() error {
	if r == nil || r.client == nil {
		return nil
	}
	return r.client.Close()
}

func (r *sshClientRunner) Run(ctx context.Context, command string, stdin io.Reader) (string, error) {
	session, err := r.client.NewSession()
	if err != nil {
		return "", fmt.Errorf("创建 SSH 会话失败：%w", err)
	}
	defer session.Close()

	var out synchronizedBuffer
	session.Stdout = &out
	session.Stderr = &out
	if stdin != nil {
		session.Stdin = stdin
	}

	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = session.Close()
		case <-done:
		}
	}()
	runErr := session.Run(command)
	close(done)
	output := out.String()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return output, fmt.Errorf("远端命令执行超时或已取消：%w", ctxErr)
	}
	return output, runErr
}

func connectSSH(ctx context.Context, target sshTarget, timeout time.Duration) (remoteCommandRunner, error) {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	addr := net.JoinHostPort(target.Host, strconv.Itoa(target.Port))
	dialCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	dialer := &net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(dialCtx, "tcp", addr)
	if err != nil {
		return nil, classifySSHDialError(err, target.Host, target.Port)
	}

	deadline := time.Now().Add(timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = conn.SetDeadline(deadline)
	config := &ssh.ClientConfig{
		User:            target.User,
		Auth:            []ssh.AuthMethod{ssh.Password(target.Password)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         timeout,
	}
	clientConn, chans, reqs, err := ssh.NewClientConn(conn, addr, config)
	if err != nil {
		_ = conn.Close()
		return nil, classifySSHHandshakeError(err)
	}
	_ = conn.SetDeadline(time.Time{})
	return &sshClientRunner{client: ssh.NewClient(clientConn, chans, reqs)}, nil
}

func classifySSHDialError(err error, host string, port int) error {
	if err == nil {
		return nil
	}
	var netErr net.Error
	text := strings.ToLower(err.Error())
	switch {
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) ||
		(errors.As(err, &netErr) && netErr.Timeout()) || strings.Contains(text, "i/o timeout"):
		return fmt.Errorf("连接 SSH 超时（%s:%d）", host, port)
	case errors.Is(err, syscall.ECONNREFUSED) || strings.Contains(text, "refused") ||
		strings.Contains(text, "forcibly closed by the remote host"):
		return fmt.Errorf("SSH 连接被拒绝（%s:%d 端口未开放或服务未启动）", host, port)
	case strings.Contains(text, "no such host") || strings.Contains(text, "name or service not known") ||
		strings.Contains(text, "temporary failure in name resolution") || strings.Contains(text, "no address associated"):
		return fmt.Errorf("无法解析节点地址（%s）", host)
	default:
		return fmt.Errorf("SSH 连接失败：%v", err)
	}
}

func classifySSHHandshakeError(err error) error {
	if err == nil {
		return nil
	}
	var netErr net.Error
	text := strings.ToLower(err.Error())
	switch {
	case strings.Contains(text, "unable to authenticate") || strings.Contains(text, "no supported methods remain") ||
		strings.Contains(text, "authentication failed") || strings.Contains(text, "permission denied"):
		return errors.New("SSH 认证失败（用户名或密码错误，或服务器不允许密码登录）")
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) || strings.Contains(text, "timeout") || strings.Contains(text, "deadline exceeded"):
		return errors.New("SSH 握手超时")
	default:
		return fmt.Errorf("SSH 握手失败：%v", err)
	}
}
