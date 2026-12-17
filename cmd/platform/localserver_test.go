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

package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/radovskyb/watcher"
	"github.com/slackapi/slack-cli/internal/api"
	"github.com/slackapi/slack-cli/internal/config"
	"github.com/slackapi/slack-cli/internal/hooks"
	"github.com/slackapi/slack-cli/internal/pkg/apps"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

var WebsocketDialerDial = &websocketDialerDial

func Test_LocalServer_Start(t *testing.T) {
	for name, tc := range map[string]struct {
		Setup      func(t *testing.T, cm *shared.ClientsMock, clients *shared.ClientFactory, conn *WebSocketConnMock)
		Test       func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, server *LocalServer, conn *WebSocketConnMock)
		wsHandler  func(w http.ResponseWriter, r *http.Request)
		fakeDialer func(conn *WebSocketConnMock) func(d *websocket.Dialer, urlStr string,
			requestHeader http.Header) (WebSocketConnection, *http.Response, error)
	}{
		"should return an error if there was a problem asking for a WebSocket connection URL": {
			Setup: func(t *testing.T, cm *shared.ClientsMock, clients *shared.ClientFactory, conn *WebSocketConnMock) {
				cm.API.On("ConnectionsOpen", mock.Anything, mock.Anything).Return(api.AppsConnectionsOpenResult{}, slackerror.New("no can do, pipes are clogged"))
			},
			Test: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, server *LocalServer, conn *WebSocketConnMock) {
				require.ErrorContains(t, server.Start(ctx), "pipes are clogged")
			},
		},
		"should return an error if there was a problem connecting to a WebSocket connection URL": {
			wsHandler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(500)
			},
			Test: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, server *LocalServer, conn *WebSocketConnMock) {
				require.ErrorContains(t, server.Start(ctx), "bad handshake")
			},
		},
		"should return an error if there was a problem reading from WebSocket": {
			Setup: func(t *testing.T, cm *shared.ClientsMock, clients *shared.ClientFactory, conn *WebSocketConnMock) {
				conn.On("ReadMessage").Return(0, []byte{}, slackerror.New("oh no"))
			},
			fakeDialer: func(conn *WebSocketConnMock) func(d *websocket.Dialer, urlStr string, requestHeader http.Header) (WebSocketConnection, *http.Response, error) {
				return func(d *websocket.Dialer, urlStr string, requestHeader http.Header) (WebSocketConnection, *http.Response, error) {
					return conn, nil, nil
				}
			},
			Test: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, server *LocalServer, conn *WebSocketConnMock) {
				require.ErrorContains(t, server.Start(ctx), "oh no")
			},
		},
		"should re-establish connection if disconnect message received": {
			Setup: func(t *testing.T, cm *shared.ClientsMock, clients *shared.ClientFactory, conn *WebSocketConnMock) {
				conn.On("ReadMessage").Return(websocket.TextMessage, []byte("{\"type\":\"disconnect\"}"), nil).Once()
				conn.On("ReadMessage").Return(websocket.CloseMessage, []byte{}, &websocket.CloseError{Code: websocket.CloseNormalClosure, Text: "byebye"}).Once()
			},
			fakeDialer: func(conn *WebSocketConnMock) func(d *websocket.Dialer, urlStr string, requestHeader http.Header) (WebSocketConnection, *http.Response, error) {
				return func(d *websocket.Dialer, urlStr string, requestHeader http.Header) (WebSocketConnection, *http.Response, error) {
					return conn, nil, nil
				}
			},
			Test: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, server *LocalServer, conn *WebSocketConnMock) {
				require.ErrorContains(t, server.Start(ctx), slackerror.ErrLocalAppRunCleanExit)
				// Once to re-establish post-disconnect message and once when close message received
				conn.AssertNumberOfCalls(t, "Close", 2)
			},
		},
		"should re-establish connection if unexpected, non-JSON response received": {
			Setup: func(t *testing.T, cm *shared.ClientsMock, clients *shared.ClientFactory, conn *WebSocketConnMock) {
				cm.Config.DebugEnabled = true
				// Simulate TWO bad messages received, followed by a close message
				conn.On("ReadMessage").Return(websocket.TextMessage, []byte("CANCELLED: Failed to read message"), nil).Once()
				conn.On("ReadMessage").Return(websocket.TextMessage, []byte("CANCELLED: Failed to read message"), nil).Once()
				conn.On("ReadMessage").Return(websocket.CloseMessage, []byte{}, &websocket.CloseError{Code: websocket.CloseNormalClosure, Text: "byebye"}).Once()
			},
			fakeDialer: func(conn *WebSocketConnMock) func(d *websocket.Dialer, urlStr string, requestHeader http.Header) (WebSocketConnection, *http.Response, error) {
				return func(d *websocket.Dialer, urlStr string, requestHeader http.Header) (WebSocketConnection, *http.Response, error) {
					return conn, nil, nil
				}
			},
			Test: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, server *LocalServer, conn *WebSocketConnMock) {
				require.ErrorContains(t, server.Start(ctx), slackerror.ErrLocalAppRunCleanExit)
				// Expectation is each WS message we configured in Setup
				// would cause the TCP connection to be closed (3 times)
				// but the connection should be re-established only twice (once for each simulated error)
				conn.AssertNumberOfCalls(t, "Close", 3)
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			wsFakeURL := "http://slack.com/websocketzzzz"
			if tc.wsHandler != nil {
				ts := httptest.NewServer(http.HandlerFunc(tc.wsHandler))
				defer ts.Close()
				wsFakeURL = "ws" + strings.TrimPrefix(ts.URL, "http")
			}
			// Create mocks
			ctx := slackcontext.MockContext(t.Context())
			conn := NewWebSocketConnMock()
			clientsMock := shared.NewClientsMock()
			// Create clients that is mocked for testing
			clients := shared.NewClientFactory(clientsMock.MockClientFactory(), func(cf *shared.ClientFactory) {
				cf.SDKConfig = hooks.NewSDKConfigMock()
			})
			if tc.Setup != nil {
				tc.Setup(t, clientsMock, clients, conn)
			}
			clientsMock.API.On("ConnectionsOpen", mock.Anything, mock.Anything).Return(api.AppsConnectionsOpenResult{URL: wsFakeURL}, nil)
			// Setup default mock actions
			conn.AddDefaultMocks()
			clientsMock.AddDefaultMocks()
			localContext := LocalHostedContext{
				BotAccessToken: "ABC1234",
				AppID:          "A12345",
				TeamID:         "justiceleague",
			}
			server := LocalServer{
				clients:            clients,
				token:              "ABC123",
				localHostedContext: localContext,
				cliConfig:          clients.SDKConfig,
				appFilePath:        "",
				Connection:         conn,
				delegateCmd:        nil,
				delegateCmdMutex:   sync.Mutex{},
			}
			if tc.fakeDialer != nil {
				orig := *WebsocketDialerDial
				websocketDialerDial = tc.fakeDialer(conn)
				defer func() {
					websocketDialerDial = orig
				}()
			}

			tc.Test(t, ctx, clientsMock, &server, conn)
		})
	}
}

