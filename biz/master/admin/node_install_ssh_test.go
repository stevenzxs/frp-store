package admin

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

// miniSSHServer 是测试用的最小 SSH server，按命令名并发写 stdout/stderr 并读取 stdin，
// 用于在进程内真实经过 golang.org/x/crypto/ssh 的 session 拷贝路径。
type miniSSHServer struct {
	ln net.Listener

	mu            sync.Mutex
	receivedStdin map[string][]byte
}

func startMiniSSHServer(t *testing.T) (*miniSSHServer, sshTarget) {
	t.Helper()
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	signer, err := ssh.NewSignerFromKey(privateKey)
	require.NoError(t, err)

	config := &ssh.ServerConfig{
		PasswordCallback: func(metadata ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
			if metadata.User() == "deploy" && string(password) == "S3cretPass!" {
				return nil, nil
			}
			return nil, errors.New("permission denied")
		},
	}
	config.AddHostKey(signer)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := &miniSSHServer{ln: listener, receivedStdin: map[string][]byte{}}
	t.Cleanup(func() { _ = listener.Close() })
	go server.serve(config)

	host, portText, err := net.SplitHostPort(listener.Addr().String())
	require.NoError(t, err)
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)
	return server, sshTarget{Host: host, Port: port, User: "deploy", Password: "S3cretPass!"}
}

func (s *miniSSHServer) serve(config *ssh.ServerConfig) {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.handleConn(conn, config)
	}
}

func (s *miniSSHServer) handleConn(conn net.Conn, config *ssh.ServerConfig) {
	defer conn.Close()
	serverConn, channels, requests, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	defer serverConn.Close()
	go ssh.DiscardRequests(requests)
	for newChannel := range channels {
		if newChannel.ChannelType() != "session" {
			_ = newChannel.Reject(ssh.UnknownChannelType, "unknown channel type")
			continue
		}
		channel, channelRequests, err := newChannel.Accept()
		if err != nil {
			continue
		}
		go s.handleSession(channel, channelRequests)
	}
}

func (s *miniSSHServer) handleSession(channel ssh.Channel, requests <-chan *ssh.Request) {
	defer channel.Close()
	for request := range requests {
		if request.Type != "exec" {
			if request.WantReply {
				_ = request.Reply(false, nil)
			}
			continue
		}
		var payload struct{ Command string }
		if err := ssh.Unmarshal(request.Payload, &payload); err != nil {
			_ = request.Reply(false, nil)
			return
		}
		_ = request.Reply(true, nil)
		s.handleExec(channel, payload.Command)
		_ = channel.Close()
		return
	}
}

func (s *miniSSHServer) handleExec(channel ssh.Channel, command string) {
	stderr := channel.Stderr()
	switch command {
	case "stress":
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			for i := 0; i < 60; i++ {
				if _, err := fmt.Fprintf(channel, "OUT-%03d\n", i); err != nil {
					return
				}
				time.Sleep(time.Millisecond)
			}
			_, _ = fmt.Fprint(channel, "FRPP_INSTALL_OK\n")
		}()
		go func() {
			defer wg.Done()
			for i := 0; i < 60; i++ {
				if _, err := fmt.Fprintf(stderr, "ERR-%03d\n", i); err != nil {
					return
				}
				time.Sleep(time.Millisecond)
			}
		}()
		wg.Wait()
		s.sendExitStatus(channel, 0)
	case "stdin":
		data, _ := io.ReadAll(channel)
		s.mu.Lock()
		s.receivedStdin[command] = append([]byte(nil), data...)
		s.mu.Unlock()
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, _ = fmt.Fprintf(channel, "STDIN-LEN:%d\nFRPP_INSTALL_OK\n", len(data))
		}()
		go func() {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				_, _ = fmt.Fprintf(stderr, "ERR-STDIN-%02d\n", i)
			}
		}()
		wg.Wait()
		s.sendExitStatus(channel, 0)
	case "binary":
		data, _ := io.ReadAll(channel)
		s.mu.Lock()
		s.receivedStdin[command] = append([]byte(nil), data...)
		s.mu.Unlock()
		_, _ = fmt.Fprint(channel, "FRPP_UPLOAD_OK\n")
		s.sendExitStatus(channel, 0)
	case "fail":
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			for i := 0; i < 30; i++ {
				_, _ = fmt.Fprintf(channel, "OUT-%02d\n", i)
			}
		}()
		go func() {
			defer wg.Done()
			for i := 0; i < 30; i++ {
				_, _ = fmt.Fprintf(stderr, "ERR-%02d\n", i)
			}
			_, _ = fmt.Fprint(stderr, "FRPP_ERROR:失败详情\n")
		}()
		wg.Wait()
		s.sendExitStatus(channel, 1)
	case "wait-for-close":
		_, _ = fmt.Fprint(channel, "PARTIAL\n")
		time.Sleep(2 * time.Second)
		s.sendExitStatus(channel, 0)
	default:
		_, _ = fmt.Fprintf(stderr, "unknown command %q\n", command)
		s.sendExitStatus(channel, 127)
	}
}

