# go-test-harness

Containerized integration-test harness for Go using **testcontainers-go**.
Spins up a primary Postgres, admin Postgres, and Redis on demand, runs sample
end-to-end tests, and enforces **≥ 70% coverage** in CI.

## Prerequisites (Windows)

```powershell
go version            # Go 1.23+
docker version        # Docker Desktop running (WSL2)
git --version
```

If any are missing, see installation steps in the project guide.

## Layout

```
cmd/api/                 stub HTTP server
internal/store/          primary-DB user repo (pgx)
internal/admin/          admin-DB repo
internal/cache/          redis cache wrapper
internal/service/        orchestration layer
test/integration/        TestMain + sample tests (build tag: integration)
scripts/                 coverage gate (ps1 + sh)
.github/workflows/ci.yml CI pipeline
```

## First-time setup

```powershell
cd $HOME\go-test-harness
go mod tidy
```

## Run

```powershell
# Unit tests only (fast, no Docker)
go test ./... -count=1

# Integration tests (requires Docker Desktop running)
go test ./test/integration/... -tags=integration -count=1 -v

# Full coverage run + HTML report
go test ./... -tags=integration -coverpkg=./internal/... -coverprofile=coverage.out -count=1
go tool cover -func=coverage.out | Select-String "total:"
go tool cover -html=coverage.out -o coverage.html
start coverage.html

# Enforce 70% gate
./scripts/coverage-check.ps1
```

## Troubleshooting (Windows)

| Symptom | Fix |
|---|---|
| `Cannot connect to Docker daemon` | Start Docker Desktop; wait for steady whale icon. |
| Tests skipped with "is Docker Desktop running?" | Open Docker Desktop, retry. |
| Slow first run | Initial pull of `postgres:16-alpine` and `redis:7-alpine`. |
| Ryuk reaper errors | `setx TESTCONTAINERS_RYUK_DISABLED true` for local dev. |
| Port conflicts | testcontainers picks random host ports — restart Docker if stuck. |

## CI

GitHub Actions workflow in `.github/workflows/ci.yml` runs unit + integration
tests on `ubuntu-latest`, fails the build if coverage < 70%, and uploads
`coverage.out` / `coverage.html` as artifacts.
