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

package feedback

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/slackapi/slack-cli/internal/api"
	"github.com/slackapi/slack-cli/internal/config"
	"github.com/slackapi/slack-cli/internal/iostreams"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/slackapi/slack-cli/internal/slacktrace"
	"github.com/slackapi/slack-cli/internal/style"
	"github.com/slackapi/slack-cli/test/testutil"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestFeedbackCommand(t *testing.T) {
	t.Run("when there is only one survey option", func(t *testing.T) {
		surveys := map[string]SlackSurvey{
			SlackPlatformFeedback: {
				Name:              SlackPlatformFeedback,
				PromptDisplayText: "Please complete this survey",
				URL:               url.URL{RawPath: "https://survey.com"},
				Config: func(clients *shared.ClientFactory) SurveyConfigInterface {
					return clients.Config.SystemConfig
				},
			},
		}

		// Prepare mocks
		ctx := slackcontext.MockContext(t.Context())
		clientsMock := shared.NewClientsMock()
		clientsMock.AddDefaultMocks()

		pcm := &config.ProjectConfigMock{}
		pcm.On("GetProjectID", mock.Anything).Return("projectID", nil)
		pcm.On("GetSurveyConfig", mock.Anything, SlackPlatformFeedback).Return(config.SurveyConfig{}, nil)
		clientsMock.Config.ProjectConfig = pcm

		scm := &config.SystemConfigMock{}
		scm.On("GetSurveyConfig", mock.Anything, SlackPlatformFeedback).Return(config.SurveyConfig{}, nil)
		scm.On("GetSystemID", mock.Anything).Return("systemID", nil)
		scm.On("SetSurveyConfig", mock.Anything, mock.Anything, mock.Anything).Return(nil)
		clientsMock.Config.SystemConfig = scm

		clientsMock.IO.On("ConfirmPrompt", mock.Anything, "Open in browser?", mock.Anything).Return(true, nil)
		clientsMock.Browser.On("OpenURL", "https://survey.com?project_id=projectID&system_id=systemID&utm_medium=cli&utm_source=cli").Return(nil)

		clients := shared.NewClientFactory(clientsMock.MockClientFactory())

		_surveys := SurveyStore
		SurveyStore = surveys
		defer func() { SurveyStore = _surveys }()

		// Execute test
		cmd := NewFeedbackCommand(clients)
		err := runFeedbackCommand(ctx, clients, cmd)

		// Assertions
		assert.NoError(t, err)
		clientsMock.Browser.AssertCalled(t, "OpenURL", "https://survey.com?project_id=projectID&system_id=systemID&utm_medium=cli&utm_source=cli")
		clientsMock.IO.AssertCalled(t, "PrintTrace", mock.Anything, slacktrace.FeedbackMessage, []string{SlackPlatformFeedback})
	})

	t.Run("when there are multiple survey options", func(t *testing.T) {
		surveys := map[string]SlackSurvey{
			"A_test": {
				Name:              "A_test",
				PromptDisplayText: "A",
				URL:               url.URL{RawPath: "https://A.com"},
				Config: func(clients *shared.ClientFactory) SurveyConfigInterface {
					return clients.Config.SystemConfig
				},
			},
			SlackPlatformFeedback: {
				Name:              SlackPlatformFeedback,
				PromptDisplayText: "PlatformSurvey survey",
				URL:               url.URL{RawPath: "https://survey.com"},
				Config: func(clients *shared.ClientFactory) SurveyConfigInterface {
					return clients.Config.SystemConfig
				},
			},
			"B_test": {
				Name:              "B_test",
				PromptDisplayText: "B",
				URL:               url.URL{RawPath: "https://B.com"},
				Config: func(clients *shared.ClientFactory) SurveyConfigInterface {
					return clients.Config.ProjectConfig
				},
			},
		}

		// Prepare mocks
		ctx := slackcontext.MockContext(t.Context())
		clientsMock := shared.NewClientsMock()
		clientsMock.AddDefaultMocks()

		scm := &config.SystemConfigMock{}
		scm.On("GetSurveyConfig", mock.Anything, mock.Anything).Return(config.SurveyConfig{}, nil)
		scm.On("GetSystemID", mock.Anything).Return("systemID", nil)
		scm.On("SetSurveyConfig", mock.Anything, mock.Anything, mock.Anything).Return(nil)
		clientsMock.Config.SystemConfig = scm

		pcm := &config.ProjectConfigMock{}
		pcm.On("GetSurveyConfig", mock.Anything, mock.Anything).Return(config.SurveyConfig{}, nil)
		pcm.On("GetProjectID", mock.Anything).Return("projectID", nil)
		clientsMock.Config.ProjectConfig = pcm

		clientsMock.IO.On("SelectPrompt", mock.Anything, "Feedback options", []string{"A", "B", "PlatformSurvey survey"}, iostreams.MatchPromptConfig(iostreams.SelectPromptConfig{
			Flag: clientsMock.Config.Flags.Lookup("name"),
		})).Return(iostreams.SelectPromptResponse{
			Prompt: true,
			Index:  2,
		}, nil)

		clientsMock.IO.On("ConfirmPrompt", mock.Anything, "Open in browser?", mock.Anything).Return(true, nil)
		clientsMock.Browser.On("OpenURL", "https://survey.com?project_id=projectID&system_id=systemID&utm_medium=cli&utm_source=cli").Return(nil)

		clients := shared.NewClientFactory(clientsMock.MockClientFactory())

		_surveys := SurveyStore
		SurveyStore = surveys
		defer func() { SurveyStore = _surveys }()

		// Execute test
		cmd := NewFeedbackCommand(clients)
		err := runFeedbackCommand(ctx, clients, cmd)
		assert.NoError(t, err)

		// Assertions
		clientsMock.Browser.AssertCalled(t, "OpenURL", "https://survey.com?project_id=projectID&system_id=systemID&utm_medium=cli&utm_source=cli")
		clientsMock.IO.AssertCalled(t, "PrintTrace", mock.Anything, slacktrace.FeedbackMessage, []string{SlackPlatformFeedback})
	})
}