func (s *miniSSHServer) sendExitStatus(channel ssh.Channel, status uint32) {
	_, _ = channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{Status: status}))
}

func (s *miniSSHServer) stdinFor(command string) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.receivedStdin[command]...)
}

func connectMiniSSH(t *testing.T, target sshTarget) remoteCommandRunner {
	t.Helper()
	runner, err := connectSSH(context.Background(), target, 5*time.Second)
	require.NoError(t, err)
	t.Cleanup(func() { _ = runner.Close() })
	return runner
}

// 回归测试：stdout 与 stderr 同时输出时不得丢失/截断，stdout 中的 FRPP_* 标记必须稳定可识别。
func TestSSHClientRunnerConcurrentStdoutStderrKeepsFullOutput(t *testing.T) {
	_, target := startMiniSSHServer(t)
	runner := connectMiniSSH(t, target)

	for round := 0; round < 15; round++ {
		output, err := runner.Run(context.Background(), "stress", nil)
		require.NoError(t, err, "round %d: %s", round, output)
		require.Contains(t, output, "FRPP_INSTALL_OK", "round %d output=%q", round, output)
		for i := 0; i < 60; i++ {
			require.Contains(t, output, fmt.Sprintf("OUT-%03d\n", i), "round %d missing OUT-%03d, output=%q", round, i, output)
			require.Contains(t, output, fmt.Sprintf("ERR-%03d\n", i), "round %d missing ERR-%03d, output=%q", round, i, output)
		}
	}
}

func TestSSHClientRunnerStdinAndBinaryStreaming(t *testing.T) {
	server, target := startMiniSSHServer(t)
	runner := connectMiniSSH(t, target)

	stdin := "line1\nline2\n"
	output, err := runner.Run(context.Background(), "stdin", strings.NewReader(stdin))
	require.NoError(t, err)
	require.Contains(t, output, fmt.Sprintf("STDIN-LEN:%d\n", len(stdin)))
	require.Contains(t, output, "FRPP_INSTALL_OK")
	require.Contains(t, output, "ERR-STDIN-00")
	require.Equal(t, []byte(stdin), server.stdinFor("stdin"))

	binaryPayload := []byte{0x00, 0x01, 0x02, 'F', 'R', 'P', 'P', '\n', 0xff, 0x00}
	output, err = runner.Run(context.Background(), "binary", bytes.NewReader(binaryPayload))
	require.NoError(t, err)
	require.Contains(t, output, "FRPP_UPLOAD_OK")
	require.Equal(t, binaryPayload, server.stdinFor("binary"))
}

func TestSSHClientRunnerExitStatusAndErrorOutput(t *testing.T) {
	_, target := startMiniSSHServer(t)
	runner := connectMiniSSH(t, target)

	output, err := runner.Run(context.Background(), "fail", nil)
	require.Error(t, err)
	require.Contains(t, output, "OUT-00\n")
	require.Contains(t, output, "OUT-29\n")
	require.Contains(t, output, "ERR-00\n")
	require.Contains(t, output, "FRPP_ERROR:失败详情")
}

func TestSSHClientRunnerContextCancellation(t *testing.T) {
	_, target := startMiniSSHServer(t)
	runner := connectMiniSSH(t, target)

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	output, err := runner.Run(ctx, "wait-for-close", nil)
	require.Error(t, err)
	require.Contains(t, err.Error(), "超时或已取消")
	require.Contains(t, output, "PARTIAL")
}

func TestSynchronizedBufferConcurrentWrites(t *testing.T) {
	var buf synchronizedBuffer
	const workers = 8
	const perWorker = 300
	var wg sync.WaitGroup
	errCh := make(chan error, workers)
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < perWorker; i++ {
				if _, err := buf.Write([]byte(fmt.Sprintf("W%02d-L%04d\n", id, i))); err != nil {
					errCh <- err
					return
				}
			}
		}(worker)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		require.NoError(t, err)
	}
	lines := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")
	require.Len(t, lines, workers*perWorker)
	seen := make(map[string]bool, workers*perWorker)
	for _, line := range lines {
		seen[line] = true
	}
	for worker := 0; worker < workers; worker++ {
		for i := 0; i < perWorker; i++ {
			require.True(t, seen[fmt.Sprintf("W%02d-L%04d", worker, i)], "missing line from worker %d index %d", worker, i)
		}
	}
}
