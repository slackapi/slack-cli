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
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/slackapi/slack-cli/internal/config"
	"github.com/slackapi/slack-cli/internal/experiment"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/slackapi/slack-cli/internal/slackhttp"
	"github.com/slackapi/slack-cli/internal/style"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestCreate(t *testing.T) {
	assert.True(t, true, "should be true")
}

func TestGetProjectDirectoryName(t *testing.T) {
	tests := map[string]struct {
		input    string
		expected string
		hasError bool
	}{
		"empty name returns error": {
			input:    "",
			hasError: true,
		},
		"simple kebab-case name": {
			input:    "my-app",
			expected: "my-app",
		},
		"spaces replaced with hyphens": {
			input:    "my cool app",
			expected: "my-cool-app",
		},
		"leading and trailing spaces trimmed": {
			input:    "  my-app  ",
			expected: "my-app",
		},
		"uppercase converted to lowercase": {
			input:    "My Slack App",
			expected: "my-slack-app",
		},
		"mixed case normalized": {
			input:    "My-Slack-App",
			expected: "my-slack-app",
		},
		"special characters replaced with dashes": {
			input:    "my_app!@#test",
			expected: "my-app-test",
		},
		"consecutive special characters collapsed to single dash": {
			input:    "my---app",
			expected: "my-app",
		},
		"leading and trailing special characters trimmed": {
			input:    "---my-app---",
			expected: "my-app",
		},
		"dots converted to dashes": {
			input:    ".my-app",
			expected: "my-app",
		},
		"only special characters returns error": {
			input:    "!!!",
			hasError: true,
		},
		"numbers preserved": {
			input:    "app123",
			expected: "app123",
		},
		"complex mixed input": {
			input:    "  My Cool App! (v2)  ",
			expected: "my-cool-app-v2",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			result, err := getAppDirName(tc.input)
			if tc.hasError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tc.expected, result)
			}
		})
	}
}

func TestParseAppPath(t *testing.T) {
	tests := map[string]struct {
		input           string
		expectedPath    string
		expectedDisplay string
		hasError        bool
	}{
		"simple kebab-case name": {
			input:           "my-app",
			expectedPath:    "my-app",
			expectedDisplay: "my-app",
		},
		"name with spaces": {
			input:           "My Cool App",
			expectedPath:    "my-cool-app",
			expectedDisplay: "My Cool App",
		},
		"relative path with simple name": {
			input:           "path/to/my-app",
			expectedPath:    filepath.Join("path", "to", "my-app"),
			expectedDisplay: "my-app",
		},
		"relative path with spaced name": {
			input:           "path/to/My App",
			expectedPath:    filepath.Join("path", "to", "my-app"),
			expectedDisplay: "My App",
		},
		"dot-prefixed path": {
			input:           "./my-app",
			expectedPath:    "my-app",
			expectedDisplay: "my-app",
		},
		"absolute path": {
			input:           "/abs/path/app",
			expectedPath:    filepath.Join("/abs", "path", "app"),
			expectedDisplay: "app",
		},
		"single directory depth": {
			input:           "projects/my-app",
			expectedPath:    filepath.Join("projects", "my-app"),
			expectedDisplay: "my-app",
		},
		"uppercase in nested path": {
			input:           "projects/My Slack App",
			expectedPath:    filepath.Join("projects", "my-slack-app"),
			expectedDisplay: "My Slack App",
		},
		"trailing slash is trimmed": {
			input:           "path/to/my-app/",
			expectedPath:    filepath.Join("path", "to", "my-app"),
			expectedDisplay: "my-app",
		},
		"empty string returns error": {
			input:    "",
			hasError: true,
		},
		"whitespace only returns error": {
			input:    "   ",
			hasError: true,
		},
		"basename with only special chars returns error": {
			input:    "path/to/!!!",
			hasError: true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			appPath, displayName, err := parseAppPath(tc.input)
			if tc.hasError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tc.expectedPath, appPath)
				assert.Equal(t, tc.expectedDisplay, displayName)
			}
		})
	}
}

func Test_parentDirExists(t *testing.T) {
	var exists bool
	var err error

	// Current directory should exist
	exists, err = parentDirExists("pkg")
	assert.True(t, exists, "should exist")
	assert.Nil(t, err, "should not return an error")

	// Random directory should not exist
	exists, err = parentDirExists(`path/to/my-app`)
	assert.False(t, exists, "should not exist")
	assert.Nil(t, err, "should not return an error")

	// Dot notation for current directory (.) should exist
	exists, err = parentDirExists(`.`)
	assert.True(t, exists, "should exist")
	assert.Nil(t, err, "should not return an error")

	// Dot notation for parent directory (..) should exist
	exists, err = parentDirExists(`..`)
	assert.True(t, exists, "should exist")
	assert.Nil(t, err, "should not return an error")

	// Path nested under a file should not exist
	filePath := filepath.Join(t.TempDir(), "README.md")
	require.NoError(t, os.WriteFile(filePath, []byte{}, 0o644))
	exists, err = parentDirExists(filepath.Join(filePath, "sub", "my-app"))
	assert.False(t, exists, "should not exist")
	assert.Nil(t, err, "should not return an error")
}

