package admin

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/gin-gonic/gin"
)

const (
	probeSystemScript = `printf 'FRPP_OS:'; uname -s; printf '\nFRPP_ARCH:'; uname -m; printf '\n'`

	uploadMasterBinaryCommand = `rm -f /tmp/frp-panel.new && cat > /tmp/frp-panel.new && test -s /tmp/frp-panel.new && printf FRPP_UPLOAD_OK`

	agentStartScript = `#!/bin/sh
set -eu
/usr/local/bin/frp-panel start agent
if command -v systemctl >/dev/null 2>&1; then
  systemctl is-active frpp-agent-v02
fi
echo FRPP_START_OK
`

	cleanupTempBinaryCommand = `rm -f /tmp/frp-panel.new`
)

var sshHostnamePattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$`)

func validateSSHHost(raw string) (string, error) {
	host := strings.TrimSpace(raw)
	if host == "" {
		return "", invalidErr("ssh host is required")
	}
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		inner := host[1 : len(host)-1]
		if ip := net.ParseIP(inner); ip != nil {
			return inner, nil
		}
		return "", invalidErr("invalid ssh host")
	}
	if len(host) > 253 {
		return "", invalidErr("invalid ssh host")
	}
	for _, r := range host {
		if r < 0x20 || r == 0x7f || unicode.IsSpace(r) {
			return "", invalidErr("invalid ssh host")
		}
	}
	if net.ParseIP(host) == nil && !sshHostnamePattern.MatchString(host) {
		return "", invalidErr("invalid ssh host")
	}
	return host, nil
}

func validateSSHUser(raw string) (string, error) {
	user := strings.TrimSpace(raw)
	if user == "" {
		return "", invalidErr("ssh user is required")
	}
	if len(user) > 64 {
		return "", invalidErr("invalid ssh user")
	}
	for _, r := range user {
		if r < 0x20 || r == 0x7f || unicode.IsSpace(r) {
			return "", invalidErr("invalid ssh user")
		}
	}
	return user, nil
}

func validateSSHPassword(raw string) (string, error) {
	if raw == "" {
		return "", invalidErr("ssh password is required")
	}
	if len(raw) > 1024 {
		return "", invalidErr("ssh password is too long")
	}
	if strings.ContainsAny(raw, "\r\n\x00") {
		return "", invalidErr("ssh password contains unsupported control characters")
	}
	return raw, nil
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func extractMarker(output, marker string) string {
	idx := strings.Index(output, marker)
	if idx < 0 {
		return ""
	}
	rest := output[idx+len(marker):]
	if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
		rest = rest[:nl]
	}
	return strings.TrimSpace(rest)
}

func parseNodeSystemProbe(output string) (osName, archName string, err error) {
	rawOS := extractMarker(output, "FRPP_OS:")
	rawArch := extractMarker(output, "FRPP_ARCH:")
	if rawOS == "" || rawArch == "" {
		return "", "", errors.New("无法解析节点系统信息（uname 输出异常）")
	}
	mappedOS, err := mapNodeOS(rawOS)
	if err != nil {
		return "", "", err
	}
	mappedArch, err := mapNodeArch(rawArch)
	if err != nil {
		return "", "", err
	}
	return mappedOS, mappedArch, nil
}

func mapNodeOS(raw string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(raw))
	if name == "linux" {
		return "linux", nil
	}
	display := strings.TrimSpace(raw)
	if display == "" {
		display = "未知"
	}
	return "", fmt.Errorf("仅支持 Linux 节点（当前系统：%s）", display)
}

func mapNodeArch(raw string) (string, error) {
	if strings.ContainsAny(strings.TrimSpace(raw), "\r\n") {
		return "", fmt.Errorf("不支持的节点架构：%s", strings.TrimSpace(raw))
	}
	arch := strings.ToLower(strings.TrimSpace(raw))
	switch arch {
	case "x86_64", "amd64":
		return "amd64", nil
	case "aarch64", "arm64":
		return "arm64", nil
	case "armv7l":
		return "armv7l", nil
	case "armv6l":
		return "armv6l", nil
	case "riscv64":
		return "riscv64", nil
	default:
		return "", fmt.Errorf("不支持的节点架构：%s", strings.TrimSpace(raw))
	}
}

func buildGitHubDownloadScript(assetURL string) string {
	quotedURL := shellQuote(assetURL)
	return `#!/bin/sh
