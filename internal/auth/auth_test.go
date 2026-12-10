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

package auth

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/slackapi/slack-cli/internal/api"
	"github.com/slackapi/slack-cli/internal/app"
	"github.com/slackapi/slack-cli/internal/config"
	"github.com/slackapi/slack-cli/internal/iostreams"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/slackdeps"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/slackapi/slack-cli/internal/style"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func Test_AuthWithToken(t *testing.T) {
	os := slackdeps.NewOsMock()
	os.AddDefaultMocks()
	fs := slackdeps.NewFsMock()
	config := config.NewConfig(fs, os)

	tests := map[string]struct {
		token    string
		response string
		err      slackerror.Error
		expected types.SlackAuth
	}{
		"attempt to resolve the empty token": {
			token:    "",
			response: `{"ok":false,"error":"not_authed"}`,
			err:      slackerror.Error{Code: "not_authed"},
			expected: types.SlackAuth{},
		},
		"resolve the example authentication": {
			token:    "xoxp-example-010101",
			response: `{"ok":true,"url":"https://slundosip.slack.com","team":"slundos","user":"jartab","team_id":"T2244224488","user_id":"U6543210000","is_enterprise_install":false}`,
			err:      slackerror.Error{},
			expected: types.SlackAuth{
				Token:      "xoxp-example-010101",
				TeamDomain: "slundosip",
				TeamID:     "T2244224488",
				UserID:     "U6543210000",
			},
		},
		"resolve an enterprise authentication": {
			token:    "xoxp-enterpriser-44",
			response: `{"ok":true,"url":"https://starship.slack.com","team":"starship","user":"treker","team_id":"T23","user_id":"U9000","enterprise_id":"E99","is_enterprise_install":true}`,
			err:      slackerror.Error{},
			expected: types.SlackAuth{
				Token:               "xoxp-enterpriser-44",
				TeamDomain:          "starship",
				TeamID:              "T23",
				UserID:              "U9000",
				EnterpriseID:        "E99",
				IsEnterpriseInstall: true,
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			apic, teardown := api.NewFakeClient(t, api.FakeClientParams{
				ExpectedMethod:  "auth.test",
				ExpectedRequest: fmt.Sprintf("token=%s", tc.token),
				Response:        tc.response,
			})
			defer teardown()
			appc := app.NewClient(apic, config, fs, os)
			fsMock := slackdeps.NewFsMock()
			osMock := slackdeps.NewOsMock()
			osMock.AddDefaultMocks()
			ioMock := iostreams.NewIOStreamsMock(config, fsMock, osMock)
			ioMock.AddDefaultMocks()
			c := NewClient(apic, appc, config, ioMock, fs)

			auth, err := c.AuthWithToken(ctx, tc.token)
			auth.LastUpdated = time.Time{} // ignore time for this test

			if tc.err.Code != "" {
				assert.Error(t, err, slackerror.New(slackerror.ErrNotAuthed))
				assert.Equal(t, tc.expected, auth)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tc.expected, auth)
			}
		})
	}
}