// fakeShellExec records the start hook command and returns the mock command
type fakeShellExec struct {
	cmd  *hooks.MockCommand
	env  []string
	name string
	args []string
}

func (e *fakeShellExec) Command(env []string, stdout io.Writer, stderr io.Writer, stdin io.Reader, name string, arg ...string) hooks.ShellCommand {
	e.env = env
	e.name = name
	e.args = arg
	return e.cmd
}

func Test_LocalServer_StartDelegate(t *testing.T) {
	for name, tc := range map[string]struct {
		startHook     hooks.HookScript
		appFilePath   string
		cmdErr        error
		expectedErr   string
		expectedName  string
		expectedArgs  []string
		expectedEnv   []string
		expectCommand bool
		defaultExec   bool
	}{
		"runs the start hook with the app tokens in the environment": {
			startHook:     hooks.HookScript{Name: "start", Command: "npm run start --silent"},
			expectedName:  "npm",
			expectedArgs:  []string{"run", "start", "--silent"},
			expectedEnv:   []string{"SLACK_CLI_XAPP=xapp-123", "SLACK_CLI_XOXB=xoxb-123"},
			expectCommand: true,
		},
		"sets the app path in the environment when one is configured": {
			startHook:     hooks.HookScript{Name: "start", Command: "python3 app.py"},
			appFilePath:   "src/app.py",
			expectedName:  "python3",
			expectedArgs:  []string{"app.py"},
			expectedEnv:   []string{"SLACK_APP_PATH=src/app.py", "SLACK_CLI_CUSTOM_FILE_PATH=src/app.py"},
			expectCommand: true,
		},
		"returns an error when the start hook is not found": {
			startHook:   hooks.HookScript{Name: "start", Command: ""},
			expectedErr: slackerror.ErrSDKHookNotFound,
		},
		"returns an error when the start hook is not found without a shell runner set": {
			startHook:   hooks.HookScript{Name: "start", Command: ""},
			expectedErr: slackerror.ErrSDKHookNotFound,
			defaultExec: true,
		},
		"returns an error when the start hook exits with an error": {
			startHook:     hooks.HookScript{Name: "start", Command: "deno task start"},
			cmdErr:        fmt.Errorf("start failed"),
			expectedErr:   slackerror.ErrSDKHookInvocationFailed,
			expectedName:  "deno",
			expectedArgs:  []string{"task", "start"},
			expectCommand: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory(), func(cf *shared.ClientFactory) {
				cf.SDKConfig = hooks.NewSDKConfigMock()
			})
			clients.SDKConfig.Hooks.Start = tc.startHook
			shellExec := &fakeShellExec{cmd: &hooks.MockCommand{Err: tc.cmdErr}}
			server := LocalServer{
				clients:            clients,
				token:              "xapp-123",
				localHostedContext: LocalHostedContext{BotAccessToken: "xoxb-123"},
				appFilePath:        tc.appFilePath,
				shellExec:          shellExec,
			}
			if tc.defaultExec {
				server.shellExec = nil
			}
			err := server.StartDelegate(ctx)
			if tc.expectedErr != "" {
				assert.Equal(t, tc.expectedErr, slackerror.ToSlackError(err).Code)
			} else {
				assert.NoError(t, err)
			}
			if tc.expectCommand {
				assert.Equal(t, tc.expectedName, shellExec.name)
				assert.Equal(t, tc.expectedArgs, shellExec.args)
				for _, env := range tc.expectedEnv {
					assert.Contains(t, shellExec.env, env)
				}
				assert.Equal(t, shellExec.cmd, server.delegateCmd)
			} else {
				assert.Empty(t, shellExec.name)
			}
		})
	}
}

