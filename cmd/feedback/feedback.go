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

package feedback

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/slackapi/slack-cli/internal/api"
	"github.com/slackapi/slack-cli/internal/config"
	"github.com/slackapi/slack-cli/internal/iostreams"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/slackapi/slack-cli/internal/slacktrace"
	"github.com/slackapi/slack-cli/internal/style"
	"github.com/spf13/cobra"
)

var surveyNameFlag string
var noPromptFlag bool
var messageFlag string
var fieldFlags []string
var typeFlag string

// Feedback types describe the intent of a feedback message to help sort incoming messages
const (
	FeedbackTypeComment = "comment"
	FeedbackTypeIdea    = "idea"
	FeedbackTypeIssue   = "issue"
	FeedbackTypePraise  = "praise"
)

// feedbackTypes are the supported feedback types in the order shown in help text
var feedbackTypes = []string{
	FeedbackTypeIssue,
	FeedbackTypeIdea,
	FeedbackTypePraise,
	FeedbackTypeComment,
}

// feedbackPromptTypes are the feedback types in the order shown in the prompt
// for general feedback, starting with the default
var feedbackPromptTypes = []string{
	FeedbackTypeComment,
	FeedbackTypeIdea,
	FeedbackTypePraise,
	FeedbackTypeIssue,
}

// feedbackTypeDescriptions are displayed beneath each type in the prompt
var feedbackTypeDescriptions = map[string]string{
	FeedbackTypeComment: "General feedback",
	FeedbackTypeIdea:    "A suggestion or feature request",
	FeedbackTypeIssue:   "Something broken or not working as expected",
	FeedbackTypePraise:  "Something working well",
}

// feedbackTypeFieldName is a field name that's rejected to avoid confusion with the --type flag
const feedbackTypeFieldName = "type"

// Limits on the feedback sent with the developer.feedback API method
const (
	feedbackFieldsMax          = 20
	feedbackFieldValueLenMax   = 500
	feedbackMessageLenMax      = 3000
	feedbackFieldNamePatternRe = `^[a-z0-9_]{1,64}$`
)

var feedbackFieldNamePattern = regexp.MustCompile(feedbackFieldNamePatternRe)

type SlackSurvey struct {
	// Name is the survey identifier
	Name string
	// PromptDisplayText is displayed as the `feedback` command prompt option
	PromptDisplayText string
	// PromptDescription is displayed beneath the `feedback` command prompt option
	PromptDescription string
	// SkipQueryParams is a flag to skip adding query params to the survey URL (optional, default false)
	SkipQueryParams bool
	// URL is the survey URL
	URL url.URL
	// Config returns either the project-level or system-level survey config
	Config func(clients *shared.ClientFactory) SurveyConfigInterface
	// Frequency is how often we should ask users to complete the survey
	Frequency Frequency
	// Info prints additional information about the survey; displayed when the option is selected in `feedback`
	// Info is optional
	Info func(ctx context.Context, clients *shared.ClientFactory)
	// Ask either prints text or prompts the user to complete the survey
	// Potentially displayed after `run`/`deploy`/`doctor` (or other places where ShowSurveyMessages is called)
	Ask func(ctx context.Context, clients *shared.ClientFactory) (bool, error)
	// Run replaces opening the survey URL when the option is selected in `feedback`
	// Info is printed instead when prompts are skipped, and completion isn't recorded
	// Run is optional
	Run func(ctx context.Context, clients *shared.ClientFactory) error
}

// Frequency defines how often we want to ask the user to complete the survey
type Frequency int

const (
	Always  Frequency = iota // We always want to ask
	Once                     // Ask user to complete the survey only once
	Monthly                  // Ask user to complete the survey once a month
	Never                    // Do not ask the user to complete the survey
)

// Supported survey names
const (
	GeneralFeedback       = "general"
	SlackCLIFeedback      = "slack-cli"
	SlackPlatformFeedback = "slack-platform"
)

type SurveyConfigInterface interface {
	GetSurveyConfig(ctx context.Context, name string) (config.SurveyConfig, error)
	SetSurveyConfig(ctx context.Context, name string, surveyConfig config.SurveyConfig) error
}

