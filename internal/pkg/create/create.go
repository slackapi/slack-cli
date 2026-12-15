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
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/slackapi/slack-cli/internal/app"
	"github.com/slackapi/slack-cli/internal/archiveutil"
	"github.com/slackapi/slack-cli/internal/config"
	"github.com/slackapi/slack-cli/internal/deputil"
	"github.com/slackapi/slack-cli/internal/goutils"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/slackapi/slack-cli/internal/slackhttp"
	"github.com/slackapi/slack-cli/internal/slacktrace"
	"github.com/slackapi/slack-cli/internal/style"
	"github.com/slackapi/slack-cli/internal/tracer"
	"github.com/spf13/afero"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// copyIgnoreDirectories are directories to skip when copying a template.
var copyIgnoreDirectories = []string{".git", ".venv", "node_modules"}

// copyIgnoreFiles are files to skip when copying a template.
var copyIgnoreFiles = []string{".DS_Store"}

// CreateArgs are the arguments passed into the Create function
type CreateArgs struct {
	AppPath     string
	DisplayName string
	Template    Template
	GitBranch   string
	Subdir      string
	Environment string
}

// Create will create a new Slack app on the file system and app manifest on the Slack API.
func Create(ctx context.Context, clients *shared.ClientFactory, createArgs CreateArgs) (appDirPath string, err error) {
	ctx, span := tracer.Start(ctx, "cmd.create")
	defer span.End()

	// Get the current directory to use as the base for the project
	workingDirPath, err := os.Getwd()
	if err != nil {
		return "", slackerror.Wrap(err, slackerror.ErrAppDirectoryAccess)
	}

	// Parse the app name input into a directory path and display name
	createInWorkingDir := isWorkingDirPath(createArgs.AppPath)
	appPath, displayName := ".", ""
	if !createInWorkingDir {
		appPath, displayName, err = parseAppPath(createArgs.AppPath)
		if err != nil {
			return "", slackerror.Wrap(err, slackerror.ErrAppDirectoryAccess)
		}
		createInWorkingDir = resolvesToEmptyWorkingDir(clients.Fs, createArgs.AppPath, workingDirPath)
	}

	// --name flag overrides only the display name, preserving the path from the argument
	if createArgs.DisplayName != "" {
		displayName = createArgs.DisplayName
	}

	// Get the project's full directory path
	projectDirPath := ""
	if createInWorkingDir {
		if err := checkEmptyDir(clients.Fs, workingDirPath); err != nil {
			return "", err
		}
		if err := removeStagingDirs(clients.Fs, workingDirPath); err != nil {
			return "", slackerror.Wrap(err, slackerror.ErrAppDirectoryAccess)
		}
		projectDirPath = workingDirPath
		appDirPath = "."
	} else if filepath.IsLocal(appPath) {
		projectDirPath = filepath.Join(workingDirPath, appPath)
		projectDirPath, err = getAvailableDir(ctx, projectDirPath)
		if err != nil {
			return "", slackerror.Wrap(err, slackerror.ErrAppDirectoryAccess)
		}
		appDirPath, err = filepath.Rel(workingDirPath, projectDirPath)
		if err != nil {
			return "", slackerror.Wrap(err, slackerror.ErrAppDirectoryAccess)
		}
	} else {
		projectDirPath = filepath.Join(appPath)
		projectDirPath, err = getAvailableDir(ctx, projectDirPath)
		if err != nil {
			return "", slackerror.Wrap(err, slackerror.ErrAppDirectoryAccess)
		}
		appDirPath, err = filepath.Abs(projectDirPath)
		if err != nil {
			return "", slackerror.Wrap(err, slackerror.ErrAppDirectoryAccess)
		}
	}

	// Update the app's directory name now that the unique directory is created
	appDirName := filepath.Base(projectDirPath)
	if createInWorkingDir && displayName != "" {
		if packageName, err := getAppDirName(displayName); err == nil {
			appDirName = packageName
		} else if packageName, err := getAppDirName(appDirName); err == nil {
			appDirName = packageName
		}
	}

	// Print a bunch of information about the progress of the command to traces
	// and debugs and the standard output here
	clients.IO.PrintTrace(ctx, slacktrace.CreateStart)
	clients.IO.PrintTrace(ctx, slacktrace.CreateProjectPath, projectDirPath)
	clients.IO.PrintDebug(ctx, "creating a new project called '%s'", appDirName)
	clients.IO.PrintDebug(ctx, "cloning project from template '%s'", createArgs.Template.path)
	if createArgs.GitBranch != "" {
		clients.IO.PrintDebug(ctx, "cloning project from branch '%s'", createArgs.GitBranch)
	}
	clients.IO.PrintDebug(ctx, "writing project to path '%s'", projectDirPath)
	projectDetails := []string{
		fmt.Sprintf("Cloning template %s", style.Highlight(createArgs.Template.GetTemplatePath())),
	}
	projectPathF := style.HomePath(projectDirPath)
	projectDetails = append(
		projectDetails,
		fmt.Sprintf("To path %s", style.Highlight(projectPathF)),
	)
	clients.IO.PrintInfo(ctx, false, "\n%s", style.Sectionf(style.TextSection{
		Emoji:     "open_file_folder",
		Text:      "Project Create",
		Secondary: projectDetails,
	}))

	// Create the project from a templateURL
	subdir, err := normalizeSubdir(createArgs.Subdir)
	if err != nil {
		return "", err
	}

	// The template is written to a staging directory first when the project is
	// created in the working directory, so cleanup after errors never removes
	// the working directory itself
	templateDirPath := projectDirPath
	stagingDirPath := ""
	if createInWorkingDir {
		stagingDirPath, err = afero.TempDir(clients.Fs, workingDirPath, stagingDirPrefix)
		if err != nil {
			return "", slackerror.Wrap(err, slackerror.ErrAppDirectoryAccess)
		}
		defer func() { _ = clients.Fs.RemoveAll(stagingDirPath) }()
		templateDirPath = filepath.Join(stagingDirPath, appDirName)
	}

	if subdir != "" {
		if err := createAppFromSubdir(ctx, templateDirPath, createArgs.Template, createArgs.GitBranch, subdir, clients.Fs); err != nil {
			return "", slackerror.Wrap(err, slackerror.ErrAppCreate)
		}
	} else {
		if err := createApp(ctx, templateDirPath, createArgs.Template, createArgs.GitBranch, clients.Fs); err != nil {
			return "", slackerror.Wrap(err, slackerror.ErrAppCreate)
		}
		// A template with more than one app in subdirectories creates one of
		// those apps. An explicit subdirectory, such as ".", skips this check.
		if createArgs.Subdir == "" {
			projectSubdir, err := promptProjectSubdir(ctx, clients, templateDirPath)
			if err != nil {
				_ = clients.Fs.RemoveAll(templateDirPath)
				return "", err
			}
			if projectSubdir != "" {
				if err := extractSubdir(templateDirPath, projectSubdir, clients.Fs); err != nil {
					_ = clients.Fs.RemoveAll(templateDirPath)
					return "", slackerror.Wrap(err, slackerror.ErrAppCreate)
				}
			}
		}
	}

	if createInWorkingDir {
		if err := moveDirEntries(clients.Fs, templateDirPath, projectDirPath); err != nil {
			return "", slackerror.Wrap(err, slackerror.ErrAppCreate)
		}
		if err := clients.Fs.RemoveAll(stagingDirPath); err != nil {
			clients.IO.PrintDebug(ctx, "failed to remove the staging directory '%s': %s", stagingDirPath, err)
		}
	}

	// Change into the project directory to configure defaults and dependencies
	// then return to the starting directory
	if err = os.Chdir(projectDirPath); err != nil {
		return "", slackerror.Wrap(err, slackerror.ErrAppDirectoryAccess)
	}
	defer func() {
		_ = os.Chdir(workingDirPath)
	}()

	// Update default project files' app name, bot name, etc unless the project
	// is created in the working directory without a name to keep the template's
	if !createInWorkingDir || displayName != "" {
		if err := app.UpdateDefaultProjectFiles(clients.Fs, projectDirPath, appDirName, displayName); err != nil {
			return "", slackerror.Wrap(err, slackerror.ErrProjectFileUpdate)
		}
	}

	// Install project dependencies to add CLI support and cache dev dependencies.
	if _, err := InstallProjectDependencies(ctx, clients, projectDirPath); err != nil {
		return appDirPath, dependencyInstallError(ctx, clients, projectPathF, createArgs.Environment)
	}
	clients.IO.PrintTrace(ctx, slacktrace.CreateDependenciesSuccess)

	return appDirPath, nil
}

