SHELL := /bin/bash

BIN_DIR := bin
BIN := $(BIN_DIR)/platform-sale

.PHONY: start start-backend start-frontend build migrate db-reset

start: migrate
	@$(MAKE) --no-print-directory -j2 start-backend start-frontend

start-backend:
	go run ./cmd/server

start-frontend:
	npm --prefix web/office run dev

migrate:
	go run ./cmd/migrate

db-reset:
	go run ./cmd/db-reset

build:
	npm --prefix web/office run build
	@mkdir -p $(BIN_DIR)
	go build -o $(BIN) ./cmd/server
