.PHONY: build build-linux test dev-mock clean

build:
	cd web && npm install && npm run build
	go build -o bin/dnsmasq-webui ./cmd/server

build-linux:
	cd web && npm install && npm run build
	GOOS=linux GOARCH=amd64 go build -o bin/dnsmasq-webui-linux-amd64 ./cmd/server

test:
	go test -v ./...

dev-mock:
	go run ./cmd/server --mock --listen 127.0.0.1:18080

clean:
	rm -rf bin web/dist