set -eu
URL=` + quotedURL + `
TMP=/tmp/frp-panel.new
rm -f "$TMP"
if command -v curl >/dev/null 2>&1; then
  if ! curl -fsSL --connect-timeout 10 --max-time 180 "$URL" -o "$TMP"; then
    echo 'FRPP_ERROR:使用 curl 下载 Agent 二进制失败' >&2
    exit 1
  fi
elif command -v wget >/dev/null 2>&1; then
  if ! wget -q -T 10 -t 1 -O "$TMP" "$URL"; then
    echo 'FRPP_ERROR:使用 wget 下载 Agent 二进制失败' >&2
    exit 1
  fi
else
  echo 'FRPP_ERROR:节点缺少 curl 或 wget，无法在线下载 Agent 二进制' >&2
  exit 127
fi
if [ ! -s "$TMP" ]; then
  echo 'FRPP_ERROR:下载的 Agent 二进制为空或不存在' >&2
  exit 1
fi
echo FRPP_DOWNLOAD_OK
`
}

func buildAgentInstallScript(agentID, agentSecret, apiURL string) string {
	envContent := "AGENT_ID=" + agentID + "\n" +
		"AGENT_SECRET=" + agentSecret + "\n" +
		"AGENT_API_URL=" + apiURL + "\n"
	return `#!/bin/sh
set -eu
TMP_BIN='/tmp/frp-panel.new'
TARGET_BIN='/usr/local/bin/frp-panel'
ENV_DIR='/etc/frpp-v02'
ENV_FILE='/etc/frpp-v02/agent.env'
if [ ! -s "$TMP_BIN" ]; then
  echo 'FRPP_ERROR:临时二进制文件不存在或为空，请重新获取二进制' >&2
  exit 1