func Test_AuthGettersAndSetters(t *testing.T) {
	// Mock auth
	authMockA := types.SlackAuth{
		Token:      "xoxe-xoxp-",
		TeamDomain: "aaa",
		TeamID:     "T123456789A",
		UserID:     "Uxxxx",
	}
	authMockB := types.SlackAuth{
		Token:      "xoxe-xoxp-",
		TeamDomain: "bbb",
		TeamID:     "T123456789B",
		UserID:     "Uxxxx",
	}

	fakeAuths := []types.SlackAuth{
		authMockA,
		authMockB,
	}

	var setup = func(t *testing.T) (context.Context, *Client) {
		// Mocks
		ctx := slackcontext.MockContext(t.Context())
		fsMock := slackdeps.NewFsMock()
		osMock := slackdeps.NewOsMock()
		osMock.AddDefaultMocks()
		config := config.NewConfig(fsMock, osMock)
		ioMock := iostreams.NewIOStreamsMock(config, fsMock, osMock)
		ioMock.AddDefaultMocks()
		authClient := NewClient(nil, nil, config, ioMock, fsMock)

		// Set up fake auths
		for _, auth := range fakeAuths {
			_, _, err := authClient.SetAuth(ctx, auth)
			require.NoError(t, err)
		}

		return ctx, authClient
	}
	t.Run("SetAuth properly sets auths and getters return expected values", func(t *testing.T) {
		ctx, authClient := setup(t)

		// Should be able to retrieve auths
		allAuthsMap, err := authClient.auths(ctx)
		require.NoError(t, err)
		require.Equal(t, 2, len(allAuthsMap))

		// Should be able to retrieve auths as a slice
		allAuths, err := authClient.auths(ctx)
		require.NoError(t, err)
		require.Equal(t, 2, len(allAuths))

		// Should be able to find each auth from the auths map
		_, authAExists := allAuthsMap[authMockA.TeamID]
		require.True(t, authAExists)

		// Should be able to find each auth from the auths map
		_, authBExists := allAuthsMap[authMockB.TeamID]
		require.True(t, authBExists)

		// Should be able to find each auth via teamDomain
		authMockARes, err := authClient.AuthWithTeamID(ctx, authMockA.TeamID)
		require.NoError(t, err)
		require.Equal(t, authMockA.TeamID, authMockARes.TeamID)

		// Should be able to find each auth via teamDomain
		authMockBRes, err := authClient.AuthWithTeamID(ctx, authMockB.TeamID)
		require.NoError(t, err)
		require.Equal(t, authMockB.TeamID, authMockBRes.TeamID)

		// Should be able to find each  via team ID
		authMockARes, err = authClient.AuthWithTeamID(ctx, authMockA.TeamID)
		require.NoError(t, err)
		require.Equal(t, authMockA.TeamDomain, authMockARes.TeamDomain)

		// Should be able to find each auth via team ID
		authMockBRes, err = authClient.AuthWithTeamID(ctx, authMockB.TeamID)
		require.NoError(t, err)
		require.Equal(t, authMockB.TeamDomain, authMockBRes.TeamDomain)
	})

	t.Run("DeleteAuth properly deletes an auth", func(t *testing.T) {
		ctx, authClient := setup(t)

		// Should be able to retrieve auths
		allAuths, err := authClient.Auths(ctx)
		require.NoError(t, err)
		require.Equal(t, 2, len(allAuths))

		// Should be able to delete a single auth
		authToDelete := allAuths[0]
		deletedAuth, err := authClient.DeleteAuth(ctx, authToDelete)
		require.NoError(t, err)
		updatedAuths, _ := authClient.auths(ctx)
		require.Equal(t, 1, len(updatedAuths))

		// deletedAuth should not be findable anymore
		_, err = authClient.AuthWithTeamID(ctx, deletedAuth.TeamID)
		require.Error(t, err)
	})

	t.Run("invalid JSON is caught with a meaningful error", func(t *testing.T) {
		ctx, authClient := setup(t)
		dir, err := authClient.config.SystemConfig.SlackConfigDir(ctx)
		require.NoError(t, err)
		path := filepath.Join(dir, credentialsFileName)
		err = afero.WriteFile(authClient.fs, path, []byte("{"), 0o600)
		require.NoError(t, err)
		_, err = authClient.auths(ctx)
		require.Error(t, err)
		assert.Equal(t, err.(*slackerror.Error).Code, slackerror.ErrUnableToParseJSON)
	})

	// A zero-byte or whitespace-only credentials.json (e.g. from a truncated
	// write after a prior process interrupt) should be treated as empty state
	// rather than a parse error, otherwise every CLI invocation would log
	// ErrUnableToParseJSON in a hot loop.
	t.Run("empty credentials file returns empty auth state, not a parse error", func(t *testing.T) {
		cases := map[string]string{
			"zero-byte file":       "",
			"whitespace-only file": "  \n\t\n",
		}
		for name, contents := range cases {
			t.Run(name, func(t *testing.T) {
				ctx, authClient := setup(t)
				dir, err := authClient.config.SystemConfig.SlackConfigDir(ctx)
				require.NoError(t, err)
				path := filepath.Join(dir, credentialsFileName)
				err = afero.WriteFile(authClient.fs, path, []byte(contents), 0o600)
				require.NoError(t, err)
				got, err := authClient.auths(ctx)
				require.NoError(t, err)
				require.Empty(t, got)
			})
		}
	})
}

