## O que mudou

**Menos falhas da IA**
- **"Propor projetos":** falhava com os modelos da OpenAI, como o Luna, porque uma das ferramentas ia com um campo vazio que esses modelos recusam. Já não falha.
- **Prazo sem citação:** um prazo cuja citação não aparece no texto é descartado, e o resumo do item fica. Isso deixou de contar como falha.
- **Citação:** passa a ser aceita mesmo com diferenças de aspas, espaços e maiúsculas.

**Sino de avisos.** Substitui as faixas do topo.
- **Cores:** vermelho para problemas sérios, ocre para falhas de IA e azul para avisos comuns. O número fica com a cor do aviso mais urgente.
- **Dispensar:** cada aviso tem um X, e há "Limpar todos". Um aviso dispensado volta quando o fato muda.
- **Propostas de hábito:** aparecem no sino como link e continuam no painel delas.

**Overlays**
- **Delegar:** aberto sobre o painel do item, agora recebe os cliques.
- **Fechar:** todo overlay fecha com um clique fora, inclusive o assistente.
- **Projeto:** o seletor de projeto cabe no painel do item.

**Hoje**
- **Marcar feito:** não pisca mais a lista.
- **Margens:** iguais às das outras telas.
- **Fechamento:** Voltar não anima; a folha só se destaca quando o dia fecha de fato.
- **Focar:** é o novo nome de "Só a folha". O Ctrl K, o assistente e o sino funcionam nele, e a barra lateral fica recolhida.
- **Barra lateral:** recolhida, não pisca mais ao trocar de tela.

**Entrada.** Ao abrir um item aparecem o projeto sugerido pela IA e a escolha manual do projeto.

**Projetos**
- **Abas:** "Em andamento" e "Concluídos".
- **Projetos parados:** os ativos mostram há quantos dias não têm item de serviço concluído. Os sinais aparecem aos 3, 14 e 30 dias, ajustáveis em Configuração → Dia e feriados.
- **Mapa:** mostra as ligações com projetos concluídos, em cinza.

**Biblioteca.** A do menu é a principal. A de cada projeto se abre pelo projeto e mostra só o que é dele.

## Baixar e atualizar

- Windows amd64: **tars-windows.exe**.
- Linux amd64: **tars-linux**.
- **SHA256SUMS** e arquivos `.sha256`: para conferir os downloads. O atualizador também exige essa conferência.

Pare o TARS e substitua o executável. A migração `0052` é aplicada na abertura.
