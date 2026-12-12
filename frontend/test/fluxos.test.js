import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdtemp, rm } from 'node:fs/promises';
import { createServer } from 'node:net';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { once } from 'node:events';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright';

const exe = fileURLToPath(new URL(process.platform === 'win32' ? '../../dist/tars.exe' : '../../dist/tars', import.meta.url));

async function iniciar(t, modo, confirmar = () => true) {
  const pasta = await mkdtemp(join(tmpdir(), 'tars-browser-'));
  let processo, fim;
  t.after(async () => {
    try {
      if (processo?.exitCode === null) processo.kill('SIGTERM');
      await fim;
    } finally {
      await rm(pasta, { recursive: true, force: true });
    }
  });
  const socket = createServer();
  socket.listen(0, '127.0.0.1');
  await once(socket, 'listening');
  const { port } = socket.address();
  await new Promise((resolve, reject) => socket.close(err => err ? reject(err) : resolve()));
  const endereco = 'http://127.0.0.1:' + port;
  processo = spawn(exe, ['-porta', String(port), '-dados', pasta, ...modo], { stdio: ['ignore', 'pipe', 'pipe'] });
  fim = once(processo, 'close');
  fim.catch(() => {});
  let saida = '';
  processo.stdout.on('data', b => { saida += b; });
  processo.stderr.on('data', b => { saida += b; });
  const prazo = Date.now() + 6000;
  while (Date.now() < prazo && processo.exitCode === null) {
    const r = await fetch(endereco + '/api/sessao', { signal: AbortSignal.timeout(300) }).catch(() => null);
    if (r?.ok && confirmar(saida)) return { endereco, saida };
    await new Promise(resolve => setTimeout(resolve, 30));
  }
  throw new Error('O servidor de teste não iniciou: ' + saida);
}

async function navegador(t) {
  const browser = await chromium.launch();
  t.after(() => browser.close());
  const pagina = await browser.newPage({ viewport: { width: 1280, height: 900 } });
  pagina.setDefaultTimeout(6000);
  return pagina;
}

test('desktop fecha o diálogo ao clicar fora e acompanha o retorno de uma delegação', async t => {
  const { endereco } = await iniciar(t, ['-demo']);
  const p = await navegador(t);
  await p.goto(endereco);
  await p.getByRole('button', { name: /^Revisar o plano de manutenção/ }).click();
  await p.getByRole('dialog').waitFor();
  await p.mouse.click(4, 4);
  await p.getByRole('dialog').waitFor({ state: 'hidden' });

  await p.getByRole('button', { name: 'Adicionar urgente' }).click();
  await p.getByLabel('Título', { exact: true }).fill('Verificar retorno fictício');
  await p.getByLabel('Motivo ou quem pediu').fill('Teste Desktop');
  await p.getByRole('button', { name: 'Criar tarefa' }).click();
  await p.getByRole('button', { name: /^Verificar retorno fictício/ }).click();
  await p.getByRole('button', { name: 'Delegar', exact: true }).click();
  await p.getByLabel('Pessoa responsável').fill('Pessoa de teste');
  await p.getByLabel('Motivo da delegação').fill('Conferir documento fictício');
  await p.getByRole('button', { name: 'Salvar', exact: true }).click();
  await p.getByRole('link', { name: /^Delegações/ }).click();

  await p.getByRole('button', { name: /Pessoa de teste/ }).click();
  await p.getByRole('button', { name: 'Registrar retorno', exact: true }).click();
  await p.getByLabel('O que voltou e o que falta fazer').fill('Documento de teste entregue');
  await p.getByRole('button', { name: 'Salvar', exact: true }).click();
  await p.getByRole('button', { name: 'Histórico', exact: true }).click();
  await p.getByRole('button', { name: /Pessoa de teste/ }).click();
  await p.getByText('Documento de teste entregue', { exact: true }).waitFor();
});