func Test_generateGitZipFileURL(t *testing.T) {
	tests := map[string]struct {
		templateURL         string
		gitBranch           string
		expectedURL         string
		setupHTTPClientMock func(*slackhttp.HTTPClientMock)
	}{
		"Returns the zip URL using the main branch when no branch is provided": {
			templateURL: "https://github.com/slack-samples/deno-starter-template",
			gitBranch:   "",
			expectedURL: "https://github.com/slack-samples/deno-starter-template/archive/refs/heads/main.zip",
			setupHTTPClientMock: func(httpClientMock *slackhttp.HTTPClientMock) {
				res := slackhttp.MockHTTPResponse(http.StatusOK, "OK")
				httpClientMock.On("Head", mock.Anything).Return(res, nil)
			},
		},
		"Returns the zip URL using the master branch when no branch is provided and main branch doesn't exist": {
			templateURL: "https://github.com/slack-samples/deno-starter-template",
			gitBranch:   "",
			expectedURL: "https://github.com/slack-samples/deno-starter-template/archive/refs/heads/master.zip",
			setupHTTPClientMock: func(httpClientMock *slackhttp.HTTPClientMock) {
				res := slackhttp.MockHTTPResponse(http.StatusOK, "OK")
				httpClientMock.On("Head", "https://github.com/slack-samples/deno-starter-template/archive/refs/heads/main.zip").Return(nil, fmt.Errorf("HttpClient error"))
				httpClientMock.On("Head", "https://github.com/slack-samples/deno-starter-template/archive/refs/heads/master.zip").Return(res, nil)
			},
		},
		"Returns the zip URL using the specified branch when a branch is provided": {
			templateURL: "https://github.com/slack-samples/deno-starter-template",
			gitBranch:   "pre-release-0316",
			expectedURL: "https://github.com/slack-samples/deno-starter-template/archive/refs/heads/pre-release-0316.zip",
			setupHTTPClientMock: func(httpClientMock *slackhttp.HTTPClientMock) {
				res := slackhttp.MockHTTPResponse(http.StatusOK, "OK")
				httpClientMock.On("Head", mock.Anything).Return(res, nil)
			},
		},
		"Returns an empty string when the HTTP status code is not 200": {
			templateURL: "https://github.com/slack-samples/deno-starter-template",
			gitBranch:   "",
			expectedURL: "",
			setupHTTPClientMock: func(httpClientMock *slackhttp.HTTPClientMock) {
				res := slackhttp.MockHTTPResponse(http.StatusNotFound, "Not Found")
				httpClientMock.On("Head", mock.Anything).Return(res, nil)
			},
		},
		"Returns an empty string when the HTTPClient has an error": {
			templateURL: "https://github.com/slack-samples/deno-starter-template",
			gitBranch:   "",
			expectedURL: "",
			setupHTTPClientMock: func(httpClientMock *slackhttp.HTTPClientMock) {
				httpClientMock.On("Head", mock.Anything).Return(nil, fmt.Errorf("HTTPClient error"))
			},
		},
		"Returns the zip URL with .git suffix removed": {
			templateURL: "https://github.com/slack-samples/deno-starter-template.git",
			gitBranch:   "",
			expectedURL: "https://github.com/slack-samples/deno-starter-template/archive/refs/heads/main.zip",
			setupHTTPClientMock: func(httpClientMock *slackhttp.HTTPClientMock) {
				res := slackhttp.MockHTTPResponse(http.StatusOK, "OK")
				httpClientMock.On("Head", mock.Anything).Return(res, nil)
			},
		},
		"Returns the zip URL with .git inside URL preserved": {
			templateURL: "https://github.com/slack-samples/deno.git-starter-template",
			gitBranch:   "",
			expectedURL: "https://github.com/slack-samples/deno.git-starter-template/archive/refs/heads/main.zip",
			setupHTTPClientMock: func(httpClientMock *slackhttp.HTTPClientMock) {
				res := slackhttp.MockHTTPResponse(http.StatusOK, "OK")
				httpClientMock.On("Head", mock.Anything).Return(res, nil)
			},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Create mocks
			httpClientMock := &slackhttp.HTTPClientMock{}
			tc.setupHTTPClientMock(httpClientMock)

			// Execute
			url := generateGitZipFileURL(httpClientMock, tc.templateURL, tc.gitBranch)

			// Assertions
			assert.Equal(t, tc.expectedURL, url)
		})
	}
}

