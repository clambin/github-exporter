package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"codeberg.org/clambin/go-common/httputils"
	"codeberg.org/clambin/go-common/httputils/metrics"
	kongu "codeberg.org/clambin/go-common/kongu"
	"github.com/alecthomas/kong"
	kongyaml "github.com/alecthomas/kong-yaml"
	"github.com/clambin/github-exporter/internal/collector"
	"github.com/clambin/github-exporter/internal/stats"
	"github.com/clambin/github-exporter/internal/stats/github"
	"github.com/clambin/github-exporter/limiter"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"golang.org/x/oauth2"
)

var (
	version = "change-me"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	cli := CLI{Version: version}
	kctx := kong.Parse(&cli,
		kong.Name("github-exporter"),
		kong.Configuration(kongu.EnvFirst(kongu.Dotted(kongyaml.Loader))),
		kong.BindTo(ctx, (*context.Context)(nil)),
		kong.Vars{"version": version},
	)
	kctx.FatalIfErrorf(kctx.Run(ctx, &cli))

}

type Configuration struct {
	Debug bool
	Addr  string           `default:":9090" help:"Prometheus scraper address"`
	Repos ReposConfig      `embed:"" prefix:"repos." envprefix:"REPOS."`
	Git   GitConfiguration `embed:"" prefix:"git." envprefix:"GIT."`
}

type ReposConfig struct {
	User            []string `help:"GitHub users to collect"`
	Repos           []string `help:"GitHub repositories to collect"`
	IncludeArchived bool     `help:"include archives repos"`
}

type GitConfiguration struct {
	Token string        `env:"TOKEN" help:"GitHub token for API calls"`
	Cache time.Duration `default:"1h" help:"Cache duration"`
}

type CLI struct {
	VersionFlag   kong.VersionFlag `name:"version" short:"v" help:"Print the application version and exit"`
	Version       string           `kong:"-"`
	ConfigPath    kong.ConfigFlag  `name:"config" short:"c" default:"/etc/github-exporter/config.yaml" help:"Path to configuration file"`
	Configuration Configuration    `embed:"" envprefix:"GITHUB_EXPORTER_"`
}

func (c *CLI) Run(ctx context.Context) error {
	var opts *slog.HandlerOptions
	if c.Configuration.Debug {
		opts = &slog.HandlerOptions{Level: slog.LevelDebug}
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, opts))

	logger.Info("github-exporter started", "version", c.Version, "cache", c.Configuration.Git.Cache, "token", c.Configuration.Git.Token)

	ts := oauth2.StaticTokenSource(
		&oauth2.Token{AccessToken: c.Configuration.Git.Token},
	)
	tc := oauth2.NewClient(ctx, ts)

	rm := metrics.NewRequestMetrics(metrics.Options{Namespace: "github", Subsystem: "exporter"})
	im1 := metrics.NewInflightMetrics("github", "exporter", map[string]string{"stage": "pre"})
	im2 := metrics.NewInflightMetrics("github", "exporter", map[string]string{"stage": "post"})
	prometheus.MustRegister(rm, im1, im2)

	tp := im1.RoundTripper(
		limiter.NewLimiter(25).RoundTripper(
			im2.RoundTripper(
				rm.RoundTripper(tc.Transport),
			),
		),
	)

	ghc, err := github.New(tp)
	if err != nil {
		logger.Error("failed to create github client", "err", err)
		os.Exit(1)
	}
	prometheus.MustRegister(&collector.Collector{
		Client: stats.Client{
			GitHubClient: ghc,
			Logger:       logger.With("component", "github"),
		},
		Users:           c.Configuration.Repos.User,
		Repos:           c.Configuration.Repos.Repos,
		IncludeArchived: c.Configuration.Repos.IncludeArchived,
		Lifetime:        c.Configuration.Git.Cache,
		Logger:          logger.With("component", "collector"),
	})

	mux := http.DefaultServeMux
	mux.Handle("/metrics", promhttp.Handler())
	return httputils.RunServer(ctx, &http.Server{
		Addr:    c.Configuration.Addr,
		Handler: mux,
	})
}
