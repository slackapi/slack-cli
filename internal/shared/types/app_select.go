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

package types

type AppInstallStatus int

const (
	// ShowAllApps shows all existing and potential apps; one can choose from installed apps, uninstalled apps, or create a new app
	ShowAllApps AppInstallStatus = iota
	// ShowInstalledAppsOnly filters to show installed apps only
	ShowInstalledAppsOnly
	// ShowInstalledAndUninstalledApps filters to show both installed and uninstalled apps
	ShowInstalledAndUninstalledApps
	// ShowInstalledAndNewApps shows installed apps and allows the user to create a new app
	ShowInstalledAndNewApps
)

type AppEnvironmentType int

const (
	// ShowAllEnvironments does not filter apps by environment
	ShowAllEnvironments AppEnvironmentType = iota
	// ShowHostedOnly filters to show deployed apps only
	ShowHostedOnly
	// ShowLocalOnly filters to show locally run apps only
	//
	// Note: This check might not be correct when using the "app" and "token" flag
	// but without a saved apps.dev.json file. The ErrDeployedAppNotSupported error
	// will be returned with the selection in these cases.
	ShowLocalOnly
)

// Equals returns true if the app environment type is equal
func (environment AppEnvironmentType) Equals(is AppEnvironmentType) bool {
	return environment == is
}

// SelectedApp contains information for the user chosen app
type SelectedApp struct {
	// The workspace auth corresponding to the selected app
	Auth SlackAuth
	// The app that was chosen
	App App
}

// AppSelectOption configures optional behavior of AppSelectPrompt
type AppSelectOption func(*AppSelectConfig)

// AppSelectConfig holds the optional behavior that AppSelectOption sets
type AppSelectConfig struct {
	IncludeNoApp bool
}
