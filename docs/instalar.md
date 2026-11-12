# Instalar o TARS

## 1. Baixar o HTMX (uma vez, antes de compilar)

A interface usa HTMX 2.0.x vendorizado, sem CDN (§2 da spec). Baixe o arquivo
oficial e salve como `web/static/htmx.min.js`:

```
curl -sSL -o web/static/htmx.min.js https://github.com/bigskysoftware/htmx/releases/download/v2.0.8/htmx.min.js
```

Confira o sha256 (deve ser
`22283ef68cb7545914f0a88a1bdedc7256a703d1d580c1d255217d0a50d31313`):

```
sha256sum web/static/htmx.min.js
```

## 2. Compilar

```
go vet ./...
go test ./...
CGO_ENABLED=0 go build -o tars ./cmd/tars
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o tars.exe ./cmd/tars
```

## 3. Rodar

```
./tars --abrir
```

Flags:

- `--dados DIR`: pasta de dados. Padrão: `%APPDATA%\TARS` no Windows,
  `~/.config/TARS` no Linux.
- `--porta 7878`: porta local (sempre em `127.0.0.1`).
- `--abrir`: abre o navegador sozinho.

Na primeira execução o TARS cria a pasta, `tars.db`, `backups/` e `tars.log`.

## 4. Configurar o e-mail

1. Abra `http://127.0.0.1:7878/config`.
2. O servidor já vem fixo: `expresso.pr.gov.br:993`, TLS implícito
   (decisão do dono, `DUVIDAS.md` item 1). Preencha **usuário**
   (login do Expresso) e pastas (`INBOX`).
3. Informe a senha e salve — ela vai para o cofre do sistema
   (Gerenciador de Credenciais no Windows, Secret Service no Linux) com o
   serviço `TARS`, nunca para o banco.
4. Clique em **Testar conexão**: deve responder `INBOX: N mensagens`.

## 5. Onde ficam os dados

- Banco: `<dados>/tars.db` (SQLite, WAL).
- Backups: `<dados>/backups/tars-AAAAMMDD-HH.db` (1 por dia, guarda os 14
  mais novos — `backup.manter`).
- Log: `<dados>/tars.log`.

## 6. Restaurar um backup

1. Feche o TARS (Ctrl+C).
2. Copie o backup para fora da pasta, por segurança.
3. Substitua `<dados>/tars.db` pelo backup escolhido
   (renomeie o backup para `tars.db`).
4. Apague `<dados>/tars.db-wal` e `<dados>/tars.db-shm` se existirem.
5. Abra o TARS de novo.

## 7. Iniciar com o login

Windows (Agendador de Tarefas):

```
schtasks /Create /SC ONLOGON /TN TARS /TR "\"C:\TARS\tars.exe\"" /RL LIMITED
```

Linux (systemd de usuário, `~/.config/systemd/user/tars.service`):

```
[Unit]
Description=TARS

[Service]
ExecStart=%h/bin/tars
Restart=on-failure

[Install]
WantedBy=default.target
```

Ative com `systemctl --user enable --now tars`.