test('desktop corrige o plano, aprende preferências e acompanha uma cobrança', async t => {
  const { endereco } = await iniciar(t, ['-demo']);
  const p = await navegador(t);
  await p.goto(endereco);
  const plano = p.getByRole('region', { name: 'Plano do TARS' });
  const ordem = plano.getByRole('list', { name: 'Providências em ordem de prioridade' });
  await ordem.getByRole('listitem').first().waitFor();
  const titulo = 'Revisar o plano de manutenção da rede';
  await p.getByRole('region', { name: 'Foco de hoje' }).getByRole('button', { name: new RegExp('^' + titulo) }).click();
  const modal = p.getByRole('dialog');
  await modal.getByRole('button', { name: 'Delegar', exact: true }).click();
  await modal.getByLabel('Pessoa responsável').fill('Pessoa de teste');
  await modal.getByLabel('Motivo da delegação').fill('Conferir a janela fictícia');
  await modal.getByRole('button', { name: 'Salvar', exact: true }).click();
  await p.getByRole('link', { name: /^Delegações/ }).click();
  await p.getByRole('button', { name: /Pessoa de teste/ }).click();
  await modal.getByRole('button', { name: 'Corrigir prioridade' }).click();
  const preferencia = 'Cobrar retornos que bloqueiam mudanças com janela confirmada.';
  await modal.getByLabel('O que o TARS deve considerar').fill(preferencia);
  await modal.getByLabel('Lembrar para casos semelhantes').check();
  await modal.getByRole('button', { name: 'Salvar', exact: true }).click();
  await p.getByRole('link', { name: 'Hoje', exact: true }).click();
  const cobranca = ordem.getByRole('listitem').filter({ hasText: titulo });
  await cobranca.getByText('Rascunho de cobrança', { exact: true }).click();
  await cobranca.getByText(/Olá, Pessoa de teste/).waitFor();
  await cobranca.getByRole('button', { name: 'Registrar cobrança feita' }).click();
  await cobranca.waitFor({ state: 'detached' });
  await plano.getByText('Preferências aprendidas', { exact: true }).click();
  await plano.getByText(preferencia, { exact: true }).waitFor();
  await plano.getByRole('button', { name: 'Editar', exact: true }).click();
  await plano.getByLabel('Preferência', { exact: true }).fill('Cobrar retornos de mudanças previstas para hoje.');
  await plano.getByRole('button', { name: 'Salvar preferência' }).click();
  await plano.getByText('Cobrar retornos de mudanças previstas para hoje.', { exact: true }).waitFor();
  await plano.getByRole('button', { name: 'Esquecer' }).click();
  await plano.getByText('Preferências aprendidas', { exact: true }).waitFor({ state: 'detached' });
  await p.setViewportSize({ width: 360, height: 810 });
  await p.emulateMedia({ colorScheme: 'dark' });
  assert.equal(await p.evaluate(() => document.documentElement.scrollWidth > innerWidth), false);
});