func Test_getAvailableDir(t *testing.T) {
	tests := map[string]struct {
		existing    []string
		files       []string
		locked      []string
		dirName     string
		expected    string
		wantErr     bool
		wantErrCode string
	}{
		"returns the path when the directory does not exist": {
			dirName:  "my-app",
			expected: "my-app",
		},
		"appends a number when the directory already exists": {
			existing: []string{"my-app"},
			dirName:  "my-app",
			expected: "my-app-1",
		},
		"skips numbered directories that already exist": {
			existing: []string{"my-app", "my-app-1", "my-app-2"},
			dirName:  "my-app",
			expected: "my-app-3",
		},
		"returns an error when the parent directory does not exist": {
			dirName:     filepath.Join("missing", "my-app"),
			wantErr:     true,
			wantErrCode: slackerror.ErrAppDirectoryAccess,
		},
		"returns an error when the parent path is a file": {
			files:       []string{"README.md"},
			dirName:     filepath.Join("README.md", "my-app"),
			wantErr:     true,
			wantErrCode: slackerror.ErrAppDirectoryAccess,
		},
		"returns an error when the parent path is nested under a file": {
			files:       []string{"README.md"},
			dirName:     filepath.Join("README.md", "sub", "my-app"),
			wantErr:     true,
			wantErrCode: slackerror.ErrAppDirectoryAccess,
		},
		"returns an error when the parent directory cannot be read": {
			locked:      []string{"locked"},
			dirName:     filepath.Join("locked", "sub", "my-app"),
			wantErr:     true,
			wantErrCode: slackerror.ErrAppDirectoryAccess,
		},
		"returns an error when every numbered directory already exists": {
			existing: func() []string {
				dirs := []string{"my-app"}
				for i := 1; i < 100; i++ {
					dirs = append(dirs, fmt.Sprintf("my-app-%d", i))
				}
				return dirs
			}(),
			dirName: "my-app",
			wantErr: true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			baseDir := t.TempDir()
			for _, dir := range tc.existing {
				require.NoError(t, os.Mkdir(filepath.Join(baseDir, dir), 0o755))
			}
			for _, file := range tc.files {
				require.NoError(t, os.WriteFile(filepath.Join(baseDir, file), []byte{}, 0o644))
			}
			for _, dir := range tc.locked {
				if runtime.GOOS == "windows" || os.Geteuid() == 0 {
					t.Skip("directory permissions are not enforced here")
				}
				lockedDir := filepath.Join(baseDir, dir)
				require.NoError(t, os.Mkdir(lockedDir, 0o000))
				t.Cleanup(func() { _ = os.Chmod(lockedDir, 0o755) })
			}
			dirPath, err := getAvailableDir(t.Context(), filepath.Join(baseDir, tc.dirName))
			if tc.wantErr {
				require.Error(t, err)
				if tc.wantErrCode != "" {
					assert.Equal(t, tc.wantErrCode, slackerror.ToSlackError(err).Code)
				}
				assert.Empty(t, dirPath)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, filepath.Join(baseDir, tc.expected), dirPath)
		})
	}
}

func TestCreateGitArgs(t *testing.T) {
	var testGitArgs, expectedArgs []string

	templatePath := "git://github.com:slackapi/bolt-js-getting-started-app"

	// TemplateURLFlag
	testGitArgs = createGitArgs(templatePath, "./", "")
	expectedArgs = []string{"clone", "--depth=1", "git://github.com:slackapi/bolt-js-getting-started-app", "./"}
	assert.Equal(t, expectedArgs, testGitArgs)

	// GitBranchFlag
	testGitArgs = createGitArgs(templatePath, "./", "test-branch")
	expectedArgs = []string{"clone", "--depth=1", "git://github.com:slackapi/bolt-js-getting-started-app", "./", "--branch", "test-branch"}
	assert.Equal(t, expectedArgs, testGitArgs)

	// GitBranchFlag as empty string
	testGitArgs = createGitArgs(templatePath, "./", "    ")
	expectedArgs = []string{"clone", "--depth=1", "git://github.com:slackapi/bolt-js-getting-started-app", "./"}
	assert.Equal(t, expectedArgs, testGitArgs)
}

func TestNormalizeSubdir(t *testing.T) {
	tests := map[string]struct {
		input       string
		expected    string
		expectError bool
	}{
		"empty string returns empty": {
			input:    "",
			expected: "",
		},
		"dot returns empty": {
			input:    ".",
			expected: "",
		},
		"slash returns empty": {
			input:    "/",
			expected: "",
		},
		"double slash returns empty": {
			input:    "//",
			expected: "",
		},
		"simple subdir": {
			input:    "pydantic-ai/",
			expected: "pydantic-ai",
		},
		"dot-prefixed subdir": {
			input:    "./my-app",
			expected: "my-app",
		},
		"nested subdir": {
			input:    "apps/my-app",
			expected: filepath.FromSlash("apps/my-app"),
		},
		"parent traversal is rejected": {
			input:       "../escape",
			expectError: true,
		},
		"nested parent traversal is rejected": {
			input:       "foo/../../escape",
			expectError: true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			result, err := normalizeSubdir(tc.input)
			if tc.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tc.expected, result)
			}
		})
	}
}

