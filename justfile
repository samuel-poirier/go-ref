# go test -race -timeout 20m ./... in each workspace module.
# Integration tests (//go:build integration) are excluded; see test-integration.
test:
  #!/usr/bin/env bash
  set -euo pipefail
  for module in pkg/events pkg/shared services/consumer services/publisher; do
    echo "==> go test -race ${module}"
    (cd "${module}" && go test -race -timeout 20m ./...)
  done

# Unit tests plus //go:build integration. Needs Docker (Postgres 17 and RabbitMQ).
test-integration:
  #!/usr/bin/env bash
  set -euo pipefail
  for module in pkg/events pkg/shared services/consumer services/publisher; do
    echo "==> go test -race -tags=integration ${module}"
    (cd "${module}" && go test -race -tags=integration -timeout 20m ./...)
  done

# Coverage profiles for each module, including integration tests. Prints a summary.
cover:
  #!/usr/bin/env bash
  set -euo pipefail
  mkdir -p coverage
  for module in pkg/events pkg/shared services/consumer services/publisher; do
    slug="${module//\//-}"
    echo "==> go test -race -tags=integration -cover ${module}"
    (cd "${module}" && go test -race -tags=integration -timeout 20m -covermode=atomic -coverprofile="../../coverage/${slug}.out" ./...)
    echo "==> ${module}"
    go tool cover -func="coverage/${slug}.out" | tail -n 1
  done

clean:
  go clean -testcache

cleanall:
  go clean -cache

up:
  docker compose up -d

up-infra:
  docker compose up rabbitmq db opensearch data-prepper otel-collector opensearch-dashboards -d

down:
  docker compose down

[parallel]
run: run-publisher run-consumer

[working-directory: 'services/publisher/cmd/publisher']
run-publisher:
  go run main.go

[working-directory: 'services/consumer/cmd/consumer']
run-consumer:
  go run main.go

[parallel]
debug: debug-publisher debug-consumer

[working-directory: 'services/publisher/cmd/publisher']
debug-publisher:
  go run -gcflags="all=-N -l" main.go

[working-directory: 'services/consumer/cmd/consumer']
debug-consumer:
  go run -gcflags="all=-N -l" main.go

# golangci-lint in each workspace module (.golangci.yml at the repo root).
lint:
  #!/usr/bin/env bash
  set -euo pipefail
  root="$(pwd)"
  for module in pkg/events pkg/shared services/consumer services/publisher; do
    echo "==> golangci-lint ${module}"
    (cd "${module}" && golangci-lint run --config "${root}/.golangci.yml" --timeout=5m)
  done

# go vet ./... in each workspace module, matching CI.
vet:
  #!/usr/bin/env bash
  set -euo pipefail
  for module in pkg/events pkg/shared services/consumer services/publisher; do
    echo "==> go vet ${module}"
    (cd "${module}" && go vet ./...)
  done

# govulncheck ./... in each workspace module (CI uses govulncheck v1.10.0).
vulncheck:
  #!/usr/bin/env bash
  set -euo pipefail
  for module in pkg/events pkg/shared services/consumer services/publisher; do
    echo "==> govulncheck ${module}"
    (cd "${module}" && govulncheck ./...)
  done

# Regenerate consumer sqlc output and swag docs for both services.
generate:
  #!/usr/bin/env bash
  set -euo pipefail
  (cd services/consumer && ./generate-sqlc.sh)
  (cd services/consumer && ./generate-doc.sh)
  (cd services/publisher && ./generate-doc.sh)

# lint, vet, integration-tagged tests, and vulncheck.
check: lint vet test-integration vulncheck
