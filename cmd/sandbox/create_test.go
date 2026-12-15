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

package sandbox

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/slackapi/slack-cli/internal/api"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/slackapi/slack-cli/test/testutil"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestCreateCommand(t *testing.T) {
	archiveDate := time.Now().UTC().AddDate(0, 6, 0).Truncate(24 * time.Hour)
	archiveDateStr := archiveDate.Format("2006-01-02")
	archiveEpoch := archiveDate.Unix()

	testutil.TableTestCommand(t, testutil.CommandTests{
		"create success": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "test-box",
				"--domain", "test-box",
				"--password", "mypass",
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				testToken := "xoxb-test-token"
				cm.Auth.On("AuthWithToken", mock.Anything, testToken).Return(types.SlackAuth{Token: testToken}, nil)
				cm.Auth.On("ResolveAPIHost", mock.Anything, mock.Anything, mock.Anything).Return("https://api.slack.com")
				cm.Auth.On("ResolveLogstashHost", mock.Anything, mock.Anything).Return("https://slackb.com/events/cli")
				cm.API.On("CreateSandbox", mock.Anything, testToken, "test-box", "test-box", "mypass", "", "", 0, "", int64(0), false, false).
					Return("T123", "https://test-box.slack.com", nil)
				cm.API.On("UsersInfo", mock.Anything, mock.Anything, mock.Anything).Return(&types.UserInfo{Profile: types.UserProfile{}}, nil)

				mockSandboxLoginNotEnabled(t, cm)
				cm.AddDefaultMocks()
			},
			ExpectedStdoutOutputs: []string{"T123", "https://test-box.slack.com", "Sandbox Created"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.Auth.AssertCalled(t, "AuthWithToken", mock.Anything, "xoxb-test-token")
				cm.API.AssertCalled(t, "CreateSandbox", mock.Anything, "xoxb-test-token", "test-box", "test-box", "mypass", "", "", 0, "", int64(0), false, false)
			},
		},
		"create without domain flag": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "My Test Box",
				"--password", "pass",
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				testToken := "xoxb-test-token"
				cm.Auth.On("AuthWithToken", mock.Anything, testToken).Return(types.SlackAuth{Token: testToken}, nil)
				cm.Auth.On("ResolveAPIHost", mock.Anything, mock.Anything, mock.Anything).Return("https://api.slack.com")
				cm.Auth.On("ResolveLogstashHost", mock.Anything, mock.Anything).Return("https://slackb.com/events/cli")
				cm.API.On("CreateSandbox", mock.Anything, testToken, "My Test Box", "", "pass", "", "", 0, "", int64(0), false, false).
					Return("T789", "https://my-test-box.slack.com", nil)

				mockSandboxLoginNotEnabled(t, cm)
				cm.AddDefaultMocks()
			},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertCalled(t, "CreateSandbox", mock.Anything, "xoxb-test-token", "My Test Box", "", "pass", "", "", 0, "", int64(0), false, false)
			},
		},
		"create with password-free sign-in": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "pwfree-box",
				"--domain", "pwfree-box",
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				testToken := "xoxb-test-token"
				cm.Auth.On("AuthWithToken", mock.Anything, testToken).Return(types.SlackAuth{Token: testToken}, nil)
				cm.Auth.On("ResolveAPIHost", mock.Anything, mock.Anything, mock.Anything).Return("https://api.slack.com")
				cm.Auth.On("ResolveLogstashHost", mock.Anything, mock.Anything).Return("https://slackb.com/events/cli")
				cm.API.On("CreateSandbox", mock.Anything, testToken, "pwfree-box", "pwfree-box", "", "", "", 0, "", int64(0), false, true).
					Return("T456", "https://pwfree-box.slack.com", nil)

				mockSandboxLoginNotEnabled(t, cm)
				cm.AddDefaultMocks()
			},
			ExpectedStdoutOutputs: []string{"T456", "https://pwfree-box.slack.com", "Sandbox Created"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertCalled(t, "CreateSandbox", mock.Anything, "xoxb-test-token", "pwfree-box", "pwfree-box", "", "", "", 0, "", int64(0), false, true)
			},
		},
		"create with a relative time-to-live value": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "tmp-box",
				"--domain", "tmp-box",
				"--password", "pass",
				"--archive-ttl", "1d",
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				testToken := "xoxb-test-token"
				cm.Auth.On("AuthWithToken", mock.Anything, testToken).Return(types.SlackAuth{Token: testToken}, nil)
				cm.Auth.On("ResolveAPIHost", mock.Anything, mock.Anything, mock.Anything).Return("https://api.slack.com")
				cm.Auth.On("ResolveLogstashHost", mock.Anything, mock.Anything).Return("https://slackb.com/events/cli")
				cm.API.On("CreateSandbox", mock.Anything, testToken, "tmp-box", "tmp-box", "pass", "", "", 0, "", mock.MatchedBy(func(v int64) bool { return v > 0 }), false, false).
					Return("T111", "https://tmp-box.slack.com", nil)

				mockSandboxLoginNotEnabled(t, cm)
				cm.AddDefaultMocks()
			},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertCalled(t, "CreateSandbox", mock.Anything, "xoxb-test-token", "tmp-box", "tmp-box", "pass", "", "", 0, "", mock.MatchedBy(func(v int64) bool { return v > 0 }), false, false)
			},
		},
		"create API error": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "err-box",
				"--domain", "err-box",
				"--password", "pass",
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				testToken := "xoxb-test-token"
				cm.Auth.On("AuthWithToken", mock.Anything, testToken).Return(types.SlackAuth{Token: testToken}, nil)
				cm.Auth.On("ResolveAPIHost", mock.Anything, mock.Anything, mock.Anything).Return("https://api.slack.com")
				cm.Auth.On("ResolveLogstashHost", mock.Anything, mock.Anything).Return("https://slackb.com/events/cli")
				cm.API.On("CreateSandbox", mock.Anything, testToken, "err-box", "err-box", "pass", "", "", 0, "", int64(0), false, false).
					Return("", "", errors.New("api_error"))

				mockSandboxLoginNotEnabled(t, cm)
				cm.AddDefaultMocks()
			},
			ExpectedErrorStrings: []string{"api_error"},
		},
		"create with 'default' template": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "tpl-box",
				"--domain", "tpl-box",
				"--password", "pass",
				"--template", "default",
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				testToken := "xoxb-test-token"
				cm.Auth.On("AuthWithToken", mock.Anything, testToken).Return(types.SlackAuth{Token: testToken}, nil)
				cm.Auth.On("ResolveAPIHost", mock.Anything, mock.Anything, mock.Anything).Return("https://api.slack.com")
				cm.Auth.On("ResolveLogstashHost", mock.Anything, mock.Anything).Return("https://slackb.com/events/cli")
				cm.API.On("CreateSandbox", mock.Anything, testToken, "tpl-box", "tpl-box", "pass", "", "", 1, "", int64(0), false, false).
					Return("T333", "https://tpl-box.slack.com", nil)

				mockSandboxLoginNotEnabled(t, cm)
				cm.AddDefaultMocks()
			},
			ExpectedStdoutOutputs: []string{"T333", "https://tpl-box.slack.com", "Sandbox Created"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertCalled(t, "CreateSandbox", mock.Anything, "xoxb-test-token", "tpl-box", "tpl-box", "pass", "", "", 1, "", int64(0), false, false)
			},
		},
		"create with partner flag": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "partner-box",
				"--domain", "partner-box",
				"--password", "pass",
				"--partner",
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				testToken := "xoxb-test-token"
				cm.Auth.On("AuthWithToken", mock.Anything, testToken).Return(types.SlackAuth{Token: testToken}, nil)
				cm.Auth.On("ResolveAPIHost", mock.Anything, mock.Anything, mock.Anything).Return("https://api.slack.com")
				cm.Auth.On("ResolveLogstashHost", mock.Anything, mock.Anything).Return("https://slackb.com/events/cli")
				cm.API.On("CreateSandbox", mock.Anything, testToken, "partner-box", "partner-box", "pass", "", "", 0, "", int64(0), true, false).
					Return("T555", "https://partner-box.slack.com", nil)

				mockSandboxLoginNotEnabled(t, cm)
				cm.AddDefaultMocks()
			},
			ExpectedStdoutOutputs: []string{"T555", "https://partner-box.slack.com", "Sandbox Created"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertCalled(t, "CreateSandbox", mock.Anything, "xoxb-test-token", "partner-box", "partner-box", "pass", "", "", 0, "", int64(0), true, false)
			},
		},
		"create with invalid template fails": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "tmpl-box",
				"--domain", "tmpl-box",
				"--password", "pass",
				"--template", "invalid",
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				testToken := "xoxb-test-token"
				cm.Auth.On("AuthWithToken", mock.Anything, testToken).Return(types.SlackAuth{Token: testToken}, nil)
				cm.Auth.On("ResolveAPIHost", mock.Anything, mock.Anything, mock.Anything).Return("https://api.slack.com")
				cm.Auth.On("ResolveLogstashHost", mock.Anything, mock.Anything).Return("https://slackb.com/events/cli")

				mockSandboxLoginNotEnabled(t, cm)
				cm.AddDefaultMocks()
			},
			ExpectedErrorStrings: []string{"Invalid template"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertNotCalled(t, "CreateSandbox", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			},
		},
		"create with archive-date": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "date-box",
				"--domain", "date-box",
				"--password", "pass",
				"--archive-date", archiveDateStr,
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				testToken := "xoxb-test-token"
				cm.Auth.On("AuthWithToken", mock.Anything, testToken).Return(types.SlackAuth{Token: testToken}, nil)
				cm.Auth.On("ResolveAPIHost", mock.Anything, mock.Anything, mock.Anything).Return("https://api.slack.com")
				cm.Auth.On("ResolveLogstashHost", mock.Anything, mock.Anything).Return("https://slackb.com/events/cli")
				cm.API.On("CreateSandbox", mock.Anything, testToken, "date-box", "date-box", "pass", "", "", 0, "", archiveEpoch, false, false).
					Return("T222", "https://date-box.slack.com", nil)

				mockSandboxLoginNotEnabled(t, cm)
				cm.AddDefaultMocks()
			},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertCalled(t, "CreateSandbox", mock.Anything, "xoxb-test-token", "date-box", "date-box", "pass", "", "", 0, "", archiveEpoch, false, false)
			},
		},
		"create with both archive and archive-date fails": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "tmp-box",
				"--domain", "tmp-box",
				"--password", "pass",
				"--archive-ttl", "1d",
				"--archive-date", "2025-12-31",
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				testToken := "xoxb-test-token"
				cm.Auth.On("AuthWithToken", mock.Anything, testToken).Return(types.SlackAuth{Token: testToken}, nil)
				cm.Auth.On("ResolveAPIHost", mock.Anything, mock.Anything, mock.Anything).Return("https://api.slack.com")
				cm.Auth.On("ResolveLogstashHost", mock.Anything, mock.Anything).Return("https://slackb.com/events/cli")

				mockSandboxLoginNotEnabled(t, cm)
				cm.AddDefaultMocks()
			},
			ExpectedErrorStrings: []string{"Cannot use both --archive-ttl and --archive-date"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertNotCalled(t, "CreateSandbox", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			},
		},
		"create with invalid archive-ttl value fails": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "tmp-box",
				"--domain", "tmp-box",
				"--password", "pass",
				"--archive-ttl", "invalid",
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				testToken := "xoxb-test-token"
				cm.Auth.On("AuthWithToken", mock.Anything, testToken).Return(types.SlackAuth{Token: testToken}, nil)
				cm.Auth.On("ResolveAPIHost", mock.Anything, mock.Anything, mock.Anything).Return("https://api.slack.com")
				cm.Auth.On("ResolveLogstashHost", mock.Anything, mock.Anything).Return("https://slackb.com/events/cli")

				mockSandboxLoginNotEnabled(t, cm)
				cm.AddDefaultMocks()
			},
			ExpectedErrorStrings: []string{"Invalid TTL"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertNotCalled(t, "CreateSandbox", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			},
		},
		"logs in to the new sandbox": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "test-box",
				"--domain", "test-box",
				"--password", "mypass",
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				cm.API.On("SandboxLogin", mock.Anything, "xoxb-test-token", "T222").Return(&api.SandboxLoginResult{
					SandboxTeamID: "E222",
					SandboxDomain: "test-box",
					SandboxUserID: "U222",
					AccessToken:   "xoxe.xoxp-sandbox",
					RefreshToken:  "xoxe-refresh",
					ExpiresAt:     1700000000,
				}, nil)
				setupCreateMocks(t, ctx, cm, "test-box", "test-box", "mypass", int64(0), false)
				cm.Auth.On("SetAuth", mock.Anything, mock.Anything).Return(types.SlackAuth{}, "", nil)
				cm.Auth.On("IsAPIHostSlackProd", mock.Anything).Return(true)
			},
			ExpectedStdoutOutputs: []string{"Sandbox Created", "T222", "You're logged in and can start developing with slack run"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.Auth.AssertCalled(t, "SetAuth", mock.Anything, mock.MatchedBy(func(auth types.SlackAuth) bool {
					return auth.Token == "xoxe.xoxp-sandbox" &&
						auth.RefreshToken == "xoxe-refresh" &&
						auth.ExpiresAt == 1700000000 &&
						auth.TeamID == "E222" &&
						auth.TeamDomain == "test-box" &&
						auth.UserID == "U222" &&
						auth.EnterpriseID == "E222" &&
						auth.IsEnterpriseInstall &&
						auth.APIHost == nil
				}))
			},
		},
		"retries the sandbox login while the new sandbox is not found": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "test-box",
				"--domain", "test-box",
				"--password", "mypass",
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				cm.API.On("SandboxLogin", mock.Anything, "xoxb-test-token", "T222").
					Return(nil, slackerror.New(slackerror.ErrSandboxNotFound)).Once()
				cm.API.On("SandboxLogin", mock.Anything, "xoxb-test-token", "T222").
					Return(&api.SandboxLoginResult{SandboxTeamID: "T222", AccessToken: "xoxe.xoxp-sandbox"}, nil).Once()
				setupCreateMocks(t, ctx, cm, "test-box", "test-box", "mypass", int64(0), false)
				cm.Auth.On("SetAuth", mock.Anything, mock.Anything).Return(types.SlackAuth{}, "", nil)
				cm.Auth.On("IsAPIHostSlackProd", mock.Anything).Return(true)
			},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertNumberOfCalls(t, "SandboxLogin", 2)
				cm.Auth.AssertCalled(t, "SetAuth", mock.Anything, mock.MatchedBy(func(auth types.SlackAuth) bool {
					return auth.TeamID == "T222" && !auth.IsEnterpriseInstall && auth.EnterpriseID == ""
				}))
			},
		},
		"warns when the sandbox login is not enabled for the user": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "test-box",
				"--domain", "test-box",
				"--password", "mypass",
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupCreateMocks(t, ctx, cm, "test-box", "test-box", "mypass", int64(0), false)
			},
			ExpectedStdoutOutputs: []string{"Sandbox Created", "T222"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertNumberOfCalls(t, "SandboxLogin", 1)
				cm.Auth.AssertNotCalled(t, "SetAuth", mock.Anything, mock.Anything)
				assert.NotContains(t, cm.GetStdoutOutput(), "You're logged in")
			},
		},
	}, func(cf *shared.ClientFactory) *cobra.Command {
		return NewCreateCommand(cf)
	})
}

