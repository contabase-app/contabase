# ContaBase - Backup e Restore

## Objetivo

Este guia mostra como guardar e recuperar dados do ContaBase com seguranca.
O banco principal e SQLite, entao os dados ficam concentrados em arquivos.

## Onde ficam os dados

- Banco SQLite: `data/contabase.db`
- Uploads: `data/uploads/`
- Backups: `data/backups/`

## Backup pelo painel

O painel administrativo pode exportar o banco atual em formato `.db` avulso, sem `.manifest.json` e sem arquivos fisicos de upload. Esse backup inclui os dados do banco, mas nao inclui anexos, comprovantes, imagens nem os segredos do ambiente.

Use quando quiser uma copia rapida do banco. Para restaura-lo no painel, marque a confirmacao informada de backup sem manifesto; o painel valida o SQLite, schema, migrations, integridade e foreign keys antes da troca. Para recuperacao completa, inclusive uploads, use o pacote operacional `scripts/ops/backup.sh`.

Na mesma tela, o administrador global ve o local logico `DATA_DIR/backups/` e
os metadados de ate sete snapshots diarios: nome base, data/hora e tamanho. A
rotina verifica a cobertura a cada hora, cria no maximo um arquivo por dia civil
e nunca substitui o snapshot daquele dia depois de reinicios ou imports. O
arquivo publicado fica somente leitura. Backups pre-restore e pre-migration
continuam em subdiretorios separados e fora dessa rotacao.

Na transicao, o backup automatico legado mais antigo de cada dia retido e
adotado como snapshot diario. As duplicatas legadas do mesmo dia so sao
removidas depois que o arquivo protegido existe. A interface nao abre conteudo,
nao revela o caminho absoluto do servidor e nao cria links adicionais. A
presenca na lista nao comprova integridade nem substitui um teste periodico de
restore. Dias em que a aplicacao ficou desligada nao podem ser recriados.

## Restauração pelo painel

O painel restaura **somente o banco SQLite**. Anexos, comprovantes, imagens e outros arquivos em `data/uploads/` não estão incluídos no `.db` exportado pelo painel e não são restaurados, apagados ou substituídos pelo restore administrativo. Para backup completo com banco e uploads, use o backup operacional descrito abaixo. Preserve `data/uploads/` e as chaves do `.env.docker` separadamente.

O backup pode ser importado de duas formas:

- **Com manifesto `.manifest.json` (v1):** informe o banco `.db` e o manifesto correspondente. O painel valida SHA-256, tamanho, schema declarado, schema efetivo, registro de migrations, `integrity_check`, `foreign_key_check` e estrutura mínima. O campo `file` do manifesto precisa ser um nome simples seguro, mas o arquivo `.db` pode ter sido renomeado: a identidade e comprovada pelo conteudo (SHA-256, tamanho e schema), nao pelo nome fisico. Se o manifesto for enviado e falhar, a importacao e rejeitada; nao existe fallback automatico para o modo sem manifesto.
- **SQLite bruto sem manifesto (exportacao do painel):** o arquivo `.db` exportado pelo proprio ContaBase pode ser restaurado sem manifesto, desde que o operador marque a confirmacao explicita de **backup sem manifesto (exportacao SQLite bruta)**. O servidor valida integralmente o arquivo SQLite, schema, migrations, integridade e foreign keys antes de qualquer troca. Sem essa confirmacao informada, o upload e recusado. O modo legado explicito anterior continua aceito pelo nome de campo `legacy_restore=1`.

Arquivo invalido, corrompido, schema futuro/desconhecido, manifesto invalido, checksum ou tamanho divergente, nome de arquivo malicioso e conflito entre manifesto e confirmacao de backup sem manifesto sao rejeitados antes de tocar no banco ativo. As mensagens distinguem essas categorias e os logs registram o motivo seguro (`manifest_invalid`, `checksum_mismatch`, `schema_future`, `not_sqlite`, etc.) sem expor caminhos internos ou dados financeiros.

O checksum do manifesto e evidencia de integridade do arquivo, nao autenticacao contra substituicao intencional de banco e manifesto por quem controla o filesystem. Nao trate o manifesto como assinatura criptografica.

### Compatibilidade entre versoes

