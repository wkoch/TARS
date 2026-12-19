# TARS v2

- Leia `PRODUCT.md` e `docs/manutencao.md` para orientar mudanças. `DESIGN.md` registra as decisões de interface.
- Go serve a interface embutida em loopback. Mantenha compilação sem CGO para Linux e Windows. Node entra só no build.
- Use termos de domínio em português. Preserve o contrato de captura e reaproveite os parsers existentes.
- Guarde senhas e tokens no cofre de credenciais do sistema. Restrinja o IMAP a leitura. Escritas externas no CalDAV ocorrem por confirmação explícita. Conteúdo institucional segue como texto.
- Preserve a identidade de itens e o histórico de delegações ao reconciliar as fontes. Adicione migrações transacionais ao alterar o schema.
- Use somente dados fictícios em testes, capturas de tela e documentação versionados.
- Verifique com `make check` e compile Linux e Windows antes de distribuir.
