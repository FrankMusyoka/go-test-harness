.PHONY: test test-integration coverage cover-check tidy

tidy:
	go mod tidy

test:
	go test ./... -count=1

test-integration:
	go test ./test/integration/... -tags=integration -count=1 -v

coverage:
	go test ./... -tags=integration -coverpkg=./internal/... -coverprofile=coverage.out -count=1
	go tool cover -func=coverage.out | tail -n 1
	go tool cover -html=coverage.out -o coverage.html

cover-check:
	bash scripts/coverage-check.sh
