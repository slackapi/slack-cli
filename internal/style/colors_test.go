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
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_detectDarkBackground(t *testing.T) {
	tests := map[string]struct {
		files func(t *testing.T) (in *os.File, out *os.File)
	}{
		"pipes for input and output": {
			files: func(t *testing.T) (*os.File, *os.File) {
				inR, inW, err := os.Pipe()
				require.NoError(t, err)
				outR, outW, err := os.Pipe()
				require.NoError(t, err)
				t.Cleanup(func() {
					for _, f := range []*os.File{inR, inW, outR, outW} {
						_ = f.Close()
					}
				})
				return inR, outW
			},
		},
		"regular file for input and output": {
			files: func(t *testing.T) (*os.File, *os.File) {
				f, err := os.Create(filepath.Join(t.TempDir(), "stream"))
				require.NoError(t, err)
				t.Cleanup(func() { _ = f.Close() })
				return f, f
			},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			in, out := tc.files(t)
			done := make(chan bool, 1)
			go func() {
				done <- detectDarkBackground(in, out)
			}()
			select {
			case dark := <-done:
				assert.True(t, dark)
			case <-time.After(5 * time.Second):
				t.Fatal("detectDarkBackground blocked on non-terminal streams")
			}
		})
	}
}
