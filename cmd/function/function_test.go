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

package function

import (
	"errors"
	"testing"

	"github.com/slackapi/slack-cli/internal/app"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func Test_GetAppFunctions(t *testing.T) {
	tests := map[string]struct {
		manifest          types.SlackYaml
		manifestErr       error
		expectedFunctions []types.Function
		expectedErr       error
	}{
		"returns each function in the remote manifest": {
			manifest: types.SlackYaml{AppManifest: types.AppManifest{Functions: map[string]types.ManifestFunction{
				"greet": {Title: "Greet", Description: "Says hello"},
				"wave":  {Title: "Wave", Description: "Waves goodbye"},
			}}},
			expectedFunctions: []types.Function{
				{CallbackID: "greet", Title: "Greet", Description: "Says hello"},
				{CallbackID: "wave", Title: "Wave", Description: "Waves goodbye"},
			},
		},
		"returns an empty list when the manifest has no functions": {
			manifest:          types.SlackYaml{},
			expectedFunctions: []types.Function{},
		},
		"returns the error when the remote manifest cannot be fetched": {
			manifestErr: errors.New("manifest failure"),
			expectedErr: errors.New("manifest failure"),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory(), func(clients *shared.ClientFactory) {
				manifestMock := &app.ManifestMockObject{}
				manifestMock.On("GetManifestRemote", mock.Anything, "xoxp-example", fakeAppID).Return(tc.manifest, tc.manifestErr)
				clients.AppClient().Manifest = manifestMock
			})
			functions, err := GetAppFunctions(ctx, clients, fakeApp, types.SlackAuth{Token: "xoxp-example"})
			assert.Equal(t, tc.expectedErr, err)
			assert.ElementsMatch(t, tc.expectedFunctions, functions)
		})
	}
}