func Test_AuthsRotation(t *testing.T) {
	// Setup tests
	var setup = func(t *testing.T) (context.Context, *Client) {
		ctx := slackcontext.MockContext(t.Context())
		fsMock := slackdeps.NewFsMock()
		osMock := slackdeps.NewOsMock()
		osMock.AddDefaultMocks()
		config := config.NewConfig(fsMock, osMock)
		ioMock := iostreams.NewIOStreamsMock(config, fsMock, osMock)
		ioMock.AddDefaultMocks()
		authClient := NewClient(nil, nil, config, ioMock, fsMock)
		return ctx, authClient
	}

	t.Run("no rotation needed for any of the auths", func(t *testing.T) {
		// Setup
		ctx, authClient := setup(t)
		timeNow := int(time.Now().Unix())
		oneHourLater := timeNow + 60*60

		// Fixtures
		_defaultDevAPIClientHost := defaultDevAPIClientHost
		_defaultProdAPIClientHost := defaultProdAPIClientHost
		authATeamDomain := "workspace-a"
		authATeamID := "T123456789A"
		authBTeamDomain := "workspace-b"
		authBTeamID := "T123456789B"
		authA := types.SlackAuth{
			APIHost:    &_defaultProdAPIClientHost,
			ExpiresAt:  oneHourLater,
			TeamDomain: authATeamDomain,
			TeamID:     authATeamID,
		}
		authB := types.SlackAuth{
			APIHost:    &_defaultDevAPIClientHost,
			ExpiresAt:  oneHourLater,
			TeamDomain: authBTeamDomain,
			TeamID:     authBTeamID,
		}
		auths := types.AuthByTeamDomain{
			authATeamDomain: authA,
			authBTeamDomain: authB,
		}
		_, err := authClient.setAuths(ctx, auths)
		if err != nil {
			require.Fail(t, "should not return error when saving auths")
		}

		// setup api client
		authClient.api = api.NewClient(&http.Client{}, defaultProdAPIClientHost, authClient.io)

		// call the function
		updatedAuths, err := authClient.auths(ctx)

		// Assertions
		require.Equal(t, authA, updatedAuths[authATeamID], "should return the same auth")
		require.Equal(t, authB, updatedAuths[authBTeamID], "should return the same auth")
		require.NoError(t, err, "Should not return an error when the contents of credentials are valid")
	})

	t.Run("token rotation needed for at least one of the auths", func(t *testing.T) {
		// Setup
		ctx, authClient := setup(t)
		timeNow := int(time.Now().Unix())
		oneHourLater := timeNow + 60*60
		fiveMinutesAgo := timeNow - 60*5

		// setup a fake api client since we don't want to make actual api calls
		mockAPIClient, teardown := api.NewFakeClient(t, api.FakeClientParams{
			ExpectedMethod:  "tooling.tokens.rotate",
			ExpectedRequest: `refresh_token=valid-refresh-token`,
			Response:        fmt.Sprintf(`{"ok":true,"token": "new-token", "exp": %d, "refresh_token": "new-valid-refresh-token"}`, oneHourLater),
		})
		defer teardown()

		authClient.api = mockAPIClient
		fakeAPIHost := mockAPIClient.Host()

		// Fixtures
		_defaultProdAPIClientHost := defaultProdAPIClientHost
		authATeamDomain := "workspace-a"
		authATeamID := "T123456789A"
		authBTeamDomain := "workspace-b"
		authBTeamID := "T123456789B"

		workspaceAuthA := types.SlackAuth{
			APIHost:    &_defaultProdAPIClientHost,
			Token:      "goodToken",
			ExpiresAt:  oneHourLater,
			TeamDomain: authATeamDomain,
			TeamID:     authATeamID,
		}

		// use the fake api host as the API host so that we don't end up making actual api calls
		workspaceAuthB := types.SlackAuth{
			APIHost:      &fakeAPIHost,
			Token:        "expiredToken",
			RefreshToken: "valid-refresh-token",
			ExpiresAt:    fiveMinutesAgo,
			TeamDomain:   authBTeamDomain,
			TeamID:       authBTeamID,
		}

		auths := types.AuthByTeamDomain{
			authATeamDomain: workspaceAuthA,
			authBTeamDomain: workspaceAuthB,
		}
		_, err := authClient.setAuths(ctx, auths)
		if err != nil {
			require.Fail(t, "should not return error when saving auths")
		}
		apiHostBefore := authClient.api.Host()     // track the api host before we call User Auths
		updatedAuths, err := authClient.auths(ctx) // call the function
		apiHostAfter := authClient.api.Host()      // track the api host after the function runs.

		expectedWorkspaceAuthB := types.SlackAuth{APIHost: &fakeAPIHost, Token: "new-token", RefreshToken: "new-valid-refresh-token", ExpiresAt: oneHourLater}

		// Assertions
		require.Equal(t, workspaceAuthA, updatedAuths[authATeamID], "should return the same auth")
		require.Equal(t, expectedWorkspaceAuthB.Token, updatedAuths[authBTeamID].Token, "should return the renewed auth")
		require.Equal(t, expectedWorkspaceAuthB.RefreshToken, updatedAuths[authBTeamID].RefreshToken, "should return the renewed auth")
		require.Equal(t, expectedWorkspaceAuthB.ExpiresAt, updatedAuths[authBTeamID].ExpiresAt, "should return the renewed auth")
		require.Equal(t, apiHostBefore, apiHostAfter, "api host before and after should be the same")
		require.NoError(t, err, "Should not return an error when the contents of credentials are valid")
	})

	t.Run("token rotation returns an error", func(t *testing.T) {
		// Setup
		ctx, authClient := setup(t)
		timeNow := int(time.Now().Unix())
		oneHourLater := timeNow + 60*60
		fiveMinutesAgo := timeNow - 60*5

		// setup a fake api client since we don't want to make actual api calls
		mockAPIClient, teardown := api.NewFakeClient(t, api.FakeClientParams{
			ExpectedMethod:  "tooling.tokens.rotate",
			ExpectedRequest: `refresh_token=valid-refresh-token`,
			Response:        `{"ok":false,"error": "invalid_auth"}`,
		})
		defer teardown()

		authClient.api = mockAPIClient
		fakeAPIHost := mockAPIClient.Host()

		// Fixtures
		_defaultProdAPIClientHost := defaultProdAPIClientHost
		authATeamDomain := "workspace-a"
		authATeamID := "T123456789A"
		authBTeamDomain := "workspace-b"
		authBTeamID := "T123456789B"

		workspaceAuthA := types.SlackAuth{
			APIHost:    &_defaultProdAPIClientHost,
			Token:      "goodToken",
			ExpiresAt:  oneHourLater,
			TeamDomain: authATeamDomain,
			TeamID:     authATeamID,
		}

		// use the fake api host as the API host so that we don't end up making actual api calls
		workspaceAuthB := types.SlackAuth{
			APIHost:      &fakeAPIHost,
			Token:        "expiredToken",
			RefreshToken: "valid-refresh-token",
			ExpiresAt:    fiveMinutesAgo,
			TeamDomain:   authBTeamDomain,
			TeamID:       authBTeamID,
		}

		auths := types.AuthByTeamDomain{
			authATeamID: workspaceAuthA,
			authBTeamID: workspaceAuthB,
		}
		_, err := authClient.setAuths(ctx, auths)
		if err != nil {
			require.Fail(t, "should not return error when saving auths")
		}

		apiHostBefore := authClient.api.Host()     // track the api host before we call User Auths
		updatedAuths, err := authClient.auths(ctx) // call the function
		apiHostAfter := authClient.api.Host()      // track the api host after the function runs.

		// Assertions
		require.Equal(t, workspaceAuthA, updatedAuths[authATeamID], "should return the same auth")
		require.Equal(t, apiHostBefore, apiHostAfter, "api host before and after should be the same")

		// because the token rotation results in an error we expect the old stuff back
		require.Equal(t, workspaceAuthB, updatedAuths[authBTeamID], "should return the same auth")

		require.Equal(t, len(auths), len(updatedAuths), "we expect the same number of auths even if token rotation failed for one")
		require.NoError(t, err, "Should not return an error when the contents of credentials are valid")
	})

	t.Run("token rotation with an invalid refresh token removes the refresh token", func(t *testing.T) {
		ctx, authClient := setup(t)
		fiveMinutesAgo := int(time.Now().Unix()) - 60*5
		apiMock := &api.APIMock{}
		apiMock.AddDefaultMocks()
		apiMock.On("SetHost", mock.Anything)
		apiMock.On("RotateToken", mock.Anything, mock.Anything).
			Return(api.RotateTokenResult{}, slackerror.NewAPIError(slackerror.ErrInvalidRefreshToken, "", nil, "tooling.tokens.rotate"))
		authClient.api = apiMock
		expiredAuth := types.SlackAuth{
			Token:        "expiredToken",
			RefreshToken: "dead-refresh-token",
			ExpiresAt:    fiveMinutesAgo,
			TeamDomain:   "workspace-a",
			TeamID:       "T123456789A",
		}
		_, err := authClient.setAuths(ctx, types.AuthByTeamDomain{expiredAuth.TeamID: expiredAuth})
		require.NoError(t, err)

		updatedAuths, err := authClient.auths(ctx)
		require.NoError(t, err)
		assert.Empty(t, updatedAuths[expiredAuth.TeamID].RefreshToken)
		assert.Equal(t, expiredAuth.Token, updatedAuths[expiredAuth.TeamID].Token)
		authClient.io.(*iostreams.IOStreamsMock).AssertCalled(t, "PrintWarning", mock.Anything, mock.Anything, mock.Anything)

		// A new process reads the saved credentials without attempting rotation
		authClient.rotationAttempted = map[string]bool{}
		updatedAuths, err = authClient.auths(ctx)
		require.NoError(t, err)
		assert.Empty(t, updatedAuths[expiredAuth.TeamID].RefreshToken)
		apiMock.AssertNumberOfCalls(t, "RotateToken", 1)
	})

	t.Run("token rotation with a transient error is attempted once per process", func(t *testing.T) {
		ctx, authClient := setup(t)
		fiveMinutesAgo := int(time.Now().Unix()) - 60*5
		apiMock := &api.APIMock{}
		apiMock.AddDefaultMocks()
		apiMock.On("SetHost", mock.Anything)
		apiMock.On("RotateToken", mock.Anything, mock.Anything).
			Return(api.RotateTokenResult{}, slackerror.NewAPIError(slackerror.ErrInternal, "", nil, "tooling.tokens.rotate"))
		authClient.api = apiMock
		expiredAuth := types.SlackAuth{
			Token:        "expiredToken",
			RefreshToken: "valid-refresh-token",
			ExpiresAt:    fiveMinutesAgo,
			TeamDomain:   "workspace-a",
			TeamID:       "T123456789A",
		}
		_, err := authClient.setAuths(ctx, types.AuthByTeamDomain{expiredAuth.TeamID: expiredAuth})
		require.NoError(t, err)

		for range 3 {
			updatedAuths, err := authClient.auths(ctx)
			require.NoError(t, err)
			assert.Equal(t, expiredAuth, updatedAuths[expiredAuth.TeamID])
		}
		apiMock.AssertNumberOfCalls(t, "RotateToken", 1)
		apiMock.AssertCalled(t, "SetHost", "https://slack.com")
	})
}

