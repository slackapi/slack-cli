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
	"net/http"
	"testing"

	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/stretchr/testify/require"
)

func Test_API_TeamInfoResponse(t *testing.T) {
	tests := map[string]struct {
		argsToken             string
		argsTeamID            string
		httpResponseJSON      string
		expectedTeamsInfo     *types.TeamInfo
		expectedErrorContains string
	}{
		"Successful request": {
			argsToken:        "xoxp-123",
			argsTeamID:       "T0123",
			httpResponseJSON: `{"ok": true,  "team": { "id": "T12345", "name": "My Team", "domain": "example", "email_domain": "example.com", "enterprise_id": "E1234A12AB", "enterprise_name": "Umbrella Corporation" }}`,
			expectedTeamsInfo: &types.TeamInfo{
				ID:   "T12345",
				Name: "My Team",
			},
			expectedErrorContains: "",
		},
		"Response contains an error": {
			argsToken:             "xoxp-123",
			argsTeamID:            "T0123",
			httpResponseJSON:      `{"ok":false,"error":"team_not_found"}`,
			expectedErrorContains: "team_not_found",
		},
		"Response contains invalid JSON": {
			argsToken:             "xoxp-123",
			argsTeamID:            "T0123",
			httpResponseJSON:      `this is not valid json {"ok": true}`,
			expectedErrorContains: errHTTPResponseInvalid.Code,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())

			c, teardown := NewFakeClient(t, FakeClientParams{
				ExpectedMethod: teamsInfoMethod,
				Response:       tc.httpResponseJSON,
			})
			defer teardown()

			// Execute test
			actual, err := c.TeamsInfo(ctx, tc.argsToken, tc.argsTeamID)

			// Assertions
			if tc.expectedErrorContains == "" {
				require.NoError(t, err)
				require.Equal(t, tc.expectedTeamsInfo, actual)
			} else {
				require.Contains(t, err.Error(), tc.expectedErrorContains, "Expect error contains the message")
				require.Contains(t, err.Error(), teamsInfoMethod)
			}
		})
	}
}

func Test_Client_AuthTeamsList(t *testing.T) {
	tests := map[string]struct {
		httpResponseJSON      string
		statusCode            int
		expectedTeams         []types.TeamInfo
		expectedCursor        string
		expectedErrorContains string
	}{
		"returns the workspaces sorted by name with the next cursor": {
			httpResponseJSON: `{"ok": true, "teams": [{"id": "T2", "name": "Zebra"}, {"id": "T1", "name": "Apple"}], "response_metadata": {"next_cursor": "dXNlcjpVMDYxTkZUVDI="}}`,
			expectedTeams: []types.TeamInfo{
				{ID: "T1", Name: "Apple"},
				{ID: "T2", Name: "Zebra"},
			},
			expectedCursor: "dXNlcjpVMDYxTkZUVDI=",
		},
		"returns the api error when the response is not ok": {
			httpResponseJSON:      `{"ok": false, "error": "invalid_auth"}`,
			expectedErrorContains: "invalid_auth",
		},
		"returns an invalid response error when the body is not json": {
			httpResponseJSON:      `this is not valid json {"ok": true}`,
			expectedErrorContains: errHTTPResponseInvalid.Code,
		},
		"returns a request failed error when the server errors": {
			statusCode:            http.StatusInternalServerError,
			expectedErrorContains: errHTTPRequestFailed.Code,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())

			c, teardown := NewFakeClient(t, FakeClientParams{
				ExpectedMethod:  authTeamsListMethod,
				ExpectedRequest: `limit=2&token=xoxp-123`,
				Response:        tc.httpResponseJSON,
				StatusCode:      tc.statusCode,
			})
			defer teardown()

			// Execute test
			teams, cursor, err := c.AuthTeamsList(ctx, "xoxp-123", 2)

			// Assertions
			if tc.expectedErrorContains == "" {
				require.NoError(t, err)
				require.Equal(t, tc.expectedTeams, teams)
				require.Equal(t, tc.expectedCursor, cursor)
			} else {
				require.Error(t, err)
				require.Contains(t, err.Error(), tc.expectedErrorContains)
				require.Nil(t, teams)
				require.Empty(t, cursor)
			}
		})
	}
}