func TestCreateAppFromSubdir(t *testing.T) {
	tests := map[string]struct {
		setupTemplate func(t *testing.T, fs afero.Fs) string
		subdir        string
		expectError   bool
		errorContains string
		expectFiles   []string
	}{
		"extracts subdirectory from local template": {
			setupTemplate: func(t *testing.T, fs afero.Fs) string {
				tmpDir := t.TempDir()
				// Create a subdirectory with a file
				subdir := filepath.Join(tmpDir, "apps", "my-app")
				require.NoError(t, fs.MkdirAll(subdir, 0755))
				require.NoError(t, afero.WriteFile(fs, filepath.Join(subdir, "manifest.json"), []byte(`{}`), 0644))
				// Create a file at root that should NOT be copied
				require.NoError(t, afero.WriteFile(fs, filepath.Join(tmpDir, "README.md"), []byte("root readme"), 0644))
				return tmpDir
			},
			subdir:      "apps/my-app",
			expectFiles: []string{"manifest.json"},
		},
		"returns error for nonexistent subdirectory": {
			setupTemplate: func(t *testing.T, fs afero.Fs) string {
				return t.TempDir()
			},
			subdir:        "nonexistent",
			expectError:   true,
			errorContains: "was not found in the template",
		},
		"returns error when subdir path is a file": {
			setupTemplate: func(t *testing.T, fs afero.Fs) string {
				tmpDir := t.TempDir()
				require.NoError(t, afero.WriteFile(fs, filepath.Join(tmpDir, "not-a-dir"), []byte("file"), 0644))
				return tmpDir
			},
			subdir:        "not-a-dir",
			expectError:   true,
			errorContains: "is not a directory",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			fs := afero.NewOsFs()
			templateDir := tc.setupTemplate(t, fs)
			outputDir := t.TempDir()
			// Remove output dir so CopyDirectory can create it
			require.NoError(t, fs.Remove(outputDir))

			template := Template{path: templateDir, isLocal: true}

			err := createAppFromSubdir(t.Context(), outputDir, template, "", tc.subdir, fs)

			if tc.expectError {
				assert.Error(t, err)
				if tc.errorContains != "" {
					assert.Contains(t, err.Error(), tc.errorContains)
				}
			} else {
				assert.NoError(t, err)
				for _, f := range tc.expectFiles {
					_, statErr := fs.Stat(filepath.Join(outputDir, f))
					assert.NoError(t, statErr, "expected file %s to exist", f)
				}
			}
		})
	}
}

