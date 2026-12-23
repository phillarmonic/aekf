package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Config is process-level memory-root and catalog settings.
type Config struct {
	Root                   string
	DBPath                 string
	AllowHumanVerification bool
}

func parseConfig(args []string) (Config, error) {
	cfg := Config{
		Root: os.Getenv("AEKF_MEMORY_ROOT"),
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		need := func(flag string) (string, error) {
			if i+1 >= len(args) {
				return "", fmt.Errorf("%s requires a value", flag)
			}
			i++
			// #nosec G602 -- i+1 is guarded above
			return args[i], nil
		}
		switch a {
		case "-root", "--root":
			v, err := need(a)
			if err != nil {
				return Config{}, err
			}
			cfg.Root = v
		case "-db", "--db":
			v, err := need(a)
			if err != nil {
				return Config{}, err
			}
			cfg.DBPath = v
		case "-allow-human-verification", "--allow-human-verification":
			cfg.AllowHumanVerification = true
		case "-h", "--help", "help":
			return Config{}, errHelp
		default:
			if strings.HasPrefix(a, "-") {
				return Config{}, fmt.Errorf("unknown flag %q", a)
			}
			return Config{}, fmt.Errorf("unexpected argument %q", a)
		}
	}
	if cfg.Root == "" {
		wd, err := os.Getwd()
		if err != nil {
			return Config{}, err
		}
		cfg.Root = wd
	}
	abs, err := filepath.Abs(cfg.Root)
	if err != nil {
		return Config{}, err
	}
	cfg.Root = abs
	if cfg.DBPath == "" {
		cfg.DBPath = filepath.Join(cfg.Root, ".aekf", "index.sqlite")
	} else if cfg.DBPath != ":memory:" && !filepath.IsAbs(cfg.DBPath) {
		cfg.DBPath = filepath.Join(cfg.Root, cfg.DBPath)
	}
	if cfg.DBPath != ":memory:" {
		dbAbs, err := filepath.Abs(cfg.DBPath)
		if err != nil {
			return Config{}, err
		}
		cfg.DBPath = dbAbs
	}
	return cfg, nil
}
