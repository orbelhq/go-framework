#!/bin/sh
# Runs golangci-lint on both modules, the root and servers/, and checks the rules of orbel check: any issue fails.
set -eu

golangci-lint run
scripts/rules.sh
cd servers && golangci-lint run
