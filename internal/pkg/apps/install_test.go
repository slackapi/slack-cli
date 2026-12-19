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

package apps

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"

	"github.com/slackapi/slack-cli/internal/api"
	"github.com/slackapi/slack-cli/internal/app"
	"github.com/slackapi/slack-cli/internal/cache"
	"github.com/slackapi/slack-cli/internal/config"
	manifestpkg "github.com/slackapi/slack-cli/internal/manifest"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestInstall(t *testing.T) {
	mockEnterpriseID := "E001"
	mockTeamID := "T001"
	mockTeamDomain := "sandbox"
	mockToken := "xoxe.xoxp-example"
	mockTrue := true
	mockUserID := "U001"

	tests := map[string]struct {
		mockApp                 types.App
		mockAPICreate           api.CreateAppResult
		mockAPICreateError      error
		mockAPIInstall          api.DeveloperAppInstallResult
		mockAPIInstallState     types.InstallState
		mockAPIInstallError     error
		mockAPIUpdate           api.UpdateAppResult
		mockAPIUpdateError      error
		mockAuth                types.SlackAuth
		mockAuthSession         api.AuthSession
		mockAuthSessionError    error
		mockIsTTY               bool
		mockManifestAppLocal    types.SlackYaml
		mockManifestLocalErr    error
		mockManifestAppRemote   types.SlackYaml
		mockManifestRemoteErr   error
		mockManifestHashInitial cache.Hash
		mockHashInitialErr      error
		mockHashCachedErr       error
		mockHashSetErr          error
		mockManifestHashUpdated cache.Hash
		mockHashUpdatedErr      error
		mockManifestSource      config.ManifestSource
		mockManifestSourceErr   error
		mockManifestSourceFlag  string
		mockManifestSyncError   error
		mockOrgGrantWorkspaceID string
		expectedApp             types.App
		expectedCreate          bool
		expectedError           error
		expectedInstallState    types.InstallState
		expectedManifest        types.AppManifest
		expectedUpdate          bool
	}{
		"create a hosted app manifest with expected rosi values": {
			mockApp: types.App{},
			mockAPICreate: api.CreateAppResult{
				AppID: "A001",
			},
			mockAPIUpdateError: slackerror.New(slackerror.ErrAppAdd),
			mockAuth: types.SlackAuth{
				EnterpriseID: mockEnterpriseID,
				TeamID:       mockTeamID,
				TeamDomain:   mockTeamDomain,
				Token:        mockToken,
				UserID:       mockUserID,
			},
			mockAuthSession: api.AuthSession{
				EnterpriseID: &mockEnterpriseID,
				TeamID:       &mockTeamID,
				TeamName:     &mockTeamDomain,
				UserID:       &mockUserID,
			},
			mockManifestSource: config.ManifestSourceLocal,
			mockManifestAppLocal: types.SlackYaml{
				AppManifest: types.AppManifest{
					Metadata: &types.ManifestMetadata{
						MajorVersion: 2,
					},
					Settings: &types.AppSettings{
						FunctionRuntime: types.SlackHosted,
					},
				},
			},
			expectedApp: types.App{
				AppID:        "A001",
				EnterpriseID: mockEnterpriseID,
				TeamID:       mockTeamID,
				TeamDomain:   mockTeamDomain,
			},
			expectedManifest: types.AppManifest{
				Metadata: &types.ManifestMetadata{
					MajorVersion: 2,
				},
				Settings: &types.AppSettings{
					FunctionRuntime: types.SlackHosted,
					EventSubscriptions: &types.ManifestEventSubscriptions{
						RequestURL: "https://slack.com",
					},
					Interactivity: &types.ManifestInteractivity{
						IsEnabled:             true,
						RequestURL:            "https://slack.com",
						MessageMenuOptionsURL: "https://slack.com",
					},
				},
			},
			expectedCreate: true,
		},
		"updates a hosted app manifest with expected rosi values": {
			mockApp: types.App{
				AppID:      "A001",
				TeamID:     mockTeamID,
				TeamDomain: mockTeamDomain,
			},
			mockAPICreateError: slackerror.New(slackerror.ErrAppCreate),
			mockAPIUpdate: api.UpdateAppResult{
				AppID: "A001",
			},
			mockAuth: types.SlackAuth{
				EnterpriseID: mockEnterpriseID,
				TeamID:       mockTeamID,
				TeamDomain:   mockTeamDomain,
				Token:        mockToken,
				UserID:       mockUserID,
			},
			mockAuthSession: api.AuthSession{
				EnterpriseID: &mockEnterpriseID,
				TeamID:       &mockTeamID,
				TeamName:     &mockTeamDomain,
				UserID:       &mockUserID,
			},
			mockManifestSource: config.ManifestSourceLocal,
			mockManifestAppLocal: types.SlackYaml{
				AppManifest: types.AppManifest{
					Metadata: &types.ManifestMetadata{
						MajorVersion: 2,
					},
					Settings: &types.AppSettings{
						FunctionRuntime: types.SlackHosted,
					},
				},
			},
			expectedApp: types.App{
				AppID:        "A001",
				EnterpriseID: mockEnterpriseID,
				TeamID:       mockTeamID,
				TeamDomain:   mockTeamDomain,
			},
			expectedManifest: types.AppManifest{
				Metadata: &types.ManifestMetadata{
					MajorVersion: 2,
				},
				Settings: &types.AppSettings{
					FunctionRuntime: types.SlackHosted,
					EventSubscriptions: &types.ManifestEventSubscriptions{
						RequestURL: "https://slack.com",
					},
					Interactivity: &types.ManifestInteractivity{
						IsEnabled:             true,
						RequestURL:            "https://slack.com",
						MessageMenuOptionsURL: "https://slack.com",
					},
				},
			},
			expectedUpdate: true,
		},
		"manifest sync resolves differences for a remote function runtime app": {
			mockApp: types.App{
				AppID:  "A002",
				TeamID: mockTeamID,
			},
			mockAPICreateError: slackerror.New(slackerror.ErrAppCreate),
			mockAPIInstall: api.DeveloperAppInstallResult{
				AppID: "A002",
			},
			mockAPIInstallState: types.InstallSuccess,
			mockAPIUpdate: api.UpdateAppResult{
				AppID: "A002",
			},
			mockAuth: types.SlackAuth{
				TeamID:     mockTeamID,
				TeamDomain: mockTeamDomain,
				Token:      mockToken,
				UserID:     mockUserID,
			},
			mockAuthSession: api.AuthSession{
				TeamID:   &mockTeamID,
				TeamName: &mockTeamDomain,
				UserID:   &mockUserID,
			},
			mockManifestSource: config.ManifestSourceLocal,
			mockManifestAppLocal: types.SlackYaml{
				AppManifest: types.AppManifest{
					Metadata: &types.ManifestMetadata{
						MajorVersion: 1,
					},
					DisplayInformation: types.DisplayInformation{
						Name: "example-2",
					},
					Settings: &types.AppSettings{
						FunctionRuntime: types.Remote,
						EventSubscriptions: &types.ManifestEventSubscriptions{
							RequestURL: "https://example.com",
						},
					},
				},
			},
			mockManifestHashInitial: cache.Hash("123"),
			mockManifestHashUpdated: cache.Hash("789"),
			expectedApp: types.App{
				AppID:  "A002",
				TeamID: mockTeamID,
			},
			expectedInstallState: types.InstallSuccess,
		},
		"manifest sync resolves differences for an app without function runtime": {
			mockApp: types.App{
				AppID:  "A003",
				TeamID: mockTeamID,
			},
			mockAPIInstall: api.DeveloperAppInstallResult{
				AppID: "A003",
			},
			mockAPIInstallState: types.InstallSuccess,
			mockAPIUpdate: api.UpdateAppResult{
				AppID: "A003",
			},
			mockAuth: types.SlackAuth{
				TeamID:     mockTeamID,
				TeamDomain: mockTeamDomain,
				Token:      mockToken,
				UserID:     mockUserID,
			},
			mockAuthSession: api.AuthSession{
				TeamID:   &mockTeamID,
				TeamName: &mockTeamDomain,
				UserID:   &mockUserID,
			},
			mockManifestSource: config.ManifestSourceLocal,
			mockManifestAppLocal: types.SlackYaml{
				AppManifest: types.AppManifest{
					DisplayInformation: types.DisplayInformation{
						Name: "example-3",
					},
					Settings: &types.AppSettings{
						SocketModeEnabled: &mockTrue,
					},
				},
			},
			mockManifestHashInitial: cache.Hash("123"),
			mockManifestHashUpdated: cache.Hash("789"),
			expectedApp: types.App{
				AppID:  "A003",
				TeamID: mockTeamID,
			},
			expectedInstallState: types.InstallSuccess,
		},
		"create and install an app with a remote manifest": {
			mockApp: types.App{},
			mockAPICreate: api.CreateAppResult{
				AppID: "A001",
			},
			mockAPIUpdateError: slackerror.New(slackerror.ErrAppAdd),
			mockAuth: types.SlackAuth{
				EnterpriseID: mockEnterpriseID,
				TeamID:       mockTeamID,
				TeamDomain:   mockTeamDomain,
				Token:        mockToken,
				UserID:       mockUserID,
			},
			mockAuthSession: api.AuthSession{
				EnterpriseID: &mockEnterpriseID,
				TeamID:       &mockTeamID,
				TeamName:     &mockTeamDomain,
				UserID:       &mockUserID,
			},
			mockManifestSource: config.ManifestSourceRemote,
			mockManifestAppLocal: types.SlackYaml{
				AppManifest: types.AppManifest{
					Metadata: &types.ManifestMetadata{
						MajorVersion: 2,
					},
					Settings: &types.AppSettings{
						EventSubscriptions: &types.ManifestEventSubscriptions{
							BotEvents:  []string{"chat:write"},
							UserEvents: []string{"channels:read"},
						},
					},
				},
			},
			expectedApp: types.App{
				AppID:        "A001",
				EnterpriseID: mockEnterpriseID,
				TeamID:       mockTeamID,
				TeamDomain:   mockTeamDomain,
			},
			expectedManifest: types.AppManifest{
				Metadata: &types.ManifestMetadata{
					MajorVersion: 2,
				},
				Settings: &types.AppSettings{
					EventSubscriptions: &types.ManifestEventSubscriptions{
						BotEvents:  []string{"chat:write"},
						UserEvents: []string{"channels:read"},
					},
				},
			},
			expectedCreate: true,
			expectedUpdate: false,
		},
		"avoids updating an app with a remote manifest": {
			mockApp: types.App{
				AppID:  "A004",
				TeamID: mockTeamID,
			},
			mockAuth: types.SlackAuth{
				TeamID:     mockTeamID,
				TeamDomain: mockTeamDomain,
				Token:      mockToken,
				UserID:     mockUserID,
			},
			mockAuthSession: api.AuthSession{
				TeamID:   &mockTeamID,
				TeamName: &mockTeamDomain,
				UserID:   &mockUserID,
			},
			mockAPICreateError: slackerror.New(slackerror.ErrAppCreate),
			mockAPIUpdateError: slackerror.New(slackerror.ErrAppAdd),
			mockManifestSource: config.ManifestSourceRemote,
			expectedApp: types.App{
				AppID:  "A004",
				TeamID: mockTeamID,
			},
			expectedCreate:       false,
			expectedInstallState: "",
			expectedUpdate:       false,
		},
		"updates an app with the local manifest when the manifest source flag is local": {
			mockApp: types.App{
				AppID:  "A006",
				TeamID: mockTeamID,
			},
			mockAPICreateError: slackerror.New(slackerror.ErrAppCreate),
			mockAPIInstall: api.DeveloperAppInstallResult{
				AppID: "A006",
			},
			mockAPIInstallState: types.InstallSuccess,
			mockAPIUpdate: api.UpdateAppResult{
				AppID: "A006",
			},
			mockAuth: types.SlackAuth{
				TeamID:     mockTeamID,
				TeamDomain: mockTeamDomain,
				Token:      mockToken,
				UserID:     mockUserID,
			},
			mockAuthSession: api.AuthSession{
				TeamID:   &mockTeamID,
				TeamName: &mockTeamDomain,
				UserID:   &mockUserID,
			},
			mockManifestAppLocal: types.SlackYaml{
				AppManifest: types.AppManifest{
					DisplayInformation: types.DisplayInformation{
						Name: "example-local",
					},
				},
			},
			mockManifestAppRemote: types.SlackYaml{
				AppManifest: types.AppManifest{
					DisplayInformation: types.DisplayInformation{
						Name: "example-remote",
					},
				},
			},
			mockManifestSource:     config.ManifestSourceRemote,
			mockManifestSourceFlag: string(config.ManifestSourceLocal),
			expectedApp: types.App{
				AppID:  "A006",
				TeamID: mockTeamID,
			},
			expectedInstallState: types.InstallSuccess,
			expectedManifest: types.AppManifest{
				DisplayInformation: types.DisplayInformation{
					Name: "example-local",
				},
			},
			expectedUpdate: true,
		},
		"errors if the remote manifest has an unexpected cache": {
			mockApp: types.App{
				AppID:  "A005",
				TeamID: mockTeamID,
			},
			mockAuth: types.SlackAuth{
				TeamID:     mockTeamID,
				TeamDomain: mockTeamDomain,
				Token:      mockToken,
				UserID:     mockUserID,
			},
			mockAuthSession: api.AuthSession{
				TeamID:   &mockTeamID,
				TeamName: &mockTeamDomain,
				UserID:   &mockUserID,
			},
			mockAPICreateError:      slackerror.New(slackerror.ErrAppCreate),
			mockAPIUpdateError:      slackerror.New(slackerror.ErrAppAdd),
			mockAPIInstallError:     slackerror.New(slackerror.ErrAppInstall),
			mockManifestHashInitial: "pt1",
			mockManifestHashUpdated: "pt2",
			mockManifestSource:      config.ManifestSourceLocal,
			mockManifestSyncError:   slackerror.New(slackerror.ErrAppManifestUpdate),
			expectedCreate:          false,
			expectedError:           slackerror.New(slackerror.ErrAppManifestUpdate),
			expectedInstallState:    "",
			expectedUpdate:          false,
		},
		"errors if manifest sync fails": {
			mockApp: types.App{
				AppID:        "A005",
				TeamID:       mockTeamID,
				EnterpriseID: mockEnterpriseID,
			},
			mockAPICreateError: slackerror.New(slackerror.ErrAppCreate),
			mockAPIInstall: api.DeveloperAppInstallResult{
				AppID: "A005",
			},
			mockAPIInstallState: types.InstallSuccess,
			mockAPIUpdate: api.UpdateAppResult{
				AppID: "A005",
			},
			mockAuth: types.SlackAuth{
				EnterpriseID: mockEnterpriseID,
				TeamID:       mockTeamID,
				TeamDomain:   mockTeamDomain,
				Token:        mockToken,
				UserID:       mockUserID,
			},
			mockAuthSession: api.AuthSession{
				EnterpriseID: &mockEnterpriseID,
				TeamID:       &mockTeamID,
				TeamName:     &mockTeamDomain,
				UserID:       &mockUserID,
			},
			mockManifestAppLocal: types.SlackYaml{
				AppManifest: types.AppManifest{
					Metadata: &types.ManifestMetadata{
						MajorVersion: 1,
					},
					DisplayInformation: types.DisplayInformation{
						Name: "example-5",
					},
				},
			},
			mockManifestHashInitial: cache.Hash(""),
			mockManifestHashUpdated: cache.Hash("abc"),
			mockManifestSyncError:   slackerror.New(slackerror.ErrAppManifestUpdate),
			expectedError:           slackerror.New(slackerror.ErrAppManifestUpdate),
			expectedUpdate:          false,
		},
		"continues if the remote manifest cache matches the saved": {
			mockApp: types.App{
				AppID:  "A006",
				TeamID: mockTeamID,
			},
			mockAPICreateError: slackerror.New(slackerror.ErrAppCreate),
			mockAPIInstall: api.DeveloperAppInstallResult{
				AppID: "A006",
			},
			mockAPIInstallState: types.InstallSuccess,
			mockAPIUpdate: api.UpdateAppResult{
				AppID: "A006",
			},
			mockAuth: types.SlackAuth{
				TeamID:     mockTeamID,
				TeamDomain: mockTeamDomain,
				Token:      mockToken,
				UserID:     mockUserID,
			},
			mockAuthSession: api.AuthSession{
				TeamID:   &mockTeamID,
				TeamName: &mockTeamDomain,
				UserID:   &mockUserID,
			},
			mockManifestAppRemote: types.SlackYaml{
				AppManifest: types.AppManifest{
					Metadata: &types.ManifestMetadata{
						MajorVersion: 1,
					},
					DisplayInformation: types.DisplayInformation{
						Name: "example-6",
					},
				},
			},
			mockManifestHashInitial: cache.Hash("abc"),
			mockManifestHashUpdated: cache.Hash("abc"),
			expectedApp: types.App{
				AppID:  "A006",
				TeamID: mockTeamID,
			},
			expectedInstallState: types.InstallSuccess,
			expectedManifest: types.AppManifest{
				Metadata: &types.ManifestMetadata{
					MajorVersion: 1,
				},
				DisplayInformation: types.DisplayInformation{
					Name: "example-6",
				},
			},
			expectedUpdate: true,
		},
		"errors if creating the app fails": {
			mockApp:            types.App{},
			mockAPICreateError: slackerror.New(slackerror.ErrAppCreate),
			mockAuth: types.SlackAuth{
				TeamID:     mockTeamID,
				TeamDomain: mockTeamDomain,
				Token:      mockToken,
				UserID:     mockUserID,
			},
			mockAuthSession: api.AuthSession{
				TeamID:   &mockTeamID,
				TeamName: &mockTeamDomain,
				UserID:   &mockUserID,
			},
			mockManifestSource: config.ManifestSourceLocal,
			mockManifestAppLocal: types.SlackYaml{
				AppManifest: types.AppManifest{
					DisplayInformation: types.DisplayInformation{
						Name: "example-create",
					},
				},
			},
			expectedApp:   types.App{},
			expectedError: slackerror.New(slackerror.ErrAppInstall),
			expectedManifest: types.AppManifest{
				DisplayInformation: types.DisplayInformation{
					Name: "example-create",
				},
			},
			expectedCreate: true,
		},
		"errors if updating the app fails": {
			mockApp: types.App{
				AppID:  "A007",
				TeamID: mockTeamID,
			},
			mockAPIUpdateError: slackerror.New(slackerror.ErrAppAdd),
			mockAuth: types.SlackAuth{
				TeamID:     mockTeamID,
				TeamDomain: mockTeamDomain,
				Token:      mockToken,
				UserID:     mockUserID,
			},
			mockAuthSession: api.AuthSession{
				TeamID:   &mockTeamID,
				TeamName: &mockTeamDomain,
				UserID:   &mockUserID,
			},
			mockManifestAppLocal: types.SlackYaml{
				AppManifest: types.AppManifest{
					DisplayInformation: types.DisplayInformation{
						Name: "example-update",
					},
				},
			},
			mockManifestSource:     config.ManifestSourceRemote,
			mockManifestSourceFlag: string(config.ManifestSourceLocal),
			expectedApp: types.App{
				AppID:  "A007",
				TeamID: mockTeamID,
			},
			expectedError: slackerror.New(slackerror.ErrAppAdd),
			expectedManifest: types.AppManifest{
				DisplayInformation: types.DisplayInformation{
					Name: "example-update",
				},
			},
			expectedUpdate: true,
		},
		"errors if installing the app fails": {
			mockApp: types.App{
				AppID:  "A008",
				TeamID: mockTeamID,
			},
			mockAPIInstallError: slackerror.New(slackerror.ErrHTTPRequestFailed),
			mockAPIUpdate: api.UpdateAppResult{
				AppID: "A008",
			},
			mockAuth: types.SlackAuth{
				TeamID:     mockTeamID,
				TeamDomain: mockTeamDomain,
				Token:      mockToken,
				UserID:     mockUserID,
			},
			mockAuthSession: api.AuthSession{
				TeamID:   &mockTeamID,
				TeamName: &mockTeamDomain,
				UserID:   &mockUserID,
			},
			mockManifestAppLocal: types.SlackYaml{
				AppManifest: types.AppManifest{
					DisplayInformation: types.DisplayInformation{
						Name: "example-install",
					},
				},
			},
			mockManifestSource:     config.ManifestSourceRemote,
			mockManifestSourceFlag: string(config.ManifestSourceLocal),
			expectedApp: types.App{
				AppID:  "A008",
				TeamID: mockTeamID,
			},
			expectedError: slackerror.New(slackerror.ErrAppInstall),
			expectedManifest: types.AppManifest{
				DisplayInformation: types.DisplayInformation{
					Name: "example-install",
				},
			},
			expectedUpdate: true,
		},
		"errors if the auth session is not valid": {
			mockAuth:             types.SlackAuth{Token: mockToken},
			mockAuthSessionError: slackerror.New(slackerror.ErrHTTPRequestFailed),
			expectedError:        slackerror.New(slackerror.ErrInvalidAuth),
		},
		"errors if the manifest source cannot be read": {
			mockAuth:              types.SlackAuth{Token: mockToken},
			mockAuthSession:       api.AuthSession{TeamID: &mockTeamID},
			mockManifestSourceErr: slackerror.New(slackerror.ErrProjectConfigManifestSource),
			expectedError:         slackerror.New(slackerror.ErrProjectConfigManifestSource),
		},
		"errors if the local manifest cannot be read": {
			mockAuth:             types.SlackAuth{Token: mockToken},
			mockAuthSession:      api.AuthSession{TeamID: &mockTeamID},
			mockManifestLocalErr: slackerror.New(slackerror.ErrInvalidManifest),
			mockManifestSource:   config.ManifestSourceLocal,
			expectedError:        slackerror.New(slackerror.ErrInvalidManifest),
		},
		"errors if the remote manifest cannot be read": {
			mockApp:               types.App{AppID: "A011", TeamID: mockTeamID},
			mockAuth:              types.SlackAuth{Token: mockToken},
			mockAuthSession:       api.AuthSession{TeamID: &mockTeamID},
			mockManifestRemoteErr: slackerror.New(slackerror.ErrAppManifestAccess),
			mockManifestSource:    config.ManifestSourceRemote,
			expectedApp:           types.App{AppID: "A011", TeamID: mockTeamID},
			expectedError:         slackerror.New(slackerror.ErrAppManifestAccess),
		},
		"errors if a new org app manifest is not org ready": {
			mockAuth:           types.SlackAuth{IsEnterpriseInstall: true, Token: mockToken},
			mockAuthSession:    api.AuthSession{TeamID: &mockTeamID},
			mockManifestSource: config.ManifestSourceLocal,
			expectedError:      slackerror.New(slackerror.ErrAppNotOrgReady),
		},
		"errors if the saved manifest hash cannot be read when checking the cache": {
			mockAPICreate:      api.CreateAppResult{AppID: "A012"},
			mockAuth:           types.SlackAuth{Token: mockToken},
			mockAuthSession:    api.AuthSession{TeamID: &mockTeamID, TeamName: &mockTeamDomain},
			mockHashInitialErr: slackerror.New(slackerror.ErrUnableToParseJSON),
			mockManifestSource: config.ManifestSourceLocal,
			expectedError:      slackerror.New(slackerror.ErrUnableToParseJSON),
			expectedCreate:     true,
		},
		"errors if the saved manifest hash cannot be read after creating the app": {
			mockAPICreate:           api.CreateAppResult{AppID: "A015"},
			mockAuth:                types.SlackAuth{Token: mockToken},
			mockAuthSession:         api.AuthSession{TeamID: &mockTeamID, TeamName: &mockTeamDomain},
			mockHashCachedErr:       slackerror.New(slackerror.ErrUnableToParseJSON),
			mockManifestHashInitial: cache.Hash("123"),
			mockManifestSource:      config.ManifestSourceLocal,
			expectedError:           slackerror.New(slackerror.ErrUnableToParseJSON),
			expectedCreate:          true,
		},
		"errors if the upstream manifest hash cannot be made after creating the app": {
			mockAPICreate:      api.CreateAppResult{AppID: "A013"},
			mockAuth:           types.SlackAuth{Token: mockToken},
			mockAuthSession:    api.AuthSession{TeamID: &mockTeamID, TeamName: &mockTeamDomain},
			mockHashUpdatedErr: slackerror.New(slackerror.ErrUnableToParseJSON),
			mockManifestSource: config.ManifestSourceLocal,
			expectedError:      slackerror.New(slackerror.ErrUnableToParseJSON),
			expectedCreate:     true,
		},
		"errors if the manifest hash cannot be saved after creating the app": {
			mockAPICreate:           api.CreateAppResult{AppID: "A014"},
			mockAuth:                types.SlackAuth{Token: mockToken},
			mockAuthSession:         api.AuthSession{TeamID: &mockTeamID, TeamName: &mockTeamDomain},
			mockHashSetErr:          slackerror.New(slackerror.ErrUnableToParseJSON),
			mockManifestHashUpdated: cache.Hash("789"),
			mockManifestSource:      config.ManifestSourceLocal,
			expectedError:           slackerror.New(slackerror.ErrUnableToParseJSON),
			expectedCreate:          true,
		},
		"returns the pending state when the install request awaits admin approval": {
			mockApp: types.App{
				AppID:  "A009",
				TeamID: mockTeamID,
			},
			mockAPIInstallState: types.InstallRequestPending,
			mockAPIUpdate: api.UpdateAppResult{
				AppID: "A009",
			},
			mockAuth: types.SlackAuth{
				TeamID:     mockTeamID,
				TeamDomain: mockTeamDomain,
				Token:      mockToken,
				UserID:     mockUserID,
			},
			mockAuthSession: api.AuthSession{
				TeamID:   &mockTeamID,
				TeamName: &mockTeamDomain,
				UserID:   &mockUserID,
			},
			mockManifestAppLocal: types.SlackYaml{
				AppManifest: types.AppManifest{
					OAuthConfig: &types.OAuthConfig{
						Scopes: &types.ManifestScopes{
							Bot: []string{"chat:write"},
						},
					},
					OutgoingDomains: &[]string{"example.com"},
				},
			},
			mockManifestSource:     config.ManifestSourceRemote,
			mockManifestSourceFlag: string(config.ManifestSourceLocal),
			expectedApp: types.App{
				AppID:  "A009",
				TeamID: mockTeamID,
			},
			expectedInstallState: types.InstallRequestPending,
			expectedManifest: types.AppManifest{
				OAuthConfig: &types.OAuthConfig{
					Scopes: &types.ManifestScopes{
						Bot: []string{"chat:write"},
					},
				},
				OutgoingDomains: &[]string{"example.com"},
			},
			expectedUpdate: true,
		},
		"installs an app whose manifest has oauth config without scopes": {
			mockApp: types.App{
				AppID:  "A010",
				TeamID: mockTeamID,
			},
			mockAPIInstallState: types.InstallSuccess,
			mockAPIUpdate: api.UpdateAppResult{
				AppID: "A010",
			},
			mockAuth: types.SlackAuth{
				TeamID:     mockTeamID,
				TeamDomain: mockTeamDomain,
				Token:      mockToken,
				UserID:     mockUserID,
			},
			mockAuthSession: api.AuthSession{
				TeamID:   &mockTeamID,
				TeamName: &mockTeamDomain,
				UserID:   &mockUserID,
			},
			mockManifestAppLocal: types.SlackYaml{
				AppManifest: types.AppManifest{
					OAuthConfig: &types.OAuthConfig{
						RedirectURLs: []string{"https://example.com/oauth"},
					},
				},
			},
			mockManifestSource:     config.ManifestSourceRemote,
			mockManifestSourceFlag: string(config.ManifestSourceLocal),
			expectedApp: types.App{
				AppID:  "A010",
				TeamID: mockTeamID,
			},
			expectedInstallState: types.InstallSuccess,
			expectedManifest: types.AppManifest{
				OAuthConfig: &types.OAuthConfig{
					RedirectURLs: []string{"https://example.com/oauth"},
				},
			},
			expectedUpdate: true,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			recorder := tracetest.NewSpanRecorder()
			previousTracerProvider := otel.GetTracerProvider()
			otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
			t.Cleanup(func() { otel.SetTracerProvider(previousTracerProvider) })
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.IO.On("IsTTY").Return(tc.mockIsTTY)
			clientsMock.AddDefaultMocks()
			clientsMock.API.On(
				"CreateApp",
				mock.Anything,
				mock.Anything,
				mock.Anything,
				mock.Anything,
			).Return(
				tc.mockAPICreate,
				tc.mockAPICreateError,
			)
			clientsMock.API.On(
				"DeveloperAppInstall",
				mock.Anything,
				mock.Anything,
				mock.Anything,
				mock.Anything,
				mock.Anything,
				mock.Anything,
				mock.Anything,
				mock.Anything,
			).Return(
				tc.mockAPIInstall,
				tc.mockAPIInstallState,
				tc.mockAPIInstallError,
			)
			clientsMock.API.On(
				"ExportAppManifest",
				mock.Anything,
				mock.Anything,
				mock.Anything,
			).Return(
				api.ExportAppResult{},
				nil,
			)
			clientsMock.API.On(
				"ValidateAppManifest",
				mock.Anything,
				mock.Anything,
				mock.Anything,
				tc.mockApp.AppID,
			).Return(
				api.ValidateAppManifestResult{},
				nil,
			)
			clientsMock.API.On(
				"UpdateApp",
				mock.Anything,
				mock.Anything,
				mock.Anything,
				mock.Anything,
				mock.Anything,
				mock.Anything,
			).Return(
				tc.mockAPIUpdate,
				tc.mockAPIUpdateError,
			)
			clientsMock.API.On(
				"ValidateSession",
				mock.Anything,
				mock.Anything,
			).Return(
				tc.mockAuthSession,
				tc.mockAuthSessionError,
			)
			originalSyncFunc := manifestSyncFunc
			manifestSyncFunc = func(_ context.Context, _ *shared.ClientFactory, _ types.App, _ types.SlackAuth) (*manifestpkg.SyncResult, error) {
				if tc.mockManifestSyncError != nil {
					return nil, tc.mockManifestSyncError
				}
				return &manifestpkg.SyncResult{}, nil
			}
			t.Cleanup(func() { manifestSyncFunc = originalSyncFunc })
			manifestMock := &app.ManifestMockObject{}
			manifestMock.On("GetManifestLocal", mock.Anything, mock.Anything, mock.Anything).Return(tc.mockManifestAppLocal, tc.mockManifestLocalErr)
			manifestMock.On("GetManifestRemote", mock.Anything, mock.Anything, mock.Anything).Return(tc.mockManifestAppRemote, tc.mockManifestRemoteErr)
			clientsMock.AppClient.Manifest = manifestMock
			mockProjectConfig := config.NewProjectConfigMock()
			mockProjectConfig.On("GetManifestSource", mock.Anything).Return(tc.mockManifestSource, tc.mockManifestSourceErr)
			clientsMock.Config.ManifestSourceFlag = tc.mockManifestSourceFlag
			mockProjectCache := cache.NewCacheMock()
			if tc.mockHashCachedErr != nil {
				mockProjectCache.On(
					"GetManifestHash",
					mock.Anything,
					mock.Anything,
				).Return(
					tc.mockManifestHashInitial,
					nil,
				).Once()
				tc.mockHashInitialErr = tc.mockHashCachedErr
			}
			mockProjectCache.On(
				"GetManifestHash",
				mock.Anything,
				mock.Anything,
			).Return(
				tc.mockManifestHashInitial,
				tc.mockHashInitialErr,
			)
			mockProjectCache.On(
				"NewManifestHash",
				mock.Anything,
				mock.Anything,
			).Return(
				tc.mockManifestHashUpdated,
				tc.mockHashUpdatedErr,
			)
			mockProjectCache.On(
				"SetManifestHash",
				mock.Anything,
				mock.Anything,
				mock.Anything,
			).Return(tc.mockHashSetErr)
			mockProjectConfig.On("Cache").Return(mockProjectCache)
			clientsMock.Config.ProjectConfig = mockProjectConfig

			clients := shared.NewClientFactory(clientsMock.MockClientFactory())
			result, err := Install(
				ctx,
				clients,
				tc.mockAuth,
				tc.mockApp,
				tc.mockOrgGrantWorkspaceID,
				InstallDeployed,
			)
			app, state := result.App, result.State
			var installAttributes []attribute.KeyValue
			for _, span := range recorder.Ended() {
				if span.Name() == "pkg.apps.install" {
					installAttributes = span.Attributes()
				}
			}
			assert.Contains(t, installAttributes, attribute.Bool("dev", false))

			if tc.expectedError != nil {
				assert.Equal(
					t,
					slackerror.ToSlackError(tc.expectedError).Code,
					slackerror.ToSlackError(err).Code,
				)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.expectedInstallState, state)
			assert.Equal(t, tc.expectedApp, app)
			if tc.expectedError == nil {
				deployed, err := clients.AppClient().GetDeployed(ctx, app.TeamID)
				require.NoError(t, err)
				assert.Equal(t, app.AppID, deployed.AppID)
				local, err := clients.AppClient().GetLocal(ctx, app.TeamID)
				require.NoError(t, err)
				assert.Empty(t, local.AppID)
			}
			if tc.expectedUpdate {
				clientsMock.API.AssertCalled(
					t,
					"UpdateApp",
					mock.Anything,
					mock.Anything,
					mock.Anything,
					mock.Anything,
					mock.Anything,
					mock.Anything,
				)
				clientsMock.API.AssertNotCalled(t, "CreateApp")
			} else if tc.expectedCreate {
				clientsMock.API.AssertCalled(
					t,
					"CreateApp",
					mock.Anything,
					mock.Anything,
					mock.Anything,
					mock.Anything,
				)
				clientsMock.API.AssertNotCalled(t, "UpdateApp")
			}
			for _, call := range clientsMock.API.Calls {
				args := call.Arguments
				switch call.Method {
				case "CreateApp":
					assert.Equal(t, tc.mockAuth.Token, args.Get(1))
					assert.Equal(t, tc.expectedManifest, args.Get(2))
				case "UpdateApp":
					assert.Equal(t, tc.mockAuth.Token, args.Get(1))
					assert.Equal(t, tc.mockApp.AppID, args.Get(2))
					assert.Equal(t, tc.expectedManifest, args.Get(3))
				}
			}
		})
	}
}

