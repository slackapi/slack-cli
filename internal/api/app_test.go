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
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/slackapi/slack-cli/internal/config"
	"github.com/slackapi/slack-cli/internal/iostreams"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/slackdeps"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func Test_Client_ConnectionsOpen(t *testing.T) {
	tests := map[string]struct {
		httpResponseJSON string
		wantErr          bool
		errMessage       string
		expectedURL      string
	}{
		"OK result": {
			httpResponseJSON: `{"ok":true,"url":"wss://example.com/ws"}`,
			expectedURL:      "wss://example.com/ws",
		},
		"Error result": {
			httpResponseJSON: `{"ok":false,"error":"token_revoked"}`,
			wantErr:          true,
			errMessage:       "token_revoked",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			c, teardown := NewFakeClient(t, FakeClientParams{
				ExpectedMethod: appConnectionsOpenMethod,
				Response:       tc.httpResponseJSON,
			})
			defer teardown()

			result, err := c.ConnectionsOpen(ctx, "token")
			if tc.wantErr {
				require.Error(t, err)
				require.Contains(t, err.Error(), tc.errMessage)
			} else {
				require.NoError(t, err)
				require.Equal(t, tc.expectedURL, result.URL)
			}
		})
	}
}

func TestClient_CreateApp_Ok(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())
	c, teardown := NewFakeClient(t, FakeClientParams{
		ExpectedMethod:  appManifestCreateMethod,
		ExpectedRequest: `{"manifest":{"display_information":{"name":"TestApp"}},"enable_distribution":true}`,
		Response:        `{"ok":true,"app_id":"A123"}`,
	})
	defer teardown()
	result, err := c.CreateApp(ctx, "token", types.AppManifest{
		DisplayInformation: types.DisplayInformation{
			Name: "TestApp",
		},
	}, /* enableDistribution= */ true)
	require.NoError(t, err)
	require.Equal(t, "A123", result.AppID)
}

func TestClient_CreateApp_CommonErrors(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())
	verifyCommonErrorCases(t, appManifestCreateMethod, func(c *Client) error {
		_, err := c.CreateApp(ctx, "token", types.AppManifest{}, false)
		return err
	})
}

func TestClient_ExportAppManifest_Ok(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())
	c, teardown := NewFakeClient(t, FakeClientParams{
		ExpectedMethod:  appManifestExportMethod,
		ExpectedRequest: `{"app_id":"A0123456789"}`,
		Response:        `{"ok":true,"manifest":{"display_information":{"name":"example"}}}`,
	})
	defer teardown()
	result, err := c.ExportAppManifest(ctx, "token", "A0123456789")
	require.NoError(t, err)
	require.Equal(t, "example", result.Manifest.DisplayInformation.Name)
}

func TestClient_ExportAppManifest_CommonErrors(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())
	verifyCommonErrorCases(t, appManifestExportMethod, func(c *Client) error {
		_, err := c.ExportAppManifest(ctx, "token", "A0000000001")
		return err
	})
}

func Test_Client_GetAppStatus(t *testing.T) {
	tests := map[string]struct {
		httpResponseJSON string
		wantErr          bool
		errMessage       string
	}{
		"OK result": {
			httpResponseJSON: `{"ok":true,"apps":[{"app_id":"A123","status":"installed"}]}`,
		},
		"Error result": {
			httpResponseJSON: `{"ok":false,"error":"invalid_app"}`,
			wantErr:          true,
			errMessage:       "invalid_app",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			c, teardown := NewFakeClient(t, FakeClientParams{
				ExpectedMethod: appStatusMethod,
				Response:       tc.httpResponseJSON,
			})
			defer teardown()

			result, err := c.GetAppStatus(ctx, "token", []string{"A123"}, "T123")
			if tc.wantErr {
				require.Error(t, err)
				require.Contains(t, err.Error(), tc.errMessage)
			} else {
				require.NoError(t, err)
				require.NotNil(t, result)
			}
		})
	}
}

