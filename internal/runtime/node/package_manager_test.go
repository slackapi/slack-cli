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
	"errors"
	"path/filepath"
	"testing"

	"github.com/slackapi/slack-cli/internal/config"
	"github.com/slackapi/slack-cli/internal/hooks"
	"github.com/slackapi/slack-cli/internal/iostreams"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/slackdeps"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func Test_Node_InstallWithPackageManager(t *testing.T) {
	tests := map[string]struct {
		manifest   string
		files      []string
		command    string
		installErr error
	}{
		"selects pnpm from a Corepack declaration without upgrading hooks": {
			manifest: `{"packageManager":"pnpm@10.0.0+sha512.abc","devDependencies":{"@slack/cli-hooks":"1.0.0"}}`,
			files:    []string{"package-lock.json"},
			command:  "pnpm install",
		},
		"partial install still needs the other dependencies": {
			manifest: `{"packageManager":"pnpm@10.0.0","dependencies":{"@slack/bolt":"^5"},"devDependencies":{"@slack/cli-hooks":"2.0.0"}}`,
			files:    []string{"node_modules/@slack/cli-hooks/package.json", "node_modules/.bin/slack-cli-get-hooks"},
			command:  "pnpm install",
		},
		"missing hooks binary still needs an install": {
			manifest: `{"packageManager":"pnpm@10.0.0","devDependencies":{"@slack/cli-hooks":"2.0.0"}}`,
			files:    []string{"node_modules/@slack/cli-hooks/package.json"},
			command:  "pnpm install",
		},
		"Yarn Classic adds missing hooks": {
			manifest: `{"packageManager":"yarn@1.22.22"}`,
			command:  "yarn add -D @slack/cli-hooks",
		},
		"Yarn Classic workspace root explicitly permits adding hooks": {
			manifest: `{"packageManager":"yarn@1.22.22","private":true,"workspaces":["packages/*"]}`,
			command:  "yarn add -D -W @slack/cli-hooks",
		},
		"Yarn Berry workspace root does not accept Classic flags": {
			manifest: `{"packageManager":"yarn@4.0.0","private":true,"workspaces":["packages/*"]}`,
			command:  "yarn add -D @slack/cli-hooks",
		},
		"Yarn Berry keeps regular dependency": {
			manifest: `{"packageManager":"yarn@4.0.0","dependencies":{"@slack/cli-hooks":"^2.0.0"}}`,
			command:  "yarn install",
		},
		"pnpm lockfile": {
			manifest: `{}`, files: []string{"pnpm-lock.yaml"},
			command: "pnpm add -D @slack/cli-hooks",
		},
		"pnpm workspace root": {
			manifest: `{}`, files: []string{"pnpm-workspace.yaml"},
			command: "pnpm add -Dw @slack/cli-hooks",
		},
		"Bun lockfile": {
			manifest: `{}`, files: []string{"bun.lock"},
			command: "bun add -D @slack/cli-hooks",
		},
		"failed Bun install does not fall back to npm": {
			manifest: `{"packageManager":"bun@1.2.0","devDependencies":{"@slack/cli-hooks":"^2"}}`,
			command:  "bun install", installErr: errors.New("bun unavailable"),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			fs, os := slackdeps.NewFsMock(), slackdeps.NewOsMock()
			ios := iostreams.NewIOStreamsMock(config.NewConfig(fs, os), fs, os)
			ios.AddDefaultMocks()
			dir := filepath.Join("projects", "app")
			require.NoError(t, fs.MkdirAll(dir, 0755))
			require.NoError(t, afero.WriteFile(fs, filepath.Join(dir, "package.json"), []byte(tc.manifest), 0644))
			for _, file := range tc.files {
				path := filepath.Join(dir, file)
				require.NoError(t, fs.MkdirAll(filepath.Dir(path), 0755))
				require.NoError(t, afero.WriteFile(fs, path, nil, 0644))
			}
			executor := &hooks.MockHookExecutor{}
			executor.On("Execute", mock.Anything, mock.MatchedBy(func(opts hooks.HookExecOpts) bool {
				return opts.SkipSDKProtocol && opts.Directory == dir && opts.Hook.Name == "InstallProjectDependencies" && opts.Hook.Command == tc.command
			})).Run(func(args mock.Arguments) {
				if tc.installErr != nil {
					_, err := args.Get(1).(hooks.HookExecOpts).Stdout.Write([]byte("installer diagnostic"))
					require.NoError(t, err)
				}
			}).Return("", tc.installErr).Once()

			output, err := New().InstallProjectDependencies(ctx, dir, executor, ios, fs, os)
			executor.AssertExpectations(t)
			require.ErrorIs(t, err, tc.installErr)
			require.Contains(t, output, tc.command)
			if tc.installErr != nil {
				require.Contains(t, output, "Error installing dependencies")
				require.Contains(t, output, "installer diagnostic")
			} else {
				require.Contains(t, output, "Installed dependencies")
			}
		})
	}
}