func Test_LocalServer_Listen(t *testing.T) {
	for name, tc := range map[string]struct {
		Setup func(t *testing.T, cm *shared.ClientsMock, clients *shared.ClientFactory, conn *WebSocketConnMock)
		Test  func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, server *LocalServer, conn *WebSocketConnMock)
	}{
		"should return and send special clean exit error if context is canceled": {
			Test: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, server *LocalServer, conn *WebSocketConnMock) {
				ctx2, cancel := context.WithCancel(ctx)
				cancel()
				errChan := make(chan error)
				done := make(chan bool)
				go server.Listen(ctx2, errChan, done)
				select {
				case err := <-errChan:
					assert.True(t, slackerror.Is(err, slackerror.ErrLocalAppRunCleanExit))
				case <-done:
					assert.Fail(t, "unexpected done channel signalled")
				}
			},
		},
		"should return and send an error if ReadMessage has an unexpected error": {
			Setup: func(t *testing.T, cm *shared.ClientsMock, clients *shared.ClientFactory, conn *WebSocketConnMock) {
				conn.On("ReadMessage").Return(0, []byte{}, slackerror.New("oh no"))
			},
			Test: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, server *LocalServer, conn *WebSocketConnMock) {
				errChan := make(chan error)
				done := make(chan bool)
				go server.Listen(ctx, errChan, done)
				select {
				case err := <-errChan:
					assert.ErrorContains(t, err, "oh no")
				case <-done:
					assert.Fail(t, "unexpected done channel signalled")
				}
			},
		},
		"should return and send special clean exit error if ReadMessage receives a normal closure message": {
			Setup: func(t *testing.T, cm *shared.ClientsMock, clients *shared.ClientFactory, conn *WebSocketConnMock) {
				conn.On("ReadMessage").Return(websocket.CloseMessage, []byte{}, &websocket.CloseError{Code: websocket.CloseNormalClosure, Text: "byebye"})
			},
			Test: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, server *LocalServer, conn *WebSocketConnMock) {
				errChan := make(chan error)
				done := make(chan bool)
				go server.Listen(ctx, errChan, done)
				select {
				case err := <-errChan:
					assert.True(t, slackerror.Is(err, slackerror.ErrLocalAppRunCleanExit))
				case <-done:
					assert.Fail(t, "unexpected done channel signalled")
				}
			},
		},
		"should signal done=false (signalling a 'plz re-restablish socket connection') if we receive a non-JSON message": {
			Setup: func(t *testing.T, cm *shared.ClientsMock, clients *shared.ClientFactory, conn *WebSocketConnMock) {
				conn.On("ReadMessage").Return(websocket.TextMessage, []byte("cache_error"), nil)
			},
			Test: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, server *LocalServer, conn *WebSocketConnMock) {
				errChan := make(chan error)
				done := make(chan bool)
				go server.Listen(ctx, errChan, done)
				select {
				case err := <-errChan:
					assert.Nil(t, err)
				case quit := <-done:
					assert.False(t, quit)
				}
			},
		},
		"should return and send on done if a disconnect message type is received": {
			Setup: func(t *testing.T, cm *shared.ClientsMock, clients *shared.ClientFactory, conn *WebSocketConnMock) {
				conn.On("ReadMessage").Return(websocket.TextMessage, []byte("{\"type\":\"disconnect\"}"), nil)
			},
			Test: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, server *LocalServer, conn *WebSocketConnMock) {
				errChan := make(chan error)
				done := make(chan bool)
				go server.Listen(ctx, errChan, done)
				select {
				case err := <-errChan:
					assert.Fail(t, "unexpected err channel signalled", err)
				case quit := <-done:
					assert.False(t, quit)
				}
			},
		},
		"should return and send an error if there was a problem retrieving the SDK start hook": {
			Setup: func(t *testing.T, cm *shared.ClientsMock, clients *shared.ClientFactory, conn *WebSocketConnMock) {
				conn.On("ReadMessage").Return(websocket.TextMessage, []byte("{\"type\":\"event\",\"payload\":{}}"), nil)
				// Force the start hook to return an error
				// TODO: should probably create a hookscript mock instead of doing this.
				clients.SDKConfig.Hooks.Start = hooks.HookScript{Command: "", Name: "start"}
			},
			Test: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, server *LocalServer, conn *WebSocketConnMock) {
				errChan := make(chan error)
				done := make(chan bool)
				go server.Listen(ctx, errChan, done)
				select {
				case err := <-errChan:
					assert.ErrorContains(t, err, "command for 'start' was not found")
				case <-done:
					assert.Fail(t, "unexpected done channel signalled")
				}
			},
		},
		"should send a websocket response message if socket event message received was passed to start hook and hook returns successfully": {
			Setup: func(t *testing.T, cm *shared.ClientsMock, clients *shared.ClientFactory, conn *WebSocketConnMock) {
				// TODO: should probably create a hookscript mock instead of doing this.
				clients.SDKConfig.Hooks.Start = hooks.HookScript{Command: "echo '{}'", Name: "start"}
				// Simulate receiving an event, then a disconnect message
				conn.On("ReadMessage").Return(websocket.TextMessage, []byte("{\"type\":\"event\",\"payload\":{}}"), nil).Once()
				conn.On("ReadMessage").Return(websocket.TextMessage, []byte("{\"type\":\"disconnect\"}"), nil).Once()
				cm.HookExecutor.On("Execute", mock.Anything, mock.Anything).Return("{}", nil)
			},
			Test: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, server *LocalServer, conn *WebSocketConnMock) {
				errChan := make(chan error)
				done := make(chan bool)
				go server.Listen(ctx, errChan, done)
				select {
				case err := <-errChan:
					assert.Fail(t, "unexpected err channel signalled", err)
				case <-done:
					conn.AssertNumberOfCalls(t, "WriteMessage", 1)
				}
			},
		},
		"should not send a websocket response message if socket event message received led to start hook error": {
			Setup: func(t *testing.T, cm *shared.ClientsMock, clients *shared.ClientFactory, conn *WebSocketConnMock) {
				// TODO: should probably create a hookscript mock instead of doing this.
				clients.SDKConfig.Hooks.Start = hooks.HookScript{Command: "echo '{}'", Name: "start"}
				// Simulate receiving an event, then a disconnect message
				conn.On("ReadMessage").Return(websocket.TextMessage, []byte("{\"type\":\"event\",\"payload\":{}}"), nil).Once()
				conn.On("ReadMessage").Return(websocket.TextMessage, []byte("{\"type\":\"disconnect\"}"), nil).Once()
				cm.HookExecutor.On("Execute", mock.Anything, mock.Anything).Return("{}", slackerror.New("typescript error, probably"))
			},
			Test: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, server *LocalServer, conn *WebSocketConnMock) {
				errChan := make(chan error)
				done := make(chan bool)
				go server.Listen(ctx, errChan, done)
				select {
				case err := <-errChan:
					assert.Fail(t, "unexpected err channel signalled", err)
				case <-done:
					conn.AssertNumberOfCalls(t, "WriteMessage", 0)
				}
			},
		},
		"should return and send an error if there was a problem sending a websocket message": {
			Setup: func(t *testing.T, cm *shared.ClientsMock, clients *shared.ClientFactory, conn *WebSocketConnMock) {
				// TODO: should probably create a hookscript mock instead of doing this.
				clients.SDKConfig.Hooks.Start = hooks.HookScript{Command: "echo '{}'", Name: "start"}
				// Simulate receiving an event, then a disconnect message
				conn.On("ReadMessage").Return(websocket.TextMessage, []byte("{\"type\":\"event\",\"payload\":{}}"), nil).Once()
				cm.HookExecutor.On("Execute", mock.Anything, mock.Anything).Return("{}", nil)
				conn.On("WriteMessage", mock.Anything, mock.Anything).Return(slackerror.New("socket pipe severed"))
			},
			Test: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, server *LocalServer, conn *WebSocketConnMock) {
				errChan := make(chan error)
				done := make(chan bool)
				go server.Listen(ctx, errChan, done)
				select {
				case err := <-errChan:
					assert.ErrorContains(t, err, "socket pipe severed")
				case <-done:
					assert.Fail(t, "unexpected done channel signalled")
				}
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			// Create mocks
			ctx := slackcontext.MockContext(t.Context())
			conn := NewWebSocketConnMock()
			clientsMock := shared.NewClientsMock()
			// Create clients that is mocked for testing
			clients := shared.NewClientFactory(clientsMock.MockClientFactory(), func(cf *shared.ClientFactory) {
				cf.SDKConfig = hooks.NewSDKConfigMock()
			})
			if tc.Setup != nil {
				tc.Setup(t, clientsMock, clients, conn)
			}
			// Setup default mock actions
			conn.AddDefaultMocks()
			clientsMock.AddDefaultMocks()
			localContext := LocalHostedContext{
				BotAccessToken: "ABC1234",
				AppID:          "A12345",
				TeamID:         "justiceleague",
			}
			server := LocalServer{
				clients:            clients,
				token:              "ABC123",
				localHostedContext: localContext,
				cliConfig:          clients.SDKConfig,
				appFilePath:        "",
				Connection:         conn,
				delegateCmd:        nil,
				delegateCmdMutex:   sync.Mutex{},
			}
			tc.Test(t, ctx, clientsMock, &server, conn)
		})
	}
}

