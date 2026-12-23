.PHONY: web build test run service

web:
	cd web && npm ci --no-audit --no-fund && npm run build

build: web
	go build -o gitdrift ./cmd/gitdrift

test:
	go test ./...

run: build
	./gitdrift serve

service: build
	./gitdrift install-service
