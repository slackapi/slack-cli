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

	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/stretchr/testify/require"
)

func Test_Client_SendFeedback(t *testing.T) {
	tests := map[string]struct {
		request         FeedbackRequest
		expectedRequest string
		response        string
		expectedError   string
	}{
		"sends the text and type without fields": {
			request:         FeedbackRequest{Message: "Love the CLI", Type: "praise"},
			expectedRequest: `{"message":"Love the CLI","type":"praise"}`,
			response:        `{"ok":true}`,
		},
		"sends the text with a type and fields": {
			request: FeedbackRequest{
				Message: "Deploys are slow",
				Type:    "issue",
				Fields:  map[string]string{"command": "deploy", "empty": ""},
			},
			expectedRequest: `{"message":"Deploys are slow","type":"issue","fields":{"command":"deploy","empty":""}}`,
			response:        `{"ok":true}`,
		},
		"returns the api error": {
			request: FeedbackRequest{
				Message: "Hello",
				Type:    "comment",
				Fields:  map[string]string{"Bad-Name": "value"},
			},
			response:      `{"ok":false,"error":"invalid_field_name"}`,
			expectedError: slackerror.ErrInvalidFieldName,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			c, teardown := NewFakeClient(t, FakeClientParams{
				ExpectedMethod:  feedbackSendMethod,
				ExpectedRequest: tc.expectedRequest,
				Response:        tc.response,
			})
			defer teardown()
			err := c.SendFeedback(ctx, "xoxp-token", tc.request)
			if tc.expectedError != "" {
				require.Error(t, err)
				require.Equal(t, tc.expectedError, slackerror.ToSlackError(err).Code)
				return
			}
			require.NoError(t, err)
		})
	}
}

func Test_Client_SendFeedback_CommonErrors(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())
	verifyCommonErrorCases(t, feedbackSendMethod, func(c *Client) error {
		return c.SendFeedback(ctx, "xoxp-token", FeedbackRequest{Message: "text"})
	})
}
