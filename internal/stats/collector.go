package stats

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"
)

var metrics = map[string]*prometheus.Desc{
	"stars": prometheus.NewDesc(
		prometheus.BuildFQName("github", "exporter", "stars"),
		"Total number of stars",
		[]string{"repo", "archived"},
		nil,
	),
	"issues": prometheus.NewDesc(
		prometheus.BuildFQName("github", "exporter", "issues"),
		"Total number of open issues",
		[]string{"repo", "archived"},
		nil,
	),
	"pulls": prometheus.NewDesc(
		prometheus.BuildFQName("github", "exporter", "pulls"),
		"Total number of open pull requests",
		[]string{"repo", "archived"},
		nil,
	),
	"forks": prometheus.NewDesc(
		prometheus.BuildFQName("github", "exporter", "forks"),
		"Total number of forks",
		[]string{"repo", "archived"},
		nil,
	),
}

var _ prometheus.Collector = collector{}

type collector struct {
	*Client
	logger *slog.Logger
}

func (c collector) Describe(ch chan<- *prometheus.Desc) {
	for _, metric := range metrics {
		ch <- metric
	}
}

func (c collector) Collect(ch chan<- prometheus.Metric) {
	stats, err := c.GetStats(context.Background())
	if err != nil {
		c.logger.Error("failed to get github stats", "err", err)
		return
	}

	for _, repoStat := range stats {
		c.logger.Debug("repo found", "repo", repoStat.Name)
		archived := fmt.Sprintf("%v", repoStat.Archived)
		ch <- prometheus.MustNewConstMetric(metrics["stars"], prometheus.GaugeValue, float64(repoStat.Stars), repoStat.Name, archived)
		ch <- prometheus.MustNewConstMetric(metrics["forks"], prometheus.GaugeValue, float64(repoStat.Forks), repoStat.Name, archived)
		ch <- prometheus.MustNewConstMetric(metrics["issues"], prometheus.GaugeValue, float64(repoStat.Issues), repoStat.Name, archived)
		ch <- prometheus.MustNewConstMetric(metrics["pulls"], prometheus.GaugeValue, float64(repoStat.PullRequests), repoStat.Name, archived)
	}
}
