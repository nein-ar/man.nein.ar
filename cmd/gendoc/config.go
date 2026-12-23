package main

import (
	"fmt"
	"os"

	"github.com/pelletier/go-toml/v2"
)

// config is the man table of config.toml, beside what dejot reads there
type config struct {
	Dump    string     `toml:"dump"`
	Locales []string   `toml:"locales"`
	LimitMB int64      `toml:"limit_mb"`
	Systems []system   `toml:"system"`
	Docs    []docGroup `toml:"docs"`
}

// system is one set of manual pages, taken from a release of the manned.org
// dump or from a directory of sources
type system struct {
	ID       string `toml:"id"`
	Name     string `toml:"name"`
	Release  string `toml:"release"`
	Dir      string `toml:"dir"`
	Packages string `toml:"packages"` // only packages whose names start so
	ByPkg    bool   `toml:"by_package"`
}

type docGroup struct {
	Name  string   `toml:"name"`
	Files []string `toml:"files"`
}

func loadConfig(path string) (*config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var file struct {
		Man config `toml:"man"`
	}
	if err := toml.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(file.Man.Systems) == 0 {
		return nil, fmt.Errorf("%s: no man.system", path)
	}
	return &file.Man, nil
}