func TestInstallDev(t *testing.T) {
	mockEnterpriseID := "E001"
	mockTeamID := "T001"
	mockTeamDomain := "sandbox"
	mockToken := "xoxe.xoxp-example"
	mockTrue := true
	mockUserID := "U001"

	tests := map[string]struct {
		mockApp                 types.App
		mockAPICreate           api.CreateAppResult
		mockAPICreateError      error
		mockAPIInstall          api.DeveloperAppInstallResult
		mockAPIInstallState     types.InstallState
		mockAPIInstallError     error
		mockAPIUpdate           api.UpdateAppResult
		mockAPIUpdateError      error
		mockAuth                types.SlackAuth
		mockAuthSession         api.AuthSession
		mockIsTTY               bool
		mockManifest            types.SlackYaml
		mockManifestHashInitial cache.Hash
		mockManifestHashUpdated cache.Hash
		mockManifestRemote      types.SlackYaml
		mockManifestSource      config.ManifestSource
		mockManifestSourceFlag  string
		mockManifestSyncError   error
		mockOrgGrantWorkspaceID string
		expectedApp             types.App
		expectedCreate          bool
		expectedInstallState    types.InstallState
		expectedManifest        types.AppManifest
		expectedUpdate          bool
	}{
		"create and install a new ROSI app with a local function runtime using expected rosi defaults": {
			mockApp: types.App{},
			mockAPICreate: api.CreateAppResult{
				AppID: "A001",
			},
			mockAPIUpdateError: slackerror.New(slackerror.ErrAppAdd),
			mockAuth: types.SlackAuth{
				EnterpriseID: mockEnterpriseID,
				TeamID:       mockTeamID,
				TeamDomain:   mockTeamDomain,
				Token:        mockToken,
				UserID:       mockUserID,
			},
			mockAuthSession: api.AuthSession{
				EnterpriseID: &mockEnterpriseID,
				TeamID:       &mockTeamID,
				TeamName:     &mockTeamDomain,
				UserID:       &mockUserID,
			},
			mockManifestSource: config.ManifestSourceLocal,
			mockManifest: types.SlackYaml{
				AppManifest: types.AppManifest{
					Metadata: &types.ManifestMetadata{
						MajorVersion: 2,
					},
					DisplayInformation: types.DisplayInformation{
						Name: "example-1",
					},
					Settings: &types.AppSettings{
						FunctionRuntime: types.SlackHosted,
					},
				},
			},
			mockAPIInstallState: types.InstallSuccess,
			expectedApp: types.App{
				AppID:        "A001",
				EnterpriseID: mockEnterpriseID,
				IsDev:        true,
				TeamID:       mockTeamID,
				TeamDomain:   mockTeamDomain,
				UserID:       mockUserID,
			},
			expectedManifest: types.AppManifest{
				Metadata: &types.ManifestMetadata{
					MajorVersion: 2,
				},
				DisplayInformation: types.DisplayInformation{
					Name: "example-1 (local)",
				},
				Settings: &types.AppSettings{
					FunctionRuntime:   types.LocallyRun,
					SocketModeEnabled: &mockTrue,
					Interactivity: &types.ManifestInteractivity{
						IsEnabled: true,
					},
					EventSubscriptions: &types.ManifestEventSubscriptions{},
				},
			},
			expectedCreate:       true,
			expectedInstallState: types.InstallSuccess,
			expectedUpdate:       false,
		},
		"manifest sync resolves differences for existing local bolt app with remote runtime": {
			mockApp: types.App{
				AppID:  "A002",
				TeamID: mockTeamID,
				UserID: mockUserID,
			},
			mockAPICreateError: slackerror.New(slackerror.ErrAppCreate),
			mockAPIUpdate: api.UpdateAppResult{
				AppID: "A002",
			},
			mockAuth: types.SlackAuth{
				EnterpriseID: mockEnterpriseID,
				TeamID:       mockTeamID,
				TeamDomain:   mockTeamDomain,
				Token:        mockToken,
				UserID:       mockUserID,
			},
			mockAuthSession: api.AuthSession{
				TeamID:   &mockTeamID,
				TeamName: &mockTeamDomain,
				UserID:   &mockUserID,
			},
			mockIsTTY:          true,
			mockManifestSource: config.ManifestSourceLocal,
			mockManifest: types.SlackYaml{
				AppManifest: types.AppManifest{
					Metadata: &types.ManifestMetadata{
						MajorVersion: 1,
					},
					DisplayInformation: types.DisplayInformation{
						Name: "example-2",
					},
					Features: &types.AppFeatures{
						BotUser: types.BotUser{
							DisplayName: "example-2",
						},
					},
					Settings: &types.AppSettings{
						FunctionRuntime: types.Remote,
						EventSubscriptions: &types.ManifestEventSubscriptions{
							RequestURL: "https://example.com",
						},
					},
				},
			},
			mockManifestHashInitial: cache.Hash("123"),
			mockManifestHashUpdated: cache.Hash("789"),
			mockAPIInstallState:     types.InstallSuccess,
			expectedApp: types.App{
				AppID:  "A002",
				IsDev:  true,
				TeamID: mockTeamID,
				UserID: mockUserID,
			},
			expectedCreate:       false,
			expectedInstallState: types.InstallSuccess,
			expectedUpdate:       false,
		},
		"manifest sync resolves differences for existing local bolt app without function runtime": {
			mockApp: types.App{
				AppID:  "A003",
				TeamID: mockTeamID,
				UserID: mockUserID,
			},
			mockAPICreateError: slackerror.New(slackerror.ErrAppCreate),
			mockAPIUpdate: api.UpdateAppResult{
				AppID: "A003",
			},
			mockAuth: types.SlackAuth{
				EnterpriseID: mockEnterpriseID,
				TeamID:       mockTeamID,
				TeamDomain:   mockTeamDomain,
				Token:        mockToken,
				UserID:       mockUserID,
			},
			mockAuthSession: api.AuthSession{
				TeamID:   &mockTeamID,
				TeamName: &mockTeamDomain,
				UserID:   &mockUserID,
			},
			mockManifestSource:  config.ManifestSourceLocal,
			mockAPIInstallState: types.InstallSuccess,
			mockIsTTY:           true,
			mockManifest: types.SlackYaml{
				AppManifest: types.AppManifest{
					DisplayInformation: types.DisplayInformation{
						Name: "example-3",
					},
					Features: &types.AppFeatures{
						BotUser: types.BotUser{
							DisplayName: "example-3",
						},
					},
					Settings: &types.AppSettings{
						SocketModeEnabled: &mockTrue,
					},
				},
			},
			mockManifestHashInitial: cache.Hash("abc"),
			mockManifestHashUpdated: cache.Hash("def"),
			expectedApp: types.App{
				AppID:  "A003",
				IsDev:  true,
				TeamID: mockTeamID,
				UserID: mockUserID,
			},
			expectedCreate:       false,
			expectedInstallState: types.InstallSuccess,
			expectedUpdate:       false,
		},
		"skip updating and allow installing an existing bolt app with a remote manifest": {
			mockApp: types.App{
				AppID:  "A004",
				IsDev:  true,
				TeamID: mockTeamID,
				UserID: mockUserID,
			},
			mockAuth: types.SlackAuth{
				TeamID:     mockTeamID,
				TeamDomain: mockTeamDomain,
				Token:      mockToken,
				UserID:     mockUserID,
			},
			mockAuthSession: api.AuthSession{
				TeamID:   &mockTeamID,
				TeamName: &mockTeamDomain,
				UserID:   &mockUserID,
			},
			mockManifest: types.SlackYaml{
				AppManifest: types.AppManifest{
					DisplayInformation: types.DisplayInformation{
						Name: "example-3",
					},
					Features: &types.AppFeatures{
						BotUser: types.BotUser{
							DisplayName: "example-3",
						},
					},
					Settings: &types.AppSettings{
						SocketModeEnabled: &mockTrue,
					},
				},
			},
			mockAPICreateError:  slackerror.New(slackerror.ErrAppCreate),
			mockAPIUpdateError:  slackerror.New(slackerror.ErrAppAdd),
			mockAPIInstallState: types.InstallSuccess,
			mockManifestSource:  config.ManifestSourceRemote,
			expectedApp: types.App{
				AppID:  "A004",
				IsDev:  true,
				TeamID: mockTeamID,
				UserID: mockUserID,
			},
			expectedCreate:       false,
			expectedInstallState: types.InstallSuccess,
			expectedUpdate:       false,
		},
		"create and install a new ROSI app when manifest is local": {
			mockApp: types.App{},
			mockAPICreate: api.CreateAppResult{
				AppID: "A001",
			},
			mockAPIUpdateError: slackerror.New(slackerror.ErrAppAdd),
			mockAuth: types.SlackAuth{
				EnterpriseID: mockEnterpriseID,
				TeamID:       mockTeamID,
				TeamDomain:   mockTeamDomain,
				Token:        mockToken,
				UserID:       mockUserID,
			},
			mockAuthSession: api.AuthSession{
				EnterpriseID: &mockEnterpriseID,
				TeamID:       &mockTeamID,
				TeamName:     &mockTeamDomain,
				UserID:       &mockUserID,
			},
			mockManifest: types.SlackYaml{
				AppManifest: types.AppManifest{
					Metadata: &types.ManifestMetadata{
						MajorVersion: 2,
					},
					DisplayInformation: types.DisplayInformation{
						Name: "example-1",
					},
					Settings: &types.AppSettings{
						FunctionRuntime: types.SlackHosted,
					},
				},
			},
			mockManifestSource:  config.ManifestSourceLocal,
			mockAPIInstallState: types.InstallSuccess,
			expectedApp: types.App{
				AppID:        "A001",
				EnterpriseID: mockEnterpriseID,
				IsDev:        true,
				TeamID:       mockTeamID,
				TeamDomain:   mockTeamDomain,
				UserID:       mockUserID,
			},
			expectedManifest: types.AppManifest{
				Metadata: &types.ManifestMetadata{
					MajorVersion: 2,
				},
				DisplayInformation: types.DisplayInformation{
					Name: "example-1 (local)",
				},
				Settings: &types.AppSettings{
					FunctionRuntime:   types.LocallyRun,
					SocketModeEnabled: &mockTrue,
					Interactivity: &types.ManifestInteractivity{
						IsEnabled: true,
					},
					EventSubscriptions: &types.ManifestEventSubscriptions{},
				},
			},
			expectedCreate:       true,
			expectedInstallState: types.InstallSuccess,
			expectedUpdate:       false,
		},
		"update and install an existing ROSI app when manifest is local": {
			mockApp: types.App{
				AppID:  "A002",
				TeamID: mockTeamID,
				UserID: mockUserID,
			},
			mockAPICreateError: slackerror.New(slackerror.ErrAppCreate),
			mockAPIUpdate: api.UpdateAppResult{
				AppID: "A002",
			},
			mockAuth: types.SlackAuth{
				EnterpriseID: mockEnterpriseID,
				TeamID:       mockTeamID,
				TeamDomain:   mockTeamDomain,
				Token:        mockToken,
				UserID:       mockUserID,
			},
			mockAuthSession: api.AuthSession{
				TeamID:   &mockTeamID,
				TeamName: &mockTeamDomain,
				UserID:   &mockUserID,
			},
			mockManifest: types.SlackYaml{
				AppManifest: types.AppManifest{
					Metadata: &types.ManifestMetadata{
						MajorVersion: 2,
					},
					DisplayInformation: types.DisplayInformation{
						Name: "example-2",
					},
					Settings: &types.AppSettings{
						FunctionRuntime: types.SlackHosted,
					},
				},
			},
			mockManifestSource:      config.ManifestSourceLocal,
			mockManifestHashInitial: cache.Hash("123"),
			mockManifestHashUpdated: cache.Hash("789"),
			mockAPIInstallState:     types.InstallSuccess,
			expectedApp: types.App{
				AppID:  "A002",
				IsDev:  true,
				TeamID: mockTeamID,
				UserID: mockUserID,
			},
			expectedManifest: types.AppManifest{
				Metadata: &types.ManifestMetadata{
					MajorVersion: 2,
				},
				DisplayInformation: types.DisplayInformation{
					Name: "example-2 (local)",
				},
				Settings: &types.AppSettings{
					FunctionRuntime:   types.LocallyRun,
					SocketModeEnabled: &mockTrue,
					Interactivity: &types.ManifestInteractivity{
						IsEnabled: true,
					},
					EventSubscriptions: &types.ManifestEventSubscriptions{},
				},
			},
			expectedCreate:       false,
			expectedInstallState: types.InstallSuccess,
			expectedUpdate:       true,
		},
		"create and install a new bolt app when manifest is local": {
			mockApp: types.App{},
			mockAPICreate: api.CreateAppResult{
				AppID: "A001",
			},
			mockAPIUpdateError: slackerror.New(slackerror.ErrAppAdd),
			mockAuth: types.SlackAuth{
				EnterpriseID: mockEnterpriseID,
				TeamID:       mockTeamID,
				TeamDomain:   mockTeamDomain,
				Token:        mockToken,
				UserID:       mockUserID,
			},
			mockAuthSession: api.AuthSession{
				EnterpriseID: &mockEnterpriseID,
				TeamID:       &mockTeamID,
				TeamName:     &mockTeamDomain,
				UserID:       &mockUserID,
			},
			mockManifest: types.SlackYaml{
				AppManifest: types.AppManifest{
					DisplayInformation: types.DisplayInformation{
						Name: "example-3",
					},
					Features: &types.AppFeatures{
						BotUser: types.BotUser{
							DisplayName: "example-3",
						},
					},
					Settings: &types.AppSettings{
						SocketModeEnabled: &mockTrue,
					},
				},
			},
			mockAPIInstallState: types.InstallSuccess,
			mockManifestSource:  config.ManifestSourceLocal,
			expectedApp: types.App{
				AppID:        "A001",
				EnterpriseID: mockEnterpriseID,
				IsDev:        true,
				TeamID:       mockTeamID,
				TeamDomain:   mockTeamDomain,
				UserID:       mockUserID,
			},
			expectedManifest: types.AppManifest{
				DisplayInformation: types.DisplayInformation{
					Name: "example-3 (local)",
				},
				Features: &types.AppFeatures{
					BotUser: types.BotUser{
						DisplayName: "example-3 (local)",
					},
				},
				Settings: &types.AppSettings{
					SocketModeEnabled: &mockTrue,
				},
			},
			expectedCreate:       true,
			expectedInstallState: types.InstallSuccess,
			expectedUpdate:       false,
		},
		"update and install an existing bolt app with a local manifest": {
			mockApp: types.App{
				AppID:  "A004",
				IsDev:  true,
				TeamID: mockTeamID,
				UserID: mockUserID,
			},
			mockAuth: types.SlackAuth{
				TeamID:     mockTeamID,
				TeamDomain: mockTeamDomain,
				Token:      mockToken,
				UserID:     mockUserID,
			},
			mockAuthSession: api.AuthSession{
				TeamID:   &mockTeamID,
				TeamName: &mockTeamDomain,
				UserID:   &mockUserID,
			},
			mockManifest: types.SlackYaml{
				AppManifest: types.AppManifest{
					DisplayInformation: types.DisplayInformation{
						Name: "example-3",
					},
					Features: &types.AppFeatures{
						BotUser: types.BotUser{
							DisplayName: "example-3",
						},
					},
					Settings: &types.AppSettings{
						SocketModeEnabled: &mockTrue,
					},
				},
			},
			mockAPICreateError: slackerror.New(slackerror.ErrAppCreate),
			mockAPIUpdate: api.UpdateAppResult{
				AppID: "A004",
			},
			mockAPIInstallState:     types.InstallSuccess,
			mockManifestSource:      config.ManifestSourceLocal,
			mockManifestHashInitial: cache.Hash("123"),
			mockManifestHashUpdated: cache.Hash("789"),
			mockIsTTY:               true,
			expectedApp: types.App{
				AppID:  "A004",
				IsDev:  true,
				TeamID: mockTeamID,
				UserID: mockUserID,
			},
			expectedCreate:       false,
			expectedInstallState: types.InstallSuccess,
			expectedUpdate:       false,
		},
		"reinstall an existing bolt app saves the enterprise ID of the session": {
			mockApp: types.App{
				AppID:  "A004",
				IsDev:  true,
				TeamID: mockTeamID,
				UserID: mockUserID,
			},
			mockAuth: types.SlackAuth{
				TeamID:     mockTeamID,
				TeamDomain: mockTeamDomain,
				Token:      mockToken,
				UserID:     mockUserID,
			},
			mockAuthSession: api.AuthSession{
				EnterpriseID: &mockEnterpriseID,
				TeamID:       &mockTeamID,
				TeamName:     &mockTeamDomain,
				UserID:       &mockUserID,
			},
			mockManifest: types.SlackYaml{
				AppManifest: types.AppManifest{
					DisplayInformation: types.DisplayInformation{
						Name: "example-3",
					},
					Features: &types.AppFeatures{
						BotUser: types.BotUser{
							DisplayName: "example-3",
						},
					},
					Settings: &types.AppSettings{
						SocketModeEnabled: &mockTrue,
					},
				},
			},
			mockAPICreateError: slackerror.New(slackerror.ErrAppCreate),
			mockAPIUpdate: api.UpdateAppResult{
				AppID: "A004",
			},
			mockAPIInstallState:     types.InstallSuccess,
			mockManifestSource:      config.ManifestSourceLocal,
			mockManifestHashInitial: cache.Hash("123"),
			mockManifestHashUpdated: cache.Hash("789"),
			mockIsTTY:               true,
			expectedApp: types.App{
				AppID:        "A004",
				EnterpriseID: mockEnterpriseID,
				IsDev:        true,
				TeamID:       mockTeamID,
				UserID:       mockUserID,
			},
			expectedCreate:       false,
			expectedInstallState: types.InstallSuccess,
			expectedUpdate:       false,
		},
		"create and install a new bolt app when manifest is remote": {
			mockApp: types.App{},
			mockAPICreate: api.CreateAppResult{
				AppID: "A001",
			},
			mockAPIUpdateError: slackerror.New(slackerror.ErrAppAdd),
			mockAuth: types.SlackAuth{
				EnterpriseID: mockEnterpriseID,
				TeamID:       mockTeamID,
				TeamDomain:   mockTeamDomain,
				Token:        mockToken,
				UserID:       mockUserID,
			},
			mockAuthSession: api.AuthSession{
				EnterpriseID: &mockEnterpriseID,
				TeamID:       &mockTeamID,
				TeamName:     &mockTeamDomain,
				UserID:       &mockUserID,
			},
			mockManifest: types.SlackYaml{
				AppManifest: types.AppManifest{
					DisplayInformation: types.DisplayInformation{
						Name: "example-3",
					},
					Features: &types.AppFeatures{
						BotUser: types.BotUser{
							DisplayName: "example-3",
						},
					},
					Settings: &types.AppSettings{
						SocketModeEnabled: &mockTrue,
					},
				},
			},
			mockManifestSource:  config.ManifestSourceRemote,
			mockAPIInstallState: types.InstallSuccess,
			expectedApp: types.App{
				AppID:        "A001",
				EnterpriseID: mockEnterpriseID,
				IsDev:        true,
				TeamID:       mockTeamID,
				TeamDomain:   mockTeamDomain,
				UserID:       mockUserID,
			},
			expectedManifest: types.AppManifest{
				DisplayInformation: types.DisplayInformation{
					Name: "example-3 (local)",
				},
				Features: &types.AppFeatures{
					BotUser: types.BotUser{
						DisplayName: "example-3 (local)",
					},
				},
				Settings: &types.AppSettings{
					SocketModeEnabled: &mockTrue,
				},
			},
			expectedCreate:       true,
			expectedInstallState: types.InstallSuccess,
			expectedUpdate:       false,
		},
		"skip updating and allow installing an existing bolt app when manifest is remote": {
			mockApp: types.App{
				AppID:  "A004",
				IsDev:  true,
				TeamID: mockTeamID,
				UserID: mockUserID,
			},
			mockAuth: types.SlackAuth{
				TeamID:     mockTeamID,
				TeamDomain: mockTeamDomain,
				Token:      mockToken,
				UserID:     mockUserID,
			},
			mockAuthSession: api.AuthSession{
				TeamID:   &mockTeamID,
				TeamName: &mockTeamDomain,
				UserID:   &mockUserID,
			},
			mockManifestRemote: types.SlackYaml{
				AppManifest: types.AppManifest{
					DisplayInformation: types.DisplayInformation{
						Name: "example-3",
					},
					Features: &types.AppFeatures{
						BotUser: types.BotUser{
							DisplayName: "example-3",
						},
					},
					Settings: &types.AppSettings{
						SocketModeEnabled: &mockTrue,
					},
				},
			},
			mockAPICreateError:  slackerror.New(slackerror.ErrAppCreate),
			mockAPIUpdateError:  slackerror.New(slackerror.ErrAppAdd),
			mockAPIInstallState: types.InstallSuccess,
			mockManifestSource:  config.ManifestSourceRemote,
			expectedApp: types.App{
				AppID:  "A004",
				IsDev:  true,
				TeamID: mockTeamID,
				UserID: mockUserID,
			},
			expectedCreate:       false,
			expectedInstallState: types.InstallSuccess,
			expectedUpdate:       false,
		},
		"updates an existing bolt app with the local manifest when the manifest source flag is local": {
			mockApp: types.App{
				AppID:  "A005",
				IsDev:  true,
				TeamID: mockTeamID,
				UserID: mockUserID,
			},
			mockAuth: types.SlackAuth{
				TeamID:     mockTeamID,
				TeamDomain: mockTeamDomain,
				Token:      mockToken,
				UserID:     mockUserID,
			},
			mockAuthSession: api.AuthSession{
				TeamID:   &mockTeamID,
				TeamName: &mockTeamDomain,
				UserID:   &mockUserID,
			},
			mockManifest: types.SlackYaml{
				AppManifest: types.AppManifest{
					DisplayInformation: types.DisplayInformation{
						Name: "example-local",
					},
				},
			},
			mockManifestRemote: types.SlackYaml{
				AppManifest: types.AppManifest{
					DisplayInformation: types.DisplayInformation{
						Name: "example-remote",
					},
				},
			},
			mockAPICreateError:  slackerror.New(slackerror.ErrAppCreate),
			mockAPIInstallState: types.InstallSuccess,
			mockAPIUpdate: api.UpdateAppResult{
				AppID: "A005",
			},
			mockManifestSource:     config.ManifestSourceRemote,
			mockManifestSourceFlag: string(config.ManifestSourceLocal),
			expectedApp: types.App{
				AppID:  "A005",
				IsDev:  true,
				TeamID: mockTeamID,
				UserID: mockUserID,
			},
			expectedInstallState: types.InstallSuccess,
			expectedManifest: types.AppManifest{
				DisplayInformation: types.DisplayInformation{
					Name: "example-local (local)",
				},
			},
			expectedUpdate: true,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			recorder := tracetest.NewSpanRecorder()
			previousTracerProvider := otel.GetTracerProvider()
			otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
			t.Cleanup(func() { otel.SetTracerProvider(previousTracerProvider) })
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.IO.On("IsTTY").Return(tc.mockIsTTY)
			clientsMock.AddDefaultMocks()
			clientsMock.API.On(
				"CreateApp",
				mock.Anything,
				mock.Anything,
				mock.Anything,
				mock.Anything,
			).Return(
				tc.mockAPICreate,
				tc.mockAPICreateError,
			)
			clientsMock.API.On(
				"DeveloperAppInstall",
				mock.Anything,
				mock.Anything,
				mock.Anything,
				mock.Anything,
				mock.Anything,
				mock.Anything,
				mock.Anything,
				mock.Anything,
			).Return(
				tc.mockAPIInstall,
				tc.mockAPIInstallState,
				tc.mockAPIInstallError,
			)
			clientsMock.API.On(
				"ExportAppManifest",
				mock.Anything,
				mock.Anything,
				mock.Anything,
			).Return(
				api.ExportAppResult{Manifest: tc.mockManifest},
				nil,
			)
			clientsMock.API.On(
				"ValidateAppManifest",
				mock.Anything,
				mock.Anything,
				mock.Anything,
				tc.mockApp.AppID,
			).Return(
				api.ValidateAppManifestResult{},
				nil,
			)
			clientsMock.API.On(
				"UpdateApp",
				mock.Anything,
				mock.Anything,
				mock.Anything,
				mock.Anything,
				mock.Anything,
				mock.Anything,
			).Return(
				tc.mockAPIUpdate,
				tc.mockAPIUpdateError,
			)
			clientsMock.API.On(
				"ValidateSession",
				mock.Anything,
				mock.Anything,
			).Return(
				tc.mockAuthSession,
				nil,
			)
			originalSyncFunc := manifestSyncFunc
			manifestSyncFunc = func(_ context.Context, _ *shared.ClientFactory, _ types.App, _ types.SlackAuth) (*manifestpkg.SyncResult, error) {
				if tc.mockManifestSyncError != nil {
					return nil, tc.mockManifestSyncError
				}
				return &manifestpkg.SyncResult{}, nil
			}
			t.Cleanup(func() { manifestSyncFunc = originalSyncFunc })
			manifestMock := &app.ManifestMockObject{}
			manifestMock.On("GetManifestLocal", mock.Anything, mock.Anything, mock.Anything).Return(tc.mockManifest, nil)
			manifestMock.On("GetManifestRemote", mock.Anything, mock.Anything, mock.Anything).Return(tc.mockManifestRemote, nil)
			clientsMock.AppClient.Manifest = manifestMock
			mockProjectConfig := config.NewProjectConfigMock()
			mockProjectConfig.On("GetManifestSource", mock.Anything).Return(tc.mockManifestSource, nil)
			clientsMock.Config.ManifestSourceFlag = tc.mockManifestSourceFlag
			mockProjectCache := cache.NewCacheMock()
			mockProjectCache.On(
				"GetManifestHash",
				mock.Anything,
				mock.Anything,
			).Return(
				tc.mockManifestHashInitial,
				nil,
			)
			mockProjectCache.On(
				"NewManifestHash",
				mock.Anything,
				mock.Anything,
			).Return(
				tc.mockManifestHashUpdated,
				nil,
			)
			mockProjectCache.On(
				"SetManifestHash",
				mock.Anything,
				mock.Anything,
				mock.Anything,
			).Return(nil)
			mockProjectConfig.On("Cache").Return(mockProjectCache)
			clientsMock.Config.ProjectConfig = mockProjectConfig

			clients := shared.NewClientFactory(clientsMock.MockClientFactory())
			result, err := Install(
				ctx,
				clients,
				tc.mockAuth,
				tc.mockApp,
				tc.mockOrgGrantWorkspaceID,
				InstallLocal,
			)
			app, state := result.App, result.State
			var installAttributes []attribute.KeyValue
			for _, span := range recorder.Ended() {
				if span.Name() == "pkg.apps.install" {
					installAttributes = span.Attributes()
				}
			}
			assert.Contains(t, installAttributes, attribute.Bool("dev", true))

			require.NoError(t, err)
			assert.Equal(t, tc.expectedInstallState, state)
			assert.Equal(t, tc.expectedApp, app)
			local, err := clients.AppClient().GetLocal(ctx, app.TeamID)
			require.NoError(t, err)
			assert.Equal(t, app.AppID, local.AppID)
			assert.Equal(t, app.EnterpriseID, local.EnterpriseID)
			deployed, err := clients.AppClient().GetDeployed(ctx, app.TeamID)
			require.NoError(t, err)
			assert.Empty(t, deployed.AppID)
			if tc.expectedUpdate {
				clientsMock.API.AssertCalled(
					t,
					"UpdateApp",
					mock.Anything,
					mock.Anything,
					mock.Anything,
					mock.Anything,
					mock.Anything,
					mock.Anything,
				)
				clientsMock.API.AssertNotCalled(t, "CreateApp")
			} else if tc.expectedCreate {
				clientsMock.API.AssertCalled(
					t,
					"CreateApp",
					mock.Anything,
					mock.Anything,
					mock.Anything,
					mock.Anything,
				)
				clientsMock.API.AssertNotCalled(t, "UpdateApp")
			}
			for _, call := range clientsMock.API.Calls {
				args := call.Arguments
				switch call.Method {
				case "CreateApp":
					assert.Equal(t, tc.mockAuth.Token, args.Get(1))
					assert.Equal(t, tc.expectedManifest, args.Get(2))
				case "UpdateApp":
					assert.Equal(t, tc.mockAuth.Token, args.Get(1))
					assert.Equal(t, tc.mockApp.AppID, args.Get(2))
					assert.Equal(t, tc.expectedManifest, args.Get(3))
				}
			}
		})
	}
}