func Test_Auths(t *testing.T) {
	var setup = func(t *testing.T) (context.Context, *Client) {
		ctx := slackcontext.MockContext(t.Context())
		fsMock := slackdeps.NewFsMock()
		osMock := slackdeps.NewOsMock()
		osMock.AddDefaultMocks()
		config := config.NewConfig(fsMock, osMock)
		ioMock := iostreams.NewIOStreamsMock(config, fsMock, osMock)
		ioMock.AddDefaultMocks()
		authClient := NewClient(nil, nil, config, ioMock, fsMock)
		return ctx, authClient
	}

	t.Run("Should return Auths as a slice", func(t *testing.T) {
		// Setup
		ctx, authClient := setup(t)
		timeNow := int(time.Now().Unix())
		oneHourLater := timeNow + 60*60

		// Fixtures
		_defaultDevAPIClientHost := defaultDevAPIClientHost
		_defaultProdAPIClientHost := defaultProdAPIClientHost
		authATeamDomain := "workspace-a"
		authATeamID := "T123456789A"
		authBTeamDomain := "workspace-b"
		authBTeamID := "T123456789B"
		authA := types.SlackAuth{
			APIHost:    &_defaultProdAPIClientHost,
			ExpiresAt:  oneHourLater,
			TeamDomain: authATeamDomain,
			TeamID:     authATeamID,
		}
		authB := types.SlackAuth{
			APIHost:    &_defaultDevAPIClientHost,
			ExpiresAt:  oneHourLater,
			TeamDomain: authBTeamDomain,
			TeamID:     authBTeamID,
		}
		auths := types.AuthByTeamDomain{
			authATeamDomain: authA,
			authBTeamDomain: authB,
		}
		_, err := authClient.setAuths(ctx, auths)
		if err != nil {
			require.Fail(t, "should not return error when saving auths")
		}

		// setup api client
		authClient.api = api.NewClient(&http.Client{}, defaultProdAPIClientHost, authClient.io)

		// call the function
		updatedAuths, err := authClient.Auths(ctx)

		require.NoError(t, err)
		require.Equal(t, 2, len(updatedAuths))
	})
}

