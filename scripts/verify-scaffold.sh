#!/usr/bin/env bash
set -euo pipefail

export GOFLAGS="${GOFLAGS:-} -buildvcs=false"

root=$(cd "$(dirname "$0")/.." && pwd)
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
cd "$root"
go build -buildvcs=false -o "$scratch/scaffold" ./cmd/scaffold

mkdir "$scratch/project"
tar --exclude=.git --exclude=.env --exclude=./config.yaml --exclude=./web/node_modules \
    --exclude=./internal/httpapi/frontend/dist/app --exclude=./server --exclude=./dist \
    -cf - . | tar -xf - -C "$scratch/project"
cd "$scratch/project"

case "${1:-}" in
    postgres)
        "$scratch/scaffold" -module example.com/generated-postgres -database postgres
        make build
        ;;
    mysql-ui)
        sed -i 's/^ARG GO_VERSION=.*/ARG GO_VERSION=1.27.1/' Dockerfile
        "$scratch/scaffold" -module example.com/generated-mysql -database mysql -frontend ui-sdk
        grep -Fx 'ARG GO_VERSION=1.27.1' Dockerfile
        grep -F 'COPY --from=frontend' Dockerfile
        make build
        ;;
    none)
        # A failed command during generation must leave the source available for a retry.
        mkdir "$scratch/mock-bin"
        printf '#!/bin/sh\nexit 42\n' > "$scratch/mock-bin/go"
        chmod +x "$scratch/mock-bin/go"
        if PATH="$scratch/mock-bin:$PATH" "$scratch/scaffold" \
            -module example.com/generated-minimal -database none -redis=false; then
            echo 'expected generation to fail' >&2
            exit 1
        fi
        test -f cmd/scaffold/main.go
        test -f migrations/postgres/000001_create_notes.up.sql
        grep -Fx 'module go-web-template' go.mod

        "$scratch/scaffold" -module example.com/generated-minimal -database none -redis=false
        make build
        test -z "$(go list -m all | awk '$1 == "gorm.io/gorm"')"
        python3 - <<'PY'
import json
import os
import socket
import subprocess
import time
from urllib.error import HTTPError
from urllib.request import urlopen

with socket.socket() as listener:
    listener.bind(("127.0.0.1", 0))
    address = f"127.0.0.1:{listener.getsockname()[1]}"
with subprocess.Popen(
    ["./server"], env={**os.environ, "HTTP_ADDR": address, "HTTP_SWAGGER_ENABLED": "true"}
) as server:
    try:
        root = "http://" + address
        for _ in range(50):
            try:
                with urlopen(root + "/ready", timeout=1) as response:
                    assert response.status == 200
                break
            except OSError:
                if server.poll() is not None:
                    raise
                time.sleep(0.1)
        else:
            raise RuntimeError("generated server did not become ready")
        try:
            with urlopen(root + "/api/v1/notes", timeout=2) as response:
                raise AssertionError(f"Notes responded with {response.status}")
        except HTTPError as error:
            assert error.code == 404, error.code
        with urlopen(root + "/swagger/doc.json", timeout=2) as response:
            paths = json.load(response)["paths"]
            assert "/ready" in paths and not any("/notes" in path for path in paths), paths
    finally:
        server.terminate()
        server.wait(timeout=5)
PY
        ;;
    *)
        echo 'usage: verify-scaffold.sh postgres|mysql-ui|none' >&2
        exit 2
        ;;
esac
