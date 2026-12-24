package main

import (
	"path/filepath"
	"strings"
)

const (
	productionSite  = "https://tok.my"
	developmentSite = "https://subaihubda.koudingvip.com"
	previewSite     = "https://tokenpre.koudingvip.com"
)

// Only a leading flag selects a site. Never persist a selection or trust a
// supplied URL, shell variable, previous session or project file.
func selectSite(args []string) (string, []string, error) {
	site := origin
	if len(args) > 0 && args[0] == "--env" {
		if len(args) < 2 {
			return "", nil, problem("invalid_environment")
		}
		switch args[1] {
		case "dev":
			site = developmentSite
		case "pre":
			site = previewSite
		case "prod":
			site = productionSite
		default:
			return "", nil, problem("invalid_environment")
		}
		args = args[2:]
	}
	for _, arg := range args {
		if arg == "--env" || strings.HasPrefix(arg, "--env=") {
			return "", nil, problem("invalid_environment")
		}
	}
	return site, args, nil
}

func siteSuffix(site string) string {
	switch site {
	case developmentSite:
		return "-dev"
	case previewSite:
		return "-pre"
	}
	return ""
}

func stateDir(home, site string) string {
	// 0.7 used subqcl for development only. Preserve its grants and backups.
	name := "subqcl"
	switch site {
	case productionSite:
		name += "-prod"
	case previewSite:
		name += "-pre"
	}
	return filepath.Join(home, ".config", name)
}
func (a app) mcpName() string { return "tok-local" + siteSuffix(a.site) }
func (a app) scopedArgs(command string) []string {
	return append(a.siteArgs(), command)
}
func (a app) siteArgs() []string {
	if suffix := siteSuffix(a.site); suffix != "" {
		return []string{"--env", suffix[1:]}
	}
	return nil
}

func (a app) npxArgs(release, command string) []string {
	return append([]string{"-y", "--include=optional", "--ignore-scripts", "subqcl@" + release}, a.scopedArgs(command)...)
}
func (a app) cli() string {
	if suffix := siteSuffix(a.site); suffix != "" {
		return "subqcl --env " + suffix[1:]
	}
	return "subqcl"
}
