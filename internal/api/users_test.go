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
	"testing"

	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/stretchr/testify/require"
)

func TestClient_UsersInfo_Ok(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())
	c, teardown := NewFakeClient(t, FakeClientParams{
		ExpectedMethod:  usersInfoMethod,
		ExpectedRequest: `token=xoxp-123&user=U123`,
		Response:        `{"ok":true,"user":{"id":"U123","name":"slackbot","real_name":"Slack Bot"}}`,
	})
	defer teardown()
	actual, err := c.UsersInfo(ctx, "xoxp-123", "U123")
	require.NoError(t, err)
	require.Equal(t, &types.UserInfo{ID: "U123", Name: "slackbot", RealName: "Slack Bot"}, actual)
}

func TestClient_UsersInfo_CommonErrors(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())
	verifyCommonErrorCases(t, usersInfoMethod, func(c *Client) error {
		_, err := c.UsersInfo(ctx, "xoxp-123", "U123")
		return err
	})
	t.Run("invalid json names the method", func(t *testing.T) {
		c, teardown := NewFakeClient(t, FakeClientParams{ExpectedMethod: usersInfoMethod, Response: `{`})
		defer teardown()
		_, err := c.UsersInfo(ctx, "xoxp-123", "U123")
		require.ErrorContains(t, err, usersInfoMethod)
	})
}