func Test_sendWebSocketMessage(t *testing.T) {
	t.Run("should error when linkResponse param is nil", func(t *testing.T) {
		conn := NewWebSocketConnMock()
		conn.AddDefaultMocks()

		err := sendWebSocketMessage(conn, nil)
		require.Error(t, err)
		conn.AssertNotCalled(t, "WriteMessage", mock.Anything, mock.Anything)
	})

	t.Run("should write a message to the connection even when payload param is empty JSON", func(t *testing.T) {
		conn := NewWebSocketConnMock()
		conn.AddDefaultMocks()

		linkResponse := LinkResponse{
			EnvelopeID: validEnvelopeIDMock,
			Payload:    json.RawMessage("{}"),
		}

		expectedMessageData, err := json.Marshal(linkResponse)
		require.NoError(t, err)

		err = sendWebSocketMessage(conn, &linkResponse)
		require.NoError(t, err)
		conn.AssertCalled(t, "WriteMessage", websocket.TextMessage, expectedMessageData)
	})

	// When payload param is populated JSON
	t.Run("When payload param is populated JSON", func(t *testing.T) {
		conn := NewWebSocketConnMock()
		conn.AddDefaultMocks()

		linkResponse := LinkResponse{
			EnvelopeID: validEnvelopeIDMock,
			Payload:    json.RawMessage("{ \"hello\": \"world\" }"),
		}

		expectedMessageData, err := json.Marshal(linkResponse)
		require.NoError(t, err)

		err = sendWebSocketMessage(conn, &linkResponse)
		require.NoError(t, err)
		conn.AssertCalled(t, "WriteMessage", websocket.TextMessage, expectedMessageData)
	})

	t.Run("should error when payload param is invalid JSON", func(t *testing.T) {
		conn := NewWebSocketConnMock()
		conn.AddDefaultMocks()

		linkResponse := LinkResponse{
			EnvelopeID: validEnvelopeIDMock,
			Payload:    json.RawMessage("hello world"),
		}

		err := sendWebSocketMessage(conn, &linkResponse)
		require.Error(t, err)
		conn.AssertNotCalled(t, "WriteMessage", mock.Anything, mock.Anything)
	})

	t.Run("should error when writing to websocket fails", func(t *testing.T) {
		expectedError := fmt.Errorf("Error writing to websocket")
		conn := NewWebSocketConnMock()
		conn.On("WriteMessage", mock.Anything, mock.Anything).Return(expectedError)
		conn.AddDefaultMocks()

		linkResponse := LinkResponse{
			EnvelopeID: validEnvelopeIDMock,
			Payload:    json.RawMessage("{}"),
		}

		err := sendWebSocketMessage(conn, &linkResponse)
		require.ErrorIs(t, err, expectedError)
		conn.AssertCalled(t, "WriteMessage", mock.Anything, mock.Anything)
	})
}

