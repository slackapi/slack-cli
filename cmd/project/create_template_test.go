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

package project

import (
	"testing"

	"github.com/slackapi/slack-cli/internal/config"
	"github.com/slackapi/slack-cli/internal/iostreams"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/slackapi/slack-cli/test/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func Test_promptTemplateSelection(t *testing.T) {
	tests := map[string]struct {
		categoryShortcut string
		setup            func(cm *shared.ClientsMock, scm *config.SystemConfigMock)
		expectedError    string
	}{
		"returns an error for an unknown category shortcut": {
			categoryShortcut: "unknown",
			expectedError:    slackerror.ErrInvalidArgs,
		},
		"returns the error from the category prompt": {
			setup: func(cm *shared.ClientsMock, scm *config.SystemConfigMock) {
				cm.IO.On("SelectPrompt", mock.Anything, "Select a category:", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{}, slackerror.New(slackerror.ErrPrompt))
			},
			expectedError: slackerror.ErrPrompt,
		},
		"returns an error when the template flag is not a template path": {
			setup: func(cm *shared.ClientsMock, scm *config.SystemConfigMock) {
				cm.IO.On("SelectPrompt", mock.Anything, "Select a category:", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{Flag: true, Option: "not-a-template"}, nil)
			},
			expectedError: slackerror.ErrTemplatePathNotFound,
		},
		"returns the error from confirming an untrusted template flag": {
			setup: func(cm *shared.ClientsMock, scm *config.SystemConfigMock) {
				cm.IO.On("SelectPrompt", mock.Anything, "Select a category:", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{Flag: true, Option: "untrusted-source/app"}, nil)
				scm.On("GetTrustUnknownSources", mock.Anything).Return(false, nil)
				cm.IO.On("SelectPrompt", mock.Anything, "Proceed?", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{}, slackerror.New(slackerror.ErrPrompt))
			},
			expectedError: slackerror.ErrPrompt,
		},
		"returns an untrusted source error when an untrusted template flag is declined": {
			setup: func(cm *shared.ClientsMock, scm *config.SystemConfigMock) {
				cm.IO.On("SelectPrompt", mock.Anything, "Select a category:", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{Flag: true, Option: "untrusted-source/app"}, nil)
				scm.On("GetTrustUnknownSources", mock.Anything).Return(false, nil)
				cm.IO.On("SelectPrompt", mock.Anything, "Proceed?", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{Index: 2, Option: "No"}, nil)
			},
			expectedError: slackerror.ErrUntrustedSource,
		},
		"returns the error from the template prompt": {
			categoryShortcut: "agent",
			setup: func(cm *shared.ClientsMock, scm *config.SystemConfigMock) {
				cm.IO.On("SelectPrompt", mock.Anything, "Select a template:", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{}, slackerror.New(slackerror.ErrPrompt))
			},
			expectedError: slackerror.ErrPrompt,
		},
		"returns a prompt error when the template prompt is answered by flag": {
			categoryShortcut: "agent",
			setup: func(cm *shared.ClientsMock, scm *config.SystemConfigMock) {
				cm.IO.On("SelectPrompt", mock.Anything, "Select a template:", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{Flag: true}, nil)
			},
			expectedError: slackerror.ErrPrompt,
		},
		"returns the error from the framework prompt": {
			categoryShortcut: "agent",
			setup: func(cm *shared.ClientsMock, scm *config.SystemConfigMock) {
				cm.IO.On("SelectPrompt", mock.Anything, "Select a template:", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 0}, nil)
				cm.IO.On("SelectPrompt", mock.Anything, "Select a Bolt framework:", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{}, slackerror.New(slackerror.ErrPrompt))
			},
			expectedError: slackerror.ErrPrompt,
		},
		"returns a prompt error when the framework prompt is answered by flag": {
			categoryShortcut: "agent",
			setup: func(cm *shared.ClientsMock, scm *config.SystemConfigMock) {
				cm.IO.On("SelectPrompt", mock.Anything, "Select a template:", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 0}, nil)
				cm.IO.On("SelectPrompt", mock.Anything, "Select a Bolt framework:", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{Flag: true}, nil)
			},
			expectedError: slackerror.ErrPrompt,
		},
		"returns the error from the agent framework prompt": {
			categoryShortcut: "agent",
			setup: func(cm *shared.ClientsMock, scm *config.SystemConfigMock) {
				cm.IO.On("SelectPrompt", mock.Anything, "Select a template:", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 0}, nil)
				cm.IO.On("SelectPrompt", mock.Anything, "Select a Bolt framework:", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 0}, nil)
				cm.IO.On("SelectPrompt", mock.Anything, "Select an agent framework:", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{}, slackerror.New(slackerror.ErrPrompt))
			},
			expectedError: slackerror.ErrPrompt,
		},
		"returns a prompt error when the agent framework prompt is answered by flag": {
			categoryShortcut: "agent",
			setup: func(cm *shared.ClientsMock, scm *config.SystemConfigMock) {
				cm.IO.On("SelectPrompt", mock.Anything, "Select a template:", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 0}, nil)
				cm.IO.On("SelectPrompt", mock.Anything, "Select a Bolt framework:", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 0}, nil)
				cm.IO.On("SelectPrompt", mock.Anything, "Select an agent framework:", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{Flag: true}, nil)
			},
			expectedError: slackerror.ErrPrompt,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			cm := shared.NewClientsMock()
			cm.AddDefaultMocks()
			scm := &config.SystemConfigMock{}
			if tc.setup != nil {
				tc.setup(cm, scm)
			}
			cm.Config.SystemConfig = scm
			clients := shared.NewClientFactory(cm.MockClientFactory())
			cmd := NewCreateCommand(clients)
			testutil.MockCmdIO(clients.IO, cmd)

			_, err := promptTemplateSelection(cmd, clients, tc.categoryShortcut)
			assert.Equal(t, tc.expectedError, slackerror.ToSlackError(err).Code)
		})
	}
}
