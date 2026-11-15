## O que mudou

**Interface v2 "Bloco".**
- Barra lateral, uma atividade por tela, Entrada em lista com leitura, Fila, painel do item e paleta Ctrl K.
- Fechar o dia na própria folha.
- Desfazer pelo aviso, tanto o estado quanto o e-mail.
- Teclado e leitor de tela revisados na Entrada, no Hoje e no item.

**E-mail.**
- Revisar a triagem em sequência.
- Organizar e-mails por clique: lixeira, arquivo e spam, com uma confirmação curta e desfazer por até 2 minutos.
- A sincronização continua só leitura.

**Delegar e o assistente.**
- Delegar em dois toques (tecla D) e a tela Delegados, por pessoa e há quanto tempo.
- O assistente em qualquer tela (tecla A). Ele conversa, recebe arquivos e propõe planos que você aprova na conversa.

**Memória e aprendizado:**
- **Hábitos.** O TARS percebe o que você faz sempre e propõe uma vez; só vale depois que você aprova.
- **Conversa do assistente.** Leva as 6 últimas mensagens e um resumo do resto.
- **Lembranças.** Ficam quentes, mornas ou arquivadas conforme o uso.
- **Fichas e mapa.** Fichas de projeto com versões, fichas de pessoa e o mapa dos projetos.
- **O Jev.** Filtra antes do modelo de texto:
  - a triagem passa a conhecer seus hábitos;
  - o assistente responde direto o que vence, o que falta hoje e quem está com o quê;
  - a Biblioteca manda ao modelo só os trechos que ajudam.
- **Diário.** Fica em IA → Memória e mostra uma vez por semana se a memória está ajudando e quanto custa (teto de US$ 0,15 por dia).
- **Pausar.** Tudo pode ser pausado em IA → Memória.

**Biblioteca.**
- Bibliotecas separadas por projeto.
- Caminhos do Windows normalizados.

**Backup e demonstração.**
- Backup portátil com restauração.
- Dados de demonstração com 45 dias.

## Baixar e atualizar

- Windows amd64: **tars-windows.exe**.
- Linux amd64: **tars-linux**.
- **SHA256SUMS** e arquivos `.sha256`: para conferir os downloads. O atualizador também exige essa conferência.

Pare o TARS, faça uma cópia da pasta de dados e substitua o executável. As migrações `0042` a `0051` são aplicadas na abertura. Não há banco nem dados de usuário nos arquivos da release.

## Validação e limites

- **O que passou.** Vet, suíte Go com invariantes e os builds para Linux e Windows, sem CGO. A interface foi conferida em Chromium headless, em 1440 e 390 px, com dados de demonstração.
- **O que não foi medido.** A memória, o roteador e a reordenação da Biblioteca foram testados com respostas simuladas. Os limiares deles ainda não rodaram com a chave real.
- **Semana de aceite.** O guia está em `docs/aceite-memoria.md`: o que medir antes, durante e depois de uma semana de uso, e o que ajustar.
