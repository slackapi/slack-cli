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

package iostreams

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	huh "charm.land/huh/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/slackapi/slack-cli/internal/config"
	"github.com/slackapi/slack-cli/internal/slackdeps"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/slackapi/slack-cli/internal/style"
	"github.com/stretchr/testify/assert"
)

// keys creates a tea.KeyPressMsg for the given rune.
func key(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

// mockRunForm replaces runForm to send msgs to the form and then return err.
func mockRunForm(t *testing.T, msgs []tea.Msg, err error) {
	original := runForm
	runForm = func(f *huh.Form) error {
		f.Update(f.Init())
		for _, msg := range msgs {
			f.Update(msg)
		}
		return err
	}
	t.Cleanup(func() { runForm = original })
}

var enter = tea.KeyPressMsg{Code: tea.KeyEnter}

func TestInputForm(t *testing.T) {
	t.Run("renders the title", func(t *testing.T) {
		var input string
		f := buildInputForm(nil, "Enter your name", InputPromptConfig{}, &input)
		f.Update(f.Init())

		view := ansi.Strip(f.View())
		assert.Contains(t, view, "Enter your name")
	})

	t.Run("renders the chevron prompt", func(t *testing.T) {
		var input string
		f := buildInputForm(nil, "Name?", InputPromptConfig{}, &input)
		f.Update(f.Init())

		view := ansi.Strip(f.View())
		assert.Contains(t, view, style.Chevron())
	})

	t.Run("accepts typed input", func(t *testing.T) {
		var input string
		f := buildInputForm(nil, "Name?", InputPromptConfig{}, &input)
		f.Update(f.Init())

		f.Update(key('H'))
		f.Update(key('u'))
		f.Update(key('h'))

		view := ansi.Strip(f.View())
		assert.Contains(t, view, "Huh")
	})

	t.Run("renders placeholder text", func(t *testing.T) {
		var input string
		f := buildInputForm(nil, "Name?", InputPromptConfig{Placeholder: "my-cool-app"}, &input)
		f.Update(f.Init())

		// In huh v2, the cursor overlays the first placeholder character,
		// so the full placeholder may not appear verbatim in the view.
		// Verify the form renders and includes at least the placeholder start.
		view := ansi.Strip(f.View())
		assert.Contains(t, view, "m")
		assert.Contains(t, view, "Name?")
	})

	t.Run("stores typed value", func(t *testing.T) {
		var input string
		f := buildInputForm(nil, "Name?", InputPromptConfig{}, &input)
		f.Update(f.Init())

		f.Update(key('t'))
		f.Update(key('e'))
		f.Update(key('s'))
		f.Update(key('t'))
		f.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		assert.Equal(t, "test", input)
	})
}

func TestConfirmForm(t *testing.T) {
	t.Run("renders the title and buttons", func(t *testing.T) {
		choice := false
		f := buildConfirmForm(nil, "Are you sure?", &choice)
		f.Update(f.Init())

		view := ansi.Strip(f.View())
		assert.Contains(t, view, "Are you sure?")
		assert.Contains(t, view, "Yes")
		assert.Contains(t, view, "No")
	})

	t.Run("default true starts on Yes", func(t *testing.T) {
		choice := true
		f := buildConfirmForm(nil, "Continue?", &choice)
		f.Update(f.Init())

		view := ansi.Strip(f.View())
		assert.Contains(t, view, style.Chevron()+" Yes")
	})

	t.Run("default false starts on No", func(t *testing.T) {
		choice := false
		f := buildConfirmForm(nil, "Continue?", &choice)
		f.Update(f.Init())

		view := ansi.Strip(f.View())
		assert.Contains(t, view, style.Chevron()+" No")
	})

	t.Run("arrow keys change selection", func(t *testing.T) {
		choice := true
		f := buildConfirmForm(nil, "Continue?", &choice)
		f.Update(f.Init())

		// Move down to No
		f.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		assert.False(t, choice)

		// Move back up to Yes
		f.Update(tea.KeyPressMsg{Code: tea.KeyUp})
		assert.True(t, choice)
	})
}

func TestSelectForm(t *testing.T) {
	t.Run("renders the title and options", func(t *testing.T) {
		var selected string
		options := []string{"Foo", "Bar", "Baz"}
		f := buildSelectForm(nil, "Pick one", options, SelectPromptConfig{}, &selected)
		f.Update(f.Init())

		view := ansi.Strip(f.View())
		assert.Contains(t, view, "Pick one")
		assert.Contains(t, view, "Foo")
		assert.Contains(t, view, "Bar")
		assert.Contains(t, view, "Baz")
	})

	t.Run("cursor starts on first option", func(t *testing.T) {
		var selected string
		options := []string{"Foo", "Bar"}
		f := buildSelectForm(nil, "Pick one", options, SelectPromptConfig{}, &selected)
		f.Update(f.Init())

		view := ansi.Strip(f.View())
		assert.Contains(t, view, style.Chevron()+" Foo")
	})

	t.Run("cursor navigation moves selection", func(t *testing.T) {
		var selected string
		options := []string{"Foo", "Bar", "Baz"}
		f := buildSelectForm(nil, "Pick one", options, SelectPromptConfig{}, &selected)
		f.Update(f.Init())

		m, _ := f.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		view := ansi.Strip(m.View())
		assert.Contains(t, view, style.Chevron()+" Bar")
		assert.False(t, strings.Contains(view, style.Chevron()+" Foo"))
	})

	t.Run("submit selects the hovered option", func(t *testing.T) {
		var selected string
		options := []string{"Foo", "Bar", "Baz"}
		f := buildSelectForm(nil, "Pick one", options, SelectPromptConfig{}, &selected)
		f.Update(f.Init())

		// Move down to Bar, then submit
		f.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		f.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		assert.Equal(t, "Bar", selected)
	})

	t.Run("descriptions are appended to option display", func(t *testing.T) {
		var selected string
		options := []string{"Alpha", "Beta"}
		cfg := SelectPromptConfig{
			Description: func(opt string, _ int) string {
				if opt == "Alpha" {
					return "First letter"
				}
				return ""
			},
		}
		f := buildSelectForm(nil, "Choose", options, cfg, &selected)
		f.Update(f.Init())

		view := ansi.Strip(f.View())
		assert.Contains(t, view, "First letter")
	})

	t.Run("descriptions use hyphen separator with lipgloss enabled", func(t *testing.T) {
		style.ToggleLipgloss(true)
		style.ToggleStyles(true)
		t.Cleanup(func() {
			style.ToggleLipgloss(false)
			style.ToggleStyles(false)
		})

		fsMock := slackdeps.NewFsMock()
		osMock := slackdeps.NewOsMock()
		osMock.AddDefaultMocks()
		cfg := config.NewConfig(fsMock, osMock)
		cfg.ExperimentsFlag = []string{"lipgloss"}
		cfg.LoadExperiments(context.Background(), func(_ context.Context, _ string, _ ...any) {})
		io := NewIOStreams(cfg, fsMock, osMock)

		var selected string
		options := []string{"Alpha", "Beta"}
		selectCfg := SelectPromptConfig{
			Description: func(opt string, _ int) string {
				if opt == "Alpha" {
					return "First letter"
				}
				return ""
			},
		}
		f := buildSelectForm(io, "Choose", options, selectCfg, &selected)
		f.Update(f.Init())

		view := ansi.Strip(f.View())
		assert.Contains(t, view, " - First letter")
	})

	t.Run("descriptions use hyphen separator without lipgloss", func(t *testing.T) {
		var selected string
		options := []string{"Alpha", "Beta"}
		selectCfg := SelectPromptConfig{
			Description: func(opt string, _ int) string {
				if opt == "Alpha" {
					return "First letter"
				}
				return ""
			},
		}
		f := buildSelectForm(nil, "Choose", options, selectCfg, &selected)
		f.Update(f.Init())

		view := ansi.Strip(f.View())
		assert.Contains(t, view, "Alpha - First letter")
	})

	t.Run("page size sets field height", func(t *testing.T) {
		var selected string
		options := []string{"A", "B", "C", "D", "E", "F", "G", "H"}
		cfg := SelectPromptConfig{PageSize: 3}
		f := buildSelectForm(nil, "Pick", options, cfg, &selected)
		f.Update(f.Init())

		view := ansi.Strip(f.View())
		// With PageSize 3 (height 5), not all 8 options should be visible
		assert.Contains(t, view, "A")
		// At minimum the form should render without error
		assert.NotEmpty(t, view)
	})
}

func TestPasswordForm(t *testing.T) {
	t.Run("renders the title", func(t *testing.T) {
		var input string
		f := buildPasswordForm(nil, "Enter password", PasswordPromptConfig{}, &input)
		f.Update(f.Init())

		view := ansi.Strip(f.View())
		assert.Contains(t, view, "Enter password")
	})

	t.Run("renders the chevron prompt", func(t *testing.T) {
		var input string
		f := buildPasswordForm(nil, "Enter password", PasswordPromptConfig{}, &input)
		f.Update(f.Init())

		view := ansi.Strip(f.View())
		assert.Contains(t, view, style.Chevron())
	})

	t.Run("typed characters are masked in view", func(t *testing.T) {
		var input string
		f := buildPasswordForm(nil, "Password", PasswordPromptConfig{}, &input)
		f.Update(f.Init())

		f.Update(key('s'))
		f.Update(key('e'))
		f.Update(key('c'))
		f.Update(key('r'))
		f.Update(key('e'))
		f.Update(key('t'))

		view := ansi.Strip(f.View())
		assert.NotContains(t, view, "secret")
	})

	t.Run("stores typed value despite masking", func(t *testing.T) {
		var input string
		f := buildPasswordForm(nil, "Password", PasswordPromptConfig{}, &input)
		f.Update(f.Init())

		f.Update(key('a'))
		f.Update(key('b'))
		f.Update(key('c'))
		f.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		assert.Equal(t, "abc", input)
	})
}

func TestMultiSelectForm(t *testing.T) {
	t.Run("renders the title and options", func(t *testing.T) {
		var selected []string
		options := []string{"Foo", "Bar", "Baz"}
		f := buildMultiSelectForm(nil, "Pick many", options, &selected)
		f.Update(f.Init())

		view := ansi.Strip(f.View())
		assert.Contains(t, view, "Pick many")
		assert.Contains(t, view, "Foo")
		assert.Contains(t, view, "Bar")
		// Baz may be scrolled out of the default viewport
	})

	t.Run("toggle selection with x key", func(t *testing.T) {
		var selected []string
		options := []string{"Foo", "Bar"}
		f := buildMultiSelectForm(nil, "Pick", options, &selected)
		f.Update(f.Init())

		// Toggle first item
		m, _ := f.Update(key('x'))
		view := ansi.Strip(m.View())

		// After toggle, the first item should show as selected
		assert.Contains(t, view, "[x]")
	})

	t.Run("submit returns toggled items", func(t *testing.T) {
		var selected []string
		options := []string{"Foo", "Bar", "Baz"}
		f := buildMultiSelectForm(nil, "Pick", options, &selected)
		f.Update(f.Init())

		// Toggle Foo (first item)
		f.Update(key('x'))
		// Move down and toggle Bar
		f.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		f.Update(key('x'))
		// Submit
		f.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		assert.ElementsMatch(t, []string{"Foo", "Bar"}, selected)
	})
}

func TestFormsUseSlackTheme(t *testing.T) {
	fsMock := slackdeps.NewFsMock()
	osMock := slackdeps.NewOsMock()
	osMock.AddDefaultMocks()
	cfg := config.NewConfig(fsMock, osMock)
	cfg.ExperimentsFlag = []string{"lipgloss"}
	cfg.LoadExperiments(context.Background(), func(_ context.Context, _ string, _ ...any) {})
	io := NewIOStreams(cfg, fsMock, osMock)

	t.Run("input form uses Slack theme", func(t *testing.T) {
		var input string
		f := buildInputForm(io, "Test", InputPromptConfig{}, &input)
		f.Update(f.Init())

		// The Slack theme applies a thick left border with bright aubergine color.
		// Verify the form renders with a border (the base theme includes a thick
		// left border which renders as a vertical bar character).
		view := f.View()
		assert.Contains(t, view, "┃")
	})

	t.Run("select form renders themed cursor", func(t *testing.T) {
		var selected string
		f := buildSelectForm(io, "Pick", []string{"A", "B"}, SelectPromptConfig{}, &selected)
		f.Update(f.Init())

		view := ansi.Strip(f.View())
		assert.Contains(t, view, style.Chevron()+" A")
	})

	t.Run("multi-select form renders themed prefixes", func(t *testing.T) {
		var selected []string
		f := buildMultiSelectForm(io, "Pick", []string{"A", "B"}, &selected)
		f.Update(f.Init())

		view := ansi.Strip(f.View())
		// Our Slack theme uses "[ ] " as unselected prefix
		assert.Contains(t, view, "[ ]")
	})

	t.Run("all form builders apply ThemeSlack", func(t *testing.T) {
		// Verify each builder returns a form that can Init and render without panic
		var s string
		var b bool
		var ss []string
		forms := []*huh.Form{
			buildInputForm(io, "msg", InputPromptConfig{}, &s),
			buildConfirmForm(io, "msg", &b),
			buildSelectForm(io, "msg", []string{"a"}, SelectPromptConfig{}, &s),
			buildPasswordForm(io, "msg", PasswordPromptConfig{}, &s),
			buildMultiSelectForm(io, "msg", []string{"a"}, &ss),
		}
		for _, f := range forms {
			f.Update(f.Init())
			assert.NotEmpty(t, f.View())
		}
	})
}

func TestFormsAccessible(t *testing.T) {
	fsMock := slackdeps.NewFsMock()
	osMock := slackdeps.NewOsMock()
	osMock.AddDefaultMocks()
	cfg := config.NewConfig(fsMock, osMock)
	cfg.AccessibleFlag = true
	io := NewIOStreams(cfg, fsMock, osMock)

	t.Run("select form accepts valid numbered input", func(t *testing.T) {
		var selected string
		f := buildSelectForm(io, "Pick one", []string{"A", "B", "C"}, SelectPromptConfig{}, &selected)

		var out strings.Builder
		err := f.WithOutput(&out).WithInput(strings.NewReader("2\n")).Run()

		assert.NoError(t, err)
		assert.Equal(t, "B", selected)
		assert.Contains(t, out.String(), "1. A")
		assert.Contains(t, out.String(), "2. B")
		assert.Contains(t, out.String(), "3. C")
		assert.Contains(t, out.String(), "Enter a number between 1 and 3")
	})

	t.Run("select form shows default hint in accessible mode", func(t *testing.T) {
		var selected string
		f := buildSelectForm(io, "Pick one", []string{"Alpha", "Beta"}, SelectPromptConfig{}, &selected)

		var out strings.Builder
		err := f.WithOutput(&out).WithInput(strings.NewReader("\n")).Run()

		assert.NoError(t, err)
		assert.Equal(t, "Alpha", selected)
		assert.Contains(t, out.String(), "Pick one (press Enter for 1)")
	})

	t.Run("confirm form accepts numbered input", func(t *testing.T) {
		var choice bool
		f := buildConfirmForm(io, "Continue?", &choice)

		var out strings.Builder
		err := f.WithOutput(&out).WithInput(strings.NewReader("1\n")).Run()

		assert.NoError(t, err)
		assert.True(t, choice)
		assert.Contains(t, out.String(), "Continue?")
	})

	t.Run("input form accepts text input", func(t *testing.T) {
		var input string
		f := buildInputForm(io, "Name?", InputPromptConfig{}, &input)

		var out strings.Builder
		err := f.WithOutput(&out).WithInput(strings.NewReader("my-app\n")).Run()

		assert.NoError(t, err)
		assert.Equal(t, "my-app", input)
		assert.Contains(t, out.String(), "Name?")
	})

	t.Run("input form shows default placeholder in accessible mode", func(t *testing.T) {
		var input string
		f := buildInputForm(io, "Name your app:", InputPromptConfig{Placeholder: "cool-app-123"}, &input)

		var out strings.Builder
		err := f.WithOutput(&out).WithInput(strings.NewReader("\n")).Run()

		assert.NoError(t, err)
		assert.Equal(t, "", input)
		assert.Contains(t, out.String(), "Name your app (default: cool-app-123):")
	})
}

func TestFormsNoColor(t *testing.T) {
	t.Run("forms use plain theme with no-color", func(t *testing.T) {
		fsMock := slackdeps.NewFsMock()
		osMock := slackdeps.NewOsMock()
		osMock.AddDefaultMocks()
		cfg := config.NewConfig(fsMock, osMock)
		cfg.NoColor = true
		io := NewIOStreams(cfg, fsMock, osMock)

		var selected string
		f := buildSelectForm(io, "Pick", []string{"A", "B"}, SelectPromptConfig{}, &selected)
		f.Update(f.Init())

		view := f.View()
		// Title and option lines should have no ANSI codes
		for _, line := range strings.Split(view, "\n")[:3] {
			assert.Equal(t, ansi.Strip(line), line, "content line should have no ANSI codes")
		}
	})

	t.Run("no-color takes priority over lipgloss experiment", func(t *testing.T) {
		fsMock := slackdeps.NewFsMock()
		osMock := slackdeps.NewOsMock()
		osMock.AddDefaultMocks()
		cfg := config.NewConfig(fsMock, osMock)
		cfg.NoColor = true
		cfg.ExperimentsFlag = []string{"lipgloss"}
		cfg.LoadExperiments(context.Background(), func(_ context.Context, _ string, _ ...any) {})
		io := NewIOStreams(cfg, fsMock, osMock)

		var selected string
		f := buildSelectForm(io, "Pick", []string{"A", "B"}, SelectPromptConfig{}, &selected)
		f.Update(f.Init())

		view := f.View()
		for _, line := range strings.Split(view, "\n")[:3] {
			assert.Equal(t, ansi.Strip(line), line, "content line should have no ANSI codes even with lipgloss experiment on")
		}
	})
}

func TestFormsUseSurveyTheme(t *testing.T) {
	t.Run("multi-select uses survey prefix without lipgloss", func(t *testing.T) {
		var selected []string
		f := buildMultiSelectForm(nil, "Pick", []string{"A", "B"}, &selected)
		f.Update(f.Init())

		view := ansi.Strip(f.View())
		// ThemeSurvey uses "[ ] " as unselected prefix
		assert.Contains(t, view, "[ ]")
	})

	t.Run("multi-select uses [x] for selected prefix", func(t *testing.T) {
		var selected []string
		f := buildMultiSelectForm(nil, "Pick", []string{"A", "B"}, &selected)
		f.Update(f.Init())

		// Toggle first item
		m, _ := f.Update(key('x'))
		view := ansi.Strip(m.View())
		assert.Contains(t, view, "[x]")
	})

	t.Run("select form renders chevron cursor", func(t *testing.T) {
		var selected string
		f := buildSelectForm(nil, "Pick", []string{"A", "B"}, SelectPromptConfig{}, &selected)
		f.Update(f.Init())

		view := ansi.Strip(f.View())
		assert.Contains(t, view, style.Chevron()+" A")
	})

	t.Run("all form builders apply ThemeSurvey without lipgloss", func(t *testing.T) {
		var s string
		var b bool
		var ss []string
		forms := []*huh.Form{
			buildInputForm(nil, "msg", InputPromptConfig{}, &s),
			buildConfirmForm(nil, "msg", &b),
			buildSelectForm(nil, "msg", []string{"a"}, SelectPromptConfig{}, &s),
			buildPasswordForm(nil, "msg", PasswordPromptConfig{}, &s),
			buildMultiSelectForm(nil, "msg", []string{"a"}, &ss),
		}
		for _, f := range forms {
			f.Update(f.Init())
			assert.NotEmpty(t, f.View())
		}
	})
}

func Test_confirmForm(t *testing.T) {
	tests := map[string]struct {
		defaultValue  bool
		msgs          []tea.Msg
		runErr        error
		expected      bool
		expectedError string
	}{
		"returns the default choice when submitted": {
			defaultValue: true,
			msgs:         []tea.Msg{enter},
			expected:     true,
		},
		"returns the other choice when it is selected": {
			defaultValue: true,
			msgs:         []tea.Msg{tea.KeyPressMsg{Code: tea.KeyDown}, enter},
			expected:     false,
		},
		"returns a process interrupted error when the user aborts": {
			runErr:        huh.ErrUserAborted,
			expectedError: slackerror.ErrProcessInterrupted,
		},
		"returns the error when the form fails": {
			runErr:        errors.New("no terminal"),
			expectedError: "no terminal",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			mockRunForm(t, tc.msgs, tc.runErr)
			choice, err := confirmForm(nil, t.Context(), "Continue?", tc.defaultValue)
			if tc.expectedError != "" {
				assert.ErrorContains(t, err, tc.expectedError)
				assert.False(t, choice)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tc.expected, choice)
			}
		})
	}
}