func Test_Create_installProjectDependencies(t *testing.T) {
	tests := map[string]struct {
		experiments            []string
		runtime                string
		manifestSource         config.ManifestSource
		expectedManifestSource config.ManifestSource
		existingFiles          map[string]string
		expectedOutputs        []string
		unexpectedOutputs      []string
		expectedVerboseOutputs []string
		expectedVerboseArgs    []any
	}{
		"Should output added .slack, hooks.json, .gitignore, and caching": {
			expectedOutputs: []string{
				"Added project-name/.slack",
				"Added project-name/.slack/.gitignore",
				"Added project-name/.slack/hooks.json",
				"Cached dependencies with deno cache import_map.json",
			},
			expectedVerboseOutputs: []string{
				"Detected a project using %s",
			},
			expectedVerboseArgs: []any{style.Highlight("Deno")},
		},
		"When hooks.json exists, should output found .slack and hooks.json": {
			existingFiles: map[string]string{
				".slack/hooks.json": "{}",
			},
			expectedOutputs: []string{
				"Found project-name/.slack",
				"Found project-name/.slack/hooks.json",
				"Cached dependencies with deno cache import_map.json",
			},
			unexpectedOutputs: []string{
				"Added project-name/.slack", // Already exists
			},
			expectedVerboseOutputs: []string{
				"Detected a project using %s",
			},
			expectedVerboseArgs: []any{style.Highlight("Deno")},
		},
		"When slack.json exists, should output added .slack": {
			existingFiles: map[string]string{
				"slack.json": "{}",
			},
			expectedOutputs: []string{
				"Added project-name/.slack",
				"Found project-name/slack.json", // DEPRECATED(semver:major): Now use hooks.json
				"Cached dependencies with deno cache import_map.json",
			},
			expectedVerboseOutputs: []string{
				"Detected a project using %s",
			},
			expectedVerboseArgs: []any{style.Highlight("Deno")},
		},
		"When no manifest source, default to project (local)": {
			expectedOutputs: []string{
				`Updated app manifest source to "project" (local)`,
			},
		},
		"When remote manifest source is provided, should use it": {
			manifestSource:         config.ManifestSourceRemote,
			expectedManifestSource: config.ManifestSourceRemote,
			existingFiles: map[string]string{
				".slack/hooks.json": "{}",
			},
			expectedOutputs: []string{
				`Updated app manifest source to "app settings" (remote)`,
			},
		},
		"When local manifest source is provided, should use it": {
			manifestSource:         config.ManifestSourceLocal,
			expectedManifestSource: config.ManifestSourceLocal,
			existingFiles: map[string]string{
				".slack/hooks.json": "{}",
			},
			expectedOutputs: []string{
				`Updated app manifest source to "project" (local)`,
			},
		},
		"When Deno project, should set manifest source to project (local)": {
			expectedOutputs: []string{
				`Updated app manifest source to "project" (local)`,
			},
		},
		"When non-Deno project, should set manifest source to project (local)": {
			runtime: "node",
			expectedOutputs: []string{
				`Updated app manifest source to "project" (local)`,
			},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Remove any enabled experiments during the test and restore afterward
			var _EnabledExperiments = experiment.EnabledExperiments
			experiment.EnabledExperiments = []experiment.Experiment{}
			defer func() {
				// Restore original EnabledExperiments
				experiment.EnabledExperiments = _EnabledExperiments
			}()

			// Setup parameters for test
			projectDirPath := "/path/to/project-name"

			// Create mocks
			recorder := tracetest.NewSpanRecorder()
			ctx, span := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)).Tracer("test").Start(slackcontext.MockContext(t.Context()), "parent")
			clientsMock := shared.NewClientsMock()
			clientsMock.Os.On("Getwd").Return(projectDirPath, nil)
			clientsMock.HookExecutor.On("Execute", mock.Anything, mock.Anything).Return(`{}`, nil)
			clientsMock.AddDefaultMocks()

			// Set experiment flag
			clientsMock.Config.ExperimentsFlag = append(clientsMock.Config.ExperimentsFlag, tc.experiments...)
			clientsMock.Config.LoadExperiments(ctx, clientsMock.IO.PrintDebug)

			// Create clients that is mocked for testing
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())

			// Set runtime to be Deno (or node or whatever)
			clients.SDKConfig.Runtime = "deno"
			if tc.runtime != "" {
				clients.SDKConfig.Runtime = tc.runtime
			}

			// Create project directory
			if err := clients.Fs.MkdirAll(filepath.Dir(projectDirPath), 0755); err != nil {
				require.FailNow(t, fmt.Sprintf("Failed to create the directory %s in the memory-based file system", projectDirPath))
			}

			// Create files
			for filePath, fileData := range tc.existingFiles {
				filePathAbs := filepath.Join(projectDirPath, filePath)
				// Create the directory
				if err := clients.Fs.MkdirAll(filepath.Dir(filePathAbs), 0755); err != nil {
					require.FailNow(t, fmt.Sprintf("Failed to create the directory %s in the memory-based file system", filePath))
				}
				// Create the file
				if err := afero.WriteFile(clients.Fs, filePathAbs, []byte(fileData), 0644); err != nil {
					require.FailNow(t, fmt.Sprintf("Failed to create the file %s in the memory-based file system", filePath))
				}
			}

			// Set manifest source
			if tc.manifestSource != "" {
				if err := config.SetManifestSource(ctx, clientsMock.Fs, clientsMock.Os, tc.manifestSource); err != nil {
					require.FailNow(t, fmt.Sprintf("Failed to set the manifest source in the memory-based file system: %s", err))
				}
			}

			// Run the test
			outputs := InstallProjectDependencies(ctx, clients, projectDirPath)

			// Assertions
			for _, expectedOutput := range tc.expectedOutputs {
				require.Contains(t, outputs, filepath.FromSlash(expectedOutput))
			}
			for _, unexpectedOutput := range tc.unexpectedOutputs {
				require.NotContains(t, outputs, filepath.FromSlash(unexpectedOutput))
			}
			for _, output := range outputs {
				require.False(t, strings.HasPrefix(output, "Error adding the ") || strings.HasPrefix(output, "Error: "), "unexpected error output: %s", output)
			}
			for _, expectedVerboseOutput := range tc.expectedVerboseOutputs {
				clientsMock.IO.AssertCalled(t, "PrintDebug", mock.Anything, expectedVerboseOutput, tc.expectedVerboseArgs)
			}
			if tc.expectedManifestSource != "" {
				actualManifestSource, err := clients.Config.ProjectConfig.GetManifestSource(ctx)
				if err != nil {
					require.FailNow(t, fmt.Sprintf("Failed to get the manifest source: %s", err))
				}
				assert.Equal(t, tc.expectedManifestSource, actualManifestSource)
			}
			assert.NotEmpty(t, clients.Config.ProjectID, "config.project_id")
			span.End()
			assert.Contains(t, recorder.Ended()[0].Attributes(), attribute.String("project_id", clients.Config.ProjectID))
			// output := clientsMock.GetCombinedOutput()
			// assert.Contains(t, output, tc.expectedOutputs)
		})
	}
}

