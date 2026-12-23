#!/bin/sh
# Runs golangci-lint on both modules, the root and servers/, and checks the rules of orbel check and the code
# that the generators write: any issue fails.
set -eu

golangci-lint run
scripts/rules.sh
scripts/generated.sh
cd servers && golangci-lint run