// setupTestSandboxLogin removes the waits between sandbox login attempts for the test
func setupTestSandboxLogin(t *testing.T) {
	t.Helper()
	initialDelay, retryDelay := sandboxLoginInitialDelay, sandboxLoginRetryDelay
	sandboxLoginInitialDelay, sandboxLoginRetryDelay = 0, 0
	t.Cleanup(func() {
		sandboxLoginInitialDelay, sandboxLoginRetryDelay = initialDelay, retryDelay
	})
}

func setupCreateMocks(t *testing.T, ctx context.Context, cm *shared.ClientsMock, name, domain, password string, archiveEpoch interface{}, partner bool) {
	t.Helper()
	testToken := "xoxb-test-token"
	cm.Auth.On("AuthWithToken", mock.Anything, testToken).Return(types.SlackAuth{Token: testToken}, nil)
	cm.Auth.On("ResolveAPIHost", mock.Anything, mock.Anything, mock.Anything).Return("https://api.slack.com")
	cm.Auth.On("ResolveLogstashHost", mock.Anything, mock.Anything).Return("https://slackb.com/events/cli")
	cm.API.On("CreateSandbox", mock.Anything, testToken, name, domain, password, "", "", 0, "", archiveEpoch, partner, false).
		Return("T222", "https://"+domain+".slack.com", nil)
	mockSandboxLoginNotEnabled(t, cm)
	cm.AddDefaultMocks()
}