// SurveyStore stores all available surveys.
// New surveys should be added here.
var SurveyStore = map[string]SlackSurvey{
	// GeneralFeedback sends a feedback message with the developer.feedback API method
	GeneralFeedback: {
		Name:              GeneralFeedback,
		PromptDisplayText: "Send feedback through the Slack CLI",
		PromptDescription: "Comments, suggestions, ideas, or appreciation",
		Info: func(ctx context.Context, clients *shared.ClientFactory) {
			clients.IO.PrintInfo(ctx, false, "%s\n%s\n",
				style.Secondary("Send comments, suggestions, ideas, or appreciation to the Slack team:"),
				style.Secondary(style.Commandf(`feedback --message "<text>" --type comment`, false)),
			)
		},
		Run:       promptFeedbackMessage,
		Frequency: Never,
		Config: func(clients *shared.ClientFactory) SurveyConfigInterface {
			return clients.Config.SystemConfig
		},
	},
	// SlackCLIFeedback asks for Slack CLI feedback using GitHub Issues
	SlackCLIFeedback: {
		Name:              SlackCLIFeedback,
		PromptDisplayText: "Post a GitHub Issue for the Slack CLI",
		PromptDescription: "Questions, issues, and feature requests for the Slack CLI",
		SkipQueryParams:   true,
		URL: url.URL{
			RawPath: "https://github.com/slackapi/slack-cli/issues",
		},
		Info: func(ctx context.Context, clients *shared.ClientFactory) {
			clients.IO.PrintInfo(ctx, false, "%s\n%s\n",
				style.Secondary("Ask questions, submit issues, or suggest features for the Slack CLI:"),
				style.Secondary(style.Highlight("https://github.com/slackapi/slack-cli/issues")),
			)
		},
		Ask: func(ctx context.Context, clients *shared.ClientFactory) (bool, error) {
			clients.IO.PrintInfo(ctx, false, "%s", style.Sectionf(style.TextSection{
				Emoji: "love_letter",
				Text:  "We would love to know how things are going",
				Secondary: []string{
					"Share your experience with " + style.Commandf("feedback", false),
				},
			}))
			return false, nil
		},
		Frequency: Never,
		Config: func(clients *shared.ClientFactory) SurveyConfigInterface {
			return clients.Config.SystemConfig
		},
	},
	// SlackPlatformFeedback asks for general developer experience feedback
	SlackPlatformFeedback: {
		Name:              SlackPlatformFeedback,
		PromptDisplayText: "Slack platform developer support",
		PromptDescription: "Request support for building with the Slack platform, Slack API, Block Kit, and more",
		URL:               url.URL{RawPath: "https://docs.slack.dev/developer-support"},
		Info: func(ctx context.Context, clients *shared.ClientFactory) {
			clients.IO.PrintInfo(ctx, false, "%s\n%s\n",
				style.Secondary("You can contact us at "+style.Highlight(supportURL)),
				style.Secondary("Or, share your experiences at "+style.Highlight("https://docs.slack.dev/developer-support")),
			)
		},
		Ask: func(ctx context.Context, clients *shared.ClientFactory) (bool, error) {
			clients.IO.PrintInfo(ctx, false, "%s", style.Sectionf(style.TextSection{
				Emoji: "love_letter",
				Text:  "We would love to know how things are going",
				Secondary: []string{
					"Share your development experience with " + style.Commandf("feedback", false),
				},
			}))
			return false, nil
		},
		Frequency: Always,
		Config: func(clients *shared.ClientFactory) SurveyConfigInterface {
			return clients.Config.SystemConfig
		},
	},
}

// SetAskedAtTimestamp writes a timestamp for when the survey was last asked to the project or system level config
func (s SlackSurvey) SetAskedAtTimestamp(ctx context.Context, clients *shared.ClientFactory) error {
	t := time.Now()
	err := s.Config(clients).SetSurveyConfig(ctx, s.Name, config.SurveyConfig{AskedAt: t.Format(time.RFC3339)})
	if err != nil {
		return err
	}
	return nil
}

// SetCompletedAtTimestamp writes a timestamp for when the survey was asked and completed to the project or system level config
func (s SlackSurvey) SetCompletedAtTimestamp(ctx context.Context, clients *shared.ClientFactory, name string) error {
	t := time.Now()
	timestamp := t.Format(time.RFC3339)
	err := s.Config(clients).SetSurveyConfig(ctx, name, config.SurveyConfig{AskedAt: timestamp, CompletedAt: timestamp})
	if err != nil {
		return err
	}
	return nil
}

