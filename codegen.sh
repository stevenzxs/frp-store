#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
(cd idl && protoc *.proto --go_out=../pb --go_opt=paths=source_relative --go-grpc_out=../pb --go-grpc_opt=paths=source_relative)
corepack pnpm@11.10.0 --dir www generate:types