func Test_Client_ListAppApprovalRequests(t *testing.T) {
	tests := map[string]struct {
		appID            string
		requestedTeams   []string
		expectedRequest  string
		httpResponseJSON string
		expectedRequests []AppsApprovalsRequest
		expectedErrors   []string
	}{
		"omits the requested teams when none are named": {
			appID:            "A1234",
			expectedRequest:  `{"app_id":"A1234"}`,
			httpResponseJSON: `{"ok":true,"requests":[]}`,
			expectedRequests: []AppsApprovalsRequest{},
		},
		"includes the requested teams of an organization": {
			appID:            "A1234",
			requestedTeams:   []string{"T1234", "T5678"},
			expectedRequest:  `{"app_id":"A1234","requested_teams":["T1234","T5678"]}`,
			httpResponseJSON: `{"ok":true,"requests":[]}`,
			expectedRequests: []AppsApprovalsRequest{},
		},
		"collects an open request that awaits review": {
			appID:            "A1234",
			expectedRequest:  `{"app_id":"A1234"}`,
			httpResponseJSON: `{"ok":true,"requests":[{"id":"Ar1234","team_id":"T1234","status":"pending","can_self_approve":false,"date_created":1787000000}]}`,
			expectedRequests: []AppsApprovalsRequest{
				{
					ID:          "Ar1234",
					TeamID:      "T1234",
					Status:      AppsApprovalsRequestStatusPending,
					DateCreated: 1787000000,
				},
			},
		},
		"collects a settled request of an organization and a workspace": {
			appID:            "A1234",
			expectedRequest:  `{"app_id":"A1234"}`,
			httpResponseJSON: `{"ok":true,"requests":[{"id":"Ar1234","team_id":"E1234","status":"cancelled","can_self_approve":true,"date_created":1787000000,"date_resolved":1787060000,"cancelled_by":"admin"},{"id":"Ar5678","team_id":"T5678","status":"denied","can_self_approve":false,"date_created":1787000000,"date_resolved":1787060000}]}`,
			expectedRequests: []AppsApprovalsRequest{
				{
					ID:             "Ar1234",
					TeamID:         "E1234",
					Status:         AppsApprovalsRequestStatusCancelled,
					CanSelfApprove: true,
					DateCreated:    1787000000,
					DateResolved:   1787060000,
					CancelledBy:    AppsApprovalsRequestCancelledByAdmin,
				},
				{
					ID:           "Ar5678",
					TeamID:       "T5678",
					Status:       AppsApprovalsRequestStatusDenied,
					DateCreated:  1787000000,
					DateResolved: 1787060000,
				},
			},
		},
		"errors when the app is not found": {
			appID:            "A0000",
			expectedRequest:  `{"app_id":"A0000"}`,
			httpResponseJSON: `{"ok":false,"error":"app_not_found"}`,
			expectedErrors:   []string{slackerror.ErrAppNotFound, "The app was not found"},
		},
		"errors when a team is outside of the organization": {
			appID:            "A1234",
			requestedTeams:   []string{"T0000"},
			expectedRequest:  `{"app_id":"A1234","requested_teams":["T0000"]}`,
			httpResponseJSON: `{"ok":false,"error":"restricted_action"}`,
			expectedErrors: []string{
				slackerror.ErrAPIRestrictedAction,
				"The requested action is not allowed for a specified team",
				"Check that each team belongs to the organization",
			},
		},
		"errors when the team cannot check requests": {
			appID:            "A1234",
			expectedRequest:  `{"app_id":"A1234"}`,
			httpResponseJSON: `{"ok":false,"error":"feature_not_enabled"}`,
			expectedErrors: []string{
				slackerror.ErrAPIFeatureNotEnabled,
				"This feature is not enabled for the team",
				"Reach out to an admin for additional information",
			},
		},
		"errors when more than fifty workspaces are searched": {
			appID:            "A1234",
			requestedTeams:   []string{"T0000"},
			expectedRequest:  `{"app_id":"A1234","requested_teams":["T0000"]}`,
			httpResponseJSON: `{"ok":false,"error":"invalid_arguments"}`,
			expectedErrors:   []string{slackerror.ErrInvalidArguments},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			c, teardown := NewFakeClient(t, FakeClientParams{
				ExpectedMethod:  appApprovalRequestListMethod,
				ExpectedRequest: tc.expectedRequest,
				Response:        tc.httpResponseJSON,
			})
			defer teardown()

			result, err := c.ListAppApprovalRequests(ctx, "token", tc.appID, tc.requestedTeams)
			if len(tc.expectedErrors) > 0 {
				require.Error(t, err)
				for _, expected := range tc.expectedErrors {
					require.Contains(t, err.Error(), expected)
				}
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.expectedRequests, result.Requests)
		})
	}
}

