package admin

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
)

const (
	defaultReleaseRepo   = "stevenzxs/frp-store"
	defaultDockerImage   = "ghcr.io/stevenzxs/frp-store"
	releaseStatusOK      = "published"
	releaseStatusMiss    = "unpublished"
	releaseStatusUnknown = "unknown"
)

var adminReleaseTagPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)

const releaseProbeCacheTTL = 5 * time.Minute

type releaseProbeCacheEntry struct {
	status    string
	expiresAt time.Time
}

var (
	releaseProbeCacheMu sync.Mutex
	releaseProbeCache   = map[string]releaseProbeCacheEntry{}

	adminReleaseHTTPClient = &http.Client{
		Timeout: 4 * time.Second,
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
		},
	}
)

// AdminReleaseProbe 探测指定仓库与 tag 的 Release 发布状态，测试可替换以避免真实联网。
var AdminReleaseProbe = func(ctx context.Context, repo, tag string) string {
	return probeReleaseStatusCached(ctx, repo, tag)
}

// AdminReleaseStatusFetcher 执行实际 GitHub Release 探测，独立可替换以便测试缓存与映射逻辑。
var AdminReleaseStatusFetcher = fetchReleaseStatusFromGitHub

// GetAdminDownloads 返回软件下载页所需的版本信息、18 个下载资产行与发布状态。
func GetAdminDownloads(ctx *app.Context, req *pb.GetAdminDownloadsRequest) (*pb.GetAdminDownloadsResponse, error) {
	cfg := ctx.GetApp().GetConfig()
	runtimeCfg := ctx.GetApp().GetRuntimeConfig()
	defaultTag := conf.GetReleaseTag()

	tag := strings.TrimSpace(req.GetReleaseTag())
	if tag != "" {
		if !validAdminReleaseTag(tag) {
			return nil, invalidErr("invalid release tag")
		}
	} else {
		tag = strings.TrimSpace(runtimeCfg.AgentReleaseTag)
		if tag == "" || !validAdminReleaseTag(tag) {
			tag = defaultTag
		}
	}
	if tag == "" {
		tag = "alpha"
	}

	repo := configuredReleaseRepo(cfg)
	dockerImageBase := configuredDockerImage(cfg)
	releaseStatus := releaseStatusUnknown
	if cfg.App.ReleaseProbe {
		releaseStatus = normalizeReleaseStatus(AdminReleaseProbe(ctx.GetCtx(), repo, tag))
	}
	availability := availabilityForReleaseStatus(releaseStatus)

	version := conf.GetVersion()
	resp := &pb.GetAdminDownloadsResponse{
		Status:            okStatus(),
		GitVersion:        version.GitVersion,
		GitCommit:         version.GitCommit,
		BuildDate:         version.BuildDate,
		ReleaseTag:        tag,
		DefaultReleaseTag: defaultTag,
		Repo:              repo,
		DockerImage:       dockerImageBase + ":" + tag,
		GithubProxyUrl:    cfg.App.GithubProxyUrl,
		ReleaseStatus:     releaseStatus,
	}

	dockerImage := dockerImageBase + ":" + tag
	components := []struct {
		key    string
		prefix string
		note   string
	}{
		{"master", "frp-panel", "master 与 agent 共用 frp-panel 全量二进制"},
		{"agent", "frp-panel", "master 与 agent 共用 frp-panel 全量二进制"},
		{"client", "frp-panel-client", "仅 Agent 裁剪版 frp-panel-client"},
	}
	ports := []string{"linux", "windows", "darwin"}
	arches := []string{"amd64", "arm64"}

	resp.Rows = make([]*pb.AdminDownloadRow, 0, len(components)*len(ports)*len(arches))
	for _, component := range components {
		for _, targetOS := range ports {
			for _, arch := range arches {
				fileName := fileNameForAsset(component.prefix, targetOS, arch)
				row := &pb.AdminDownloadRow{
					Component:    component.key,
					Os:           targetOS,
					Arch:         arch,
					FileName:     fileName,
					Version:      tag,
					DownloadUrl:  buildDownloadURL(repo, tag, fileName),
					Availability: availability,
					Note:         component.note,
				}
				switch component.key {
				case "master":
					row.DockerImage = dockerImage
					row.DockerCommand = fmt.Sprintf(
						"docker run -d --name frp-store -p 9881:9881 -p 9882:9882 -v frp-store-data:/data %s master",
						dockerImage,
					)
				case "agent":
					row.DockerImage = dockerImage
					row.DockerCommand = fmt.Sprintf(
						"docker run -d --name frp-store-agent %s agent --id <ID> --secret <SECRET> --api-url http://<MASTER>:9881",
						dockerImage,
					)
				}
				resp.Rows = append(resp.Rows, row)
			}
		}
	}
	return resp, nil
}

