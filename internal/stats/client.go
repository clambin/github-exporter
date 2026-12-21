package stats

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/clambin/github-exporter/internal/stats/github"
	"github.com/prometheus/client_golang/prometheus"
	"golang.org/x/sync/errgroup"
)

type GitHubClient interface {
	GetUserRepoNames(context.Context, string) ([]string, error)
	GetRepoStats(context.Context, string, string) (github.RepoStats, error)
	GetPullRequestCount(context.Context, string, string) (int, error)
}

type Client struct {
	expiration      time.Time
	githubClient    GitHubClient
	users           []string
	repos           []string
	cachedStats     []github.RepoStats
	retention       time.Duration
	mu              sync.Mutex
	includeArchived bool
}

type Option func(*Client)

func WithExcludeArchived() Option {
	return func(c *Client) {
		c.includeArchived = false
	}
}

func WithCache(retention time.Duration) Option {
	return func(c *Client) {
		c.retention = retention
	}
}

func New(gitHubClient GitHubClient, users []string, repos []string, opts ...Option) *Client {
	c := Client{
		githubClient:    gitHubClient,
		users:           users,
		repos:           repos,
		includeArchived: true,
	}
	for _, opt := range opts {
		opt(&c)
	}

	return &c
}

func (c *Client) GetStats(ctx context.Context) ([]github.RepoStats, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	var err error
	if c.retention == 0 || c.expiration.Before(time.Now()) {
		c.cachedStats, err = c.getStats(ctx)
		c.expiration = time.Now().Add(c.retention)
	}
	return c.cachedStats, err
}

func (c *Client) Collector(logger *slog.Logger) prometheus.Collector {
	return collector{Client: c, logger: logger}
}

func (c *Client) Handler(logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		repoStats, err := c.GetStats(r.Context())
		if err != nil {
			logger.Error("failed to get stats", "err", err)
			http.Error(w, "failed to get stats", http.StatusBadGateway)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		err = json.MarshalWrite(w, repoStats)
		if err != nil {
			logger.Error("failed to marshal stats", "err", err)
			http.Error(w, "failed to marshal stats", http.StatusInternalServerError)
			return
		}
	})

}

func (c *Client) getStats(ctx context.Context) ([]github.RepoStats, error) {
	repoNames, err := c.repositories(ctx, c.users, c.repos)
	if err != nil {
		return nil, fmt.Errorf("error collecting repo names: %w", err)
	}

	stats := make([]github.RepoStats, len(repoNames))
	g, ctx := errgroup.WithContext(ctx)
	for i, repo := range repoNames {
		g.Go(func() (err error) {
			stats[i], err = c.getRepoStats(ctx, repo)
			if err != nil {
				err = fmt.Errorf("%s/%s: %w", repo.owner, repo.name, err)
			}
			return err
		})
	}
	if err = g.Wait(); err != nil {
		return nil, fmt.Errorf("error collecting repo stats: %w", err)
	}

	if !c.includeArchived {
		stats = slices.DeleteFunc(stats, func(s github.RepoStats) bool { return s.Archived })
	}

	return stats, nil
}

type repository struct {
	owner string
	name  string
}

// repositories returns the unique, validated set of repositories: the specified repos, followed by all repos of the specified users.
func (c *Client) repositories(ctx context.Context, users []string, repos []string) ([]repository, error) {
	fullNames := slices.Clone(repos)
	for _, user := range users {
		userRepos, err := c.githubClient.GetUserRepoNames(ctx, user)
		if err != nil {
			return nil, fmt.Errorf("get repos for user %s: %w", user, err)
		}
		fullNames = append(fullNames, userRepos...)
	}

	seen := make(map[string]struct{}, len(fullNames))
	repoNames := make([]repository, 0, len(fullNames))
	for _, fullName := range fullNames {
		if _, ok := seen[fullName]; ok {
			continue
		}
		seen[fullName] = struct{}{}
		owner, name, err := splitFullName(fullName)
		if err != nil {
			return nil, err
		}
		repoNames = append(repoNames, repository{owner: owner, name: name})
	}
	return repoNames, nil
}

func splitFullName(repo string) (string, string, error) {
	parts := strings.Split(repo, "/")
	if len(parts) != 2 {
		return "", "", fmt.Errorf("invalid repo name: %s", repo)
	}
	return parts[0], parts[1], nil
}

func (c *Client) getRepoStats(ctx context.Context, repo repository) (github.RepoStats, error) {
	repoStats, err := c.githubClient.GetRepoStats(ctx, repo.owner, repo.name)
	if err != nil {
		return repoStats, err
	}
	repoStats.PullRequests, err = c.githubClient.GetPullRequestCount(ctx, repo.owner, repo.name)
	if err != nil {
		return repoStats, err
	}
	repoStats.Issues -= repoStats.PullRequests
	return repoStats, nil
}