func Test_initSurveyOpts(t *testing.T) {
	tests := map[string]struct {
		surveyConfig         config.SurveyConfig
		surveyConfigErr      error
		expectedDescriptions []string
	}{
		"uses the description when not yet completed": {
			surveyConfig:         config.SurveyConfig{},
			expectedDescriptions: []string{"About A"},
		},
		"uses the description when the config is not found": {
			surveyConfigErr:      slackerror.New(slackerror.ErrSurveyConfigNotFound),
			expectedDescriptions: []string{"About A"},
		},
		"adds the completed date after the description": {
			surveyConfig:         config.SurveyConfig{CompletedAt: "2026-12-07T15:04:47-05:00"},
			expectedDescriptions: []string{"About A (completed December 7, 2026)"},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.AddDefaultMocks()
			scm := &config.SystemConfigMock{}
			scm.On("GetSurveyConfig", mock.Anything, "A").Return(tc.surveyConfig, tc.surveyConfigErr)
			clientsMock.Config.SystemConfig = scm
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())

			_surveys := SurveyStore
			SurveyStore = map[string]SlackSurvey{
				"A": {
					Name:              "A",
					PromptDisplayText: "A",
					PromptDescription: "About A",
					Config: func(clients *shared.ClientFactory) SurveyConfigInterface {
						return clients.Config.SystemConfig
					},
				},
			}
			defer func() { SurveyStore = _surveys }()

			names, opts, descriptions := initSurveyOpts(ctx, clients, SurveyStore)
			assert.Equal(t, []string{"A"}, names)
			assert.Equal(t, []string{"A"}, opts)
			assert.Equal(t, tc.expectedDescriptions, descriptions)
		})
	}
}