// ShouldAsk returns true if we should ask the user the complete the survey
func (s SlackSurvey) ShouldAsk(cfg config.SurveyConfig) (bool, error) {
	if s.Frequency == Never {
		return false, nil
	}

	if cfg.AskedAt == "" { // survey has never been asked before
		return true, nil
	}

	if s.Frequency == Always {
		return true, nil
	}

	if s.Frequency == Once {
		return false, nil // we've already asked
	}

	t, err := time.Parse(time.RFC3339, cfg.AskedAt)
	if err != nil {
		return false, err
	}
	if s.Frequency == Monthly {
		secondsInAMonth := int64(60 * 60 * 24 * 31)
		secondsElapsedSinceAsked := time.Now().Unix() - t.Unix()
		return secondsElapsedSinceAsked > secondsInAMonth, nil // Return true if we asked over a month ago
	}

	return false, nil
}

const (
	supportURL  = "https://slack.com/help/requests/new"
	leadMessage = "Thanks for taking a moment to share your feedback!"
)

func NewFeedbackCommand(clients *shared.ClientFactory) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "feedback",
		Aliases: []string{},
		Short:   "Share feedback about your experience or project",
		Long: strings.Join([]string{
			"Help us make Slack's platform better with your feedback!",
			"",
			"Send a message to the Slack Platform team. Messages are read by the Slack team",
			"but don't receive replies, and sending one requires a login. Write a message",
			"with the --message flag, or select general feedback from the prompts. Add a",
			"--type and extra details with --field flags.",
			"",
			"Open a GitHub issue for Slack CLI questions, issues, or feature requests:",
			"https://github.com/slackapi/slack-cli/issues",
			"",
			"For help building with the Slack platform, contact developer support:",
			"https://docs.slack.dev/developer-support",
		}, "\n"),
		Example: style.ExampleCommandsf([]style.ExampleCommand{
			{Command: `feedback --message "Deploys are fast!" --type praise`, Meaning: "Send a feedback message"},
			{Command: `feedback --message "Run is slow" --type issue --field command=run`, Meaning: "Send a feedback message with extra details"},
			{Command: "feedback", Meaning: "Select how to share feedback"},
		}),
		PreRun: func(cmd *cobra.Command, args []string) {
			clients.Config.SetFlags(cmd)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			return runFeedbackCommand(ctx, clients, cmd)
		},
	}

	// Initialize flags

	surveyNames := []string{}
	for _, s := range SurveyStore {
		surveyNames = append(surveyNames, s.Name)
	}
	sort.Strings(surveyNames)
	nameFlagDescription := style.Sectionf(style.TextSection{
		Text:      "name of the feedback:",
		Secondary: surveyNames,
	})
	cmd.Flags().StringVar(&surveyNameFlag, "name", "", nameFlagDescription)
	_ = cmd.Flags().MarkHidden("name")

	cmd.Flags().BoolVar(&noPromptFlag, "no-prompt", false, "run command without prompts")
	_ = cmd.Flags().MarkHidden("no-prompt")

	cmd.Flags().StringVar(&messageFlag, "message", "", fmt.Sprintf("send a feedback message of up to %d characters", feedbackMessageLenMax))
	cmd.Flags().StringArrayVar(&fieldFlags, "field", []string{}, fmt.Sprintf("add a \"key=value\" detail to the message (up to %d)", feedbackFieldsMax))
	cmd.Flags().StringVar(&typeFlag, "type", FeedbackTypeComment, fmt.Sprintf("type of the message: %s", strings.Join(feedbackTypes, ", ")))

	return cmd
}

