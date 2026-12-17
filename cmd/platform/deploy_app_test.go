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

package platform

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/slackapi/slack-cli/internal/api"
	"github.com/slackapi/slack-cli/internal/app"
	"github.com/slackapi/slack-cli/internal/config"
	"github.com/slackapi/slack-cli/internal/hooks"
	"github.com/slackapi/slack-cli/internal/runtime/deno"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func Test_Deploy(t *testing.T) {
	enterpriseID := "E123"
	userID := "U123"
	tests := map[string]struct {
		token               string
		app                 types.App
		session             api.AuthSession
		sessionErr          error
		manifestErr         error
		packageErr          error
		saveErr             error
		showTriggers        bool
		triggersErr         error
		skipLocalFs         bool
		expectedCode        string
		expectManifest      bool
		expectSaved         bool
		expectEnterpriseIDs bool
	}{
		"errors when no auth token is set": {
			app:          types.App{AppID: "A123"},
			expectedCode: slackerror.ErrAuthToken,
		},
		"errors when the app has not been created": {
			token:        "xoxp-123",
			app:          types.NewApp(),
			expectedCode: slackerror.ErrAppDeploy,
		},
		"errors when the auth session is not valid": {
			token:        "xoxp-123",
			app:          types.App{AppID: "A123"},
			sessionErr:   errors.New("invalid_auth"),
			expectedCode: slackerror.ErrSlackAuth,
		},
		"errors when the remote manifest cannot be read": {
			token:          "xoxp-123",
			app:            types.App{AppID: "A123"},
			manifestErr:    errors.New("app_not_found"),
			expectedCode:   slackerror.ErrAppManifestAccess,
			expectManifest: true,
		},
		"errors when the deployed app cannot be saved": {
			token:          "xoxp-123",
			app:            types.App{AppID: "A123", TeamID: "T123"},
			saveErr:        errors.New("permission denied"),
			expectedCode:   slackerror.ErrAppDeploy,
			expectManifest: true,
		},
		"errors when the triggers cannot be listed": {
			token:          "xoxp-123",
			app:            types.App{AppID: "A123", TeamID: "T123"},
			showTriggers:   true,
			triggersErr:    errors.New("internal_error"),
			expectedCode:   slackerror.ErrAppDeploy,
			expectManifest: true,
		},
		"deploys the app after checking for triggers": {
			token:          "xoxp-123",
			app:            types.App{AppID: "A123", TeamID: "T123"},
			showTriggers:   true,
			expectManifest: true,
			expectSaved:    true,
		},
		"errors when the app fails to deploy": {
			token:          "xoxp-123",
			app:            types.App{AppID: "A123"},
			packageErr:     errors.New("disk full"),
			expectedCode:   slackerror.ErrAppDeploy,
			expectManifest: true,
		},
		"deploys the app and saves it with the session enterprise and user": {
			token:               "xoxp-123",
			app:                 types.App{AppID: "A123", TeamID: "T123"},
			session:             api.AuthSession{EnterpriseID: &enterpriseID, UserID: &userID},
			expectManifest:      true,
			expectSaved:         true,
			expectEnterpriseIDs: true,
		},
		"deploys the app without saving it when local files are skipped": {
			token:          "xoxp-123",
			app:            types.App{AppID: "A123", TeamID: "T123"},
			skipLocalFs:    true,
			expectManifest: true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			if tc.token != "" {
				ctx = config.SetContextToken(ctx, tc.token)
			}
			clientsMock := shared.NewClientsMock()
			s3Params := api.GenerateS3PresignedPostResult{URL: "https://s3.example.com"}
			clientsMock.API.On("ValidateSession", mock.Anything, "xoxp-123").Return(tc.session, tc.sessionErr)
			clientsMock.API.On("GetPresignedS3PostParams", mock.Anything, "xoxp-123", "A123").Return(s3Params, nil)
			clientsMock.API.On("UploadPackageToS3", mock.Anything, mock.Anything, "A123", s3Params, mock.Anything).Return("package.zip", nil)
			clientsMock.API.On("UploadApp", mock.Anything, "xoxp-123", "deno", "A123", "package.zip").Return(nil)
			clientsMock.API.On("WorkflowsTriggersList", mock.Anything, "xoxp-123", mock.Anything).Return([]types.DeployedTrigger{}, "", tc.triggersErr)
			clientsMock.Auth.On("IsAPIHostSlackDev", mock.Anything).Return(false)
			clientsMock.Os.On("Glob", mock.Anything).Return([]string{}, nil)
			clientsMock.AddDefaultMocks()
			manifestMock := &app.ManifestMockObject{}
			manifestMock.On("GetManifestRemote", mock.Anything, "xoxp-123", "A123").Return(types.SlackYaml{}, tc.manifestErr)
			appClientMock := &app.AppClientMock{}
			appClientMock.On("SaveDeployed", mock.Anything, mock.Anything).Return(tc.saveErr)
			appClientMock.On("GetDeployed", mock.Anything, "T123").Return(types.App{}, nil)
			clients := shared.NewClientFactory(clientsMock.MockClientFactory(), func(cf *shared.ClientFactory) {
				cf.AppClient().Manifest = manifestMock
				cf.Runtime = deno.New()
				if tc.saveErr != nil {
					cf.AppClient().AppClientInterface = appClientMock
				}
			})
			if tc.skipLocalFs {
				clients.Config.TokenFlag = "xoxp-123"
				clients.Config.AppFlag = "A123"
			}
			originalPackageArchiveFunc := packageArchiveFunc
			packageArchiveFunc = func(_ context.Context, _ *shared.ClientFactory, _ string, _ string) (packageResult, error) {
				return packageResult{Filename: filepath.Join(t.TempDir(), "package.zip"), Size: 1000}, tc.packageErr
			}
			t.Cleanup(func() { packageArchiveFunc = originalPackageArchiveFunc })

			err := Deploy(ctx, clients, tc.showTriggers, tc.app)

			if tc.expectedCode != "" {
				require.Error(t, err)
				assert.Equal(t, tc.expectedCode, slackerror.ToSlackError(err).Code)
			} else {
				assert.NoError(t, err)
			}
			if tc.expectManifest {
				manifestMock.AssertCalled(t, "GetManifestRemote", mock.Anything, "xoxp-123", "A123")
			} else {
				manifestMock.AssertNotCalled(t, "GetManifestRemote", mock.Anything, mock.Anything, mock.Anything)
			}
			if tc.saveErr != nil {
				clientsMock.API.AssertCalled(t, "UploadApp", mock.Anything, "xoxp-123", "deno", "A123", "package.zip")
				appClientMock.AssertCalled(t, "SaveDeployed", mock.Anything, tc.app)
				assert.ErrorContains(t, err, tc.saveErr.Error())
			}
			if tc.triggersErr != nil {
				clientsMock.API.AssertNotCalled(t, "UploadApp", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
				assert.ErrorContains(t, err, tc.triggersErr.Error())
			}
			if tc.showTriggers {
				clientsMock.API.AssertCalled(t, "WorkflowsTriggersList", mock.Anything, "xoxp-123", api.TriggerListRequest{AppID: "A123", Limit: 4})
			} else {
				clientsMock.API.AssertNotCalled(t, "WorkflowsTriggersList", mock.Anything, mock.Anything, mock.Anything)
			}
			if tc.expectEnterpriseIDs {
				clientsMock.EventTracker.AssertCalled(t, "SetAuthEnterpriseID", enterpriseID)
				clientsMock.EventTracker.AssertCalled(t, "SetAuthUserID", userID)
			}
			saved, err := clients.AppClient().GetDeployed(ctx, "T123")
			require.NoError(t, err)
			if tc.expectSaved {
				assert.Equal(t, "A123", saved.AppID)
			} else {
				assert.Empty(t, saved.AppID)
			}
			if tc.expectEnterpriseIDs {
				assert.Equal(t, enterpriseID, saved.EnterpriseID)
			}
		})
	}
}