func TestValidateManifestOrgReady(t *testing.T) {
	orgReady := types.AppManifest{Settings: &types.AppSettings{OrgDeployEnabled: new(true)}}
	notOrgReady := types.AppManifest{Settings: &types.AppSettings{OrgDeployEnabled: new(false)}}
	unset := types.AppManifest{}
	orgAuth := types.SlackAuth{TeamID: "E123", IsEnterpriseInstall: true}
	workspaceAuth := types.SlackAuth{TeamID: "T123"}
	uninstalledOrgApp := types.App{AppID: "A123", TeamID: "E123", InstallStatus: types.AppStatusUninstalled}
	installedOrgApp := types.App{AppID: "A123", TeamID: "E123", InstallStatus: types.AppStatusInstalled}

	tests := map[string]struct {
		app      types.App
		auth     types.SlackAuth
		manifest types.AppManifest
		err      bool
	}{
		"new org app that is org ready": {
			app:      types.NewApp(),
			auth:     orgAuth,
			manifest: orgReady,
		},
		"new org app with org deploy disabled": {
			app:      types.NewApp(),
			auth:     orgAuth,
			manifest: notOrgReady,
			err:      true,
		},
		"new org app with org deploy unset": {
			app:      types.NewApp(),
			auth:     orgAuth,
			manifest: unset,
			err:      true,
		},
		"uninstalled org app with org deploy disabled": {
			app:      uninstalledOrgApp,
			auth:     orgAuth,
			manifest: notOrgReady,
			err:      true,
		},
		"installed org app with org deploy disabled": {
			app:      installedOrgApp,
			auth:     orgAuth,
			manifest: notOrgReady,
		},
		"new workspace app with org deploy unset": {
			app:      types.NewApp(),
			auth:     workspaceAuth,
			manifest: unset,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			err := validateManifestOrgReady(tc.app, tc.auth, tc.manifest)
			if tc.err {
				require.Error(t, err)
				assert.Equal(t, slackerror.ErrAppNotOrgReady, slackerror.ToSlackError(err).Code)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestValidateManifestForInstall(t *testing.T) {
	tests := map[string]struct {
		app         types.App
		manifest    types.AppManifest
		result      api.ValidateAppManifestResult
		err         error
		expectedErr string
		setup       func(cm *shared.ClientsMock)
		check       func(cm *shared.ClientsMock)
	}{
		"no errors or warnings for a nil response": {
			app:      types.App{AppID: "A123"},
			manifest: types.AppManifest{},
			result: api.ValidateAppManifestResult{
				Warnings: nil,
			},
			err: nil,
			setup: func(cm *shared.ClientsMock) {
				cm.AddDefaultMocks()
			},
			check: func(cm *shared.ClientsMock) {
				assert.NotContains(t, cm.GetCombinedOutput(), additionalManifestInfoNotice)
			},
		},
		"no errors or warnings for a valid manifest": {
			app:      types.App{AppID: "A123"},
			manifest: types.AppManifest{},
			result: api.ValidateAppManifestResult{
				Warnings: slackerror.Warnings{},
			},
			err: nil,
			setup: func(cm *shared.ClientsMock) {
				cm.AddDefaultMocks()
			},
			check: func(cm *shared.ClientsMock) {
				assert.NotContains(t, cm.GetCombinedOutput(), additionalManifestInfoNotice)
			},
		},
		"include manifest warnings when present": {
			app:      types.App{AppID: "A123"},
			manifest: types.AppManifest{},
			result: api.ValidateAppManifestResult{
				Warnings: slackerror.Warnings{
					slackerror.Warning{
						Code:    "invalid_manifest_field",
						Message: "Something isn't right with the manifest",
					},
				}},
			err: nil,
			setup: func(cm *shared.ClientsMock) {
				cm.AddDefaultMocks()
				cm.Config = &config.Config{ForceFlag: false} // force flag is not enabled
			},
			check: func(cm *shared.ClientsMock) {
				assert.Contains(t, cm.GetCombinedOutput(), additionalManifestInfoNotice)
			},
		},
		"don't include manifest warnings the --force flag is set": {
			app:      types.App{AppID: "A123"},
			manifest: types.AppManifest{},
			result: api.ValidateAppManifestResult{
				Warnings: slackerror.Warnings{
					slackerror.Warning{
						Code:    "breaking_change",
						Message: "You're going to break existing workflows",
					},
				}},
			err: nil,
			setup: func(cm *shared.ClientsMock) {
				cm.AddDefaultMocks()
				cm.Config = &config.Config{ForceFlag: true}
			},
			check: func(cm *shared.ClientsMock) {
				assert.NotContains(t, cm.GetCombinedOutput(), additionalManifestInfoNotice)
			},
		},
		"returns the validation error for a new app": {
			app:         types.App{},
			result:      api.ValidateAppManifestResult{},
			err:         slackerror.New("invalid_manifest"),
			expectedErr: "invalid_manifest",
			setup: func(cm *shared.ClientsMock) {
				cm.AddDefaultMocks()
			},
			check: func(cm *shared.ClientsMock) {},
		},
		"returns the validation error for an existing app": {
			app:         types.App{AppID: "A123"},
			result:      api.ValidateAppManifestResult{},
			err:         slackerror.New("invalid_manifest"),
			expectedErr: "invalid_manifest",
			setup: func(cm *shared.ClientsMock) {
				cm.AddDefaultMocks()
			},
			check: func(cm *shared.ClientsMock) {},
		},
		"suggests run --force for a datastore schema error on a dev app": {
			app:         types.App{AppID: "A123", IsDev: true},
			result:      api.ValidateAppManifestResult{},
			err:         slackerror.New("schema_compatibility_error"),
			expectedErr: "schema_compatibility_error",
			setup: func(cm *shared.ClientsMock) {
				cm.AddDefaultMocks()
				cm.Config = &config.Config{ForceFlag: false}
			},
			check: func(cm *shared.ClientsMock) {
				assert.Contains(t, cm.GetCombinedOutput(), "run --force")
			},
		},
		"suggests deploy --force for a datastore schema error on a deployed app": {
			app:         types.App{AppID: "A123"},
			result:      api.ValidateAppManifestResult{},
			err:         slackerror.New("schema_compatibility_error"),
			expectedErr: "schema_compatibility_error",
			setup: func(cm *shared.ClientsMock) {
				cm.AddDefaultMocks()
				cm.Config = &config.Config{ForceFlag: false}
			},
			check: func(cm *shared.ClientsMock) {
				assert.Contains(t, cm.GetCombinedOutput(), "deploy --force")
			},
		},
		"continues past a datastore schema error when the --force flag is set": {
			app:    types.App{AppID: "A123"},
			result: api.ValidateAppManifestResult{},
			err:    slackerror.New("schema_compatibility_error"),
			setup: func(cm *shared.ClientsMock) {
				cm.AddDefaultMocks()
				cm.Config = &config.Config{ForceFlag: true}
			},
			check: func(cm *shared.ClientsMock) {},
		},
		"cancels when the user declines a breaking change": {
			app: types.App{AppID: "A123"},
			result: api.ValidateAppManifestResult{
				Warnings: slackerror.Warnings{
					{Code: "breaking_change", Message: "You're going to break existing workflows"},
				},
			},
			expectedErr: "Cancelled due to user input",
			setup: func(cm *shared.ClientsMock) {
				cm.AddDefaultMocks()
				cm.IO.On("ConfirmPrompt", mock.Anything, "Confirm changes?", mock.Anything).Return(false, nil)
			},
			check: func(cm *shared.ClientsMock) {
				assert.Contains(t, cm.GetCombinedOutput(), "App install canceled.")
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			tc.setup(clientsMock)
			clientsMock.API.On("ValidateAppManifest", mock.Anything, mock.Anything, mock.Anything, tc.app.AppID).
				Return(tc.result, tc.err)
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())

			err := validateManifestForInstall(ctx, clients, "xoxe.xoxp-1-token", tc.app, tc.manifest)
			if tc.expectedErr != "" {
				assert.ErrorContains(t, err, tc.expectedErr)
			} else {
				assert.NoError(t, err)
			}

			tc.check(clientsMock)
		})
	}
}

func TestSetAppEnvironmentTokens(t *testing.T) {
	tests := map[string]struct {
		envAppToken       string
		envBotToken       string
		envUserToken      string
		result            api.DeveloperAppInstallResult
		expectedAppToken  string
		expectedBotToken  string
		expectedUserToken string
		expectedOutput    string
	}{
		"defaults to resulting tokens": {
			result: api.DeveloperAppInstallResult{
				APIAccessTokens: struct {
					Bot      string `json:"bot,omitempty"`
					AppLevel string `json:"app_level,omitempty"`
					User     string `json:"user,omitempty"`
				}{
					Bot:      "xoxb-1234",
					AppLevel: "xapp-1-wf",
					User:     "xoxp-5678",
				},
			},
			expectedBotToken:  "xoxb-1234",
			expectedAppToken:  "xapp-1-wf",
			expectedUserToken: "xoxp-5678",
		},
		"does not set user token without user scopes": {
			result: api.DeveloperAppInstallResult{
				APIAccessTokens: struct {
					Bot      string `json:"bot,omitempty"`
					AppLevel string `json:"app_level,omitempty"`
					User     string `json:"user,omitempty"`
				}{
					Bot:      "xoxb-1234",
					AppLevel: "xapp-1-wf",
				},
			},
			expectedBotToken: "xoxb-1234",
			expectedAppToken: "xapp-1-wf",
		},
		"does not override existing app token": {
			envAppToken: "xapp-2-custom",
			result: api.DeveloperAppInstallResult{
				APIAccessTokens: struct {
					Bot      string `json:"bot,omitempty"`
					AppLevel string `json:"app_level,omitempty"`
					User     string `json:"user,omitempty"`
				}{
					Bot:      "xoxb-0000",
					AppLevel: "xapp-1-wf",
				},
			},
			expectedBotToken: "xoxb-0000",
			expectedAppToken: "xapp-2-custom",
			expectedOutput:   "The app token differs from the set SLACK_APP_TOKEN environment variable",
		},
		"does not override existing bot token": {
			envBotToken: "xoxb-unique",
			result: api.DeveloperAppInstallResult{
				APIAccessTokens: struct {
					Bot      string `json:"bot,omitempty"`
					AppLevel string `json:"app_level,omitempty"`
					User     string `json:"user,omitempty"`
				}{
					Bot:      "xoxb-beep",
					AppLevel: "xapp-4-fn",
				},
			},
			expectedBotToken: "xoxb-unique",
			expectedAppToken: "xapp-4-fn",
			expectedOutput:   "The bot token differs from the set SLACK_BOT_TOKEN environment variable",
		},
		"does not override existing user token": {
			envUserToken: "xoxp-custom",
			result: api.DeveloperAppInstallResult{
				APIAccessTokens: struct {
					Bot      string `json:"bot,omitempty"`
					AppLevel string `json:"app_level,omitempty"`
					User     string `json:"user,omitempty"`
				}{
					Bot:      "xoxb-boop",
					AppLevel: "xapp-5-ui",
					User:     "xoxp-0000",
				},
			},
			expectedBotToken:  "xoxb-boop",
			expectedAppToken:  "xapp-5-ui",
			expectedUserToken: "xoxp-custom",
			expectedOutput:    "The user token differs from the set SLACK_USER_TOKEN environment variable",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.IO.AddDefaultMocks()
			if tc.envAppToken != "" {
				clientsMock.Os.On("Getenv", "SLACK_APP_TOKEN").Return(tc.envAppToken)
			}
			if tc.envBotToken != "" {
				clientsMock.Os.On("Getenv", "SLACK_BOT_TOKEN").Unset()
				clientsMock.Os.On("Getenv", "SLACK_BOT_TOKEN").Return(tc.envBotToken)
			}
			if tc.envUserToken != "" {
				clientsMock.Os.On("Getenv", "SLACK_USER_TOKEN").Return(tc.envUserToken)
			}
			clientsMock.Os.On("LookupEnv", "SLACK_APP_TOKEN").
				Return(tc.envAppToken, tc.envAppToken != "")
			clientsMock.Os.On("LookupEnv", "SLACK_BOT_TOKEN").
				Return(tc.envBotToken, tc.envBotToken != "")
			clientsMock.Os.On("LookupEnv", "SLACK_USER_TOKEN").
				Return(tc.envUserToken, tc.envUserToken != "")
			clientsMock.Os.On("Setenv", "SLACK_APP_TOKEN", mock.Anything).Return(nil)
			clientsMock.Os.On("Setenv", "SLACK_BOT_TOKEN", mock.Anything).Return(nil)
			clientsMock.Os.On("Setenv", "SLACK_USER_TOKEN", mock.Anything).Return(nil)
			output := &bytes.Buffer{}
			clientsMock.IO.Stdout.SetOutput(output)

			clients := shared.NewClientFactory(clientsMock.MockClientFactory())
			err := setAppEnvironmentTokens(ctx, clients, tc.result)
			assert.NoError(t, err)
			assert.Equal(t, tc.expectedAppToken, clients.Os.Getenv("SLACK_APP_TOKEN"))
			assert.Equal(t, tc.expectedBotToken, clients.Os.Getenv("SLACK_BOT_TOKEN"))
			if tc.expectedUserToken != "" {
				assert.Equal(t, tc.expectedUserToken, clients.Os.Getenv("SLACK_USER_TOKEN"))
			} else {
				clientsMock.Os.AssertNotCalled(t, "Setenv", "SLACK_USER_TOKEN", mock.Anything)
			}
			assert.Contains(t, output.String(), tc.expectedOutput)
		})
	}
}

func TestContinueDespiteWarning(t *testing.T) {
	tests := map[string]struct {
		warnings       slackerror.Warnings
		confirmPrompt  bool
		expectsPrompt  bool
		expectedResult bool
	}{
		"user confirms breaking change": {
			warnings: slackerror.Warnings{
				{Code: "breaking_change", Message: "something changed"},
			},
			confirmPrompt:  true,
			expectsPrompt:  true,
			expectedResult: true,
		},
		"user declines breaking change": {
			warnings: slackerror.Warnings{
				{Code: "breaking_change", Message: "something changed"},
			},
			confirmPrompt:  false,
			expectsPrompt:  true,
			expectedResult: false,
		},
		"non-breaking warning continues without prompt": {
			warnings: slackerror.Warnings{
				{Code: "some_warning", Message: "just a warning"},
			},
			expectsPrompt:  false,
			expectedResult: true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.IO.AddDefaultMocks()
			output := &bytes.Buffer{}
			clientsMock.IO.Stdout.SetOutput(output)
			stderr := &bytes.Buffer{}
			clientsMock.IO.Stderr.SetOutput(stderr)
			clientsMock.IO.On(
				"ConfirmPrompt",
				mock.Anything,
				"Confirm changes?",
				mock.Anything,
			).Return(tc.confirmPrompt, nil)
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())

			result, err := continueDespiteWarning(ctx, clients, tc.warnings)
			require.NoError(t, err)
			assert.Equal(t, tc.expectedResult, result)
			if !tc.expectsPrompt {
				clientsMock.IO.AssertNotCalled(t, "ConfirmPrompt", mock.Anything, "Confirm changes?", mock.Anything)
			}
		})
	}
}