func Test_Node_SkipInstalledHooks(t *testing.T) {
	fs, os := slackdeps.NewFsMock(), slackdeps.NewOsMock()
	ios := iostreams.NewIOStreamsMock(config.NewConfig(fs, os), fs, os)
	ctx := slackcontext.MockContext(t.Context())
	dir := "project"
	for file, contents := range map[string]string{
		"package.json": `{"packageManager":"pnpm@10.0.0","devDependencies":{"@slack/cli-hooks":"2.0.0"}}`,
		"node_modules/@slack/cli-hooks/package.json": `{"version":"2.0.0"}`,
		"node_modules/.bin/slack-cli-get-hooks":      "",
	} {
		path := filepath.Join(dir, file)
		require.NoError(t, fs.MkdirAll(filepath.Dir(path), 0755))
		require.NoError(t, afero.WriteFile(fs, path, []byte(contents), 0755))
	}
	executor := &hooks.MockHookExecutor{}
	output, err := New().InstallProjectDependencies(ctx, dir, executor, ios, fs, os)
	require.NoError(t, err)
	require.Contains(t, output, "Found package @slack/cli-hooks")
	executor.AssertNumberOfCalls(t, "Execute", 0)
}

func Test_nodeProject_YarnClassicLockfile(t *testing.T) {
	fs := slackdeps.NewFsMock()
	require.NoError(t, afero.WriteFile(fs, "package.json", []byte(`{"private":true,"workspaces":["apps/*"]}`), 0644))
	require.NoError(t, afero.WriteFile(fs, "yarn.lock", []byte("# THIS IS AN AUTOGENERATED FILE. DO NOT EDIT THIS FILE DIRECTLY.\n# yarn lockfile v1\n"), 0644))
	project, err := readNodeProject(fs, ".")
	require.NoError(t, err)
	require.Equal(t, "yarn add -D -W @slack/cli-hooks", project.installCommand())
}

func Test_readNodeProject(t *testing.T) {
	tests := map[string]struct {
		manifest string
		files    []string
		manager  string
		err      string
	}{
		"no hints":                            {manifest: `{}`, manager: "npm"},
		"npm lockfile":                        {manifest: `{}`, files: []string{"package-lock.json"}, manager: "npm"},
		"explicit npm takes precedence":       {manifest: `{"packageManager":"npm@10"}`, files: []string{"pnpm-lock.yaml"}, manager: "npm"},
		"Yarn lockfile":                       {manifest: `{}`, files: []string{"yarn.lock"}, manager: "yarn"},
		"legacy Bun lockfile":                 {manifest: `{}`, files: []string{"bun.lockb"}, manager: "bun"},
		"two lockfiles from the same manager": {manifest: `{}`, files: []string{"bun.lockb", "bun.lock"}, manager: "bun"},
		"conflicting lockfiles":               {manifest: `{}`, files: []string{"npm-shrinkwrap.json", "yarn.lock"}, err: "set packageManager"},
		"unsupported executable":              {manifest: `{"packageManager":"custom@1"}`, files: []string{"yarn.lock"}, err: "unsupported packageManager"},
		"not a command":                       {manifest: `{"packageManager":"pnpm --flag"}`, err: "unsupported packageManager"},
		"invalid manifest":                    {manifest: `{`, err: "package.json"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			fs := slackdeps.NewFsMock()
			require.NoError(t, afero.WriteFile(fs, "package.json", []byte(tc.manifest), 0644))
			for _, file := range tc.files {
				require.NoError(t, afero.WriteFile(fs, file, nil, 0644))
			}
			project, err := readNodeProject(fs, ".")
			if tc.err != "" {
				require.ErrorContains(t, err, tc.err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.manager, project.manager)
		})
	}
}