func Test_Client_ListAppApprovalRequests_CommonErrors(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())
	verifyCommonErrorCases(t, appApprovalRequestListMethod, func(c *Client) error {
		_, err := c.ListAppApprovalRequests(ctx, "token", "A1234", nil)
		return err
	})
}

func Test_Client_handleAppRequestPendingState(t *testing.T) {
	tests := map[string]struct {
		autoRequestAAA        bool
		cancelPromptResponse  bool
		cancelPromptErr       error
		requestPromptResponse bool
		cancelResponse        string
		expectedState         types.InstallState
		expectedCreateCalls   int
		expectedCancelCalls   int
		expectedErr           string
	}{
		"keeps the pending request when the developer does not cancel it": {
			cancelPromptResponse: false,
			expectedState:        types.InstallRequestPending,
		},
		"returns the error when the cancel prompt fails": {
			cancelPromptErr: slackerror.New(slackerror.ErrPrompt),
			expectedErr:     slackerror.ErrPrompt,
		},
		"cancels the request and sends a new one when requests are automatic": {
			autoRequestAAA:       true,
			cancelPromptResponse: true,
			cancelResponse:       `{"ok":true}`,
			expectedState:        types.InstallRequestPending,
			expectedCancelCalls:  1,
			expectedCreateCalls:  1,
		},
		"cancels the request without a new one when the developer declines": {
			cancelPromptResponse:  true,
			requestPromptResponse: false,
			cancelResponse:        `{"ok":true}`,
			expectedState:         types.InstallRequestCancelled,
			expectedCancelCalls:   1,
		},
		"returns the API error when the cancel request fails": {
			cancelPromptResponse: true,
			cancelResponse:       `{"ok":false,"error":"invalid_app_id"}`,
			expectedErr:          "invalid_app_id",
			expectedCancelCalls:  1,
		},
		"returns an error when the cancel response is not JSON": {
			cancelPromptResponse: true,
			cancelResponse:       `not json`,
			expectedErr:          errHTTPResponseInvalid.Code,
			expectedCancelCalls:  1,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			cancelCalls, createCalls := 0, 0
			handlerFunc := func(w http.ResponseWriter, r *http.Request) {
				switch {
				case strings.Contains(r.URL.Path, appApprovalRequestCancelMethod):
					cancelCalls++
					_, err := fmt.Fprintln(w, tc.cancelResponse)
					require.NoError(t, err)
				case strings.Contains(r.URL.Path, appApprovalRequestCreateMethod):
					createCalls++
					_, err := fmt.Fprintln(w, `{"ok":true}`)
					require.NoError(t, err)
				}
			}
			ts := httptest.NewServer(http.HandlerFunc(handlerFunc))
			defer ts.Close()
			iostreamMock := iostreams.NewIOStreamsMock(&config.Config{}, &slackdeps.FsMock{}, &slackdeps.OsMock{})
			iostreamMock.On("PrintDebug", mock.Anything, mock.Anything, mock.Anything).Return()
			iostreamMock.On("PrintTrace", mock.Anything, mock.Anything, mock.Anything).Return()
			iostreamMock.On("ConfirmPrompt", mock.Anything, "Cancel the current request to install this app?", mock.Anything).
				Return(tc.cancelPromptResponse, tc.cancelPromptErr)
			iostreamMock.On("ConfirmPrompt", mock.Anything, "Request approval to install this app?", mock.Anything).
				Return(tc.requestPromptResponse, nil)
			c := NewClient(&http.Client{}, ts.URL, iostreamMock)

			state, err := c.handleAppRequestPendingState(ctx, iostreamMock, slackerror.ErrAppApprovalRequestPending, "token", "A1234", "T1234", "", nil, "", tc.autoRequestAAA)
			if tc.expectedErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.expectedErr)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tc.expectedState, state)
			}
			assert.Equal(t, tc.expectedCancelCalls, cancelCalls)
			assert.Equal(t, tc.expectedCreateCalls, createCalls)
		})
	}
}

