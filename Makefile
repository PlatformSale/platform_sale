SHELL := /bin/bash

BIN_DIR := bin
BIN := $(BIN_DIR)/platform-sale

.PHONY: start start-backend start-frontend build migrate

start: migrate
	@$(MAKE) --no-print-directory -j2 start-backend start-frontend

start-backend:
	go run ./cmd/server

start-frontend:
	npm --prefix web/office run dev

migrate:
	go run ./cmd/migrate

build:
	npm --prefix web/office run build
	@mkdir -p $(BIN_DIR)
	go build -o $(BIN) ./cmd/server
