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

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"

	"github.com/slackapi/slack-cli/internal/api"
	"github.com/slackapi/slack-cli/internal/config"
	"github.com/slackapi/slack-cli/internal/prompts"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/slackapi/slack-cli/internal/style"
	"github.com/spf13/cobra"
)

type cmdFlags struct {
	method  string
	json    string
	data    string
	headers []string
	include bool
	noAuth  bool
}

var flags cmdFlags

// NewCommand returns a new Cobra command for calling Slack API methods
func NewCommand(clients *shared.ClientFactory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "api <method> [key=value ...] [flags]",
		Short: "Call any Slack API method",
		Long: strings.Join([]string{
			"Call any Slack API method directly.",
			"",
			"The method argument is the Slack API method name (e.g., \"chat.postMessage\").",
			"Parameters are passed as key=value pairs, a JSON body, or via flags.",
			"",
			"Body format is auto-detected from positional arguments:",
			"  - Multiple key=value args: form-encoded (token in request body)",
			"  - Single arg starting with \\{ or \\[: JSON (Bearer token in header)",
			"  - No args: form-encoded (token in request body)",
			"",
			"Use --json to explicitly send a JSON body, or --data for a form-encoded body string.",
			"",
			"With --method GET or HEAD, key=value args and --data are sent as query",
			"parameters and the token is sent in the Authorization header. A JSON body",
			"is still sent as given.",
			"",
			"Token resolution (in priority order):",
			"  1. --token flag              Explicit token value",
			"  2. --app flag                Install app and use bot token (requires a project)",
			"  3. SLACK_BOT_TOKEN env var   Bot token (set during slack deploy)",
			"  4. SLACK_USER_TOKEN env var  User token",
			"  5. App prompt (in project)   Select installed app or \"No app\"",
			"",
			"If no token is available, the request is sent without authentication.",
			"Use --no-auth to skip authentication entirely and send the request without",
			"a token.",
			"",
			"The response body is always printed. The command exits with an error when the",
			"HTTP status is outside 2xx or the JSON response has \"ok\": false.",
			"",
			"See all methods at: https://docs.slack.dev/reference/methods",
		}, "\n"),
		Example: style.ExampleCommandsf([]style.ExampleCommand{
			{Command: "api api.test", Meaning: "Test your API connection"},
			{Command: "api auth.test", Meaning: "Check authentication"},
			{Command: "api bookmarks.add channel_id=C0123456 title=Docs link=https://example.com", Meaning: "Add a bookmark to a channel"},
			{Command: "api chat.postMessage channel=C0123456 text=\"Hello\"", Meaning: "Send a message to a channel using form-encoded string"},
			{Command: `api chat.postMessage --json '{"channel":"C0123456","text":"Hello"}'`, Meaning: "Send a message to a channel using JSON"},
			{Command: "api chat.update channel=C0123456 ts=1234567890.123456 text=\"Updated\"", Meaning: "Update a message"},
			{Command: "api conversations.create name=new-channel", Meaning: "Create a channel"},
			{Command: "api conversations.history channel=C0123456", Meaning: "Fetch messages from a channel"},
			{Command: "api conversations.info channel=C0123456", Meaning: "Get channel details"},
			{Command: "api conversations.list", Meaning: "List channels"},
			{Command: "api conversations.members channel=C0123456", Meaning: "List members in a channel"},
			{Command: "api files.upload channels=C0123456 filename=report.csv", Meaning: "Upload a file"},
			{Command: "api pins.add channel=C0123456 timestamp=1234567890.123456", Meaning: "Pin a message"},
			{Command: "api reactions.add channel=C0123456 timestamp=1234567890.123456 name=thumbsup", Meaning: "Add an emoji reaction"},
			{Command: "api reactions.list user=U0123456", Meaning: "List reactions for a user"},
			{Command: "api users.info user=U0123456", Meaning: "Get user details"},
			{Command: "api users.list", Meaning: "List workspace members"},
			{Command: "api users.profile.get user=U0123456", Meaning: "Get a user's profile"},
			{Command: `api blocks.validate --no-auth blocks='[{"type":"section","text":{"type":"mrkdwn","text":"Hello"}}]'`, Meaning: "Validate Block Kit blocks (no auth required)"},
			{Command: "api views.open trigger_id=T0123456 view={...}", Meaning: "Open a modal view"},
			{Command: "api views.update view_id=V0123456 view={...}", Meaning: "Update a modal view"},
		}),
		Args: cobra.MinimumNArgs(1),
		PreRunE: func(cmd *cobra.Command, args []string) error {
			clients.Config.SetFlags(cmd)
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAPICommand(cmd, clients, args)
		},
	}

	cmd.Flags().StringVarP(&flags.method, "method", "X", "POST", "HTTP method for the request")
	cmd.Flags().StringVar(&flags.json, "json", "", "JSON request body (uses Bearer token in Authorization header)")
	cmd.Flags().StringVar(&flags.data, "data", "", "form-encoded request body string (e.g. \"key1=val1&key2=val2\")")
	cmd.Flags().StringSliceVarP(&flags.headers, "header", "H", nil, "additional HTTP headers (format: \"Key: Value\")")
	cmd.Flags().BoolVarP(&flags.include, "include", "i", false, "include HTTP status code and response headers in output")
	cmd.Flags().BoolVar(&flags.noAuth, "no-auth", false, "skip authentication (send request without a token)")
	cmd.MarkFlagsMutuallyExclusive("json", "data")

	return cmd
}