func Test_RefreshAuth(t *testing.T) {
	fiveMinutesAgo := int(time.Now().Unix()) - 60*5
	oneHourLater := int(time.Now().Unix()) + 60*60
	expiringAuth := types.SlackAuth{
		Token:        "xoxp-expiring",
		RefreshToken: "xoxe-expiring",
		ExpiresAt:    fiveMinutesAgo,
		TeamDomain:   "workspace-a",
		TeamID:       "T123456789A",
		UserID:       "U123456789A",
	}
	otherExpiringAuth := types.SlackAuth{
		Token:        "xoxp-other",
		RefreshToken: "xoxe-other",
		ExpiresAt:    fiveMinutesAgo,
		TeamDomain:   "workspace-b",
		TeamID:       "T123456789B",
		UserID:       "U123456789B",
	}
	validAuth := types.SlackAuth{
		Token:        "xoxp-valid",
		RefreshToken: "xoxe-valid",
		ExpiresAt:    oneHourLater,
		TeamDomain:   "workspace-a",
		TeamID:       "T123456789A",
		UserID:       "U123456789A",
	}
	rotatedAuth := expiringAuth
	rotatedAuth.Token = "xoxp-rotated"
	rotatedAuth.RefreshToken = "xoxe-rotated"
	rotatedAuth.ExpiresAt = oneHourLater
	deadAuth := expiringAuth
	deadAuth.RefreshToken = ""
	tests := map[string]struct {
		credentials    string
		savedAuths     types.AuthByTeamDomain
		teamID         string
		userID         string
		rotateResult   api.RotateTokenResult
		rotateErr      error
		expectedAuth   types.SlackAuth
		expectedError  string
		expectedSaved  types.AuthByTeamDomain
		expectedRotate int
	}{
		"rotates only the matching login when other logins are close to expiring": {
			savedAuths: types.AuthByTeamDomain{
				expiringAuth.TeamID:      expiringAuth,
				otherExpiringAuth.TeamID: otherExpiringAuth,
			},
			teamID:         expiringAuth.TeamID,
			userID:         expiringAuth.UserID,
			rotateResult:   api.RotateTokenResult{Token: "xoxp-rotated", RefreshToken: "xoxe-rotated", ExpiresAt: oneHourLater},
			expectedAuth:   rotatedAuth,
			expectedSaved:  types.AuthByTeamDomain{rotatedAuth.TeamID: rotatedAuth, otherExpiringAuth.TeamID: otherExpiringAuth},
			expectedRotate: 1,
		},
		"returns the saved login without rotating when it is not close to expiring": {
			savedAuths: types.AuthByTeamDomain{
				validAuth.TeamID:         validAuth,
				otherExpiringAuth.TeamID: otherExpiringAuth,
			},
			teamID:         validAuth.TeamID,
			userID:         validAuth.UserID,
			expectedAuth:   validAuth,
			expectedSaved:  types.AuthByTeamDomain{validAuth.TeamID: validAuth, otherExpiringAuth.TeamID: otherExpiringAuth},
			expectedRotate: 0,
		},
		"finds the matching login saved by team domain and saves it by team ID": {
			savedAuths:     types.AuthByTeamDomain{validAuth.TeamDomain: validAuth},
			teamID:         validAuth.TeamID,
			userID:         validAuth.UserID,
			expectedAuth:   validAuth,
			expectedSaved:  types.AuthByTeamDomain{validAuth.TeamID: validAuth},
			expectedRotate: 0,
		},
		"removes the refresh token when the matching login can no longer rotate": {
			savedAuths:     types.AuthByTeamDomain{expiringAuth.TeamID: expiringAuth},
			teamID:         expiringAuth.TeamID,
			userID:         expiringAuth.UserID,
			rotateErr:      slackerror.NewAPIError(slackerror.ErrInvalidRefreshToken, "", nil, "tooling.tokens.rotate"),
			expectedAuth:   deadAuth,
			expectedSaved:  types.AuthByTeamDomain{deadAuth.TeamID: deadAuth},
			expectedRotate: 1,
		},
		"returns the saved login when rotation fails with a transient error": {
			savedAuths:     types.AuthByTeamDomain{expiringAuth.TeamID: expiringAuth},
			teamID:         expiringAuth.TeamID,
			userID:         expiringAuth.UserID,
			rotateErr:      slackerror.NewAPIError(slackerror.ErrInternal, "", nil, "tooling.tokens.rotate"),
			expectedAuth:   expiringAuth,
			expectedSaved:  types.AuthByTeamDomain{expiringAuth.TeamID: expiringAuth},
			expectedRotate: 1,
		},
		"returns an error when the team is saved for another user": {
			savedAuths:     types.AuthByTeamDomain{expiringAuth.TeamID: expiringAuth},
			teamID:         expiringAuth.TeamID,
			userID:         otherExpiringAuth.UserID,
			expectedError:  slackerror.ErrCredentialsNotFound,
			expectedSaved:  types.AuthByTeamDomain{expiringAuth.TeamID: expiringAuth},
			expectedRotate: 0,
		},
		"returns an error when no login is saved for the team": {
			savedAuths:     types.AuthByTeamDomain{otherExpiringAuth.TeamID: otherExpiringAuth},
			teamID:         expiringAuth.TeamID,
			userID:         expiringAuth.UserID,
			expectedError:  slackerror.ErrCredentialsNotFound,
			expectedSaved:  types.AuthByTeamDomain{otherExpiringAuth.TeamID: otherExpiringAuth},
			expectedRotate: 0,
		},
		"returns an error when saved credentials cannot be parsed": {
			credentials:    "{",
			teamID:         expiringAuth.TeamID,
			userID:         expiringAuth.UserID,
			expectedError:  slackerror.ErrUnableToParseJSON,
			expectedRotate: 0,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			fsMock := slackdeps.NewFsMock()
			osMock := slackdeps.NewOsMock()
			osMock.AddDefaultMocks()
			config := config.NewConfig(fsMock, osMock)
			ioMock := iostreams.NewIOStreamsMock(config, fsMock, osMock)
			ioMock.AddDefaultMocks()
			apiMock := &api.APIMock{}
			apiMock.AddDefaultMocks()
			apiMock.On("SetHost", mock.Anything)
			apiMock.On("RotateToken", mock.Anything, mock.Anything).Return(tc.rotateResult, tc.rotateErr)
			authClient := NewClient(apiMock, nil, config, ioMock, fsMock)
			if tc.credentials != "" {
				dir, err := config.SystemConfig.SlackConfigDir(ctx)
				require.NoError(t, err)
				require.NoError(t, afero.WriteFile(fsMock, filepath.Join(dir, credentialsFileName), []byte(tc.credentials), 0600))
			} else {
				_, err := authClient.setAuths(ctx, tc.savedAuths)
				require.NoError(t, err)
			}

			auth, err := authClient.RefreshAuth(ctx, tc.teamID, tc.userID)

			if tc.expectedError != "" {
				assert.Equal(t, tc.expectedError, slackerror.ToSlackError(err).Code)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tc.expectedAuth.Token, auth.Token)
				assert.Equal(t, tc.expectedAuth.RefreshToken, auth.RefreshToken)
				assert.Equal(t, tc.expectedAuth.ExpiresAt, auth.ExpiresAt)
			}
			apiMock.AssertNumberOfCalls(t, "RotateToken", tc.expectedRotate)
			if tc.expectedSaved != nil {
				saved, err := authClient.readAuths(ctx)
				require.NoError(t, err)
				require.Len(t, saved, len(tc.expectedSaved))
				for key, expected := range tc.expectedSaved {
					require.Contains(t, saved, key)
					assert.Equal(t, expected.Token, saved[key].Token)
					assert.Equal(t, expected.RefreshToken, saved[key].RefreshToken)
					assert.Equal(t, expected.ExpiresAt, saved[key].ExpiresAt)
				}
			}
		})
	}
}