func Test_LocalServer_closeConnection(t *testing.T) {
	tests := map[string]struct {
		connected bool
	}{
		"sends the close message when connected": {
			connected: true,
		},
		"does nothing without a connection": {
			connected: false,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.AddDefaultMocks()
			server := LocalServer{clients: shared.NewClientFactory(clientsMock.MockClientFactory())}
			conn := NewWebSocketConnMock()
			conn.AddDefaultMocks()
			if tc.connected {
				server.Connection = conn
			}

			server.closeConnection(ctx)

			if tc.connected {
				conn.AssertCalled(t, "WriteControl", websocket.CloseMessage, mock.Anything, mock.Anything)
			} else {
				conn.AssertNotCalled(t, "WriteControl", mock.Anything, mock.Anything, mock.Anything)
			}
		})
	}
}

func Test_LocalServer_stopDelegateProcess(t *testing.T) {
	for name, tc := range map[string]struct {
		delegateCmd   func(t *testing.T) hooks.ShellCommand
		expectedDebug string
	}{
		"does nothing when no delegated process is running": {
			delegateCmd: func(t *testing.T) hooks.ShellCommand {
				return nil
			},
		},
		"clears a delegated command that has no process": {
			delegateCmd: func(t *testing.T) hooks.ShellCommand {
				return &hooks.MockCommand{}
			},
		},
		"stops a running delegated process": {
			delegateCmd: func(t *testing.T) hooks.ShellCommand {
				cmd := hooks.ShellExec{}.Command(nil, nil, nil, nil, "sleep", "30")
				require.NoError(t, cmd.Start())
				return cmd
			},
			expectedDebug: "Previous process exited with: %s",
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())
			cmd := tc.delegateCmd(t)
			server := LocalServer{clients: clients, delegateCmd: cmd}
			server.stopDelegateProcess(ctx)
			assert.Nil(t, server.delegateCmd)
			if tc.expectedDebug != "" {
				clientsMock.IO.AssertCalled(t, "PrintDebug", mock.Anything, tc.expectedDebug, mock.Anything)
			}
			if cmd != nil && cmd.GetProcess() != nil {
				if runtime.GOOS == "windows" {
					assert.Error(t, cmd.GetProcess().Signal(os.Kill), "the delegated process is no longer running")
				} else {
					assert.ErrorIs(t, cmd.GetProcess().Signal(os.Kill), os.ErrProcessDone)
				}
			}
		})
	}
}

