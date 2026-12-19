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

$ErrorActionPreference = "Stop"
$PSNativeCommandUseErrorActionPreference = $true

# Build this branch as the release before the latest, in the install script folder of an empty home
$cli_info = Invoke-RestMethod -Uri "https://docs.slack.dev/tools/metadata.json" -MaximumRetryCount 3
$latest = $cli_info.'slack-cli'.releases[0].version
if (-not (git tag --list "v$latest")) {
  throw "The latest release v$latest has no tag in this checkout"
}
$previous = git describe --tags --abbrev=0 --match "v*.*.*" --exclude "v*-*" "v$latest^"
$sandbox = (New-Item -ItemType Directory -Path (Join-Path ([System.IO.Path]::GetTempPath()) ([System.IO.Path]::GetRandomFileName()))).FullName
try {
  $slack = Join-Path $sandbox "AppData\Local\slack-cli\bin\slack.exe"
  go build -ldflags="-X github.com/slackapi/slack-cli/internal/version.Version=$previous" -o $slack

  # Update to the latest release with the auto-update experiment
  $env:USERPROFILE = $sandbox
  $env:SLACK_DISABLE_TELEMETRY = "true"
  & $slack upgrade --experiment auto-update

  # Check the updated version and the backup of the previous one
  $version = & $slack --version
  if ($version -notlike "* v$latest") {
    throw "The update did not install v${latest}: $version"
  }
  $backup = Join-Path $sandbox ".slack\bin\backups\$previous\slack.exe"
  $backupVersion = & $backup --version
  if ($backupVersion -notlike "* $previous") {
    throw "The update did not back up ${previous}: $backupVersion"
  }
}
finally {
  Remove-Item -Path $sandbox -Recurse -Force -ErrorAction Continue
}