func TestShowSurveyMessages(t *testing.T) {
	t.Run("surveys asked or not asked based on the stored config", func(t *testing.T) {
		surveys := map[string]SlackSurvey{
			// Should be asked once; already asked
			"A": {
				Name:      "A",
				URL:       url.URL{RawPath: "https://A.com"},
				Frequency: Once,
				Config: func(clients *shared.ClientFactory) SurveyConfigInterface {
					return clients.Config.SystemConfig
				},
				Ask: func(ctx context.Context, clients *shared.ClientFactory) (bool, error) {
					msg := fmt.Sprintf("%s Would you like to take a minute to tell us about A?", style.Emoji("love_letter"))
					return clients.IO.ConfirmPrompt(ctx, msg, iostreams.ConfirmPromptConfig{
						Default: false,
					})
				},
			},
			// Should be asked once; not yet asked
			"B": {
				Name:      "B",
				URL:       url.URL{RawPath: "https://B.com"},
				Frequency: Once,
				Config: func(clients *shared.ClientFactory) SurveyConfigInterface {
					return clients.Config.ProjectConfig
				},
				Ask: func(ctx context.Context, clients *shared.ClientFactory) (bool, error) {
					return clients.IO.ConfirmPrompt(ctx, "Would you like to take a minute to tell us about B?", iostreams.ConfirmPromptConfig{
						Default: false,
					})
				},
			},
			// Ask monthly; it's been over a month
			"C": {
				Name:      "C",
				URL:       url.URL{RawPath: "https://C.com"},
				Frequency: Monthly,
				Config: func(clients *shared.ClientFactory) SurveyConfigInterface {
					return clients.Config.SystemConfig
				},
				Ask: func(ctx context.Context, clients *shared.ClientFactory) (bool, error) {
					return clients.IO.ConfirmPrompt(ctx, "Would you like to take a minute to tell us about C?", iostreams.ConfirmPromptConfig{
						Default: false,
					})
				},
			},
			// Ask monthly; it's only been a day since last asked
			"D": {
				Name:      "D",
				URL:       url.URL{RawPath: "https://D.com"},
				Frequency: Monthly,
				Config: func(clients *shared.ClientFactory) SurveyConfigInterface {
					return clients.Config.SystemConfig
				},
				Ask: func(ctx context.Context, clients *shared.ClientFactory) (bool, error) {
					return clients.IO.ConfirmPrompt(ctx, "Would you like to take a minute to tell us about D?", iostreams.ConfirmPromptConfig{
						Default: false,
					})
				},
			},
		}

		// Prepare mocks
		ctx := slackcontext.MockContext(t.Context())
		clientsMock := shared.NewClientsMock()
		clientsMock.AddDefaultMocks()

		scm := &config.SystemConfigMock{}
		pcm := &config.ProjectConfigMock{}

		oneMonthAgo := time.Now().Unix() - (60 * 60 * 24 * 32)
		oneMonthAgoTimestamp := time.Unix(oneMonthAgo, 0).Format(time.RFC3339)

		// A
		scm.On("GetSurveyConfig", mock.Anything, "A").Return(config.SurveyConfig{AskedAt: oneMonthAgoTimestamp}, nil).Once()

		// B
		pcm.On("GetSurveyConfig", mock.Anything, "B").Return(config.SurveyConfig{}, slackerror.New(slackerror.ErrSurveyConfigNotFound)).Once()
		clientsMock.IO.On("ConfirmPrompt", mock.Anything, "Would you like to take a minute to tell us about B?", mock.Anything).Return(true, nil)
		scm.On("GetSystemID", mock.Anything).Return("systemID", nil).Once()
		pcm.On("GetProjectID", mock.Anything).Return("projectID", nil).Once()
		clientsMock.IO.On("ConfirmPrompt", mock.Anything, "Open in browser?", mock.Anything).Return(true, nil).Once()
		clientsMock.Browser.On("OpenURL", "https://B.com?project_id=projectID&system_id=systemID&utm_medium=cli&utm_source=cli").Return(nil).Once()
		pcm.On("SetSurveyConfig", mock.Anything, "B", mock.Anything).Return(nil).Once()

		// C
		scm.On("GetSurveyConfig", mock.Anything, "C").Return(config.SurveyConfig{AskedAt: oneMonthAgoTimestamp}, nil).Once()
		clientsMock.IO.On("ConfirmPrompt", mock.Anything, "Would you like to take a minute to tell us about C?", mock.Anything).Return(true, nil)
		scm.On("GetSystemID", mock.Anything).Return("systemID", nil).Once()
		pcm.On("GetProjectID", mock.Anything).Return("projectID", nil).Once()
		clientsMock.IO.On("ConfirmPrompt", mock.Anything, "Open in browser?", mock.Anything).Return(true, nil).Once()
		clientsMock.Browser.On("OpenURL", "https://C.com?project_id=projectID&system_id=systemID&utm_medium=cli&utm_source=cli").Return(nil).Once()
		scm.On("SetSurveyConfig", mock.Anything, "C", mock.Anything).Return(nil).Once()

		// D
		oneDayAgo := time.Now().Unix() - (60 * 60 * 24)
		oneDayAgoTimestamp := time.Unix(oneDayAgo, 0).Format(time.RFC3339)
		scm.On("GetSurveyConfig", mock.Anything, "D").Return(config.SurveyConfig{AskedAt: oneDayAgoTimestamp}, nil).Once()

		clientsMock.Config.SystemConfig = scm
		clientsMock.Config.ProjectConfig = pcm

		clients := shared.NewClientFactory(clientsMock.MockClientFactory())

		_surveys := SurveyStore
		SurveyStore = surveys
		defer func() { SurveyStore = _surveys }()

		// Execute test
		err := ShowSurveyMessages(ctx, clients)
		assert.NoError(t, err)
		clientsMock.Browser.AssertCalled(t, "OpenURL", "https://B.com?project_id=projectID&system_id=systemID&utm_medium=cli&utm_source=cli")
		clientsMock.Browser.AssertCalled(t, "OpenURL", "https://C.com?project_id=projectID&system_id=systemID&utm_medium=cli&utm_source=cli")
	})

	tests := map[string]struct {
		frequency        Frequency
		surveyConfig     config.SurveyConfig
		surveyConfigErr  error
		askResult        bool
		askErr           error
		setSurveyErr     error
		runErr           error
		expectedErr      error
		expectedDebug    string
		expectedAskCalls int
		expectedSetCalls int
	}{
		"skips a survey whose config cannot be read": {
			frequency:       Always,
			surveyConfigErr: errors.New("the config file is unreadable"),
			expectedDebug:   "Error getting survey config for %s: %s",
		},
		"skips a survey whose asked at timestamp cannot be parsed": {
			frequency:     Monthly,
			surveyConfig:  config.SurveyConfig{AskedAt: "not-a-timestamp"},
			expectedDebug: "Error checking survey config for %s: %s",
		},
		"returns the error when asking about the survey fails": {
			frequency:        Always,
			askErr:           slackerror.New(slackerror.ErrPrompt),
			expectedErr:      slackerror.New(slackerror.ErrPrompt),
			expectedAskCalls: 1,
		},
		"saves the asked at timestamp when the survey is declined": {
			frequency:        Always,
			askResult:        false,
			expectedAskCalls: 1,
			expectedSetCalls: 1,
		},
		"returns the error when saving the asked at timestamp fails": {
			frequency:        Always,
			askResult:        false,
			setSurveyErr:     slackerror.New(slackerror.ErrCLIConfigInvalid),
			expectedErr:      slackerror.New(slackerror.ErrCLIConfigInvalid),
			expectedAskCalls: 1,
			expectedSetCalls: 1,
		},
		"returns the error when the accepted survey fails to run": {
			frequency:        Always,
			askResult:        true,
			runErr:           slackerror.New(slackerror.ErrPrompt),
			expectedErr:      slackerror.New(slackerror.ErrPrompt),
			expectedAskCalls: 1,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.AddDefaultMocks()
			scm := &config.SystemConfigMock{}
			scm.On("GetSurveyConfig", mock.Anything, "E").Return(tc.surveyConfig, tc.surveyConfigErr)
			scm.On("SetSurveyConfig", mock.Anything, "E", mock.MatchedBy(func(c config.SurveyConfig) bool {
				_, err := time.Parse(time.RFC3339, c.AskedAt)
				return err == nil && c.CompletedAt == ""
			})).Return(tc.setSurveyErr)
			clientsMock.Config.SystemConfig = scm
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())
			askCalls := 0
			_surveys := SurveyStore
			SurveyStore = map[string]SlackSurvey{
				"E": {
					Name:      "E",
					Frequency: tc.frequency,
					Config: func(clients *shared.ClientFactory) SurveyConfigInterface {
						return clients.Config.SystemConfig
					},
					Ask: func(ctx context.Context, clients *shared.ClientFactory) (bool, error) {
						askCalls++
						return tc.askResult, tc.askErr
					},
					Run: func(ctx context.Context, clients *shared.ClientFactory) error {
						return tc.runErr
					},
				},
			}
			defer func() { SurveyStore = _surveys }()

			err := ShowSurveyMessages(ctx, clients)

			if tc.expectedErr != nil {
				assert.Equal(t, slackerror.ToSlackError(tc.expectedErr).Code, slackerror.ToSlackError(err).Code)
			} else {
				assert.NoError(t, err)
			}
			if tc.expectedDebug != "" {
				clientsMock.IO.AssertCalled(t, "PrintDebug", mock.Anything, tc.expectedDebug, mock.Anything)
			}
			assert.Equal(t, tc.expectedAskCalls, askCalls)
			scm.AssertNumberOfCalls(t, "SetSurveyConfig", tc.expectedSetCalls)
		})
	}
}