// runAPICommand resolves a token, builds the request body, and sends a raw HTTP request to the Slack API
func runAPICommand(cmd *cobra.Command, clients *shared.ClientFactory, args []string) error {
	ctx := cmd.Context()
	method := args[0]
	params := args[1:]

	if flags.noAuth && (clients.Config.TokenFlag != "" || clients.Config.AppFlag != "") {
		return slackerror.New(slackerror.ErrMismatchedFlags).
			WithMessage("--no-auth cannot be used with --token or --app")
	}

	var token = ""
	if !flags.noAuth {
		var err error
		token, err = resolveToken(ctx, clients)
		if err != nil {
			return err
		}
	}

	apiHost := clients.Config.APIHostResolved
	if apiHost == "" {
		apiHost = "https://slack.com"
	}
	apiClient := api.NewClient(nil, apiHost, clients.IO)

	// Proxies often reject GET and HEAD requests that have a body, so form
	// params are sent in the query string with the token in the Authorization
	// header instead.
	bodyless := flags.method == http.MethodGet || flags.method == http.MethodHead
	endpoint := method
	jsonArg := len(params) == 1 && (strings.HasPrefix(params[0], "{") || strings.HasPrefix(params[0], "["))

	var bodyReader io.Reader
	var contentType string

	// When the token is placed in the request body (form-encoded), clear it so
	// RawRequest does not also send it in the Authorization header.
	switch {
	case flags.json != "":
		contentType = "application/json; charset=utf-8"
		bodyReader = strings.NewReader(flags.json)
	case flags.data != "" && bodyless:
		endpoint = method + "?" + flags.data
	case flags.data != "":
		contentType = "application/x-www-form-urlencoded"
		formData := flags.data
		if token != "" && !strings.Contains(formData, "token=") {
			if formData != "" {
				formData = formData + "&token=" + url.QueryEscape(token)
			} else {
				formData = "token=" + url.QueryEscape(token)
			}
		}
		bodyReader = strings.NewReader(formData)
		token = ""
	case jsonArg:
		contentType = "application/json; charset=utf-8"
		bodyReader = strings.NewReader(params[0])
	case len(params) > 0 && bodyless:
		values, err := parseParams(params)
		if err != nil {
			return err
		}
		endpoint = method + "?" + values.Encode()
	case len(params) > 0:
		contentType = "application/x-www-form-urlencoded"
		values, err := parseParams(params)
		if err != nil {
			return err
		}
		if token != "" && !values.Has("token") {
			values.Set("token", token)
		}
		bodyReader = strings.NewReader(values.Encode())
		token = ""
	case bodyless:
		// Send no body and keep the token for the Authorization header
	default:
		contentType = "application/x-www-form-urlencoded"
		values := url.Values{}
		if token != "" {
			values.Set("token", token)
		}
		bodyReader = strings.NewReader(values.Encode())
		token = ""
	}

	customHeaders := map[string]string{}
	for _, h := range flags.headers {
		key, value, ok := strings.Cut(h, ":")
		if !ok {
			return slackerror.New(slackerror.ErrInvalidArguments).
				WithMessage("invalid header %q: must be in \"Key: Value\" format", h)
		}
		customHeaders[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}

	resp, err := apiClient.RawRequest(ctx, flags.method, endpoint, token, bodyReader, contentType, customHeaders)
	if err != nil {
		return err
	}

	if flags.include {
		fmt.Fprintf(cmd.OutOrStdout(), "HTTP %d\n", resp.StatusCode)
		keys := make([]string, 0, len(resp.Header))
		for key := range resp.Header {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			for _, v := range resp.Header[key] {
				fmt.Fprintf(cmd.OutOrStdout(), "%s: %s\n", key, v)
			}
		}
		fmt.Fprintln(cmd.OutOrStdout())
	}

	output := resp.Body
	// Pretty-print for interactive terminals, compact for piped output (gh/git convention)
	if clients.IO.IsTTY() {
		var indented bytes.Buffer
		if json.Indent(&indented, resp.Body, "", "    ") == nil {
			output = indented.Bytes()
		}
	}
	fmt.Fprint(cmd.OutOrStdout(), string(output))

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return slackerror.New("api_request_failed").
			WithMessage("API request failed with status %d", resp.StatusCode)
	}

	var result map[string]json.RawMessage
	if json.Unmarshal(resp.Body, &result) == nil {
		var ok *bool
		if json.Unmarshal(result["ok"], &ok) == nil && ok != nil && !*ok {
			return apiResponseError(result["error"], method)
		}
	}

	return nil
}