// runFeedbackCommand will send a feedback message or open the user's browser to the feedback survey webpage.
func runFeedbackCommand(ctx context.Context, clients *shared.ClientFactory, cmd *cobra.Command) error {
	printDeprecatedFlagWarnings(cmd)

	if cmd.Flags().Changed("message") {
		if cmd.Flags().Changed("name") {
			return slackerror.New(slackerror.ErrMismatchedFlags).
				WithMessage("The --message and --name flags cannot be used together").
				WithRemediation("Send a message with %s", style.Highlight(`--message "<text>"`))
		}
		return sendFeedbackMessage(ctx, clients, messageFlag, typeFlag, fieldFlags)
	}
	if len(fieldFlags) > 0 || cmd.Flags().Changed("type") {
		return slackerror.New(slackerror.ErrMissingFlag).
			WithMessage("The --field and --type flags require a --message flag").
			WithRemediation("Include the feedback message with %s", style.Highlight(`--message "<text>"`))
	}

	if len(SurveyStore) == 0 {
		clients.IO.PrintInfo(ctx, false, "No feedback options currently available; please try again later")
		return nil
	}

	surveyNames, surveyPromptOptions, surveyPromptDescriptions := initSurveyOpts(ctx, clients, SurveyStore)

	if _, ok := SurveyStore[surveyNameFlag]; !ok && surveyNameFlag != "" {
		return slackerror.New(slackerror.ErrFeedbackNameInvalid).
			WithMessage("Invalid feedback name provided: %s", surveyNameFlag)
	}

	clients.IO.PrintInfo(ctx, false, "%s", style.Sectionf(style.TextSection{
		Emoji: "love_letter",
		Text:  leadMessage,
	}))

	var err error

	surveyName := surveyNameFlag
	if surveyName == "" {
		switch {
		case len(surveyNames) == 1:
			surveyName = surveyNames[0]
		case skipPrompts(clients):
			// Show every feedback option since none can be chosen without a prompt
			for i, name := range surveyNames {
				if i > 0 {
					clients.IO.PrintInfo(ctx, false, "")
				}
				if err := printSurvey(ctx, clients, SurveyStore[name]); err != nil {
					return err
				}
			}
			return nil
		default:
			surveyName, err = chooseSurveyPrompt(ctx, clients, surveyNames, surveyPromptOptions, surveyPromptDescriptions)
			if err != nil {
				return err
			}
		}
	}

	err = executeSurvey(ctx, clients, SurveyStore[surveyName])
	if err != nil {
		return err
	}

	return nil
}

// skipPrompts returns true if the feedback command should run without prompts
func skipPrompts(clients *shared.ClientFactory) bool {
	return clients.Config.ForceFlag || noPromptFlag
}

// printDeprecatedFlagWarnings prints a warning for each deprecated flag that is used
//
// DEPRECATED(semver:major): Remove the --name and --no-prompt flags
func printDeprecatedFlagWarnings(cmd *cobra.Command) {
	if cmd.Flags().Changed("name") {
		cmd.PrintErrf("%s", style.Sectionf(style.TextSection{
			Emoji: "construction",
			Text:  "Deprecation of --name",
			Secondary: []string{
				"The --name flag is deprecated and will be removed in a future release",
				fmt.Sprintf("Send a message with %s or choose a feedback option with %s", style.Commandf(`feedback --message "<text>"`, false), style.Commandf("feedback", false)),
			},
		}))
	}
	if cmd.Flags().Changed("no-prompt") {
		cmd.PrintErrf("%s", style.Sectionf(style.TextSection{
			Emoji: "construction",
			Text:  "Deprecation of --no-prompt",
			Secondary: []string{
				"The --no-prompt flag is deprecated and will be removed in a future release",
				fmt.Sprintf("Run without prompts using %s", style.Highlight("--force")),
			},
		}))
	}
}

// initSurveyOpts prepares prompt options based on the survey store
func initSurveyOpts(ctx context.Context, clients *shared.ClientFactory, surveys map[string]SlackSurvey) ([]string, []string, []string) {
	var sortedSurveys []SlackSurvey

	// Sort survey options consistently
	for _, s := range surveys {
		sortedSurveys = append(sortedSurveys, s)
	}
	sort.Slice(sortedSurveys, func(i, j int) bool {
		// General feedback is listed first as the default option
		if (sortedSurveys[i].Name == GeneralFeedback) != (sortedSurveys[j].Name == GeneralFeedback) {
			return sortedSurveys[i].Name == GeneralFeedback
		}
		return sortedSurveys[i].PromptDisplayText < sortedSurveys[j].PromptDisplayText
	})

	// Initialize survey options
	var names []string
	var opts []string
	var descriptions []string
	for _, s := range sortedSurveys {
		if s.Config == nil {
			clients.IO.PrintDebug(ctx, "survey config not set; skipping %s", s.Name)
			continue
		}
		names = append(names, s.Name)
		opts = append(opts, s.PromptDisplayText)
		descriptions = append(descriptions, surveyPromptDescription(ctx, clients, s))
	}

	return names, opts, descriptions
}

