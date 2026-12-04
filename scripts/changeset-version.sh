#!/usr/bin/env bash
set -euo pipefail

npx changeset version
npm install --package-lock-only
make rc RELEASE_VERSION="$(node -p "require('./package.json').version")"
