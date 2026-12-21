# github-exporter
![GitHub tag (latest by date)](https://img.shields.io/github/v/tag/clambin/github-exporter?color=green&label=Release&style=plastic)
![Build)](https://github.com/clambin/github-exporter/workflows/Build/badge.svg)
![Codecov](https://img.shields.io/codecov/c/gh/clambin/github-exporter?style=plastic)
![Go Report Card](https://goreportcard.com/badge/github.com/clambin/github-exporter)

Prometheus exporter for GitHub repositories.

github-exporter collects statistics (stars, forks, open issues & open pull requests) for a set of GitHub repositories
and reports them in two ways:

* as Prometheus metrics, on the `/metrics` endpoint;
* as JSON, on the `/datasource` endpoint, so github-exporter can be used as a backend for the
  [Grafana Infinity datasource](https://grafana.com/grafana/plugins/yesoreyeram-infinity-datasource/).

Both reporters are enabled by default and can be switched off individually (see [Configuration](#configuration)).

## Installation
Binaries are available on the [release](https://github.com/clambin/github-exporter/releases) page. Container images are available on [ghcr.io](https://ghcr.io/clambin/github-exporter).

## Usage
### Command-line options
The following command-line arguments can be passed:

```
Usage: github-exporter [flags]

Flags:
  -h, --help                      Show context-sensitive help.
  -c, --config="/etc/github-exporter/config.yaml"
                                  Path to configuration file
      --addr=":9090"              Prometheus scraper address
      --git.token=STRING          GitHub token for API calls
                                  ($GITHUB_EXPORTER_GIT.TOKEN)
      --git.cache=15m             Cache duration
      --repos.user=REPOS.USER,...
                                  GitHub users to collect
      --repos.repos=REPOS.REPOS,...
                                  GitHub repositories to collect
      --repos.include-archived    include archives repos
      --endpoints.metrics         Report GitHub stats as Prometheus metrics
      --endpoints.datasource      Report GitHub stats as datasource
      --debug
  -v, --version                   Print the application version and exit
```

Both `--endpoints.metrics` and `--endpoints.datasource` default to `true`. Use e.g. `--endpoints.metrics=false` to disable a reporter.

### Configuration
The configuration file contains the following options:

```
# set debug to true to log debug messages
debug: false
# listener address for the /metrics and /datasource endpoints
addr: :9090
# this section lists all repos to be monitored. Repos can be specified in the `repos` section as an individual
# repo (in owner/name format), or in the `user` section, which will monitor all repos for that user.
# notes: 
#   - duplicate repos are reported only once
#   - organizations are currently not supported
repos:
  user:
    - clambin
  repos:
    - clambin/github-exporter
  # set include-archived to true to report on archived repos. By default, these are not reported on.
  include-archived: false
git:
  # token contains your GitHub token to access the GitHub API.
  token: <your-token>
  # cache specifies how long to cache GitHub information. Set to 0 to disable caching.
  cache: 15m
# endpoints determines how GitHub statistics are reported.
endpoints:
  # metrics reports statistics as Prometheus metrics on /metrics
  metrics: true
  # datasource reports statistics as JSON on /datasource
  datasource: true
```

Options can also be set through environment variables, prefixed with `GITHUB_EXPORTER_` (e.g. `GITHUB_EXPORTER_GIT.TOKEN`).

## Prometheus metrics

When `endpoints.metrics` is enabled, the following metrics are reported:

| metric | type |  labels | help |
| --- | --- |  --- | --- |
| github_exporter_forks | GAUGE | archived, repo|Total number of forks |
| github_exporter_issues | GAUGE | archived, repo|Total number of open issues |
| github_exporter_pulls | GAUGE | archived, repo|Total number of open pull requests |
| github_exporter_stars | GAUGE | archived, repo|Total number of stars |

The `repo` label contains the repository's full name (i.e. `owner/name`).

Additionally, the following metrics are always reported, measuring github-exporter's calls to the GitHub API:

| metric | type |  labels | help |
| --- | --- |  --- | --- |
| github_exporter_http_request_duration_seconds | SUMMARY | code, method|duration of http requests |
| github_exporter_http_requests_total | COUNTER | code, method|total number of http requests |
| github_exporter_inflight_requests | GAUGE | stage |number of requests currently in flight |
| github_exporter_inflight_requests_max | GAUGE | stage |highest number of in flight requests |

The `stage` label is either `pre` (measured before the rate limiter, so including requests still waiting to be sent) or `post` (requests actually sent to GitHub).

## Grafana Infinity datasource

When `endpoints.datasource` is enabled, the `/datasource` endpoint returns the statistics for all monitored repos as JSON:

```json
[
  {
    "Name": "clambin/github-exporter",
    "Stars": 4,
    "Issues": 1,
    "PullRequests": 2,
    "Forks": 1,
    "Archived": false
  }
]
```

To use this in Grafana, add an Infinity datasource and create a query of type `JSON`, source `URL`,
with the URL pointing to `http://<github-exporter-host>:9090/datasource`.

Note: `Issues` excludes open pull requests.

## Authors

* **Christophe Lambin**

## License

This project is licensed under the MIT License - see the [LICENSE.md](LICENSE.md) file for details.