func Test_bundleArchive(t *testing.T) {
	tests := map[string]struct {
		files       map[string]string
		missingDir  bool
		expectedErr bool
	}{
		"zips each file with a path relative to the directory": {
			files: map[string]string{
				"manifest.json":    `{"name":"app"}`,
				"functions/run.js": "console.log('hi')",
			},
		},
		"an empty directory creates an empty archive": {
			files: map[string]string{},
		},
		"returns an error when the directory does not exist": {
			missingDir:  true,
			expectedErr: true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())
			dir := t.TempDir()
			for path, content := range tc.files {
				require.NoError(t, os.MkdirAll(filepath.Join(dir, filepath.Dir(path)), 0o755))
				require.NoError(t, os.WriteFile(filepath.Join(dir, path), []byte(content), 0o644))
			}
			if tc.missingDir {
				dir = filepath.Join(dir, "missing")
			}

			result, err := bundleArchive(ctx, clients, dir, "A123")
			if tc.expectedErr {
				assert.Error(t, err)
				assert.Equal(t, packageResult{}, result)
				return
			}
			require.NoError(t, err)
			t.Cleanup(func() { _ = os.Remove(result.Filename) })
			assert.Contains(t, filepath.Base(result.Filename), "slack-cli-package.A123.")
			info, err := os.Stat(result.Filename)
			require.NoError(t, err)
			assert.Equal(t, info.Size(), result.Size)

			reader, err := zip.OpenReader(result.Filename)
			require.NoError(t, err)
			defer reader.Close()
			actual := map[string]string{}
			for _, file := range reader.File {
				rc, err := file.Open()
				require.NoError(t, err)
				content, err := io.ReadAll(rc)
				require.NoError(t, err)
				require.NoError(t, rc.Close())
				actual[filepath.ToSlash(file.Name)] = string(content)
			}
			assert.Equal(t, tc.files, actual)
		})
	}
}