func Test_checkEmptyDir(t *testing.T) {
	tests := map[string]struct {
		dirs          []string
		files         []string
		expectedError string
	}{
		"returns no error for an empty directory": {},
		"returns no error for a directory with only a git directory": {
			files: []string{".git"},
		},
		"returns no error for a directory with only a staging directory": {
			dirs: []string{".slack-create-123"},
		},
		"returns an error that names the entries in the directory": {
			files:         []string{".env", ".git", "README.md"},
			expectedError: "The current directory must be empty to create a project in it but has .env, README.md",
		},
		"returns an error that counts entries past the first five": {
			files:         []string{"a", "b", "c", "d", "e", "f", "g"},
			expectedError: "but has a, b, c, d, e, and 2 more",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			fs := afero.NewMemMapFs()
			require.NoError(t, fs.MkdirAll("/path/to/project", 0755))
			for _, dir := range tc.dirs {
				require.NoError(t, fs.MkdirAll(filepath.Join("/path/to/project", dir), 0755))
			}
			for _, file := range tc.files {
				require.NoError(t, afero.WriteFile(fs, filepath.Join("/path/to/project", file), []byte{}, 0644))
			}
			err := checkEmptyDir(fs, "/path/to/project")
			if tc.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.expectedError)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func Test_isWorkingDirPath(t *testing.T) {
	tests := map[string]struct {
		input    string
		expected bool
	}{
		"dot is the working directory": {
			input:    ".",
			expected: true,
		},
		"dot with a trailing separator is the working directory": {
			input:    "./",
			expected: true,
		},
		"a name is not the working directory": {
			input:    "my-app",
			expected: false,
		},
		"only spaces is not the working directory": {
			input:    "   ",
			expected: false,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.expected, isWorkingDirPath(tc.input))
		})
	}
}

func Test_moveDirEntries(t *testing.T) {
	tests := map[string]struct {
		existingFiles []string
		expectedError string
	}{
		"moves each entry into the destination": {},
		"returns an error instead of replacing an existing entry": {
			existingFiles: []string{"manifest.json"},
			expectedError: "the path manifest.json already exists in the project directory",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			fs := afero.NewMemMapFs()
			require.NoError(t, fs.MkdirAll("/path/to/project/.slack-create-123/app/.slack", 0755))
			require.NoError(t, afero.WriteFile(fs, "/path/to/project/.slack-create-123/app/.slack/hooks.json", []byte(`{}`), 0644))
			require.NoError(t, afero.WriteFile(fs, "/path/to/project/.slack-create-123/app/manifest.json", []byte(`{}`), 0644))
			for _, file := range tc.existingFiles {
				require.NoError(t, afero.WriteFile(fs, filepath.Join("/path/to/project", file), []byte("existing"), 0644))
			}

			err := moveDirEntries(fs, "/path/to/project/.slack-create-123/app", "/path/to/project")

			if tc.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.expectedError)
				data, err := afero.ReadFile(fs, "/path/to/project/manifest.json")
				require.NoError(t, err)
				assert.Equal(t, "existing", string(data))
				return
			}
			require.NoError(t, err)
			for _, file := range []string{".slack/hooks.json", "manifest.json"} {
				exists, err := afero.Exists(fs, filepath.Join("/path/to/project", file))
				require.NoError(t, err)
				assert.True(t, exists, file)
			}
		})
	}
}

func Test_resolvesToEmptyWorkingDir(t *testing.T) {
	tests := map[string]struct {
		existingFiles []string
		otherPath     bool
		symlinkPath   bool
		expected      bool
	}{
		"the absolute path of the empty working directory resolves to it": {
			expected: true,
		},
		"a symlink to the empty working directory resolves to it": {
			symlinkPath: true,
			expected:    true,
		},
		"the absolute path of the working directory with files does not resolve": {
			existingFiles: []string{"README.md"},
			expected:      false,
		},
		"the absolute path of another directory does not resolve": {
			otherPath: true,
			expected:  false,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			fs := afero.NewOsFs()
			workingDirPath := filepath.Join(t.TempDir(), "project")
			require.NoError(t, os.MkdirAll(workingDirPath, 0755))
			for _, file := range tc.existingFiles {
				require.NoError(t, os.WriteFile(filepath.Join(workingDirPath, file), []byte{}, 0644))
			}
			appPath := workingDirPath
			if tc.otherPath {
				appPath = t.TempDir()
			}
			if tc.symlinkPath {
				appPath = filepath.Join(t.TempDir(), "link")
				require.NoError(t, os.Symlink(workingDirPath, appPath))
			}
			assert.Equal(t, tc.expected, resolvesToEmptyWorkingDir(fs, appPath, workingDirPath))
		})
	}
}