// surveyPromptDescription returns the survey description with the date the
// survey was last completed, if it has been
func surveyPromptDescription(ctx context.Context, clients *shared.ClientFactory, s SlackSurvey) string {
	cfg, err := s.Config(clients).GetSurveyConfig(ctx, s.Name)
	if err != nil {
		if !slackerror.IsErrorType(err, slackerror.ErrSurveyConfigNotFound) {
			clients.IO.PrintDebug(ctx, "Error getting survey config for %s: %s", s.Name, err)
		}
		return s.PromptDescription
	}
	if cfg.CompletedAt == "" {
		return s.PromptDescription
	}
	t, err := time.Parse(time.RFC3339, cfg.CompletedAt)
	if err != nil {
		clients.IO.PrintDebug(ctx, "%s", err.Error())
		return s.PromptDescription
	}
	completed := fmt.Sprintf("(completed %s)", t.Format("January 2, 2006"))
	return strings.TrimSpace(s.PromptDescription + " " + completed)
}

// executeSurvey prints a message, opens the survey URL and marks the survey as completed
func executeSurvey(ctx context.Context, clients *shared.ClientFactory, s SlackSurvey) error {
	if s.Run != nil {
		clients.IO.PrintTrace(ctx, slacktrace.FeedbackMessage, s.Name)
		if skipPrompts(clients) {
			if s.Info != nil {
				s.Info(ctx, clients)
			}
			return nil
		}
		return s.Run(ctx, clients)
	}

	// Display survey info
	if s.Info != nil {
		s.Info(ctx, clients)
	}

	clients.IO.PrintTrace(ctx, slacktrace.FeedbackMessage, s.Name)

	var err error
	var ok bool
	if !skipPrompts(clients) {
		ok, err = clients.IO.ConfirmPrompt(ctx, "Open in browser?", iostreams.ConfirmPromptConfig{
			Default: true,
		})
		if err != nil {
			return err
		}
	}

	url, err := surveyURL(ctx, clients, s)
	if err != nil {
		return err
	}

	if ok { // Open survey in browser
		clients.Browser().OpenURL(url)
	} else { // Print survey URL
		clients.IO.PrintInfo(ctx, false, "Feedback URL: \n%s", style.Secondary(url))
	}

	// Record completion
	return s.SetCompletedAtTimestamp(ctx, clients, s.Name)
}

// printSurvey prints the survey info and URL without marking the survey as completed
func printSurvey(ctx context.Context, clients *shared.ClientFactory, s SlackSurvey) error {
	if s.Info != nil {
		s.Info(ctx, clients)
	}
	clients.IO.PrintTrace(ctx, slacktrace.FeedbackMessage, s.Name)
	if s.Run != nil {
		return nil
	}
	url, err := surveyURL(ctx, clients, s)
	if err != nil {
		return err
	}
	clients.IO.PrintInfo(ctx, false, "Feedback URL: \n%s", style.Secondary(url))
	return nil
}

// surveyURL returns the survey URL with query params unless the survey skips them
func surveyURL(ctx context.Context, clients *shared.ClientFactory, s SlackSurvey) (string, error) {
	if s.SkipQueryParams {
		return s.URL.RawPath, nil
	}
	return addQueryParams(ctx, clients, s.URL.RawPath)
}

// sendFeedbackMessage sends the feedback message and fields with the developer.feedback API method
func sendFeedbackMessage(ctx context.Context, clients *shared.ClientFactory, message string, feedbackType string, fieldArgs []string) error {
	message, err := validateFeedbackMessage(message)
	if err != nil {
		return err
	}
	feedbackType = strings.ToLower(strings.TrimSpace(feedbackType))
	if !slices.Contains(feedbackTypes, feedbackType) {
		return slackerror.New(slackerror.ErrInvalidFlag).
			WithMessage("The feedback type is invalid: %s", feedbackType).
			WithRemediation("Choose a --type of %s", strings.Join(feedbackTypes, ", "))
	}
	fields, err := parseFeedbackFields(fieldArgs)
	if err != nil {
		return err
	}

	auth, err := getFeedbackAuth(ctx, clients)
	if err != nil {
		return err
	}

	return postFeedbackMessage(ctx, clients, auth, api.FeedbackRequest{
		Message: message,
		Type:    feedbackType,
		Fields:  fields,
	})
}