// dependencyInstallError builds recovery instructions while the new project is still the working directory.
func dependencyInstallError(ctx context.Context, clients *shared.ClientFactory, projectPath, environment string) error {
	installErr := slackerror.New(slackerror.ErrProjectDependencyInstall)
	installErr = installErr.WithRemediation("Your project files are in %s.\n%s", style.Highlight(projectPath), installErr.Remediation)
	if clients.Config.AppFlag == "" {
		return installErr
	}

	link := "app link --app " + clients.Config.AppFlag
	if environment != "" {
		link += " --environment " + environment
	}
	if clients.Config.TeamFlag != "" {
		link += " --team " + clients.Config.TeamFlag
	}
	installErr = installErr.AppendRemediation("The app was not linked. After installing dependencies, run " + style.Commandf(link, false) + ".")
	if source, err := clients.Config.ProjectConfig.GetManifestSource(ctx); err == nil && source.Equals(config.ManifestSourceLocal) {
		return installErr.AppendRemediation("If you want to copy app settings to manifest.json, run " + style.Commandf("manifest sync --manifest-source=remote", false) + ".")
	}
	return installErr
}

// isWorkingDirPath returns if the app path argument is the current directory
func isWorkingDirPath(input string) bool {
	trimmed := strings.TrimSpace(input)
	return trimmed != "" && filepath.Clean(trimmed) == "."
}

