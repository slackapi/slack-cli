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

package help

import (
	"testing"

	"github.com/slackapi/slack-cli/internal/cmdutil"
	"github.com/slackapi/slack-cli/internal/experiment"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/style"
	"github.com/slackapi/slack-cli/test/testutil"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
)

func TestHelpFunc(t *testing.T) {
	tests := map[string]struct {
		exampleCommands       []style.ExampleCommand
		experiments           []string
		envVars               map[string]string
		subcommand            bool
		expectedOutput        []string
		expectedErrorOutput   []string
		unexpectedErrorOutput []string
	}{
		"basic command information is included": {
			expectedOutput: []string{
				"USAGE",
				"$ root [flags]",
				"ALIASES",
				"root, su",
				"SUBCOMMANDS",
				"demo        A short command",
				"FLAGS",
				"--help   mock help flag",
				"EXPERIMENTS",
				"None",
			},
		},
		"examples are included in output": {
			exampleCommands: []style.ExampleCommand{
				{Command: "root", Meaning: "Eat more dirt"},
			},
			expectedOutput: []string{
				"EXAMPLE",
				"$ " + cmdutil.GetProcessName() + " root  # Eat more dirt",
			},
		},
		"experiments are included in output": {
			experiments: []string{"placeholder", "unknown"},
			expectedOutput: []string{
				"EXPERIMENTS",
				"placeholder",
				"unknown (invalid)",
			},
		},
		"both plugin hints are emitted on root help inside claude code": {
			envVars:             map[string]string{"CLAUDECODE": "1"},
			expectedErrorOutput: []string{"claude-code-hint", "Coding agents: If the Slack plugin isn't installed"},
		},
		"the agent plugin hint is emitted on root help inside other agents": {
			envVars:               map[string]string{"CODEX_CI": "1"},
			expectedErrorOutput:   []string{"Coding agents: If the Slack plugin isn't installed"},
			unexpectedErrorOutput: []string{"claude-code-hint"},
		},
		"the agent plugin hint is not emitted on subcommand help": {
			envVars:               map[string]string{"CODEX_CI": "1"},
			subcommand:            true,
			unexpectedErrorOutput: []string{"Coding agents:"},
		},
		"no plugin hint is emitted outside coding agents": {
			unexpectedErrorOutput: []string{"claude-code-hint", "Coding agents:"},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Remove any enabled experiments during the test and restore afterward
			var _EnabledExperiments = experiment.EnabledExperiments
			experiment.EnabledExperiments = []experiment.Experiment{}
			defer func() {
				// Restore original EnabledExperiments
				experiment.EnabledExperiments = _EnabledExperiments
			}()
			for _, name := range []string{"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "CODEX_CI", "GEMINI_CLI", "CLINE_ACTIVE", "CURSOR_AGENT", "OPENCODE", "AGENT"} {
				t.Setenv(name, "")
			}
			for name, value := range tc.envVars {
				t.Setenv(name, value)
			}

			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.AddDefaultMocks()
			clientsMock.Config.ExperimentsFlag = tc.experiments
			rootCmd := &cobra.Command{
				Use:     "root",
				Aliases: []string{"su"},
				Run:     func(cmd *cobra.Command, args []string) {},
				Example: style.ExampleCommandsf(tc.exampleCommands),
			}
			subCommand := &cobra.Command{
				Use:   "demo",
				Short: "A short command",
				Run:   func(cmd *cobra.Command, args []string) {},
			}
			rootCmd.AddCommand(subCommand)
			rootCmd.SetContext(ctx)
			subCommand.SetContext(ctx)
			rootCmd.Flags().Bool("help", true, "mock help flag")
			clientsMock.Config.SetFlags(rootCmd)
			testutil.MockCmdIO(clientsMock.IO, rootCmd)
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())

			helpFunc := HelpFunc(clients, map[string]string{})
			if tc.subcommand {
				helpFunc(subCommand, []string{})
			} else {
				helpFunc(rootCmd, []string{})
			}
			for _, expectedString := range tc.expectedOutput {
				assert.Contains(t, clientsMock.GetStdoutOutput(), expectedString)
			}
			for _, expectedString := range tc.expectedErrorOutput {
				assert.Contains(t, clientsMock.GetStderrOutput(), expectedString)
			}
			for _, unexpectedString := range tc.unexpectedErrorOutput {
				assert.NotContains(t, clientsMock.GetStderrOutput(), unexpectedString)
			}
		})
	}
}