func TestClient_UpdateApp_OK(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())
	c, teardown := NewFakeClient(t, FakeClientParams{
		ExpectedMethod:  appManifestUpdateMethod,
		ExpectedRequest: `{"manifest":{"display_information":{"name":"TestApp"},"outgoing_domains":[]},"app_id":"A123","force_update":true,"consent_breaking_changes":true}`,
		Response:        `{"ok":true,"app_id":"A123"}`,
	})
	defer teardown()
	result, err := c.UpdateApp(ctx, "token", "A123", types.AppManifest{
		DisplayInformation: types.DisplayInformation{
			Name: "TestApp",
		},
		OutgoingDomains: &[]string{},
	},
		/* forceUpdate= */ true,
		/* continueWithBreakingChanges= */ true)
	require.NoError(t, err)
	require.Equal(t, "A123", result.AppID)
}

func TestClient_UpdateApp_CommonErrors(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())
	verifyCommonErrorCases(t, appManifestUpdateMethod, func(c *Client) error {
		_, err := c.UpdateApp(ctx, "token", "A123", types.AppManifest{},
			/* forceUpdate= */ true,
			/* continueWithBreakingChanges= */ true)
		return err
	})
}

func TestClient_UpdateApp_SchemaCompatibilityError(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())
	c, teardown := NewFakeClient(t, FakeClientParams{
		ExpectedMethod: appManifestUpdateMethod,
		Response:       `{"ok": false, "error": "err", "errors": [{"message": "schema_compatibility_error: Following datatstore(s) will be deleted after the deploy: tasks"}]}`,
	})
	defer teardown()
	_, err := c.UpdateApp(ctx, "token", "A123", types.AppManifest{},
		/* forceUpdate= */ true,
		/* continueWithBreakingChanges= */ true)
	require.Error(t, err)
	require.Contains(t, err.Error(), "schema_compatibility_error")
}

