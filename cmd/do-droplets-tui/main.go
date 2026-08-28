package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nexusriot/do-droplets-tui/internal/config"
	"github.com/nexusriot/do-droplets-tui/internal/do"
	"github.com/nexusriot/do-droplets-tui/internal/gradient"
	"github.com/nexusriot/do-droplets-tui/internal/inference"
	"github.com/nexusriot/do-droplets-tui/internal/spaces"
	"github.com/nexusriot/do-droplets-tui/internal/tui"
)

// version is stamped in at build time by the Makefile
// (-X main.version=$(VERSION)); a `go build` with no ldflags reports "dev".
var version = "dev"

func main() {
	cfgPath := flag.String("config", "", "Path to config file (default: ~/.config/do-droplets-tui/config.json, then /etc/do-droplets-tui/config.json)")
	profile := flag.String("profile", "", "Named account profile to use (see `profiles` in the config)")
	showVersion := flag.Bool("version", false, "Print the version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("do-droplets-tui", version)
		return
	}

	cfg, err := config.Load(config.ResolvePath(*cfgPath))
	if err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}

	if *profile != "" {
		if err := cfg.SetActiveProfile(*profile); err != nil {
			fmt.Fprintln(os.Stderr, "ERROR:", err)
			os.Exit(1)
		}
	}

	token := cfg.ActiveToken()
	// Optional env override (handy for CI).
	if v := os.Getenv("DO_TOKEN"); v != "" {
		token = v
	}

	client, err := do.New(token)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}

	// The Gradient AI control plane rides on the same token and transport, so
	// it is available whenever the DigitalOcean client is.
	gradientClient := gradient.New(client)

	// Spaces is optional; without credentials its panes say so.
	var spacesClient *spaces.Client
	if cfg.Spaces.AccessKey != "" {
		sc, err := spaces.New(cfg.Spaces.AccessKey, cfg.Spaces.SecretKey, cfg.Spaces.Region)
		if err != nil {
			fmt.Fprintln(os.Stderr, "WARN spaces client:", err)
		} else {
			spacesClient = sc
		}
	}

	// Inference is optional; without a model access key the AI tab says so.
	var inferenceClient *inference.Client
	if cfg.Inference.ModelAccessKey != "" {
		ic, err := inference.New(cfg.Inference.ModelAccessKey, cfg.Inference.BaseURL)
		if err != nil {
			fmt.Fprintln(os.Stderr, "WARN inference client:", err)
		} else {
			inferenceClient = ic
		}
	}

	m := tui.NewModel(client, tui.Options{
		DefaultRegion: cfg.UI.DefaultRegion,
		DefaultSize:   cfg.UI.DefaultSize,
		DefaultImage:  cfg.UI.DefaultImage,
		DefaultTags:   cfg.UI.DefaultTags,
		DefaultIPv6:   cfg.UI.DefaultIPv6,
		AgentURL:      cfg.Gradient.AgentURL,
		AgentKey:      cfg.Gradient.AgentKey,
	}, spacesClient, inferenceClient, gradientClient)

	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "run error:", err)
		os.Exit(1)
	}
}
