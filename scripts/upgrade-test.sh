#!/bin/bash
# Copyright 2022-2026 Salesforce, Inc.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
set -euxo pipefail

# Build this branch as the release before the latest, in the install script folder of an empty home
latest=$(curl --fail --silent --show-error --retry 3 "https://docs.slack.dev/tools/metadata.json" | jq -r '."slack-cli".releases[0].version')
if [ -z "$(git tag --list "v${latest}")" ]; then
        echo "Error: The latest release v${latest} has no tag in this checkout"
        exit 1
fi
previous=$(git describe --tags --abbrev=0 --match 'v*.*.*' --exclude 'v*-*' "v${latest}^")
sandbox=$(mktemp -d)
trap 'rm -rf "$sandbox"' EXIT
slack="${sandbox}/.slack/bin/slack"
go build -ldflags="-X github.com/slackapi/slack-cli/internal/version.Version=${previous}" -o "$slack"

# Update to the latest release with the auto-update experiment
export HOME="$sandbox"
export SLACK_DISABLE_TELEMETRY="true"
"$slack" upgrade --experiment auto-update

# Check the updated version and the backup of the previous one
if [ "$("$slack" --version)" != "Using slack v${latest}" ]; then
        echo "Error: The update did not install v${latest}"
        exit 1
fi
if [ "$("${sandbox}/.slack/bin/backups/${previous}/slack" --version)" != "Using slack ${previous}" ]; then
        echo "Error: The update did not back up ${previous}"
        exit 1
fi