func Test_LocalServer_watchAppEvents(t *testing.T) {
	for name, tc := range map[string]struct {
		unexpected string
	}{
		"should not restart the server after the context is canceled": {
			unexpected: "App change detected",
		},
	} {
		t.Run(name, func(t *testing.T) {
			// A select picks at random between ready cases, so repeat to catch a regression
			for range 20 {
				ctx, cancel := context.WithCancel(slackcontext.MockContext(t.Context()))
				clientsMock := shared.NewClientsMock()
				clientsMock.AddDefaultMocks()
				clients := shared.NewClientFactory(clientsMock.MockClientFactory())
				server := LocalServer{clients: clients}
				w := watcher.New()
				w.Event = make(chan watcher.Event, 1)
				w.Event <- watcher.Event{Path: "app.js"}
				cancel()
				server.watchAppEvents(ctx, w)
				assert.NotContains(t, clientsMock.GetStdoutOutput(), tc.unexpected)
			}
		})
	}
}

func Test_LocalServer_WatchActivityLogs(t *testing.T) {
	for name, tc := range map[string]struct {
		token         string
		minLevel      string
		expectedLevel string
		expectedErr   error
	}{
		"requests logs at the info level when no level is given": {
			token:         "xoxp-example",
			minLevel:      " ",
			expectedLevel: ActivityMinLevelDefault,
		},
		"requests logs at the given level": {
			token:         "xoxp-example",
			minLevel:      "error",
			expectedLevel: "error",
		},
		"returns an error when the context has no token": {
			expectedErr: slackerror.New(slackerror.ErrAuthToken),
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(slackcontext.MockContext(t.Context()))
			ctx = context.WithValue(ctx, config.ContextToken, tc.token)
			clientsMock := shared.NewClientsMock()
			clientsMock.API.On("ValidateSession", mock.Anything, mock.Anything).Return(api.AuthSession{}, nil)
			clientsMock.API.On("Activity", mock.Anything, mock.Anything, mock.Anything).Return(api.ActivityResult{}, nil)
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())
			server := LocalServer{
				clients:            clients,
				localHostedContext: LocalHostedContext{AppID: "A0123", TeamID: "T0123"},
			}
			// Cancel the context so the log tail returns after the first request
			cancel()
			err := server.WatchActivityLogs(ctx, tc.minLevel)
			if tc.expectedErr != nil {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.expectedErr.Error())
				clientsMock.API.AssertNotCalled(t, "Activity", mock.Anything, mock.Anything, mock.Anything)
				return
			}
			require.NoError(t, err)
			clientsMock.API.AssertCalled(t, "Activity", mock.Anything, tc.token, mock.MatchedBy(func(req types.ActivityRequest) bool {
				return req.AppID == "A0123" && req.MinimumLogLevel == tc.expectedLevel && req.Limit == ActivityLimitDefault
			}))
		})
	}
}

