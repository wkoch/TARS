# Atalhos para testar o TARS localmente.
# Porta padrão (7878; painel em 7879) e pasta de dados própria, separada da do uso real.

DADOS ?= .dados-teste

.PHONY: run build vet test check limpar-dados

run: ## compila e sobe o TARS em 127.0.0.1:7878 com dados de teste, abrindo o navegador
	CGO_ENABLED=0 go run ./cmd/tars -dados $(DADOS) -abrir

build: ## gera ./tars e ./tars.exe
	CGO_ENABLED=0 go build -o tars ./cmd/tars
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o tars.exe ./cmd/tars

vet:
	go vet ./...

test:
	go test ./...

check: vet test build ## os quatro passos que deixam uma etapa pronta

limpar-dados: ## apaga a pasta de dados de teste (DADOS=$(DADOS))
	rm -rf $(DADOS)