func Test_Client_UploadApp(t *testing.T) {
	tests := map[string]struct {
		response      string
		statusCode    int
		expectedError string
	}{
		"sends the app, runtime, and package file name": {
			response: `{"ok":true}`,
		},
		"returns the error from a response that is not ok": {
			response:      `{"ok":false,"error":"invalid_app_id"}`,
			expectedError: "invalid_app_id",
		},
		"returns an invalid response error for malformed json": {
			response:      `{`,
			expectedError: slackerror.ErrHTTPResponseInvalid,
		},
		"returns a request failed error when the server errors": {
			statusCode:    http.StatusInternalServerError,
			expectedError: slackerror.ErrHTTPRequestFailed,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			c, teardown := NewFakeClient(t, FakeClientParams{
				ExpectedMethod:  appUploadMethod,
				ExpectedRequest: `{"app_id":"A123","s3_key":"foo.tar.gz","runtime":"deno"}`,
				Response:        tc.response,
				StatusCode:      tc.statusCode,
			})
			defer teardown()
			err := c.UploadApp(ctx, "token", "deno", "A123", "foo.tar.gz")
			if tc.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.expectedError)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestClient_ValidateAppManifest(t *testing.T) {
	// Error Fixtures
	var errInvalidManifestCode = "invalid_manifest"
	var errInvalidManifestDesc = "Illegal bot scopes found"

	// Error detail illegal_bot_scopes
	var errInvalidManifestDetailIllegalBotScopes = slackerror.ErrorDetail{
		Code:    "illegal_bot_scopes",
		Message: "Illegal bot scopes found 'thisisnotascope'",
		Pointer: "/oauth_config/scopes/bot",
	}
	var errorDetails slackerror.ErrorDetails
	errorDetails = append(errorDetails, errInvalidManifestDetailIllegalBotScopes)

	// Error detail connector_not_installed
	var errInvalidManifestDetailConnectorNotInstalled = slackerror.ErrorDetail{
		Code:    slackerror.ErrConnectorNotInstalled,
		Message: "Function `post_random_gif` from `Giphy` found in step `0` of the Workflow references Workflow Steps that are not installed in the Workspace.",
		Pointer: "/workflows/post_random_gif/steps/0",
	}

	var errorDetails2 slackerror.ErrorDetails
	errorDetails2 = append(errorDetails2, errInvalidManifestDetailConnectorNotInstalled)

	// Warning Fixtures
	var breakingChangeWarning = slackerror.Warning{
		Code:    "breaking_change",
		Message: "Required properties removed: ['id'].",
		Pointer: "/events/incident_created",
	}

	var warnings slackerror.Warnings
	warnings = append(warnings, breakingChangeWarning)

	// Setup tests
	type args struct {
		token    string
		appID    string
		manifest types.AppManifest
	}
	tests := map[string]struct {
		httpResponseJSON string
		args             args
		want             ValidateAppManifestResult
		wantErr          bool
		wantErrVal       error
	}{
		"handles an ok error ": {
			httpResponseJSON: `{"ok": true, "errors":[]}`,
			want:             ValidateAppManifestResult{nil},
		},
		"returns an error and error details on invalid_manifest": {
			httpResponseJSON: fmt.Sprintf(
				`{"ok":false,"error":"%s","slack_cli_error_description":"%s","errors":[{"code":"%s","message":"%s","pointer":"%s"}]}`,
				errInvalidManifestCode,
				errInvalidManifestDesc,
				errInvalidManifestDetailIllegalBotScopes.Code,
				errInvalidManifestDetailIllegalBotScopes.Message,
				errInvalidManifestDetailIllegalBotScopes.Pointer,
			),
			want:       ValidateAppManifestResult{nil},
			wantErr:    true,
			wantErrVal: slackerror.NewAPIError(errInvalidManifestCode, errInvalidManifestDesc, errorDetails, appManifestValidateMethod),
		},
		"returns warning with breaking_change": {
			httpResponseJSON: fmt.Sprintf(
				`{"ok":true,"errors":[],"warnings":[{"code":"%s","message":"%s","pointer":"%s"}]}`,
				breakingChangeWarning.Code,
				breakingChangeWarning.Message,
				breakingChangeWarning.Pointer,
			),
			want: ValidateAppManifestResult{warnings},
		},
		// This shouldn't happen right now, but adding a test to make sure that if we start sending back warnings AND
		// errors nothing breaks and nothing unexpected happens - we should still return JUST the error and no warning
		"returns error on invalid_manifest and warnings with breaking_change": {
			httpResponseJSON: fmt.Sprintf(
				`{"ok":true,"error":"%s","slack_cli_error_description":"%s","errors":[{"code":"%s","message":"%s","pointer":"%s"}],"warnings":[{"code":"%s","message":"%s","pointer":"%s"}]}`,
				errInvalidManifestCode,
				errInvalidManifestDesc,
				errInvalidManifestDetailIllegalBotScopes.Code,
				errInvalidManifestDetailIllegalBotScopes.Message,
				errInvalidManifestDetailIllegalBotScopes.Pointer,
				breakingChangeWarning.Code,
				breakingChangeWarning.Message,
				breakingChangeWarning.Pointer,
			),
			want:       ValidateAppManifestResult{nil},
			wantErr:    true,
			wantErrVal: slackerror.NewAPIError(errInvalidManifestCode, errInvalidManifestDesc, errorDetails, appManifestValidateMethod),
		},
		"returns an error invalid_manifest when error detail is due to connector not being installed": {
			httpResponseJSON: fmt.Sprintf(
				`{"ok":false,"error":"%s","errors":[{"code":"%s","message":"%s","pointer":"%s"}]}`,
				errInvalidManifestCode,
				errInvalidManifestDetailConnectorNotInstalled.Code,
				errInvalidManifestDetailConnectorNotInstalled.Message,
				errInvalidManifestDetailConnectorNotInstalled.Pointer,
			),
			want:       ValidateAppManifestResult{nil},
			wantErr:    true,
			wantErrVal: slackerror.NewAPIError(errInvalidManifestCode, "", errorDetails2, appManifestValidateMethod),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			c, teardown := NewFakeClient(t, FakeClientParams{
				ExpectedMethod: appManifestValidateMethod,
				Response:       tc.httpResponseJSON,
			})
			defer teardown()

			got, err := c.ValidateAppManifest(ctx, tc.args.token, tc.args.manifest, tc.args.appID)
			if tc.wantErr {
				require.Error(t, err)
				require.Contains(t, err.Error(), tc.wantErrVal.Error())
				return
			}

			require.Equal(t, tc.want, got)
		})
	}
}

func TestClient_GetPresignedS3PostParams_Ok(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())
	c, teardown := NewFakeClient(t, FakeClientParams{
		ExpectedMethod:  appGeneratePresignedPostMethod,
		ExpectedRequest: `{"app_id":"A123"}`,
		Response:        `{"ok":true,"url":"example.com/upload","file_name":"foo.tar.gz","fields":{"X-Amz-Credential":"cred"}}`,
	})
	defer teardown()
	result, err := c.GetPresignedS3PostParams(ctx, "token", "A123")
	require.NoError(t, err)
	require.Equal(t, "foo.tar.gz", result.FileName)
	require.Equal(t, "example.com/upload", result.URL)
	require.Equal(t, "cred", result.Fields.AmzCredentials)
}

