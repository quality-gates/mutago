TEST_TARGETS := test test-verbose test-verbose-with-coverage
TARGETS := all build clean clean-coverage generate install install-dependencies install-tools lint \
	ci-errcheck ci-gofmt ci-govet ci-lint $(TEST_TARGETS)
.PHONY: $(TARGETS)

export PKG := .
export ROOT_DIR := $(CURDIR)
export PATH := $(or $(shell go env GOBIN),$(shell go env GOPATH)/bin):$(PATH)

all: install-dependencies install-tools install lint test

build:
	go build ./cmd/mutago

clean:
	go clean -i ./...
	go clean -i -race ./...

clean-coverage:
	find . -type f -name '*.coverprofile' -delete

generate: clean
	go generate ./...

install:
	go install ./cmd/mutago

install-dependencies:
	go mod download

install-tools:
	go install github.com/fzipp/gocyclo/cmd/gocyclo@v0.6.0
	go install github.com/gordonklaus/ineffassign@v0.2.0
	go install github.com/quality-gates/messgo/cmd/messgo@v0.5.0

lint: ci-gofmt ci-govet
	gocyclo -over 15 .
	messgo . text go,codesize --ignore-tests --exclude testdata,example,docs

ifneq ($(filter $(TEST_TARGETS),$(MAKECMDGOALS)),)
PACKAGE_GOALS := $(filter-out $(TARGETS),$(MAKECMDGOALS))
ifneq ($(PACKAGE_GOALS),)
$(PACKAGE_GOALS): ; @:
# Make strips ./ from command-line goals, but Go needs it for local packages.
PACKAGES := $(foreach pkg,$(PACKAGE_GOALS),$(if $(filter github.com/%,$(pkg)),$(pkg),./$(pkg)))
endif
endif

test-verbose: TEST_FLAGS := -v
test-verbose-with-coverage: TEST_FLAGS := -v -cover
$(TEST_TARGETS):
	go test -race -timeout 10m $(TEST_FLAGS) $(or $(PACKAGES),./...)

ci-errcheck:
	@command -v errcheck >/dev/null || go install github.com/kisielk/errcheck@v1.30.0
	./scripts/ci/errcheck.sh

ci-gofmt:
	./scripts/ci/gofmt.sh

ci-govet:
	go vet ./...

ci-lint:
	@command -v golint >/dev/null || go install golang.org/x/lint/golint@v0.0.0-20241112194109-818c5a804067
	./scripts/ci/lint.sh