// promptFeedbackMessage prompts for the type and message of feedback to send
// with the developer.feedback API method
func promptFeedbackMessage(ctx context.Context, clients *shared.ClientFactory) error {
	auth, err := getFeedbackAuth(ctx, clients)
	if err != nil {
		return err
	}

	selection, err := clients.IO.SelectPrompt(ctx, "Type of feedback", feedbackPromptTypes,
		iostreams.SelectPromptConfig{
			Required: true,
			Description: func(value string, index int) string {
				return feedbackTypeDescriptions[value]
			},
		})
	if err != nil {
		return err
	}
	feedbackType := selection.Option
	if selection.Prompt {
		feedbackType = feedbackPromptTypes[selection.Index]
	}

	message, err := clients.IO.InputPrompt(ctx, "Share your feedback", iostreams.InputPromptConfig{
		Required: true,
	})
	if err != nil {
		return err
	}
	message, err = validateFeedbackMessage(message)
	if err != nil {
		return err
	}

	return postFeedbackMessage(ctx, clients, auth, api.FeedbackRequest{
		Message: message,
		Type:    feedbackType,
	})
}

// validateFeedbackMessage returns the trimmed message or an error if the
// message is empty or too long
func validateFeedbackMessage(message string) (string, error) {
	message = strings.TrimSpace(message)
	if message == "" {
		return "", slackerror.New(slackerror.ErrMissingFlag).
			WithMessage("The feedback message cannot be empty").
			WithRemediation("Include the feedback message with %s", style.Highlight(`--message "<text>"`))
	}
	if utf8.RuneCountInString(message) > feedbackMessageLenMax {
		return "", slackerror.New(slackerror.ErrInvalidFlag).
			WithMessage("The feedback message must be %d characters or fewer", feedbackMessageLenMax)
	}
	return message, nil
}

// postFeedbackMessage sends the feedback request and prints the outcome
func postFeedbackMessage(ctx context.Context, clients *shared.ClientFactory, auth *types.SlackAuth, req api.FeedbackRequest) error {
	err := clients.API().SendFeedback(ctx, auth.Token, req)
	if err != nil {
		slackErr := slackerror.ToSlackError(err)
		switch slackErr.Code {
		case slackerror.ErrRatelimited:
			return slackErr.
				WithMessage("The daily limit of feedback messages was reached").
				WithRemediation("Try again tomorrow, or share feedback another way with %s", style.Commandf("feedback", false))
		case slackerror.ErrInvalidAuth:
			return slackErr.
				WithMessage("Feedback must be sent with a Slack CLI login token").
				WithRemediation("Log in with %s, or share feedback another way with %s", style.Commandf("login", false), style.Commandf("feedback", false))
		}
		return slackErr
	}

	clients.IO.PrintInfo(ctx, false, "\n%s", style.Sectionf(style.TextSection{
		Emoji: "love_letter",
		Text:  "Feedback Sent",
		Secondary: []string{
			leadMessage,
			"Messages are read by the Slack team but don't receive replies",
		},
	}))
	return nil
}

// parseFeedbackFields converts "key=value" arguments into the fields sent with feedback.
// A "type" field is rejected since the --type flag sets the type of feedback.
func parseFeedbackFields(fieldArgs []string) (map[string]string, error) {
	fields := map[string]string{}
	for _, arg := range fieldArgs {
		key, value, ok := strings.Cut(arg, "=")
		if !ok {
			return nil, slackerror.New(slackerror.ErrInvalidFlag).
				WithMessage("The --field flag must be formatted as \"key=value\": %s", arg)
		}
		if !feedbackFieldNamePattern.MatchString(key) {
			return nil, slackerror.New(slackerror.ErrInvalidFieldName).
				WithMessage("The feedback field name is invalid: %s", key)
		}
		if key == feedbackTypeFieldName {
			return nil, slackerror.New(slackerror.ErrInvalidFieldName).
				WithMessage("The feedback field name is reserved: %s", key).
				WithRemediation("Set the type of feedback with the --type flag")
		}
		if _, exists := fields[key]; exists {
			return nil, slackerror.New(slackerror.ErrInvalidFlag).
				WithMessage("The feedback field was provided more than once: %s", key)
		}
		if utf8.RuneCountInString(value) > feedbackFieldValueLenMax {
			return nil, slackerror.New(slackerror.ErrInvalidFlag).
				WithMessage("The value of the feedback field %s must be %d characters or fewer", key, feedbackFieldValueLenMax)
		}
		fields[key] = value
	}
	if len(fields) > feedbackFieldsMax {
		return nil, slackerror.New(slackerror.ErrTooManyFields).
			WithMessage("At most %d feedback fields can be provided but %d were given", feedbackFieldsMax, len(fields))
	}
	return fields, nil
}