func Test_migrateToAuthByTeamID(t *testing.T) {
	var setup = func(t *testing.T) (context.Context, *Client) {
		ctx := slackcontext.MockContext(t.Context())
		fsMock := slackdeps.NewFsMock()
		osMock := slackdeps.NewOsMock()
		osMock.AddDefaultMocks()
		config := config.NewConfig(fsMock, osMock)
		ioMock := iostreams.NewIOStreamsMock(config, fsMock, osMock)
		ioMock.AddDefaultMocks()
		authClient := NewClient(nil, nil, config, ioMock, fsMock)
		return ctx, authClient
	}
	ctx, authClient := setup(t)

	t.Run("Always returns auths keyed by team_id", func(t *testing.T) {
		// Setup mock auths
		mockAuths := types.AuthByTeamDomain{
			"domain": {
				TeamDomain: "domain",
				TeamID:     "T123456789A",
			},
			"domain-1": {
				TeamDomain: "domain-1",
				TeamID:     "T123456789B",
			},
			"T123456789C": {
				TeamDomain: "domain-2",
				TeamID:     "T123456789C",
			},
			"E123456789D": {
				TeamDomain: "domain-3",
				TeamID:     "E123456789D",
			},
		}
		updatedAuths, hasUpdate := authClient.migrateToAuthByTeamID(ctx, mockAuths)
		require.True(t, hasUpdate)

		for k := range updatedAuths {
			if !authClient.isTeamID(k) {
				require.FailNow(t, "all user auths must be keyed by team_id")
			}
		}

		// all auths must be present
		require.Equal(t, 4, len(mockAuths))
		for _, auth := range mockAuths {
			teamID := auth.TeamID
			if _, exists := updatedAuths[teamID]; !exists {
				require.FailNow(t, "missing auth after update")
			}
		}
	})
}