func Test_resolveIconPath(t *testing.T) {
	tests := map[string]struct {
		envIconPath  string
		manifestIcon string
		setupFiles   func(t *testing.T, fs afero.Fs)
		expected     string
	}{
		"env var takes priority over manifest icon": {
			envIconPath:  "env-icon.png",
			manifestIcon: "manifest-icon.png",
			setupFiles: func(t *testing.T, fs afero.Fs) {
				require.NoError(t, afero.WriteFile(fs, "env-icon.png", []byte("img"), 0o644))
				require.NoError(t, afero.WriteFile(fs, "manifest-icon.png", []byte("img"), 0o644))
			},
			expected: "env-icon.png",
		},
		"env var takes priority over fallback": {
			envIconPath: "env-icon.png",
			setupFiles: func(t *testing.T, fs afero.Fs) {
				require.NoError(t, afero.WriteFile(fs, "env-icon.png", []byte("img"), 0o644))
				require.NoError(t, afero.WriteFile(fs, "assets/icon.png", []byte("img"), 0o644))
			},
			expected: "env-icon.png",
		},
		"manifest icon used when no env var": {
			manifestIcon: "manifest-icon.png",
			setupFiles: func(t *testing.T, fs afero.Fs) {
				require.NoError(t, afero.WriteFile(fs, "manifest-icon.png", []byte("img"), 0o644))
			},
			expected: "manifest-icon.png",
		},
		"falls back to assets/icon.png when no env var or manifest": {
			setupFiles: func(t *testing.T, fs afero.Fs) {
				require.NoError(t, afero.WriteFile(fs, "assets/icon.png", []byte("img"), 0o644))
			},
			expected: "assets/icon.png",
		},
		"falls back to icon.png in root when no assets": {
			setupFiles: func(t *testing.T, fs afero.Fs) {
				require.NoError(t, afero.WriteFile(fs, "icon.png", []byte("img"), 0o644))
			},
			expected: "icon.png",
		},
		"returns empty when no icon found": {
			setupFiles: func(t *testing.T, fs afero.Fs) {},
			expected:   "",
		},
		"env var file not found returns empty": {
			envIconPath:  "missing-icon.png",
			manifestIcon: "manifest-icon.png",
			setupFiles: func(t *testing.T, fs afero.Fs) {
				require.NoError(t, afero.WriteFile(fs, "manifest-icon.png", []byte("img"), 0o644))
			},
			expected: "",
		},
		"manifest icon file not found returns empty with warning": {
			manifestIcon: "missing-manifest-icon.png",
			setupFiles: func(t *testing.T, fs afero.Fs) {
				require.NoError(t, afero.WriteFile(fs, "assets/icon.png", []byte("img"), 0o644))
			},
			expected: "",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.AddDefaultMocks()
			clientsMock.Config.AppIconPathFlag = tc.envIconPath
			tc.setupFiles(t, clientsMock.Fs)
			output := &bytes.Buffer{}
			clientsMock.IO.Stdout.SetOutput(output)
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())

			result := resolveIconPath(ctx, clients, tc.manifestIcon)
			assert.Equal(t, filepath.FromSlash(tc.expected), result)
		})
	}
}

