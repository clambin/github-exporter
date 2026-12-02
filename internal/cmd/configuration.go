package cmd

import (
	"time"
)

type Configuration struct {
	Addr  string           `default:":9090" help:"Prometheus scraper address"`
	Git   GitConfiguration `embed:"" prefix:"git." envprefix:"GIT."`
	Repos ReposConfig      `embed:"" prefix:"repos." envprefix:"REPOS."`
	Debug bool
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
