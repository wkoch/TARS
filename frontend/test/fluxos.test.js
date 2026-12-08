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

test('desktop administra convites e salva limites globais e individuais', async t => {
  const { endereco, saida } = await iniciar(t, ['-equipe', '-criar-admin', 'admin@example.test'],
    s => s.includes('/#convite/'));
  const token = saida.match(/#convite\/([A-Z2-7]{52})/)[1];
  const admin = await navegador(t);
  await admin.goto(endereco + '/#convite/' + token);
  await admin.getByLabel('Senha', { exact: true }).fill('senha-ficticia-desktop');
  await admin.getByRole('button', { name: 'Ativar conta', exact: true }).click();
  await admin.getByRole('link', { name: 'Contas', exact: true }).click();
  await admin.getByLabel('Nome', { exact: true }).fill('Chefia de teste');
  await admin.getByLabel('Usuário', { exact: true }).fill('chefia');
  await admin.getByLabel('E-mail', { exact: true }).fill('chefia@example.test');
  await admin.getByLabel('Perfil', { exact: true }).selectOption('chefia');
  await admin.getByRole('button', { name: 'Gerar convite', exact: true }).click();
  await admin.getByLabel('Link do convite', { exact: true }).waitFor();

  await admin.getByRole('button', { name: 'Consumo de IA' }).click();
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
  assert.equal(await admin.evaluate(() => document.documentElement.scrollWidth > innerWidth), false);
});
