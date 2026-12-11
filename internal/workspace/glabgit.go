package workspace

import (
	"context"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

// glabBin is the GitLab CLI; a seam for tests.
var glabBin = "glab"

// glabConfigTimeout bounds `glab config get host`, a local read.
const glabConfigTimeout = 5 * time.Second

// normalizeHost turns "https://gitlab.example.com/" into
// "gitlab.example.com"; "" when empty or unsafe to put in git config.
func normalizeHost(host string) string {
	host = strings.TrimRight(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(host), "https://"), "http://"), "/")
	if host == "" || strings.ContainsAny(host, " \t\r\n/\\'\"") {
		return ""
	}
	return strings.ToLower(host)
}

// glabConfigHost is glab's configured default host ("" when glab is
// missing or fails).
func glabConfigHost() string {
	ctx, cancel := context.WithTimeout(context.Background(), glabConfigTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, glabBin, "config", "get", "host").Output()
	if err != nil {
		return ""
	}
	return string(out)
}

// GitLabHosts are the GitLab hosts a coding task uses, most trusted first.
// This machine decides: its GITLAB_HOST, else glab's configured host
// ("gitlab.com" is glab's built-in default, so it means unset). The host
// ex sends (fallback) comes last. Normalized and de-duplicated.
func GitLabHosts(fallback string) []string {
	hosts := []string{}
	add := func(h string) {
		if h = normalizeHost(h); h != "" && !slices.Contains(hosts, h) {
			hosts = append(hosts, h)
		}
	}
	if h := normalizeHost(os.Getenv("GITLAB_HOST")); h != "" {
		add(h)
	} else if h := normalizeHost(glabConfigHost()); h != "gitlab.com" {
		add(h)
	}
	add(fallback)
	return hosts
}

// GlabGitEnv is the environment that lets a coding task's git sign in to
// the team's GitLab with the GitLab CLI's own sign-in on this machine
// (`glab auth git-credential`, which answers from glab's config or
// GITLAB_TOKEN): one credential helper per https://<host>, added after
// the entries the environment already carries, so the developer's own git
// config keeps working. Nothing is written to disk and no token passes
// through the runner. nil when there is no usable host or no glab.
func GlabGitEnv(hosts []string) []string {
	var valid []string
	for _, h := range hosts {
		if h = normalizeHost(h); h != "" && !slices.Contains(valid, h) {
			valid = append(valid, h)
		}
	}
	if len(valid) == 0 {
		return nil
	}
	bin, err := exec.LookPath(glabBin)
	if err != nil {
		return nil
	}
	n, _ := strconv.Atoi(os.Getenv("GIT_CONFIG_COUNT"))
	if n < 0 {
		n = 0
	}
	helper := "!'" + strings.ReplaceAll(bin, "'", `'\''`) + "' auth git-credential"
	env := []string{"GIT_CONFIG_COUNT=" + strconv.Itoa(n+len(valid))}
	for i, h := range valid {
		k := strconv.Itoa(n + i)
		env = append(env, "GIT_CONFIG_KEY_"+k+"=credential.https://"+h+".helper", "GIT_CONFIG_VALUE_"+k+"="+helper)
	}
	return env
}
