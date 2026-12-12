SHELL := /bin/bash

ifeq ($(shell uname -s),Darwin)
export CGO_CFLAGS := $(CGO_CFLAGS) -mmacosx-version-min=13.0
export CGO_LDFLAGS := $(CGO_LDFLAGS) -mmacosx-version-min=13.0
endif

MOCK_DIR ?= doc/res/mock
SIZE_MB ?= 25
COUNT ?= 100000
PROFILE ?= de
GENERATED_FILE ?= $(MOCK_DIR)/mock-$(SIZE_MB)mb.csv
GENERATED_COUNT_FILE ?= $(MOCK_DIR)/mock-$(COUNT).csv
DEV_FALLBACK_SIZE_MB ?= 50
DEV_FALLBACK_FILE ?= $(MOCK_DIR)/mock-dev-$(DEV_FALLBACK_SIZE_MB)mb.csv

.PHONY: help dev dev-file generate-count generate-size dev-count dev-size test build

help:
	@echo "Targets:"
	@echo "  make dev                     # Open largest mock table; auto-generate fallback if none exists"
	@echo "  make dev-file TBL_FILE=...   # Open specific file with wails dev"
	@echo "  make generate-count COUNT=100000 [PROFILE=de] [GENERATED_COUNT_FILE=...]"
	@echo "                               # Generate CSV with exact row count"
	@echo "  make generate-size SIZE_MB=50 [PROFILE=de] [GENERATED_FILE=...]"
	@echo "                               # Generate CSV near target size"
	@echo "  make dev-count COUNT=100000 [GENERATED_COUNT_FILE=...]"
	@echo "                               # Generate count-based CSV and open it"
	@echo "  make dev-size SIZE_MB=50 [GENERATED_FILE=...]"
	@echo "                               # Generate CSV and open it in wails dev"
	@echo "  make test                    # Run go tests"
	@echo "  make build                   # Build desktop app"

dev:
	@mkdir -p "$(MOCK_DIR)"
	@set -euo pipefail; \
	largest_file=""; \
	largest_size=0; \
	while IFS= read -r -d '' f; do \
		size=$$(wc -c < "$$f" | tr -d ' '); \
		if [[ "$$size" -gt "$$largest_size" ]]; then \
			largest_size="$$size"; \
			largest_file="$$f"; \
		fi; \
	done < <(find "$(MOCK_DIR)" -type f \( -iname '*.csv' -o -iname '*.tsv' -o -iname '*.txt' -o -iname '*.json' -o -iname '*.xlsx' \) -print0); \
	if [[ -z "$$largest_file" ]]; then \
		echo "No supported table file found. Generating fallback file ($(DEV_FALLBACK_SIZE_MB) MB): $(DEV_FALLBACK_FILE)"; \
		mkdir -p "$(MOCK_DIR)"; \
		go run ./cmd/mockgen size --size-mb "$(DEV_FALLBACK_SIZE_MB)" --profile "$(PROFILE)" --output "$(DEV_FALLBACK_FILE)"; \
		largest_file="$(DEV_FALLBACK_FILE)"; \
		largest_size=$$(wc -c < "$$largest_file" | tr -d ' '); \
	fi; \
	echo "Opening largest table file ($$largest_size bytes): $$largest_file"; \
	TBL_FILE="$$largest_file" wails dev -forcebuild

dev-file:
	@if [[ -z "$(strip $(TBL_FILE))" ]]; then \
		echo "Please set TBL_FILE. Example:"; \
		echo "  make dev-file TBL_FILE=doc/res/mock/mock-1000.csv"; \
		exit 1; \
	fi
	@echo "Opening: $(TBL_FILE)"
	@TBL_FILE="$(TBL_FILE)" wails dev -forcebuild

generate-size:
	@mkdir -p "$(MOCK_DIR)"
	@go run ./cmd/mockgen size --size-mb "$(SIZE_MB)" --profile "$(PROFILE)" --output "$(GENERATED_FILE)"
	@echo "Generated: $(GENERATED_FILE)"

generate-count:
	@mkdir -p "$(MOCK_DIR)"
	@go run ./cmd/mockgen count --count "$(COUNT)" --profile "$(PROFILE)" --output "$(GENERATED_COUNT_FILE)"
	@echo "Generated: $(GENERATED_COUNT_FILE)"

dev-count: generate-count
	@echo "Opening generated file: $(GENERATED_COUNT_FILE)"
	@TBL_FILE="$(GENERATED_COUNT_FILE)" wails dev -forcebuild

dev-size: generate-size
	@echo "Opening generated file: $(GENERATED_FILE)"
	@TBL_FILE="$(GENERATED_FILE)" wails dev -forcebuild

test:
	@go test ./...

build:
	@wails build
