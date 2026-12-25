.PHONY: build test dev docker-up clean

build:
	npm --prefix frontend run build
	go build -ldflags="-s -w" -o nook .

test:
	go vet ./...
	go test -race -v ./...
	npm --prefix frontend run test

dev:
	PORT=8080 CONFIG_DIR=./config go run .

docker-up:
	docker compose up -d --build

clean:
	rm -rf nook frontend/dist
