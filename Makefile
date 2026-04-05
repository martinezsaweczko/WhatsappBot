
# Makefile for building and managing the Go application
# Set LDFlags for versioning and build information
VERSION := $(shell git describe --tags --always)
BUILD_TIME := $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
APP_NAME := whatsappbot
LDFLAGS := -X main.version=$(VERSION) -X main.buildTime=$(BUILD_TIME) -X main.appName=$(APP_NAME)

# Docker/Podman variables
DOCKER_IMAGE := whatsappbot:latest
CONTAINER_RUNTIME := podman

# Database configuration variables (for run-with-db target)
# These can be overridden from command line or environment
# Example: make run-with-db DB_ENDPOINT=localhost DB_PORT=3306 DB_USER=root DB_PASSWORD=secret DB_NAME=whatsappbot
DB_ENDPOINT ?= localhost
DB_PORT ?= 3306
DB_USER ?= whatsappbot
DB_PASSWORD ?= whatsappbot
DB_NAME ?= whatsappbot

# WhatsApp service configuration variables
WHATSAPP_TIMEOUT ?= 5

.PHONY: build check clean keys clean-keys run run-with-db vulncheck swagger docker docker-podman migrate migrate-install migrate-up migrate-down migrate-status migrate-create podman-play podman-play-down podman-clean podman-logs

keys:
	@if [ ! -f keys/private.pem ] || [ ! -f keys/public.pem ]; then \
		mkdir -p keys; \
		echo "Generating RSA private key..."; \
		openssl genrsa -out keys/private.pem 2048; \
		echo "Generating RSA public key..."; \
		openssl rsa -in keys/private.pem -pubout -out keys/public.pem; \
		echo "Keys generated successfully in keys/ directory"; \
	else \
		echo "Keys already exist, skipping generation"; \
	fi

clean-keys:
	rm -rf keys

build: clean swagger check keys
	go build -ldflags "$(LDFLAGS)" -o build/main cmd/main.go

check:
	go vet ./...
	go fmt ./...
	govulncheck ./...
	go mod tidy


clean: clean-swagger
	rm -rf build

clean-swagger:
	rm -rf docs

run: build
	./build/main

run-with-db: build migrate-up
	@echo "Starting application with database and WhatsApp configuration..."
	@echo "Using: db_endpoint=$(DB_ENDPOINT), db_port=$(DB_PORT), db_user=$(DB_USER), db_password=***, whatsapp_timeout=$(WHATSAPP_TIMEOUT)s"
	./build/main \
		--db-endpoint $(DB_ENDPOINT) \
		--db-port $(DB_PORT) \
		--db-user $(DB_USER) \
		--db-password $(DB_PASSWORD) \
		--db-name $(DB_NAME) \
		--whatsapp-timeout $(WHATSAPP_TIMEOUT) \
		--o11-prometheus-path /metrics \
		--o11-tracer-endpoint localhost:4317

vulncheck:
	govulncheck ./...

swagger:
	mkdir -p docs && swag init -g cmd/main.go -o docs

# Database migration targets using goose
migrate-install:
	@command -v goose >/dev/null 2>&1 || go install github.com/pressly/goose/v3/cmd/goose@latest

migrate-up: migrate-install
	@echo "Running migrations: UP"
	goose -dir migrations mysql "$(DB_USER):$(DB_PASSWORD)@tcp($(DB_ENDPOINT):$(DB_PORT))/$(DB_NAME)" up

migrate-down: migrate-install
	@echo "Running migrations: DOWN"
	goose -dir migrations mysql "$(DB_USER):$(DB_PASSWORD)@tcp($(DB_ENDPOINT):$(DB_PORT))/$(DB_NAME)" down

migrate-status: migrate-install
	@echo "Migration status:"
	goose -dir migrations mysql "$(DB_USER):$(DB_PASSWORD)@tcp($(DB_ENDPOINT):$(DB_PORT))/$(DB_NAME)" status

migrate-create: migrate-install
	@read -p "Enter migration name: " name; \
	goose -dir migrations create $$name sql

# Podman Play Kube targets
podman-play:
	@echo "Starting WhatsApp Bot with podman-play-kube..."
	$(CONTAINER_RUNTIME) play kube provisioning/manifest.yaml

podman-play-down:
	@echo "Stopping WhatsApp Bot containers..."
	$(CONTAINER_RUNTIME) play kube --down provisioning/manifest.yaml 2>/dev/null || true

podman-clean:
	@echo "Cleaning up podman resources (pods, volumes, networks)..."
	$(CONTAINER_RUNTIME) play kube --down provisioning/manifest.yaml 2>/dev/null || true
	$(CONTAINER_RUNTIME) pod rm -a -f 2>/dev/null || true
	$(CONTAINER_RUNTIME) volume rm mysql-pvc -f 2>/dev/null || true
	$(CONTAINER_RUNTIME) volume rm tempo-pvc -f 2>/dev/null || true
	$(CONTAINER_RUNTIME) container rm -a -f 2>/dev/null || true
	@echo "Cleanup complete"

podman-logs:
	@echo "Fetching logs from whatsappbot pod..."
	$(CONTAINER_RUNTIME) logs -f deployment-whatsappbot-1 2>/dev/null || $(CONTAINER_RUNTIME) logs -f $(shell $(CONTAINER_RUNTIME) ps --filter "label=io.podman.compose.project=provisioning" -q | head -1) 2>/dev/null || echo "No running container found"