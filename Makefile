.PHONY: test build gen run dev-db dev-db-stop

DEV_DB_URL ?= postgres://koshpal:koshpal@127.0.0.1:54329/koshpal?sslmode=disable

test:
	gofmt -l . | (! grep .)
	go vet ./...
	go test ./...

build:
	CGO_ENABLED=0 go build -trimpath -ldflags='-s -w -buildid=' -o dist/koshpal ./cmd/koshpal

gen:
	.tools/sqlc generate
	.tools/templ generate

run:
	KOSHPAL_DEV_USER=dev KOSHPAL_DATABASE_URL='$(DEV_DB_URL)' go run ./cmd/koshpal serve

dev-db:
	podman run -d --rm --name koshpal-dev-db -p 127.0.0.1:54329:5432 \
		-e POSTGRES_USER=koshpal -e POSTGRES_PASSWORD=koshpal -e POSTGRES_DB=koshpal \
		docker.io/library/postgres:18-alpine

dev-db-stop:
	podman stop koshpal-dev-db