func Test_LocalServer_WatchApp(t *testing.T) {
	for name, tc := range map[string]struct {
		sdkManaged     bool
		watch          *hooks.WatchOpts
		cmdErr         error
		expectedErr    string
		expectStart    bool
		expectedOutput string
	}{
		"skips the start hook when the SDK does not manage the connection": {
			expectedOutput: "App watching is only enabled for SDK-managed connections",
		},
		"runs the start hook without watching when the hooks omit watch configuration": {
			sdkManaged:     true,
			expectStart:    true,
			expectedOutput: "App file watching is not enabled",
		},
		"runs the start hook without watching when no app paths are configured": {
			sdkManaged:     true,
			watch:          &hooks.WatchOpts{App: &hooks.AppWatchOpts{FilterRegex: `\.js$`}},
			expectStart:    true,
			expectedOutput: "App file watching is not enabled",
		},
		"returns the start hook error when watching is not enabled": {
			sdkManaged:  true,
			watch:       &hooks.WatchOpts{},
			cmdErr:      fmt.Errorf("start failed"),
			expectedErr: slackerror.ErrSDKHookInvocationFailed,
			expectStart: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.Config.DebugEnabled = true
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory(), func(cf *shared.ClientFactory) {
				cf.SDKConfig = hooks.NewSDKConfigMock()
			})
			clients.SDKConfig.Hooks.Start = hooks.HookScript{Name: "start", Command: "npm run start"}
			shellExec := &fakeShellExec{cmd: &hooks.MockCommand{Err: tc.cmdErr}}
			server := LocalServer{clients: clients, shellExec: shellExec}
			server.cliConfig.Config.SDKManagedConnection = tc.sdkManaged
			server.cliConfig.Config.Watch = tc.watch
			err := server.WatchApp(ctx)
			if tc.expectedErr != "" {
				assert.Equal(t, tc.expectedErr, slackerror.ToSlackError(err).Code)
			} else {
				assert.NoError(t, err)
			}
			if tc.expectStart {
				assert.Equal(t, "npm", shellExec.name)
				assert.Equal(t, []string{"run", "start"}, shellExec.args)
			} else {
				assert.Empty(t, shellExec.name)
			}
			assert.Contains(t, clientsMock.GetStdoutOutput(), tc.expectedOutput)
		})
	}
}

func Test_LocalServer_WatchManifest(t *testing.T) {
	for name, tc := range map[string]struct {
		manifestSource config.ManifestSource
		manifestErr    error
		watch          *hooks.WatchOpts
		watchManifest  bool
		expectedErr    error
		expectedOutput []string
	}{
		"asks for watch configuration when the hooks omit it": {
			manifestSource: config.ManifestSourceLocal,
			expectedOutput: []string{"provide watch configuration"},
		},
		"returns the error when the manifest source cannot be read": {
			manifestSource: config.ManifestSourceLocal,
			watch:          &hooks.WatchOpts{},
			manifestErr:    slackerror.New(slackerror.ErrInvalidManifestSource),
			expectedErr:    slackerror.New(slackerror.ErrInvalidManifestSource),
		},
		"waits for the context to end when manifest watching is not enabled": {
			manifestSource: config.ManifestSourceLocal,
			watch:          &hooks.WatchOpts{},
			expectedOutput: []string{"Manifest watching is not enabled"},
		},
		"notes a remote manifest source before checking the watch config": {
			manifestSource: config.ManifestSourceRemote,
			watch:          &hooks.WatchOpts{},
			expectedOutput: []string{"Manifest source is remote", "Manifest watching is not enabled"},
		},
		"watches manifest paths until the context ends": {
			manifestSource: config.ManifestSourceRemote,
			watchManifest:  true,
			expectedOutput: []string{"Watching manifest changes to file paths matching"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(slackcontext.MockContext(t.Context()))
			defer cancel()
			clientsMock := shared.NewClientsMock()
			clientsMock.Config.DebugEnabled = true
			projectConfigMock := config.NewProjectConfigMock()
			projectConfigMock.On("GetManifestSource", mock.Anything).Return(tc.manifestSource, tc.manifestErr)
			clientsMock.Config.ProjectConfig = projectConfigMock
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())
			server := LocalServer{clients: clients}
			server.cliConfig.Config.Watch = tc.watch
			if tc.watchManifest {
				server.cliConfig.Config.Watch = &hooks.WatchOpts{
					Manifest: &hooks.ManifestWatchOpts{
						Paths:       []string{t.TempDir()},
						FilterRegex: `manifest\.json$`,
					},
				}
			}
			errChan := make(chan error, 1)
			go func() {
				errChan <- server.WatchManifest(ctx, types.SlackAuth{}, types.App{})
			}()
			if tc.expectedErr != nil {
				select {
				case err := <-errChan:
					assert.Equal(t, tc.expectedErr, err)
				case <-time.After(time.Second):
					require.FailNow(t, "WatchManifest did not return the error")
				}
				return
			}
			select {
			case err := <-errChan:
				require.FailNow(t, "WatchManifest returned before the context ended", "err: %v", err)
			case <-time.After(50 * time.Millisecond):
			}
			cancel()
			select {
			case err := <-errChan:
				require.NoError(t, err)
			case <-time.After(time.Second):
				require.FailNow(t, "WatchManifest did not return after the context ended")
			}
			for _, expected := range tc.expectedOutput {
				assert.Contains(t, clientsMock.GetStdoutOutput(), expected)
			}
		})
	}
}

