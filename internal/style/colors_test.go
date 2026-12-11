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

package style

import (
	"os"
	"testing"

	"github.com/charmbracelet/x/term"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_detectDarkBackground(t *testing.T) {
	tests := map[string]struct {
		inTerminal    bool
		outTerminal   bool
		expectedQuery bool
		expectedDark  bool
	}{
		"queries the terminal when input and output are terminals": {
			inTerminal:    true,
			outTerminal:   true,
			expectedQuery: true,
			expectedDark:  false,
		},
		"does not query the terminal for redirected streams (#997)": {
			inTerminal:    false,
			outTerminal:   false,
			expectedQuery: false,
			expectedDark:  true,
		},
		"does not query the terminal for redirected input (#997)": {
			inTerminal:    false,
			outTerminal:   true,
			expectedQuery: false,
			expectedDark:  true,
		},
		"does not query the terminal for redirected output (#997)": {
			inTerminal:    true,
			outTerminal:   false,
			expectedQuery: false,
			expectedDark:  true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			in, inW, err := os.Pipe()
			require.NoError(t, err)
			outR, out, err := os.Pipe()
			require.NoError(t, err)
			t.Cleanup(func() {
				for _, f := range []*os.File{in, inW, outR, out} {
					_ = f.Close()
				}
			})
			terminals := map[uintptr]bool{
				in.Fd():  tc.inTerminal,
				out.Fd(): tc.outTerminal,
			}
			isTerminal := func(fd uintptr) bool {
				return terminals[fd]
			}
			queried := false
			query := func(_ term.File, _ term.File) bool {
				queried = true
				return false
			}
			dark := detectDarkBackground(in, out, isTerminal, query)
			assert.Equal(t, tc.expectedQuery, queried)
			assert.Equal(t, tc.expectedDark, dark)
		})
	}
}