// mockSandboxLoginNotEnabled returns a feature_not_enabled error from the sandbox login after create.
// Mocks for a successful login must be added before this one, since the first matching mock is used.
func mockSandboxLoginNotEnabled(t *testing.T, cm *shared.ClientsMock) {
	t.Helper()
	setupTestSandboxLogin(t)
	cm.API.On("SandboxLogin", mock.Anything, mock.Anything, mock.Anything).
		Return(nil, slackerror.New(slackerror.ErrAPIFeatureNotEnabled))
}

func setupCreateAuthOnly(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
	t.Helper()
	testToken := "xoxb-test-token"
	cm.Auth.On("AuthWithToken", mock.Anything, testToken).Return(types.SlackAuth{Token: testToken}, nil)
	cm.Auth.On("ResolveAPIHost", mock.Anything, mock.Anything, mock.Anything).Return("https://api.slack.com")
	cm.Auth.On("ResolveLogstashHost", mock.Anything, mock.Anything).Return("https://slackb.com/events/cli")
	mockSandboxLoginNotEnabled(t, cm)
	cm.AddDefaultMocks()
}

func Test_getEpochFromTTL(t *testing.T) {
	testutil.TableTestCommand(t, testutil.CommandTests{
		"1d": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "ttl-box",
				"--domain", "ttl-box",
				"--password", "pass",
				"--archive-ttl", "1d",
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupCreateMocks(t, ctx, cm, "ttl-box", "ttl-box", "pass", mock.MatchedBy(func(x int64) bool { return x > 0 }), false)
			},
			ExpectedStdoutOutputs: []string{"Sandbox Created"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertCalled(t, "CreateSandbox", mock.Anything, "xoxb-test-token", "ttl-box", "ttl-box", "pass", "", "", 0, "", mock.MatchedBy(func(x int64) bool { return x > 0 }), false, false)
			},
		},
		"1w": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "ttl-box",
				"--domain", "ttl-box",
				"--password", "pass",
				"--archive-ttl", "1w",
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupCreateMocks(t, ctx, cm, "ttl-box", "ttl-box", "pass", mock.MatchedBy(func(x int64) bool { return x > 0 }), false)
			},
			ExpectedStdoutOutputs: []string{"Sandbox Created"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertCalled(t, "CreateSandbox", mock.Anything, "xoxb-test-token", "ttl-box", "ttl-box", "pass", "", "", 0, "", mock.MatchedBy(func(x int64) bool { return x > 0 }), false, false)
			},
		},
		"6mo": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "ttl-box",
				"--domain", "ttl-box",
				"--password", "pass",
				"--archive-ttl", "6mo",
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupCreateMocks(t, ctx, cm, "ttl-box", "ttl-box", "pass", mock.MatchedBy(func(x int64) bool { return x > 0 }), false)
			},
			ExpectedStdoutOutputs: []string{"Sandbox Created"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertCalled(t, "CreateSandbox", mock.Anything, "xoxb-test-token", "ttl-box", "ttl-box", "pass", "", "", 0, "", mock.MatchedBy(func(x int64) bool { return x > 0 }), false, false)
			},
		},
		"invalid": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "ttl-box",
				"--domain", "ttl-box",
				"--password", "pass",
				"--archive-ttl", "invalid",
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupCreateAuthOnly(t, ctx, cm)
			},
			ExpectedErrorStrings: []string{"Invalid TTL"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertNotCalled(t, "CreateSandbox", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			},
		},
	}, func(cf *shared.ClientFactory) *cobra.Command {
		return NewCreateCommand(cf)
	})
}