func validAdminReleaseTag(tag string) bool {
	return adminReleaseTagPattern.MatchString(tag) && !strings.Contains(tag, "..")
}

func configuredReleaseRepo(cfg conf.Config) string {
	repo := strings.Trim(strings.TrimSpace(cfg.App.ReleaseRepo), "/")
	if repo == "" {
		return defaultReleaseRepo
	}
	return repo
}

func configuredDockerImage(cfg conf.Config) string {
	image := strings.TrimSpace(cfg.App.DockerImage)
	if image == "" {
		return defaultDockerImage
	}
	return image
}

func fileNameForAsset(prefix, targetOS, arch string) string {
	name := fmt.Sprintf("%s-%s-%s", prefix, targetOS, arch)
	if targetOS == "windows" {
		name += ".exe"
	}
	return name
}

func buildDownloadURL(repo, tag, asset string) string {
	if tag == "latest" {
		return fmt.Sprintf("https://github.com/%s/releases/latest/download/%s", repo, asset)
	}
	return fmt.Sprintf("https://github.com/%s/releases/download/%s/%s", repo, url.PathEscape(tag), asset)
}

func normalizeReleaseStatus(status string) string {
	switch status {
	case releaseStatusOK, releaseStatusMiss, releaseStatusUnknown:
		return status
	default:
		return releaseStatusUnknown
	}
}

func availabilityForReleaseStatus(status string) string {
	switch status {
	case releaseStatusOK:
		return "available"
	case releaseStatusMiss:
		return "unpublished"
	default:
		return "unknown"
	}
}

func releaseStatusFromHTTPCode(code int) string {
	switch code {
	case http.StatusOK:
		return releaseStatusOK
	case http.StatusNotFound:
		return releaseStatusMiss
	default:
		return releaseStatusUnknown
	}
}

func releaseProbeCacheKey(repo, tag string) string {
	return repo + "\x00" + tag
}

func probeReleaseStatusCached(ctx context.Context, repo, tag string) string {
	key := releaseProbeCacheKey(repo, tag)
	now := time.Now()
	releaseProbeCacheMu.Lock()
	if entry, ok := releaseProbeCache[key]; ok && now.Before(entry.expiresAt) {
		releaseProbeCacheMu.Unlock()
		return entry.status
	}
	releaseProbeCacheMu.Unlock()

	status := normalizeReleaseStatus(AdminReleaseStatusFetcher(ctx, repo, tag))
	releaseProbeCacheMu.Lock()
	releaseProbeCache[key] = releaseProbeCacheEntry{
		status:    status,
		expiresAt: time.Now().Add(releaseProbeCacheTTL),
	}
	releaseProbeCacheMu.Unlock()
	return status
}

func fetchReleaseStatusFromGitHub(ctx context.Context, repo, tag string) string {
	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/releases/tags/%s", repo, url.PathEscape(tag))
	if tag == "latest" {
		apiURL = fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", repo)
	}
	probeCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, apiURL, nil)
	if err != nil {
		return releaseStatusUnknown
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "frp-panel")
	resp, err := adminReleaseHTTPClient.Do(req)
	if err != nil {
		return releaseStatusUnknown
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return releaseStatusFromHTTPCode(resp.StatusCode)
}