func Test_inputForm(t *testing.T) {
	tests := map[string]struct {
		msgs          []tea.Msg
		runErr        error
		expected      string
		expectedError string
	}{
		"returns the typed input": {
			msgs:     []tea.Msg{key('a'), key('p'), key('p'), enter},
			expected: "app",
		},
		"returns a process interrupted error when the user aborts": {
			runErr:        huh.ErrUserAborted,
			expectedError: slackerror.ErrProcessInterrupted,
		},
		"returns the error when the form fails": {
			runErr:        errors.New("no terminal"),
			expectedError: "no terminal",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			mockRunForm(t, tc.msgs, tc.runErr)
			input, err := inputForm(nil, t.Context(), "Name", InputPromptConfig{})
			if tc.expectedError != "" {
				assert.ErrorContains(t, err, tc.expectedError)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tc.expected, input)
		})
	}
}

func Test_multiSelectForm(t *testing.T) {
	tests := map[string]struct {
		msgs          []tea.Msg
		runErr        error
		expected      []string
		expectedError string
	}{
		"returns the toggled options": {
			msgs:     []tea.Msg{key('x'), tea.KeyPressMsg{Code: tea.KeyDown}, key('x'), enter},
			expected: []string{"Foo", "Bar"},
		},
		"returns a process interrupted error when the user aborts": {
			runErr:        huh.ErrUserAborted,
			expected:      []string{},
			expectedError: slackerror.ErrProcessInterrupted,
		},
		"returns the error when the form fails": {
			runErr:        errors.New("no terminal"),
			expected:      []string{},
			expectedError: "no terminal",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			mockRunForm(t, tc.msgs, tc.runErr)
			selected, err := multiSelectForm(nil, t.Context(), "Pick", []string{"Foo", "Bar", "Baz"})
			if tc.expectedError != "" {
				assert.ErrorContains(t, err, tc.expectedError)
			} else {
				assert.NoError(t, err)
			}
			assert.ElementsMatch(t, tc.expected, selected)
		})
	}
}

