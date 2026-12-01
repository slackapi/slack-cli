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
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/slackapi/slack-cli/internal/goutils"
	"github.com/slackapi/slack-cli/internal/iostreams"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/slackapi/slack-cli/internal/style"
	"github.com/spf13/afero"
	"github.com/spf13/pflag"
)

// projectMarkerFiles are files that mark a directory as the root of a Slack
// project. A "manifest.json" file is checked separately, since other tools
// use the same file name.
var projectMarkerFiles = []string{
	filepath.Join(".slack", "hooks.json"),
	filepath.Join(".slack", "slack.json"),
	"manifest.js",
	"manifest.ts",
	"slack.json",
}

// isProjectDir returns true if the directory contains a file that marks a Slack project.
func isProjectDir(fs afero.Fs, dirPath string) bool {
	for _, marker := range projectMarkerFiles {
		if _, err := fs.Stat(filepath.Join(dirPath, marker)); err == nil {
			return true
		}
	}
	return isSlackManifestFile(fs, filepath.Join(dirPath, "manifest.json"))
}

// isSlackManifestFile returns true if the file is an app manifest with the
// "display_information" that every Slack app manifest requires. This skips
// other files of the same name, such as a web app manifest.
func isSlackManifestFile(fs afero.Fs, filePath string) bool {
	data, err := afero.ReadFile(fs, filePath)
	if err != nil {
		return false
	}
	var manifest map[string]json.RawMessage
	if err := json.Unmarshal(data, &manifest); err != nil {
		return false
	}
	_, ok := manifest["display_information"]
	return ok
}

// findProjectSubdirs returns the names of direct subdirectories that contain a
// Slack project, sorted by name. It returns nothing when dirPath is a project
// itself, since the template root is then the app to create.
func findProjectSubdirs(fs afero.Fs, dirPath string) ([]string, error) {
	if isProjectDir(fs, dirPath) {
		return nil, nil
	}
	entries, err := afero.ReadDir(fs, dirPath)
	if err != nil {
		return nil, err
	}
	var subdirs []string
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || strings.HasPrefix(name, ".") || goutils.Contains(copyIgnoreDirectories, name, true) {
			continue
		}
		if isProjectDir(fs, filepath.Join(dirPath, name)) {
			subdirs = append(subdirs, name)
		}
	}
	return subdirs, nil
}

// promptProjectSubdir finds the apps in a template that holds more than one
// app and returns the subdirectory to create the project from. It returns an
// empty string when the template root is the project.
func promptProjectSubdir(ctx context.Context, clients *shared.ClientFactory, dirPath string) (string, error) {
	subdirs, err := findProjectSubdirs(clients.Fs, dirPath)
	if err != nil {
		return "", slackerror.Wrap(err, slackerror.ErrAppDirectoryAccess)
	}
	if len(subdirs) == 0 {
		return "", nil
	}

	var subdirFlag *pflag.Flag
	if clients.Config.Flags != nil {
		subdirFlag = clients.Config.Flags.Lookup("subdir")
	}
	// An empty --subdir flag value uses the template root
	if subdirFlag != nil && subdirFlag.Changed {
		return "", nil
	}
	if len(subdirs) == 1 {
		clients.IO.PrintInfo(ctx, false, "%s", style.Indent(fmt.Sprintf(
			"Using the %s app, the only one in the template",
			style.Highlight(subdirs[0]),
		)))
		return subdirs[0], nil
	}
	options := make([]iostreams.PromptOption, len(subdirs))
	for i, subdir := range subdirs {
		options[i] = iostreams.PromptOption{
			Label: subdir,
			Flag:  subdirFlag,
			Value: subdir,
		}
	}
	selection, err := clients.IO.SelectPrompt(ctx, "Select an app from the template:", subdirs, iostreams.SelectPromptConfig{
		Flag:     subdirFlag,
		Help:     "This template has more than one app in it",
		Options:  options,
		Required: true,
	})
	if err != nil {
		return "", err
	}
	if selection.Flag {
		return selection.Option, nil
	}
	return subdirs[selection.Index], nil
}

// extractSubdir replaces the contents of dirPath with the contents of its
// subdirectory subdir.
func extractSubdir(dirPath string, subdir string, fs afero.Fs) error {
	// The temporary directory is a sibling so the rename stays on one file system
	tmpDir, err := afero.TempDir(fs, filepath.Dir(dirPath), ".slack-create-")
	if err != nil {
		return slackerror.Wrap(err, "failed to create temporary directory")
	}
	defer func() { _ = fs.RemoveAll(tmpDir) }()

	appDir := filepath.Join(tmpDir, "app")
	if err := fs.Rename(filepath.Join(dirPath, subdir), appDir); err != nil {
		return slackerror.Wrap(err, "failed to move the app out of the template")
	}
	if err := fs.RemoveAll(dirPath); err != nil {
		return slackerror.Wrap(err, "failed to remove the template")
	}
	if err := fs.Rename(appDir, dirPath); err != nil {
		return slackerror.Wrap(err, "failed to move the app into the project")
	}
	return nil
}