func TestCreate_appPath(t *testing.T) {
	tests := map[string]struct {
		appPath              string
		absolutePath         bool
		existingDirs         []string
		gitBranch            string
		expectedError        string
		expectedAppDirPath   string
		expectedManifestName string
	}{
		"creates the project in a new directory named from the app path": {
			appPath:              "my-app",
			gitBranch:            "main",
			expectedAppDirPath:   "my-app",
			expectedManifestName: `"name": "my-app"`,
		},
		"adds a number to the directory name when the directory exists": {
			appPath:              "my-app",
			existingDirs:         []string{"my-app"},
			expectedAppDirPath:   "my-app-1",
			expectedManifestName: `"name": "my-app"`,
		},
		"creates the project at an absolute path": {
			appPath:              "my-app",
			absolutePath:         true,
			expectedAppDirPath:   "my-app",
			expectedManifestName: `"name": "my-app"`,
		},
		"returns an error when the parent directory of a relative path is missing": {
			appPath:       filepath.Join("missing", "my-app"),
			expectedError: slackerror.ErrAppDirectoryAccess,
		},
		"returns an error when the parent directory of an absolute path is missing": {
			appPath:       filepath.Join("missing", "my-app"),
			absolutePath:  true,
			expectedError: slackerror.ErrAppDirectoryAccess,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			templateDirPath := filepath.Join(t.TempDir(), "template")
			require.NoError(t, os.MkdirAll(filepath.Join(templateDirPath, ".slack"), 0755))
			require.NoError(t, os.WriteFile(filepath.Join(templateDirPath, ".slack", "hooks.json"), []byte(`{}`), 0644))
			require.NoError(t, os.WriteFile(filepath.Join(templateDirPath, "manifest.json"), []byte("{\n  \"display_information\": {\n    \"name\": \"Tails\"\n  }\n}\n"), 0644))
			workingDirPath := filepath.Join(t.TempDir(), "workspace")
			require.NoError(t, os.MkdirAll(workingDirPath, 0755))
			for _, dir := range tc.existingDirs {
				require.NoError(t, os.MkdirAll(filepath.Join(workingDirPath, dir), 0755))
			}
			appPath := tc.appPath
			expectedAppDirPath := tc.expectedAppDirPath
			if tc.absolutePath {
				appPath = filepath.Join(workingDirPath, tc.appPath)
				expectedAppDirPath = filepath.Join(workingDirPath, tc.expectedAppDirPath)
			}

			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.HookExecutor.On("Execute", mock.Anything, mock.Anything).Return(`{}`, nil)
			clientsMock.Os.On("Getwd").Return(workingDirPath, nil)
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory(), func(c *shared.ClientFactory) {
				c.Fs = afero.NewOsFs()
			})
			createArgs := CreateArgs{
				AppPath:   appPath,
				GitBranch: tc.gitBranch,
				Template:  Template{path: templateDirPath, isLocal: true},
			}

			appDirPath, err := Create(ctx, clients, createArgs)

			if tc.expectedError != "" {
				require.Error(t, err)
				assert.Equal(t, tc.expectedError, slackerror.ToSlackError(err).Code)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, expectedAppDirPath, appDirPath)
			clientsMock.Os.AssertCalled(t, "Chdir", filepath.Join(workingDirPath, tc.expectedAppDirPath))
			clientsMock.Os.AssertCalled(t, "Chdir", workingDirPath)
			manifest, err := os.ReadFile(filepath.Join(workingDirPath, tc.expectedAppDirPath, "manifest.json"))
			require.NoError(t, err)
			assert.Contains(t, string(manifest), tc.expectedManifestName)
		})
	}
}

