#!/bin/sh
# Runs golangci-lint on both modules, the root and servers/: any issue fails.
set -eu

golangci-lint run
cd servers && golangci-lint run
