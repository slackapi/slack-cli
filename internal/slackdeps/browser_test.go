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

package slackdeps

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func Test_NewBrowser(t *testing.T) {
	t.Run("returns a GoBrowser with the provided writer", func(t *testing.T) {
		buff := bytes.Buffer{}
		b := NewBrowser(&buff)
		assert.NotNil(t, b)
		assert.Equal(t, &buff, b.out)
		assert.NotNil(t, b.open)
	})
}

func TestBrowserOpenURL(t *testing.T) {
	tests := map[string]struct {
		openErr        error
		expectedOutput string
	}{
		"prints the url if opening the browser fails": {
			openErr:        errors.New("no browser"),
			expectedOutput: "https://example.com\n",
		},
		"prints nothing when the browser opens the url": {
			expectedOutput: "",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			buff := bytes.Buffer{}
			var openedURL string
			browser := GoBrowser{
				out: &buff,
				open: func(url string) error {
					openedURL = url
					return tc.openErr
				},
			}
			browser.OpenURL("https://example.com")
			assert.Equal(t, "https://example.com", openedURL)
			assert.Equal(t, tc.expectedOutput, buff.String())
		})
	}
}