func Test_setAuthSessionContext(t *testing.T) {
	mockEnterpriseID := "E001"
	mockTeamID := "T001"
	mockUserID := "U001"

	tests := map[string]struct {
		authSession        api.AuthSession
		expectedEnterprise string
		expectedUser       string
	}{
		"sets the team, user, and enterprise IDs": {
			authSession: api.AuthSession{
				EnterpriseID: &mockEnterpriseID,
				TeamID:       &mockTeamID,
				UserID:       &mockUserID,
			},
			expectedEnterprise: mockEnterpriseID,
			expectedUser:       mockUserID,
		},
		"skips the user and enterprise IDs when the session has none": {
			authSession: api.AuthSession{
				TeamID: &mockTeamID,
			},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())
			auth := types.SlackAuth{TeamDomain: "sandbox"}

			ctx = setAuthSessionContext(ctx, clients, auth, tc.authSession)

			assert.Equal(t, mockTeamID, config.GetContextTeamID(ctx))
			assert.Equal(t, "sandbox", config.GetContextTeamDomain(ctx))
			assert.Equal(t, tc.expectedUser, config.GetContextUserID(ctx))
			assert.Equal(t, tc.expectedEnterprise, config.GetContextEnterpriseID(ctx))
			clientsMock.EventTracker.AssertCalled(t, "SetAuthTeamID", mockTeamID)
			if tc.expectedUser != "" {
				clientsMock.EventTracker.AssertCalled(t, "SetAuthUserID", tc.expectedUser)
			} else {
				clientsMock.EventTracker.AssertNotCalled(t, "SetAuthUserID", mock.Anything)
			}
			if tc.expectedEnterprise != "" {
				clientsMock.EventTracker.AssertCalled(t, "SetAuthEnterpriseID", tc.expectedEnterprise)
			} else {
				clientsMock.EventTracker.AssertNotCalled(t, "SetAuthEnterpriseID", mock.Anything)
			}
		})
	}
}

func Test_usesLocalManifest(t *testing.T) {
	tests := map[string]struct {
		manifestSource  config.ManifestSource
		flagSource      config.ManifestSource
		manifestCreates bool
		expected        bool
	}{
		"creating an app uses the local manifest": {
			manifestSource:  config.ManifestSourceRemote,
			flagSource:      config.ManifestSourceRemote,
			manifestCreates: true,
			expected:        true,
		},
		"local flag uses the local manifest over a remote project source": {
			manifestSource: config.ManifestSourceRemote,
			flagSource:     config.ManifestSourceLocal,
			expected:       true,
		},
		"remote flag uses the remote manifest over a local project source": {
			manifestSource: config.ManifestSourceLocal,
			flagSource:     config.ManifestSourceRemote,
			expected:       false,
		},
		"local project source uses the local manifest without a flag": {
			manifestSource: config.ManifestSourceLocal,
			expected:       true,
		},
		"remote project source uses the remote manifest without a flag": {
			manifestSource: config.ManifestSourceRemote,
			expected:       false,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.expected, usesLocalManifest(tc.manifestSource, tc.flagSource, tc.manifestCreates))
		})
	}
}