func TestClient_GetPresignedS3PostParams_CommonErrors(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())
	verifyCommonErrorCases(t, appGeneratePresignedPostMethod, func(c *Client) error {
		_, err := c.GetPresignedS3PostParams(ctx, "token", "A123")
		return err
	})
}

func TestClient_CertifiedAppInstall(t *testing.T) {
	tests := map[string]struct {
		mockAppID        string
		httpResponseJSON string
	}{
		"OK result": {
			mockAppID:        "A123",
			httpResponseJSON: `{"ok":true}`,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			c, teardown := NewFakeClient(t, FakeClientParams{
				ExpectedMethod:  appCertifiedInstallMethod,
				ExpectedRequest: fmt.Sprintf(`{"app_id":"%s"}`, tc.mockAppID),
				Response:        tc.httpResponseJSON,
			})
			defer teardown()

			// execute
			_, err := c.CertifiedAppInstall(ctx, "token", tc.mockAppID)

			// check
			require.NoError(t, err)
		})
	}
}

func TestClient_InstallApp(t *testing.T) {

	var setup = func(t *testing.T) (context.Context, *iostreams.IOStreamsMock) {
		// Mocks
		ctx := slackcontext.MockContext(t.Context())
		fsMock := slackdeps.NewFsMock()
		osMock := slackdeps.NewOsMock()
		osMock.AddDefaultMocks()
		config := config.NewConfig(fsMock, osMock)
		ioMock := iostreams.NewIOStreamsMock(config, fsMock, osMock)
		return ctx, ioMock
	}

	tests := map[string]struct {
		mockAppID        string
		httpResponseJSON string
		expectedErr      *slackerror.Error
	}{
		"OK result": {
			mockAppID:        "A123",
			httpResponseJSON: `{"ok":true}`,
		},
		"Error result": {
			mockAppID:        "A123",
			httpResponseJSON: `{"ok":false,"error":"invalid_app_id"}`,
			expectedErr:      slackerror.New(slackerror.ErrInvalidAppID),
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx, ioMock := setup(t)
			c, teardown := NewFakeClient(t, FakeClientParams{
				ExpectedMethod:  appDeveloperInstallMethod,
				ExpectedRequest: fmt.Sprintf(`{"app_id":"%s"}`, tc.mockAppID),
				Response:        tc.httpResponseJSON,
			})
			defer teardown()

			mockApp := types.App{
				AppID:      tc.mockAppID,
				TeamID:     "T123",
				TeamDomain: "mock",
			}
			// execute
			_, _, err := c.DeveloperAppInstall(ctx, ioMock, "token", mockApp, []string{}, []string{}, "", false)

			// check
			if tc.expectedErr != nil {
				assert.Equal(t, slackerror.ToSlackError(err).Code, tc.expectedErr.Code)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestClient_UninstallApp(t *testing.T) {
	tests := map[string]struct {
		httpResponseJSON string
		wantErr          bool
		errMessage       string
	}{
		"OK result": {
			httpResponseJSON: `{"ok":true}`,
		},
		"Error result": {
			httpResponseJSON: `{"ok":false,"error":"invalid_app_id"}`,
			wantErr:          true,
			errMessage:       "invalid_app_id",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			c, teardown := NewFakeClient(t, FakeClientParams{
				ExpectedMethod:  appDeveloperUninstallMethod,
				ExpectedRequest: `{"app_id":"A123","team_id":"T123"}`,
				Response:        tc.httpResponseJSON,
			})
			defer teardown()

			// execute
			err := c.UninstallApp(ctx, "token", "A123", "T123")

			// check
			if (err != nil) != tc.wantErr {
				t.Errorf("%s test error = %v, wantErr %v", name, err, tc.wantErr)
				return
			}
			if tc.wantErr {
				require.Contains(
					t,
					err.Error(),
					tc.errMessage,
					"test error contains invalid message",
				)
			}
		})
	}
}

func TestClient_DeleteApp(t *testing.T) {
	tests := map[string]struct {
		httpResponseJSON string
		wantErr          bool
		errMessage       string
	}{
		"OK result": {
			httpResponseJSON: `{"ok":true}`,
		},
		"Error result": {
			httpResponseJSON: `{"ok":false,"error":"invalid_app_id"}`,
			wantErr:          true,
			errMessage:       "invalid_app_id",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())

			c, teardown := NewFakeClient(t, FakeClientParams{
				ExpectedMethod:  appDeleteMethod,
				ExpectedRequest: `{"app_id":"A123"}`,
				Response:        tc.httpResponseJSON,
			})
			defer teardown()

			// execute
			err := c.DeleteApp(ctx, "token", "A123")

			// check
			if (err != nil) != tc.wantErr {
				t.Errorf("%s test error = %v, wantErr %v", name, err, tc.wantErr)
				return
			}
			if tc.wantErr {
				require.Contains(
					t,
					err.Error(),
					tc.errMessage,
					"test error contains invalid message",
				)
			}
		})
	}
}

func TestClient_DeveloperAppInstall_RequestAppApproval(t *testing.T) {
	tests := map[string]struct {
		app                 types.App
		orgGrantWorkspaceID string
		teamID              string
		requestJSON         string
		wantErr             bool
		errMessage          string
	}{
		`Standalone workspace, AAA is requested \
			(workspace ID passed into apps.approvals.requests.create)`: {
			app:                 types.App{AppID: "A1234", TeamID: "T1234"},
			orgGrantWorkspaceID: "",
			teamID:              "T1234",
			requestJSON:         `{"app":"A1234","reason":"This request has been automatically generated according to project environment settings.","team_id":"T1234"}`,
		},
		`User tried to install to a single workspace in an org, AAA is requested \
			(workspace ID passed into apps.approvals.requests.create)`: {
			app:                 types.App{AppID: "A1234", EnterpriseID: "E1234", TeamID: "E1234"},
			orgGrantWorkspaceID: "T1234",
			teamID:              "T1234",
			requestJSON:         `{"app":"A1234","reason":"This request has been automatically generated according to project environment settings.","team_id":"T1234"}`,
		},
		`User tried to install to all workspaces in an org, AAA is requested \
				(no team_id passed into apps.approvals.requests.create so it will default to creating a request for the auth team ie. the org)`: {
			app:                 types.App{AppID: "A1234", EnterpriseID: "E1234", TeamID: "E1234"},
			orgGrantWorkspaceID: "all",
			teamID:              "E1234",
			requestJSON:         `{"app":"A1234","reason":"This request has been automatically generated according to project environment settings."}`,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())

			// prepare
			handlerFunc := func(w http.ResponseWriter, r *http.Request) {

				if strings.Contains(r.URL.Path, appDeveloperInstallMethod) {
					result := fmt.Sprintf(
						`{"ok":false,"error":"%s","team_id":"%s"}`,
						slackerror.ErrAppApprovalRequestEligible,
						tc.teamID,
					)
					_, err := fmt.Fprintln(w, result)
					require.NoError(t, err)
				}

				if strings.Contains(r.URL.Path, appApprovalRequestCreateMethod) {
					expectedJSON := tc.requestJSON
					payload, err := io.ReadAll(r.Body)
					require.NoError(t, err)
					require.Equal(t, expectedJSON, string(payload))
					_, err = fmt.Fprintln(w, `{"ok":true}`)
					require.NoError(t, err)
				}
			}
			ts := httptest.NewServer(http.HandlerFunc(handlerFunc))
			defer ts.Close()
			c := NewClient(&http.Client{}, ts.URL, nil)

			iostreamMock := iostreams.NewIOStreamsMock(&config.Config{}, &slackdeps.FsMock{}, &slackdeps.OsMock{})
			iostreamMock.On("PrintTrace", mock.Anything, mock.Anything, mock.Anything).Return()

			// execute
			_, _, err := c.DeveloperAppInstall(ctx, iostreamMock, "token", tc.app, []string{}, []string{}, tc.orgGrantWorkspaceID, true)
			require.NoError(t, err)
		})
	}
}
