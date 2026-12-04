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
	"encoding/json"

	"github.com/slackapi/slack-cli/internal/goutils"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/slackapi/slack-cli/internal/tracer"
)

const (
	feedbackSendMethod = "developer.feedback"
)

// FeedbackRequest contains the feedback sent with the developer.feedback API method
type FeedbackRequest struct {
	// Message is the feedback message
	Message string `json:"message"`
	// Type is the kind of feedback: comment, issue, idea, or praise
	Type string `json:"type,omitempty"`
	// Fields are optional details included with the feedback
	Fields map[string]string `json:"fields,omitempty"`
}

// FeedbackClient is the interface for feedback-related API calls
type FeedbackClient interface {
	SendFeedback(ctx context.Context, token string, req FeedbackRequest) error
}

// SendFeedback posts feedback for the user of a Slack CLI login token
func (c *Client) SendFeedback(ctx context.Context, token string, req FeedbackRequest) error {
	ctx, span := tracer.Start(ctx, "apiclient.SendFeedback")
	defer span.End()

	body, err := json.Marshal(req)
	if err != nil {
		return errInvalidArguments.WithRootCause(err)
	}

	b, err := c.postJSON(ctx, feedbackSendMethod, token, "", body)
	if err != nil {
		return errHTTPRequestFailed.WithRootCause(err)
	}

	resp := extendedBaseResponse{}
	err = goutils.JSONUnmarshal(b, &resp)
	if err != nil {
		return errHTTPResponseInvalid.WithRootCause(err).AddAPIMethod(feedbackSendMethod)
	}

	if !resp.Ok {
		return slackerror.NewAPIError(resp.Error, resp.Description, resp.Errors, feedbackSendMethod)
	}

	return nil
}
