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

type Configuration struct {
	Addr      string                `default:":9090" help:"Prometheus scraper address"`
	Git       GitConfiguration      `embed:"" prefix:"git." envprefix:"GIT."`
	Repos     ReposConfiguration    `embed:"" prefix:"repos." envprefix:"REPOS."`
	Endpoints EndpointConfiguration `embed:"" prefix:"endpoints." envprefix:"ENDPOINTS."`
	Debug     bool
}

type ReposConfiguration struct {
	User            []string `help:"GitHub users to collect"`
	Repos           []string `help:"GitHub repositories to collect"`
	IncludeArchived bool     `help:"include archives repos"`
}

type GitConfiguration struct {
	Token string        `env:"TOKEN" help:"GitHub token for API calls"`
	Cache time.Duration `default:"15m" help:"Cache duration"`
}

type EndpointConfiguration struct {
	Metrics    bool `default:"true" help:"Report GitHub stats as Prometheus metrics"`
	Datasource bool `default:"true" help:"Report GitHub stats as datasource"`
}

type CLI struct {
	ConfigPath    kong.ConfigFlag  `name:"config" short:"c" default:"/etc/github-exporter/config.yaml" help:"Path to configuration file"`
	Configuration Configuration    `embed:"" envprefix:"GITHUB_EXPORTER_"`
	VersionFlag   kong.VersionFlag `name:"version" short:"v" help:"Print the application version and exit"`
}

func (c *CLI) Run(ctx context.Context, kCtx *kong.Context) error {
	var opts *slog.HandlerOptions
	if c.Configuration.Debug {
		opts = &slog.HandlerOptions{Level: slog.LevelDebug}
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, opts))

	logger.Info("github-exporter started", slog.String("version", kCtx.Model.Vars()["version"]))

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

	var clientOptions []stats.Option
	if !c.Configuration.Repos.IncludeArchived {
		logger.Debug("excluding archived repositories")
		clientOptions = append(clientOptions, stats.WithExcludeArchived())
	}
	if c.Configuration.Git.Cache > 0 {
		logger.Debug("using cache", "retention", c.Configuration.Git.Cache)
		clientOptions = append(clientOptions, stats.WithCache(c.Configuration.Git.Cache))
	}

	statsCollector := stats.New(
		ghc,
		c.Configuration.Repos.User,
		c.Configuration.Repos.Repos,
		clientOptions...,
	)

	var reporters int
	if c.Configuration.Endpoints.Metrics {
		prometheus.MustRegister(statsCollector.Collector(logger.With("component", "collector")))
		reporters++
	}

	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	if c.Configuration.Endpoints.Datasource {
		mux.Handle("/datasource", statsCollector.Handler(logger.With("component", "datasource")))
		reporters++
	}

	if reporters == 0 {
		logger.Warn("no reporters enabled")
	}

	return httputils.RunServer(ctx, &http.Server{
		Addr:    c.Configuration.Addr,
		Handler: mux,
	})
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	var cli CLI
	kctx := kong.Parse(&cli,
		kong.Name("github-exporter"),
		kong.Configuration(kongu.EnvFirst(kongu.Dotted(kongyaml.Loader))),
		kong.BindTo(ctx, (*context.Context)(nil)),
		kong.Vars{"version": version},
	)
	kctx.FatalIfErrorf(kctx.Run(ctx, &cli))
}
