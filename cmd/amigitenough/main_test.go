// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The tests build the real binary and run it against a real git with an
// isolated configuration, so a dependency bump that changes how git is
// queried fails here.

var binaryPath string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "amigitenough-test")
	if err != nil {
		panic(err)
	}
	name := "amigitenough"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	binaryPath = filepath.Join(dir, name)
	build := exec.Command("go", "build", "-o", binaryPath, ".")
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		panic("building amigitenough: " + err.Error())
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

const goodGlobalConfig = `[pull]
	rebase = true
[rerere]
	enabled = true
[user]
	name = Test User
	email = test@example.com
[commit]
	template = ~/.git-commit-template.txt
`

type result struct {
	exitCode int
	stdout   string
	stderr   string
}

type runOptions struct {
	globalConfig string
	localConfig  string // when set, the binary runs inside a repo with this config
	args         []string
	noGit        bool
}

// run executes the binary with HOME, the global config file and the system
// config all pointed away from the machine running the tests.
func run(t *testing.T, opts runOptions) result {
	t.Helper()
	home := t.TempDir()
	globalPath := filepath.Join(home, ".gitconfig")
	if err := os.WriteFile(globalPath, []byte(opts.globalConfig), 0o600); err != nil {
		t.Fatal(err)
	}

	pathEnv := os.Getenv("PATH")
	if opts.noGit {
		pathEnv = t.TempDir()
	}
	env := []string{
		"PATH=" + pathEnv,
		"HOME=" + home,
		"USERPROFILE=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, "xdg"),
		"GIT_CONFIG_GLOBAL=" + globalPath,
		"GIT_CONFIG_NOSYSTEM=1",
	}
	for _, k := range []string{"SYSTEMROOT", "TMP", "TEMP", "TMPDIR"} {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}

	workDir := t.TempDir()
	if opts.localConfig != "" {
		initRepo := exec.Command("git", "init", "-q", workDir)
		initRepo.Env = env
		if out, err := initRepo.CombinedOutput(); err != nil {
			t.Fatalf("git init: %v: %s", err, out)
		}
		local := filepath.Join(workDir, ".git", "config")
		f, err := os.OpenFile(local, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.WriteString(opts.localConfig); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}

	cmd := exec.Command(binaryPath, opts.args...)
	cmd.Env = env
	cmd.Dir = workDir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		code = exitErr.ExitCode()
	} else if err != nil {
		t.Fatalf("running amigitenough: %v", err)
	}
	return result{code, stdout.String(), stderr.String()}
}

