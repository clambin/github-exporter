package stats

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/clambin/github-exporter/internal/stats/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClient_GetStats(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name     string
		ghClient GitHubClient
		users    []string
		repos    []string
		opts     []Option
		wantErr  require.ErrorAssertionFunc
		want     []github.RepoStats
	}{
		{
			name: "success",
			ghClient: &fakeGitHubClient{
				userRepoNames: []string{"foo/bar"},
				repoStats:     github.RepoStats{Name: "foo/bar", Stars: 10, Issues: 20, Forks: 1},
				prCount:       5,
			},
			users:   []string{"foo"},
			repos:   nil,
			wantErr: require.NoError,
			want: []github.RepoStats{
				{Name: "foo/bar", Stars: 10, Issues: 15, PullRequests: 5, Forks: 1},
			},
		},
		{
			name: "duplicates are removed",
			ghClient: &fakeGitHubClient{
				userRepoNames: []string{"foo/bar"},
				repoStats:     github.RepoStats{Name: "foo/bar", Stars: 10, Issues: 20, Forks: 1},
				prCount:       5,
			},
			users:   []string{"foo"},
			repos:   []string{"foo/bar", "foo/bar"},
			wantErr: require.NoError,
			want: []github.RepoStats{
				{Name: "foo/bar", Stars: 10, Issues: 15, PullRequests: 5, Forks: 1},
			},
		},
		{
			name: "archived repos are included by default",
			ghClient: &fakeGitHubClient{
				repoStats: github.RepoStats{Name: "foo/bar", Archived: true},
			},
			repos:   []string{"foo/bar"},
			wantErr: require.NoError,
			want:    []github.RepoStats{{Name: "foo/bar", Archived: true}},
		},
		{
			name: "archived repos can be excluded",
			ghClient: &fakeGitHubClient{
				repoStats: github.RepoStats{Name: "foo/bar", Archived: true},
			},
			repos:   []string{"foo/bar"},
			opts:    []Option{WithExcludeArchived()},
			wantErr: require.NoError,
			want:    []github.RepoStats{},
		},
		{
			name:     "repo stats failure",
			ghClient: &fakeGitHubClient{err: assert.AnError},
			repos:    []string{"foo/bar"},
			wantErr:  require.Error,
		},
		{
			name:    "invalid repo name",
			repos:   []string{"foo/bar/snafu"},
			wantErr: require.Error,
		},
		{
			name:     "user repos failure",
			ghClient: &fakeGitHubClient{err: assert.AnError},
			users:    []string{"foo"},
			repos:    nil,
			wantErr:  require.Error,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := New(tt.ghClient, tt.users, tt.repos, tt.opts...)
			stats, err := c.GetStats(ctx)
			tt.wantErr(t, err)
			assert.Equal(t, tt.want, stats)
		})
	}
}

func TestClient_GetStats_WithCache(t *testing.T) {
	ghc := fakeGitHubClient{repoStats: github.RepoStats{Name: "foo/bar", Stars: 10, Issues: 20, Forks: 1}}

	c := New(&ghc, nil, []string{"foo/bar"}, WithCache(time.Hour))

	// first call is performed
	_, err := c.GetStats(t.Context())
	require.NoError(t, err)
	assert.Equal(t, int32(1), ghc.calls.Load())

	// second call is cached
	_, err = c.GetStats(t.Context())
	require.NoError(t, err)
	assert.Equal(t, int32(1), ghc.calls.Load())
}

func TestClient_Handler(t *testing.T) {
	ghc := fakeGitHubClient{repoStats: github.RepoStats{Name: "foo/bar", Stars: 10, Issues: 20, Forks: 1}}
	c := New(&ghc, nil, []string{"foo/bar"})
	h := c.Handler(slog.New(slog.DiscardHandler))

	req, _ := http.NewRequest(http.MethodGet, "/", nil)
	resp := httptest.NewRecorder()
	h.ServeHTTP(resp, req)
	require.Equal(t, http.StatusOK, resp.Code)

	var repoStats []github.RepoStats
	err := json.NewDecoder(resp.Body).Decode(&repoStats)
	require.NoError(t, err)
	require.Len(t, repoStats, 1)
	assert.Equal(t, "foo/bar", repoStats[0].Name)

	ghc.err = assert.AnError
	req, _ = http.NewRequest(http.MethodGet, "/", nil)
	resp = httptest.NewRecorder()
	h.ServeHTTP(resp, req)
	require.Equal(t, http.StatusBadGateway, resp.Code)

}

var _ GitHubClient = &fakeGitHubClient{}

type fakeGitHubClient struct {
	userRepoNames []string
	repoStats     github.RepoStats
	prCount       int
	err           error
	calls         atomic.Int32
}

func (f *fakeGitHubClient) GetUserRepoNames(_ context.Context, _ string) ([]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.userRepoNames, nil
}

func (f *fakeGitHubClient) GetRepoStats(_ context.Context, _ string, _ string) (github.RepoStats, error) {
	if f.err != nil {
		return github.RepoStats{}, f.err
	}
	f.calls.Add(1)
	return f.repoStats, nil
}

func (f *fakeGitHubClient) GetPullRequestCount(_ context.Context, _ string, _ string) (int, error) {
	if f.err != nil {
		return 0, f.err
	}
	return f.prCount, nil
}
