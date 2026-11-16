"""Gera somente a demonstração descartável usada por verificar.cjs. Não inicia servidor."""
import argparse
import json
import os
from pathlib import Path
import shutil
import sqlite3
import subprocess
import tempfile
from datetime import datetime, timezone

args_parser = argparse.ArgumentParser()
args_parser.add_argument('--dados', required=True)
args = args_parser.parse_args()
target = Path(args.dados).resolve()
root_tmp = Path(tempfile.gettempdir()).resolve()
if root_tmp not in target.parents or not any(p.startswith('tars-ui-') for p in target.parts):
    raise SystemExit('Use um diretório exclusivo tars-ui-* dentro da pasta temporária.')
if target.exists() and any(target.iterdir()):
    raise SystemExit('O diretório deve estar vazio; dados existentes nunca são substituídos.')
repo = Path(__file__).resolve().parents[5]
work = Path(tempfile.mkdtemp(prefix='.tmp-ui-reteste-', dir=repo))
try:
    code = 'package main\nimport("context";"log";"time";"tars/internal/demonstracao")\nfunc main(){if err:=demonstracao.Criar(context.Background(),'+json.dumps(str(target))+',time.Now());err!=nil{log.Fatal(err)}}\n'
    (work / 'main.go').write_text(code)
    env = dict(os.environ)
    env['GOCACHE'] = str(target.parent / 'go-cache')
    env['CGO_ENABLED'] = '0'
    subprocess.run(['go', 'run', './'+work.name], cwd=repo, env=env, check=True)
finally:
    shutil.rmtree(work)
with sqlite3.connect(target / 'tars.db') as db:
    today = db.execute('SELECT MAX(data) FROM dia').fetchone()[0]
    db.execute("UPDATE item SET estado='triado' WHERE estado='no_foco' AND id IN (SELECT item_id FROM escolha WHERE data=?)", (today,))
    db.execute('DELETE FROM escolha WHERE data=?', (today,))
    db.execute('DELETE FROM dia WHERE data=?', (today,))
    now = datetime.now(timezone.utc).isoformat().replace('+00:00', 'Z')
    for i in range(1, 5):
        db.execute('INSERT INTO habito(id,sinal,campo,valor,resultado,n,k,limite_inferior,estado,proposto_em,ultima_evidencia) VALUES (?,?,?,?,?,?,?,?,?,?,?)',
                   (900+i, 'projeto', 'solicitante', 'Pessoa QA reteste '+str(i), '1', 12, 12, .81, 'proposto', now, now))
    for i in range(1, 3):
        db.execute('INSERT INTO lembranca(id,texto,tipo,origem_tipo,criada_em,atualizada_em,estado) VALUES (?,?,?,?,?,?,?)',
                   (900+i, 'Lembrança fictícia reteste '+str(i), 'fato', 'dono', now, now, 'morna'))
    for version in (1, 2):
        db.execute('INSERT INTO ficha_projeto(projeto_id,versao,texto_json,criada_em) VALUES (?,?,?,?)',
                   (1, version, json.dumps({'resumo': 'Resumo fictício reteste versão '+str(version)}), now))
print('Demonstração preparada em', target, '— eventos preservados; IA e painel desligados.')