func Test_SetSelectedAuth(t *testing.T) {
	var setup = func(t *testing.T) (context.Context, *Client, *iostreams.IOStreamsMock, *slackdeps.OsMock) {
		ctx := slackcontext.MockContext(t.Context())
		fsMock := slackdeps.NewFsMock()
		osMock := slackdeps.NewOsMock()
		osMock.AddDefaultMocks()
		config := config.NewConfig(fsMock, osMock)
		ioMock := iostreams.NewIOStreamsMock(config, fsMock, osMock)
		ioMock.AddDefaultMocks()
		authClient := NewClient(nil, nil, config, ioMock, fsMock)
		return ctx, authClient, ioMock, osMock
	}
	mockAPIHost := "dev.slack.com"
	tests := map[string]struct {
		auth            types.SlackAuth
		expectedAPIHost string
		expectedAPIURL  string
	}{
		"associated authentication configurations are made": {
			auth: types.SlackAuth{
				TeamID:  "T001",
				APIHost: &mockAPIHost,
			},
			expectedAPIHost: fmt.Sprintf("https://%s", mockAPIHost),
			expectedAPIURL:  fmt.Sprintf("https://%s/api/", mockAPIHost),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx, authClient, ioMock, osMock := setup(t)
			authClient.SetSelectedAuth(ctx, tc.auth, authClient.config, osMock)
			assert.Equal(t, authClient.config.TeamFlag, tc.auth.TeamID)
			assert.Equal(t, authClient.config.APIHostResolved, tc.expectedAPIHost)
			osMock.AssertCalled(t, "Setenv", "SLACK_API_URL", tc.expectedAPIURL)
			ioMock.AssertCalled(t, "PrintDebug", mock.Anything, mock.Anything, []any{style.Commandf(fmt.Sprintf("env set SLACK_API_URL %s", tc.expectedAPIURL), false)})
		})
	}
}

func Test_IsAPIHostSlackDev(t *testing.T) {
	tests := map[string]struct {
		hostname string
		expected bool
	}{
		"blank host is false": {
			hostname: "",
			expected: false,
		},
		"not a url is false": {
			hostname: "notAURL",
			expected: false,
		},
		"unprefixed url is false": {
			hostname: "https://doesnothaveprefix.com",
			expected: false,
		},
		"production url is false": {
			hostname: "https://slack.com",
			expected: false,
		},
		"qa url is false": {
			hostname: "https://qa.slack.com",
			expected: false,
		},
		"numbered dev is true": {
			hostname: "https://dev1234.slack.com",
			expected: true,
		},
		"unnumbered dev is true": {
			hostname: "https://dev.slack.com",
			expected: true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			fsMock := slackdeps.NewFsMock()
			osMock := slackdeps.NewOsMock()
			osMock.AddDefaultMocks()
			config := config.NewConfig(fsMock, osMock)
			ioMock := iostreams.NewIOStreamsMock(config, fsMock, osMock)
			ioMock.AddDefaultMocks()
			authClient := NewClient(nil, nil, config, ioMock, fsMock)
			actual := authClient.IsAPIHostSlackDev(tc.hostname)
			assert.Equal(t, tc.expected, actual)
		})
	}
}