func Test_getEpochFromDate(t *testing.T) {
	validDate := time.Now().UTC().Add(7 * 24 * time.Hour).Truncate(24 * time.Hour)
	validDateStr := validDate.Format("2006-01-02")
	validEpoch := validDate.Unix()

	testutil.TableTestCommand(t, testutil.CommandTests{
		"valid": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "date-box",
				"--domain", "date-box",
				"--password", "pass",
				"--archive-date", validDateStr,
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupCreateMocks(t, ctx, cm, "date-box", "date-box", "pass", validEpoch, false)
			},
			ExpectedStdoutOutputs: []string{"Sandbox Created"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertCalled(t, "CreateSandbox", mock.Anything, "xoxb-test-token", "date-box", "date-box", "pass", "", "", 0, "", validEpoch, false, false)
			},
		},
		"invalid format": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "date-box",
				"--domain", "date-box",
				"--password", "pass",
				"--archive-date", "12-31-2025",
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupCreateAuthOnly(t, ctx, cm)
			},
			ExpectedErrorStrings: []string{"Invalid archive date"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertNotCalled(t, "CreateSandbox", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			},
		},
		"invalid date": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "date-box",
				"--domain", "date-box",
				"--password", "pass",
				"--archive-date", "not-a-date",
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupCreateAuthOnly(t, ctx, cm)
			},
			ExpectedErrorStrings: []string{"Invalid archive date"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertNotCalled(t, "CreateSandbox", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			},
		},
		"date in past": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "date-box",
				"--domain", "date-box",
				"--password", "pass",
				"--archive-date", "2020-01-01",
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupCreateAuthOnly(t, ctx, cm)
			},
			ExpectedErrorStrings: []string{"Archive date must be in the future"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertNotCalled(t, "CreateSandbox", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			},
		},
	}, func(cf *shared.ClientFactory) *cobra.Command {
		return NewCreateCommand(cf)
	})
}