// resolvesToEmptyWorkingDir returns if the app path argument, such as the
// absolute path of the current directory, names the working directory while
// it's empty, so the project is created in it instead of in a numbered
// directory beside it. The directories are compared as files, so a path
// through a symlink or with another case on a case-insensitive file system
// also matches.
func resolvesToEmptyWorkingDir(fs afero.Fs, input string, workingDirPath string) bool {
	appPathInfo, err := fs.Stat(strings.TrimSpace(input))
	if err != nil {
		return false
	}
	workingDirInfo, err := fs.Stat(workingDirPath)
	if err != nil || !os.SameFile(appPathInfo, workingDirInfo) {
		return false
	}
	return checkEmptyDir(fs, workingDirPath) == nil
}

// stagingDirPrefix starts the name of the directory a template is written to
// before it is moved into the working directory
const stagingDirPrefix = ".slack-create-"

// removeStagingDirs removes staging directories left by an interrupted create
func removeStagingDirs(fs afero.Fs, dirPath string) error {
	entries, err := afero.ReadDir(fs, dirPath)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if isStagingDir(entry) {
			if err := fs.RemoveAll(filepath.Join(dirPath, entry.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// isStagingDir returns if the entry is a staging directory left by an
// interrupted create
func isStagingDir(entry os.FileInfo) bool {
	return entry.IsDir() && strings.HasPrefix(entry.Name(), stagingDirPrefix)
}

// checkEmptyDir errors unless the directory exists and has no entries other
// than a .git directory, which a template never contains, and staging
// directories left by an interrupted create
func checkEmptyDir(fs afero.Fs, dirPath string) error {
	allEntries, err := afero.ReadDir(fs, dirPath)
	if err != nil {
		return slackerror.Wrap(err, slackerror.ErrAppDirectoryAccess)
	}
	entries := make([]os.FileInfo, 0, len(allEntries))
	for _, entry := range allEntries {
		if entry.Name() != ".git" && !isStagingDir(entry) {
			entries = append(entries, entry)
		}
	}
	if len(entries) > 0 {
		return slackerror.New(slackerror.ErrAppDirectoryAccess).
			WithMessage("The current directory must be empty to create a project in it but has %s", formatDirEntryNames(entries)).
			WithRemediation("Run this command from an empty directory or pass a name to create a new directory")
	}
	return nil
}

// formatDirEntryNames lists the first few entry names and counts the rest
func formatDirEntryNames(entries []os.FileInfo) string {
	const shownEntriesMax = 5
	names := make([]string, 0, shownEntriesMax)
	for _, entry := range entries[:min(len(entries), shownEntriesMax)] {
		names = append(names, entry.Name())
	}
	formatted := strings.Join(names, ", ")
	if hidden := len(entries) - len(names); hidden > 0 {
		formatted = fmt.Sprintf("%s, and %d more", formatted, hidden)
	}
	return formatted
}

// moveDirEntries moves each entry of the source directory into the destination
// and errors instead of replacing an entry that already exists
func moveDirEntries(fs afero.Fs, srcDirPath string, dstDirPath string) error {
	entries, err := afero.ReadDir(fs, srcDirPath)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		dstPath := filepath.Join(dstDirPath, entry.Name())
		if exists, err := afero.Exists(fs, dstPath); err != nil {
			return err
		} else if exists {
			return fmt.Errorf("the path %s already exists in the project directory", entry.Name())
		}
		if err := fs.Rename(filepath.Join(srcDirPath, entry.Name()), dstPath); err != nil {
			return err
		}
	}
	return nil
}

// multiDashRe matches consecutive dashes.
var multiDashRe = regexp.MustCompile(`-{2,}`)

// nonAlphanumericRe matches any character that is not a lowercase letter, digit, or dash.
var nonAlphanumericRe = regexp.MustCompile(`[^a-z0-9-]+`)

// getAppDirName will validate and return the app's directory name in kebab-case
func getAppDirName(appName string) (string, error) {
	if len(appName) <= 0 {
		return "", fmt.Errorf("app name is required")
	}

	// Normalize to a variation of kebab-case: replace non-alphanumeric with dashes, collapse, and trim
	appName = strings.TrimSpace(appName)
	appName = strings.ToLower(appName)
	appName = nonAlphanumericRe.ReplaceAllString(appName, "-")
	appName = multiDashRe.ReplaceAllString(appName, "-")
	appName = strings.Trim(appName, "-")

	if len(appName) == 0 {
		return "", fmt.Errorf("app name must contain at least one alphanumeric character")
	}

	// name cannot be a reserved word
	if goutils.Contains(reserved, appName, false) {
		return "", fmt.Errorf("the app name you entered is reserved")
	}
	return appName, nil
}

// parseAppPath splits user input into a directory path (with kebab-cased basename)
// and a display name (the raw basename preserving original casing/spacing).
func parseAppPath(input string) (appPath string, displayName string, err error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", "", fmt.Errorf("app name is required")
	}

	input = filepath.Clean(input)
	displayName = filepath.Base(input)
	pathPrefix := filepath.Dir(input)

	dirName, err := getAppDirName(displayName)
	if err != nil {
		return "", "", err
	}

	if pathPrefix == "." {
		return dirName, displayName, nil
	}
	return filepath.Join(pathPrefix, dirName), displayName, nil
}

// getAvailableDir will return a unique directory path.
// If dirPath already exists, then a unique numbered path will be appended to the path.
func getAvailableDir(ctx context.Context, dirPath string) (string, error) {
	_, span := tracer.Start(ctx, "getAvailableDirectory")
	defer span.End()

	// Verify that the parent directory path exists (we will not create missing directories)
	if exists, err := parentDirExists(dirPath); err != nil {
		return "", slackerror.New(slackerror.ErrAppDirectoryAccess).WithRootCause(err)
	} else if !exists {
		return "", slackerror.New(slackerror.ErrAppDirectoryAccess)
	}

	// If the directory does not exist, then it is available
	if _, err := os.Stat(dirPath); os.IsNotExist(err) {
		return dirPath, nil
	}

	// Attempt to find a unique directory name by adding a number to the end starting at 1
	for i := 1; i < 100; i++ {
		var uniqueDirPath = fmt.Sprintf("%s-%d", dirPath, i)
		if _, err := os.Stat(uniqueDirPath); os.IsNotExist(err) {
			return uniqueDirPath, nil
		}
	}

	return "", slackerror.New("directory already exists and failed to create a unique directory")
}

// parentDirExists will check if the parent directory of dirPath exists
func parentDirExists(dirPath string) (bool, error) {
	parentDirPath := filepath.Dir(dirPath)
	info, err := os.Stat(parentDirPath)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return info.IsDir(), nil
}

// createApp will create the app directory using the default app template or a specified template URL.
func createApp(ctx context.Context, dirPath string, template Template, gitBranch string, fs afero.Fs) error {
	if template.isGit {
		if _, err := deputil.GetGitVersion(); err != nil {
			httpClient := slackhttp.NewHTTPClient(slackhttp.HTTPClientOptions{})
			zipFileURL := generateGitZipFileURL(httpClient, template.path, gitBranch)
			if zipFileURL == "" {
				return slackerror.New(slackerror.ErrGitZipDownload)
			}
			resp, err := http.Get(zipFileURL)
			if err != nil {
				return slackerror.New(slackerror.ErrGitZipDownload)
			}

			defer resp.Body.Close()

			zipFile := dirPath + ".zip"
			out, err := os.Create(zipFile)
			if err != nil {
				return slackerror.Wrap(err, "error copying remote template")
			}
			defer out.Close()

			_, err = io.Copy(out, resp.Body)
			if err != nil {
				return slackerror.Wrap(err, "error copying remote template")
			}

			_, err = archiveutil.Unzip(zipFile, dirPath)
			if err != nil {
				err = slackerror.Wrapf(err, "failed to extract the remote template archive")
				return slackerror.Wrapf(err, slackerror.ErrGitZipDownload)
			}

			entries, _ := os.ReadDir(dirPath)
			tmpFolder := filepath.Join(dirPath, entries[0].Name())

			copyDirectoryOpts := goutils.CopyDirectoryOpts{
				Src: tmpFolder,
				Dst: dirPath,
			}
			if err := goutils.CopyDirectory(copyDirectoryOpts); err != nil {
				return slackerror.Wrap(err, "error copying remote template")
			}
			_ = fs.RemoveAll(tmpFolder)
			err = os.Remove(zipFile)
			if err != nil {
				err = slackerror.Wrapf(err, "failed to remove the remote template archive")
				return slackerror.Wrapf(err, slackerror.ErrGitZipDownload)
			}

		} else {
			// Use go-git to clone repo
			cloneOptions := git.CloneOptions{
				URL:   template.path,
				Depth: 1,
			}
			// Set ReferenceName to be the branch
			if gitBranch != "" {
				cloneOptions = git.CloneOptions{
					URL:           template.path,
					ReferenceName: plumbing.NewBranchReferenceName(gitBranch),
					Depth:         1,
				}
			}
			_, err := git.PlainClone(dirPath, false, &cloneOptions)
			if err != nil {
				if err.Error() == "authentication required" {
					gitArgs := createGitArgs(template.path, dirPath, gitBranch)
					gitCloneCommand := exec.Command("git", gitArgs...)
					if output, err := gitCloneCommand.CombinedOutput(); err != nil {
						errMsg := fmt.Sprintf(
							"%s\n%s\n\n%s",
							"The following output was printed during the clone command",
							fmt.Sprintf("%s %s", "git", strings.Join(gitArgs, " ")),
							strings.TrimSpace(string(output)),
						)
						return slackerror.New(slackerror.ErrGitClone).
							WithMessage("An error occurred while cloning the repository").
							WithDetails(slackerror.ErrorDetails{
								slackerror.ErrorDetail{
									Message: errMsg,
								},
							})
					}
				} else {
					return slackerror.New(slackerror.ErrGitClone)
				}
			}
		}
		// Remove .github folder if it's a sample app
		if template.IsSample() {
			_ = fs.RemoveAll(filepath.Join(dirPath, ".github"))
		}

	} else if template.isLocal {
		// Copy the local directory template
		//
		// Existing history is ignored when starting on a new app from a template.
		// Vendored dependencies are skipped since these can error from symlinks.
		copyDirectoryOpts := goutils.CopyDirectoryOpts{
			Src:               template.path,
			Dst:               dirPath,
			IgnoreDirectories: copyIgnoreDirectories,
			IgnoreFiles:       copyIgnoreFiles,
		}
		if err := goutils.CopyDirectory(copyDirectoryOpts); err != nil {
			return slackerror.Wrap(err, "error copying local template")
		}
	}

	// Clean the new project by removing unnecessary files, such as a .git directory
	// TODO - what other files should we remove? Keeping `.gitignore` is important for the project integrity
	err := fs.RemoveAll(filepath.Join(dirPath, ".git"))
	if err != nil {
		return slackerror.Wrap(err, "Error removing .git directory from project")
	}

	return nil
}

// normalizeSubdir cleans the subdir path and returns "" if it resolves to root.
func normalizeSubdir(subdir string) (string, error) {
	if subdir == "" {
		return "", nil
	}
	cleaned := filepath.Clean(subdir)
	if cleaned == "." || cleaned == "/" {
		return "", nil
	}
	if !filepath.IsLocal(cleaned) {
		return "", slackerror.New(slackerror.ErrSubdirNotFound).
			WithMessage("Subdirectory path %q must be relative and within the template", subdir)
	}
	return cleaned, nil
}

// createAppFromSubdir clones the full template into a temp directory, then copies
// only the specified subdirectory to the final project path.
func createAppFromSubdir(ctx context.Context, dirPath string, template Template, gitBranch string, subdir string, fs afero.Fs) error {
	tmpDirRoot := afero.GetTempDir(fs, "")
	tmpDir, err := afero.TempDir(fs, tmpDirRoot, "slack-create-")
	if err != nil {
		return slackerror.Wrap(err, "failed to create temporary directory")
	}
	defer func() { _ = fs.RemoveAll(tmpDir) }()

	cloneDir := filepath.Join(tmpDir, "repo")
	if err := createApp(ctx, cloneDir, template, gitBranch, fs); err != nil {
		return err
	}

	subdirPath := filepath.Join(cloneDir, subdir)
	info, err := fs.Stat(subdirPath)
	if err != nil {
		if os.IsNotExist(err) {
			return slackerror.New(slackerror.ErrSubdirNotFound).
				WithMessage("Subdirectory %q was not found in the template", subdir).
				WithRemediation("Check that the path exists in the template at %q", template.GetTemplatePath())
		}
		return slackerror.Wrap(err, "failed to access subdirectory")
	}
	if !info.IsDir() {
		return slackerror.New(slackerror.ErrSubdirNotFound).
			WithMessage("Path %q in the template is not a directory", subdir)
	}

	return goutils.CopyDirectory(goutils.CopyDirectoryOpts{
		Src:               subdirPath,
		Dst:               dirPath,
		IgnoreDirectories: copyIgnoreDirectories,
		IgnoreFiles:       copyIgnoreFiles,
	})
}

// InstallProjectDependencies configures the project and reports runtime install
// failures separately from best-effort configuration updates.
func InstallProjectDependencies(
	ctx context.Context,
	clients *shared.ClientFactory,
	projectDirPath string,
) ([]string, error) {
	var outputs []string

	// Start the spinner
	spinnerText := fmt.Sprintf(
		"Project Dependencies %s",
		style.Secondary("(installing... this may take a second)"),
	)
	spinner := style.NewSpinner(clients.IO.WriteErr())
	spinner.Update(spinnerText, "").Start()

	// Stop the spinner when the function returns
	defer func() {
		spinnerText = style.Sectionf(style.TextSection{
			Text:      "Project Dependencies",
			Secondary: outputs,
		})
		spinner.Update(spinnerText, "package").Stop()
	}()

	// Initialize the project runtime
	if err := clients.InitRuntime(ctx, projectDirPath); err != nil {
		clients.IO.PrintDebug(ctx, "Error detecting the runtime of the project: %s", err)
	} else {
		clients.IO.PrintDebug(ctx, "Detected a project using %s", style.Highlight(clients.Runtime.Name()))
	}

	// Create a .slack directory
	dotSlackDirPath, err := config.CreateProjectConfigDir(ctx, clients.Fs, projectDirPath)
	dotSlackDirPathRel, _ := filepath.Rel(filepath.Dir(projectDirPath), dotSlackDirPath)
	dotSlackDirPathRelStyled := style.Highlight(dotSlackDirPathRel)

	switch {
	case os.IsExist(err):
		outputs = append(outputs, fmt.Sprintf("Found %s", dotSlackDirPathRelStyled))
	case err != nil:
		outputs = append(outputs, fmt.Sprintf("Error adding the directory %s: %s", dotSlackDirPathRel, err))
	default:
		outputs = append(outputs, fmt.Sprintf("Added %s", dotSlackDirPathRelStyled))
	}

	// Create .slack/.gitignore file
	gitignoreFilePath, err := config.CreateProjectConfigDirDotGitIgnoreFile(clients.Fs, projectDirPath)
	gitignoreFilePathRel, _ := filepath.Rel(filepath.Dir(projectDirPath), gitignoreFilePath)
	gitignoreFilePathRelStyled := style.Highlight(gitignoreFilePathRel)

	switch {
	case os.IsExist(err):
		outputs = append(outputs, fmt.Sprintf("Found %s", gitignoreFilePathRelStyled))
	case err != nil:
		outputs = append(outputs, fmt.Sprintf("Error adding the file %s: %s", gitignoreFilePathRel, err))
	default:
		outputs = append(outputs, fmt.Sprintf("Added %s", gitignoreFilePathRelStyled))
	}

	// Create .slack/config.json file
	configJSONFilePath, err := config.CreateProjectConfigJSONFile(clients.Fs, projectDirPath)
	configJSONFilePathRel, _ := filepath.Rel(filepath.Dir(projectDirPath), configJSONFilePath)
	configJSONFilePathRelStyled := style.Highlight(configJSONFilePathRel)

	switch {
	case os.IsExist(err):
		outputs = append(outputs, fmt.Sprintf("Found %s", configJSONFilePathRelStyled))
	case err != nil:
		outputs = append(outputs, fmt.Sprintf("Error adding the file %s: %s", configJSONFilePathRel, err))
	default:
		outputs = append(outputs, fmt.Sprintf("Added %s", configJSONFilePathRelStyled))
	}

	// Create .slack/hooks.json file
	var hooksJSONTemplate = []byte("{}")
	if clients.Runtime != nil {
		hooksJSONTemplate = clients.Runtime.HooksJSONTemplate()
	}

	hooksJSONFilePath, err := config.CreateProjectHooksJSONFile(clients.Fs, projectDirPath, hooksJSONTemplate)
	hooksJSONFilePathRel, _ := filepath.Rel(filepath.Dir(projectDirPath), hooksJSONFilePath)
	hooksJSONFilePathRelStyled := style.Highlight(hooksJSONFilePathRel)

	switch {
	case os.IsExist(err):
		outputs = append(outputs, fmt.Sprintf("Found %s", hooksJSONFilePathRelStyled))
	case err != nil:
		outputs = append(outputs, fmt.Sprintf("Error adding the file %s: %s", hooksJSONFilePathRel, err))
	default:
		outputs = append(outputs, fmt.Sprintf("Added %s", hooksJSONFilePathRelStyled))
	}

	// Set "project_id" in .slack/config.json
	if projectID, err := clients.Config.ProjectConfig.InitProjectID(ctx, true); err != nil {
		clients.IO.PrintDebug(ctx, "Error initializing a project_id: %s", err)
	} else {
		// Used by Logstash
		clients.Config.ProjectID = projectID

		trace.SpanFromContext(ctx).SetAttributes(attribute.String("project_id", clients.Config.ProjectID))
	}

	// Get the manifest source from the project-level config
	manifestSource, err := clients.Config.ProjectConfig.GetManifestSource(ctx)
	if err != nil {
		clients.IO.PrintDebug(ctx, "Error getting manifest source: %s", err)
	}

	// Set "manifest.source" in .slack/config.json
	if err := config.SetManifestSource(ctx, clients.Fs, clients.Os, manifestSource); err != nil {
		clients.IO.PrintDebug(ctx, "Error setting manifest source in project-level config: %s", err)
	} else {
		manifestSourceStyled := style.Highlight(manifestSource.Human())

		outputs = append(outputs, fmt.Sprintf(
			"Updated app manifest source to %s",
			manifestSourceStyled,
		))
	}

	// Install the runtime's dependencies
	if clients.Runtime == nil {
		return outputs, nil
	}

	output, err := clients.Runtime.InstallProjectDependencies(ctx, projectDirPath, clients.HookExecutor, clients.IO, clients.Fs, clients.Os)
	output = strings.TrimSpace(output)
	if output != "" {
		outputs = append(outputs, output)
	}
	if err != nil {
		clients.IO.PrintDebug(ctx, "Failed to install %s dependencies in %s", clients.Runtime.Name(), projectDirPath)
		// Some runtimes already include the error in their output.
		if message := strings.TrimSpace(err.Error()); message != "" && !strings.Contains(output, message) {
			outputs = append(outputs, "Error: "+style.Highlight(message))
		}
	}
	return outputs, err
}

// generateGitZipFileURL will return the GitHub zip URL for a templateURL.
func generateGitZipFileURL(httpClient slackhttp.HTTPClient, templateURL string, gitBranch string) string {
	zipURL := strings.TrimSuffix(templateURL, ".git") + "/archive/refs/heads/"

	if gitBranch == "" {
		mainURL := zipURL + "main.zip"
		masterURL := zipURL + "master.zip"

		zipURL = deputil.URLChecker(httpClient, mainURL)
		if zipURL == "" {
			zipURL = deputil.URLChecker(httpClient, masterURL)
		}
	} else {
		zipURL = zipURL + gitBranch + ".zip"
	}
	return zipURL
}

func createGitArgs(templatePath string, dirPath string, gitBranch string) []string {
	gitArgs := []string{"clone", "--depth=1", templatePath, dirPath}
	gitBranch = strings.Trim(gitBranch, " ")

	// GitBranchFlag
	if gitBranch != "" {
		gitArgs = append(gitArgs, "--branch", gitBranch)
	}

	return gitArgs
}