- Todo backup valido produzido por uma versao suportada permanece restauravel em versoes posteriores enquanto houver caminho de migrations suportado.
- A compatibilidade depende de formato reconhecido, versao de manifesto reconhecida (quando presente), schema, cadeia de migrations, integridade, estrutura do banco e validacoes de seguranca; nao de um numero de beta da aplicacao.
- Backups de schema 83 (Beta 8/Beta 9/Beta 10) sao importados com as migrations suportadas ate o schema atual. A importacao nao fabrica fechamentos de investimento nem confirmacoes financeiras para dados historicos.
- Backups de schema 84 preservam fechamentos e confirmacoes existentes.
- Backups de versao mais recente com schema ou formato futuro sao rejeitados. Atualizacao de uma instalacao existente e importacao de arquivo sao operacoes distintas; e o rollback de banco exige restore explicito do backup pre-migration/pre-restore, pois nao ha down migration automatica.

### Limites, autenticacao e prazos

A importacao administrativa aceita requisicoes de ate 50 MiB e estende os prazos de leitura e de resposta para 15 minutos por requisicao, acima dos prazos globais do servidor (60 s de leitura e 120 s de escrita). A restauracao pelo setup (bootstrap) aceita ate 32 MiB e tambem usa prazos de 15 minutos para leitura e resposta nessa rota, mantendo token local de setup, CSRF e rate limit. Nenhum desses limites amplia a autenticacao: o painel exige ADMIN global, sessao recente, CSRF e revalidacao antes da troca; o bootstrap exige token de setup valido, CSRF e limitacao de tentativas.

Os limites incluem o corpo multipart inteiro, inclusive o manifesto e os campos do formulário. Se o envio exceder **32 MiB** e couber em **50 MiB**, conclua a configuração inicial de uma instalação nova ou descartável. Entre como administrador global, abra o painel de backups, reautentique-se quando solicitado e importe o arquivo com o manifesto correspondente ou com a confirmação de backup sem manifesto, conforme a origem.

Faça isso apenas com autorização para substituir o banco inteiro. A restauração descarta os dados da configuração inicial e quaisquer gravações posteriores ao backup, invalida as sessões e exige novo login com uma conta do banco restaurado. Preserve os uploads e as chaves separadamente. Esse procedimento não atende a envios acima de 50 MiB.

Se a instalacao usa reverse proxy, configure tambem limites compativeis; caso contrario, o proxy pode cortar o upload antes de o ContaBase concluir:

```nginx
client_max_body_size 50m;
client_body_timeout 15m;
proxy_read_timeout 15m;
proxy_send_timeout 15m;
```

Em Caddy ou outro proxy, ajuste os timeouts equivalentes de leitura e escrita do corpo. O painel so afirma sucesso depois de receber a confirmacao do servidor; se a conexao cair, ele mostra resultado nao confirmado e orienta a verificar o estado antes de tentar novamente. O limite de 60 s/120 s do servidor global continua valendo para as demais rotas.

Restaurar um backup descarta todas as gravacoes feitas depois dele. Use um binario compativel com o schema restaurado e preserve uma copia do banco atual se houver dados recentes a analisar. Referencias de anexos presentes no banco restaurado sao contadas de forma nao destrutiva e referencias ausentes sao apenas registradas em log; nenhum arquivo e removido ou criado para "adequar" uploads ao banco.

## Backup operacional

O pacote operacional canonico reune, em um unico diretorio versionado:

- banco SQLite;
- uploads;
- `manifest.txt`, com `backup_id`, versao anterior e metadados;
- `checksums.sha256`, para verificacao de integridade.

Antes de finalizar o pacote, o helper exige `integrity_check` e
`foreign_key_check` sem erros. O restore valida manifesto, inventario e
checksums antes de substituir o estado ativo.

O pacote nao inclui `.env.docker`, chaves ou segredos. Preserve esses itens
separadamente, fora do Git e com acesso restrito.

Exemplo:

```bash
chmod +x scripts/ops/backup.sh scripts/ops/restore.sh
./scripts/ops/backup.sh /caminho/seguro/para/backups
```

O script imprime como ultima linha o caminho exato do pacote `backup-*` criado.
Nao selecione o backup por glob, timestamp aproximado ou "mais recente".

## Backup automatico antes de update

`scripts/update-contabase-docker.sh` para a stack e, quando encontra
`data/contabase.db`, cria obrigatoriamente um pacote canonico antes de alterar
configuracao, checkout ou runtime. Os updaters Release e Source da Beta 8
seguem o mesmo contrato fail-closed de backup canonico antes da mutacao. O
helper vem do commit Git alvo e sua identidade e conferida antes do uso.

- banco e uploads ausentes: estado inexistente, update pode continuar sem pacote;
- banco ausente e uploads presentes: estado inconsistente, update falha;
- banco invalido, ambiguo ou ilegivel: update falha;
- `--no-backup`: recusado; nao existe bypass de backup.

O resumo mostra o caminho do pacote, o `backup_id` e a versao anterior gravada.