func Test_passwordForm(t *testing.T) {
	tests := map[string]struct {
		msgs          []tea.Msg
		runErr        error
		expected      PasswordPromptResponse
		expectedError string
	}{
		"returns the typed password": {
			msgs:     []tea.Msg{key('a'), key('b'), key('c'), enter},
			expected: PasswordPromptResponse{Prompt: true, Value: "abc"},
		},
		"returns a process interrupted error when the user aborts": {
			runErr:        huh.ErrUserAborted,
			expectedError: slackerror.ErrProcessInterrupted,
		},
		"returns the error when the form fails": {
			runErr:        errors.New("no terminal"),
			expectedError: "no terminal",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			mockRunForm(t, tc.msgs, tc.runErr)
			response, err := passwordForm(nil, t.Context(), "Password", PasswordPromptConfig{})
			if tc.expectedError != "" {
				assert.ErrorContains(t, err, tc.expectedError)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tc.expected, response)
		})
	}
}

func Test_selectForm(t *testing.T) {
	tests := map[string]struct {
		msgs          []tea.Msg
		runErr        error
		expected      SelectPromptResponse
		expectedError string
	}{
		"returns the selected option and its index": {
			msgs:     []tea.Msg{tea.KeyPressMsg{Code: tea.KeyDown}, enter},
			expected: SelectPromptResponse{Prompt: true, Index: 1, Option: "Bar"},
		},
		"returns a process interrupted error when the user aborts": {
			runErr:        huh.ErrUserAborted,
			expectedError: slackerror.ErrProcessInterrupted,
		},
		"returns the error when the form fails": {
			runErr:        errors.New("no terminal"),
			expectedError: "no terminal",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			mockRunForm(t, tc.msgs, tc.runErr)
			response, err := selectForm(nil, t.Context(), "Pick one", []string{"Foo", "Bar"}, SelectPromptConfig{})
			if tc.expectedError != "" {
				assert.ErrorContains(t, err, tc.expectedError)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tc.expected, response)
		})
	}
}
