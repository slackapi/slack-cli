// Copyright 2022-2026 Salesforce, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package node

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/slackapi/slack-cli/internal/hooks"
	"github.com/slackapi/slack-cli/internal/iostreams"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/spf13/afero"
)

type nodeProject struct {
	PackageManager       string            `json:"packageManager"`
	Dependencies         map[string]string `json:"dependencies"`
	DevDependencies      map[string]string `json:"devDependencies"`
	Workspaces           json.RawMessage   `json:"workspaces"`
	manager              string
	pnpmWorkspace        bool
	yarnClassicWorkspace bool
}

// readNodeProject limits detection to the project being installed, not its parent directory.
func readNodeProject(files afero.Fs, dir string) (nodeProject, error) {
	var project nodeProject
	data, err := afero.ReadFile(files, filepath.Join(dir, "package.json"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return project, slackerror.Wrap(err, slackerror.ErrUnableToOpenFile)
	}
	if err == nil {
		if err := json.Unmarshal(data, &project); err != nil {
			return project, fmt.Errorf("could not read package.json: %w", err)
		}
	}
	project.pnpmWorkspace, err = afero.Exists(files, filepath.Join(dir, "pnpm-workspace.yaml"))
	if err != nil {
		return project, slackerror.Wrap(err, slackerror.ErrUnableToOpenFile)
	}
	project.manager, err = project.detectPackageManager(files, dir)
	if project.manager == "yarn" && len(project.Workspaces) > 0 {
		project.yarnClassicWorkspace = project.isYarnClassic(files, dir)
	}
	return project, err
}

// detectPackageManager prefers an explicit Corepack declaration over lockfiles.
// Only recognized executable names, never version strings, reach the hook executor.
func (p nodeProject) detectPackageManager(files afero.Fs, dir string) (string, error) {
	if p.PackageManager != "" {
		name, _, _ := strings.Cut(p.PackageManager, "@")
		switch name {
		case "npm", "pnpm", "yarn", "bun":
			return name, nil
		default:
			return "", fmt.Errorf("unsupported packageManager %q in package.json; expected npm, pnpm, yarn or bun", name)
		}
	}

	var manager string
	for file, name := range map[string]string{
		"package-lock.json": "npm", "npm-shrinkwrap.json": "npm",
		"pnpm-lock.yaml": "pnpm", "yarn.lock": "yarn",
		"bun.lock": "bun", "bun.lockb": "bun",
	} {
		exists, err := afero.Exists(files, filepath.Join(dir, file))
		if err != nil {
			return "", slackerror.Wrap(err, slackerror.ErrUnableToOpenFile)
		}
		if !exists {
			continue
		}
		if manager != "" && manager != name {
			return "", errors.New("found lockfiles for multiple package managers; set packageManager in package.json")
		}
		manager = name
	}
	if manager != "" {
		return manager, nil
	}
	if p.pnpmWorkspace {
		return "pnpm", nil
	}
	return "npm", nil
}

// isYarnClassic checks the pinned major or the lockfile format. Yarn 2+ does not accept -W.
func (p nodeProject) isYarnClassic(files afero.Fs, dir string) bool {
	if _, version, ok := strings.Cut(p.PackageManager, "@"); ok {
		return version == "1" || strings.HasPrefix(version, "1.")
	}
	lock, err := files.Open(filepath.Join(dir, "yarn.lock"))
	if err != nil {
		return false
	}
	defer lock.Close()
	header, err := io.ReadAll(io.LimitReader(lock, 256))
	return err == nil && bytes.Contains(header, []byte("# yarn lockfile v1"))
}

// declaresHooks preserves the project's dependency range even on a fresh checkout.
func (p nodeProject) declaresHooks() bool {
	return p.DevDependencies[slackCLIHooksPkgName] != "" || p.Dependencies[slackCLIHooksPkgName] != ""
}

// dependenciesInstalled avoids reinstalling an initialized project. A partial
// node_modules tree or a missing hooks binary still needs an install.
func (p nodeProject) dependenciesInstalled(files afero.Fs, dir string) bool {
	if !p.declaresHooks() {
		return false
	}
	modules := filepath.Join(dir, "node_modules")
	for _, dependencies := range []map[string]string{p.Dependencies, p.DevDependencies} {
		for name := range dependencies {
			if !filepath.IsLocal(name) {
				return false
			}
			if info, err := files.Stat(filepath.Join(modules, name, "package.json")); err != nil || !info.Mode().IsRegular() {
				return false
			}
		}
	}
	for _, bin := range []string{"slack-cli-get-hooks", "slack-cli-get-hooks.cmd"} {
		if info, err := files.Stat(filepath.Join(modules, ".bin", bin)); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}

// installCommand uses a single install for pnpm, Yarn and Bun. Their add commands
// also install project dependencies, but would overwrite an existing hooks pin.
func (p nodeProject) installCommand() string {
	if p.declaresHooks() {
		return p.manager + " install"
	}
	if p.manager == "pnpm" && p.pnpmWorkspace {
		return "pnpm add -Dw " + slackCLIHooksPkgName
	}
	if p.yarnClassicWorkspace {
		return "yarn add -D -W " + slackCLIHooksPkgName
	}
	return p.manager + " add -D " + slackCLIHooksPkgName
}

// runPackageManager uses an internal hook to stream the package manager's output to debug logs.
func runPackageManager(ctx context.Context, command, dirPath string, hookExecutor hooks.HookExecutor, ios iostreams.IOStreamer) (string, error) {
	stdout := bytes.Buffer{}

	hookExecOpts := hooks.HookExecOpts{
		SkipSDKProtocol: true,
		Hook:            hooks.HookScript{Name: "InstallProjectDependencies", Command: command},
		Stdin:           ios.ReadIn(),
		Stdout:          &stdout,
		Directory:       dirPath,
	}

	_, err := hookExecutor.Execute(ctx, hookExecOpts)
	output := strings.TrimSpace(stdout.String())

	if err != nil {
		ios.PrintDebug(ctx, "Error executing '%s': %s", command, err)
	}
	return output, err
}