func Test_deployApp(t *testing.T) {
	tests := map[string]struct {
		app             types.App
		runtimeMissing  bool
		packageErr      error
		s3ParamsErr     error
		uploadS3Err     error
		uploadAppErr    error
		isSlackDev      bool
		expectedErr     string
		expectPackage   bool
		expectUploadApp bool
		expectVariable  bool
		expectedOutputs []string
	}{
		"errors when the app was not created": {
			app:         types.App{},
			expectedErr: "app was not created",
		},
		"errors when the project runtime is not supported": {
			app:            types.App{AppID: "A123"},
			runtimeMissing: true,
			expectedErr:    slackerror.ErrRuntimeNotSupported,
		},
		"errors when the project fails to package": {
			app:           types.App{AppID: "A123"},
			packageErr:    errors.New("disk full"),
			expectedErr:   "error packaging project: disk full",
			expectPackage: true,
		},
		"errors when the upload params cannot be generated": {
			app:           types.App{AppID: "A123"},
			s3ParamsErr:   errors.New("no params"),
			expectedErr:   "no params",
			expectPackage: true,
		},
		"errors when the package fails to upload": {
			app:           types.App{AppID: "A123"},
			uploadS3Err:   errors.New("no bucket"),
			expectedErr:   "no bucket",
			expectPackage: true,
		},
		"errors when the app fails to upload": {
			app:             types.App{AppID: "A123"},
			uploadAppErr:    errors.New("bad zip"),
			expectedErr:     "error uploading app: bad zip",
			expectPackage:   true,
			expectUploadApp: true,
		},
		"deploys the app and prints the success message": {
			app:             types.App{AppID: "A123"},
			expectPackage:   true,
			expectUploadApp: true,
			expectedOutputs: []string{"App packaged and ready to deploy", "Successfully deployed the app!"},
		},
		"sets the api url variable when deploying to a development host": {
			app:             types.App{AppID: "A123"},
			isSlackDev:      true,
			expectPackage:   true,
			expectUploadApp: true,
			expectVariable:  true,
			expectedOutputs: []string{"Successfully deployed the app!"},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			ctx = config.SetContextToken(ctx, "xoxp-123")
			clientsMock := shared.NewClientsMock()
			s3Params := api.GenerateS3PresignedPostResult{URL: "https://s3.example.com"}
			clientsMock.API.On("GetPresignedS3PostParams", mock.Anything, "xoxp-123", "A123").Return(s3Params, tc.s3ParamsErr)
			clientsMock.API.On("UploadPackageToS3", mock.Anything, mock.Anything, "A123", s3Params, mock.Anything).Return("package.zip", tc.uploadS3Err)
			clientsMock.API.On("UploadApp", mock.Anything, "xoxp-123", "deno", "A123", "package.zip").Return(tc.uploadAppErr)
			clientsMock.API.On("AddVariable", mock.Anything, "xoxp-123", "A123", "SLACK_API_URL", mock.Anything).Return(nil)
			clientsMock.Auth.On("IsAPIHostSlackDev", mock.Anything).Return(tc.isSlackDev)
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory(), func(cf *shared.ClientFactory) {
				if !tc.runtimeMissing {
					cf.Runtime = deno.New()
				}
			})
			clients.Config.APIHostResolved = "https://dev1234.slack.com"
			packaged := false
			originalPackageArchiveFunc := packageArchiveFunc
			packageArchiveFunc = func(_ context.Context, _ *shared.ClientFactory, _ string, appID string) (packageResult, error) {
				packaged = true
				assert.Equal(t, "A123", appID)
				return packageResult{Filename: filepath.Join(t.TempDir(), "package.zip"), Size: 1000}, tc.packageErr
			}
			t.Cleanup(func() { packageArchiveFunc = originalPackageArchiveFunc })

			err := deployApp(ctx, clients, tc.app, types.SlackYaml{}, api.AuthSession{})

			if tc.expectedErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.expectedErr)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tc.expectPackage, packaged)
			if tc.expectUploadApp {
				clientsMock.API.AssertCalled(t, "UploadApp", mock.Anything, "xoxp-123", "deno", "A123", "package.zip")
			} else {
				clientsMock.API.AssertNotCalled(t, "UploadApp", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			}
			if tc.expectVariable {
				clientsMock.API.AssertCalled(t, "AddVariable", mock.Anything, "xoxp-123", "A123", "SLACK_API_URL", "https://dev1234.slack.com/api/")
			} else {
				clientsMock.API.AssertNotCalled(t, "AddVariable", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			}
			for _, expected := range tc.expectedOutputs {
				assert.Contains(t, clientsMock.GetCombinedOutput(), expected)
			}
		})
	}
}