func TestValidation(t *testing.T) {
	cases := []struct {
		name         string
		opts         runOptions
		wantCode     int
		wantInStdout []string
	}{
		{
			name:         "all settings present",
			opts:         runOptions{globalConfig: goodGlobalConfig},
			wantCode:     0,
			wantInStdout: []string{"VALIDATION SUCCEEDED"},
		},
		{
			name:     "empty config",
			opts:     runOptions{},
			wantCode: PullRebaseNotEnabled | RerereNotEnabled | MissingIdentity | MissingCommitTemplate,
			wantInStdout: []string{
				"git config --global pull.rebase true",
				"git config --global rerere.enabled true",
				"git config --global commit.template",
				"git config --global user.name",
				"git config --global user.email",
				"VALIDATION FAILED",
			},
		},
		{
			name:         "pull.rebase missing",
			opts:         runOptions{globalConfig: strings.Replace(goodGlobalConfig, "rebase = true", "", 1)},
			wantCode:     PullRebaseNotEnabled,
			wantInStdout: []string{"git config --global pull.rebase true", "VALIDATION FAILED"},
		},
		{
			name:         "pull.rebase set to a value other than true",
			opts:         runOptions{globalConfig: strings.Replace(goodGlobalConfig, "rebase = true", "rebase = merges", 1)},
			wantCode:     PullRebaseNotEnabled,
			wantInStdout: []string{"git config --global pull.rebase true"},
		},
		{
			name:         "rerere missing",
			opts:         runOptions{globalConfig: strings.Replace(goodGlobalConfig, "enabled = true", "", 1)},
			wantCode:     RerereNotEnabled,
			wantInStdout: []string{"git config --global rerere.enabled true"},
		},
		{
			name:         "user.name missing",
			opts:         runOptions{globalConfig: strings.Replace(goodGlobalConfig, "name = Test User", "", 1)},
			wantCode:     MissingIdentity,
			wantInStdout: []string{"git config --global user.name"},
		},
		{
			name:         "user.email missing",
			opts:         runOptions{globalConfig: strings.Replace(goodGlobalConfig, "email = test@example.com", "", 1)},
			wantCode:     MissingIdentity,
			wantInStdout: []string{"git config --global user.email"},
		},
		{
			name:         "commit.template missing",
			opts:         runOptions{globalConfig: strings.Replace(goodGlobalConfig, "template = ~/.git-commit-template.txt", "", 1)},
			wantCode:     MissingCommitTemplate,
			wantInStdout: []string{"git config --global commit.template", "VALIDATION FAILED"},
		},
		{
			// commit.template must be global, so repository config does not count.
			name: "commit.template from repository config is not accepted",
			opts: runOptions{
				globalConfig: strings.Replace(goodGlobalConfig, "template = ~/.git-commit-template.txt", "", 1),
				localConfig:  "[commit]\n\ttemplate = ~/.git-commit-template.txt\n",
			},
			wantCode:     MissingCommitTemplate,
			wantInStdout: []string{"git config --global commit.template"},
		},
		{
			// Identity may come from non-global config such as an includeIf.
			name: "identity from repository config is accepted",
			opts: runOptions{
				globalConfig: "[pull]\n\trebase = true\n[rerere]\n\tenabled = true\n[commit]\n\ttemplate = ~/.git-commit-template.txt\n",
				localConfig:  "[user]\n\tname = Local User\n\temail = local@example.com\n",
			},
			wantCode:     0,
			wantInStdout: []string{"VALIDATION SUCCEEDED"},
		},
		{
			// pull.rebase and rerere must be global, so repository config does not count.
			name: "pull.rebase and rerere from repository config are not accepted",
			opts: runOptions{
				globalConfig: "[user]\n\tname = Test User\n\temail = test@example.com\n[commit]\n\ttemplate = ~/.git-commit-template.txt\n",
				localConfig:  "[pull]\n\trebase = true\n[rerere]\n\tenabled = true\n",
			},
			wantCode:     PullRebaseNotEnabled | RerereNotEnabled,
			wantInStdout: []string{"VALIDATION FAILED"},
		},
		{
			name:         "too many arguments",
			opts:         runOptions{globalConfig: goodGlobalConfig, args: []string{"extra"}},
			wantCode:     TooManyArgs,
			wantInStdout: []string{"Error: too many arguments."},
		},
		{
			name:         "git not on PATH",
			opts:         runOptions{globalConfig: goodGlobalConfig, noGit: true},
			wantCode:     CantFindGit,
			wantInStdout: []string{"Unable to find git executable"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := run(t, tc.opts)
			if got.exitCode != tc.wantCode {
				t.Errorf("exit code = %d, want %d\nstdout:\n%s\nstderr:\n%s", got.exitCode, tc.wantCode, got.stdout, got.stderr)
			}
			for _, want := range tc.wantInStdout {
				if !strings.Contains(got.stdout, want) {
					t.Errorf("stdout missing %q\nstdout:\n%s", want, got.stdout)
				}
			}
		})
	}
}

func TestVerbosePrintsGitCommands(t *testing.T) {
	got := run(t, runOptions{globalConfig: goodGlobalConfig, args: []string{"-verbose"}})
	if got.exitCode != 0 {
		t.Fatalf("exit code = %d, want 0\nstdout:\n%s\nstderr:\n%s", got.exitCode, got.stdout, got.stderr)
	}
	for _, want := range []string{
		"Running: git config --list",
		"Running: git config --global --get pull.rebase",
		"Running: git config --get user.email",
	} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("stderr missing %q\nstderr:\n%s", want, got.stderr)
		}
	}
}

func TestQuietByDefault(t *testing.T) {
	got := run(t, runOptions{globalConfig: goodGlobalConfig})
	if strings.Contains(got.stderr, "Running: ") {
		t.Errorf("git commands traced without -verbose:\n%s", got.stderr)
	}
}
