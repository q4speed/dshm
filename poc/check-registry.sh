#!/bin/sh
set -eu
cd "$(dirname "$0")"
export DSHM_CLI="$(npm root -g)/@deepseek-ai/dsh/lib/bin.js"
node check-registry.mjs
