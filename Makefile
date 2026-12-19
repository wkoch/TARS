NPM ?= npm
GO ?= go
VERSAO_GO = -trimpath -ldflags='-s -w'

.PHONY: frontend build windows check cobertura test-desktop run demo

frontend:
	$(NPM) --prefix frontend ci --no-audit --no-fund
	$(NPM) --prefix frontend run build

build: frontend
	CGO_ENABLED=0 $(GO) build $(VERSAO_GO) -o dist/tars ./cmd/tars

windows: frontend
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build $(VERSAO_GO) -o dist/tars.exe ./cmd/tars

check: frontend
	$(NPM) --prefix frontend run check
	$(GO) vet ./...
	$(MAKE) cobertura
	git diff --check

cobertura:
	mkdir -p dist
	$(GO) test -coverpkg=./... -coverprofile=dist/cobertura-go.out ./...
	awk -v minimo=85 -f scripts/validar-cobertura.awk dist/cobertura-go.out
	node --test --experimental-test-coverage --test-coverage-include='**/extensao/*.js' --test-coverage-lines=85 --test-coverage-branches=85 --test-coverage-functions=85 extensao/*.cjs

test-desktop: build
	$(NPM) --prefix frontend run test:desktop

run: build
	./dist/tars

demo: build
	./dist/tars -demo