func Test_packageArchive(t *testing.T) {
	tests := map[string]struct {
		hookErr         error
		lookPathErr     error
		expectedCode    string
		expectedMessage string
	}{
		"returns an error when the package hook fails": {
			hookErr:         errors.New("bundle failed"),
			expectedMessage: "preparing the app package for deployment",
		},
		"returns an error when the runtime is not installed": {
			lookPathErr:  errors.New("not found"),
			expectedCode: slackerror.ErrDenoNotFound,
		},
		"packages a copy of the project into an archive": {},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.HookExecutor.On("Execute", mock.Anything, mock.Anything).Return("", tc.hookErr)
			clientsMock.Os.On("LookPath", "deno").Return("", tc.lookPathErr)
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory(), func(cf *shared.ClientFactory) {
				cf.Runtime = deno.New()
			})
			clients.Config.DomainAuthTokens = "token@example.com"
			projectDir := t.TempDir()

			result, err := packageArchive(ctx, clients, projectDir, "A123")

			clientsMock.HookExecutor.AssertCalled(t, "Execute", mock.Anything, mock.MatchedBy(func(opts hooks.HookExecOpts) bool {
				return opts.Args["source"] == projectDir && opts.Env["DENO_AUTH_TOKENS"] == "token@example.com"
			}))
			if tc.expectedCode != "" || tc.expectedMessage != "" {
				require.Error(t, err)
				slackErr := slackerror.ToSlackError(err)
				if tc.expectedCode != "" {
					assert.Equal(t, tc.expectedCode, slackErr.Code)
				}
				if tc.expectedMessage != "" {
					assert.Equal(t, tc.expectedMessage, slackErr.Message)
				}
				assert.Equal(t, packageResult{}, result)
				return
			}
			require.NoError(t, err)
			t.Cleanup(func() { _ = os.Remove(result.Filename) })
			assert.Contains(t, filepath.Base(result.Filename), "slack-cli-package.A123.")
			info, err := os.Stat(result.Filename)
			require.NoError(t, err)
			assert.Equal(t, info.Size(), result.Size)
		})
	}
}

func TestDeploySuccessText(t *testing.T) {
	tests := map[string]struct {
		app         types.App
		manifest    types.SlackYaml
		authSession api.AuthSession
		deployTime  string
		expected    []string
	}{
		"information from a workspace deploy is printed": {
			app: types.App{AppID: "A123"},
			manifest: types.SlackYaml{
				AppManifest: types.AppManifest{
					DisplayInformation: types.DisplayInformation{Name: "DeployerApp"},
				},
			},
			authSession: api.AuthSession{
				UserName: new("slackbot"),
				UserID:   new("USLACKBOT"),
				TeamName: new("speck"),
				TeamID:   new("T001"),
			},
			deployTime: "12.34",
			expected: []string{
				"DeployerApp deployed in 12.34",
				"Dashboard:  https://slacker.com/apps/A123",
				"App Owner:  slackbot (USLACKBOT)",
				"Workspace:  speck (T001)",
			},
		},
		"information from an enterprise deploy is printed": {
			app: types.App{AppID: "A999"},
			manifest: types.SlackYaml{
				AppManifest: types.AppManifest{
					DisplayInformation: types.DisplayInformation{Name: "Spackulen"},
				},
			},
			authSession: api.AuthSession{
				UserName:            new("stub"),
				UserID:              new("U111"),
				TeamName:            new("spack"),
				TeamID:              new("E002"),
				EnterpriseID:        new("E002"),
				IsEnterpriseInstall: new(bool(true)),
			},
			deployTime: "8.05",
			expected: []string{
				"Spackulen deployed in 8.05",
				"Dashboard   :  https://slacker.com/apps/A999",
				"App Owner   :  stub (U111)",
				"Organization:  spack (E002)",
			},
		},
		"a message is still displayed with missing info": {
			app:         types.App{},
			manifest:    types.SlackYaml{},
			authSession: api.AuthSession{},
			expected: []string{
				"Successfully deployed the app!",
			},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			clientsMock := shared.NewClientsMock()
			clientsMock.API.On("Host").Return("https://slacker.com")
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())

			output := deploySuccessText(clients, tc.app, tc.manifest, tc.authSession, tc.deployTime)
			for _, line := range tc.expected {
				assert.Contains(t, output, line)
			}
		})
	}
}