func Test_Feedback_FeedbackCommand(t *testing.T) {
	testutil.TableTestCommand(t, testutil.CommandTests{
		"supports --name slack-cli": {
			CmdArgs: []string{"--name", "slack-cli"},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupFeedbackCommandMocks(t, ctx, cm, cf)
			},
			ExpectedOutputs: []string{
				"Ask questions, submit issues, or suggest features for the Slack CLI",
				"https://github.com/slackapi/slack-cli/issues",
			},
		},
		"supports --name slack-platform": {
			CmdArgs: []string{"--name", "slack-platform"},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupFeedbackCommandMocks(t, ctx, cm, cf)
			},
			ExpectedOutputs: []string{
				"https://slack.com/help/requests/new",
				"https://docs.slack.dev/developer-support",
				"Deprecation of --name",
			},
		},
		"prints every feedback option with --force": {
			CmdArgs: []string{"--force"},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupFeedbackCommandMocks(t, ctx, cm, cf)
			},
			ExpectedOutputs: []string{
				`feedback --message "<text>" --type comment`,
				"https://github.com/slackapi/slack-cli/issues",
				"https://docs.slack.dev/developer-support?",
			},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.IO.AssertNotCalled(t, "ConfirmPrompt", mock.Anything, mock.Anything, mock.Anything)
				cm.IO.AssertNotCalled(t, "SelectPrompt", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
				cm.IO.AssertNotCalled(t, "InputPrompt", mock.Anything, mock.Anything, mock.Anything)
				cm.Browser.AssertNotCalled(t, "OpenURL", mock.Anything)
				cm.API.AssertNotCalled(t, "SendFeedback", mock.Anything, mock.Anything, mock.Anything)
				cm.Config.SystemConfig.(*config.SystemConfigMock).AssertNotCalled(t, "SetSurveyConfig", mock.Anything, mock.Anything, mock.Anything)
			},
		},
		"prints a feedback option without prompts with --name and --force": {
			CmdArgs: []string{"--name", "slack-cli", "--force"},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupFeedbackCommandMocks(t, ctx, cm, cf)
			},
			ExpectedOutputs: []string{"https://github.com/slackapi/slack-cli/issues"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.IO.AssertNotCalled(t, "ConfirmPrompt", mock.Anything, mock.Anything, mock.Anything)
			},
		},
		"supports the deprecated --no-prompt flag": {
			CmdArgs: []string{"--no-prompt"},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupFeedbackCommandMocks(t, ctx, cm, cf)
			},
			ExpectedOutputs: []string{
				"Deprecation of --no-prompt",
				"--force",
				"https://github.com/slackapi/slack-cli/issues",
				"https://docs.slack.dev/developer-support?",
			},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.IO.AssertNotCalled(t, "ConfirmPrompt", mock.Anything, mock.Anything, mock.Anything)
				cm.Config.SystemConfig.(*config.SystemConfigMock).AssertNotCalled(t, "SetSurveyConfig", mock.Anything, mock.Anything, mock.Anything)
			},
		},
		"sends general feedback from prompts": {
			CmdArgs: []string{},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				cm.Auth.On("Auths", mock.Anything).Return([]types.SlackAuth{{TeamID: "T001", Token: "xoxp-001"}}, nil)
				cm.Prompts.On("PromptTeamSlackAuth", mock.Anything, mock.Anything, "Select a team to send feedback from", (*types.PromptTeamSlackAuthConfig)(nil)).
					Return(&types.SlackAuth{TeamID: "T001", Token: "xoxp-001"}, nil)
				setupFeedbackCommandMocks(t, ctx, cm, cf)
				cm.IO.On("SelectPrompt", mock.Anything, "Feedback options", []string{SurveyStore[GeneralFeedback].PromptDisplayText, SurveyStore[SlackCLIFeedback].PromptDisplayText, SurveyStore[SlackPlatformFeedback].PromptDisplayText}, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 0}, nil)
				cm.IO.On("SelectPrompt", mock.Anything, "Type of feedback", feedbackPromptTypes, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 1}, nil)
				cm.IO.On("InputPrompt", mock.Anything, "Share your feedback", mock.Anything).Return("  Add a dark mode  ", nil)
				cm.API.On("SendFeedback", mock.Anything, "xoxp-001", api.FeedbackRequest{Message: "Add a dark mode", Type: "idea"}).Return(nil)
			},
			ExpectedOutputs: []string{"Feedback Sent"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertCalled(t, "SendFeedback", mock.Anything, "xoxp-001", api.FeedbackRequest{Message: "Add a dark mode", Type: "idea"})
				cm.IO.AssertNotCalled(t, "ConfirmPrompt", mock.Anything, mock.Anything, mock.Anything)
				cm.Browser.AssertNotCalled(t, "OpenURL", mock.Anything)
			},
		},
		"errors for general feedback without a login": {
			CmdArgs: []string{"--name", "general"},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				cm.Auth.On("Auths", mock.Anything).Return([]types.SlackAuth{}, nil)
				setupFeedbackCommandMocks(t, ctx, cm, cf)
			},
			ExpectedErrorStrings: []string{slackerror.ErrNotAuthed},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.IO.AssertNotCalled(t, "InputPrompt", mock.Anything, mock.Anything, mock.Anything)
				cm.API.AssertNotCalled(t, "SendFeedback", mock.Anything, mock.Anything, mock.Anything)
			},
		},
		"sends a message with the only login": {
			CmdArgs: []string{"--message", "  Deploys are fast!  "},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				cm.Auth.On("Auths", mock.Anything).Return([]types.SlackAuth{{TeamID: "T001", Token: "xoxp-001"}}, nil)
				cm.Prompts.On("PromptTeamSlackAuth", mock.Anything, mock.Anything, "Select a team to send feedback from", (*types.PromptTeamSlackAuthConfig)(nil)).
					Return(&types.SlackAuth{TeamID: "T001", Token: "xoxp-001"}, nil)
				cm.API.On("SendFeedback", mock.Anything, "xoxp-001", api.FeedbackRequest{Message: "Deploys are fast!", Type: "comment", Fields: map[string]string{}}).Return(nil)
			},
			ExpectedOutputs: []string{"Feedback Sent", leadMessage},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertCalled(t, "SendFeedback", mock.Anything, "xoxp-001", api.FeedbackRequest{Message: "Deploys are fast!", Type: "comment", Fields: map[string]string{}})
				cm.Browser.AssertNotCalled(t, "OpenURL", mock.Anything)
			},
		},
		"sends a message with fields using the token flag": {
			CmdArgs: []string{"--message", "Run is slow", "--type", "Issue", "--field", "command=run", "--field", "notes=a=b", "--field", "empty=", "--token", "xoxp-flag"},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				cm.Auth.On("AuthWithToken", mock.Anything, "xoxp-flag").Return(types.SlackAuth{Token: "xoxp-flag"}, nil)
				cm.API.On("SendFeedback", mock.Anything, "xoxp-flag", api.FeedbackRequest{
					Message: "Run is slow",
					Type:    "issue",
					Fields: map[string]string{
						"command": "run",
						"notes":   "a=b",
						"empty":   "",
					},
				}).Return(nil)
			},
			ExpectedOutputs: []string{"Feedback Sent"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.Auth.AssertNotCalled(t, "Auths", mock.Anything)
				cm.API.AssertNumberOfCalls(t, "SendFeedback", 1)
			},
		},
		"errors when sending a message without a login": {
			CmdArgs: []string{"--message", "Hello"},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				cm.Auth.On("Auths", mock.Anything).Return([]types.SlackAuth{}, nil)
			},
			ExpectedErrorStrings: []string{slackerror.ErrNotAuthed},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertNotCalled(t, "SendFeedback", mock.Anything, mock.Anything, mock.Anything)
			},
		},
		"errors when the message is empty": {
			CmdArgs:              []string{"--message", "   "},
			ExpectedErrorStrings: []string{slackerror.ErrMissingFlag},
		},
		"errors when the message is too long": {
			CmdArgs:              []string{"--message", strings.Repeat("a", feedbackMessageLenMax+1)},
			ExpectedErrorStrings: []string{slackerror.ErrInvalidFlag},
		},
		"errors when a field is not a key and value": {
			CmdArgs:              []string{"--message", "Hello", "--field", "command"},
			ExpectedErrorStrings: []string{slackerror.ErrInvalidFlag},
		},
		"errors when a field name is invalid": {
			CmdArgs:              []string{"--message", "Hello", "--field", "Bad-Name=value"},
			ExpectedErrorStrings: []string{slackerror.ErrInvalidFieldName},
		},
		"errors when a field value is too long": {
			CmdArgs:              []string{"--message", "Hello", "--field", "notes=" + strings.Repeat("a", feedbackFieldValueLenMax+1)},
			ExpectedErrorStrings: []string{slackerror.ErrInvalidFlag},
		},
		"errors when a field is repeated": {
			CmdArgs:              []string{"--message", "Hello", "--field", "a=1", "--field", "a=2"},
			ExpectedErrorStrings: []string{slackerror.ErrInvalidFlag},
		},
		"errors when there are too many fields": {
			CmdArgs: func() []string {
				args := []string{"--message", "Hello"}
				for i := 0; i <= feedbackFieldsMax; i++ {
					args = append(args, "--field", fmt.Sprintf("field_%d=value", i))
				}
				return args
			}(),
			ExpectedErrorStrings: []string{slackerror.ErrTooManyFields},
		},
		"errors when the type is invalid": {
			CmdArgs:              []string{"--message", "Hello", "--type", "question"},
			ExpectedErrorStrings: []string{slackerror.ErrInvalidFlag, "issue, idea, praise, comment"},
		},
		"errors when the type field is set with a field flag": {
			CmdArgs:              []string{"--message", "Hello", "--field", "type=idea"},
			ExpectedErrorStrings: []string{slackerror.ErrInvalidFieldName, "reserved"},
		},
		"errors when the type is used without a message": {
			CmdArgs:              []string{"--type", "idea"},
			ExpectedErrorStrings: []string{slackerror.ErrMissingFlag},
		},
		"errors when fields are used without a message": {
			CmdArgs:              []string{"--field", "command=run"},
			ExpectedErrorStrings: []string{slackerror.ErrMissingFlag},
		},
		"errors when the message and name flags are used together": {
			CmdArgs:              []string{"--message", "Hello", "--name", "slack-cli"},
			ExpectedErrorStrings: []string{slackerror.ErrMismatchedFlags},
		},
		"returns api errors from sending the message": {
			CmdArgs: []string{"--message", "Hello"},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				cm.Auth.On("Auths", mock.Anything).Return([]types.SlackAuth{{TeamID: "T001", Token: "xoxp-001"}}, nil)
				cm.Prompts.On("PromptTeamSlackAuth", mock.Anything, mock.Anything, "Select a team to send feedback from", (*types.PromptTeamSlackAuthConfig)(nil)).
					Return(&types.SlackAuth{TeamID: "T001", Token: "xoxp-001"}, nil)
				cm.API.On("SendFeedback", mock.Anything, mock.Anything, mock.Anything).
					Return(slackerror.NewAPIError(slackerror.ErrFeedbackNotSent, "", nil, "developer.feedback"))
			},
			ExpectedErrorStrings: []string{slackerror.ErrFeedbackNotSent},
		},
		"explains the daily limit of messages": {
			CmdArgs: []string{"--message", "Hello"},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				cm.Auth.On("Auths", mock.Anything).Return([]types.SlackAuth{{TeamID: "T001", Token: "xoxp-001"}}, nil)
				cm.Prompts.On("PromptTeamSlackAuth", mock.Anything, mock.Anything, "Select a team to send feedback from", (*types.PromptTeamSlackAuthConfig)(nil)).
					Return(&types.SlackAuth{TeamID: "T001", Token: "xoxp-001"}, nil)
				cm.API.On("SendFeedback", mock.Anything, mock.Anything, mock.Anything).
					Return(slackerror.NewAPIError(slackerror.ErrRatelimited, "", nil, "developer.feedback"))
			},
			ExpectedErrorStrings: []string{slackerror.ErrRatelimited, "daily limit"},
		},
	}, func(cf *shared.ClientFactory) *cobra.Command {
		cmd := NewFeedbackCommand(cf)
		return cmd
	})
}

// setupFeedbackCommandMocks prepares common mocks for these tests
func setupFeedbackCommandMocks(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
	cm.AddDefaultMocks()

	scm := &config.SystemConfigMock{}
	scm.On("GetSurveyConfig", mock.Anything, mock.Anything).Return(config.SurveyConfig{}, nil)
	scm.On("GetSystemID", mock.Anything).Return("systemID", nil)
	scm.On("SetSurveyConfig", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	cm.Config.SystemConfig = scm

	pcm := &config.ProjectConfigMock{}
	pcm.On("GetSurveyConfig", mock.Anything, mock.Anything).Return(config.SurveyConfig{}, nil)
	pcm.On("GetProjectID", mock.Anything).Return("projectID", nil)
	cm.Config.ProjectConfig = pcm

	cm.IO.On("ConfirmPrompt", mock.Anything, "Open in browser?", mock.Anything).Return(false, nil)
}
