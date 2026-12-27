package admin

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReleaseStatusProbeCacheAndMapping(t *testing.T) {
	originalFetcher := AdminReleaseStatusFetcher
	t.Cleanup(func() { AdminReleaseStatusFetcher = originalFetcher })

	calls := 0
	AdminReleaseStatusFetcher = func(context.Context, string, string) string {
		calls++
		return "published"
	}
	repo, tag := "test/cache-repo", "cache-tag-1"
	releaseProbeCacheMu.Lock()
	delete(releaseProbeCache, releaseProbeCacheKey(repo, tag))
	releaseProbeCacheMu.Unlock()

	require.Equal(t, "published", probeReleaseStatusCached(context.Background(), repo, tag))
	require.Equal(t, "published", probeReleaseStatusCached(context.Background(), repo, tag))
	require.Equal(t, 1, calls, "5 分钟内的重复探测应命中内存缓存")

	AdminReleaseStatusFetcher = func(context.Context, string, string) string {
		calls++
		return "something-else"
	}
	repo2, tag2 := "test/cache-repo", "cache-tag-2"
	require.Equal(t, "unknown", probeReleaseStatusCached(context.Background(), repo2, tag2))
	require.Equal(t, "unknown", probeReleaseStatusCached(context.Background(), repo2, tag2))
	require.Equal(t, 2, calls)

	// 旧缓存过期后重新探测。
	releaseProbeCacheMu.Lock()
	entry := releaseProbeCache[releaseProbeCacheKey(repo, tag)]
	entry.expiresAt = entry.expiresAt.Add(-2 * releaseProbeCacheTTL)
	releaseProbeCache[releaseProbeCacheKey(repo, tag)] = entry
	releaseProbeCacheMu.Unlock()
	require.Equal(t, "unknown", probeReleaseStatusCached(context.Background(), repo, tag))
	require.Equal(t, 3, calls)
}

func TestReleaseStatusAndURLHelpers(t *testing.T) {
	require.Equal(t, releaseStatusOK, releaseStatusFromHTTPCode(200))
	require.Equal(t, releaseStatusMiss, releaseStatusFromHTTPCode(404))
	require.Equal(t, releaseStatusUnknown, releaseStatusFromHTTPCode(403))
	require.Equal(t, releaseStatusUnknown, releaseStatusFromHTTPCode(500))

	require.Equal(t, "available", availabilityForReleaseStatus("published"))
	require.Equal(t, "unpublished", availabilityForReleaseStatus("unpublished"))
	require.Equal(t, "unknown", availabilityForReleaseStatus("unknown"))
	require.Equal(t, "unknown", normalizeReleaseStatus("other"))

	require.Equal(t, "frp-panel-windows-amd64.exe", fileNameForAsset("frp-panel", "windows", "amd64"))
	require.Equal(t, "frp-panel-darwin-arm64", fileNameForAsset("frp-panel", "darwin", "arm64"))
	require.Equal(t, "frp-panel-client-linux-amd64", fileNameForAsset("frp-panel-client", "linux", "amd64"))
	require.Equal(t,
		"https://github.com/stevenzxs/frp-store/releases/latest/download/frp-panel-linux-amd64",
		buildDownloadURL("stevenzxs/frp-store", "latest", "frp-panel-linux-amd64"))
	require.Equal(t,
		"https://github.com/stevenzxs/frp-store/releases/download/v0.2.0/frp-panel-linux-amd64",
		buildDownloadURL("stevenzxs/frp-store", "v0.2.0", "frp-panel-linux-amd64"))
}
