APP_NAME=turbolink
ENV_FILE?=.env
SEED_COUNT?=100000
SEED_START_ID?=1
BASE_URL?=http://host.docker.internal:8080
SCENARIO?=manual
RATE?=100
DURATION?=30s
VUS?=20
MAX_VUS?=200
K6_IMAGE?=grafana/k6:0.49.0
K6_RUN?=docker run --rm -i -v $(CURDIR):/work -w /work $(K6_IMAGE)
BENCH_RESULTS_DIR?=$(CURDIR)/benchmarks/results
GOCACHE?=$(CURDIR)/.cache/go-build
GOMODCACHE?=$(CURDIR)/.cache/gomod
GO_ENV=GOCACHE=$(GOCACHE) GOMODCACHE=$(GOMODCACHE)

.PHONY: run build test tidy compose-up compose-down seed migrate benchmark bench-create bench-redirect

run:
	mkdir -p $(GOCACHE) $(GOMODCACHE)
	set -a && . ./$(ENV_FILE) && set +a && $(GO_ENV) go run ./cmd/api

build:
	mkdir -p $(GOCACHE) $(GOMODCACHE)
	$(GO_ENV) go build -o bin/$(APP_NAME) ./cmd/api

test:
	mkdir -p $(GOCACHE) $(GOMODCACHE)
	$(GO_ENV) go test ./...

seed:
	mkdir -p $(GOCACHE) $(GOMODCACHE)
	set -a && . ./$(ENV_FILE) && set +a && SEED_COUNT=$(SEED_COUNT) $(GO_ENV) go run ./cmd/seed

migrate:
	mkdir -p $(GOCACHE) $(GOMODCACHE)
	set -a && . ./$(ENV_FILE) && set +a && $(GO_ENV) go run ./cmd/migrate

benchmark: bench-create bench-redirect

bench-create:
	mkdir -p $(BENCH_RESULTS_DIR)
	$(K6_RUN) run --summary-export=$(BENCH_RESULTS_DIR)/create.$(SCENARIO).json -e BASE_URL=$(BASE_URL) -e RATE=$(RATE) -e DURATION=$(DURATION) -e VUS=$(VUS) -e MAX_VUS=$(MAX_VUS) k6/create-links.js | tee $(BENCH_RESULTS_DIR)/create.$(SCENARIO).txt

bench-redirect:
	mkdir -p $(BENCH_RESULTS_DIR)
	$(K6_RUN) run --summary-export=$(BENCH_RESULTS_DIR)/redirect.$(SCENARIO).json -e BASE_URL=$(BASE_URL) -e SEED_COUNT=$(SEED_COUNT) -e SEED_START_ID=$(SEED_START_ID) -e RATE=$(RATE) -e DURATION=$(DURATION) -e VUS=$(VUS) -e MAX_VUS=$(MAX_VUS) k6/redirects.js | tee $(BENCH_RESULTS_DIR)/redirect.$(SCENARIO).txt

tidy:
	mkdir -p $(GOCACHE) $(GOMODCACHE)
	$(GO_ENV) go mod tidy

compose-up:
	docker compose up --build

compose-down:
	docker compose down -v