test('desktop administra convites e salva limites globais e individuais', async t => {
  const nomeAdmin = 'Administrador de teste';
  const { endereco, saida } = await iniciar(t, ['-equipe', '-criar-admin', 'admin@example.test', '-admin-usuario', 'admin-teste', '-admin-nome', nomeAdmin],
    s => s.includes('/#convite/'));
  const token = saida.match(/#convite\/([A-Z2-7]{52})/)[1];
  const admin = await navegador(t);
  await admin.goto(endereco + '/#convite/' + token);
  await admin.getByLabel('Senha', { exact: true }).fill('senha-ficticia-desktop');
  await admin.getByRole('button', { name: 'Ativar conta', exact: true }).click();
  const sessao = admin.getByRole('group', { name: 'Sessão do TARS' });
  await sessao.getByText(nomeAdmin, { exact: true }).waitFor();
  await sessao.getByText('@admin-teste', { exact: true }).waitFor();
  await admin.getByRole('link', { name: 'Contas', exact: true }).click();
  await admin.getByLabel('Nome', { exact: true }).fill('Chefia de teste');
  await admin.getByLabel('Usuário', { exact: true }).fill('chefia');
  await admin.getByLabel('E-mail', { exact: true }).fill('chefia@example.test');
  await admin.getByLabel('Perfil', { exact: true }).selectOption('chefia');
  await admin.getByRole('button', { name: 'Gerar convite', exact: true }).click();
  await admin.getByLabel('Link do convite', { exact: true }).waitFor();

  await admin.getByRole('button', { name: 'Consumo de IA' }).click();
  assert.equal(await admin.getByRole('link', { name: 'Criar chave no OpenRouter' }).getAttribute('href'), 'https://openrouter.ai/settings/keys');
  await admin.getByRole('button', { name: 'Editar limites: Equipe' }).click();
  await admin.getByLabel('Limite mensal em US$').fill('12,34');
  await admin.getByRole('button', { name: 'Salvar limites' }).click();
  await admin.getByText('Limites atualizados.', { exact: true }).waitFor();
  await admin.getByRole('button', { name: 'Editar limites: Chefia de teste' }).click();
  await admin.getByLabel('Limite diário em US$').fill('0');
  await admin.getByRole('button', { name: 'Salvar limites' }).click();
  await admin.getByText('Limites atualizados.', { exact: true }).waitFor();
  await admin.reload();
  await admin.getByRole('button', { name: 'Consumo de IA' }).click();
  await admin.getByRole('row', { name: /Equipe.*12,34/ }).waitFor();
  await admin.getByRole('row', { name: /Chefia de teste.*Limite de US\$\s*0,00/ }).waitFor();
  await admin.getByRole('button', { name: 'Salvar configuração' }).click();
  await admin.getByText('Chamadas ao OpenRouter pausadas.', { exact: true }).waitFor();
  await admin.getByRole('link', { name: 'Hoje', exact: true }).click();
  await admin.setViewportSize({ width: 360, height: 800 });
  await sessao.getByText('@admin-teste', { exact: true }).waitFor();
  assert.equal(await admin.evaluate(() => document.documentElement.scrollWidth > innerWidth), false);
});

test('desktop gerencia projetos e tarefas locais sem credenciais externas', async t => {
  const { endereco } = await iniciar(t, []);
  const p = await navegador(t);
  await p.goto(endereco + '/#tarefas');
  await p.getByRole('region', { name: 'Área de tarefas' }).waitFor();
  const sessao = p.getByRole('group', { name: 'Sessão do TARS' });
  await sessao.getByText('Modo local', { exact: true }).waitFor();
  await sessao.getByText('Sem login', { exact: true }).waitFor();
  await p.keyboard.press('Alt+q');
  await p.getByRole('dialog').getByLabel('Título', { exact: true }).fill('Revisar a agenda fictícia');
  await p.getByRole('button', { name: 'Criar tarefa', exact: true }).click();
  await p.getByRole('button', { name: 'Revisar a agenda fictícia', exact: true }).waitFor();

  await p.getByRole('link', { name: 'Projetos', exact: true }).click();
  await p.getByRole('button', { name: 'Novo projeto', exact: true }).click();
  await p.getByLabel('Nome do projeto').fill('Instalação de teste');
  await p.getByRole('dialog').getByRole('button', { name: 'Criar projeto', exact: true }).click();
  await p.getByRole('heading', { name: 'Instalação de teste', exact: true }).waitFor();
  const novaSecao = p.getByRole('button', { name: 'Nova seção', exact: true });
  await novaSecao.click();
  await p.getByLabel('Nome da seção').press('Escape');
  await p.waitForFunction(() => document.activeElement?.textContent.trim() === 'Nova seção');
  await novaSecao.click();
  await p.getByLabel('Nome da seção').fill('Montagem');
  await p.getByRole('button', { name: 'Salvar seção', exact: true }).click();

  const montagem = p.getByRole('region', { name: 'Montagem', exact: true });
  await montagem.getByLabel('Opções de Montagem').click();
  await montagem.getByRole('button', { name: 'Remover seção', exact: true }).click();
  await p.waitForFunction(() => document.activeElement?.textContent.trim() === 'Cancelar');
  await montagem.getByRole('button', { name: 'Cancelar', exact: true }).click();
  const adicionarTarefa = montagem.getByRole('button', { name: 'Adicionar tarefa', exact: true });
  await adicionarTarefa.click();
  await montagem.getByLabel('Prazo da nova tarefa').press('Escape');
  await p.waitForFunction(() => document.activeElement?.textContent.trim() === 'Adicionar tarefa');
  await adicionarTarefa.click();
  await montagem.getByLabel('Título da nova tarefa').fill('Conferir materiais sintéticos');
  await montagem.getByRole('button', { name: 'Hoje', exact: true }).click();
  await montagem.getByLabel('Prioridade da nova tarefa').selectOption({ label: 'Alta' });
  await montagem.getByRole('button', { name: 'Adicionar', exact: true }).click();
  await montagem.getByRole('button', { name: 'Cancelar', exact: true }).click();
  await p.getByRole('button', { name: 'Quadro', exact: true }).click();
  await montagem.getByRole('button', { name: /^Conferir materiais sintéticos/ }).click();
  const dialogo = p.getByRole('dialog');
  await dialogo.getByLabel('Nova subtarefa').fill('Checar a lista fictícia');
  await dialogo.getByRole('button', { name: 'Adicionar subtarefa', exact: true }).click();
  await dialogo.getByRole('checkbox', { name: 'Checar a lista fictícia' }).check();
  await dialogo.getByRole('heading', { name: /Subtarefas 1\/1/ }).waitFor();
  await p.mouse.click(4, 4);
  await dialogo.waitFor({ state: 'hidden' });

  await p.getByRole('link', { name: 'Tarefas', exact: true }).click();
  await p.getByRole('button', { name: 'Prazos', exact: true }).click();
  await p.keyboard.press('Alt+/');
  const busca = p.getByRole('searchbox', { name: 'Buscar tarefas' });
  await p.waitForFunction(() => document.activeElement?.getAttribute('aria-label') === 'Buscar tarefas');
  await busca.fill('sinteticos');
  const hoje = p.getByRole('region', { name: 'Hoje', exact: true });
  await hoje.getByRole('button', { name: 'Concluir: Conferir materiais sintéticos', exact: true }).click();
  await p.getByRole('button', { name: 'Desfazer', exact: true }).click();
  await hoje.getByRole('button', { name: /^Conferir materiais sintéticos/ }).click();
  await dialogo.getByRole('button', { name: 'Mover para a lixeira', exact: true }).click();
  await p.getByRole('button', { name: 'Lixeira', exact: true }).click();
  await p.getByRole('button', { name: 'Restaurar: Conferir materiais sintéticos' }).click();
  await p.getByRole('heading', { name: 'Lixeira vazia', exact: true }).waitFor();

  await p.reload();
  await p.getByRole('button', { name: 'Todas', exact: true }).click();
  await p.getByRole('button', { name: /^Conferir materiais sintéticos/ }).waitFor();
  await p.keyboard.press('Alt+/');
  await p.waitForFunction(() => document.activeElement?.getAttribute('aria-label') === 'Buscar tarefas');
  await p.getByRole('link', { name: 'Instalação de teste', exact: true }).click();
  await p.getByRole('heading', { name: 'Instalação de teste', exact: true }).waitFor();
  assert.notEqual(await p.evaluate(() => document.activeElement.getAttribute('aria-label')), 'Buscar tarefas');
});

test('chat pessoal propõe a alteração e registra trabalho em atividade institucional', async t => {
  const { endereco } = await iniciar(t, ['-demo']);
  const p = await navegador(t);
  await p.goto(endereco + '/#assistente');
  const chat = p.getByRole('region', { name: 'Conversa com o TARS' });
  await chat.getByLabel('Mensagem').fill('Crie uma tarefa Conferir a rede fictícia');
  await chat.getByRole('button', { name: 'Enviar', exact: true }).click();
  const proposta = chat.getByRole('region', { name: 'Proposta de alteração' });
  await proposta.getByText('Conferir a rede fictícia', { exact: true }).waitFor();
  const antes = await p.evaluate(() => fetch('/api/painel').then(r => r.json()));
  assert.equal(antes.tarefas.some(t => t.titulo === 'Conferir a rede fictícia'), false);
  await proposta.getByRole('button', { name: 'Confirmar alteração' }).click();
  await proposta.getByText('Alteração aplicada.', { exact: true }).waitFor();

  await p.getByRole('link', { name: 'Fila de entrada', exact: true }).click();
  const fila = p.getByRole('region', { name: 'Atividades', exact: true });
  await fila.getByLabel('Triagem de e-mails').selectOption('direto');
  await fila.getByRole('button', { name: /^Retorno sobre a janela de manutenção/ }).click();
  const d = p.getByRole('dialog');
  await d.getByText(/Confirme se a equipe pode acompanhar/i).waitFor();
  await d.getByText('Registrar trabalho', { exact: true }).click();
  await d.getByLabel('O que foi feito ou precisa ficar registrado').fill('O turno da manhã foi confirmado.');
  await d.getByRole('button', { name: 'Salvar registro' }).click();
  await d.getByText('O turno da manhã foi confirmado.', { exact: true }).waitFor();
  await d.getByLabel('Tipo de registro').selectOption('conclusao');
  await d.getByLabel('O que foi feito ou precisa ficar registrado').fill('Confirmação de teste concluída.');
  await d.getByLabel('Marcar a atividade como concluída').check();
  await d.getByRole('button', { name: 'Salvar registro' }).click();
  await d.waitFor({ state: 'hidden' });
  await fila.getByRole('button', { name: 'Concluídas', exact: true }).click();
  await fila.getByRole('button', { name: /^Retorno sobre a janela de manutenção/ }).click();
  await d.getByText('Confirmação de teste concluída.', { exact: true }).waitFor();
});

test('a fila separa ruído local e permite recolocar e-mails na lista normal', async t => {
  const { endereco } = await iniciar(t, ['-demo']);
  const p = await navegador(t);
  await p.goto(endereco + '/#fila');
  const fila = p.getByRole('region', { name: 'Atividades', exact: true });
  await fila.getByLabel('Triagem de e-mails').selectOption('ruido');
  await fila.getByRole('button', { name: /^Boletim semanal de tecnologia/ }).click();
  const d = p.getByRole('dialog');
  await d.getByLabel('Classificação no TARS').selectOption('manter');
  await p.getByRole('status').getByText('Classificação atualizada no TARS.', { exact: true }).waitFor();
  await d.getByRole('button', { name: 'Fechar detalhes' }).click();
  await fila.getByLabel('Triagem de e-mails').selectOption('');
  await fila.getByRole('button', { name: /^Boletim semanal de tecnologia/ }).waitFor();
});

test('chat aceita CSV e TXT como contexto da conversa', async t => {
  const { endereco } = await iniciar(t, ['-demo']);
  const p = await navegador(t);
  await p.goto(endereco + '/#assistente');
  const chat = p.getByRole('region', { name: 'Conversa com o TARS' });
  const anexar = chat.getByLabel('Arquivos de texto para o chat');
  await anexar.setInputFiles([
    { name: 'agenda.csv', mimeType: 'text/csv', buffer: Buffer.from('Dia;Atividade\n12/12;Conferir rede') },
    { name: 'notas.txt', mimeType: 'text/plain', buffer: Buffer.from('Nota fictícia de conferência.') }
  ]);
  await chat.getByRole('button', { name: 'Remover anexo: notas.txt' }).waitFor();
  await chat.getByRole('button', { name: 'Enviar', exact: true }).click();
  await chat.getByText(/2 linhas · 2 colunas/).waitFor();
  await chat.getByText(/Nota fictícia de conferência/).waitFor();
  await chat.getByRole('button', { name: 'Remover anexo: notas.txt' }).click();
  await chat.getByRole('button', { name: 'Remover anexo: notas.txt' }).waitFor({ state:'hidden' });
  await anexar.setInputFiles({ name: 'teste.exe', mimeType: 'application/octet-stream', buffer: Buffer.from('simulação') });
  await chat.getByRole('alert').getByText('Use TXT, CSV, TSV, MD, JSON ou LOG.').waitFor();
});

test('a organização mostra o vínculo no projeto e mantém histórico ao desfazer', async t => {
  const { endereco } = await iniciar(t, ['-demo']);
  const p = await navegador(t);
  await p.goto(endereco + '/#organizacao');
  const org = p.getByRole('region', { name: 'Relações automáticas' });
  await org.getByRole('button', { name: 'Organizar agora', exact: true }).click();
  await org.getByRole('button', { name: /^Restabelecer acesso ao portal de serviços/ }).waitFor();

  await p.getByRole('link', { name: 'Portal de serviços', exact: true }).click();
  const relacionadas = p.getByRole('region', { name: 'Atividades relacionadas' });
  await relacionadas.getByRole('button', { name: /^Restabelecer acesso ao portal de serviços/ }).click();
  await p.getByRole('dialog').getByRole('heading', { name: 'Restabelecer acesso ao portal de serviços' }).waitFor();
  await p.getByRole('region', { name: 'Vínculos automáticos' }).getByRole('link', { name: 'Portal de serviços' }).waitFor();
  await p.keyboard.press('Escape');

  await p.getByRole('link', { name: 'Organização', exact: true }).click();
  await org.getByRole('button', { name: /^Desfazer vínculo: Restabelecer/ }).click();
  await org.getByRole('status').getByText(/Vínculo desfeito/).waitFor();
  await org.getByRole('button', { name: 'Histórico', exact: true }).click();
  await org.getByText('Vínculo desfeito · Portal de serviços', { exact: true }).waitFor();
});

test('delegação entre contas chega ao responsável e alimenta a visão da chefia', async t => {
  const { endereco, saida } = await iniciar(t, ['-equipe', '-criar-admin', 'admin@example.test'], s => s.includes('/#convite/'));
  const token = saida.match(/#convite\/([A-Z2-7]{52})/)[1];
  const admin = await navegador(t);
  const ativar = async (p, url) => {
    await p.goto(url);
    await p.getByLabel('Senha', { exact: true }).fill('senha-ficticia-delegacao');
    await p.getByRole('button', { name: 'Ativar conta', exact: true }).click();
    await p.getByRole('button', { name: 'Nova tarefa', exact: true }).waitFor();
  };
  await ativar(admin, endereco + '/#convite/' + token);
  const conv = async (usuario, nome, perfil) => {
    const r = await admin.request.post(endereco + '/api/admin/convite', { data: { usuario, nome, perfil, email: usuario + '@example.test' } });
    assert.equal(r.status(), 200);
    return (await r.json()).link;
  };
  const colega = await navegador(t);
  await ativar(colega, await conv('colega-teste', 'Pessoa Colega', 'usuario'));
  const gestora = await navegador(t);
  await ativar(gestora, await conv('gestora-teste', 'Pessoa Gestora', 'chefia'));

  const titulo = 'Aferir estações fictícias';
  await admin.getByRole('button', { name: 'Nova tarefa', exact: true }).click();
  await admin.getByRole('dialog').getByLabel('Título', { exact: true }).fill(titulo);
  await admin.getByRole('button', { name: 'Criar tarefa', exact: true }).click();
  await admin.getByRole('link', { name: 'Fila de entrada', exact: true }).click();
  await admin.getByRole('region', { name: 'Atividades', exact: true }).getByRole('button', { name: /^Aferir estações fictícias/ }).click();
  await admin.getByRole('button', { name: 'Delegar', exact: true }).click();
  await admin.getByLabel('Conta responsável').selectOption('colega-teste');
  await admin.getByLabel('Motivo da delegação').fill('Conferir a relação simulada.');
  await admin.getByRole('button', { name: 'Salvar', exact: true }).click();
  const d = admin.getByRole('dialog');
  await d.waitFor({ state: 'hidden' });

  await colega.getByRole('link', { name: /^Delegações/ }).click();
  await colega.getByRole('button', { name: /^Recebidas/ }).click();
  await colega.getByRole('button', { name: /^Aferir estações fictícias/ }).click();
  await colega.getByText(/Retorno hoje/).waitFor();
  await colega.getByRole('button', { name: 'Aceitar delegação', exact: true }).click();
  await colega.getByText('Delegação aceita.', { exact: true }).waitFor();

  await gestora.getByRole('link', { name: 'Equipe', exact: true }).click();
  await gestora.getByRole('heading', { name: 'O que pede atenção', exact: true }).waitFor();
  await gestora.getByRole('link', { name: titulo, exact: true }).waitFor();
  await gestora.getByRole('button', { name: /Retornos a cobrar/ }).click();
  await gestora.getByRole('heading', { name: 'Andamento das atividades', exact: true }).waitFor();
  await gestora.getByRole('link', { name: titulo, exact: true }).click();
  await gestora.getByRole('dialog').getByRole('heading', { name: titulo, exact: true }).waitFor();
  await gestora.getByRole('dialog').getByText('Retorno combinado', { exact: true }).waitFor();
  assert.equal(await gestora.getByRole('button', { name: 'Editar', exact: true }).count(), 0);
  await gestora.keyboard.press('Escape');
  await gestora.getByRole('link', { name: 'Voltar à equipe', exact: true }).click();
  await gestora.getByRole('heading', { name: 'Andamento das atividades', exact: true }).waitFor();
  await gestora.getByText('Retornos a cobrar', { exact: true }).waitFor();

  await colega.getByRole('button', { name: 'Registrar andamento', exact: true }).click();
  await colega.getByLabel('Andamento', { exact: true }).fill('Primeira parte conferida.');
  await colega.getByRole('button', { name: 'Salvar andamento', exact: true }).click();
  await colega.getByText('Primeira parte conferida.', { exact: true }).waitFor();
  await colega.getByRole('button', { name: 'Devolver', exact: true }).click();
  await colega.getByLabel('Resultado da devolução').fill('Conferência de teste concluída.');
  await colega.getByRole('button', { name: 'Confirmar devolução', exact: true }).click();
  await colega.getByText('Atividade devolvida com o resultado.', { exact: true }).waitFor();

  await admin.reload();
  await admin.getByRole('region', { name: 'Atividades', exact: true }).getByRole('button', { name: /^Aferir estações fictícias/ }).click();
  await d.getByText('Conferência de teste concluída.', { exact: true }).waitFor();
  await d.getByText('Primeira parte conferida.', { exact: true }).waitFor();
});
