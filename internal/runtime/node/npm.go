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

package node

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/slackapi/slack-cli/internal/hooks"
	"github.com/slackapi/slack-cli/internal/iostreams"
	"github.com/slackapi/slack-cli/internal/tracer"
	"go.opentelemetry.io/otel/attribute"
)

// NPM defines the npm commands to interact with a node project
type NPM interface {
	InstallAllPackages(ctx context.Context, dirPath string, hookExecutor hooks.HookExecutor, ios iostreams.IOStreamer) (string, error)
	InstallDevPackage(ctx context.Context, pkgName string, dirPath string, hookExecutor hooks.HookExecutor, ios iostreams.IOStreamer) (string, error)
	ListPackage(ctx context.Context, pkgName string, dirPath string, hookExecutor hooks.HookExecutor, ios iostreams.IOStreamer) (pkgNameVersion string, exists bool)
}

// NPMClient implements the NPM interface and executes real npm commands
type NPMClient struct {
}

// InstallAllPackages installs all packages by running a command similar to `npm install .`
func (n *NPMClient) InstallAllPackages(ctx context.Context, dirPath string, hookExecutor hooks.HookExecutor, ios iostreams.IOStreamer) (string, error) {
	// Use --no-package-lock to prevent pruning of the node dependency.
	output, err := runPackageManager(ctx, "npm install --no-package-lock --no-audit --progress=false --loglevel=verbose .", dirPath, hookExecutor, ios)
	if err != nil {
		return "", err
	}
	return output, nil
}

// InstallDevPackage installs the specified package and saves it as a "devDependency"
// by running a command similar to `npm install --save-dev <package>`
func (n *NPMClient) InstallDevPackage(ctx context.Context, pkgName string, dirPath string, hookExecutor hooks.HookExecutor, ios iostreams.IOStreamer) (string, error) {
	_, npmSpan := tracer.Start(ctx, "npm.install.slack-cli-hooks")
	defer npmSpan.End()

	command := fmt.Sprintf("npm install --save-dev --no-audit --progress=false --loglevel=verbose %s", pkgName)
	output, err := runPackageManager(ctx, command, dirPath, hookExecutor, ios)
	if err != nil {
		npmSpan.SetAttributes(attribute.String("error", output))
		return "", err
	}

	return output, nil
}

// ListPackage lists the installed version of a provided package
func (n *NPMClient) ListPackage(ctx context.Context, pkgName string, dirPath string, hookExecutor hooks.HookExecutor, ios iostreams.IOStreamer) (pkgNameVersion string, exists bool) {
	_, npmSpan := tracer.Start(ctx, "npm.list")
	defer npmSpan.End()

	command := fmt.Sprintf("npm list %s --depth 0", pkgName)
	output, err := runPackageManager(ctx, command, dirPath, hookExecutor, ios)
	if err != nil {
		npmSpan.SetAttributes(attribute.String("error", output))
		return "", false
	}

	// Find the package in the output (e.g. @slack/cli-hooks@1.2.3)
	re := regexp.MustCompile(fmt.Sprintf("%s@.*", pkgName))
	pkgNameVersion = re.FindString(output)
	if strings.TrimSpace(pkgNameVersion) == "" {
		return "", false
	}

	return pkgNameVersion, true
}