fi
chmod 755 "$TMP_BIN"
mv -f "$TMP_BIN" "$TARGET_BIN"
mkdir -p "$ENV_DIR"
chmod 700 "$ENV_DIR"
cat > "$ENV_FILE" <<'FRPP_ENV_EOF'
` + envContent + `FRPP_ENV_EOF
chmod 600 "$ENV_FILE"
/usr/local/bin/frp-panel install agent --env-file /etc/frpp-v02/agent.env
echo FRPP_INSTALL_OK
`
}

func buildRootScriptInvocation(sshUser, password, script string) (string, io.Reader) {
	if strings.EqualFold(strings.TrimSpace(sshUser), "root") {
		return "sh -s", strings.NewReader(script)
	}
	return "sudo -S -p '' sh -s", strings.NewReader(password + "\n" + script)
}

func isSudoFailure(output string) bool {
	lower := strings.ToLower(output)
	if !strings.Contains(lower, "sudo") && !strings.Contains(lower, "password") && !strings.Contains(lower, "sudoers") {
		return false
	}
	return strings.Contains(lower, "incorrect password") || strings.Contains(lower, "sudoers") ||
		strings.Contains(lower, "not allowed") || strings.Contains(lower, "a password is required") ||
		strings.Contains(lower, "authentication failure") || strings.Contains(lower, "sorry, try again") ||
		strings.Contains(lower, "no password") || strings.Contains(lower, "密码")
}

func sanitizeInstallText(text string, secrets ...string) string {
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		text = strings.ReplaceAll(text, secret, "***")
	}
	text = strings.TrimSpace(text)
	return truncateRunes(text, 500)
}

func remoteErrorText(output string, err error, secrets ...string) string {
	sanitized := sanitizeInstallText(output, secrets...)
	if idx := strings.Index(sanitized, "FRPP_ERROR:"); idx >= 0 {
		line := sanitized[idx+len("FRPP_ERROR:"):]
		if nl := strings.IndexByte(line, '\n'); nl >= 0 {
			line = line[:nl]
		}
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	if sanitized == "" && err != nil {
		sanitized = sanitizeInstallText(err.Error(), secrets...)
	}
	if sanitized == "" {
		return "未知错误"
	}
	return sanitized
}

func resolveNodeInstallAPIURL(ctx *app.Context, requested string, cfg conf.Config) (string, error) {
	if raw := strings.TrimSpace(requested); raw != "" {
		if err := validateAPIURLValue(raw); err != nil {
			return "", invalidErr("invalid api_url: " + err.Error())
		}
		return raw, nil
	}
	if raw := strings.TrimSpace(cfg.Master.PublicAPIURL); raw != "" {
		if err := validateAPIURLValue(raw); err != nil {
			return "", invalidErr("invalid MASTER_PUBLIC_API_URL: " + err.Error())
		}
		return raw, nil
	}
	var req *http.Request
	if ginCtx, ok := ctx.GetCtx().(*gin.Context); ok && ginCtx != nil {
		req = ginCtx.Request
	}
	if req == nil {
		return fallbackMasterAPIURL(cfg)
	}
	scheme := deriveAPIURLScheme(req, cfg)
	host := firstForwardedValue(req.Header.Get("X-Forwarded-Host"))
	if host == "" {
		host = strings.TrimSpace(req.Host)
	}
	if host == "" {
		return fallbackMasterAPIURL(cfg)
	}
	if strings.ContainsAny(host, "/\\@?#") {
		return "", invalidErr("cannot derive master API URL from request host; set MASTER_PUBLIC_API_URL or provide api_url")
	}
	candidate := scheme + "://" + host
	if err := validateAPIURLValue(candidate); err != nil {
		return "", invalidErr("cannot derive master API URL; set MASTER_PUBLIC_API_URL or provide api_url")
	}
	return candidate, nil
}

func validateAPIURLValue(raw string) error {
	for _, r := range raw {
		if r < 0x20 || r == 0x7f || unicode.IsSpace(r) || r == '\'' || r == '"' {
			return errors.New("url contains unsupported characters")
		}
	}
	_, err := conf.ParseAgentAPIURL(raw)
	return err
}

func deriveAPIURLScheme(req *http.Request, cfg conf.Config) string {
	if proto := strings.ToLower(firstForwardedValue(req.Header.Get("X-Forwarded-Proto"))); proto == "http" || proto == "https" {
		return proto
	}
	if req.TLS != nil {
		return "https"
	}
	scheme := strings.ToLower(strings.TrimSpace(cfg.Master.APIScheme))
	if scheme == "http" || scheme == "https" {
		return scheme
	}
	return "http"
}

func firstForwardedValue(raw string) string {
	if idx := strings.IndexByte(raw, ','); idx >= 0 {
		raw = raw[:idx]
	}
	return strings.TrimSpace(raw)
}

func fallbackMasterAPIURL(cfg conf.Config) (string, error) {
	host := strings.TrimSpace(cfg.Master.APIHost)
	if host == "" {
		host = strings.TrimSpace(cfg.Master.RPCHost)
	}
	if host == "" {
		return "", invalidErr("cannot derive master API URL; set MASTER_PUBLIC_API_URL or provide api_url")
	}
	port := cfg.Master.APIPort
	if port <= 0 {
		port = 9881
	}
	scheme := strings.ToLower(strings.TrimSpace(cfg.Master.APIScheme))
	if scheme != "https" {
		scheme = "http"
	}
	candidate := scheme + "://" + net.JoinHostPort(host, strconv.Itoa(port))
	if err := validateAPIURLValue(candidate); err != nil {
		return "", invalidErr("cannot derive master API URL; set MASTER_PUBLIC_API_URL or provide api_url")
	}
	return candidate, nil
}

func isLoopbackAPIURL(raw string) bool {
	parsed, err := conf.ParseAgentAPIURL(raw)
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func resolveInstallReleaseTag(requested, runtimeTag string) (string, error) {
	tag := strings.TrimSpace(requested)
	if tag != "" {
		if !validAdminReleaseTag(tag) {
			return "", invalidErr("invalid release tag")
		}
		return tag, nil
	}
	tag = strings.TrimSpace(runtimeTag)
	if tag == "" || !validAdminReleaseTag(tag) {
		tag = conf.GetReleaseTag()
	}
	if tag == "" {
		tag = "alpha"
	}
	return tag, nil
}

func resolveInstallBinarySource(requested string, cfg conf.Config) (string, error) {
	source := strings.ToLower(strings.TrimSpace(requested))
	if source != "" {
		switch source {
		case "auto", "github", "master":
			return source, nil
		default:
			return "", invalidErr("invalid binary source")
		}
	}
	source = strings.ToLower(strings.TrimSpace(cfg.Agent.InstallBinarySource))
	switch source {
	case "github", "master":
		return source, nil
	default:
		return "auto", nil
	}
}