func apiResponseError(rawError json.RawMessage, method string) error {
	rawError = bytes.TrimSpace(rawError)
	var code string
	if json.Unmarshal(rawError, &code) == nil && code != "" {
		return slackerror.NewAPIError(code, "", nil, method)
	}
	if len(rawError) == 0 || bytes.Equal(rawError, []byte("null")) || bytes.Equal(rawError, []byte(`""`)) {
		return slackerror.New("api_request_failed").
			WithMessage("API request failed with \"ok\": false")
	}
	return slackerror.New("api_request_failed").
		WithMessage("API request failed with error %s", rawError)
}

// parseParams converts key=value arguments into url.Values
func parseParams(params []string) (url.Values, error) {
	values := url.Values{}
	for _, param := range params {
		key, value, ok := strings.Cut(param, "=")
		if !ok {
			return nil, slackerror.New(slackerror.ErrInvalidArguments).
				WithMessage("invalid parameter %q: must be in key=value format", param)
		}
		values.Set(key, value)
	}
	return values, nil
}

// resolveToken determines the API token to use for the request
func resolveToken(ctx context.Context, clients *shared.ClientFactory) (string, error) {
	if clients.Config.TokenFlag != "" {
		return clients.Config.TokenFlag, nil
	}

	if clients.Config.AppFlag != "" {
		if _, err := clients.SDKConfig.Exists(); err != nil {
			return "", slackerror.New(slackerror.ErrInvalidSlackProjectDirectory).
				WithMessage("The --app flag needs a Slack project directory").
				WithRemediation("Run the command in a Slack project directory, or pass a token with --token")
		}
		selected, err := clients.Prompts.AppSelectPrompt(ctx, clients, prompts.ShowAllEnvironments, prompts.ShowInstalledAppsOnly)
		if err != nil {
			return "", err
		}
		if selected.App.AppID != "" {
			return installAndGetBotToken(ctx, clients, selected)
		}
	}

	if token := os.Getenv("SLACK_BOT_TOKEN"); token != "" {
		return token, nil
	}

	if token := os.Getenv("SLACK_USER_TOKEN"); token != "" {
		return token, nil
	}

	if sdkConfigExists, _ := clients.SDKConfig.Exists(); sdkConfigExists {
		selected, err := clients.Prompts.AppSelectPrompt(ctx, clients, prompts.ShowAllEnvironments, prompts.ShowInstalledAppsOnly, prompts.WithNoAppOption())
		if err != nil {
			if slackerror.Is(err, slackerror.ErrNoAppSelected) {
				return "", nil
			}
			return "", err
		}
		if selected.App.AppID != "" {
			return installAndGetBotToken(ctx, clients, selected)
		}
	}

	return "", nil
}

// installAndGetBotToken installs the selected app and returns its bot token
func installAndGetBotToken(ctx context.Context, clients *shared.ClientFactory, selected prompts.SelectedApp) (string, error) {
	manifestSource, _ := clients.Config.ProjectConfig.GetManifestSource(ctx)
	var slackManifest types.SlackYaml
	var err error
	if manifestSource.Equals(config.ManifestSourceRemote) {
		slackManifest, err = clients.AppClient().Manifest.GetManifestRemote(ctx, selected.Auth.Token, selected.App.AppID)
	} else {
		slackManifest, err = clients.AppClient().Manifest.GetManifestLocal(ctx, clients.SDKConfig, clients.HookExecutor)
	}
	if err != nil {
		return "", err
	}

	manifest := slackManifest.AppManifest
	if !selected.App.IsDev && manifest.IsFunctionRuntimeSlackHosted() {
		return "", slackerror.New(slackerror.ErrAppHosted).
			WithMessage("A deployed app that runs on Slack doesn't share its bot token with the CLI").
			WithRemediation("Choose the local app with --app local, or pass a token with --token")
	}
	botScopes := []string{}
	if manifest.OAuthConfig != nil && manifest.OAuthConfig.Scopes != nil {
		botScopes = manifest.OAuthConfig.Scopes.Bot
	}
	outgoingDomains := []string{}
	if manifest.OutgoingDomains != nil {
		outgoingDomains = *manifest.OutgoingDomains
	}

	result, installState, err := clients.API().DeveloperAppInstall(ctx, clients.IO, selected.Auth.Token, selected.App, botScopes, outgoingDomains, "", false)
	if err != nil {
		return "", err
	}
	switch installState {
	case "", types.InstallSuccess:
	case types.InstallRequestPending:
		return "", slackerror.New(slackerror.ErrAppApprovalRequestPending).
			WithRemediation("Ask an admin to approve the app, or pass a token with --token")
	case types.InstallRequestCancelled:
		return "", slackerror.New(slackerror.ErrAppInstall).
			WithMessage("The app needs admin approval and its approval request was cancelled").
			WithRemediation("Request approval again with `slack install`, or pass a token with --token")
	default:
		return "", slackerror.New(slackerror.ErrAppInstall).
			WithMessage("The app needs admin approval and no approval request was sent").
			WithRemediation("Request approval with `slack install`, or pass a token with --token")
	}
	if result.APIAccessTokens.Bot == "" {
		return "", slackerror.New(slackerror.ErrAppInstall).
			WithMessage("The app was installed but no bot token was returned").
			WithRemediation("Pass a token with --token")
	}

	return result.APIAccessTokens.Bot, nil
}
