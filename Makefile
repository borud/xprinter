export COMPONENT := xprinter

BINARIES      := $(notdir $(patsubst %/,%,$(wildcard cmd/*/)))
ARCHITECTURES := amd64 arm64
MAINTAINER    := $(shell git config user.name) <$(shell git config user.email)>
export MAINTAINER

ifeq ($(PACKAGE_CHANNEL),testing)
  VERSION_FLAG := --testing
else ifeq ($(PACKAGE_CHANNEL),local)
  VERSION_FLAG := --local
else
  VERSION_FLAG :=
endif

ifneq ($(MAKECMDGOALS),install-tools)
  $(if $(shell command -v ver 2>/dev/null),,$(error "ver" not found - run: make install-tools))
endif

TAG_VERSION := $(shell git describe --tags --abbrev=0 --match "$(COMPONENT)/*" 2>/dev/null || echo "unknown")
BUILD_TIME  := $(shell date +"%Y-%m-%dT%H:%M")
COMMITHASH  := $(shell git rev-parse --verify HEAD 2>/dev/null || echo "unknown")
BUILT_BY    := $(shell whoami)

MODULE      := github.com/borud/xprinter
LINKER_OPTS := -X $(MODULE)/pkg/appinfo.CommitHash=$(COMMITHASH) \
	-X $(MODULE)/pkg/appinfo.BuildTime=$(BUILD_TIME) \
	-X $(MODULE)/pkg/appinfo.TaggedVersion=$(TAG_VERSION) \
	-X $(MODULE)/pkg/appinfo.BuiltBy=$(BUILT_BY)

.PHONY: all
.PHONY: build
.PHONY: build-linux
.PHONY: test
.PHONY: race-test
.PHONY: cleantest
.PHONY: fmtcheck
.PHONY: vet
.PHONY: staticcheck
.PHONY: lint
.PHONY: gosec
.PHONY: count
.PHONY: release
.PHONY: clean
.PHONY: fullclean
.PHONY: install-deps
.PHONY: $(BINARIES)

all: fmtcheck vet lint staticcheck test build

build: $(BINARIES)

# Deliberately does not set CGO_ENABLED=0, unlike build-linux. The darwin USB
# transport needs cgo, and forcing it off here would silently produce a macOS
# binary with no USB backend. See plan/findings.md D8.
$(BINARIES):
	@echo "*** building $@"
	@cd cmd/$@ && go build -ldflags "$(LINKER_OPTS)" -trimpath -o ../../bin/$@

build-linux:
	@for arch in $(ARCHITECTURES); do \
		for bin in $(BINARIES); do \
			echo "*** building $$bin (linux/$$arch)" && \
			cd cmd/$$bin && CGO_ENABLED=0 GOOS=linux GOARCH=$$arch go build -ldflags "$(LINKER_OPTS)" -trimpath -o ../../bin/$$bin-$$arch-linux && cd ../..; \
		done \
	done

# gofmt has no exit status for "unformatted", so fail on any output.
fmtcheck:
	@echo "*** $@"
	@test -z "$$(gofmt -l . | tee /dev/stderr)"

vet:
	@echo "*** $@"
	@go vet ./...

staticcheck:
	@echo "*** $@"
	@staticcheck ./...

lint:
	@echo "*** $@"
	@revive ./...

gosec:
	@echo "*** scanning for security issues..."
	@gosec -terse -exclude-generated ./...

count:
	@gocloc .

test:
	@echo "*** $@"
	@go test -timeout 2m ./...

race-test:
	@echo "*** $@"
	@go test -race -timeout 2m ./...

cleantest:
	@echo "*** $@"
	@go clean -testcache

release:
	ver bump $(COMPONENT)

clean:
	@echo "*** cleaning"
	@rm -rf bin
	@rm -rf dist

fullclean: clean cleantest

install-deps:
	@go install github.com/mgechev/revive@latest
	@go install honnef.co/go/tools/cmd/staticcheck@latest
	@go install github.com/securego/gosec/v2/cmd/gosec@latest
