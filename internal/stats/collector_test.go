package stats

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/clambin/github-exporter/internal/stats/github"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
)

func TestCollector_Collect(t *testing.T) {
	ghClient := fakeGitHubClient{
		repoStats: github.RepoStats{Name: "foo/bar", Stars: 5, Issues: 10, PullRequests: 5, Forks: 3},
		prCount:   5,
	}

	c := New(&ghClient, nil, []string{"foo/bar"}).
		Collector(slog.New(slog.DiscardHandler))

	assert.NoError(t, testutil.CollectAndCompare(c, bytes.NewBufferString(`
# HELP github_exporter_forks Total number of forks
# TYPE github_exporter_forks gauge
github_exporter_forks{archived="false",repo="foo/bar"} 3

# HELP github_exporter_issues Total number of open issues
# TYPE github_exporter_issues gauge
github_exporter_issues{archived="false",repo="foo/bar"} 5

# HELP github_exporter_pulls Total number of open pull requests
# TYPE github_exporter_pulls gauge
github_exporter_pulls{archived="false",repo="foo/bar"} 5

# HELP github_exporter_stars Total number of stars
# TYPE github_exporter_stars gauge
github_exporter_stars{archived="false",repo="foo/bar"} 5
`)))

	ghClient.err = assert.AnError
	assert.NoError(t, testutil.CollectAndCompare(c, bytes.NewBufferString(``)))
}