// getFeedbackAuth returns the login used to send feedback from the --token or
// --team flags, the only login, or a selection prompt between logins
func getFeedbackAuth(ctx context.Context, clients *shared.ClientFactory) (*types.SlackAuth, error) {
	if clients.Config.TokenFlag != "" {
		auth, err := clients.Auth().AuthWithToken(ctx, clients.Config.TokenFlag)
		if err != nil {
			return nil, err
		}
		return &auth, nil
	}
	auths, err := clients.Auth().Auths(ctx)
	if err != nil {
		return nil, err
	}
	if len(auths) == 0 {
		return nil, slackerror.New(slackerror.ErrNotAuthed).
			WithMessage("You must be logged in to send a feedback message").
			WithRemediation("Log in with %s, or share feedback without logging in with %s", style.Commandf("login", false), style.Commandf("feedback", false))
	}
	return clients.Prompts.PromptTeamSlackAuth(ctx, clients, "Select a team to send feedback from", nil)
}

// chooseSurveyPrompt prompts the user to select a survey
func chooseSurveyPrompt(ctx context.Context, clients *shared.ClientFactory, surveyNames []string, surveyPromptOptions []string, surveyPromptDescriptions []string) (string, error) {
	msg := "Feedback options"

	var survey string
	selection, err := clients.IO.SelectPrompt(ctx, msg, surveyPromptOptions,
		iostreams.SelectPromptConfig{
			Flag:     clients.Config.Flags.Lookup("name"),
			Required: true,
			PageSize: 4,
			Description: func(value string, index int) string {
				if index < len(surveyPromptDescriptions) {
					return surveyPromptDescriptions[index]
				}
				return ""
			}})
	if err != nil {
		return "", err
	} else if selection.Flag {
		survey = selection.Option
	} else if selection.Prompt {
		survey = surveyNames[selection.Index]
	}

	return survey, nil
}

// addQueryParams adds common query params to the survey URL for tracking
func addQueryParams(ctx context.Context, clients *shared.ClientFactory, originalURL string) (string, error) {
	u, err := url.Parse(originalURL)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("utm_medium", "cli")
	q.Set("utm_source", "cli")

	systemID, err := clients.Config.SystemConfig.GetSystemID(ctx)
	if err != nil {
		return "", err
	}
	q.Set("system_id", systemID)

	projectID, err := clients.Config.ProjectConfig.GetProjectID(ctx)
	if err == nil {
		q.Set("project_id", projectID)
	}

	u.RawQuery = q.Encode()
	return u.String(), nil
}

// ShowSurveyMessages displays a message or prompt for feedback for one or more surveys
func ShowSurveyMessages(ctx context.Context, clients *shared.ClientFactory) error {
	for _, s := range SurveyStore {
		cfg, err := s.Config(clients).GetSurveyConfig(ctx, s.Name)
		if err != nil {
			if !slackerror.IsErrorType(err, slackerror.ErrSurveyConfigNotFound) {
				clients.IO.PrintDebug(ctx, "Error getting survey config for %s: %s", s.Name, err)
				continue
			}
		}
		ok, err := s.ShouldAsk(cfg)
		if err != nil {
			clients.IO.PrintDebug(ctx, "Error checking survey config for %s: %s", s.Name, err)
			continue
		}
		if !ok {
			continue
		}
		shouldExecuteSurvey, err := s.Ask(ctx, clients)
		if err != nil {
			return err
		}
		if !shouldExecuteSurvey {
			err = s.SetAskedAtTimestamp(ctx, clients)
			if err != nil {
				return err
			}
			continue
		}
		err = executeSurvey(ctx, clients, s)
		if err != nil {
			return err
		}
	}
	return nil
}

// ShowFeedbackMessageOnTerminate prints a message asking for user feedback when
// an interrupt signal is received, flushing the ^C ctrl+C character in the process.
func ShowFeedbackMessageOnTerminate(ctx context.Context, clients *shared.ClientFactory) {
	err := ShowSurveyMessages(ctx, clients)
	if err != nil {
		clients.IO.PrintError(ctx, "%s", err.Error())
	}
}
