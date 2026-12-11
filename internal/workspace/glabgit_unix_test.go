//go:build !windows

package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// fakeGlab writes an executable "glab" into dir that logs its arguments to
// log; `config get host` prints $FAKE_GLAB_HOST (or fails when
// $FAKE_GLAB_FAIL is set) and `auth git-credential get` answers like the
// real helper.
func fakeGlab(t *testing.T, dir, log string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "glab")
	script := "#!/bin/sh\n" +
		"echo \"$*\" >> " + shellQuote(log) + "\n" +
		"if [ \"$1 $2 $3\" = \"config get host\" ]; then\n" +
		"  [ -n \"$FAKE_GLAB_FAIL\" ] && exit 1\n" +
		"  printf '%s\\n' \"$FAKE_GLAB_HOST\"; exit 0\n" +
		"fi\n" +
		"test \"$1 $2\" = \"auth git-credential\" || exit 1\n" +
		"test \"$3\" = get || exit 0\n" +
		"cat >/dev/null\n" +
		"echo username=oauth2\n" +
		"echo password=glpat-from-glab\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func withGlabBin(t *testing.T, bin string) {
	t.Helper()
	orig := glabBin
	t.Cleanup(func() { glabBin = orig })
	glabBin = bin
}

func TestNormalizeHost(t *testing.T) {
	for in, want := range map[string]string{
		"gitlab.example.com":           "gitlab.example.com",
		"https://gitlab.example.com/":  "gitlab.example.com",
		"http://gitlab.example.com":    "gitlab.example.com",
		"  GitLab.Example.com//  \n":   "gitlab.example.com",
		"gitlab.example.com:8443":      "gitlab.example.com:8443",
		"":                             "",
		"   ":                          "",
		"https://":                     "",
		"https:///":                    "",
		"gitlab.example.com/group":     "",
		"git lab.example.com":          "",
		"git\tlab":                     "",
		"gitlab'x":                     "",
		`gitlab"x`:                     "",
		`gitlab\x`:                     "",
		"gitlab.example.com\nevil.com": "",
	} {
		if got := normalizeHost(in); got != want {
			t.Errorf("normalizeHost(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGitLabHostsPrefersThisMachine(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	withGlabBin(t, fakeGlab(t, dir, log))
	unsetenv(t, "FAKE_GLAB_FAIL")

	// The sandbox's GITLAB_HOST wins; glab is not even asked.
	t.Setenv("GITLAB_HOST", "https://GitLab.Sandbox.example/")
	t.Setenv("FAKE_GLAB_HOST", "gitlab.config.example")
	if got := GitLabHosts("gitlab.ex.example"); !reflect.DeepEqual(got, []string{"gitlab.sandbox.example", "gitlab.ex.example"}) {
		t.Errorf("GITLAB_HOST: %v", got)
	}
	if b, _ := os.ReadFile(log); len(b) != 0 {
		t.Errorf("glab was asked with GITLAB_HOST set: %q", b)
	}
	// The same host from ex is not repeated.
	if got := GitLabHosts("http://gitlab.sandbox.example"); !reflect.DeepEqual(got, []string{"gitlab.sandbox.example"}) {
		t.Errorf("dedup: %v", got)
	}

	// No (usable) GITLAB_HOST: glab's configured host.
	for _, env := range []string{"", "bad host"} {
		t.Setenv("GITLAB_HOST", env)
		if got := GitLabHosts("gitlab.ex.example"); !reflect.DeepEqual(got, []string{"gitlab.config.example", "gitlab.ex.example"}) {
			t.Errorf("GITLAB_HOST=%q: %v", env, got)
		}
	}
	if b, _ := os.ReadFile(log); !strings.HasPrefix(string(b), "config get host\n") {
		t.Errorf("glab calls = %q", b)
	}
	unsetenv(t, "GITLAB_HOST")

	// glab's built-in default, empty output, a failure or no glab: unset,
	// so ex's host is all there is.
	t.Setenv("FAKE_GLAB_HOST", "gitlab.com")
	if got := GitLabHosts("gitlab.ex.example"); !reflect.DeepEqual(got, []string{"gitlab.ex.example"}) {
		t.Errorf("default gitlab.com: %v", got)
	}
	t.Setenv("FAKE_GLAB_HOST", "")
	if got := GitLabHosts("gitlab.ex.example"); !reflect.DeepEqual(got, []string{"gitlab.ex.example"}) {
		t.Errorf("empty output: %v", got)
	}
	t.Setenv("FAKE_GLAB_HOST", "gitlab.config.example")
	t.Setenv("FAKE_GLAB_FAIL", "1")
	if got := GitLabHosts("gitlab.ex.example"); !reflect.DeepEqual(got, []string{"gitlab.ex.example"}) {
		t.Errorf("glab failed: %v", got)
	}
	withGlabBin(t, filepath.Join(dir, "no-glab-here"))
	if got := GitLabHosts("gitlab.ex.example"); !reflect.DeepEqual(got, []string{"gitlab.ex.example"}) {
		t.Errorf("no glab: %v", got)
	}
	// gitlab.com from ex itself is a real choice, kept.
	if got := GitLabHosts("gitlab.com"); !reflect.DeepEqual(got, []string{"gitlab.com"}) {
		t.Errorf("ex says gitlab.com: %v", got)
	}
	// Nothing anywhere: an empty list.
	if got := GitLabHosts(" bad host "); got == nil || len(got) != 0 {
		t.Errorf("none: %#v", got)
	}
}

func TestGlabGitEnvAddsAHelperPerHost(t *testing.T) {
	unsetenv(t, "GIT_CONFIG_COUNT")
	dir := t.TempDir()
	bin := fakeGlab(t, dir, filepath.Join(dir, "log"))
	// glab is looked up on PATH like any command.
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	withGlabBin(t, "glab")

	helper := "GIT_CONFIG_VALUE_%s=!'" + bin + "' auth git-credential"
	for _, hosts := range [][]string{{"gitlab.example.com"}, {"https://gitlab.example.com/"}, {"http://gitlab.example.com", "", "bad host", "GITLAB.example.com"}} {
		want := []string{
			"GIT_CONFIG_COUNT=1",
			"GIT_CONFIG_KEY_0=credential.https://gitlab.example.com.helper",
			strings.Replace(helper, "%s", "0", 1),
		}
		if got := GlabGitEnv(hosts); !reflect.DeepEqual(got, want) {
			t.Errorf("GlabGitEnv(%q) =\n%v\nwant\n%v", hosts, got, want)
		}
	}
	want := []string{
		"GIT_CONFIG_COUNT=2",
		"GIT_CONFIG_KEY_0=credential.https://gitlab.sandbox.example.helper",
		strings.Replace(helper, "%s", "0", 1),
		"GIT_CONFIG_KEY_1=credential.https://gitlab.example.com:8443.helper",
		strings.Replace(helper, "%s", "1", 1),
	}
	if got := GlabGitEnv([]string{"gitlab.sandbox.example", "gitlab.example.com:8443"}); !reflect.DeepEqual(got, want) {
		t.Errorf("two hosts =\n%v\nwant\n%v", got, want)
	}
}

func TestGlabGitEnvIsNilWithoutAUsableHostOrGlab(t *testing.T) {
	dir := t.TempDir()
	withGlabBin(t, fakeGlab(t, dir, filepath.Join(dir, "log")))
	for _, hosts := range [][]string{nil, {}, {"", "   ", "https://"}, {"gitlab.example.com/group", "git lab", "gitlab'x", `gitlab"x`, `gitlab\x`}} {
		if got := GlabGitEnv(hosts); got != nil {
			t.Errorf("GlabGitEnv(%q) = %v, want nil", hosts, got)
		}
	}
	withGlabBin(t, filepath.Join(dir, "no-glab-here"))
	if got := GlabGitEnv([]string{"gitlab.example.com"}); got != nil {
		t.Errorf("without glab = %v, want nil", got)
	}
}

func TestGlabGitEnvAppendsAfterTheEnvironmentsOwnGitConfig(t *testing.T) {
	dir := t.TempDir()
	withGlabBin(t, fakeGlab(t, dir, filepath.Join(dir, "log")))
	for count, want := range map[string]struct{ count, first, second string }{
		"2":    {"4", "2", "3"},
		"0":    {"2", "0", "1"},
		"-4":   {"2", "0", "1"}, // nonsense counts start from zero
		"junk": {"2", "0", "1"},
	} {
		t.Setenv("GIT_CONFIG_COUNT", count)
		m := envMap(GlabGitEnv([]string{"gitlab.example.com", "gitlab.other.example"}))
		if m["GIT_CONFIG_COUNT"] != want.count ||
			m["GIT_CONFIG_KEY_"+want.first] != "credential.https://gitlab.example.com.helper" ||
			m["GIT_CONFIG_KEY_"+want.second] != "credential.https://gitlab.other.example.helper" ||
			!strings.HasSuffix(m["GIT_CONFIG_VALUE_"+want.second], "' auth git-credential") || len(m) != 5 {
			t.Errorf("GIT_CONFIG_COUNT=%s: %v", count, m)
		}
	}
}

func TestGlabGitEnvQuotesAPathWithASingleQuote(t *testing.T) {
	unsetenv(t, "GIT_CONFIG_COUNT")
	dir := filepath.Join(t.TempDir(), "o'glab bin")
	bin := fakeGlab(t, dir, filepath.Join(t.TempDir(), "log"))
	withGlabBin(t, bin)
	want := "!'" + strings.ReplaceAll(bin, "'", `'\''`) + "' auth git-credential"
	if m := envMap(GlabGitEnv([]string{"gitlab.example.com"})); m["GIT_CONFIG_VALUE_0"] != want {
		t.Fatalf("value = %q, want %q", m["GIT_CONFIG_VALUE_0"], want)
	}
}

// credentialFill runs a real `git credential fill` for https://<host> with
// env on top of the sandboxed environment.
func credentialFill(t *testing.T, env []string, host string) (string, error) {
	t.Helper()
	cmd := exec.Command("git", "credential", "fill")
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin = strings.NewReader("protocol=https\nhost=" + host + "\n\n")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// TestGitSignsInThroughGlabForTheTeamsHostsOnly drives real git: with the
// env GlabGitEnv returns, git asks the (fake) glab for the team's hosts,
// keeps the developer's own helper for another host, and asks nobody for
// the rest.
func TestGitSignsInThroughGlabForTheTeamsHostsOnly(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	global := filepath.Join(home, ".gitconfig")
	if err := os.WriteFile(global, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	for _, k := range []string{"GIT_ASKPASS", "SSH_ASKPASS", "GIT_CONFIG_PARAMETERS", "GIT_DIR"} {
		unsetenv(t, k)
	}
	// The developer's own helper for another host, carried in the env.
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "credential.https://own.example.helper")
	t.Setenv("GIT_CONFIG_VALUE_0", "!f() { echo username=me; echo password=own-secret; }; f")

	log := filepath.Join(t.TempDir(), "glab.log")
	withGlabBin(t, fakeGlab(t, filepath.Join(t.TempDir(), "it's glab"), log))
	env := GlabGitEnv([]string{"https://gitlab.example.com", "gitlab.sandbox.example"})
	if env == nil {
		t.Fatal("no env")
	}

	for i, host := range []string{"gitlab.example.com", "gitlab.sandbox.example"} {
		out, err := credentialFill(t, env, host)
		if err != nil || !strings.Contains(out, "username=oauth2\n") || !strings.Contains(out, "password=glpat-from-glab\n") {
			t.Fatalf("team host %s: err=%v out=%q", host, err, out)
		}
		if got, _ := os.ReadFile(log); string(got) != strings.Repeat("auth git-credential get\n", i+1) {
			t.Fatalf("glab calls = %q", got)
		}
	}

	out, err := credentialFill(t, env, "own.example")
	if err != nil || !strings.Contains(out, "password=own-secret\n") {
		t.Fatalf("own host: err=%v out=%q", err, out)
	}

	out, err = credentialFill(t, env, "github.com")
	if err == nil || strings.Contains(out, "password=") {
		t.Fatalf("other host got a credential: err=%v out=%q", err, out)
	}
	if got, _ := os.ReadFile(log); string(got) != strings.Repeat("auth git-credential get\n", 2) {
		t.Fatalf("glab was asked about another host: %q", got)
	}
}
