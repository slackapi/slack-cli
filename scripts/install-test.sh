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

# Lint
bash -n "$(dirname "$0")/install.sh"

# Clean up
rm -rf ~/.slack
if command -v slack-test >/dev/null 2>&1; then
        echo "Error: slack-test is installed"
        exit 1
fi

# Run install script
bash "$(dirname "$0")/install.sh" slack-test
if slack-test --version | grep -q 'v[0-9]\+\.[0-9]\+\.[0-9]\+'; then
        echo "Version found"
else
        echo "No version found"
fi

# Clean up
rm -rf ~/.slack
if slack-test --version 2>/dev/null; then
        echo "Error: The slack-test command was not removed"
        exit 1
fi

# Run install script with version flag
bash "$(dirname "$0")/install.sh" -v 2.2.0 slack-test
if [ "$(slack-test --version)" != "Using slack-test v2.2.0" ]; then
        echo "Error: Version output does not match (as expected)"
        exit 1
fi

# Clean up
rm -rf ~/.slack
if slack-test --version 2>/dev/null; then
        echo "Error: The slack-test command was not removed"
        exit 1
fi

# Match the symlink directory used by install.sh
if [ -d "/usr/local/bin" ] && [ -w "/usr/local/bin" ]; then
        slack_cli_link_dir="/usr/local/bin"
else
        slack_cli_link_dir="$HOME/.local/bin"
        mkdir -p "$slack_cli_link_dir"
fi

# An unrelated slack elsewhere on PATH should install with a warning
rm -rf ~/.slack
rm -f "$slack_cli_link_dir/slack-test"
fake_bin_dir=$(mktemp -d)
cat >"$fake_bin_dir/slack-test" <<'EOF'
#!/bin/bash
echo "unrelated slack binary"
EOF
chmod +x "$fake_bin_dir/slack-test"
set +e
install_output=$(PATH="$fake_bin_dir:$PATH" bash "$(dirname "$0")/install.sh" slack-test)
install_status=$?
set -e
echo "$install_output"
if [ "$install_status" -ne 0 ]; then
        echo "Error: Installer aborted when an unrelated slack was elsewhere on PATH"
        exit 1
fi
if ! echo "$install_output" | grep -q "Continuing the install"; then
        echo "Error: Expected a warning when an unrelated slack is elsewhere on PATH"
        exit 1
fi
if [ "$("$fake_bin_dir/slack-test")" != "unrelated slack binary" ]; then
        echo "Error: The unrelated slack binary on PATH was overwritten"
        exit 1
fi
if ! "$slack_cli_link_dir/slack-test" --version | grep -q 'v[0-9]\+\.[0-9]\+\.[0-9]\+'; then
        echo "Error: Slack CLI was not installed beside an unrelated slack on PATH"
        exit 1
fi
rm -rf ~/.slack "$fake_bin_dir"
rm -f "$slack_cli_link_dir/slack-test"

# A collision at the install target should still abort
rm -rf ~/.slack
cat >"$slack_cli_link_dir/slack-test" <<'EOF'
#!/bin/bash
echo "unrelated slack binary at install target"
EOF
chmod +x "$slack_cli_link_dir/slack-test"
set +e
PATH="$slack_cli_link_dir:$PATH" bash "$(dirname "$0")/install.sh" slack-test
install_status=$?
set -e
if [ "$install_status" -eq 0 ]; then
        echo "Error: Installer should abort when an unrelated slack is at the install target"
        exit 1
fi
if [ "$("$slack_cli_link_dir/slack-test")" != "unrelated slack binary at install target" ]; then
        echo "Error: The unrelated slack binary at the install target was overwritten"
        exit 1
fi
rm -f "$slack_cli_link_dir/slack-test"
rm -rf ~/.slack