func Test_FilterKnownAuthErrors(t *testing.T) {
	tests := map[string]struct {
		err        *slackerror.Error
		filtered   bool
		unfiltered error
	}{
		"returns no error if no error was provided to filter": {
			err:        nil,
			filtered:   false,
			unfiltered: (*slackerror.Error)(nil),
		},
		"filters the already logged out error": {
			err:        slackerror.New(slackerror.ErrAlreadyLoggedOut),
			filtered:   true,
			unfiltered: nil,
		},
		"filters the invalid auth error": {
			err:        slackerror.New(slackerror.ErrInvalidAuth),
			filtered:   true,
			unfiltered: nil,
		},
		"filters the token expired error": {
			err:        slackerror.New(slackerror.ErrTokenExpired),
			filtered:   true,
			unfiltered: nil,
		},
		"filters the token revoked error": {
			err:        slackerror.New(slackerror.ErrTokenRevoked),
			filtered:   true,
			unfiltered: nil,
		},
		"errors if the error is an unexpected error": {
			err:        slackerror.New(slackerror.ErrNotFound),
			filtered:   false,
			unfiltered: slackerror.New(slackerror.ErrNotFound),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			os := slackdeps.NewOsMock()
			os.AddDefaultMocks()
			fs := slackdeps.NewFsMock()
			config := config.NewConfig(fs, os)
			io := iostreams.NewIOStreamsMock(config, fs, os)
			io.AddDefaultMocks()
			auth := NewClient(nil, nil, config, io, fs)
			filtered, unfiltered := auth.FilterKnownAuthErrors(ctx, tc.err)
			assert.Equal(t, tc.filtered, filtered)
			assert.Equal(t, tc.unfiltered, unfiltered)
		})
	}
}

func Test_MapAuthTokensToDomains(t *testing.T) {
	devAPIHost := defaultDevAPIClientHost
	prodAPIHost := defaultProdAPIClientHost
	invalidAPIHost := "://invalid"
	tests := map[string]struct {
		auths    types.AuthByTeamDomain
		expected string
	}{
		"returns an empty string when no credentials are saved": {
			auths:    nil,
			expected: "",
		},
		"maps an auth without an api host to the default host": {
			auths: types.AuthByTeamDomain{
				"workspace-a": {TeamDomain: "workspace-a", TeamID: "T001", Token: "xoxp-a"},
			},
			expected: "xoxp-a@slack.com",
		},
		"maps an auth to the host of its api host": {
			auths: types.AuthByTeamDomain{
				"workspace-a": {APIHost: &prodAPIHost, TeamDomain: "workspace-a", TeamID: "T001", Token: "xoxp-a"},
			},
			expected: "xoxp-a@slack.com",
		},
		"sorts the longest domain first": {
			auths: types.AuthByTeamDomain{
				"workspace-a": {APIHost: &prodAPIHost, TeamDomain: "workspace-a", TeamID: "T001", Token: "xoxp-a"},
				"workspace-b": {APIHost: &devAPIHost, TeamDomain: "workspace-b", TeamID: "T002", Token: "xoxp-b"},
			},
			expected: "xoxp-b@dev.slack.com;xoxp-a@slack.com",
		},
		"skips an auth with an api host that cannot be parsed": {
			auths: types.AuthByTeamDomain{
				"workspace-a": {APIHost: &invalidAPIHost, TeamDomain: "workspace-a", TeamID: "T001", Token: "xoxp-a"},
				"workspace-b": {APIHost: &devAPIHost, TeamDomain: "workspace-b", TeamID: "T002", Token: "xoxp-b"},
			},
			expected: "xoxp-b@dev.slack.com",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			fsMock := slackdeps.NewFsMock()
			osMock := slackdeps.NewOsMock()
			osMock.AddDefaultMocks()
			config := config.NewConfig(fsMock, osMock)
			ioMock := iostreams.NewIOStreamsMock(config, fsMock, osMock)
			ioMock.AddDefaultMocks()
			authClient := NewClient(nil, nil, config, ioMock, fsMock)
			if tc.auths != nil {
				_, err := authClient.setAuths(ctx, tc.auths)
				require.NoError(t, err)
			}
			actual := authClient.MapAuthTokensToDomains(ctx)
			assert.Equal(t, tc.expected, actual)
		})
	}
}
