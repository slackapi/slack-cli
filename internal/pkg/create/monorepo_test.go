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

package create

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/slackapi/slack-cli/internal/iostreams"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/spf13/afero"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// writeFiles creates each file, and its parent directories, under dirPath
func writeFiles(t *testing.T, fs afero.Fs, dirPath string, files []string) {
	for _, file := range files {
		filePath := filepath.Join(dirPath, file)
		require.NoError(t, fs.MkdirAll(filepath.Dir(filePath), 0755))
		require.NoError(t, afero.WriteFile(fs, filePath, []byte("{}"), 0644))
	}
}

func Test_extractSubdir(t *testing.T) {
	fs := afero.NewOsFs()
	parentDir := t.TempDir()
	projectDir := filepath.Join(parentDir, "my-app")
	writeFiles(t, fs, projectDir, []string{
		"README.md",
		"AGENTS.md",
		filepath.Join("claude-agent-sdk", "manifest.json"),
		filepath.Join("claude-agent-sdk", ".slack", "hooks.json"),
		filepath.Join("openai-agents-sdk", "manifest.json"),
	})

	err := extractSubdir(projectDir, "claude-agent-sdk", fs)
	require.NoError(t, err)

	for _, file := range []string{"manifest.json", filepath.Join(".slack", "hooks.json")} {
		_, err := fs.Stat(filepath.Join(projectDir, file))
		assert.NoError(t, err, "expected file %s to exist", file)
	}
	for _, file := range []string{"AGENTS.md", "README.md", "claude-agent-sdk", "openai-agents-sdk"} {
		_, err := fs.Stat(filepath.Join(projectDir, file))
		assert.True(t, os.IsNotExist(err), "expected file %s to be removed", file)
	}
	entries, err := afero.ReadDir(fs, parentDir)
	require.NoError(t, err)
	require.Len(t, entries, 1, "expected the temporary directory to be removed")
	assert.Equal(t, "my-app", entries[0].Name())
}

func Test_findProjectSubdirs(t *testing.T) {
	tests := map[string]struct {
		files    []string
		expected []string
	}{
		"returns nothing when the root is a project": {
			files: []string{
				"manifest.json",
				filepath.Join("apps", "manifest.json"),
			},
			expected: nil,
		},
		"returns nothing when the root is a deno project": {
			files: []string{
				"manifest.ts",
				filepath.Join(".slack", "hooks.json"),
			},
			expected: nil,
		},
		"returns nothing when no subdirectory is a project": {
			files: []string{
				"README.md",
				filepath.Join("docs", "README.md"),
			},
			expected: nil,
		},
		"returns each subdirectory that is a project sorted by name": {
			files: []string{
				"README.md",
				filepath.Join("vercel-ai-sdk", "manifest.json"),
				filepath.Join("claude-agent-sdk", ".slack", "hooks.json"),
				filepath.Join("docs", "README.md"),
				filepath.Join("openai-agents-sdk", "slack.json"),
			},
			expected: []string{"claude-agent-sdk", "openai-agents-sdk", "vercel-ai-sdk"},
		},
		"skips hidden and ignored directories": {
			files: []string{
				filepath.Join(".github", "manifest.json"),
				filepath.Join("node_modules", "manifest.json"),
				filepath.Join("app", "manifest.json"),
			},
			expected: []string{"app"},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			fs := afero.NewMemMapFs()
			writeFiles(t, fs, "/template", tc.files)
			subdirs, err := findProjectSubdirs(fs, "/template")
			require.NoError(t, err)
			assert.Equal(t, tc.expected, subdirs)
		})
	}
}

func Test_promptProjectSubdir(t *testing.T) {
	tests := map[string]struct {
		files     []string
		selection iostreams.SelectPromptResponse
		expected  string
		prompted  bool
	}{
		"returns nothing when the root is a project": {
			files: []string{
				"manifest.json",
			},
			expected: "",
		},
		"returns the only project subdirectory without a prompt": {
			files: []string{
				filepath.Join("app", "manifest.json"),
			},
			expected: "app",
		},
		"returns the selected project subdirectory": {
			files: []string{
				filepath.Join("claude-agent-sdk", "manifest.json"),
				filepath.Join("openai-agents-sdk", "manifest.json"),
			},
			selection: iostreams.SelectPromptResponse{Prompt: true, Index: 1, Option: "openai-agents-sdk"},
			expected:  "openai-agents-sdk",
			prompted:  true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			cm := shared.NewClientsMock()
			cm.AddDefaultMocks()
			cm.IO.On("SelectPrompt", mock.Anything, "Select an app from the template:", mock.Anything, mock.Anything).
				Return(tc.selection, nil)
			clients := shared.NewClientFactory(cm.MockClientFactory())
			clients.Config.Flags = pflag.NewFlagSet("test", pflag.ContinueOnError)
			clients.Config.Flags.String("subdir", "", "")
			writeFiles(t, clients.Fs, "/template", tc.files)

			subdir, err := promptProjectSubdir(ctx, clients, "/template")
			require.NoError(t, err)
			assert.Equal(t, tc.expected, subdir)
			if tc.prompted {
				cm.IO.AssertCalled(t, "SelectPrompt", mock.Anything, "Select an app from the template:",
					[]string{"claude-agent-sdk", "openai-agents-sdk"}, mock.Anything)
			} else {
				cm.IO.AssertNotCalled(t, "SelectPrompt", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			}
		})
	}
}
