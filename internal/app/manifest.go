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

package app

import (
	"context"
	"encoding/json"
	"maps"
	"path/filepath"
	"strings"

	"github.com/slackapi/slack-cli/internal/api"
	"github.com/slackapi/slack-cli/internal/config"
	"github.com/slackapi/slack-cli/internal/hooks"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/spf13/afero"
)

const manifestFileName = "manifest.json"

// ManifestClient can manage the state of the project's app manifest file
type ManifestClient struct {
	apiClient        api.APIInterface
	fs               afero.Fs
	domainAuthTokens string
	Env              map[string]string
}

type ManifestClientInterface interface {
	GetManifestLocal(ctx context.Context, sdkConfig hooks.SDKCLIConfig, hookExecutor hooks.HookExecutor) (types.SlackYaml, error)
	GetManifestRemote(ctx context.Context, token string, appID string) (types.SlackYaml, error)
}

// SetManifestEnvTeamVars sets environment variables that may affect app manifest values
func SetManifestEnvTeamVars(manifestEnv map[string]string, appTeamDomain string, isDev bool) map[string]string {
	localOrDeployed := "deployed"
	if isDev {
		localOrDeployed = "local"
	}

	if manifestEnv == nil {
		manifestEnv = map[string]string{}
	}

	manifestEnv["SLACK_WORKSPACE"] = appTeamDomain
	manifestEnv["SLACK_ENV"] = localOrDeployed

	return manifestEnv
}

// NewManifestClient returns a new, empty instance of the ManifestClient
func NewManifestClient(
	apiClient api.APIInterface,
	config *config.Config,
	fs afero.Fs,
) *ManifestClient {
	client := &ManifestClient{
		apiClient:        apiClient,
		fs:               fs,
		domainAuthTokens: config.DomainAuthTokens,
		Env:              config.ManifestEnv,
	}
	return client
}

// GetManifestLocal reads the local manifest, preferring the "get-manifest" hook
// when available. Falls back to reading manifest.json from the project root.
func (c *ManifestClient) GetManifestLocal(ctx context.Context, sdkConfig hooks.SDKCLIConfig, hookExecutor hooks.HookExecutor) (types.SlackYaml, error) {
	if sdkConfig.Hooks.GetManifest.IsAvailable() {
		return c.getManifestFromHook(ctx, sdkConfig, hookExecutor)
	}
	return c.getManifestFromFile(sdkConfig)
}

func (c *ManifestClient) getManifestFromFile(sdkConfig hooks.SDKCLIConfig) (types.SlackYaml, error) {
	var sl types.SlackYaml
	manifestPath := filepath.Join(sdkConfig.WorkingDirectory, manifestFileName)
	data, err := afero.ReadFile(c.fs, manifestPath)
	if err != nil {
		return sl, slackerror.New("Failed to read manifest file").
			WithRootCause(err).
			WithCode(slackerror.ErrNoFile)
	}
	if err := json.Unmarshal(data, &sl); err != nil {
		return sl, slackerror.New("Failed to parse manifest file").
			WithRootCause(err).
			WithCode(slackerror.ErrInvalidManifest)
	}
	return sl, nil
}

func (c *ManifestClient) getManifestFromHook(ctx context.Context, sdkConfig hooks.SDKCLIConfig, hookExecutor hooks.HookExecutor) (types.SlackYaml, error) {
	var sl types.SlackYaml

	var manifestHookOpts = hooks.HookExecOpts{
		Args: map[string]string{
			"source": sdkConfig.WorkingDirectory,
		},
		Env: map[string]string{
			"DENO_AUTH_TOKENS": c.domainAuthTokens,
		},
		Hook: sdkConfig.Hooks.GetManifest,
	}

	maps.Copy(manifestHookOpts.Env, c.Env)

	slackManifestInfo, err := hookExecutor.Execute(ctx, manifestHookOpts)
	if err != nil {
		manifestErr := slackerror.New("Failed to get app manifest details. Please check your manifest file.").
			WithRootCause(err).
			WithCode(slackerror.ErrInvalidManifest)
		if hookRejectedSourceFlag(err) {
			manifestErr = manifestErr.WithRemediation(
				"The \"get-manifest\" hook in \"%s\" is run with a --source flag appended\nRemove the hook to read \"%s\" from the project root",
				config.GetProjectHooksJSONFilePath(),
				manifestFileName,
			)
		}
		return sl, manifestErr
	}
	// Because we listen to file changes on localrun, we sometimes get a list
	// of files that changed printed on the console so we want to skip straight to where the
	// actual definition starts
	start := strings.Index(slackManifestInfo, "{")
	if start != -1 {
		slackManifestInfo = slackManifestInfo[start:]
	} else {
		return sl, slackerror.New("Invalid app manifest format, must be valid JSON").
			WithRootCause(err).
			WithCode(slackerror.ErrInvalidManifest)
	}

	err = json.Unmarshal([]byte(slackManifestInfo), &sl)
	return sl, err
}

// hookRejectedSourceFlag returns true when the hook failed on the --source flag
// the CLI appends, as a hand-written "cat manifest.json" hook does
func hookRejectedSourceFlag(err error) bool {
	for line := range strings.SplitSeq(err.Error(), "\n") {
		if strings.Contains(line, "--source") && !isNpmUnknownConfigWarning(line) && !isHookArgumentList(line) {
			return true
		}
	}
	return false
}

// isNpmUnknownConfigWarning returns true for the warning npm prints about a flag
// it doesn't know, which doesn't fail the hook
func isNpmUnknownConfigWarning(line string) bool {
	return strings.Contains(strings.ToLower(line), "npm warn unknown")
}

// isHookArgumentList returns true for a line that lists every appended flag, as
// a crashed runtime prints its arguments, rather than rejecting one
func isHookArgumentList(line string) bool {
	return strings.Contains(line, "--boundary")
}

// GetManifestRemote retrieves the current app manifest from app settings
func (c *ManifestClient) GetManifestRemote(ctx context.Context, token string, appID string) (types.SlackYaml, error) {
	response, err := c.apiClient.ExportAppManifest(ctx, token, appID)
	if err != nil {
		return types.SlackYaml{}, err
	}
	return response.Manifest, nil
}