func Test_getTemplateID(t *testing.T) {
	testutil.TableTestCommand(t, testutil.CommandTests{
		"valid template name": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "tpl-box",
				"--domain", "tpl-box",
				"--password", "pass",
				"--template", "default",
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				testToken := "xoxb-test-token"
				cm.Auth.On("AuthWithToken", mock.Anything, testToken).Return(types.SlackAuth{Token: testToken}, nil)
				cm.Auth.On("ResolveAPIHost", mock.Anything, mock.Anything, mock.Anything).Return("https://api.slack.com")
				cm.Auth.On("ResolveLogstashHost", mock.Anything, mock.Anything).Return("https://slackb.com/events/cli")
				cm.API.On("CreateSandbox", mock.Anything, testToken, "tpl-box", "tpl-box", "pass", "", "", 1, "", int64(0), false, false).
					Return("T333", "https://tpl-box.slack.com", nil)
				mockSandboxLoginNotEnabled(t, cm)
				cm.AddDefaultMocks()
			},
			ExpectedStdoutOutputs: []string{"Sandbox Created"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertCalled(t, "CreateSandbox", mock.Anything, "xoxb-test-token", "tpl-box", "tpl-box", "pass", "", "", 1, "", int64(0), false, false)
			},
		},
		"integer value also accepted": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "tpl-box",
				"--domain", "tpl-box",
				"--password", "pass",
				"--template", "1",
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				testToken := "xoxb-test-token"
				cm.Auth.On("AuthWithToken", mock.Anything, testToken).Return(types.SlackAuth{Token: testToken}, nil)
				cm.Auth.On("ResolveAPIHost", mock.Anything, mock.Anything, mock.Anything).Return("https://api.slack.com")
				cm.Auth.On("ResolveLogstashHost", mock.Anything, mock.Anything).Return("https://slackb.com/events/cli")
				cm.API.On("CreateSandbox", mock.Anything, testToken, "tpl-box", "tpl-box", "pass", "", "", 1, "", int64(0), false, false).
					Return("T333", "https://tpl-box.slack.com", nil)
				mockSandboxLoginNotEnabled(t, cm)
				cm.AddDefaultMocks()
			},
			ExpectedStdoutOutputs: []string{"Sandbox Created"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertCalled(t, "CreateSandbox", mock.Anything, "xoxb-test-token", "tpl-box", "tpl-box", "pass", "", "", 1, "", int64(0), false, false)
			},
		},
		"invalid template name fails": {
			CmdArgs: []string{
				"--token", "xoxb-test-token",
				"--name", "tpl-box",
				"--domain", "tpl-box",
				"--password", "pass",
				"--template", "invalid",
			},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupCreateAuthOnly(t, ctx, cm)
			},
			ExpectedErrorStrings: []string{"Invalid template"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertNotCalled(t, "CreateSandbox", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			},
		},
	}, func(cf *shared.ClientFactory) *cobra.Command {
		return NewCreateCommand(cf)
	})
}
