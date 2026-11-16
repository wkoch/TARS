# Reproduzir os defeitos principais

`reproduzir.cjs` é uma suíte focada de **nove verificações**, derivada da bateria maior. Ela exige o comportamento correto: no código auditado, a preparação passa e oito verificações acusam os defeitos documentados, incluindo duas observações de UX do editor de agenda. Não é a reprodução integral das 699 verificações exploratórias.

Use apenas uma instância de demonstração descartável, com a IA desligada, outra porta e outro diretório de dados. O script cria itens e prompts fictícios; restaura os pesos/horários depois dos testes. Não executa MOVE de e-mail, instala atualização ou usa modelos de IA.

É necessário ter Playwright e Chromium disponíveis como ferramentas de teste. Não se adicionou dependência ao `go.mod`, nem build de frontend ao TARS. A pasta temporária usada na auditoria não faz parte do repositório e pode já ter sido removida.

Exemplo, depois de iniciar e autenticar uma demonstração em `127.0.0.1:7890`:

```bash
TARS_AUDIT_SYNTHETIC=1 \
PLAYWRIGHT_MODULE=/caminho/do/playwright \
CHROMIUM_EXECUTABLE=/caminho/do/chrome-headless-shell \
TARS_AUDIT_BASE=http://127.0.0.1:7890 \
node docs/relatorios/ui-2026-11-16/scripts/reproduzir.cjs
```

`PLAYWRIGHT_MODULE` pode ser omitido se `require('playwright')` já resolver no ambiente. `CHROMIUM_EXECUTABLE` pode ser omitido se o navegador gerenciado pelo Playwright estiver instalado. A senha padrão é fictícia (`SenhaFicticia2026!`); `TARS_AUDIT_PASSWORD` permite outra senha **da demonstração**. `TARS_AUDIT_OUTPUT` indica onde gravar o JSON opcional.

O script recusa a porta 7878, exige a confirmação explícita de dados sintéticos e verifica a identificação de demonstração no campo de nome. Isso não substitui preparar uma cópia isolada corretamente.

Saídas: `0` = todos os critérios passaram; `1` = critérios falharam; `2` = erro de preparação/execução. Antes das correções, a saída `1` é esperada. Não interprete os resultados brutos antigos da exploração como testes de regressão aprovados/reprovados sem ler as classificações em `resumo.json`.

O trace `../evidencias/confirmacoes-trace.zip` conserva os testes com atraso real de resposta e outros estados fictícios. Pode ser inspecionado com `playwright show-trace`. Ele não contém a sessão do TARS real do dono.

Reteste independente do commit `5df906f`: o caso de horário foi adaptado ao novo `input type=time`, verificando a validação nativa e contornando-a apenas no DOM de teste para também conferir a rejeição no servidor. Os nove casos passam, mas isso não cobre a corrida R01 encontrada na bateria ampliada. Consulte [o reteste](../reteste/RETESTE.md).