func TestCreate_workingDirectory(t *testing.T) {
	tests := map[string]struct {
		absoluteAppPath      bool
		displayName          string
		existingDirs         []string
		existingFiles        []string
		missingTemplate      bool
		expectError          bool
		expectedError        string
		expectedFiles        []string
		expectedManifestName string
		expectedPackageName  string
	}{
		"creates the project in the current directory and keeps the template names": {
			expectedFiles:        []string{".slack/hooks.json", "manifest.json", "package.json"},
			expectedManifestName: `"name": "Tails"`,
			expectedPackageName:  `"name": "js.bolt.tails"`,
		},
		"creates the project in the current directory named after its absolute path": {
			absoluteAppPath:      true,
			expectedFiles:        []string{".slack/hooks.json", "manifest.json", "package.json"},
			expectedManifestName: `"name": "project"`,
			expectedPackageName:  `"name": "project"`,
		},
		"creates the project beside a git directory and removes a stale staging directory": {
			existingDirs:         []string{".git", ".slack-create-123/app"},
			expectedFiles:        []string{".git", ".slack/hooks.json", "manifest.json", "package.json"},
			expectedManifestName: `"name": "Tails"`,
			expectedPackageName:  `"name": "js.bolt.tails"`,
		},
		"renames the project with a name flag that has no package name": {
			displayName:          "🤖",
			expectedFiles:        []string{".slack/hooks.json", "manifest.json", "package.json"},
			expectedManifestName: `"name": "🤖"`,
			expectedPackageName:  `"name": "project"`,
		},
		"renames the project with the name flag": {
			displayName:          "My App",
			expectedFiles:        []string{".slack/hooks.json", "manifest.json", "package.json"},
			expectedManifestName: `"name": "My App"`,
			expectedPackageName:  `"name": "my-app"`,
		},
		"returns an error without changes when the current directory has files": {
			existingDirs:  []string{".slack-create-123/app"},
			existingFiles: []string{"README.md"},
			expectError:   true,
			expectedError: "The current directory must be empty to create a project in it but has README.md",
			expectedFiles: []string{".slack-create-123/app", "README.md"},
		},
		"leaves the current directory empty when the template fails to copy": {
			missingTemplate: true,
			expectError:     true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			templateDirPath := filepath.Join(t.TempDir(), "template")
			if !tc.missingTemplate {
				require.NoError(t, os.MkdirAll(filepath.Join(templateDirPath, ".slack"), 0755))
				require.NoError(t, os.WriteFile(filepath.Join(templateDirPath, ".slack", "hooks.json"), []byte(`{}`), 0644))
				require.NoError(t, os.WriteFile(filepath.Join(templateDirPath, "manifest.json"), []byte("{\n  \"display_information\": {\n    \"name\": \"Tails\"\n  }\n}\n"), 0644))
				require.NoError(t, os.WriteFile(filepath.Join(templateDirPath, "package.json"), []byte("{\n  \"name\": \"js.bolt.tails\"\n}\n"), 0644))
			}
			workingDirPath := filepath.Join(t.TempDir(), "project")
			require.NoError(t, os.MkdirAll(workingDirPath, 0755))
			for _, dir := range tc.existingDirs {
				require.NoError(t, os.MkdirAll(filepath.Join(workingDirPath, dir), 0755))
			}
			for _, file := range tc.existingFiles {
				require.NoError(t, os.WriteFile(filepath.Join(workingDirPath, file), []byte("existing"), 0644))
			}

			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.HookExecutor.On("Execute", mock.Anything, mock.Anything).Return(`{}`, nil)
			clientsMock.Os.On("Getwd").Return(workingDirPath, nil)
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory(), func(c *shared.ClientFactory) {
				c.Fs = afero.NewOsFs()
			})
			appPath := "."
			if tc.absoluteAppPath {
				appPath = workingDirPath
			}
			createArgs := CreateArgs{
				AppPath:     appPath,
				DisplayName: tc.displayName,
				Template:    Template{path: templateDirPath, isLocal: true},
			}

			appDirPath, err := Create(ctx, clients, createArgs)

			if tc.expectError {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.expectedError)
			} else {
				require.NoError(t, err)
				assert.Equal(t, ".", appDirPath)
			}
			entries, err := os.ReadDir(workingDirPath)
			require.NoError(t, err)
			expectedEntries := map[string]bool{}
			for _, file := range tc.expectedFiles {
				expectedEntries[strings.Split(file, "/")[0]] = true
			}
			for _, entry := range entries {
				if !expectedEntries[entry.Name()] {
					assert.False(t, strings.HasPrefix(entry.Name(), ".slack-create-"), entry.Name())
				}
			}
			if len(tc.expectedFiles) == 0 {
				assert.Empty(t, entries)
			}
			for _, file := range tc.expectedFiles {
				_, err := os.Stat(filepath.Join(workingDirPath, file))
				assert.NoError(t, err, file)
			}
			if tc.expectedManifestName != "" {
				manifest, err := os.ReadFile(filepath.Join(workingDirPath, "manifest.json"))
				require.NoError(t, err)
				assert.Contains(t, string(manifest), tc.expectedManifestName)
			}
			if tc.expectedPackageName != "" {
				pkg, err := os.ReadFile(filepath.Join(workingDirPath, "package.json"))
				require.NoError(t, err)
				assert.Contains(t, string(pkg), tc.expectedPackageName)
			}
		})
	}
}
