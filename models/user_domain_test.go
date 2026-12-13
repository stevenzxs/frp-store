package models

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeConsoleHostname(t *testing.T) {
	got, err := NormalizeConsoleHostname("  App.Example.COM. ")
	require.NoError(t, err)
	require.Equal(t, "app.example.com", got)

	punycode, err := NormalizeConsoleHostname("例子.中国")
	require.NoError(t, err)
	require.Equal(t, "xn--fsqu00a.xn--fiqs8s", punycode)

	for _, invalid := range []string{
		"", "https://a.com", "a.com:8080", "127.0.0.1", "localhost", "*.example.com",
		"a.com/path", "-bad.example.com", "a..example.com",
		"verylonglabelverylonglabelverylonglabelverylonglabelverylonglabel1.example.com",
	} {
		_, err := NormalizeConsoleHostname(invalid)
		require.Error(t, err, invalid)
	}
}