func Test_closeWatcherOnDone_drainsAnUnreadEvent(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "manifest.json")
	require.NoError(t, os.WriteFile(manifest, []byte("{}"), 0o600))
	w := watcher.New()
	require.NoError(t, w.AddRecursive(dir))
	later := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(manifest, later, later))
	started := make(chan error, 1)
	go func() { started <- w.Start(time.Millisecond) }()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	time.Sleep(50 * time.Millisecond)
	done := make(chan struct{})
	go func() {
		closeWatcherOnDone(ctx, w)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		require.FailNow(t, "closeWatcherOnDone did not return with an unread event")
	}
	require.NoError(t, <-started)
}

func Test_LocalServer_watchManifestEvents(t *testing.T) {
	for name, tc := range map[string]struct {
		auth           types.SlackAuth
		cancel         bool
		expectedOutput string
		expectedToken  string
		localManifest  bool
		savedAuth      types.SlackAuth
		unexpected     string
	}{
		"should log a remote manifest change": {
			expectedOutput: "Manifest change detected: manifest.json, skipped reinstalling app because manifest.source=remote",
		},
		"should reinstall the app with a refreshed token when the login token has expired": {
			auth:           types.SlackAuth{TeamID: "T123", UserID: "U123", Token: "xoxp-expired", RefreshToken: "xoxe-expired", ExpiresAt: 1},
			expectedOutput: "App successfully reinstalled",
			expectedToken:  "xoxp-refreshed",
			localManifest:  true,
			savedAuth:      types.SlackAuth{TeamID: "T123", UserID: "U123", Token: "xoxp-refreshed", RefreshToken: "xoxe-refreshed", ExpiresAt: 4102444800},
		},
		"should not reinstall the app after the context is canceled": {
			cancel:     true,
			unexpected: "Manifest change detected",
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(slackcontext.MockContext(t.Context()))
			defer cancel()
			clientsMock := shared.NewClientsMock()
			clientsMock.Auth.On("RefreshAuth", mock.Anything, "T123", "U123").Return(tc.savedAuth, nil)
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())
			server := LocalServer{clients: clients}
			var installedToken string
			originalInstallAppFunc := installAppFunc
			installAppFunc = func(_ context.Context, _ *shared.ClientFactory, auth types.SlackAuth, app types.App, _ string, _ apps.InstallMode) (apps.InstallResult, error) {
				installedToken = auth.Token
				return apps.InstallResult{App: app, State: types.InstallSuccess}, nil
			}
			t.Cleanup(func() { installAppFunc = originalInstallAppFunc })
			if !tc.cancel {
				w := watcher.New()
				done := make(chan struct{})
				go func() {
					server.watchManifestEvents(ctx, w, !tc.localManifest, tc.auth, types.App{})
					close(done)
				}()
				w.Event <- watcher.Event{Path: "manifest.json"}
				close(w.Closed)
				<-done
				assert.Contains(t, clientsMock.GetStdoutOutput(), tc.expectedOutput)
				assert.Equal(t, tc.expectedToken, installedToken)
				return
			}
			// A select picks at random between ready cases, so repeat to catch a regression
			cancel()
			for range 20 {
				w := watcher.New()
				w.Event = make(chan watcher.Event, 1)
				w.Event <- watcher.Event{Path: "manifest.json"}
				server.watchManifestEvents(ctx, w, false, types.SlackAuth{}, types.App{})
			}
			assert.NotContains(t, clientsMock.GetStdoutOutput(), tc.unexpected)
		})
	}
}