Na Beta 8, o updater tambem publica o snapshot pre-migration com
`.manifest.json` de integridade. Preserve o caminho/ID do pacote e o manifesto:
eles sao a referencia para o restore normal e para o retorno explicito a Beta 7.
O schema 83 remove as estruturas de Reservas e nao possui down migration; depois
que o banco for aberto pela Beta 8, nao existe downgrade in-place.

Desde a Beta 11, o schema 84 aplica a migration `investment_patrimony_integration`
sobre o schema 83. Preserve o snapshot pre-migration e o manifesto: o retorno a
Beta 10 exige restore desse pacote compativel com o binario anterior. A migration
84 tambem nao possui down migration e nao preserva gravacoes posteriores ao
backup.

A Beta 12 mantem o schema 84, sem migration nova, e exige o gate cumulativo de
retrocompatibilidade de backups tambem no Release Preflight publico e na
validacao privada. Backups sinteticos e reais de Beta 8, Beta 9, Beta 10 e Beta
11 permanecem restauráveis; a Beta 12 adiciona sua propria fixture a matriz sem
alterar as anteriores.

## O que precisa ser preservado

Guarde fora do Git e em local seguro:

- `data/contabase.db`
- `data/uploads/`
- `.env.docker`
- `AUTH_ENCRYPTION_KEY`
- `SECURITY_MASTER_KEY`
- `CONTABASE_SETUP_TOKEN`, enquanto o setup nao foi concluido

## Como restaurar

O restore e uma decisao operacional explicita. Pare a aplicacao e use o pacote
exato informado pelo update:

```bash
docker compose down
CONFIRM_APP_STOPPED=yes \
  DATA_DIR="$PWD/data" \
  DB_FILE="$PWD/data/contabase.db" \
  UPLOADS_DIR="$PWD/data/uploads" \
  ./scripts/ops/restore.sh /caminho/exato/do/pacote/backup-YYYYMMDDTHHMMSSZ-IDENTIFICADOR
docker compose up -d --build
```

O restore substitui banco e uploads e descarta alteracoes posteriores ao backup.
Leia os avisos do script e valide que o pacote pertence a essa instalacao.

## Falha durante update

Antes de o runtime novo iniciar, o atualizador pode reativar somente o runtime
anterior. Depois que o runtime novo tiver sido iniciado, ele pode ter executado
migrations. Nesse caso o atualizador:

- para o runtime novo;
- nao reativa automaticamente o runtime antigo;
- preserva o estado que falhou para diagnostico;
- informa o pacote pre-update e o comando oficial de restore;
- termina com erro para exigir decisao explicita do operador.

Nunca inicie o runtime antigo sobre um banco possivelmente migrado sem avaliar
compatibilidade ou restaurar conscientemente o pacote pre-update.

## Retorno da Beta 8 para a Beta 7

Nao existe downgrade in-place suportado da Beta 8 para a Beta 7 depois que o
banco foi aberto pela Beta 8.

Para retornar:

1. pare a Beta 8;
2. preserve separadamente o estado atual para diagnostico;
3. selecione pelo caminho/ID o pacote pre-update imutavel;
4. execute o `restore.sh` oficial e confirme integridade e foreign keys;
5. ative exatamente o runtime Beta 7;
6. valide o healthcheck e execute um smoke funcional;
7. so entao reabra o acesso.

Essa escolha descarta deliberadamente alteracoes feitas depois do pacote
pre-update. Nunca modifique ou reutilize o pacote como area de trabalho.

## Dicas praticas

- Nunca copie o `.db` enquanto a aplicacao estiver gravando sem usar um metodo seguro.
- Sempre teste o restore em ambiente de teste antes de depender do backup.
- Depois de restaurar, confira se o login e o healthcheck voltaram.
- Se o 2FA mudar de chave, preserve `AUTH_ENCRYPTION_KEY` para evitar perda de acesso.

## Erros comuns

| Problema | O que verificar |
|---|---|
| Anexos somem apos restore | Use o pacote canonico, que inclui `uploads/`, pelo `restore.sh`. |
| 2FA antigo nao funciona apos restore | Confirme se `AUTH_ENCRYPTION_KEY` e o `.env.docker` original foram preservados. |
| Banco volta mas o app nao sobe | Veja `docker compose logs --tail 100 contabase`. |
| Backup nao inclui o que voce esperava | Confirme se voce fez backup operacional, nao apenas exportacao do painel. |

## Veja tambem

- [Configuracao](configuracao.md)
- [Atualizacao](atualizacao.md)
- [Seguranca](seguranca.md)
