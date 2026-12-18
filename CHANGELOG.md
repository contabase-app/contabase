# Changelog

Registro das alterações relevantes do ContaBase.

Este arquivo organiza as mudanças por versão e por tipo:

* **Adicionado**: novos recursos.
* **Alterado**: mudanças em funcionalidades existentes.
* **Corrigido**: correções de bugs.
* **Removido**: funcionalidades ou arquivos removidos.
* **Segurança**: mudanças relacionadas à segurança.
* **Limitações conhecidas**: pontos ainda não resolvidos nesta versão.

## [v1.0.0-beta.12] — consistência financeira entre usuários e operação segura

### Adicionado
- **Liquidação operacional pelo USER:** usuários com papel USER podem confirmar pagamentos e recebimentos de receitas e despesas elegíveis em contas comuns ativas do workspace, com revalidação transacional de papel, vínculo, workspace, conta e status.
- **Pagamento integral e parcial de faturas pelo USER:** o pagamento da fatura usa a permissão operacional `transactions:settle`, aceita quitação integral ou parcial e permite escolher a conta elegível. O pagamento parcial exige uma identidade durável de operação e devolve o estado confirmado sem duplicar débito em retries.
- **Coordenação entre abas e proteção contra duplicidade:** o pagamento parcial é coordenado por Web Locks e armazenamento local, reutiliza a mesma intenção após reload, timeout ou resposta perdida e bloqueia com segurança em origens sem contexto seguro ou sem coordenação disponível.
- **Comprovantes operacionais compartilhados:** o USER pode anexar um comprovante a lançamento operacional elegível de outro usuário do mesmo workspace, sem alterar valores ou outros campos, e consultar comprovantes compartilhados aos quais tem acesso. Substituição, exclusão e envio para lançamento inelegível são recusados.
- **Investimentos somente leitura para USER:** a permissão `investments:read` passa a integrar o papel USER, mantendo MANAGER e ADMIN com leitura e escrita. O USER acessa Investimentos, vê patrimônio, composição e fontes consolidadas, e recebe a interface sem ações de escrita; o backend rejeita mutações diretas.
- **Controles de interface por papel:** Lançamentos, Contas, Faturas, Notificações, Investimentos e Configurações exibem somente ações autorizadas ao papel ativo, mantendo detalhes em modo read-only quando a edição não é permitida.

### Alterado
- **Dashboard e Investimentos com a mesma base para todos os papéis:** a resolução financeira e patrimonial exibida a ADMIN, MANAGER e USER no mesmo workspace usa a mesma fonte consolidada, sem depender do papel do visualizador e sem alterar fórmulas, saldos ou regras financeiras.
- **Detalhe de lançamento operacional:** o painel de detalhes do USER apresenta dados, histórico, comprovantes e as ações operacionais permitidas (confirmar pagamento/recebimento e anexar comprovante quando elegível) em uma folha somente leitura, sem campos de edição, exclusão ou movimentação de investimento.
- **Fluxo de pagamento de fatura:** o modal de pagamento parcial ganhou estados de confirmação, erro, pendência e reenvio seguro, com atualização HTMX/OOB coerente e feedback compreensível quando a resposta é indeterminada.
- **Feedback de backup e restauração:** a importação e o restore exibem mensagens específicas por categoria de rejeição e mantêm o formulário em estado seguro quando o envio falha ou excede o prazo.
- **CSS compilado sincronizado:** o stylesheet gerado pelo processo oficial inclui a classe `whitespace-pre-wrap` usada pelo formulário de lançamento, mantendo o asset versionado coerente com os templates.

### Corrigido
- **Divergência financeira entre usuários:** ADMIN, MANAGER e USER do mesmo workspace deixam de ver saldos, posições patrimoniais, indicadores e composição de contas diferentes; a avaliação consolidada é a mesma para todos os papéis.
- **Acesso ao módulo de Investimentos:** o USER autorizado deixa de ser bloqueado na navegação e nas rotas de leitura de Investimentos, preservando o isolamento por workspace e o bloqueio de todas as rotas de escrita.
- **Pagamento duplicado de fatura:** duplo submit, concorrência entre abas, resposta atrasada, timeout, reabertura do modal e repetição após reload reutilizam a mesma intenção e não geram segundo débito; uma nova intenção legítima continua permitida.
- **Retrocompatibilidade de backups:** restauração e importação aceitam backups SQLite válidos de versões suportadas (schemas 83 e 84), aplicam as migrations suportadas e preservam integridade, foreign keys, dados financeiros e isolamento por workspace; schema ou formato futuro é rejeitado sem alterar o banco.
- **Backups renomeados com manifesto:** um `.db` renomeado continua válido quando acompanhado de manifesto v1 com SHA-256, tamanho e schema correspondentes; o campo `file` do manifesto é metadado e nunca resolve caminhos.
- **Importação de backup sem manifesto:** a exportação SQLite bruta só é aceita com confirmação explícita de backup sem manifesto; manifesto inválido, conflito entre manifesto e confirmação, extensão inválida, arquivo corrompido e nome malicioso são rejeitados antes de qualquer alteração.
- **Segurança de admissão do bootstrap:** o restore pelo setup mantém token local, CSRF, rate limit, validação integral do arquivo e do manifesto, revalidação e rollback seguro antes de substituir o banco.
- **Manifesto de backup da própria versão:** o backup pré-migration gerado pela versão candidata passa a ser validado no gate de compatibilidade, assim como o backup administrativo e o restore com manifesto original ou renomeado.
- **Listas e notificações por papel:** ações de edição, exclusão, reversão, agendamento e operações em lote deixam de aparecer para o USER e continuam disponíveis para ADMIN e MANAGER quando aplicáveis.

### Segurança
- **Autorização revalidada na transação:** liquidação de lançamentos, anexos e pagamentos de fatura revalidam membro, papel, permissão, workspace, elegibilidade e estado dentro da transação de escrita; falha de consulta ou de autorização bloqueia a operação.
- **Investimentos separados do fluxo financeiro:** a permissão de leitura de Investimentos não concede escrita; todas as rotas mutáveis continuam exigindo `investments:write`, CSRF e autorização de papel, inclusive com a flag do módulo desligada.
- **Comprovantes sem sobrescrita:** uploads operacionais são aditivos, validados por tipo e tamanho, restritos ao workspace e rejeitados quando o lançamento já possui comprovante ou não é elegível.
- **Admissão de restore fail-closed:** uploads inválidos, manifesto malformado, conflito de consentimento, timeout e arquivos acima dos limites configurados são rejeitados sem alterar banco, uploads, journal ou criar backup pre-restore.
- **Gate obrigatório de backups:** `scripts/tests/test_backup_compatibility.sh` passa a integrar o `release-validation.sh` público e privado, com inventário fechado de fixtures sintéticas, checksums, ausência de skips e verificação estruturada do stream de testes.
- **Toolchain Go 1.26.12:** `go.mod` e `Dockerfile` passam a usar Go 1.26.12, corrigindo vulnerabilidades da biblioteca padrão detectadas pelo `govulncheck` (GO-2026-7052, GO-2026-7051, GO-2026-7049, GO-2026-7039 e GO-2026-7037).
- **Dependência transitiva de build:** `source-map-js` é atualizada de 1.2.1 para 1.2.2, corrigindo a denegação de serviço no parsing de source maps (GHSA-68fv-2mgg-jv7q, CVE-2026-93749). A dependência é usada apenas na compilação do CSS e não integra a imagem de runtime.

### Compatibilidade
- **Schema 84 preservado:** a Beta 12 não adiciona migration nem altera schema, tabelas, triggers ou regras financeiras existentes.
- **Backups suportados:** backups sintéticos e reais de Beta 8, Beta 9, Beta 10 (schema 83) e Beta 11 (schema 84) continuam restauráveis pelo contrato cumulativo; a matriz histórica ganha a fixture da Beta 12 sem alterar as anteriores.
- **Atualização:** instalações na Beta 11 (schema 84) atualizam sem etapa de banco; instalações em schema 83 aplicam a migration 84 existente uma única vez.
- **Contrato de retrocompatibilidade:** toda nova versão adiciona sua própria cobertura sintética; fixture ausente, checksum divergente, teste ignorado, falha de importação, bootstrap ou atualização bloqueiam a publicação.
- **Pagamento parcial em origens não seguras:** permanece aceita a limitação de origens HTTP sem contexto seguro ou sem Web Locks; o pagamento parcial do USER falha fechado e o pagamento integral permanece disponível quando o fluxo não exige coordenação entre abas.
- **Backup administrativo:** continua restaurando somente o banco SQLite; uploads e comprovantes físicos não são incluídos, apagados ou substituídos pelo restore administrativo.

### Limitações conhecidas
- O pagamento parcial pelo USER requer contexto seguro e suporte a Web Locks com armazenamento local disponível; sem essa coordenação, a ação fica bloqueada sem gerar requisição financeira insegura.
- O backup administrativo do painel restaura apenas o banco SQLite e não inclui os arquivos físicos dos comprovantes e uploads; use o pacote operacional para recuperação completa.
- A importação administrativa aceita até 50 MiB e o restore pelo setup até 32 MiB, com prazos de leitura e resposta de 15 minutos por requisição; configurações de proxy devem ser compatíveis.
- O teste preexistente `scripts/tests/test_update_backup_contract.sh` mantém falhas no simulador systemd (12 no macOS e Linux comum, 17 como root); a dívida permanece registrada e não substitui a validação real de instalação e atualização em Linux descartável.
- A pendência herdada da Beta 7 sobre recorrências legadas permanece aberta.

## [v1.0.0-beta.11] — integração patrimonial de investimentos e schema 84

### Adicionado
- **Preferência de avaliação por conta:** contas `INVESTMENT` usam `PATRIMONY` por padrão e aceitam `FINANCIAL` como escolha explícita. A preferência é persistida em `accounts.investment_valuation_source` e pode ser revista na conta.
- **Conferência dos investimentos:** confirmação append-only com evidência canônica, token SHA-256, data efetiva e autoria; a revogação também é registrada como nova versão.
- **Fechamentos de posição append-only:** `investment_valuation_closures` registra a decisão de cada operação, a posição selada e o token de operações, sem atualizar ou apagar versões anteriores.
- **Avaliação derivada:** o valor atualizado dos investimentos considera aportes elegíveis, estornos, resgates conciliados e operações já incorporadas, com cutoff civil e sem criar lançamentos financeiros.
- **Painel patrimonial em Investimentos:** capital aplicado, valorização nominal e percentual quando comparáveis, conferência, fonte efetiva e motivo de fallback.
- **Carteira consolidada:** indicadores, distribuição por conta e por tipo com rosca, filtros por busca, conta, tipo e status, agrupamentos por tipo, conta ou sem grupos, ordenação e ações rápidas.
- **Dashboard sem limitador de contas:** a lista de contas elegíveis deixa de ser truncada; não há expansão, paginação ou botão “Ver todas” nessa lista.
- **Tipos predefinidos e personalizados no cadastro e na edição:** o seletor oferece os tipos comuns e a opção “Outro tipo (personalizado)”, mantendo o texto original dos tipos já registrados. Um tipo predefinido correspondente é selecionado; um tipo legado ou personalizado abre a opção personalizada com o texto atual.
- **Reconhecimento de posições legadas:** posições manuais importadas da Beta 10 sem fechamento de operações são utilizadas pela leitura quando a avaliação é comprovável, sem fabricar evidências. Operações anteriores já representadas são automáticas, aportes posteriores ajustam o valor e resgates sem redução C2A continuam indisponíveis.
- **Avaliação por conta nas configurações e em Investimentos:** a edição de uma conta `INVESTMENT` e a central “Revisar contas de investimento” compartilham a mesma preferência, mostram fonte efetiva, patrimônio conhecido, conferência e pendências, e oferecem o caminho de confirmação por conta.
- **Feedback de preferência versus conferência:** salvar “valor atualizado dos investimentos” não confirma conferência; a interface informa quando o Dashboard continua no saldo registrado na conta por pendências reais e lista essas pendências com acesso às aplicações da conta.
- **Migration 84 (`investment_patrimony_integration`):** adiciona a coluna de preferência e as duas famílias de evidência com triggers de imutabilidade e validação.

### Alterado
- **Dashboard e Investimentos com a mesma fonte:** as duas telas usam o resolvedor de avaliação efetiva por conta; o Dashboard identifica `valor atualizado dos investimentos` ou `saldo registrado na conta` e explica o fallback.
- **Nomenclatura de resgates:** os fluxos e textos de retirada passam a usar “resgate” de forma consistente, sem alterar os contratos de dados.
- **Formulário de investimento:** a ordem dos campos, as superfícies de seleção, os detalhes complementares e o comportamento responsivo foram refinados; a edição reutiliza o seletor de tipo e preserva o texto original de tipos personalizados e legados.
- **Formulário de posição:** a confirmação de operações só é exibida para mesma data ou operações retroativas registradas depois da observação. A aplicação inicial e aportes anteriores já registrados são automáticos; aportes posteriores seguem o ajuste normal. A seção fica oculta quando não há decisão necessária e nenhuma opção é pré-selecionada.
- **Indicadores da carteira:** a ordem passa a ser Patrimônio investido, Valorização, Valor no Dashboard e Capital aplicado; o patrimônio recebe o maior destaque e o total traz “Valor utilizado no Dashboard”.
- **Novo aporte padronizado:** o formulário reutiliza superfícies de origem, ajuda monetária curta, organização em etapas e seletor de tipos do cadastro; condições específicas da compra ficam em detalhes complementares.
- **Aviso de avaliação pendente:** a página de Investimentos sinaliza contas com aplicações e preferência pelo valor atualizado que ainda usam saldo registrado na conta, com ação “Revisar contas”; escolha explícita por saldo registrado na conta não gera aviso.
- **Tabela e distribuição da carteira:** alinhamento de valores, indicação de indisponibilidade, base de cálculo da rosca, agrupamentos e alvos de toque no mobile foram padronizados.
- **Nomes de tipos reconhecidos:** abreviações como `CDB`, `LCI`, `LCA`, `LC`, `RDB`, `CRI`, `CRA`, `ETF` e `FII` são normalizadas para exibição e filtro, sem alterar o valor gravado.

- **Configurações de Contas compactas:** a listagem usa linhas com indicador patrimonial discreto, criação e edição em drawer lateral, ações secundárias em menu contextual e arquivadas recolhíveis. A configuração avançada permanece na edição da conta.
- **Revisão de contas progressiva:** contas regularizadas mostram apenas o valor utilizado no Dashboard, o estado patrimonial e Configurar; contas em revisão mostram a pendência e um caminho direto para o registro responsável. Conferência e desfazer conferência aparecem somente quando aplicáveis.
- **Resumo sem indicador redundante:** quando o patrimônio investido e o valor no Dashboard coincidem e as contas estão regularizadas, o resumo exibe “Valor atualizado no Dashboard” junto ao patrimônio e oculta o indicador duplicado. A distribuição identifica a base de cada visão.

- **Linguagem de investimentos padronizada:** a interface passa a usar Atualizar valor, Data de referência, Valor atual, Valor do investimento, Tipo de resgate, Data do resgate, Aplicações que serão resgatadas, Capital resgatado, Tributação, Nota de negociação, Detalhes deste aporte e Saldo a conferir.
- **Resgate simplificado:** o formulário separa tipo, data, valor recebido, aplicações, capital resgatado opcional e observações. Com uma única aplicação selecionada, o valor recebido total é usado automaticamente; com várias, a distribuição é explícita e validada. Resgate total encerra apenas as aplicações selecionadas.
- **Listagem por grupos:** cada tipo ou conta forma um bloco recolhível com quantidade, patrimônio, valorização monetária e percentual e participação na carteira. Os subtotais indicam se representam a carteira inteira ou apenas o que está exibido.
- **Composição do patrimônio:** as duas barras independentes foram substituídas por uma composição única de capital aplicado e valorização, com tratamento próprio para perdas e indisponibilidade. A participação da valorização no patrimônio é distinta da valorização percentual sobre o capital.
- **Valorização por tipo:** gráfico compacto de barras horizontais com referência zero, escala comum e percentual agregado sobre o capital comparável, sem média simples.
- **Resumo com datas de referência:** o resumo mostra a data ou o intervalo das posições, redistribui as larguras quando há três indicadores e não sugere atualização em tempo real.
- **Revisão de contas refinada:** contas conferidas mostram um único valor e o estado Investimentos conferidos; quando nenhuma precisa de revisão, a mensagem é “Todas as contas de investimento estão conferidas.” A configuração avançada permanece recolhida.
- **Dashboard com comunicação mais precisa:** percentuais da composição usam a mesma precisão, as linhas de investimento usam identificação compacta da fonte e o texto esclarece que o Saldo total inclui contas e investimentos, não apenas dinheiro disponível.
- **Acabamento visual de Investimentos consolidado:** a listagem da carteira adota a linguagem premium definitiva, com identificação de instituição e conta por aplicação e testes de contrato alinhados ao layout.
- **Investimentos responsivos no mobile:** o resumo mantém o patrimônio em largura integral, valorização e capital aplicado lado a lado quando há espaço e “Valor no Dashboard” em linha própria; o gráfico fica centralizado com o total na rosca e a legenda vira lista, com filtros, grupos e registros adaptados ao toque.
- **Página de detalhes modernizada:** o nome da aplicação ganha destaque, o resumo financeiro prioriza o valor atual e mantém valorização e capital aplicado subordinados, com data de referência e composição no rodapé.
- **Evolução, aportes e resgates:** histórico e variação ajustada ficam consolidados em uma única superfície; compras, aportes e resgates usam linhas expansíveis com data, valor, situação e todos os metadados originais; zero e uma posição têm estados compactos.
- **Ações contextuais no detalhe:** Atualizar valor permanece como ação principal, Novo aporte e Registrar resgate como secundárias, e um menu contextual reúne Editar dados, Finalizar acompanhamento e cancelamentos. Justificativas de indisponibilidade ficam visíveis por teclado e toque; o menu fecha ao abrir formulários e o foco retorna ao gatilho.
- **Privacidade no detalhe:** o modo global também mascara valores do resumo, do histórico, dos aportes, dos resgates e dos blocos expansíveis.
- **Metas com resumo e cartões modernizados:** o resumo apresenta “Gastos nas metas”, “Disponível nas metas” e “Limite total” em faixa alinhada quando as coberturas não se sobrepõem, com decaimento automático para o resumo simples em caso de sobreposição; os cartões exibem “Disponível neste mês”, barra de “Limite utilizado” com percentual à direita e rodapé Utilizado/Limite mensal, sem a redundância “Limite mensal” sob o nome.
- **Percentual de utilização padronizado entre Metas e Dashboard:** os percentuais exibidos são arredondados ao inteiro mais próximo por um helper compartilhado (ex.: R$ 462,50 de R$ 1.800,00 mostra 26% nas duas telas), com a base de Tone/status preservada sobre o valor exato truncado, os limiares de cor intactos e o real acima de 100% visível no texto com a barra saturada.

### Corrigido
- **Renderização do detalhe de Investimentos:** a página deixou de interromper a renderização quando havia posições registradas; o template não usa mais a função `index` sobre a lista de posições e os estados de zero, uma e múltiplas posições voltam a ser exibidos.
- **Estorno de compra posterior à posição:** o estorno não reduz o patrimônio duas vezes; compra e estorno formam um par de efeito zero na avaliação.
- **Recibo C2A e conferência:** um recibo de transferência C2A legítimo não invalida a conferência; valor, tipo, status, efeito, contas e workspace são validados contra a aplicação registrada.
- **Settlement C2A parcial:** a evidência do fechamento passa a ser atualizada na mesma transação, em versão append-only, sem alterar a posição selada.
- **Aplicações encerradas na conferência:** aplicações legadas integralmente resgatadas ou arquivadas sem patrimônio remanescente deixam de bloquear a conferência das demais aplicações da conta. O reconhecimento exige lote `RESGATADA`, data de encerramento, última posição na data do encerramento e resgate com alocações que representam o valor recebido; igualdade isolada entre posição e resgate não é prova suficiente. Posição remanescente, compra posterior à última posição ou informação insuficiente continua exigindo regularização. Nenhum encerramento, settlement ou movimentação é fabricado.
- **Posições da Beta 10 sem fechamento:** a ausência de `investment_valuation_closures` deixou de invalidar indiscriminadamente todas as posições importadas. Posições com operações apenas anteriores à data são reconhecidas; operações na mesma data ou retroativas continuam exigindo decisão explícita.
- **Aplicações canceladas:** lotes cancelados não compõem patrimônio ativo, capital ativo ou contadores.
- **Regularização da conferência:** estornos e cancelamentos históricos não bloqueiam permanentemente uma nova confirmação; eventos posteriores relevantes continuam invalidando a conferência vigente.
- **Arredondamento de percentual negativo:** o cálculo é simétrico e usa meia-unidade afastada do zero (`-8,00%`, não `-7,99%`).
- **Validação temporal de resgates:** resgate retroativo anterior a uma posição válida passada é rejeitado; posição futura legada é ignorada e preservada.
- **Formulário de posição:** exige decisão explícita para operações ambíguas, rejeita token de operações concorrente e grava `UNDECIDED` quando o JavaScript está desligado, sem inclusão silenciosa.
- **Testes de calendário independentes:** as correções de estabilidade de datas foram preservadas sem reintroduzir o redesign cancelado do Dashboard.
- **Importação de backups antigos em conexões lentas:** a rota administrativa de importação passou a estender os prazos de leitura e de resposta para 15 minutos por requisição, acima dos timeouts globais de 60 s e 120 s, e o middleware de auditoria passou a expor o `ResponseController` ao handler. Backups de schema 83 (Beta 10, Beta 9 e Beta 8) e 84 são aceitos; versões futuras, arquivos corrompidos e uploads interrompidos continuam rejeitados sem alterar o banco atual. O limite de 50 MiB, o modo legado explícito e a confirmação de sucesso somente após o restore permanecem.
- **Dupla contagem no gasto consolidado de Metas:** quando existem metas simultâneas em categoria pai e filha, o lançamento da interseção era somado duas vezes pelo resumo consolidado. O gasto passou a ser apurado pela união das coberturas (categoria limitada e filhas diretas), contando cada lançamento elegível uma única vez; despesas distintas com valores iguais continuam somadas separadamente, e os cartões individuais preservam o consumo próprio de cada meta.
- **Pagamentos de fatura na apuração de Metas:** os lançamentos de pagamento e estorno de pagamento de fatura deixam de entrar no gasto de limites, no consolidado e no histórico da meta, adotando a mesma regra de competência do Dashboard e evitando contar duas vezes a mesma despesa (compra no cartão e quitação da fatura).
- **Divergência de percentual entre Metas e Dashboard:** os percentuais exibidos para o mesmo consumo eram diferentes (25% e 26% para R$ 462,50 de R$ 1.800,00); com o helper compartilhado, as duas telas apresentam o mesmo número sem alterar os critérios de cor.
- **Confirmação de pagamento na edição de lançamentos:** marcar um lançamento pendente como pago na edição passou a registrar a data em que o pagamento aconteceu, em vez de regravar a competência com a data do dia. A confirmação aceita pagamento imediato (hoje), retroativo ou futuro — a data futura agenda a confirmação automática, sem antecipar o efeito no saldo. A data de vencimento e a competência originais são preservadas, o saldo é movimentado uma única vez na data escolhida e lançamentos pagos ou agendados reabertos não sofrem alterações automáticas. A interface reutiliza um único campo de data com rótulo dinâmico (vencimento → pagamento), preenchido automaticamente com a data civil atual e editável; em séries e parcelamentos, o pagamento aplica-se apenas à ocorrência escolhida, e a confirmação rápida pela listagem permanece inalterada.

### Compatibilidade
- **Schema 84:** a migration 84 é aplicada uma vez em bancos no schema 83, de forma transacional, com backup pré-migration verificável.
- **Beta 10, Beta 9 e Beta 8 (schema 83) → Beta 11:** somente a migration 84 é aplicada.
- **Beta 7 (schema 82) → Beta 11:** as migrations 83 e 84 são aplicadas uma vez.
- **Tipos preservados:** a migration 84 não reescreve `investments.kind`; tipos predefinidos, personalizados e legados permanecem com o texto original e continuam disponíveis em filtros, agrupamentos e gráficos. A reclassificação manual é permitida e não altera saldos, aportes, resgates ou posições.
- **Posições e conferência após a importação:** posições manuais da Beta 10 sem fechamento permanecem visíveis e utilizáveis quando não há ambiguidade. A conferência da conta continua sendo uma confirmação separada; a posição individual e a distribuição por tipo não dependem dela, e o Dashboard não soma saldo registrado na conta com patrimônio.
- **Sem efeito financeiro retroativo:** `accounts.current_balance`, lançamentos, faturas, pagamentos, recorrências, projeções e fluxo de caixa não são reescritos; o valor atualizado dos investimentos é uma leitura, não uma movimentação.
- **Isolamento preservado:** todas as consultas e escritas novas são escopadas por `workspace_id`; autenticação, RBAC, sessões, CSRF e separação Personal/Business não foram alterados.

### Limitações conhecidas
- A migration 84 não possui down migration; o rollback exige restore do snapshot anterior à migration e descarta as gravações posteriores.
- A evolução patrimonial de 30 dias permanece indisponível quando a fonte histórica não é comprovável; contas financeiras mantêm a série atual.
- Resgates sem C2A aplicado permanecem em fallback `FINANCIAL` identificado.
- O fluxo C2A completo é coberto por testes automatizados; não há cenário C2A interativo incluído nesta versão.
- Testes manuais com leitor de tela, Safari/WebKit e HTMX interativo permanecem pendentes.
- A pendência herdada da Beta 7 sobre recorrências legadas permanece aberta.

## [v1.0.0-beta.10] — permissões do bundle e preflight antes da troca de runtime

### Adicionado
- **Preflight de acesso pelo usuário do serviço:** instalador e updater Release normalizam a árvore do bundle em staging (diretórios `0755`, arquivos `0644`, binários e wrapper `0755`) e comprovam com `runuser` que o usuário systemd não-root consegue atravessar os ancestrais, abrir o diretório, ler `VERSION`, assets e templates, executar o binário e entrar no bundle antes de qualquer parada.
- **Testes de regressão de permissões:** `scripts/tests/test_release_bundle_permissions.sh` cobre umasks restritivos, rejeição de symlink e a ordem staging → parada; `scripts/tests/test_release_update_permissions_systemd.sh` cobre o fluxo completo de atualização Beta 7 → Beta 9 com systemd real, usuário não-root e umask 077. O teste de permissões passa a integrar o `release-validation` canônico.

### Alterado
- **Instalador e updater Release:** o staging é preparado e validado enquanto o runtime atual continua ativo. Falha de permissão aborta antes de parar o serviço ou substituir o bundle.
- **Ativação do bundle:** o swap só ocorre a partir de staging validado e sem symlink; o bundle anterior é preservado.
- **Limpeza de staging:** o trap de saída remove o staging desta execução em caso de falha.
- **Publicação de estado:** `contabase.env` e `install-state.env` continuam sendo gravados somente após restart, healthcheck e verificação do runtime.

### Corrigido
- **Atualização binária sob umask restritivo:** a extração feita pelo wrapper com umask 077 deixava diretórios `0700` e arquivos `0600`; o serviço não conseguia acessar o bundle e o healthcheck falhava. A Beta 10 normaliza o staging e valida o acesso do usuário do serviço antes da troca.

### Compatibilidade
- Schema 83; nenhuma migration nova é adicionada.
- Instalações em schema 83 (Beta 8 e Beta 9) atualizam sem etapa de banco.
- Instalações em schema 82 (Beta 7) aplicam a migration 83 uma vez, com backup pré-migration verificável.
- Nenhuma alteração em cálculo financeiro, autenticação da aplicação, RBAC, workspace, faturas, pagamentos, recorrências ou Investimentos.
- A Beta 9 pública permanece imutável. A Beta 10 foi publicada como prerelease; consulte a nota da versão para o contrato completo.

### Limitações conhecidas
- A migration 83 continua sem down migration; o rollback exige restore do snapshot pré-migration.
- A ativação do Release Bootstrap permanece em gate separado e depende da homologação da Beta 10 e da publicação do canal.
- A promoção de GHCR `:beta` e do canal de instalação depende da homologação dos bytes distribuídos e de autorização própria.
- A pendência herdada da Beta 7 sobre recorrências legadas permanece aberta: a movimentação pode ignorar ocorrências em faturas já pagas.
- Testes manuais com leitor de tela e Safari/WebKit não foram executados nesta versão.

## [v1.0.0-beta.9] — distribuição standalone corrigida e instalador endurecido

### Adicionado
- **Wrapper autenticado nos pacotes Release:** `contabase-linux-amd64.tar.gz` e `contabase-linux-arm64.tar.gz` passam a incluir `contabase/lib/contabase-update-wrapper.sh`. A Beta 8 publicou pacotes sem esse arquivo, e o instalador standalone da mesma tag exige o wrapper dentro do bundle autenticado, sem fallback; a instalação nova pelo caminho Release ficou impossível com os artefatos publicados.
- **Teste de artifact real:** `scripts/tests/test_release_artifact_installer_wrapper.sh` valida, sobre o pacote gerado, presença, conteúdo, digest e recusa quando o wrapper está ausente ou divergente.
- **Preflight do instalador no release-validation:** o pipeline canônico passa a executar `scripts/tests/test_installer_update_preflight.sh`, cobrindo dispatcher atômico, preservação do dispatcher anterior em falha, `install-mode`, rejeição de destino-diretório, primeira instalação sem serviço existente, execução única do Bootstrap, reexec com ambiente sanitizado e pins independentes.
- **Cobertura de portabilidade do F2:** `test_update_docker_tag.sh` passa a usar `stat` compatível com GNU e BSD.

### Alterado
- **Instalador Release:** o wrapper é validado dentro do bundle antes de qualquer escrita, com SHA-256 conferido antes e depois da instalação e sem fallback para download não autenticado.
- **Bootstrap autenticado:** reexec com ambiente sanitizado; variável externa não contorna a sanitização; execução única preservada.
- **Go 1.26.11:** `go.mod` e `Dockerfile` passam a usar a toolchain 1.26.11.
- **Fixture de crash SQLite/WAL:** `test_backup_restore_package.sh` estabiliza a fixture de crash e a limpeza de sinais, sem alterar o código de backup ou restore.

### Corrigido
- **Instalação standalone impossível na Beta 8:** a causa era o bundle Release sem `lib/contabase-update-wrapper.sh`. O instalador falhava fechado antes de qualquer mutação, e os downloads e checksums publicados permaneceram íntegros.
- **Preflight do instalador fora do pipeline:** a validação do instalador Release passou a integrar o release-validation canônico, em vez de depender de execução manual.

### Compatibilidade
- Schema permanece 83; nenhuma migration nova é adicionada.
- Instalações em schema 83 (Beta 8) atualizam sem etapa de banco.
- Instalações em schema 82 (Beta 7) aplicam a migration 83 uma vez, com backup pré-migration verificável.
- Nenhuma alteração em cálculo financeiro, autenticação da aplicação, RBAC, workspace, faturas, pagamentos, recorrências ou transferências.

### Limitações conhecidas
- A migration 83 continua sem down migration; o rollback exige restore do snapshot pré-migration.
- A promoção de `:beta` e do canal de instalação depende da homologação dos bytes distribuídos e de autorização própria.
- A pendência herdada da Beta 7 sobre recorrências legadas permanece aberta: a movimentação pode ignorar ocorrências em faturas já pagas.
- Testes manuais com leitor de tela e Safari/WebKit não foram executados nesta versão.

## [v1.0.0-beta.8] — Dashboard V2, remoção de Reservas e atualização autenticada

### Adicionado
- **Backup pré-migration verificável:** o snapshot anterior à migration passa a ser publicado com `.manifest.json` contendo SHA-256, tamanho, schema e data. O restore administrativo valida manifesto, integridade SQLite e foreign keys.
- **Atualização autenticada:** dispatcher beta.8 com `updater.sha256`, commit autorizado, verificação de bundle, `flock` e proveniência de instalação.
- **Transição beta.7 → beta.8:** bootstrap isolado do updater Release reutiliza o dispatcher autenticado; Docker por tag e Source por tag permanecem suportados.
- **Transferências pendentes:** aba dedicada e edição/confirmação de transferências.
- **Dashboard V2 como página principal:** a rota inicial passa a servir exclusivamente o Dashboard V2, com um snapshot financeiro único e consistente para os oito cartões do resumo. O refresh HTMX reutiliza o mesmo snapshot sem escritas adicionais e responde 503 quando a fatura de referência está ausente, preservando o comportamento HTMX.
- **Notificações interativas:** notificações de vencimento e pagamento passam a oferecer navegação contextual até a fatura ou o lançamento correspondente e ação de pagamento direto, com os gestos de swipe preservados.
- **Orientação de atualização no admin:** diagnóstico de versão/canal e instruções específicas por método.
- **Saldo total e obrigações (F1):** o Dashboard passa a separar o saldo total das contas não arquivadas que não são cartão de crédito das obrigações de 30 e 60 dias. A composição não subtrai Reservas nem infere dinheiro disponível; quando a composição não é comprovável, o indicador aparece como indisponível.
- **Apoiar o Projeto:** o rodapé do aplicativo passa a exibir o link "Apoiar o Projeto" por padrão, apontando para a página pública de apoio do site oficial (`https://contabase.pages.dev/apoiar/`, que acompanha a publicação da versão). `CONTABASE_SUPPORT_URL` substitui opcionalmente o destino: aceita apenas HTTPS com caminho `/apoiar/` (HTTP somente em loopback, para validação local); valor vazio ou inválido é ignorado com segurança e o destino padrão volta a ser usado.
- **Restore administrativo com manifesto:** modo legado explícito apenas para backups antigos sem manifesto.

### Alterado
- **Schema 83:** a migration `reserve_physical_removal` remove as tabelas e o histórico de Reservas, além de notificações e dismissals exclusivos.
- **Independência de Investimentos:** operações de investimento deixam de depender de referências de Reservas; a política de ativação por flag não muda e a Beta 8 não habilita o módulo publicamente por si.
- **Updaters Docker/Source:** atualização por tag, identidade de runtime, `flock` obrigatório e recuperação compatíveis com o schema atual.
- **Documentação:** atualização, backup/restore, permissões, regras financeiras e notas da versão refletem o domínio sem Reservas e os contratos da Beta 8.
- **Shell Premium Fintech global:** navegação, cabeçalhos e larguras de conteúdo passam a usar o mesmo shell do Dashboard em todas as páginas, com tokens visuais globais unificados e componentes compartilhados; aliases de cor legados foram removidos sem mudança de identidade visual.
- **Harmonização visual:** Investimentos, Faturas, Relatórios, Administração e demais páginas foram harmonizados com o design system; CSS legado sem uso foi removido, os logos dos cartões foram refinados e o espaçamento do bloco financeiro ajustado.
- **PWA:** a instalação do PWA foi restaurada e os fluxos financeiros receberam refinamentos de usabilidade em máscaras, recibos e formulários.
- **Acessibilidade e responsividade:** foco, contraste e áreas de toque revisados nas superfícies harmonizadas; teclado, estados e comportamento responsivo preservados.

### Removido
- **Domínio de Reservas:** tabelas `boxes`, `box_virtual_ledger` e `box_contribution_lifecycle_events`, notificações/dismissals exclusivos, rotas, handlers, serviços, templates e assets.
- **Integrações de Reservas em Metas, Dashboard, Investimentos e lançamentos.**
- **Dashboard V1:** a implementação legada do dashboard (templates, handlers e assets) foi removida; a rota inicial serve apenas o Dashboard V2.

### Corrigido
- **Pagamento — cancelamento durante a transação:** o toggle distingue cancelamento anterior ao commit do driver (HTTP 408, sem efeito) de falha genérica de commit (HTTP 409/429, resultado indeterminado). A idempotência, o histórico e o saldo continuam protegidos.
- **Exclusão recorrente — contenção SQLite:** falha `SQLITE_BUSY`/`SQLITE_BUSY_SNAPSHOT` no insert do skip ou na remoção das transações, antes do commit, retorna HTTP 503 com `Retry-After: 1` e mensagem clara. O rollback preserva transação, série e skip sem exclusão parcial; contenção no commit permanece indeterminada (409) e não é tratada como sucesso.
- **Faturas — prioridade e atualização atômica:** a Central reordena os cartões pela prioridade canônica de pagamento e atualiza carrossel e detalhe em uma única região OOB após o commit. Se a renderização falhar depois do commit, a resposta recupera por GET e não convida a repetir a mutação.
- **Dashboard — integridade do snapshot:** erros de leitura do banco durante a composição do dashboard passam a invalidar o snapshot inteiro e responder 503, em vez de exibir uma composição parcial. O tipo de workspace deixa de ser inferido como pessoal quando a leitura falha.
- **Transferências — cartões de crédito:** transferências envolvendo cartão de crédito em qualquer ponta passam a ser rejeitadas com HTTP 422 na criação, na edição (todos os escopos, inclusive séries legadas) e na confirmação/estorno de pendentes: o efeito de saldo de uma transferência nessas contas seria artificial, e o pagamento de fatura permanece o único fluxo legítimo que movimenta valor com cartões. Registros legados permanecem legíveis, sem regularização automática.
- **Exclusão de categorias:** excluir categoria com dependentes financeiros (lançamentos, regras de recorrência, limites de custo, subcategorias e classificações de resultado de investimento) passa a ser bloqueado com HTTP 409 e mensagem genérica "Categoria em uso e não pode ser removida.", em vez de destruir vínculos históricos por `SET NULL`/`CASCADE`. A operação é transacional, valida a posse da categoria no workspace, responde 404 para categoria inexistente ou de outro workspace e falha fechado em concorrência de FK.
- **Restore — journal de recuperação:** a validação do journal de restore passa a aceitar o layout de staging real produzido pelos writers (`.contabase-import-*` e `.contabase-bootstrap-restore-*` no primeiro nível do diretório do banco), permitindo que o servidor se recupere sozinho após interrupção entre a preparação e a conclusão do restore. Candidatos fora do diretório do banco, aninhamento mais profundo e extensões que não sejam `.db` continuam rejeitados.
- **Restore — autenticação após backup legado:** após a restauração de um backup legado, as rotas do Dashboard e de transações podiam manter a conexão SQLite anterior à substituição do runtime. A rota inicial consultava o banco já fechado, interpretava a falha como ausência de usuários e criava um ciclo entre `/`, `/setup` e `/login`. As rotas passam a obter a conexão atual do runtime por provider atualizado na troca, com o ciclo de vida protegido pelo coordinator; `HasAnyUser` agora diferencia banco vazio de erro de consulta, e falhas na verificação de usuários da rota inicial respondem HTTP 503 sem redirecionar para `/setup`. O primeiro setup legítimo permanece inalterado. Reiniciar o serviço de forma controlada é uma recuperação operacional temporária para instalações afetadas, não a solução definitiva.
- **Restore — regressão coberta:** dashboard autenticado, ownership de transações, isolamento por `workspace_id`, falha de banco e concorrência entre requisições e substituição do runtime passam a ter testes de regressão dedicados, incluindo execução com race detector.
- **Exclusão em lote:** o diálogo de confirmação de exclusão em lote foi endurecido contra acionamento acidental e o contraste da ajuda foi corrigido.
- **Backup/restore:** interrupções e imports administrativos passam a preservar o estado e a exigir manifesto ou modo legado explícito.
- **Migração destrutiva:** o preflight bloqueia vínculos financeiros protegidos antes de qualquer DROP; o rollback exige restore do snapshot pré-migration.
- **Atualização concorrente:** `flock` e estado de transição impedem execuções simultâneas nos caminhos beta.8.
- **Faturas e recorrências versionadas:** excluir uma ocorrência recorrente de uma fatura passa a registrar bloqueio terminal, e a ocorrência não retorna como "Previsto". Materialização e projeção usam a identidade da série (`workspace_id`, `series_id`, `recurrence_sequence`) e respeitam `effective_start_sequence`, `effective_end_sequence`, total da regra e da série, término e início da próxima versão. Exceções preservadas não são duplicadas, inclusive quando a data foi deslocada, e os totais virtuais consideram apenas ocorrências elegíveis. O escopo de exclusão simples continua não encerrando a série.
- **Erros financeiros em faturas:** falha interna de projeção ou materialização em fatura existente deixa de ser convertida em "fatura não encontrada". A resposta diferencia 404 (fatura inexistente ou de outro workspace), 503 (indisponibilidade financeira, com HTML controlado e HTMX sem troca de conteúdo) e 500 (erro interno não classificado), sem expor SQL. Em Lançamentos, falha na projeção de fatura virtual não retorna mais lista parcial com sucesso.
- **Fluxo de caixa 6M/12M:** a alternância entre 6 e 12 meses foi validada. Totais iguais quando os seis meses adicionais não têm movimentação são o resultado esperado, e o cálculo não foi alterado.
- **Regressão de faturas e recorrências:** cobertura Go para materialização versionada, limites, exceções preservadas, skips, blocos congelados, isolamento por workspace, rollback e erros HTTP, além dos testes JavaScript de swipe.

### Segurança
- **Sessão e credenciais:** o logout explícito usa `POST` com CSRF, revoga a sessão atual e limpa cookies/cache local. Trocar a senha revoga todas as sessões e pré-autenticações, inclusive a atual, e exige novo login. O reset administrativo da própria conta exibe a senha temporária uma única vez e encerra a sessão do administrador.
- **Limite de corpo em mutações de Investimentos:** requisições `POST`/`PUT`/`PATCH` em `/investimentos` e subrotas passam a ter o corpo limitado a 64 KiB e lido integralmente antes da autenticação/CSRF, respondendo 413 quando excedido; elimina a leitura sem limite antes da validação de CSRF.
- **Workflow de release endurecido:** permissões mínimas por job, com `contents: write` isolado em um publicador dedicado; `persist-credentials: false` em todos os checkouts; manifesto de integridade SHA-256 dos artifacts re-verificado pelo publicador antes do anexo à release; action de release pinada por SHA de commit.
- Bundle autenticado por commit e manifesto; falha fechada sem identidade verificada; sem fallback para wrapper por URL.
- Secrets existentes são preservados; o update não recria `CONTABASE_SETUP_TOKEN`.

### Limitações conhecidas
- A migration 83 é irreversível por down migration; o retorno exige restaurar o snapshot pré-migration, descartando gravações posteriores.
- O smoke autenticado das páginas principais e o smoke real de instalação/atualização permanecem pendentes. A distribuição exige validação dos artefatos e do canal; este histórico não comprova publicação.
- Testes manuais com leitor de tela e Safari/WebKit ainda não foram executados no Dashboard V2 e no shell global.
- A pendência herdada da Beta 7 sobre recorrências legadas (a movimentação podendo ignorar ocorrências em faturas já pagas) permanece em aberto nesta versão.
- Backups antigos sem `.manifest.json` exigem o modo legado explícito no painel.
- Investimentos continua sujeito à flag da instância: instalações novas nascem com `CONTABASE_FEATURE_INVESTMENTS=false` e atualizações preservam o valor existente. A Beta 8 não promove o módulo automaticamente no canal público.
- O updater da Beta 8 exige `flock` (util-linux) e falha fechado sem ele. Beta 7 e Beta 8 não são destinos de rollback automático; a recuperação automática histórica continua restrita à Beta 6.
- **Pendência independente:** o cálculo legado de saldo acumulado projetado (`calcProjectedRecurringNetCashFlowBetween`) ainda não considera exclusões de ocorrências recorrentes. Não foi encontrado consumidor visível atual desse valor; a correção fica para uma fase própria.
- **Pendência independente:** transações antigas persistidas com `recurrence_sequence` incompatível com a versão atual exigem diagnóstico read-only e reparo auditado separado. Não há reparo automático de dados nesta versão.

## [v1.0.0-beta.7] — publicada — investimentos, cancelamentos e schema 82

### Adicionado
- **Cancelamento integral de investimentos:** lotes com transferências vinculadas podem ser cancelados quando o contrato da schema 79 permite, com compensação exata, recibo imutável e replay idempotente.
- **Estorno individual de compras:** compras adicionais (não iniciais) podem ser estornadas isoladamente (schema 80). Compra com transferência automática recebe compensação entre as mesmas contas; compra record-only não movimenta saldo. A compra permanece no histórico como Estornada e sai do principal ativo.
- **Cancelamento de registro inicial record-only:** lote inicial sem transferência automática pode ser cancelado sem efeito financeiro (schema 81), com recibo imutável.
- **Aplicações record-only:** compras podem ser registradas sem transferência automática quando o dinheiro já está na conta de investimento.
- **Operabilidade após estorno:** contas e lote deixam de ser congelados após um estorno individual; movimentos, renomeação e transições de ciclo de vida permitidas pelas regras existentes continuam funcionando (schema 82).

### Alterado
- **Disponibilidade de Investimentos:** instalações novas pelos instaladores Docker, source e release binário nascem com `CONTABASE_FEATURE_INVESTMENTS=false`. Atualizações preservam a configuração existente; ausência da variável mantém o comportamento legado habilitado.
- **Telas de Investimentos:** detalhe, ações de compra e cancelamento foram reorganizados para os novos fluxos.
- **Listagens:** Lançamentos, Contas a pagar/receber e Lançamentos dentro das faturas adotam cards individuais com agrupamento por data preservado. Transferências exibem logo e marcador das instituições de origem e destino, com fallback textual.
- **Orientação de swipe:** a dica volta como rodapé discreto da listagem, visível apenas no mobile e somente quando há linhas com gesto real.

### Corrigido
- **Entrada monetária de Investimentos:** em cadastro, reaplicação e posição, os dois últimos dígitos digitados representam centavos (`1644041` → `R$ 16.440,41`). Valores brasileiros completos colados mantêm seu significado. Aritmética exata, validação de limites e posição zero são preservadas; o backend e formulários sem JavaScript continuam recebendo valores em reais.
- **P1 pós-estorno:** a migration 82 remove o bloqueio genérico de UPDATE em contas e investimentos, mantendo protegidos identidade, workspace e vínculos financeiros. A revalidação histórica de recibos deixa de exigir saldos, versões, status ou arquivamento atuais; a validação no INSERT continua exigindo o estado financeiro completo.
- **Faturas e lançamentos:** gestos de arraste em Faturas, movimentação de parcelas e escopo por workspace foram finalizados.
- **Metas e interface:** indicadores e apresentação dos cartões foram ajustados.

### Atualização
- Caminho: `v1.0.0-beta.6` → `v1.0.0-beta.7`. Faça backup antes da atualização.
- Schema 77 → 82: migrations 79, 80, 81 e 82; a 78 experimental não integra o startup. Não há rebuild das tabelas financeiras; a 82 substitui dois triggers de UPDATE.
- Instalações existentes preservam `CONTABASE_FEATURE_INVESTMENTS`; instalações novas começam com o módulo desativado.
- A política de recuperação automática continua restrita à Beta 6. Não há downgrade automático para a Beta 7 nem restore automático de banco; recuperação exige procedimento manual e autorização.

### Limitações conhecidas
- **P2 — recorrências legadas:** a movimentação pode ignorar ocorrências em faturas PAID. Não corrigido nesta versão.
- Adoção histórica e resgates financeiros das novas aplicações permanecem indisponíveis.
- A recuperação automática de atualização para a linha Beta 7 exige revisão específica em versão futura.
- A homologação do upgrade operacional Beta 6 → Beta 7 depende do smoke real de instalação e atualização.

## [v1.0.0-beta.6] — publicada — investimentos, interface e estabilidade

### Adicionado
- **Investimentos:** cadastro e novas aplicações com seleção da conta de origem, transferência financeira atômica e histórico vinculado ao lançamento. Repetir a mesma requisição não duplica a compra nem o débito.

### Alterado
- **Disponibilidade de Investimentos:** a ausência de `CONTABASE_FEATURE_INVESTMENTS` habilita o módulo em instalações novas e atualizadas. Configurações explícitas continuam respeitadas; vazio ou valor desconhecido permanecem desabilitados. Operações financeiras controladas continuam opt-in.
- **Configuração Docker de Investimentos:** `.env.docker` passa a fornecer a flag sem ser sobrescrito pelo repasse implícito do shell. Desativações feitas somente no shell devem ser registradas no arquivo antes da atualização; overrides explícitos continuam prevalecendo.
- **Interface Premium:** Relatórios, Contatos, Configurações e Administração receberam componentes, formulários, navegação e estados responsivos alinhados ao design system existente.
- **Privacidade visual:** Contas, Investimentos, detalhe de investimento e Notificações reutilizam o controle global de ocultação de valores.

### Corrigido
- **Configurações e Administração:** alinhamento de conteúdo, espaçamento mobile, ações compactas de contas/cartões e detalhes recolhíveis da posição aplicada.
- **Acessibilidade e leitura:** máscaras financeiras nas superfícies revisadas, nome acessível da ação de Metas no mobile, contraste do badge Vencido no tema claro, áreas de toque e títulos de Notificações em até duas linhas.
- **Relatórios:** abas do fluxo e barra compacta do extrato alinhadas aos componentes da página.
- **Pagamentos agendados:** o executor reserva o escritor SQLite antes de recarregar o pagamento, evitando a disputa de upgrade de transação com outros jobs no startup. Débito, histórico e notificação continuam atômicos.
- **Metas e Reservas:** o menu de ações dos cartões permanece legível e acima dos cartões vizinhos em desktop e mobile, nos temas claro e escuro.
- **Faturas:** ao entrar sem competência escolhida, a página exibe o mês corrente se houver fatura aberta; caso contrário, seleciona o primeiro mês futuro com fatura aberta. Uma competência escolhida pelo usuário continua prevalecendo.
- **Contagem de fechamento:** cartões de Faturas e do Dashboard passam a contar os dias restantes por datas civis, em vez de truncar a diferença de segundos. O rótulo do cartão e o resumo do ciclo concordam na virada do dia, do mês e do ano, inclusive em fusos com horário de verão.

### Atualização
- Caminho de atualização previsto: `v1.0.0-beta.5` → `v1.0.0-beta.6`. Faça backup antes da atualização.
- Preserve `SECURITY_MASTER_KEY` durante a atualização. Ela não é regenerada e deve corresponder ao segredo SMTP já gravado.
- O retorno automático de código ou imagem anterior só é permitido para uma cópia verificada da própria Beta 6; não há downgrade automático para a Beta 5. Falha após tentativa de startup bloqueia o retorno e exige reparo compatível com o schema persistido, sem restore automático de banco.
- Esta candidata é uma prerelease da linha 1.0, ainda sujeita aos gates públicos separados. O upgrade operacional Beta 5 → Beta 6 pelo instalador público ainda não foi comprovado integralmente.

### Segurança
- **Credenciais legadas:** a identidade de seed histórica não é mais reativada no startup. Hash vazio, inválido ou correspondente à senha pública conhecida é inutilizado; a conta passa a exigir recuperação administrativa explícita. Vínculos, permissões, dados de workspace e fatores 2FA são preservados, e nenhuma senha temporária é emitida automaticamente.
- **Chave mestra explícita:** `SECURITY_MASTER_KEY` deixa de usar fallback público em desenvolvimento. Senhas SMTP cifradas com a chave antiga não são lidas automaticamente; o ciphertext é preservado e a substituição da senha é uma ação administrativa explícita.
- **Recuperação de atualização:** os fluxos de install/update só reativam automaticamente um código ou imagem anterior com prova administrativa local, conteúdo exato e ausência de tentativa de startup da candidata. A prova não é assinatura de fornecedor e não cobre banco, configuração ou chaves.
- **Administração:** autorização de auditoria reforçada; configuração SMTP não devolve credenciais nem apaga a senha ao salvar um campo vazio.
- **Relatórios:** permissões de leitura e proteções nas exportações reforçadas.

### Limitações conhecidas
- O upgrade operacional `v1.0.0-beta.5` → `v1.0.0-beta.6` pelo instalador público ainda não foi comprovado integralmente; a validação Docker DEV não substitui o ensaio de atualização em instalação real.
- A política de recuperação automática reconhece somente `v1.0.0-beta.6`. Versões futuras exigem revisão específica antes de receber a mesma prova.
- O fluxo financeiro de novas aplicações funciona sobre o schema 77. Adoção histórica e resgates financeiros das novas aplicações permanecem indisponíveis.
- Registros patrimoniais legados não ganham débito retroativo. Posições manuais continuam distintas do capital aplicado; transferências seguem a política de saldo existente, inclusive saldo negativo permitido.

## [v1.0.0-beta.5] — 2026-09-24 — Home renovada e identidade visual

### Adicionado
- **Ícones:** catálogo e seletor de ícones para categorias, limites e reservas, com migration 66 aditiva para as chaves dos ícones e normalização das categorias antigas sem escolha explícita.
- **Identidade visual:** novos assets de marca para o shell, telas de acesso e PWA.

### Alterado
- **Home/Dashboard:** apresentação renovada dos resumos financeiros, limites e metas, com cartões compactos, ícones e barras de progresso.
- **Metas e Limites:** cartões, resumos e formulários reorganizados para leitura e escolha de ícones.
- **Lançamentos:** resumo por situação e resultado líquido apresentados de forma mais clara, incluindo ajustes de layout responsivo.

### Corrigido
- **Conta:** editar metadados mantém o saldo apenas para leitura no formulário.

### Limitações conhecidas
- A Beta.5 foi publicada como prerelease, com o canal Beta e a imagem GHCR `:beta` promovidos para `v1.0.0-beta.5`.

## [v1.0.0-beta.4] — 2026-09-13 — remediação pré-produção e correções financeiras

### Segurança
- **Anexos de lançamentos:** o tipo salvo passa a ser definido exclusivamente pela assinatura reconhecida do conteúdo. O nome enviado pelo usuário não determina mais a extensão persistida.
- **Downloads de anexos:** todos os anexos, inclusive arquivos legados, são entregues como `application/octet-stream` com `Content-Disposition: attachment` e `X-Content-Type-Options: nosniff`. Isso impede que um navegador execute HTML armazenado no mesmo origin.
- **MFA e sessões:** configurar, substituir, desativar MFA ou regenerar códigos de recuperação exige senha atual e, quando o MFA já existe, seu código TOTP atual. O segredo de configuração fica em desafio cifrado, expirável e de uso único no servidor.
- **Revogação de acesso:** sessões e pré-autenticações só são aceitas para usuários ativos. Alterar senha, mudar MFA ou suspender/remover um usuário revoga os artefatos de autenticação aplicáveis na mesma transação.
- **TOTP:** o mesmo intervalo de código só pode concluir uma pré-autenticação por usuário, impedindo replay concorrente do mesmo código de seis dígitos.
- **Limites de requisição:** o servidor usa deadlines finitos para cabeçalho, leitura, escrita e conexões ociosas. Criações e edições de lançamentos rejeitam o corpo multipart inteiro acima de 11 MiB antes do parsing; o arquivo individual continua limitado a 10 MiB.
- **Proxy e origem de rede:** somente `X-Forwarded-For` vindo do proxy direto incluído em `TRUSTED_PROXIES` é considerado. A cadeia é percorrida do servidor em direção ao cliente e ignora hops confiáveis; headers alternativos não são usados como fallback.
- **Troca de senha:** as duas rotas de alteração de senha são limitadas antes de bcrypt por usuário (cinco tentativas em quinze minutos) e por usuário/IP (oito em quinze minutos).
- **Toolchain e dependências:** o módulo e o builder Docker usam Go 1.26.6. `x/text`, `x/crypto`, `x/image` e transitivas foram atualizados para versões que removem os avisos com correção disponível. O gate de release executa `govulncheck` fixado e confirma a versão Go gravada nos binários Linux.
- **Auditoria de segurança:** a identidade autenticada é propagada internamente para o middleware de auditoria, preservando usuário e workspace em eventos de sucesso, bloqueio e troca de workspace. A autoria não depende de cabeçalhos recebidos do cliente.
- **Login:** identidades existentes, inexistentes e bloqueadas percorrem a verificação bcrypt e a consulta de lockout antes da resposta genérica, reduzindo a enumeração de contas por diferença de tempo sem criar estado persistente para e-mails arbitrários.
- **RBAC e workspaces:** a rota real de troca de workspace resolve no servidor o vínculo e o papel do usuário, recusa tenants sem membership e invalida o acesso quando o vínculo ativo deixa de existir. Cookies de papel enviados pelo cliente não concedem permissões.
- **Administração de workspaces:** criação, edição e exclusão também exigem `ADMIN` dentro dos próprios handlers, preservando a barreira mesmo se forem reutilizados fora das rotas globais atuais.
- **Fotos de perfil:** o download passa a exigir sessão válida e vínculo da pessoa retratada com o workspace ativo. URLs de outro tenant ou sem registro visível retornam `404`, mantendo os arquivos com cache desabilitado.
- **Dados demo em debug:** `/admin/seed-demo-b2b` aceita somente `POST`, passa pela validação CSRF e mantém a exigência de permissão, o limite por usuário/workspace e o bloqueio quando `APP_DEBUG=false`.
- **Prazo absoluto de sessão:** sessões comuns podem ser renovadas por no máximo sete dias desde a criação; sessões com “manter conectado”, por no máximo noventa dias. A renovação e o cookie são limitados ao tempo restante, e uma sessão além do teto exige novo login.
- **Reautenticação administrativa:** exportar ou importar backup e alterar usuários, workspaces ou configuração da auditoria exige autenticação confirmada nos últimos dez minutos. A confirmação usa a senha atual e também o TOTP quando habilitado, possui limite de tentativas, retorno restrito a páginas administrativas conhecidas e registro de auditoria sem credenciais.
- **CSP efetiva para scripts:** a política aplicada deixa de ser parcial e passa a restringir scripts a arquivos do próprio origin, bloquear JavaScript inline, `eval`, atributos executáveis e URLs `javascript:`. Frames e objetos também são recusados; templates e HTML literal emitido pelo backend têm cobertura de regressão. O seletor de workspace foi migrado do último `onclick` gerado no servidor para a delegação externa existente.
- **Rate limit com memória limitada:** o limitador por processo mantém no máximo 10.000 buckets, armazena apenas o SHA-256 das identidades e recupera entradas expiradas ao atingir o teto. Se todos os buckets estiverem ativos, uma identidade ainda não acompanhada recebe `429` com `Retry-After`; buckets ativos não são expulsos por rotação de chaves. O checklist passa a exigir limite compartilhado no proxy/edge quando houver múltiplas réplicas.
- **Smoke equivalente à exposição pública:** a imagem Docker do snapshot local foi exercitada atrás de proxy TLS confiável, com configuração de produção, banco descartável e navegação real. A matriz fechou 45 verificações de fronteira HTTP, sessão, RBAC, isolamento de workspace, perfil, CSRF, anexos/XSS, limite de corpo, rate limit, reautenticação e auditoria sem falhas. O smoke também corrigiu a remoção dos headers internos `X-SecOps-*` antes da resposta e deixou de registrar redirecionamento para reautenticação como exportação de backup concluída.
- **CSP para estilos por tipo de origem:** elementos `<style>` inline passam a ser bloqueados em modo efetivo por `style-src-elem 'self'`. Os três blocos existentes foram migrados para arquivos CSS do próprio origin, e o HTMX deixou de injetar seu stylesheet padrão no DOM. A compatibilidade temporária com valores visuais dinâmicos ficou isolada em `style-src-attr 'unsafe-inline'`, sem ampliar `style-src`.
- **CSP para atributos de estilo estáticos:** 69 atributos estáticos de templates foram substituídos por classes semânticas nos stylesheets do próprio origin. Avisos, ícones, painéis de estado e legendas preservam as cores em ambos os temas; o seletor de categorias também deixou de escrever a rotação do ícone em `style`. Uma cobertura de regressão recusa novos atributos estáticos, exceto os três fallbacks `display:none` que o JavaScript precisa revelar quando a imagem do avatar falha.
- **CSP para estados visuais:** os fallbacks de avatar, busca de categorias, filtros de macro, barra de ações em lote e modais globais passaram a usar `hidden` e classes de layout, sem escrever `style.display`. Estados finitos de atraso, categoria, contato e ícone de fatura também saíram dos templates. Não restam atributos `style` estáticos nos templates.
- **CSP para paleta de relatórios:** os 12 atributos de cor de legendas dinâmicas dos gráficos foram substituídos por atributos `data-report-stroke` inertes e uma paleta fechada no stylesheet local. O backend não emite mais CSS confiável para essa superfície; valores fora da paleta não recebem cor.
- **CSP completa para atributos de estilo:** temas passaram para estados `data-*`, barras para `<progress>` nativo e as 48 cores configuráveis para uma folha autenticada, validada e isolada pelo workspace ativo. As 29 mutações JavaScript restantes de swipe, notificações e tooltip usam a Web Animations API sem criar `style`; a política agora aplica `style-src-attr 'none'`, e uma regressão varre todos os templates e scripts de produção. O `pwa-banner.js`, sem inclusão ou marcação correspondente, foi removido como código morto.

### Corrigido
- **Saldo — metadados e conciliação:** editar nome, tipo, cor ou ícone de uma conta não escreve mais o saldo; o formulário de metadados passa a exibir o saldo como texto. A conciliação torna-se uma operação própria, autenticada, com saldo anterior, posterior, diferença, autor e data em histórico imutável. Ela usa transação única e controle de versão otimista: se o saldo mudou entre abrir e confirmar a tela, o ajuste é recusado, e reenviar a mesma solicitação não duplica o registro. A conciliação não gera lançamento, receita, despesa, pagamento ou vínculo de fatura.
- **Saldo — fechamento histórico:** a reconstrução do saldo por período passa a considerar as conciliações e reverte ajustes posteriores ao corte, incluindo viradas de mês, ano e fevereiro bissexto. Contas e workspaces distintos não se influenciam, e o resultado é validado antes de ser usado por tela, CSV ou PDF.
- **Saldo inicial:** a criação de conta valida o valor em centavos e recusa texto inválido, frações menores que um centavo, agrupamentos inválidos e valores fora do intervalo representável, sem criar a conta.
- **Valores monetários e agregados:** o parsing monetário, o histórico de limites das metas e os agregados de saldo passam a proteger a aritmética contra estouro, com falha explícita em vez de resultado incorreto.
- **Pagamentos agendados:** a execução valida versão e elegibilidade antes de escrever e faz rollback quando a atualização falha.
- **Backup SQLite:** a cópia online deixa de ler páginas soltas do arquivo durante escrita concorrente. O snapshot passa a usar a API de backup do próprio SQLite, com origem somente leitura, destino sincronizado e publicação atômica e fail-closed. O pacote registra proveniência do conteúdo, e um arquivo duvidoso não é publicado como válido.
- **Migrations históricas:** a aplicação de migrations antigas preserva os dados existentes ao atualizar bancos criados em versões iniciais.
- **Recorrências — exclusão em lote:** ocorrências de recorrência deixam de ser removidas por ações em lote. A seleção em massa bloqueia esses lançamentos em vez de apagá-los, preservando série e histórico; as ações próprias da série continuam disponíveis com as proteções existentes de fatura, pagamento e exceção manual.
- **Faturas — rateio com reembolsos:** o rateio passa a considerar reembolsos ativos: o integral remove o item, o parcial reduz o peso e o geral é distribuído sobre os pesos líquidos sem descontar o crédito duas vezes. A multiplicação intermediária usa aritmética inteira de precisão estendida e somas de peso não representáveis são rejeitadas.
- **Relatórios — agregados:** somatórios de relatórios e a alocação de pagamentos de fatura falham de forma explícita quando o total excede o intervalo representável, e a exportação responde erro sem iniciar o download em vez de entregar CSV ou PDF inconsistentes.
- **Lançamentos — sugestões de descrição:** a busca volta a encontrar descrições antigas que ficavam fora do conjunto examinado, ignorando acentos e caixa, sem elevar o limite de três sugestões.
- **Lançamentos — contenção do SQLite:** o toggle de pagamento e outras escritas adotam tratamento de contenção com espera e falha controlada, sem travar a interface.
- **Lançamentos — mobile:** valor, data e metadados deixam de se sobrepor no layout móvel.

### Limitações conhecidas neste marco
- O limitador da aplicação permanece local ao processo; múltiplas réplicas dependem de limite compartilhado no proxy/edge para proteção global. A homologação do domínio, certificado, firewall e proxy reais permanece como gate próprio. `govulncheck` ainda informa o pacote `openpgp` não utilizado de `x/crypto`, sem correção upstream; não há símbolo alcançável.
- Não houve reparação automática de saldos históricos anteriores à conciliação; eventual reparação de dados reais exige fase e autorização próprias.
- Agregados financeiros fora dos pontos corrigidos ainda não passaram por revisão completa de aritmética.
- O smoke manual desktop/mobile das telas financeiras alteradas permanece pendente no ambiente real.
- Nenhuma tag, Release, imagem, artifact ou canal foi criado ou alterado.

## [v1.0.0-beta.3] — 2026-09-02

### Adicionado
- **Faturas — central por cartão:** a rota `/faturas` passa a reunir todos os cartões do workspace, com seleção por card, competência global e detalhe da fatura na própria página. As rotas individuais continuam disponíveis para links diretos e ações existentes.
- **Instituições financeiras — catálogo visual:** contas e cartões podem escolher uma instituição em um seletor pesquisável e responsivo. O catálogo embarcado fornece logos aprovados com fundo final, preserva a opção "Outra" para instituições não catalogadas e é compartilhado por todos os workspaces, sem aceitar uploads arbitrários.
- **Instituições financeiras — identidade consistente:** Dashboard, configurações de contas e cartões, faturas, lançamentos e seletores do formulário passam a consumir a mesma identidade de instituição, com fallback textual seguro quando não há logo.

### Alterado
- **Faturas — competência contínua:** o seletor da central usa uma janela contínua de 12 meses, inclusive na virada de ano. No desktop os meses ocupam toda a barra; no mobile o mês selecionado abre centralizado.
- **Faturas — seleção estável por cartão:** os links do Dashboard e as rotas legadas de fatura passam a abrir a Central no cartão e na competência efetivamente correspondentes. Ao trocar de mês, a Central preserva o cartão selecionado; a ordem dos cartões segue a mesma prioridade de pagamento do Dashboard.
- **Lançamentos — competência contínua:** o primeiro piloto de padronização aplica a faixa de 12 meses também em `/lancamentos`. A competência selecionada ocupa a sexta posição, a sequência cruza anos e preserva conta, busca, tipos, situações, categorias e ordenação nas URLs e atualizações HTMX.
- **Contas, Relatórios e detalhe de Fatura — competência contínua:** as demais superfícies passaram a usar a mesma faixa de 12 meses e o mesmo comportamento de centralização no mobile, preservando respectivamente `periodo`/busca, aba/visão/modo e cartão/ordenação. O detalhe individual de Fatura deixou de manter um centralizador JavaScript próprio.
- **Interface autenticada — shell canônico:** Dashboard, Lançamentos, Metas, Contas, Relatórios, Contatos, Faturas, Notificações, Ajuda e Configurações usam o mesmo shell na rota definitiva. A navegação lateral reúne páginas, ações rápidas e configurações/administração em blocos compactos, com workspace, tema e notificações no rodapé.
- **Dashboard — cartões e faturas:** os cards de crédito adotam estrutura uniforme nos temas claro e escuro, identidade discreta da instituição, estado da fatura em duas linhas, valores alinhados e barras de limite com contraste consistente.
- **Workspaces:** o shell identifica contexto pessoal com ícone de casa e Business com ícone de prédio; páginas e menus administrativos permanecem condicionados às permissões do workspace ativo.
- **Logos de instituições:** o arredondamento e o recorte das imagens passam a ser um contrato global do design system, inclusive em linhas de configuração e no formulário de lançamento.
- **Lançamentos — transferências:** registros de transferência exibem a rota completa `Conta de origem → Conta de destino` abaixo da descrição, sem categoria. O filtro por conta considera transferências que saem ou entram na conta selecionada, inclusive combinado com o tipo `Transferências`.
- **Faturas — ações:** quitar, pagamento parcial e reembolso geral usam blocos verticais no desktop, com ícone acima e rótulo em duas linhas; no mobile permanecem empilhados, mas cada ação usa ícone e texto na mesma linha.

### Corrigido
- **Configurações — seletor de instituição:** imagens de logo sem `src` não ficam mais visíveis no estado vazio ou ao escolher "Outra / Personalizada"; o ícone de instituição passa a ser exibido sem arte quebrada.
- **Notificações — coluna central:** o conteúdo da Central de Notificações passa a respeitar a mesma coluna centralizada das demais páginas, preservando margens e largura em desktop e mobile.
- **Faturas — composição e reembolsos:** faturas fechadas continuam editáveis até o pagamento; reembolsos de itens e gerais reduzem a despesa sem criar receita, com valores monetários validados e formatados em `R$`.
- **Lançamentos — rota da transferência:** a consulta carrega o nome da conta destino com isolamento por workspace, evitando registros sem contexto ao filtrar a conta de destino.
- **Datas civis e timezone:** consumidores de período atual e datas financeiras usam a timezone configurada pela aplicação, preservando o dia civil em `America/Sao_Paulo` mesmo quando o runtime usa outra timezone.
- **Cartões — fechamento no próprio dia:** um lançamento realizado no dia de fechamento é direcionado à fatura seguinte, inclusive desde `00:00` na timezone configurada, mantendo prévia, materialização e persistência no mesmo contrato.
- **Recorrências — ocorrência atual paga e cauda futura:** a edição "Este e futuros" pode alterar a ocorrência selecionada e os próximos registros mutáveis, inclusive ao trocar a conta da ocorrência atual já paga, preservando pagamento, histórico e proteções de fatura.
- **Navegação responsiva:** o menu lateral pode rolar sem expor uma barra visual desproporcional, preserva acesso a Configurações/Administração em alturas menores e elimina espaçamentos redundantes em desktop e mobile.
- **Mobile — painel e cabeçalho:** o trilho vertical de cartões do Dashboard usa uma composição mais compacta, enquanto o menu, monograma e nome do produto ganham alvo de toque e leitura mais claros. O menu hambúrguer permanece visualmente reduzido ao ícone, sem caixa, fundo ou contorno.

### Removido
- **Resíduos da validação visual:** removidos a rota temporária `/dashboard-v2`, o layout autenticado anterior, seu stylesheet sem consumidores e o componente de perfil duplicado da sidebar. O aviso de token de setup e o rodapé de versão/timezone foram mantidos no shell canônico.

### Release pipeline
- Esta candidata sucede a versão materializada `v1.0.0-beta.2`. Publicação, tag, artifacts, GHCR e avanço do canal continuam separados e dependem dos gates e da autorização explícita previstos no runbook.

### Limitações conhecidas neste marco
- **Padronização de competência:** a implementação está completa nas quatro superfícies e aguarda smoke visual desktop/mobile com filtros e contextos reais.
- **Quitação após editar item:** permanece pendente a confirmação do fluxo completo no ambiente DEV. O resumo da fatura é renderizado novamente por HTMX, mas o botão de quitar ainda precisa ser validado após salvar uma edição sem recarregar a página.
- **Smoke visual:** os testes automatizados cobrem renderização, consulta e filtros; ainda falta validar visualmente em desktop e mobile a rota `origem → destino` e o estado do botão de quitação após uma edição.
- **Distribuição:** esta é uma preparação local. Release Preflight, tag, artifacts, GHCR, smokes de instalação/atualização e avanço do canal não foram executados.

## [v1.0.0-beta.2] — 2026-08-25

### Corrigido
- **Recorrências — edição a partir de ocorrência paga:** ao escolher "Neste e nos lançamentos futuros" em uma ocorrência atual paga ou já marcada como exceção manual, a edição passa a atualizar a ocorrência selecionada e a cauda futura mutável na mesma transação. Status, data e histórico do pagamento atual são preservados; uma troca de conta estorna e reaplica o saldo atomicamente. Ocorrências futuras pagas, pagamentos de fatura e vínculos de faturas protegidas continuam bloqueados.
- **Cartões — dia de fechamento:** compras feitas no próprio dia de fechamento passam a entrar automaticamente na fatura seguinte. A prévia do formulário e os limites usados por projeções e materializações recorrentes seguem a mesma fronteira civil inclusiva, sem alterar as proteções de estado, pagamento ou seleção manual.
- **Recorrências — exclusão futura:** "Este e os próximos" volta a encerrar uma série mesmo quando registros legados possuem uma cadeia versionada incompleta ou inconsistente. Ocorrências comuns marcadas como pagas sem vínculo de fatura também são removidas na ação explícita, com reversão do efeito no saldo na mesma transação. Pagamentos de fatura, faturas fechadas ou pagas e exceções manuais continuam protegidos.
- **Lançamentos — edição no mobile:** valor, data, descrição e metadados passam a integrar o mesmo alvo de toque que abre o editor. O botão tem área mínima de 44px e mantém o ícone de status como ação independente.
- **Faturas em lançamentos:** o card da fatura separa ícone, título e resumo financeiro em colunas responsivas. Nomes longos passam a truncar antes de alcançar os valores; em pagamentos parciais, Total e Pago se empilham em telas estreitas.

### Release pipeline
- Esta candidata sucede a versão materializada `v1.0.0-beta.1`; a numeração avança para preservar a imutabilidade de tags, artifacts e canais já distribuídos.

## [v1.0.0-beta.1] — 2026-08-25

### Adicionado
- **Lançamentos — confirmação futura:** ao criar ou editar uma receita ou despesa fora de cartão com data futura e status pago, o formulário avisa que a confirmação será agendada para a competência escolhida. O registro é persistido como pendente com agendamento, sem efeito antecipado no saldo; lançamentos futuros mantidos como pendentes continuam inalterados.
- **Backups — snapshots diários protegidos:** o painel do administrador global passa a informar o local lógico `DATA_DIR/backups/` e a listar nome, data/hora e tamanho de até sete backups diários. A rotina verifica a cobertura a cada hora, cria no máximo um snapshot por dia civil e publica o arquivo como somente leitura sem substituir um snapshot já existente.

### Alterado
- **Identidade visual:** o monograma `CB` aprovado passa a representar o ContaBase no cabeçalho, autenticação, configuração inicial, indicador global de carregamento, favicons e assets do PWA. A identidade visual principal deixa de remeter a cifrão ou dinheiro.
- **Recorrências — status por ocorrência:** em "Este e futuros" e "Toda a recorrência", valor, descrição, conta, categoria, competência e demais propriedades da regra continuam sendo aplicados conforme o escopo, mas o status de pagamento informado fica restrito ao lançamento selecionado. As demais ocorrências preservam o próprio status e novas projeções usam o status padrão da regra.
- **Backups — hierarquia das ações:** o botão "Importar e Sobrescrever Banco" usa novamente a cor violeta das ações primárias. O vermelho fica reservado ao bloco textual que alerta sobre a substituição do banco e a preservação separada de uploads e segredos.

### Corrigido
- **Docker — recursos visuais:** a imagem final volta a incluir a árvore completa de `assets/`, evitando respostas 404 para monograma, favicons, manifesto e ícones do PWA após rebuilds e atualizações de instalações existentes.
- **PWA — ícone instalado:** os ícones instaláveis usam fundo grafite integral; a variante `maskable` mantém o monograma dentro da zona central segura e o manifest recebe versão por conteúdo para impedir a reutilização dos assets antigos em cache.
- **Lançamentos — resumo financeiro:** os totais Pago, Pendente, Vencido e Agendado passam a considerar apenas despesas e obrigações de fatura visíveis, sem misturar receitas ou transferências.
- **Recorrências — edição futura:** ocorrências pendentes com histórico de status podem receber alterações futuras sem propagar o status de pagamento nem alterar evidências protegidas.
- **Recorrências — exclusão futura:** a exclusão aceita vínculos legados que ainda apontam para um ancestral encerrado, desde que a cadeia completa da mesma série e workspace seja linear e possua uma única folha ativa válida.
- **Materialização recorrente — compatibilidade legada:** exceções antigas sem `date_civil` deixam de interromper a projeção quando a data inteira é válida. A primeira ocorrência também pode preservar conta, tipo, competência ou vencimento locais diferentes da regra, enquanto as sequências seguintes continuam estritas e seguem a regra ativa.
- **Testes de faturas — calendário:** fixtures de faturas abertas, roteamento para a próxima competência, recorrências e relatórios deixam de depender de agosto/setembro de 2026 ainda estarem no futuro. Estados financeiros explícitos continuam sendo exercitados sem alterar as regras de produção.

### Segurança/Confiabilidade
- A compatibilidade da primeira ocorrência não altera dados automaticamente: identidade da regra, workspace da conta, integridade dos pares de datas civis e invariantes de fatura continuam obrigatórias.
- Lançamentos pagos, exceções manuais e itens protegidos por fatura permanecem fora de mutações recorrentes incompatíveis.
- A confirmação visual de backups é somente leitura, restrita ao administrador global e limitada a metadados de arquivos regulares `contabase-daily-*.db`; não expõe caminho absoluto, conteúdo nem cria uma nova rota de download. A listagem confirma presença, não integridade ou restaurabilidade.
- Na transição, o backup automático legado mais antigo de cada dia retido é adotado como snapshot diário e duplicatas do mesmo dia são removidas somente depois da publicação protegida. Backups `pre-restore` e `pre-migration` permanecem separados e fora dessa retenção.

### Release pipeline
- A candidata entra no fluxo público somente por gates separados: export revisado, Release Preflight no SHA exato, tag imutável, draft prerelease, validação de artifacts/checksums/GHCR e smokes antes da publicação da Release e da atualização do canal Beta.

## [v0.1.0-beta.9] — HOTFIX — 2026-08-15

### Adicionado
- **Reservas — resumo mensal:** concluída a apresentação do planejamento na tela de Metas, reunindo saldo reservado, valor disponível, aportes programados, margem mensal estimada e cobertura do custo essencial. A origem da referência de cobertura agora fica explícita, inclusive quando vem da média histórica.

### Alterado
- **Atualização self-hosted:** os fluxos Docker, source e release passam a aplicar a mesma política canônica de versão antes de qualquer mutação. Versão já instalada vira no-op; downgrade, versão ambígua e divergência de proveniência falham de forma fechada.
- **Atualização por source e Docker:** o alvo é congelado em uma revisão Git específica e o checkout/estado instalado só é promovido depois que o runtime correspondente passa nas verificações de identidade e saúde. Uma nova tentativa após falha intermediária volta a executar o update completo e converge sem misturar revisões.

### Corrigido
- **Backup canônico:** corrigida incompatibilidade entre variantes BSD/GNU de `stat` que quebrava o backup em GNU/Linux e BusyBox. A captura de metadata agora isola stdout de cada tentativa e valida valores estritamente.
- **Restore canônico:** corrigida a rejeição de pacotes válidos pela mesma classe de incompatibilidade `stat` BSD/GNU. O restore agora aceita metadata gerada por qualquer variante compatível.
- **Validação de backup/restore no BusyBox:** o harness deixa de combinar `grep` com `head` para selecionar o primeiro caminho de staging/rollback, evitando `SIGPIPE` sob `set -o pipefail` no Alpine/BusyBox.
- **Fixture de fatura aberta:** o fechamento usado pelos testes passa a permanecer à frente do relógio real, impedindo que a suíte expire com a passagem do calendário sem enfraquecer a proteção produtiva de faturas congeladas.
- **Updater Docker:** reforçada a identificação do container realmente recriado, incluindo projeto Compose, diretório de trabalho, mounts críticos, versão embarcada, healthcheck e estabilidade de reinício antes da promoção do estado.

### Segurança/Confiabilidade
- Comportamento fail-closed preservado: falha de backup continua abortando update antes de migrations/troca de bundle.
- Não houve corrupção de dados demonstrada no incidente beta.8; o updater abortava antes da mutação.

### Release pipeline
- Release Preflight obrigatório no SHA público antes da criação da tag.
- Gate Go canônico alterado para `TZ=UTC go test ./... -count=1`, sem reutilização de cache de resultado.
- Preflight e release compartilham o mesmo caminho de testes, vet, build, packages, checksums e validação dos archives.
- Matriz obrigatória BSD/macOS, GNU/Linux e Alpine/BusyBox antes de artifacts/GHCR.
- GHCR de release passa a publicar somente tag imutável da versão.
- Alias móvel `:beta` deixa de ser promovido automaticamente; promoção ocorrerá somente após smokes pós-publicação.
- Validador privado de publicação alinhado à política immutable-only.

## [v0.1.0-beta.8]

### Adicionado
- **Datas civis:** novas colunas de data civil e escrita dupla nos fluxos de lançamentos, recorrências, pagamentos e agendamentos, preservando a data de calendário independentemente do fuso horário do servidor.
- **Administração de datas:** auditorias somente leitura para identificar dados legados de data civil e um carregador de plano de reparo com validação estrita. Nenhuma dessas ferramentas aplica reparos automaticamente.
- **Recorrências — exclusão durável de uma ocorrência:** uma exclusão em "Apenas este lançamento" passa a registrar uma ausência persistente por série e sequência.
- **Faturas — movimentação manual entre faturas:** lançamentos individuais de cartão de crédito podem ser movidos manualmente para outra fatura aberta ou fechada financeiramente elegível, com persistência do `invoice_override_id`. Pagamentos modernos e legados são preservados; faturas quitadas ou liquidadas permanecem protegidas; e o lançamento pode retornar ao vínculo automático mantendo competência, data e valor originais.
- **Faturas — reversão de pagamento:** pagamentos de fatura podem ser revertidos por usuário autenticado, com motivo, responsável, data e lançamento de reversão registrados no histórico.
- **Reservas — planejamento mensal:** adicionado o resumo de planejamento de reservas, com projeção determinística de aporte necessário, rendimento composto, estimativa de prazo, saldo projetado e indicadores de suficiência.

### Alterado
- **Interface — rodapé autenticado:** o ContaBase agora mostra a data, a hora e a timezone reconhecidas pela aplicação, facilitando a confirmação visual da configuração temporal em instalações self-hosted. O indicador reutiliza a configuração temporal canônica e não altera o cálculo ou a persistência das datas financeiras.
- **Recorrências versionadas:** alterações em "Este e futuros" passam a validar a cadeia da série antes da escrita e a usar datas civis no corte e na materialização; "Toda a série" executa a atualização de forma atômica.
- **Build de CSS:** o projeto passa a usar o toolchain travado do Tailwind CSS 4.3.3, com Node.js 24 LTS recomendado e Node.js 22 LTS compatível. O scanner do Tailwind fica limitado aos diretórios de interface.
- **Atualização self-hosted:** o fluxo source valida a versão do Node antes de interromper o serviço; os builds Docker e de artifacts foram alinhados ao mesmo toolchain. Os assets de autenticação passam a usar versões para evitar CSS desatualizado.

### Corrigido
- **Pagamento de lançamentos:** repetir a confirmação de pagamento não volta a movimentar saldo, trocar a conta ou duplicar histórico. A troca de conta fica disponível apenas para receitas e despesas pendentes simples e continua bloqueada para transferências, faturas, cartões e recorrências.
- **Faturas e cartões — histórico financeiro:** estados, totais pagos e saldo pendente passam a usar os pagamentos efetivos de forma consistente. Faturas fechadas ou pagas, seus pagamentos e lançamentos vinculados ficam protegidos contra reabertura, alteração ou materialização automática indevida; uma reversão preserva o histórico para relatórios.
- **Recorrências — escopos de exclusão:** "Apenas este lançamento" não é recriado pela projeção; "Este e futuros" encerra somente o intervalo elegível; e "Toda a série" encerra a série completa sem alterar exceções, lançamentos pagos ou itens protegidos por fatura.
- **Healthcheck e monitoramento:** o contrato público de `GET /health` foi reforçado com respostas não armazenáveis em cache e rejeição explícita de métodos não suportados. As respostas de disponibilidade permanecem mínimas, sem exposição de erros internos. A rota e a fronteira HTTPS foram testadas com o registro produtivo real.

### Banco de dados
- **Migration 52 — `civil_date_columns`:** adiciona as colunas de data civil usadas pelos novos fluxos. O preenchimento de dados legados é uma operação controlada e separada, nunca executada automaticamente pela migration ou pelo boot da aplicação.
- **Migration 53 — `recurring_rules_active_leaf_invariant`:** protege a cadeia de versões de recorrência contra regra ativa com descendentes e interrompe o upgrade com diagnóstico se o banco já violar essa regra.
- **Migration 54 — `recurring_occurrence_skips`:** adiciona tombstones persistentes para exclusões unitárias de recorrências.
- **Migration 55 — `box_monthly_recharge_identity`:** registra uma identidade por reserva e mês para tornar os aportes automáticos mensais idempotentes.
- **Migration 56 — `box_contribution_lifecycle`:** registra o ciclo de vida de aportes automáticos de reservas.
- **Migration 57 — `workspace_monthly_planning_references`:** adiciona referências mensais de planejamento por workspace.
- **Migration 58 — `invoice_payment_reversal_identity`:** adiciona a identidade e a proveniência da reversão de pagamentos de fatura, com unicidade por workspace.
- **Migration 59 — `recurring_occurrence_blocks`:** impede que uma mesma ocorrência recorrente fique ao mesmo tempo materializada e marcada como excluída.

### Self-hosted
- **Backup canônico obrigatório:** os updaters Docker, source e release exigem backup canônico completo (banco SQLite + uploads) antes de qualquer mutação. Falha no backup interrompe o update; `--no-backup` é rejeitado; e não há fallback em cópias cruas de DB/WAL/SHM.
- **Rollback e restore explícito:** se o healthcheck do novo runtime falhar, o serviço permanece parado e o runtime antigo não é reativado automaticamente. O retorno à versão anterior exige restore explícito do pacote pré-update.
- **Compatibilidade e rollback:** a evolução de schema preserva os dados existentes, mas valida conflitos antes de concluir o upgrade. Após registrar uma exclusão unitária, não faça downgrade para um binário que não reconheça `recurring_occurrence_skips`, pois ele pode recriar a ocorrência removida.
- **Backup:** mantenha backup WAL-consistente antes da atualização ou de qualquer operação controlada sobre datas civis.
- **Monitoramento:** documentada a monitoração de instalações self-hosted com Docker e Uptime Kuma, incluindo o uso do endpoint `/health` para verificação de disponibilidade do processo HTTP e do acesso básico ao SQLite.

### Documentação
- **Regras financeiras:** documentados o contrato de materialização, a persistência das exclusões unitárias e a cautela de rollback após a migration 54.

## [v0.1.0-beta.7]

### Adicionado
- **Recorrências — série versionada:** cada lançamento fixo passa a pertencer a uma série. As alterações são registradas como versões da mesma série, preservando o histórico e mantendo o passado intacto.
- **Recorrências — materialização automática:** as ocorrências futuras de cada recorrência são mantidas automaticamente em uma janela móvel de aproximadamente 15 meses à frente, sem ação manual.
- **Recorrências — atualização automática da projeção:** uma varredura diária, uma varredura leve no start da aplicação e um preenchimento sob demanda em Dashboard e Lançamentos mantêm as recorrências futuras sempre atualizadas, sem travar as telas.

### Alterado
- **Recorrências — editar "apenas esta":** alterar uma única ocorrência agora a marca como exceção manual da série. As demais ocorrências não mudam e a exceção não é sobrescrita por atualizações posteriores da série.
- **Recorrências — editar "esta e futuras":** a partir da ocorrência escolhida, a série passa a usar uma nova versão. A versão anterior é encerrada no ponto do corte e as ocorrências futuras seguem a nova versão, mantendo a mesma série.
- **Recorrências — editar "toda a série":** as ocorrências que podem mudar são atualizadas de uma vez, mas exceções manuais, lançamentos já pagos e itens em faturas fechadas/pagas ficam protegidos.
- **Recorrências — excluir "esta e futuras":** a exclusão encerra a série a partir do ponto escolhido, remove apenas as ocorrências futuras elegíveis e não regenera as ocorrências apagadas nas próximas atualizações.
- **Recorrências — projeção sob demanda restrita:** o preenchimento automático por acesso ocorre apenas em Dashboard e Lançamentos. Faturas e Relatórios não disparam esse preenchimento.
- **Lançamentos — visibilidade padrão:** a listagem `/lancamentos` agora inclui lançamentos pagos por padrão, sem precisar selecionar o filtro manualmente. O resumo reflete todos os status visíveis.
- **Lançamentos Business — separação de competência e vencimento:** a listagem agrupa pelo vencimento (`due_date`) quando disponível, mas preserva a competência real (`date`) para edição. Um indicador discreto "Comp. DD/MM/AAAA" aparece apenas quando a competência difere do vencimento.
- **Lançamentos Business — layout mobile:** o card mobile foi refinado para permitir descrição em até duas linhas, mantendo cliente truncado, conta visível e categoria oculta em telas pequenas.

### Corrigido
- **Recorrências — sem duplicidade:** o motor de materialização é idempotente. Rodar a projeção mais de uma vez não cria ocorrências duplicadas por série/sequência nem por regra/sequência.
- **Lançamentos Business — edição:** o formulário de edição agora carrega a competência e o vencimento reais (`date` e `due_date` separados), sem sobrescrever a competência pelo vencimento. Ao alterar a data ou o vencimento, a listagem recarrega automaticamente e move o lançamento para o grupo correto.
- **Lançamentos Business — badge removido:** o badge grande "Venc." foi removido dos cards, eliminando poluição visual no mobile.

### Segurança
- **Recorrências — preservação financeira:** faturas fechadas ou pagas e transações já pagas são preservadas em todas as operações de recorrência. Saldos e faturas permanecem consistentes após as atualizações automáticas.

### Testes
- **Recorrências e materializador:** adicionada cobertura para série versionada, edição single/future/all, exclusão future, estado/lock/throttle de materialização, job/boot/fallback e isolamento por workspace, além de smoke completo de upgrade de banco existente e CRUD recorrente pela interface.

### Limitações conhecidas
- **Bancos migrados:** as novas colunas de vínculo de série (`series_id`, `parent_rule_id`, `contact_id`) são adicionadas sem chave estrangeira em bancos que já existiam, por opção de migração aditiva. Instalações novas criam essas colunas com a restrição completa. A convergência é planejada para uma fase futura.

### Notas de atualização
- **Upgrade seguro de bancos existentes:** a atualização aplica as migrations `50` e `51`, cria a tabela `recurring_series`, faz o backfill de `series_id` em regras e lançamentos recorrentes antigos e cria a tabela de estado `recurring_materialization_state`. O processo é aditivo e não altera saldos nem faturas existentes. Backup antes de atualizar continua obrigatório.

## [v0.1.0-beta.6]

### Adicionado
- **Relatórios — Contabilidade empresarial:** novo relatório contábil para workspaces Business, com resumo, grupos de macro, saldos de contas e exportações CSV, PDF e ZIP.
- **Relatórios — Contrato de macros:** contrato centralizado para classificar linhas do relatório por macro e padronizar os agrupamentos.
- **Business — base de validação:** novo seed de receita financeira empresarial e fixture de smoke para cobrir o relatório contábil.

### Alterado
- **Interface — Dashboard:** card carousel redesenhado com controles em grid e remoção do painel de resumo.
- **Interface — Estilo e navegação:** Tailwind atualizado para v4.3.0, estilos refinados e navegação responsiva polida.
- **Interface — Mobile settings:** espaçamento normalizado nas telas de configurações.
- **Relatórios — cores semânticas:** saldos passaram a usar cores semânticas nos resumos e exportações.

### Corrigido
- **Business — categorias canônicas:** reparo das categorias canônicas usadas pelo workspace Business.
- **CSS — build:** remoção da camada de propriedades do Tailwind do `style.css`.
- **Relatórios — ação de PDF:** exposição da ação de PDF do relatório contábil ajustada.

### Testes
- **Relatórios contábeis:** adicionada cobertura de PDF, CSV, ZIP, macro grouping, smoke Business e renderização.

### Documentação
- **Documentação pública:** clarificada a orientação prática de macros no relatório contábil.

## [v0.1.0-beta.5]

### Adicionado
- **Relatórios — Fluxo de Caixa:** adicionada nova estrutura com submodos Realizado e Previsão. O Realizado considera apenas dinheiro já liquidado por data efetiva, com fallback legado para a data original, incluindo pagamentos de fatura como saída e excluindo pendentes, compras individuais de cartão e transferências internas do resultado consolidado. A Previsão combina realizado e pendente por vencimento, inclui faturas abertas/fechadas pelo saldo pendente, evita duplicidade entre compra de cartão e fatura, exibe janela móvel de mês selecionado + 12 meses e apresenta Saldo Projetado.
- **Relatórios — Extrato:** adicionada visão de movimentos confirmados e resumo diário, com receitas, despesas, transferências e pagamentos de fatura já realizados. Transferências aparecem como entrada/saída por conta no extrato, mas não distorcem o resultado consolidado.
- **Relatórios — Exportações:** adicionados/ajustados CSV e PDF para Competência/DRE, Fluxo de Caixa Realizado/Previsão e Extrato de movimentos/resumo diário. PDFs usam identidade visual do workspace, fonte TrueType embutida e layout revisado para acentuação, paginação e largura de tabelas.

### Alterado
- **Interface — Lançamento:** novo lançamento não pré-seleciona mais a primeira categoria de despesa ao abrir. O placeholder inicial é "Selecione uma categoria".
- **Interface — Lançamento:** seletor de contas exibe saldo atual de cada conta abaixo do nome (ex: "Saldo R$ 1.234,56").
- **Interface — Lançamento:** seletor de cartões exibe texto curto com limite disponível e próximo vencimento (ex: "Disponível R$ 1.234,56 • vence 08/Jun").
- **Relatórios — estrutura por workspace:** workspaces Personal exibem Fluxo de Caixa e Extrato, sem Competência/Por lançamento. Workspaces Business exibem Fluxo de Caixa, Competência/DRE e Extrato.
- **Relatórios — Competência/DRE:** mantida no Business para análise gerencial/contábil por data de origem econômica do lançamento, incluindo pagos e pendentes. Compras de cartão entram por competência; pagamentos de fatura são excluídos para evitar duplicidade com as compras.
- **Relatórios — composição analítica de cartão:** itens de fatura são abertos por categoria/macro na análise, evitando agrupar tudo apenas como "Fatura de cartão" quando o objetivo é explicar a composição do gasto.

### Corrigido
- **Interface — Lançamento:** vencimento exibido no seletor de cartões agora usa `due_date` da próxima fatura `OPEN`, em vez de `closing_date` ou fatura `CLOSED`.
- **Relatórios — conciliação de caixa, faturas e competência:** corrigidas separação entre caixa realizado, previsão e competência; duplicidade de faturas; pagamento parcial de fatura; saldo pendente de fatura; percentuais pequenos em categorias; e preservação de tab/modo ao trocar mês.
- **Relatórios — Saldo Projetado:** cálculo passa a partir do saldo atual das contas reais, somando pendências futuras a receber e subtraindo pendências futuras a pagar e faturas pendentes, sem usar contas de cartão como saldo real e sem reconstruir histórico de saldo passado.

### Testes
- **Relatórios:** adicionada cobertura para contratos financeiros de Fluxo de Caixa Realizado/Previsão, Competência/DRE, Extrato, cartão/fatura, saldo projetado, exportações CSV/PDF, isolamento por workspace, renderização Personal/Business e preservação de tab/modo.

### Documentação
- **Documentação pública:** atualizada a página de regras financeiras com explicação prática de quando usar Fluxo de Caixa, Competência/DRE e Extrato, incluindo exemplos de compra no cartão, receita pendente, pagamento parcial de fatura e previsão de saldo futuro.

## [v0.1.0-beta.4]

### Adicionado
- **Cartões — Conta padrão para pagamento:** permite selecionar uma conta CHECKING/SAVINGS do mesmo workspace como conta padrão para pagamento da fatura. Ao quitar ou pagar parcialmente, o modal pré-seleciona essa conta, mantendo escolha manual. Conta inválida, removida ou de outro workspace é rejeitada/ignorada com fallback atual.
- **Cartões — Formulários:** dropdown de conta padrão no form de criação e edição inline.

### Corrigido
- **Hotfix do `cb-update`:** o update release/LXC não exige mais `CONTABASE_SETUP_TOKEN` em instalações existentes. O token é tratado como one-time/bootstrap e pode ficar ausente, comentado ou com placeholder depois do setup inicial.
- **Hotfix do update Docker:** a validação de `.env.docker` também deixou de tratar `CONTABASE_SETUP_TOKEN` como secret persistente obrigatório em updates.
- **Mensagens de update:** erros de secrets em update agora orientam corrigir apenas `AUTH_ENCRYPTION_KEY` e `SECURITY_MASTER_KEY`, sem pedir recriação do token de setup.
- **Lançamentos:** em `/lancamentos`, as faturas agora respeitam os filtros da tela; a fatura parcial mostra saldo pendente como valor principal, badge `Parcial` e resumo `Total ... · Pago ...`.
- **Lançamentos:** faturas não aparecem no filtro `Agendado`, e o controle `Selecionar` foi reposicionado abaixo dos cartões/faturas.
- **Lançamentos:** o modal de pagamento passou a usar os textos `Pagar agora` e `Agendar`/`Agendar pagamento`, deixando o fluxo mais claro sem mudar a regra de pagamento.
- **Lançamentos:** faturas pagas ficam ocultas por padrão na carga inicial; o filtro `Pago` explícito as revela.
- **Contas a pagar:** `/contas`, aba A Pagar, agora inclui faturas de cartão OPEN/CLOSED com saldo pendente.
- **Contas a pagar:** faturas pagas ou com saldo zero não aparecem como pendência.
- **Contas a pagar:** compras vinculadas à fatura e pagamentos de fatura não duplicam em A Pagar.
- **Contas a pagar:** A Receber permanece sem faturas de cartão.
- **Reservas:** agora exigem apenas Nome. Categoria, alvo, aporte mensal, prazo e rendimento são opcionais e podem ser limpos em edição.
- **Reservas:** `boxes.category_id` agora aceita NULL via migration v41 `boxes_nullable_category`.
- **Reservas:** cards mostram "Sem categoria" e "Sem prazo" quando aplicável. Prazo definido aparece como mês/ano (ex: jun/2033).
- **Reservas:** badge genérico "No prazo" removido.
- **Reservas — projeção:** agora considera saldo atual + aporte mensal + rendimento composto. Exemplo: R$ 265.000 + R$ 15.000/mês + 0,8% a.m. + alvo R$ 5M retorna 147 meses.
- **Reservas:** corrigida edição de reserva sem categoria quando `category_id` é NULL.
- **Dashboard — Reservas:** corrigido bug onde reservas sem categoria sumiam do card "Metas & Reservas". `queryDashboardBoxes` agora usa LEFT JOIN em `categories`, permitindo `category_id` NULL.
- **Admin Usuários:** exclusão de usuário em `/admin/usuarios` agora mostra erro amigável via HTMX quando registros financeiros impedem a exclusão por FK.
- **Admin Usuários:** requisições não-HTMX continuam retornando 422 quando registros financeiros impedem a exclusão do usuário.
- **Admin Usuários:** exclusão permitida continua removendo dependências esperadas, preservando auditoria.
- **Admin Usuários — exclusão com histórico:** exclusão de usuário com histórico financeiro agora preserva os dados do workspace usando anonimização/soft delete. Usuários removidos perdem acesso, sessões são revogadas e memberships removidos.
- **Admin Usuários — acesso bloqueado:** login e sessões existentes de usuários removidos são bloqueados. Ações administrativas de recuperação (reset de senha, revogar sessões, desativar 2FA) não podem mirar usuários removidos.
- **Admin Usuários — exibição:** histórico financeiro continua acessível após remoção e exibe "Usuário removido" como autor em lançamentos e faturas.
- **Admin Usuários — proteções:** exclusão protege contra autoexclusão e remoção do último administrador de qualquer workspace vinculado.

### Alterado
- **Política de secrets no update:** `AUTH_ENCRYPTION_KEY` e `SECURITY_MASTER_KEY` continuam obrigatórios; `CONTABASE_SETUP_TOKEN` não é gerado, reintroduzido nem impresso pelo updater.
- **Documentação:** guias de atualização/configuração e README reforçam que `CONTABASE_SETUP_TOKEN` é usado apenas no setup inicial e não deve ser recriado para update comum.
- **Documentação:** README agora direciona a instalação pública para https://get-contabase.pages.dev/.
- **Documentação:** removidas referências públicas ao domínio ainda não ativo get.contabase.net.
- **Documentação:** README não expõe comandos diretos de instalação até stable.
- **Interface — Fatura:** separador de datas recebeu visual mais discreto em linha.
- **Interface — Dashboard:** cards de cartão exibem vencimento com mês abreviado (ex: Dia 8/jun).
- **Interface — Dashboard:** cards de cartão exibem fechamento de forma discreta quando disponível.
- **Interface — Dashboard:** cards de conta agora exibem evolução 30d como texto discreto, sem badge com fundo.
- **Interface — Lançamento:** seletor de categorias do lançamento agora mostra hierarquia Pai/Filho e ordena categorias agrupando filhos abaixo do pai.
- **Interface — Lançamento:** seletor de contas/cartões do FAB agora usa o mesmo padrão visual de emblems do Dashboard, padronizando contas seed e manuais.
- **Interface — Fatura:** botões dos modais de quitação e pagamento parcial agora usam apenas "Confirmar" como texto, evitando quebra de linha em mobile.
- **Admin Usuários:** checkboxes de vínculo com Workspaces em `/admin/usuarios` receberam visual mais moderno e clicável.
- **Admin Usuários:** botão "Gerar senha temporária" recebeu melhor contraste no dark mode.
- **Banco — Migração 42:** adiciona colunas `deleted_at` (INTEGER, default 0) e `deleted_reason` (TEXT) em `users` para suportar exclusão via anonimização.

### Adicionado
- **Workspace Business — Lançamento:** Form Lançamento agora permite criar contato inline sem sair da tela.
- **Criação inline de contato:** inclui Tipo, ID do Cliente, Nome, CPF/CNPJ, E-mail e Telefone.
- **Busca de contato:** considera acentos e documento com/sem máscara.
- **Parser de nome/documento:** termos no formato "Nome · Documento" são separados automaticamente em Nome e CPF/CNPJ.
- **Seleção automática:** após criar, o contato fica selecionado no lançamento.
- **Data efetiva de pagamento (`paid_at`):** lançamentos registram data real do pagamento sem alterar competência (`date`) ou vencimento (`due_date`). Toggle individual e bulk gravam `paid_at` com a data escolhida pelo usuário.
- **Modal de confirmação com data:** pagamento individual e em lote agora permitem escolher a data exata do pagamento antes de confirmar.
- **Histórico de pagamento:** tabela `transaction_status_history` registra eventos de mudança de status e data de pagamento com usuário, data/hora e valores anterior/novo. Exibido no detalhe do lançamento.
- **Exibição de "Pago em":** cards de lançamentos pagos mostram data real de pagamento de forma discreta abaixo dos metadados, sem badge colorido que competia com o título no mobile.
- **Pagamento/recebimento agendado:** lançamentos comuns INCOME/EXPENSE pendentes podem ser agendados com data futura via modal de confirmação, permanecendo pendentes até a data escolhida. Transferências, faturas e compras de cartão não entram.
- **Executor automático:** worker inicia com o servidor e executa periodicamente; transações cujo `scheduled_payment_at` venceu são pagas automaticamente com UPDATE atômico. `paid_at` recebe a data agendada, histórico registra `source=automatic` e notificação é criada com deduplicação (INSERT OR IGNORE).
- **Filtro "Agendado":** nova opção de situação em Lançamentos separa lançamentos agendados de pendentes comuns e vencidos. Incluído nos filtros padrão. Agendados não entram em vencidos, atrasados ou inadimplência.
- **Status visual global:** ícones e cores unificados para todas as situações — pendente no prazo (relógio amarelo), atrasado (alerta vermelho), transferência pendente (azul), agendado (timer roxo) e pago (check verde). Valores preservam cor por tipo: receita verde, despesa vermelha, transferência azul.
- **Timezone financeiro:** `CONTABASE_TIMEZONE` (padrão `America/Sao_Paulo`) define fuso para datas civis de pagamento/agendamento. Prioridade: `CONTABASE_TIMEZONE` > `TZ` > `America/Sao_Paulo`. Datas YYYY-MM-DD interpretadas como data civil local; `time/tzdata` embutido no binário.
- **Backfill de timezone nos scripts:** install/update Docker e release/systemd preenchem `CONTABASE_TIMEZONE` quando a chave falta, preservando valor já configurado. Instalações fora do Brasil podem exigir ajuste manual.

### Limitações conhecidas
- `go test ./...` segue com falhas preexistentes em `internal/handlers` relacionadas a histórico de limites e métricas financeiras do Dashboard/Metas. A falha foi reproduzida na base limpa `9ce54d0` e não faz parte deste hotfix.

## [v0.1.0-beta.3]

### Adicionado
- **Manifests públicos de canal:** preparado contrato para `stable` e `beta` via `contabase-canal/public/channels/*.json`, removendo a necessidade de manter versão padrão hardcoded nos bootstraps do canal.
- **Estado unificado de instalação:** instaladores e updaters passam a registrar `CONTABASE_INSTALL_METHOD`, `CONTABASE_CHANNEL` e `CONTABASE_INSTALLED_VERSION` em `/etc/contabase/install-state.env`.
- **`cb-update` orientado a canal:** o comando global agora consegue atualizar dentro do canal salvo, trocar canal explicitamente com `--channel beta|stable` ou fixar uma versão manual com `cb-update vX.Y.Z[-beta.N]`.
- **Modo explícito de acesso:** instaladores release passam a persistir `CONTABASE_ACCESS_MODE=local|lan|proxy`, separando allowlist de Host (`ALLOWED_HOSTS`) da autorização para HTTP em LAN privada.
- **Modo local-docker:** novo modo `CONTABASE_ACCESS_MODE=local-docker` para Docker local somente nesta máquina, com bind seguro em `127.0.0.1` e sem exposição em rede.
- **Smoke de modos de acesso:** script `scripts/smoke-access-modes.sh` para validar modos `local`, `local-docker`, `lan` e `proxy`.

### Alterado
- **Canal stable fail-closed:** `/install.sh` passa a representar o canal stable e deve falhar de forma clara enquanto não houver stable publicada, em vez de instalar beta silenciosamente.
- **Canal beta por manifest:** `/beta/install.sh` passa a resolver a versão atual pelo manifest beta e a persistir `CONTABASE_CHANNEL=beta` nas instalações iniciadas por esse canal.
- **Publicação pública:** o gate interno de preparação pública valida coerência entre `VERSION`, docs, export e manifests locais do `contabase-canal`.

### Corrigido
- **Migração de installs beta existentes:** instalações legadas com tag beta, incluindo `v0.1.0-beta.2`, são inferidas como canal `beta` ao migrar do estado antigo para `install-state.env`.
- **Acesso por IP privado/LAN:** instalações guiadas sem proxy com `APP_BASE_URL=http://IP_PRIVADO:PORTA` passam a gravar modo `lan`, permitindo HTTP apenas para esse IP RFC1918 e mantendo bloqueio para IP público ou domínio HTTP sem proxy.
- **Remoção de versões fixas em scripts ativos:** exemplos de scripts públicos passam a usar placeholders SemVer, preservando tags históricas apenas em documentação de releases antigas.
- **Dashboard — proteção de tendência percentual:** percentuais de evolução de 30 dias com explosão numérica (ex: `-21095903,6%`) agora são limitados visualmente para `>+999%`/`<-999%` ou substituídos por "novo" quando a base anterior é insuficiente (< 10 centavos). Cálculo financeiro em valor absoluto inalterado.
- **Dashboard — sobreposição mobile:** aumentado espaçamento inferior do Dashboard no mobile (`pb-[7rem]` → `pb-[10rem]`) para evitar que FAB e bottom nav cubram valores e cards. Demais páginas preservadas.
- **Metas — menu "mais opções":** corrigido para abrir completo, sem clipping dentro do card. Clique no menu não dispara mais abertura do histórico.
- **Metas — histórico de Reservas:** título agora usa o nome da despesa (ex: "Academia") em vez do formato antigo "Consumo · Categoria". Conta/cartão relacionado ao lançamento aparece de forma discreta.

## [v0.1.0-beta.2]

### Adicionado
- **Busca de categorias sem acento:** em Configurações > Categorias, o campo de busca agora ignora acentos e diacríticos via normalização Unicode (NFD), permitindo encontrar "Saúde" ao digitar `saude`, "Educação" com `educacao` e "Cartão" com `cartao`. Acentuação original preservada na exibição. A mesma normalização foi aplicada ao combobox de seleção de categoria pai.
- **Testes de regressão para edição de séries:** 13 testes cobrindo alteração de data de lançamentos recorrentes nos escopos single, future e all, em faturas de cartão e contas corrente, para frente e para trás, com limite de ocorrências e garantia de fatura paga bloqueada.
- **Testes de regressão para limite disponível de cartão:** 14 testes cobrindo cálculo de limite usado/disponível com compras únicas, parcelamentos, recorrências, faturas OPEN/CLOSED/PAID, isolamento por workspace e cartão, exclusão de pagamentos e transações sem invoice_id.
- **Estados derivados de fatura por ciclo e situação financeira,** com badges independentes como `Aberta`, `Fecha em X dias`, `Fechada`, `Vazia`, `Pendente`, `Parcial` e `Paga`.
- **Seletor manual de fatura no Form Lançamento** para compras no cartão, com opção automática por ciclo, escolha avançada e atalhos para fatura anterior/próxima quando existirem.
- **Alerta visual para correção manual** em fatura fechada ou paga.
- **Identificação mais clara de cartões com nomes iguais no Form Lançamento,** exibindo subtítulo com informações disponíveis como emissor/bandeira e limite.

### Corrigido
- **Corrigida duplicidade ao editar lançamentos recorrentes com mudança de data.** Ao alterar a data de um lançamento recorrente nos escopos "somente este", "este e futuros" ou "toda a série", o sistema agora move corretamente as datas das ocorrências, recalcula as faturas vinculadas e preserva a projeção futura sem duplicar registros. Causas raiz: (1) o campo `date` estava ausente do UPDATE em `updateFutureRecurringTransactions`; (2) a projeção recorrente (`generateRecurrenceProjection`) era executada antes de atualizar as ocorrências existentes, usando a data antiga do banco como base; (3) o parâmetro `fromDate` usava a nova data em vez da data original. Correção cobre cartão de crédito e conta corrente. Regressão de lançamentos parcelados coberta por testes.
- **Corrigido cálculo de limite usado/disponível do cartão.** O limite em uso agora considera todas as despesas comprometidas em faturas abertas (OPEN) ou fechadas (CLOSED) ainda não pagas, incluindo parcelas de compras futuras e projeções de recorrentes materializadas em faturas. Faturas pagas (PAID) não consomem limite. Pagamentos de fatura não entram no consumo. Dashboard e página de Fatura usam a mesma regra canônica. Exemplo: uma compra parcelada de R$ 10.000,00 em 10x em um cartão com limite de R$ 10.000,00 passa a mostrar limite disponível R$ 0,00 (antes mostrava R$ 9.000,00 incorretamente, considerando apenas a parcela da fatura atual).
- **Corrigido cálculo de limite de cartão em faturas com pagamento parcial.**
- **Corrigido caso em que fatura quitada antecipadamente era pulada** e lançamentos do mesmo ciclo caíam indevidamente na próxima fatura.
- **Corrigido travamento/deadlock no endpoint `/cartoes/fatura-destino/...`** ao carregar opções com `include_options=true`.
- **Corrigido loop/flicker das ações rápidas de fatura no Form Lançamento.**
- **Corrigida ordenação do seletor avançado de fatura** para exibir faturas em ordem cronológica crescente.
- **Corrigida exibição de quick actions** para impedir seleção de faturas inexistentes ou sem `invoice_id` válido.
- **Corrigido estado transiente** em que quick actions podiam mostrar o mês automático como opção de mover.
- **Corrigido cache de opções de fatura ao trocar de cartão** no Form Lançamento.
- **Corrigido badge financeiro `Parcial`,** que aparecia como `Pendente` em faturas parcialmente pagas.
- **Corrigido teste de badge de ciclo** que dependia de horário/timezone.
- **Corrigido layout do Form Lançamento ao ativar parcelamento,** evitando corte de conteúdo, sobreposição do botão de confirmação e grande vazio inferior.

### Alterado
- **Redesign visual do financeiro denso (Dense Financial UI):** aplicado padrão visual com cards densos, chips, barras de progresso, linhas compactas e tokens visuais nas principais telas incluindo Dashboard, Metas, Lançamentos, Faturas, Relatórios, Contas, Contatos, Ajuda e Configurações. O Dashboard foi refinado com cards de cartões mais visuais, hierarquia de saldo melhorada e barras de progresso para limites e metas. Configurações foi reorganizada visualmente, incluindo Perfil, Workspace, Categorias, Contas, Cartões, Auditoria e telas administrativas. Ajustes de legibilidade e responsividade no Dashboard e nas telas de faturas e cartões.
- **Scripts de atualização revisados:** scripts privados de deploy passaram a espelhar a branch remota com `git fetch` + `git reset --hard`, evitando falha de divergência. Scripts públicos preservam comportamento seguro com fast-forward ou `--force-reset` explícito. Melhorias na robustez dos fluxos de atualização sem alterar dados, `.env`, banco ou volumes.
- **Cálculo canônico de limite de cartão implementado:** criada função compartilhada `sumCardOutstandingLimit` que soma despesas EXPENSE em faturas OPEN/CLOSED isoladas por workspace e cartão. Dashboard e página de Fatura foram migrados para essa função, substituindo o cálculo anterior que considerava apenas uma fatura.
- **Limite usado/disponível do cartão** passou a ser calculado pelo saldo pendente das faturas, e não mais pelo total bruto das compras.
- **Pagamentos parciais** liberam limite proporcionalmente.
- **Quitação total de fatura** zera o consumo de limite daquela fatura.
- **Fatura paga deixou de ser bloqueio rígido** para correções manuais.
- **Fatura paga antecipadamente** antes do fechamento continua no ciclo atual e pode receber novos lançamentos automáticos do mesmo ciclo.
- **Roteamento automático de compras no cartão** passou a considerar o ciclo da fatura, não apenas o status `OPEN`.
- **O Form Lançamento** passou a usar `invoice_id` para seleção manual de fatura, mantendo `fatura_offset` como comportamento automático.
- **Seletor de fatura** passou a recarregar opções ao trocar de cartão, evitando opções antigas/estagnadas.
- **Formulário** passou a tratar parcelamento e despesa fixa/recorrente como opções mutuamente exclusivas na interface.
- **Quick actions de fatura** agora limpam opções antigas ao trocar de cartão e só aparecem após carregar opções compatíveis com o cartão atual.
- **O estado financeiro `Parcial`** passou a ser exibido quando a fatura possui pagamento ativo e ainda tem saldo pendente.
- **Refinado o visual dos cards da seção Meus cartões no Dashboard,** removendo o texto repetitivo `Cartão de Crédito`, melhorando hierarquia, espaçamentos, tipografia e mantendo a barra inferior de limite.
- **Cards de cartões compactados no mobile,** com `Fatura atual` e `Vencimento` em layout inline para reduzir altura sem perder legibilidade.
- **Fundo sutil tom sobre tom/glass** adicionado aos cards de cartões para melhor separação visual em light/dark theme.
- **Layout responsivo do Dashboard refinado** para manter a ordem mobile: `Posição financeira`, `Minhas contas`, `Meus cartões`, `Limites`, `Metas & Reservas` e demais blocos.
- **Alinhamento desktop da linha superior do Dashboard ajustado,** alinhando `Posição financeira` com os cards à direita.
- **Atalhos Extrato, Obrigações, Reservas e Fechamento** ocultados no mobile, mantendo-os no desktop.
- **Legibilidade mobile dos valores secundários melhorada** para `Reservado` e `Disponível` no card de posição financeira.
- **Página `/notificacoes` alinhada ao Design System atual,** com cards de notificação visualmente mais consistentes, bordas/severidades suavizadas e melhor consistência em dark/light theme, desktop e mobile.
- **Ações Aportar e Liberar em Reservas** migradas de controles inline pequenos para modal/bottom sheet com campo monetário maior, contexto da reserva e botões claros.
- **Botões primários dos sheets simplificados** para `Confirmar`.
- **Erros de aporte/liberação** passaram a aparecer dentro do sheet, preservando a experiência do usuário.
- **Resumos de Reservas e Limites** redesenhados como painéis compactos de estatísticas, diferenciando-os dos cards da lista.
- **Compatibilidade visual com light/dark theme** preservada nos sheets e painéis de Reservas e Limites.
- **Dashboard — bloco "Posição Financeira":** novo bloco unificado no Dashboard reunindo Saldo Total (destaque), Reservado e Disponível lado a lado, Minhas Contas com tendência de 30 dias e Meus Cartões. Substitui a separação anterior entre os componentes `dashboard-balance` e `dashboard-accounts`.
- **Dashboard — evolução consolidada de 30 dias:** Saldo Total ganha indicador de tendência com proteção contra percentuais extremos. Ajustes de tipografia, pesos, espaçamento e responsividade no mobile e desktop.
- **Metas/Reservas/Limites:** card inteiro de Limites e Reservas agora abre o histórico rápido ao clicar. Menu "mais opções" reposicionado com abertura completa sem clipping e sem disparar histórico. Histórico rápido mostra conta/cartão relacionado ao lançamento.
- **Segurança — modos de acesso:** política de acesso documentada e revisada para `local`, `local-docker`, `lan` e `proxy`. Docker local usa bind seguro em `127.0.0.1`; LAN exige IP privado real; proxy usa domínio HTTPS e proxy confiável. HTTP público e Host localhost remoto continuam bloqueados.
- **Instaladores:** fluxo guiado revisado para perguntar modo de acesso conforme tipo de instalação. Docker oferece `local-docker`, LAN, proxy e manual. Release/binário/source oferecem `local`, LAN, proxy e manual. Exemplos e docs de configuração revisados para `APP_BASE_URL`, `ALLOWED_HOSTS`, `TRUSTED_PROXIES` e `CONTABASE_ACCESS_MODE`.

### Validação
- Testes permanentes para estados de fatura, limite por saldo pendente, pagamento parcial, quitação, fatura paga não bloqueante, roteamento por ciclo e fatura paga antecipadamente.
- Smoke financeiro validou pagamento parcial seguido de quitação total, reabertura de fatura paga, ausência de 409 indevido e limite usado/disponível coerente.
- Smoke visual validou Form Lançamento, quick actions, cards do Dashboard, Notificações, Metas/Reservas, light/dark theme, desktop e mobile.
- Smoke visual do Dashboard unificado validou "Posição Financeira", Saldo Total, Reservado/Disponível lado a lado, tendências 30d, proteção de percentuais extremos, padding mobile contra sobreposição de FAB/bottom nav e histórico rápido de Reservas/Limites em 3 viewports (390, 768, 1440).
- Testes de unidade adicionados para `formatTrendPercent`: base zero, base ínfima, percentuais normais, clamp em `>+999%`/`<-999%`, delta zero e zero com base pequena.
- Validações executadas ao longo das fases:

  - `git diff --check`
  - `bash scripts/build-css.sh`
  - `go test ./...`
  - `go vet ./...`
  - `go build ./...`
  - `node --check assets/js/form-lancamento.js`

## [0.1.0-beta.1] - 2026-06-22

*Release Beta preparada localmente. A tag e a publicação remotas ainda não foram executadas.*

### Adicionado
- **Instalação por release artifact:** adicionados o dispatcher `scripts/install.sh`, o instalador `scripts/install-contabase-release.sh` e o workflow que gera bundles Linux `amd64`/`arm64` com `checksums.txt`. A instalação valida SHA-256 e estrutura do tarball antes de alterar o sistema.
- **Documentação pública da Beta:** preparados README, índice de release notes, nota completa de `v0.1.0-beta.1`, guias de instalação/atualização e URLs públicas dos assets esperados. A release e os assets ainda não foram publicados.
- **Canal Docker GHCR:** preparado workflow multi-arch para publicar as tags fixas da versão e o canal mutável `beta`, sem `latest`, quando houver tag pública ou opt-in manual explícito.

### Alterado
- **Trilhas de instalação:** separados os caminhos Docker Compose, release artifact e source/build local. Docker continua recomendado para teste rápido e isolamento; release artifact é o caminho indicado para VPS/LXC Debian sem Docker; source permanece avançado.
- **Update Docker seguro:** o updater passou a fazer backup com a stack parada, reler a versão após o pull, validar healthcheck e tentar rollback do runtime em falha, sem restore automático de dados.
- **Deploy binario/systemd (P.29.d.2):** corrigida a instalacao binaria/systemd em Debian 12 descartavel. Causa raiz: o `apt` do Debian 12 entrega Node 18, e nesse caso o `npm` pula o binario nativo `@tailwindcss/oxide` (Tailwind 4 exige Node 20+), quebrando o `build-css.sh` com `Cannot find native binding` / `@tailwindcss/oxide-linux-arm64-gnu` ausente. `scripts/install-contabase-source.sh`, `scripts/update-contabase-source.sh` e `scripts/build-css.sh` passaram a exigir Node 20+ no preflight e abortam com mensagem clara em vez de falhar de forma obscura. A deteccao de PID 1 systemd deixou de depender de `ps`/`procps` e passou a ler `/proc/1/comm`. O healthcheck do instalador agora usa retry (30 tentativas) antes de declarar falha. `docs/instalacao-lxc-vps.md` e `docs/binario/README.md` documentam o requisito de Node 20+ via NodeSource e a necessidade de `chmod +x`. Nenhuma alteracao em auth, RBAC, workspace, banco, calculo financeiro ou no fluxo de Docker. `VERSION` nao foi alterada.
- **Deploy binario/systemd (P.29.d.2b):** alinhado o requisito de Go na trilha binaria. A documentacao deixava de funcionar no Debian 12 porque sugeria `golang-go` do apt (Go 1.19), incompativel com o `go.mod` (Go 1.26.3). `scripts/install-contabase-source.sh` e `scripts/update-contabase-source.sh` passaram a validar no preflight (antes de qualquer alteracao de servico) se a versao do Go instalada e maior ou igual a exigida pelo `go.mod`, abortando com mensagem clara caso contrario. Sem download automatico de toolchain. `docs/instalacao-lxc-vps.md` e `docs/binario/README.md` passaram a indicar Go via tarball oficial/gerenciador externo e marcam `golang-go` do apt como inadequado no Debian 12. Nenhuma alteracao em auth, RBAC, workspace, banco, calculo financeiro ou no fluxo de Docker. `VERSION` nao foi alterada.
- **Deploy Docker (P.29.d.3):** corrigido o falso warning de healthcheck no `scripts/update-contabase-docker.sh` quando o ContaBase publica uma porta customizada no host (ex.: `18080:8080`). O script passou a resolver a porta publicada via `docker compose port contabase <PORT>`, lendo o `PORT` (padrao 8080) de `.env.docker`, e usa a porta efetiva no host ao chamar `/health`. Fall-back para `8080` se a resolucao falhar. Comportamento de backup e rollback inalterados. `docs/atualizacao.md` atualizada com nota sobre porta customizada e resolucao automatica. Nenhuma alteracao em auth, RBAC, workspace, banco, calculo financeiro ou na trilha binaria/systemd. `VERSION` nao foi alterada.
- **Autenticacao (P.29.d.1/P.29.d.1b):** concluido o hardening dos recovery codes do 2FA com formato Base32 canonico de 8 caracteres, compatibilidade com codigos legados de 7 caracteres e consumo atomico compare-and-swap. O codigo exibido corresponde ao hash persistido, reutilizacao e consumo concorrente duplicado sao rejeitados e falhas de persistencia permanecem fail-closed. Nenhum outro aspecto de auth, RBAC, workspace, sessao ou dados financeiros foi alterado.
- **Operacao pre-Beta (P.29.e/P.29.f):** validados em ambientes descartaveis login, logout, TOTP, recovery codes, RBAC, instalacao Docker limpa em Linux, instalacao/update/rollback binario com systemd em Debian 12, update/rollback Docker, backup e restore completos. Os dados ficticios de usuario, workspace, contas, cartoes/faturas, lancamentos, metas/reservas, configuracoes e uploads permaneceram consistentes apos o restore.
- **Visual pre-Beta (P.28.e.fix/P.29.f/P.30.a):** aprovados os ajustes de affordance horizontal da DRE em mobile, legibilidade da aba Transferir, posicionamento do FAB e hierarquia visual da tela de fatura. O bloco de limite do cartao permanece secundario em relacao ao total, pago e pendente, sem alteracao de calculo financeiro ou regra de fatura.
- **Documentacao de release (P.30.a/P.31.a):** reconciliados VERSION, CHANGELOG e checklist interno para a preparacao local de `v0.1.0-beta.1`, mantendo B4 e B5 como ressalvas nao bloqueantes. Nenhuma tag, promocao, publicacao ou release foi executada nesta fase.
- **Ajuda (P.22):** concluida a otimizacao da pagina `/ajuda`, com indice de busca pre-computado para reduzir trabalho repetido no render e teste de contrato de render adicionado. Mantidos intactos conteudo, rotas, RBAC, JS/CSS e contratos HTMX.
- **Configuracoes (P.24):** realizado smoke manual de `/configuracoes` e subsecoes (shell, admin, auditoria, RBAC, workspace business-only), confirmando o comportamento apos a otimizacao P.23. Validacao documental/operacional; nenhuma alteracao de codigo, template, JS, CSS, rotas ou calculo.
- **Auditoria critica (P.26):** realizada auditoria critica de leitura em Dashboard, Relatorios e Faturas, confirmando coerencia de saldo, competencia, conciliacao de faturas/pagamentos e isolamento por workspace. Auditoria documental, sem alteracao de SQL, calculo financeiro, handlers, ViewModel, schema, rotas, templates, JS ou CSS.
- **Lifecycle HTMX/assets (P.25):** documentado internamente o lifecycle global de scripts, eventos HTMX/DOM, FAB, overlays, workspace/context e contratos de swap/OOB. Realizado smoke manual em `/lancamentos`, `/contas`, `/metas`, `/contatos`, `/ajuda`, `/configuracoes` e `/admin/auditoria`, sem detectar duplicacao visivel de listeners, FAB, icones, overlays ou workspace/context. Nenhuma alteracao de JS/CSS/templates/handlers foi realizada.
- **Configuracoes (P.23):** concluida a otimizacao da area `/configuracoes`, com testes de contrato para shell, subsecoes, HTMX, RBAC, admin, auditoria e workspace business-only. O assembly de leitura foi separado entre defaults, shell completo e dados por secao, reduzindo consultas em partials HTMX e respostas pos-mutation sem alterar comportamento publico. A auditoria passou a separar render completo e fragmento `auditoria-table-body`, evitando carregamentos desnecessarios no filtro de linhas. Tambem foi removido `HandleConfiguracoesPage` como codigo morto confirmado. Mantidos intactos auth, RBAC, sessao, 2FA, backup, escrita de auditoria, rotas, templates, JS, CSS e contratos HTMX.
- **Contatos (P.21):** concluida a otimizacao da pagina `/contatos`. O titulo foi alinhado para "Contatos"; os partials de formulario e resumo foram reutilizados para reduzir duplicacao de template; a exclusao foi estabilizada para evitar duplo DELETE e garantir remocao visual imediata com HTMX; e o caminho de leitura foi separado entre pagina completa e lista lean, reduzindo `partial=lista`, busca, tabs e refresh pos-criacao para apenas a consulta de contatos. Mantidos intactos CRUD, permissoes/RBAC, workspace/tenant isolation, `custom_client_id`, rotas, JS/CSS e contratos de FAB/overlay.
- **Metas (P.20):** concluida a otimizacao da pagina `/metas`. O render passou a coalescer metadata de usuario/workspace, reduzindo o caminho quente de 8 para 5 queries no render normal. Cards de limites e caixinhas tiveram partials extraidos para reduzir duplicacao de template. A emissao do FAB/OOB foi normalizada para evitar duplicacao em respostas HTMX de `/metas`. Mantidos intactos os calculos de reserva, limite, caixinha, projecoes, HTMX, OOBs de formulario, auth/RBAC e workspace.
- **Categorias (bloco de correcoes):** fechada a trilha que corrigiu a hierarquia visual por `parent_id`, a validacao de `parent_id` por workspace/tipo/grupo macro/raiz, a normalizacao dos `macro_group` canonicos, o seed canonico Pessoal/Business e a rotina segura de `category-reseed` por workspace. A tela de Configuracoes > Categorias passou a abrir com pais colapsados, busca local que expande o pai correspondente e filhos mais legiveis.
- **Deploy binario (operacional):** corrigida a colisao com a variavel `VERSION` do sistema em scripts de install/update binario. A precedencia passou a ser `CONTABASE_VERSION` -> arquivo `VERSION` -> `dev`, e o healthcheck de update agora usa retry antes de acionar rollback.
- **Performance (P.3):** instrumentada a performance de Relatorios e Metas com logs `[PERF]` quando `APP_DEBUG` esta ativo.
- **Performance (P.4):** reduzido payload do seletor de categorias removendo markup e atributos redundantes por item. Sem alteracao de regra de categoria.
- **Performance (P.5):** reduzido payload inicial de `/transacoes/nova` removendo markup oculto e variaveis JS mortas. Sem alteracao de persistencia.
- **Performance (P.6):** removido refresh redundante do resumo financeiro em `/lancamentos`. Resumo atualizado via OOB quando necessario.
- **Performance (P.7/P.7.1):** reduzidas inicializacoes duplicadas do HTMX lifecycle. Coalescing de callbacks afterSwap. Preservados initAppShell e lucide.
- **Performance (P.8):** evitado render OOB redundante no DELETE de `/lancamentos`. Sem alteracao de exclusao, saldo ou fatura.
- **Performance (P.9–P.12):** reducao de markup por linha em rows, filtros e seletor mensal. Swipe deriva URLs por `data-tx-id`. Classes repetidas de status e acoes movidas para CSS. Marcadores do picker de categorias simplificados.
- **Performance (P.13):** scripts inline do formulario de lancamento movidos para asset (`form-lancamento.js`). Inicializacao preservada via DOMContentLoaded e afterSwap.
- **Performance (P.14):** sugestoes preditivas do formulario filtram por tipo de lancamento. Corrigida particao por descricao/conta/categoria/destino. Evita vazamento de destino em despesa. Testes adicionados.
- **Performance (P.15):** seletor de categorias usa markup compacto e CSS estatico. Payload reduzido sem alteracao de regra.
- **Performance (P.16):** `/lancamentos` troca mes por `partial=lista` atualizando apenas `#lancamentos-list-wrapper`. Resumo e seletor atualizados via OOB. URL canonicada via `HX-Replace-Url`. Preservacao de mes entre `/lancamentos`, `/contas` e `/relatorios` via handler generico `data-preserve-month`. Correcoes no componente compartilhado `seletor_meses` para `/contas` e `/relatorios`.
- **Performance (P.17):** reducao de payload dos refreshes filtrados. Classes repetidas de status/actions de rows movidas para CSS. `HX-Replace-Url` remove `partial=lista` e `q` vazio da URL canonica.
- **Performance (P.18):** otimizacao de `/relatorios`. Desativadas 5-6 queries cujos campos nao sao referenciados no template atual (Membros, TopClientsByRevenue, uncategorized, pending totals); funcoes, structs e campos preservados para uso futuro. Padroes repetitivos de KPIs, categorias e DRE movidos para `relatorios.css`. Troca mensal passou a usar partial rendering em `#relatorios-body` com `HX-Replace-Url`, reduzindo payload de troca de mes. Hard reload e navegacao entre paginas continuam full render. Sem alteracao de SQL financeiro, DRE, saldo acumulado, categorias, competencia, politica hibrida, schema, workspace, RBAC ou auth.
- **Performance (P.19):** otimizacao de `/contas`. `partial=lista` passou a executar somente a query da aba ativa (7 → 1 query em tabs, busca e refresh de lista). Troca de periodo e `refreshFinancials` atualizam `#contas-body` com `partial=content` (3 queries, sem layout), mantendo summary cards e lista sincronizados. `HX-Replace-Url` remove `partial` da URL canonica. Corrigida duplicacao de `periodo`/`partial` causada por heranca HTMX (`hx-disinherit="*"`). Removidos handler morto (`HandleListar`), template morto (`contas-listas`, 195 linhas) e CSS redundante. Cards de A Pagar e A Receber deduplicados no template ativo via variavel `$isPagar`. Sem alteracao de SQL financeiro, saldo, faturas, pagamentos, vencimento, status, schema, workspace, RBAC ou auth.
- **Dashboard (P.27):** atualizado visualmente o card financeiro, agora exibido como "Posição financeira", com Saldo real em destaque principal e Saldo das reservas/Disponível como métricas secundárias. O card recebeu destaque visual sutil e manteve valores negativos explícitos. Nenhum cálculo, SQL, handler, ViewModel ou JS foi alterado.
- **Faturas (P.28):** adicionada visualização de limite do cartão na tela de fatura, exibindo limite total, valor em uso na fatura, disponível estimado e barra de percentual disponível. A implementação reutiliza a semântica do Dashboard, sem alterar pagamento, quitação, invoice_payments, rotas, Dashboard, JS/CSS separados ou cálculo financeiro ativo.
- **Faturas (ed955bd):** ajustado o bloco de limite do cartão dentro da fatura para reduzir a leitura como valor principal da tela, deixando total da fatura, total pago e pendente como destaque dominante e mantendo limite em uso/disponível como informação secundária. Nenhum cálculo, SQL, handler, ViewModel ou regra de fatura foi alterado.

### Corrigido
- **Limites:** corrigida a validacao de Limites para impedir limite duplicado por categoria no mesmo workspace, exibindo erro amigavel.
- **Contas (P.19.d):** corrigido refresh visual apos editar lancamento dentro de `/contas`. O endpoint de save retornava fragmento `lancamento-row` (formato de `/lancamentos`) que era inserido nos cards de `/contas`, quebrando o layout. Agora detecta origem via `HX-Current-URL` e dispara `refreshFinancials` para atualizar `#contas-body` com template correto. Sem regressao em `/lancamentos`.
- **Lancamentos (P.17.e — filtros + navegacao mensal):** corrigida a perda de filtros ativos ao trocar mes em `/lancamentos`. Causa raiz: o seletor mensal OOB era renderizado sem filtros no query string dos botoes, descartando `situacao`, `tipo`, `origem`, `destino`, `categoria`, `q` e `ordem`. Tentativas client-side P.17.b/c/d (injecao de filtros via `htmx:configRequest`) foram descartadas por divergencia de estado entre URL, hidden inputs e seletor OOB. Correcao server-side: criado helper `lancamentosMonthQueryWithFilters` que preserva filtros multi-value nos URLs do seletor; hidden `mes`/`ano` do formulario sincronizados por OOB minimo (`lancamentos-filter-period`); removidos handlers especificos de `htmx:configRequest` para filtros e mes; mantido apenas handler generico `data-preserve-month`. Sem alteracao de SQL financeiro, competencia, saldo, fatura/pagamento, recorrencia/parcelamento, schema/migration ou workspace/RBAC/auth.

## Histórico de desenvolvimento incorporado à v0.1.0-beta.1

*Alterações validadas durante a preparação da primeira Beta pública controlada.*

### Adicionado
- **Faturas (Pagamento Parcial):** Adicionado suporte a pagamento parcial de faturas de cartão de crédito. Agora é possível pagar valores parciais de faturas abertas ou fechadas, registrando pagamentos parciais no histórico `invoice_payments` e debitando a conta de pagamento correspondente.
- **Faturas (Visual):** Adicionado modal de pagamento parcial dinâmico e responsivo na tela de detalhes de fatura, apresentando em tempo real o cálculo do saldo restante antes da confirmação.
- **Testes:** Criado teste de integração robusto `TestDashboardMonthlyCashSummaryAndCompetenceLimits` em `internal/handlers/dashboard_monthly_limits_test.go` para validar o resumo de caixa mensal do Dashboard, os limites por competência e a exclusão correta de faturas/pagamentos.
- **Testes:** Adicionado teste de conciliação de faturas deletadas `TestRelatoriosInvoicePaymentDeletedTransactions` em `internal/handlers/relatorios_invoice_payment_test.go` garantindo que registros fisicamente excluídos não entrem nos cálculos de competência de relatórios.
- **Testes:** Adicionados testes de conciliação estrutural de faturas (`TestExcludeInvoicePaymentCompetenceClauseUsesStructuralLink` em `internal/handlers/invoice_payment_test.go` e `TestRelatoriosCompetenciaExcluiPagamentoFaturaDescricaoAlterada` em `internal/handlers/relatorios_invoice_payment_test.go`) para garantir o funcionamento correto com nomes/descrições alterados pelo usuário.
- **Relatórios:** Adicionado quarto card "Saldo Acumulado" no topo de `/relatorios`, reutilizando a mesma regra financeira já existente em `/lancamentos` (`projectedAccumulatedBalance`). A lógica foi extraída para funções package-level compartilhadas (`calcProjectedAccumulatedBalance`, `calcProjectedTransactionNetCashFlowBetween`, `calcProjectedRecurringNetCashFlowBetween`, `calcPaidNetCashFlowBetween`), sem duplicação de SQL e sem alteração do cálculo original.

### Alterado
- **Lançamentos (DS):** Alinhado background/base de `/lancamentos` com o padrão DS compartilhado usado em `/relatorios` e demais telas atualizadas.
- **Lançamentos (DS):** Rows de lançamentos e faturas em `/lancamentos` passaram a usar superfície neutra. Status continua indicado por ícones, valores e badges, não por fundo vermelho/amarelo dominante.
- **Categorias (DS):** Alinhados background, wrapper, formulários, rows, tabs e empty states de Configurações > Categorias com tokens e componentes DS atuais.
- **Form Lançamento (DS):** Tokenizados resíduos visuais não-`sheet-*` do Form Lançamento/FAB sheet. Sistema `sheet-form.css` (dependente de JS) mantido intacto para fase dedicada futura.
- **Form Lançamento (CSP):** Reduzido JavaScript inline do `form_lancamento.html`, extraindo bridges, helpers visuais e observabilidade para `window.ContaBaseFormLancamento` em `assets/js/form-lancamento.js`. (D.5.3.9)
- **Form Lançamento (CSP):** Nomeadas sources de `overlayDidOpen` em fluxos conhecidos do formulário, eliminando `source: "unknown"`. (D.5.3.9.c)
- **Form Lançamento (CSP):** Escopo dos inicializadores `form-lancamento.js` restrito por `event.detail.target`, reduzindo varreduras globais em swaps HTMX/OOB. (D.5.3.9.d)
- **Faturas (JS):** Extraídos os scripts inline da página de faturas para `assets/js/faturas.js`.
- **Faturas (CSP):** Mantidas as ações de modais de quitação e pagamento parcial por funções compatíveis com delegação via `data-onclick`.
- **Faturas (HTMX):** Adicionada inicialização idempotente e compatível com HTMX para os modais de fatura após swaps.
- **Faturas (Fluxo de Status):** Modificada a regra de transição de status para faturas pagas: faturas `OPEN` (Abertas) permanecem como `OPEN` mesmo quando pagas totalmente antecipadamente (continuando aptas a receber novos lançamentos até seu fechamento de ciclo), enquanto faturas `CLOSED` (Fechadas) mudam para `PAID` ao ter seu saldo pendente zerado.
- **Faturas (Segurança):** Adicionada trava otimista (*Optimistic Concurrency Control*) baseada no acumulado do saldo pago (`COALESCE(paid_amount, 0) = ?`) na query de atualização da fatura para impedir pagamentos duplicados ou maiores que o saldo pendente em requisições concorrentes.
- **Faturas (OOB / HTMX):** A atualização pós-pagamento agora é feita de forma totalmente dinâmica via HTMX, injetando o novo resumo e histórico de pagamentos na fatura e atualizando os saldos das contas e cards do Dashboard via swaps OOB (Out-of-Band) sem necessidade de reload.
- **Faturas/Cartões:** Removida a dependência de padrões textuais nas descrições (`LIKE 'Pagamento de Fatura - %'`) para identificar pagamentos de faturas nos relatórios e cockpit. A identificação agora é baseada na estrutura de dados do SQLite, verificando o relacionamento com registros ativos na tabela `invoice_payments` (usando `transaction_id`, `workspace_id` e `reversed_at IS NULL`), prevenindo erros caso o usuário altere a descrição do lançamento.
- **Dashboard/Relatórios/Notificações:** Atualizadas todas as queries que contabilizam e exibem receitas, despesas, médias e previsões de competência e caixa para utilizarem a nova cláusula de exclusão estrutural de pagamentos de faturas.
- **Dashboard (Layout):** Refinamento do layout de Grid e ordenação mobile do Dashboard usando as propriedades CSS `contents` e `order-*` do Tailwind. Garante que os cards de Caixa do mês, Previsão do mês e Próx. 7 dias apareçam logo no topo no mobile (imediatamente abaixo do Saldo disponível), enquanto preserva o comportamento de colunas independentes no desktop.
- **Dashboard (Ajuste Visual):** Equalização vertical dos 3 cards de cockpit do topo ("Caixa do mês", "Previsão do mês" e "Próx. 7 dias"). Títulos encurtados com suporte a truncamento no mobile e subtítulos padronizados para altura fixa de 2 linhas (`h-8`), forçando o início dos blocos de dados financeiros e saldo a ficarem alinhados na mesma linha horizontal.
- **Dashboard:** O painel "Resumo do Mês" agora reflete **caixa realizado**, contabilizando apenas entradas e saídas de transações marcadas como "pagas". Compras no cartão de crédito são ignoradas aqui (evitando dupla contagem), e faturas de cartão entram apenas pelos seus pagamentos reais.
- **Dashboard:** As listas de pendências "A Pagar" e "A Receber" agora exibem itens vencidos (atrasados) somados aos previstos para os próximos 7 dias.
- **Dashboard:** O totalizador "A Pagar" agora inclui faturas de cartão de crédito abertas/fechadas com saldo pendente (valor total menos amortizações em `invoice_payments`) sem gerar dupla contagem com compras individuais.
- **Dashboard/Relatórios:** Alinhada a política híbrida de conciliação financeira: fluxo de caixa para o Resumo do Mês (caixa realizado) e regime de competência por data de compra para o Relatório DRE e para os Limites de Gastos.
- **Limites de Gastos:** Os limites mensais por categoria agora são baseados em competência (data da compra) e passam a excluir transações de pagamentos de faturas de cartão de crédito (mesmo se categorizados), prevenindo duplicidade no consumo de limites.

### Corrigido
- **Form Lançamento (CSP):** Removidos bloqueadores pontuais de `unsafe-inline` em fallbacks, dead code, modais simples, caixinha e helpers visuais de `form_lancamento.html`. Core sensível (submit, categoria, origem, status_pagamento, recorrência) mantido inline por segurança. (D.5.3.9)
- **Faturas (CSP):** Removidos bloqueadores de `script-src 'unsafe-inline'` na página de faturas sem alterar regras financeiras, payloads ou handlers Go.
- **Recorrências (Refresh):** Corrigido o refresh pós-exclusão de recorrências e parcelamentos em série, garantindo atualização imediata da lista após sucesso do DELETE.
- **HTMX 2.x:** Removida dependência incorreta de `.then()` em `htmx.ajax()` no HTMX 2.x.
- **Recorrências:** Correção do status de recorrências não-cartão recém-criadas como Pago. A ocorrência atual fica como paga (`PAID`), mas as projeções futuras de recorrências não-cartão são criadas como pendentes (`PENDING`) por padrão, respeitando a regra do motor contábil (cartões de crédito continuam como exceção).
- **Recorrências:** O toggle de status (ação rápida pago/pendente) de um lançamento recorrente agora afeta unicamente a ocorrência selecionada, sem alterar o status padrão da série.
- **Recorrências:** Preservação do parâmetro `total_occurrences` da regra associada em edições amplas de série (`escopo=all`), e correção dos escopos de edição (`single`, `future`, `all`) e remoção física (delete) via HTMX/OOB.
- **Faturas (Visual):** Removidos os botões de ordenação duplicados e confusos ("Recentes" / "Cronologico") no bloco de resumo/meses de faturas. A ordenação é gerida apenas pelas abas no cabeçalho de lançamentos.
- **Faturas (HTMX/OOB):** A unificação do template de faturas sob `invoice-transactions` garante que todas as operações dinâmicas (excluir, mover fatura, editar e alterar status) atualizem as listas e resumos de forma limpa via out-of-band swaps, sem necessidade de F5.
- **Relatórios:** Correção em Gastos por Categoria de `/relatorios` para garantir que subcategorias não sumam da visualização quando houver lançamentos apenas em categorias filhas (preservando a árvore hierárquica completa).
- **Relatórios:** Implementada exclusão de pagamentos de faturas do regime de competência dos relatórios de forma totalmente estrutural (via `invoice_payments.transaction_id`), garantindo consistência mesmo com descrições customizadas.

### Removido
- **Lançamentos:** Removido `templates/components/transacao-detalhe.html`, template legado dark-only de edição inline de transação. Substituído por `form_lancamento.html` renderizado via `#bottom-sheet-container`.
- **Handlers:** Corrigido texto de log em `HandleTransacaoDetalhe`: "template detalhe error" → "template form-lancamento error" (refletia template errado).


### Corrigido
- **UI:** Ajustado o layout das tabs de contatos (`/contatos`) para dispositivos móveis: reduzida a fonte para `text-[11px] min-[375px]:text-xs`, o gap para `gap-1 sm:gap-2` e adicionada abreviação responsiva ("Fornec." no mobile < 375px e "Fornecedores" em telas maiores/desktop) para evitar que a aba de fornecedores seja espremida ou escape do container.
- **UI:** Corrigido o transbordamento e corte visual de valores monetários longos (ex: na casa dos milhões com sinal negativo) nos 4 cards de KPIs superiores em `/relatorios` no mobile. Adotado fallback seguro para grid de 1 coluna abaixo de 390px (`grid-cols-1 min-[390px]:grid-cols-2 sm:grid-cols-4 gap-3`), tipografia sintonizada (`text-[0.92rem] min-[390px]:text-base sm:text-xl xl:text-2xl`) com tracking reduzido (`tracking-[-0.03em]`), garantindo que nenhum valor financeiro seja truncado ou cortado por overflow.
- **UI:** Padronizado o cabeçalho contextual global em desktop e mobile: a barra de workspace exibe o nome da página atual à direita (ex: "Lançamentos", "Contas", "Relatórios") em ambos os breakpoints. O indicador `#page-indicator` (anteriormente `#mobile-page-indicator`) teve a classe `md:hidden` removida, unificando o comportamento. Cabeçalhos internos grandes redundantes removidos definitivamente de todas as páginas principais, sem HTML comentado residual.
- **UI:** Ajustado o refinamento visual da barra de seleção em lote de `/lancamentos` para tamanho legível (`text-xs`, checkbox `w-4 h-4`, padding `py-2`), mantendo o aspecto leve sem fundo forte, borda discreta (`border-zinc-200/25`, `rounded-lg`) e destaque lilás sutil apenas no modo ativo. Corrige o excesso da iteração anterior que havia reduzido demais o texto e elementos.
- **JS:** Corrigido o contador de itens selecionados em `/lancamentos` ao marcar/desmarcar checkboxes individuais. Causa raiz: em `bulk-select.js`, o handler `data-ignore-select` retornava antes do handler `data-tx-checkbox`, bloqueando o `toggleId()` e impedindo a atualização de `syncDOM()`. Movido o handler dos checkboxes para antes da guarda `data-ignore-select`.
- **UI:** Corrigida a regressão no cabeçalho mobile que impedia a atualização dinâmica do nome da página à direita do workspace atual durante navegações HTMX. A causa raiz era o elemento `#mobile-page-indicator` em `layout.html` estar envolto pela condicional `{{if .Title}}`, fazendo com que ele não fosse gerado no DOM caso a página inicial (como o Dashboard) não possuísse um título correspondente, impedindo atualizações futures via JavaScript. O wrapper condicional foi removido para garantir a presença permanente do elemento no DOM.
- **UI:** Ajustado o espaçamento inferior da linha de resumo compacto em `/lancamentos` (de `mb-3.5` para `mb-5`) para resolver a sobreposição visual com os seletores de lote e a lista de transações. O campo "Acumulado" na linha de resumo compacta também foi habilitado para exibição incondicional em dispositivos móveis, com suporte a quebras de linha responsivas (`flex-wrap`).
- **UI/HTMX:** Corrigida definitivamente a perda de foco no campo de pesquisa de `/contas` durante a digitação. A causa raiz era que o `<input>` de busca estava dentro do mesmo container (`#contas-list`) que o HTMX substituía via `outerHTML` a cada resposta, destruindo e recriando o elemento DOM com foco. A solução replica o padrão funcional de `/lancamentos`: o input de busca foi movido para um `<form id="contasFilters">` fora do alvo de swap, com `hx-target="#contas-list"` e `hx-select="#contas-list"` apontando apenas para a lista de resultados. Adicionados campos hidden `periodo` e `partial` no form para preservar o mês atual nas requisições parciais, e um campo hidden `aba` dentro de `#contas-list` para preservar a aba ativa (pagar/receber) durante buscas. Os botões de tab agora incluem `hx-include="#contasFilters"` para preservar o termo de busca ao trocar de aba.
- **UI/HTMX:** Corrigido o campo de pesquisa em `/contas` que disparava requisições HTMX agressivamente durante a digitação. Alterado o gatilho de `keyup delay:350ms` para `keyup changed delay:500ms`, ignorando teclas modificadoras e aumentando a janela de debounce para não interromper a digitação do usuário.
- **UI:** Padronizado o seletor de meses de `/relatorios` para usar o componente global `seletor_meses`, alinhando visualmente com `/lancamentos` e `/contas`. Removidos os controles próprios `<select>` de mês/ano em favor do componente compartilhado com rail horizontal de meses e botões anterior/próximo. Adicionados campos `MonthOptions`, `MonthSelectorHXGet`, etc. ao `RelatoriosData` e funções auxiliares `relatoriosMonthQuery`, `relatoriosURL` e `buildRelatoriosMonthOptions` no handler Go.
- **UI:** Corrigido o destaque ativo na navegação principal (desktop e mobile bottom nav) em carregamentos SSR puros (F5/hard reload) nas rotas `/lancamentos` e `/relatorios`. As comparações de string no template `layout.html` foram atualizadas de `"Lancamentos"`/`"Relatorios"` para as versões acentuadas `"Lançamentos"`/`"Relatórios"`, compatibilizando o layout com os títulos reais retornados pelos handlers Go.
- **UI/HTMX:** Corrigida a atualização do indicador mobile de página na barra de workspace durante navegação HTMX. Adicionado `data-page-title` nos wrappers principais de cada página e lógica JS no `htmx:afterSwap` para ler o atributo e atualizar o indicador, sem depender apenas do `.Title` do SSR inicial.
- **Backend:** Corrigida renderização da página `/lancamentos` em force reload — o `LancamentosData` não possuía o campo `ActiveWorkspaceName`, fazendo a barra de workspace não ser renderizada (ao contrário das páginas `/contas`, `/relatorios`, `/metas` e `/contatos` que já possuíam o campo). Adicionado `ActiveWorkspaceName` ao struct e populado via `queryWorkspaceName` em `buildLancamentosData`.
- **HTMX:** Unificados os templates de contas e cartões do Dashboard, substituindo a renderização inline estática pelos componentes `#dashboard-accounts` e `#dashboard-cards` no SSR inicial. Isso resolve um bug grave onde o HTMX descartava atualizações parciais (OOB) após ações do usuário porque os IDs alvo não existiam no DOM inicial.
- **HTMX:** Corrigida navegação mobile do botão "+" de "Minhas Contas" no Dashboard para `/configuracoes/contas`. O `HandleConfiguracoesSection` retorna fragmento sem `#main-content` em requisições HTMX (`configuracoes-contas-content`), e o `hx-select="#main-content"` causava extração vazia (tela em branco). Substituído por `hx-swap="innerHTML"` sem `hx-select`, alinhando ao padrão já usado pela navegação mobile da própria página de Configurações. Desktop preservado com `hx-select` pois `/configuracoes?secao=contas` retorna página completa com `#main-content`.
- **UI:** Correção da fase de otimização mobile dos cabeçalhos das páginas principais. Três causas raiz: (1) `assets/css/style.css` não foi regenerado após as alterações de template — as classes `hidden`, `md:flex` e `md:block` não existiam no CSS compilado; (2) as comparações de string no Mobile Page Indicator de `layout.html` usavam strings sem acento (`"Lancamentos"`, `"Relatorios"`) enquanto os handlers Go definem `.Title` com acentos (`"Lançamentos"`, `"Relatórios"`), fazendo o indicador mobile nunca aparecer; (3) o link do CSS não tinha query string de cache-busting, permitindo que navegadores servissem CSS stale. Adicionado `?v=3` ao link do stylesheet.

### Alterado
- **Doc/Ops:** Reformulada toda a documentação pública ([README.md](README.md), [SECURITY.md](SECURITY.md) e guias em [docs/](docs/)) para reposicionar o projeto de Alpha para a fase **Beta Controlada (Beta self-hosted)**, reforçando avisos de precaução com dados reais, obrigações de backup e de infraestrutura.
- **Doc/Ops:** Criado e estruturado o checklist interno de release e mapeamento de pendências para a fase Beta Controlada.
- **UI (Dashboard):** Restaurada a seção "Meus Cartões" para o formato visual premium clássico com blocos unificados (150px de altura), ambientação de glow colorido radial (`.blob-colored`) e o mesmo layout e hierarquia estrutural para todos os emissores. Adicionado override local de CSS no template para forçar texto preto de alto contraste nos badges com fundo amarelo brilhante (XP), garantindo a legibilidade do cartão no tema escuro sem introduzir discrepâncias estruturais ou estilização fragmentada.
- **UI (Dashboard):** Redesenhado o Dashboard como cockpit financeiro principal. Promovido o "Saldo Disponível" a hero com animação e movidos "Saldo Reservado" e "Saldo Real" para grade secundária com link para `/metas`. Adicionado grid de atalhos rápidos de navegação para Extrato, Obrigações, Reservas e Fechamento. Limitado os previews de limites e metas a 3 itens para escaneabilidade vertical. Compactadas as linhas de contas e redesenhados os cartões de crédito em formato de lista compacta com indicador inferior de limite sem quebrar os testes. Simplificado o texto de boas-vindas do cockpit, reduzido o tamanho e padding de badges de tipo de conta (abreviando "Conta Corrente" e "Investimento") e diferenciado visualmente as linhas de cartões com fundo gradiente, borda perceptível e maior espaçamento vertical.
- **UI:** Otimização visual e compactação da tela de Contas (`/contas`), adicionando uma seção dedicada de contexto ("Obrigações do período") e simplificando os resumos superiores em um grid de 2 colunas no mobile (com o terceiro card em largura total na linha inferior) e 3 colunas no desktop. Reduzido o padding, removido o hover com elevação visual, e substituídos os ícones com fundo circular colorido pesado por ícones discretos alinhados à direita do label. Aplicada tipografia adaptativa segura (`text-xs min-[375px]:text-sm sm:text-base md:text-lg`) para evitar quebra de valores monetários longos no mobile. Ajustado o espaçamento superior (`mt-5`) acima do título de contexto para melhor respiro visual. Corrigidos erros de ortografia em labels estáticos de "Inadimplência" e placeholders de "descrição".
- **UI:** Otimização visual e analítica da tela de Relatórios (`/relatorios`), adicionando uma seção dedicada de contexto ("Fechamento de [Mês]") e alterando as labels dos KPIs superiores para Rótulos Gerenciais ("Receitas do mês", "Despesas do mês" e "Resultado líquido"). Suavizados os ícones e removidos seus fundos coloridos operacionais circulares para conferir uma aparência de demonstrativo financeiro e fechamento consolidado. Corrigida a acentuação de rótulos estáticos no template (Competência, Distribuição, Composição, Tendência, mês) sem alterar a lógica ou regras do DRE.
- **UI:** Otimização de hierarquia visual na aba Caixinhas de `/metas`, reduzindo o peso visual do card "Saldo em Contas" (removido do grid de cards) para uma linha secundária inline discreta ("Saldo total em contas:") e organizando os cards protagonistas "Saldo Reservado" e "Saldo Disponível" em um grid flexível de duas colunas (`grid-cols-1 sm:grid-cols-2`), economizando espaço vertical e reduzindo redundância sem alterar regras ou cálculos.
- **UI:** Limpeza visual da tela `/lancamentos`, removendo os cards grandes de resumo financeiro (Entrada, Saída, Saldo, Acumulado) e substituindo por uma linha compacta de contexto operacional. Isso melhora a usabilidade móvel liberando altura útil na tela de extrato e reduz a redundância de dados que já pertencem ao Dashboard e Relatórios. Mantida compatibilidade HTMX OOB e a privacidade com `data-sensitive`.
- **UI:** Otimização responsiva dos cabeçalhos das páginas principais no mobile, ocultando o cabeçalho compacto de `/metas`, `/lancamentos`, `/contas`, `/relatorios` e `/contatos` em telas pequenas (mantidos visíveis no desktop com `hidden md:flex`/`hidden md:block`) e integrando um indicador discreto da página atual no lado direito da barra de workspace superior (ex: "Lançamentos", "Contas", "Relatórios") no mobile, maximizando a área de conteúdo útil de forma limpa. **Corrigido:** CSS não estava regenerado após alterações de template, comparações de string no Mobile Page Indicator não casavam com os títulos acentuados dos handlers (`"Lançamentos"` vs `"Lancamentos"`, `"Relatórios"` vs `"Relatorios"`), e link do CSS não tinha cache-busting.
- **UI:** Padronização visual e de design dos cabeçalhos das páginas principais (`/metas`, `/lancamentos`, `/contas`, `/relatorios`, `/contatos`), adicionando Eyebrow em caixa alta com peso semibold e títulos claros de forma compacta e consistente. Em `/relatorios`, o título foi corrigido para "Relatórios" com Eyebrow "Análise" (acentuado), mantendo a alteração de mês/ano nos controles à direita. Em `/lancamentos` e `/contas`, os novos cabeçalhos foram posicionados logo acima dos seletores de meses existentes.
- **UI:** Polimento visual, tipográfico e de usabilidade na tela de metas (`/metas`), unificando globalmente o botão "Mais" para gerenciar as ações de todos os cards de Caixinhas/Metas tanto no mobile quanto no desktop (removendo o grid antigo de 4 botões expostos no desktop e ocultando as ações de Aportar, Liberar, Editar e Lançamentos no dropdown multimodo). Aumentada a legibilidade de labels e valores monetários pequenos em todos os cards (Limites e Caixinhas) em mobile e desktop (ex: de `text-[10px]` para `text-xs` ou `text-[0.78rem] sm:text-xs`, com peso `font-semibold` e `whitespace-nowrap` para valores monetários). Corrigido bug de auto-fechamento do menu ao focar/digitar nos inputs no `metas-caixinhas.js`.
- **UI:** Polimento de usabilidade e acessibilidade no Dashboard. Aumentada a área de clique do botão de adicionar contas (`w-7 h-7` -> `w-10 h-10` no painel principal, e `w-8 h-8` -> `w-10 h-10` no componente de contas) e dos links "Ver todos", "Explorar" e "Ver histórico" (através de padding interno discreto e margens negativas de compensação). Corrigido o destino responsivo do botão "+" de contas por breakpoint: no mobile direciona para `/configuracoes/contas` e no desktop para `/configuracoes?secao=contas`. Removidos efeitos táteis falsos (`hover:-translate-y-0.5`) de cards estáticos não interativos nas listas A Pagar e A Receber. Limpeza de classes de ordenação e grid redundantes (`order-2 lg:order-none lg:col-span-1`) no componente do card de saldo real.
- **UI:** Polimento e melhoria de usabilidade responsiva na tela de Recibo (`/transacoes/{id}/recibo`). No mobile, o cabeçalho agora se empilha verticalmente alinhado à esquerda para evitar transbordamento horizontal. O container do recibo foi otimizado com margens (`0.5rem`) e paddings (`1.25rem`) reduzidos para maximizar a área de texto, e os botões de ação foram empilhados verticalmente com largura total para facilidade de toque sem quebras de layout.
- **UI:** Polimento de usabilidade e scroll interno determinístico no painel/bottom sheet de filtros avançados (`/lancamentos`), fixando o cabeçalho e rodapé de ações na viewport e permitindo rolagem isolada do conteúdo.
- **UI:** Remoção de truncamento (`truncate`) de valores monetários na página de Lançamentos e de Contas (`/contas`), adotando escala tipográfica fluida e adaptável para total legibilidade sem ellipsis, e impedindo a quebra de linha indesejada entre o símbolo de moeda "R$" e o número (via `whitespace-nowrap`).
- **UI:** Layout de cards de resumo em `/contas` com empilhamento vertical responsivo abaixo de 390px, passando a 3 colunas lado a lado a partir de 390px de largura de tela de forma segura no mobile.
- **UI:** Redesign visual da página de Lançamentos (`/lancamentos`) com foco em simplificação da interface mobile. O seletor de meses foi compactado de forma responsiva (adotado globalmente também para `/contas`). O campo de busca e o botão de filtros foram unificados em uma única linha no mobile. Os chips de filtro de Situação e Tipo foram movidos para o painel de Filtros Avançados, redesenhado como bottom sheet no mobile (com animação e cantos arredondados) e como modal no desktop. O card de saldo Acumulado foi ocultado responsivamente no mobile (`hidden md:block`) para focar no fluxo operacional do mês.
- **UI:** A barra de ações em lote (`bulk-action-bar`) foi reposicionada verticalmente no mobile (`bottom: calc(5rem + env(safe-area-inset-bottom, 0px))`) para não sobrepor a barra de navegação global.
- **Docs:** Organização da documentação interna de fases, classificando documentos em ativos, concluídos, históricos, substituídos e planos futuros.
- **Docs:** Auditoria e atualização de segurança da documentação pública, incluindo a correção de referências de serviços Docker Compose (`docker compose stop web` -> `contabase` no guia de resposta a incidentes) e alinhamento de customizações para o padrão `docker-compose.override.yml`.
- **Hygiene:** Cleanup seguro de resíduos de nomenclatura e classes visuais "*-conceito" nos arquivos CSS, templates HTML e documentação, sem alterações lógicas ou funcionais.
- **UI:** Páginas conceito CSP-compliant promovidas para URLs oficiais (`/`, `/lancamentos`, `/transacoes`, `/contatos`, `/metas`, `/contas`, `/relatorios`, `/faturas`, `/cartoes/faturas/*`, `/configuracoes`). Templates redesenhados sem Alpine, usando JS externo com `data-*` e event delegation.
- **UI:** Removidos banners "Preview" e sufixos "Conceito" dos títulos das páginas promovidas.
- **UI:** Links internos, formulários, tabs e navegação dos templates conceito corrigidos para apontar para URLs oficiais.
- **Fix:** `templates/components/lancamento-row.html` (legado com Alpine) conflitava com o `{{define "lancamento-row"}}` inline do `lancamentos.html` promovido. Como o Go `Parse` sobrescrevia silenciosamente, a versão Alpine do componente substituía a versão sem Alpine do template promovido, causando `ReferenceError: selectionMode is not defined` no console. Arquivo movido para `_legacy_backup/`. Testes atualizados.
- **Fix:** "Selecionar todos" do bulk-select em `/lancamentos` não funcionava com filtros aplicados. Causa: `htmx:afterSettle` após `outerHTML` swap referenciava elemento antigo (detached). Adicionado fallback document-level no handler.
- **Fix:** Checkboxes de seleção em lote visíveis o tempo todo em `/lancamentos`. Causa: arquivos CSS `*-conceito.css` não foram renomeados durante a promoção para nomes oficiais. Todos os 8 arquivos renomeados (`lancamentos-conceito.css` → `lancamentos.css`, etc). CSS `.bulk-checkbox { display: none; }` e `.bulk-mode .bulk-checkbox { display: inline-flex; }` agora carregam corretamente.
- **CSP (Fase C1):** Handlers inline `onclick`/`oninput` migrados para `data-*` e event delegation nos templates `modal_picker.html`, `modal_picker_list.html`, `contatos-conceito.html` e `lancamentos-conceito.html`. Adicionados `data-onclick-self` e `data-picker-select` ao `event-handlers.js`. Wrappers CSP-safe em `lancamentos-filters.js` (`filterLancamentosCategoriesInput`, `handleLancamentosCategorySelect`, `resetLancamentosFiltersFromForm`). Removido inline JS do picker de categoria (6 linhas) e do botão X do picker.
- **CSP (Fase C2):** Script inline do `form_meta.html` extraído para `assets/js/form-meta.js`. Lógica de `toggleMetaTab`, `selectPickerItem` específico do meta form e `month picker` movida para JS externo com inicialização via `htmx:afterSwap` e `data-open-tab`. Removidas 42 linhas de `<script>` inline do template.
- **CSP (Fase C3):** `lancamentos-conceito.html` já estava CSP-clean após Fase C1 — zero handlers inline restantes. Fase encerrada sem alterações.
- **CSP (Fase C4):** Handlers inline do `configuracoes_perfil.html` migrados para `data-*` delegation. Adicionado `window.revokeOtherSessions` ao `perfil-ui.js` (substitui `onclick` com `htmx.ajax` inline no botão "Sair dos outros dispositivos"). Botão Cancelar do sub-template de senha ganhou `id="cancelPasswordForm"` e perdeu `onclick` inline (handler agora gerenciado pelo `perfil-ui.js` existente).
- **Fix (Fase C4):** `perfil-ui.js` movido de `configuracoes_perfil.html` para `layout.html`. Script era descartado pelo `hx-select="#settings-dynamic-payload"` no fluxo desktop do sidebar de Configurações, causando falha silenciosa nos botões "Alterar senha", "Cancelar", "Sair dos outros dispositivos" e "Configurar 2FA" após navegação HTMX.
- **Fix (Fase C4 - TOTP):** Trigger `hx-trigger="load"` em `configuracoes-conceito.html` alterado de `hx-swap="innerHTML"` (default) para `hx-swap="outerHTML"`. Evita nesting de `<div id="settings-dynamic-payload">` duplicados que podia interferir na resolução de `hx-target="#totp-area"` pelo HTMX.
- **CSP (Fase C5 — Periféricos):** Removidos handlers inline de telas periféricas. Backdrops dos modais globais em `layout.html` (`global-confirm-modal`, `global-delete-scope-modal`) migrados de `onclick` para `data-onclick-self` (reutilizando funções existentes `cancelGlobalConfirm`/`cancelGlobalDelete`). `onclick="event.stopPropagation()"` em botão de item de fatura (`faturas.html`) substituído por `data-stop-propagation` (já suportado por `event-handlers.js`). Script inline do `recibo.html` (12 linhas, avatar fallback + delegação `print`) extraído para `assets/js/recibo.js`. `form_lancamento.html` mantido fora do escopo (Alpine + fluxos transacionais requerem fase própria).
- **Handlers:** `HandleListarTransacoes` e `renderLancamentosTableBodyFromRequest` configurados para renderizar templates conceito em todas as rotas (`/lancamentos`, `/transacoes`, `/lancamentos-conceito`).
- **Handlers:** `/faturas`, `/cartoes/faturas/*`, `/cartoes/{ID}/faturas` renderizando template conceito unificado `faturas-conceito-page`.
- **Handlers:** `HandleContasConceito` usando `/contas` como URL base para seletores de mês (em vez de `/contas-conceito`).
- **Hygiene:** Log messages dos handlers limpas (sufixo "conceito" removido de 17 `log.Printf` em 6 arquivos). Link CSS duplicado removido de `relatorios.html`. Whitespace trailing corrigido em `dashboard.html`.
- **UI (Dashboard):** Contraste reforçado no Light Theme — cards do Dashboard agora com fundo branco sólido, borda visível e `shadow-sm` para separação do fundo da página. Card "Saldo Real" elevado com `shadow-md` e hover. Seção "Cartões" com espaçamento vertical aumentado (`space-y-3`) e cards com `shadow-sm`. Barra de limite disponível redesenhada como faixa inferior integrada ao card (borda arredondada via `overflow-hidden`), substituindo a barra interna com separador.
- **UI (Dashboard — Polish):** Cores do "Saldo Real" ajustadas no Light Theme: verde `#009866` (positivo), vermelho `#E7000B` (negativo). Badges textuais redundantes ("Atrasado"/"Pendente"/"A receber") removidos da lista A Pagar/A Receber — o bullet colorido já comunica o status. Cabeçalho reorganizado: tabs com largura total, badge "+7 dias" e link "Ver histórico" movidos para linha abaixo, espaçamento aumentado entre resumo e registros.
- **UI (Bottom Nav):** Barra inferior mobile adaptada ao Light Theme (`bg-white/95`, borda `border-zinc-200/60`). Ícones inativos com mais contraste (`text-zinc-400`). Cor ativa preservada (indigo).
- **UI (Typography):** Tamanho base de fonte aumentado para `106.25%` (17px) no `<html>`, escalando proporcionalmente todas as unidades `rem` do Tailwind. Micro-labels do Dashboard (`text-[9px]` → `text-[10px]`, `text-[11px]` → `text-xs`) ajustados para melhor legibilidade. Headers de seção e links padronizados em `text-xs`.
- **Fix (Contatos):** Página `/contatos` quebrava ao acessar via HTMX com `range can't iterate over`. Causa: `{{define "contatos-list"}}` duplicado — o componente legado (`templates/components/contatos.html`, `{{range .}}` esperando slice) sobrescrevia a definição da página promovida (`templates/pages/contatos.html`, `{{range .Contatos}}` esperando struct). Definições conflitantes removidas do componente. `renderContatosList` atualizado para usar o template da página com `ContatosData`. Templates `contato-row`, `contato-row-form` e `contatos-options` preservados no componente.
- **UI (Header):** Adicionada faixa contextual de workspace abaixo do header, visível em desktop e mobile (32px altura). Exibe ícone de tipo (`building-2` violeta para business, `user` verde para personal) + nome truncado + tipo. Campo `ActiveWorkspaceName` adicionado a 6 data structs de página.

### Corrigido
- **SQLite WAL Consistency:** `database.Open()` now injects `_pragma=journal_mode(WAL)`, `_pragma=foreign_keys(1)`, `_pragma=synchronous(NORMAL)`, and `_pragma=busy_timeout(5000)` directly into the SQLite DSN via `normalizeSQLiteDSN()`. This ensures every connection opened by the `modernc.org/sqlite` driver operates in WAL mode with correct pragmas, eliminating the race condition where the server stays in DELETE mode and becomes blind to writes made by the admin CLI process.
- **Testes:** `TestHandleListarTransacoesRenderBranches` atualizado para templates conceito. `testMetasMutationTemplates` e `testBulkReserveTemplates` atualizados para incluir `metas-conceito-tabs` e `lancamentos-table-body-conceito`.
- **Metas:** Máscara monetária (`data-money-mask`) restaurada nos inputs de Aportar e Liberar das caixinhas no template conceito.
- **Metas:** `data-active-tab` adicionado ao container `#metas-conceito-tabs` para detecção da aba ativa pelo FAB após trocas HTMX.
- **Metas:** `renderMetasMutationOOB` atualizado para `metas-conceito-tabs`, garantindo que aporte/resgate atualizem a UI corretamente.
- **Metas:** `fab-controller.js` lê `data-active-tab` de `#metas-conceito-tabs` (fallback para `#metas-conteudo`).
- **Faturas (Pendente de Correção Funcional):** Implementada a estrutura visual inicial, incluindo ícones de categoria removidos dos registros de fatura, agrupadores de dia com gradiente, card de item abrindo edição ao clicar no corpo, botão "mover para próxima fatura" ("→") e suporte a contêineres OOB (`#invoice-summary` e `#invoice-transactions`). *Nota: Esta funcionalidade apresenta regressões conhecidas no comportamento dinâmico (exclusão/movimentação não remove visualmente itens sem F5, ordenação ancorada para baixo) e está bloqueada aguardando correção.*
- **Faturas:** Duplicação do bloco `invoice-summary` corrigida em `templates/pages/faturas.html` — versão nova/completa extraída para `{{define "invoice-summary"}}` como fonte única de verdade, eliminando swap para layout antigo `premium-card` durante ações HTMX OOB (pagar fatura, mover transação). SSR inicial e OOB usam o mesmo template.
- **Templates:** Diretório legado de backup de templates movido para área interna de documentação histórica, removendo 26 `{{define}}` blocks legados da árvore de templates parseáveis. Arquivos preservados como histórico.
- **UI:** Adicionado link de "Recibo" no `lancamento-row` desktop — ícone `receipt` entre editar e excluir, visibilidade condicionada a `CanGenerateReceipt` (workspace business). Acesso mobile será tratado futuramente no detalhe/form de lançamento (`form_lancamento.html`) durante fase de CSP hard.
- **Testes:** Templates de teste `testMetasMutationTemplates` e `testBulkReserveTemplates` atualizados para incluir definições dos novos templates conceito.

### Adicionado
- **Faturas:** tabela `invoice_payments` adicionada via migration para suportar histórico 1:N de pagamentos de faturas (Fase 1A da refatoração de regras de faturas/cartões).
- **Faturas:** funções de leitura puras para listar pagamentos ativos e calcular saldo pendente de faturas criadas, sem acoplamento à UI atual (Fase 1B da refatoração de faturas).
- **Faturas:** gravação de registro em `invoice_payments` ao pagar uma fatura, mantendo compatibilidade total com o comportamento atual de pagamento (Fase 2A da refatoração de faturas).
- **Faturas:** proteção contra pagamento duplicado de fatura via `RowsAffected()` explícito no UPDATE condicional, tratando rowsAffected=0 como 409 Conflict (Fase 2B da refatoração de faturas).
- **Faturas:** exibição do histórico de pagamentos, total pago e valor pendente na tela de fatura usando `invoice_payments` (Fase 3A da refatoração de faturas).
- **Faturas:** correção de nomenclatura `PendantAmount` → `PendingAmount` e compatibilidade visual para faturas PAID legadas sem `invoice_payments` com aviso discreto (Microfase de Consolidação pós-3A).
- **Docker:** introdução do instalador interativo legado para orientar configurações de permissionamento, deploy seguro e injeção automática de tokens (`CONTABASE_SETUP_TOKEN`).
- **Docker:** padronização da arquitetura Docker Compose, introduzindo `docker-compose.override.example.yml` nativo para customizações locais, e removendo a dependência do legado `compose.local.yaml`.
- **Setup:** inclusão de legenda explicativa sobre `CONTABASE_SETUP_TOKEN` (requisitos de tamanho, onde configurar e como desativar pós-setup).
- **Contas (UX):** adicionadas contas XP e PagBank ao catálogo visual.
- **Contas (UX):** adicionada extração automática de iniciais como emblema determinístico e fallback de cor automática vibrante para contas e instituições não mapeadas.
- **Admin CLI:** comando `repair-orphan-cards` para diagnóstico e reparo de cartões de crédito sem configuração interna.
- **Admin CLI:** comandos `users disable-2fa --email` e `users reset-password --email` para recuperação local de contas `ADMIN`, `MANAGER` e `USER`; o reset gera senha temporária com expiração e troca obrigatória no próximo login.
- **Admin:** ações no painel de usuários para desativar 2FA e revogar sessões de contas `ADMIN`, `MANAGER` e `USER`, com confirmação reforçada para alvo administrador.
- **Admin:** geração de senha temporária pelo painel de usuários, exibida uma única vez, com expiração de 1 hora e bloqueio de acesso ao app até a troca.

### Alterado
- **PWA/Mobile (Fase D8 — Trigger Real HTMX History):** identificado e corrigido o trigger real: `fab-controller.js` dinamicamente reconfigura o botão FAB via `updateFAB()` mas NÃO setava `hx-push-url="false"`, apesar do template original ter o atributo. Adicionado `button.setAttribute('hx-push-url', 'false')` em ambos os caminhos do `updateFAB()` (default e metas). `debug-perf.js` atualizado para: (a) classificar `history.pushState` com `state.contabaseOverlay` como `origin: 'overlay-sentinel'` (não 'htmx'), eliminando confusão visual; (b) logar `htmx:configRequest` com `triggerInfo` completo (tag, id, hx-get, hx-push-url, hx-target, ancestry de 5 pais). Diagnóstico permite identificar exatamente qual elemento real dispara cada request. Templates D7 já estavam corretos — o problema era o `fab-controller.js` dinâmico.
- **PWA/Mobile (Fase D7 — HTMX Overlay History):** auditoria e correção de todos os triggers de overlay para usar `hx-push-url="false"`. FAB (`fab.html`, `fab-default`, `fab-metas`, `fab-default-oob`, `fab-metas-oob`), picker de categoria (`form_lancamento.html`, `form_meta.html`), bottom sheet triggers (`dashboard.html`, `dashboard_conceito.html`, `contas.html`, `faturas.html`, `lancamento-row.html`, `metas.html`), e tabs de metas (`metas.html`) agora explicitamente desabilitam push de URL pelo HTMX. Tab switching de metas (`/metas?aba=limites`/`caixinhas`) já usa `hx-replace-url` — reforçado com `hx-push-url="false"`. Navegação real entre páginas (nav links, dashboard cards) mantém `hx-push-url="true"`. Elimina `history.pushState origin: htmx` indevido em ações de overlay.
- **PWA/Mobile (Fase D6 — Overlay Popstate Stability):** reescrita da lógica de sentinela para determinismo total. `overlayDidOpen()` não depende mais de `history.state.contabaseOverlay` — usa `_sentinelPushed` (in-memory) como guarda exclusiva, eliminando dessincronia com `replaceState` do HTMX. Sentinela `pushState` preserva estado do HTMX via `_mergeState()`. Popstate handler usa detecção DOM (`getTopOverlay()`) exclusivamente. Removida função `_syncSentinelState()`. Diagnóstico expandido com `lastPopstateDecision`. Fluxo correto: FAB → 1 pushState; picker sobre bottom sheet → 0 pushState extra; Back fecha picker; Back fecha bottom sheet; Back navega.
- **PWA/Mobile (Fase D5 — Sentinel Idempotência):** `overlayDidOpen()` agora é idempotente: sincroniza `_sentinelPushed` com `history.state.contabaseOverlay` antes de criar nova sentinela, impedindo pushState duplicados. Guarda de segurança: não cria sentinela se não há overlay aberto no DOM. `resetOverlayStack()` usa `replaceState` para limpar sentinela órfã do `history.state`. Diagnóstico expandido com `lastOpenSource`. Eliminadas rajadas de `history.pushState custom` ao abrir bottom sheet/pickers sobrepostos.
- **PWA/Mobile (Fase D4 — Sentinel/Normal Back):** correção crítica do popstate handler para não interferir na navegação Back normal entre páginas — quando nenhum overlay está aberto, o evento propaga livremente para o HTMX. Adicionado `_suppressOpen` flag e `overlaySuppressOpen()` para impedir sentinelas fantasmas durante HTMX history restore. `resetOverlayStack()` não chama mais `history.back()`. `contabaseInspectOverlays()` expandido com `currentStateIsOverlay`, `suppressOpen`, `lastAction`.
- **PWA/Mobile (Fase D3 — Overlay Contract Global):** contrato genérico de overlay via atributos `data-contabase-overlay`, `data-overlay-priority`, `data-overlay-close`, `data-overlay-close-method` nos elementos DOM. `getTopOverlay()` detecta overlays por atributos primeiro (ordenados por prioridade), com fallback para IDs legados. Modais e overlays migrados para atributos: `global-confirm-modal` (p220), `global-delete-scope-modal` (p219), `modalPickerBackdrop` (p120), `contatos-modal` (p120), `lancamentosFilterPanel` (p120), `formModalBackdrop` (p110), `bottom-sheet-container` (p10), `workspaceDrawer` (p5). `contabaseInspectOverlays()` now shows `attrOverlayCount`, `formModalOpen`, `closeStrategy`, `priority` por overlay. `contabaseInspectModals()` now inclui `formModal` e `contatosModal`. Delete scope modal Back-button funciona corretamente com prioridade 219.
- **Código (Refatoração):** consolidação da nomenclatura interna e de arquivos para a tela `/contas`, removendo as referências legadas a `contas_pagar_receber` para manter a codebase alinhada com a interface pública sem alterar comportamento.
- **Lançamentos & Faturas (UX):** `/lancamentos` remove o controle de ordenação da linha de badges/filtros principais, reposicionando-o para dentro do modal/sheet “Mais” sob seção própria sem tratá-lo como filtro ativo. O modal/sheet “Mais” foi corrigido para ficar centralizado no desktop e possuir altura máxima dinâmica de `max-h-[85dvh]` no mobile para evitar cortes no topo/rodapé do viewport com rolagem interna para conteúdo longo. O detalhe de faturas ajusta as classes do segmented/tab para ocupar 100% de largura no mobile de forma equilibrada com preenchimento correto e textos centralizados.
- **Setup/Seed:** setup inicial deixou de criar contas e cartões financeiros padrão em instalações reais; o Dashboard agora orienta o usuário a criar sua primeira conta e, opcionalmente, seu primeiro cartão manualmente.
- **Dashboard (UX):** refinamento visual do empty state/onboarding inicial do Dashboard sem contas/cartões — microcopy reescrita (foco em "Cadastre onde seu dinheiro está..." + texto auxiliar "Você pode adicionar cartões depois."), bordas tracejadas substituídas por bordas sólidas suaves, botão de ação "Criar primeira conta" mantido como CTA principal em hierarquia acima do secundário de cartão, altura dos botões elevada para toque confortável no mobile, e o FAB roxo de adicionar lançamento é ocultado enquanto o workspace estiver sem contas e cartões configurados para eliminar duplicidade visual com o CTA interno.
- **Dashboard (UX):** remoção do CTA secundário "Criar cartão de crédito" do card "Minhas Contas" no empty state/onboarding para eliminar a redundância visual com o CTA "Criar cartão" que já existia no card "Meus Cartões" — o card de Contas passa a focar exclusivamente em criar a primeira conta, e "Meus Cartões" se torna o único local do onboarding com CTA para cartão.
- **Dashboard (UX):** centralização do botão "Criar primeira conta" no empty state do card "Minhas Contas" via container flex, mantendo o botão em largura natural no desktop e ocupando a largura do card no mobile.
- **Contas (UX):** reformatação responsiva dos cards superiores "A pagar", "A receber" e "Inadimplência" da página `/contas` — empilhamento vertical no mobile (`grid-cols-1 sm:grid-cols-3`), labels com `truncate` e ícones `shrink-0`, valores com `whitespace-nowrap tabular-nums` e tipografia fluida (`text-base sm:text-xl`) para evitar que textos e valores fiquem espremidos ou saiam do card em telas estreitas.
- **Relatórios (UX):** compactação do header da página `/relatorios` para evitar colisão entre o título "Relatórios" e os dropdowns de mês/ano em telas estreitas — label "Analytics" oculta no mobile, gap reduzido (`gap-2 md:gap-3`), selects em `h-10` com padding compacto (`px-2.5 sm:px-3.5`) e `max-w` em cada um, e nomes de mês abreviados ("Jan", "Fev"...) consistentes com o resto do app.
- **Lançamentos (UX):** a lista de lançamentos em `/lancamentos` agora exibe os registros em **ordem cronológica crescente** dentro do mês selecionado — dia 01 no topo e fim do mês no final. O `LIMIT 200` foi **removido** da query mensal principal — em sistema financeiro, lançamentos do mês não devem ser ocultados silenciosamente. Paginação fica como melhoria futura com UX própria.
- **Contas (UX):** padronização visual dos ícones operacionais de status na aba "A Receber" de `/contas` para seguir o padrão global de `/lancamentos` (relógio âmbar para pendente e alerta vermelho para atrasado), preservando a estilização intacta de badges e valores.
- **Dashboard & Contas (UX):** redução das dimensões de badges de status ('Pendente', 'Atrasado', 'A receber') com padding e ícones mais delicados.
- **Contas (UX):** inclusão de botão/ícone de ação operacional na listagem de `/contas` para marcar lançamentos pendentes como pagos/recebidos, preservando a ação de edição padrão e o estado da aba ativa.
- **Dashboard (UX):** correção do alinhamento vertical das primeiras barras de progresso nos cards de 'Limites de Gastos' e 'Metas & Caixinhas' via correção de margem no topo.
- **Dashboard & Contas (UX):** introdução de badges/chips de status discretos ('Pendente', 'Atrasado', 'A receber') e com contraste aprimorado em light/dark theme para diferenciar visualmente lançamentos de contas a pagar e receber.
- **Dashboard & Contas (UX):** formatação de linha de apoio de vencimentos em formato estendido ('Vence em DD/MM' e 'Atrasado · venceu em DD/MM') para melhorar a legibilidade e leitura rápida de prazos.
- **Dashboard (UX):** padronização visual da lista de Contas a Pagar e Receber no Dashboard para usar o mesmo design system de cards premium da página de `/contas`, sem alterar queries financeiras.
- **Admin UX:** reformulação visual completa da tela de backups (`/admin/backups`) adotando o design system premium do app, incluindo card informativo de rotina automática e card de exportação com botão real em destaque.
- **Admin UX:** introdução de área de upload interativa com suporte a drag-and-drop e clique para seleção de arquivos `.db` via Alpine.js, fornecendo feedback em tempo real com o nome do arquivo anexado e ativando o botão destrutivo de importação apenas após a seleção do arquivo.
- **Interface (UX):** padronização visual dos emblemas e ícones de contas e cartões no Dashboard (seções "Minhas Contas" e "Meus Cartões") e Configurações via componente `financial-emblem` reutilizável, alinhando com o seletor do formulário de lançamentos.
- **Interface (UX):** introdução de ajuste dinâmico de fonte para emblemas de texto no formato quadrado com base na quantidade de caracteres (de 1 a 5 letras), melhorando a legibilidade de marcas como "INTER" e "CAIXA" e evitando quebras de linha ou estouros.
- **Docs:** reorganização e consolidação da documentação pública (`docs/`), centralizando configuração de ambiente, segurança de deploy e fluxo de disaster recovery, e eliminando ambiguidades e duplicações (ex: `deploy-security.md` integrado ao `deploy-checklist.md`, fatiamento do `docker.md`).
- **Docs:** esclarecimento do escopo real dos backups: export administrativo baixa somente SQLite `.db`, enquanto disaster recovery completo exige preservar `data/uploads/` e chaves do `.env.docker` separadamente.
- **Admin UX:** confirmação de ações sensíveis em alvo `ADMIN` no painel de usuários agora aparece em painel contextual por ação, mantendo a confirmação textual por e-mail sem exibir três campos iguais ao mesmo tempo.
- **Admin UX:** refinamento da microcopy do painel contextual de confirmação em administradores para esclarecer que o e-mail atua como controle de atrito contra cliques acidentais e auditoria, e não como proteção de segredo ou autenticação forte.
- **CSP/UI — F2.6-E1:** remoção do Alpine.js de 9 componentes simples (ajuda.html, login_2fa.html, modal_picker.html, setup.html, dashboard-balance.html, dashboard_conceito.html, configuracoes_admin_auditoria.html, configuracoes_admin_backups.html, notificacoes.html). Comportamentos substituídos por scripts JS vanilla (`ajuda-search.js`, `login-2fa.js`, `setup-page.js`, `dashboard-balance.js`, `backup-dropzone.js`, `notification-swipe.js`), `data-theme-toggle` existente e delegação de eventos em `modal-interceptor.js`. Correção de regressão na busca de `/ajuda` (listener `htmx:afterSettle`) e remoção de `onclick` inline do backdrop do picker modal em F2.6-E1.1.
- **CSP/UI — F2.6-E2:** remoção do Alpine.js do profile dropdown global (`layout.html`) e do dropdown "Mais ações" nos cards de limite (`metas.html`), substituídos por handler delegado genérico `dropdown.js` com suporte a `data-dropdown`, `data-dropdown-toggle`, `data-dropdown-panel`, `data-dropdown-chevron`. Dropdown da caixinha (`metas.html`) e linha de lançamentos (`lancamento-row.html`) mantidos com Alpine por dependência de modo/states do componente pai fora do escopo desta fase.
- **CSP/UI — F2.6-E2b:** migração do dropdown multi-modo das caixinhas em `metas.html` (menu/aporte/resgate) para JS vanilla `metas-caixinhas.js` com data-attributes `data-caixinha-dropdown`, `data-ck-toggle`, `data-ck-panel`, `data-ck-mode-panel`, `data-ck-mode`, `data-ck-close`. Máscara monetária nos forms de aporte/resgate passa a usar `data-money-mask` reutilizando `money-mask.js` existente. `metas.html` fica totalmente livre de Alpine.
- **CSP/UI — F2.6-E2c:** remoção do Alpine.js dos toggles visuais nas telas administrativas de usuários e workspaces. `configuracoes_admin_users.html`: toggle de edição (view ↔ form) migrado para `admin-user-card.js` com data-attributes `data-admin-user-card`, `data-admin-user-view`, `data-admin-user-form`, `data-admin-user-edit`, `data-admin-user-cancel`. Ações sensíveis de recuperação em ADMIN (reset 2FA, revogar sessão, senha temporária com confirmação por e-mail) mantidas com Alpine em escopo aninhado — serão tratadas em fase própria. `configuracoes_admin_workspaces.html`: toggle de tipo business no formulário de criação, toggle de edição nos cards e campos condicionais migrados para `admin-workspace.js` com data-attributes `data-admin-ws-create`, `data-admin-ws-card`, `data-admin-ws-view`, `data-admin-ws-form`, `data-admin-ws-type`, `data-admin-ws-business`. Máscaras CNPJ/telefone migradas de `@input` Alpine para `data-admin-mask` com listener delegado.
- **CSP/UI — F2.6-E3:** remoção completa do Alpine.js de `configuracoes_categorias.html`. Combobox de categoria pai (busca, filtro por tipo, seleção), tabs Despesas/Receitas (com sincronização do select de tipo), seções condicionais de grupo macro e input customizado migrados para `categorias-ui.js` com data-attributes `data-cat-root`, `data-cat-tab`, `data-cat-tab-panel`, `data-cat-type-select`, `data-cat-combobox`, `data-cat-combobox-toggle`, `data-cat-combobox-panel`, `data-cat-combobox-search`, `data-cat-combobox-option`, `data-cat-macro-section`, `data-cat-macro-select`, `data-cat-macro-custom`, `data-cat-sub-info`. Tela fica totalmente livre de Alpine e `unsafe-eval`.
- **CSP/UI — F2.6-E4-A.1:** remoção de Alpine residual vazio de `form_meta.html`. Os dois `x-data` sem valor nos `<form>` de limite e caixinha eram no-ops — sem estado, sem `x-show`, `x-model`, `@click` ou qualquer diretiva funcional. Comportamento das abas, picker de categoria e submit via HTMX continuam 100% vanilla (já usavam JS inline `toggleMetaTab` e `selectPickerItem`).
- **CSP/UI — F2.6-E4-B1:** infraestrutura vanilla para seleção em massa de `/lancamentos` — criado módulo `lancamentos-selection.js` com API pública `window.LancamentosSelection` (estado central `selectionMode`, `selectedIds` como Set, `toggleSelection`, `enterSelectionMode`, `exitSelectionMode`, `clearSelection`, `reset`, `syncUI`). Template `lancamentos.html` instrumentado com data-attributes de preparação (`data-selection-toggle-btn`, `data-selection-counter`, `data-selection-select-all`, `data-selection-select-all-label`, `data-selection-actions-bar`, `data-bulk-delete-btn`, `data-selection-delete-modal`, `data-selection-delete-cancel`, `data-selection-delete-confirm`, `data-selection-delete-choice`) e containers de hidden inputs (`id="bulk-paid-inputs"`, `bulk-pending-inputs`, `bulk-delete-inputs`, `bulk-delete-form`, `bulk-delete-modal`). Alpine permanece ativo em `/lancamentos` — módulo coexiste sem interferir nos eventos das rows. Script registrado em `layout.html`.
- **CSP/UI — F2.6-E4-B2:** migração de `lancamento-row.html` para JS vanilla com delegação de eventos em `#transactions-list`. Removidas todas as 10 diretivas Alpine das linhas (`x-on:touchstart/end/cancel/move`, `x-on:click`, `x-show`, `x-transition`, `x-on:change`, `:checked`). Adicionados data-attributes `data-tx-row="{{.ID}}"` e `data-row-action="{{.ID}}"`. Módulo `lancamentos-selection.js` expandido com `handleRowClick` (delegação de click → toggle ou deixa HTMX agir), `handleRowActionClick` (botão de descrição em selectionMode → toggle), `handleCheckboxChange`, long press mobile com timer de 500ms (`handleTouchStart`/`TouchMove`/`TouchEnd`), `syncCheckboxes()` (leitura do estado Alpine via `Alpine.$data`/`__x.$data`, sincronização bidirecional) e `handleToolbarSync` (requestAnimationFrame após clique em botão da toolbar para re-sincronizar checkboxes). `syncCheckboxes()` mostra/oculta checkboxes via classe `hidden` e atualiza `.checked` com base em `selectedIds`. Alpine mantido como fonte da verdade no `x-data` pai de `lancamentos.html` (toolbar, actions bar, hidden inputs e modal continuam com Alpine) — JS manipula Alpine state via `container.__x.$data` e `Alpine.$data()`.

### Removido
- **PWA/Mobile (Higienização Pós-D8):** removida função morta `window.closeTopOverlay()` em `overlay-stack.js` (nenhum chamador em JS, HTML ou docs); removidos handler ESC duplicado e click-outside duplicado do filtro "Mais" em `htmx-lifecycle.js` (cobertos por `modal-interceptor.js` Priority 5 e `onclick` inline respectivamente); tooltip dismissal e LEGACY_OVERLAYS preservados como safety net.
- **Setup/Seed:** removida a criação automática de contas e cartões financeiros padrão como `Conta Corrente`, `Conta Digital`, `Conta XP`, `Conta PagBank`, `Cartão Principal` e equivalentes empresariais.
- **Configuração:** remoção do template `.env.example` do fluxo público/exportado, mantendo apenas o `.env.docker.example` como padrão de deploy público.

### Corrigido
- **Modais Globais (UI — Crítico):** corrigido bug global que impedia botões Confirmar/Cancelar em modais de confirmação e exclusão (`global-confirm-modal`, `global-delete-scope-modal`). Causa raiz: `onclick="event.stopPropagation()"` no container interno dos modais interrompia o bubbling do clique até o `document`, impedindo que a delegação JS (`data-onclick` em `event-handlers.js`) detectasse e executasse os handlers `cancelGlobalConfirm`, `submitGlobalConfirm`, `cancelGlobalDelete` e `submitGlobalDelete`. O ESC continuava funcionando por usar listener global em `window`.
- **Lançamentos (UX):** corrigida atualização visual após exclusão recorrente com escopos amplos (`future`, `all`) em `/lancamentos`. Introduzida função central `deleteTransactionAndRefresh(txId, scope)` em `modals-global.js` que, para escopos amplos, envia o DELETE com `swap: 'none'` e, após sucesso, dispara refresh da lista reutilizando o mecanismo HTMX já configurado no form `#lancamentosFilters` (`htmx.trigger(form, 'change')`), preservando mês, ano, filtros, situação, ordenação e busca ativos. Substitui abordagem anterior com `htmx.ajax(GET, /lancamentos, {values})` que não serializava corretamente os campos do form como query string. Aplica-se ao fluxo de swipe/delete pelo modal global e à exclusão inline pelo formulário de edição (branch não-invoice).
- **Lançamentos (UX):** corrigida atualização visual após edição de recorrência com escopos amplos (`future`, `all`) em `/lancamentos`. Causa: `HandleAtualizarTransacao` com `scope != "single"` respondia via `respondRowAndCloseSheet`, que renderizava apenas uma linha + fechava sheet + OOB de resumo — outras ocorrências alteradas não atualizavam no DOM até refresh manual da página. Introduzida `respondBroadEditAndCloseSheet` que envia `HX-Reswap: "none"` + `HX-Trigger: "refreshLancamentosList"`, e listener JS em `modals-global.js` que dispara refresh da lista via `htmx.trigger(filtersForm, 'change')` preservando URL. Scope `single` mantém comportamento original (swap da linha individual).
- **Templates:** auditoria pós-renomeação — resolvido `{{define "configuracoes-sidebar"}}` órfão referenciado por 8 sub-páginas de configuração mas definido apenas no `_legacy_backup` (fora do glob de parse). Sidebar extraído do legacy e incorporado ao `configuracoes.html` ativo, restaurando navegação desktop nas seções Perfil, Contas, Cartões, Categorias e Admin. Nenhum outro define duplicado ou órfão encontrado.
- **Configurações (UX):** corrigido estado visual ativo do menu lateral desktop — item clicado não destacava após navegação HTMX. Causa provável: `classList.remove.apply` não funcionava de forma confiável com `DOMTokenList`; `data-onclick-tab` dependia de ordem de execução relativa ao HTMX. Corrigido com `forEach` explícito no `config-sidebar.js` + sincronização por URL (`DOMContentLoaded` + `htmx:afterSettle`), garantindo que o link ativo sempre reflita o pathname independentemente de como a navegação foi disparada.
- **Configurações (UX):** unificado design do menu lateral entre a página principal (`/configuracoes`) e as sub-páginas (Perfil, Categorias, Contas, Cartões, Admin). Template `configuracoes-sidebar` extraído do legacy usava design indigo antigo; reescrito com design violet atual (idêntico ao sidebar inline da página principal). `config-sidebar.js` atualizado para as classes violet. Adicionados `data-config-section` a todos os links de ambos os sidebars para sincronização JS consistente.
- **Configurações (UX):** corrigido 404 de imagem de perfil em `/configuracoes/perfil` — `queryProfile` não verificava existência do arquivo em disco antes de gerar a URL. Adicionado `os.Stat` no path `data/uploads/profile/`. Template de perfil alterado para condicionar `<img>` a `.Perfil.PhotoURL` (não `.Perfil.PhotoPath`), garantindo fallback para iniciais quando o arquivo não existe.
- **Contas (UX):** correção definitiva do fluxo de edição em `/contas` (A Pagar e A Receber) — causa raiz era herança de `hx-select` no HTMX 2.0.4: o container `#contas-pr-listas` precisa de `hx-select="#contas-pr-listas"` para o refresh parcial da lista (`refreshFinancials`, troca de filtros/mês), mas o atributo era herdado pelos botões de edição descendentes. Ao abrir a edição (`GET /transacoes/{id}`), o HTMX aplicava o `hx-select` herdado sobre a resposta do modal, e como o modal não contém `#contas-pr-listas`, o fragmento final ficava vazio e `#bottom-sheet-container` resultava em `children: 0` no `htmx:afterSwap`. Adicionado `hx-select="unset"` nos 4 botões de edição (card e lápis, em A Pagar e A Receber), padrão documentado em HTMX 2.x para limpar herança de `hx-select` sem afetar `hx-target`/`hx-swap`/`data-ignore-select`. Suporte adicional: os `<article>` das listas passam a expor `id="tx-{id}"` e `data-tx-id="{id}"` (alvo do `hx-target="#tx-{{.EditID}}"` do `form-lancamento`, evitando quebra silenciosa no salvamento); URL de edição simplificada de `/transacoes/{id}/editar` para `/transacoes/{id}` (mesma rota já usada por `/lancamentos` e que cai em `HandleDetalheTransacao`); botões do card e do lápis ganham `data-ignore-select`; e o `x-data="{ activeTab: 'pagar' }"` é movido para o próprio `#contas-pr-listas` com `x-init` para persistir a aba ativa via `localStorage` após swaps `outerHTML` do HTMX.
- **Dashboard (UX):** correção do desalinhamento vertical na primeira linha de progresso entre os cards de 'Limites de Gastos' e 'Metas & Caixinhas' via adoção de layout flexbox unificado para evitar o colapso de margens.
- **Interface (UX):** correção da microcopy e estilo visual dos modais de confirmação de status de pagamento/recebimento nas telas `/lancamentos` e `/contas`. As mudanças de status utilizam um modal neutro com o título customizado ("Confirmar pagamento", "Confirmar recebimento" ou "Confirmar alteração de status") e botão primário neutro, enquanto exclusões legítimas continuam usando a estilização destrutiva vermelha.
- **Interface (UX):** correção da visibilidade do menu de Contas (/contas) nos cabeçalhos desktop e mobile, tornando-o acessível e visível nativamente tanto para o workspace Personal quanto Business, eliminando a dependência de ocultação dinâmica por JS.
- **Interface (UX):** correção do lifecycle dos controles do header/topbar após navegação HTMX, centralizando a reidratação idempotente de Lucide, Alpine, privacidade, tooltips, abas e contexto de workspace sem duplicar listeners.
- **Backups:** correção do import administrativo para atualizar o handle de banco usado por autenticação/middlewares após o restore, evitando `sql: database is closed` e redirecionando para login após sucesso.
- **Interface (UX):** correção do estado inicial pré-selecionado do seletor de origem/destino do formulário de lançamentos e listagem de faturas, garantindo que as marcas textuais curtas (`ProviderMark`) com fundo colorido chapado (`emblem-wrap-solid`) sejam renderizadas corretamente antes de interações em JavaScript, com testes unitários para permutações de transferências com e sem marcas.
- **Interface (UX):** correção do layout inicial do Dashboard para carregar os emblemas textuais unificados de contas e cartões (como INTER, CAIXA, MP, NU, XP) no carregamento inicial, unificando a renderização sob componentes dedicados e eliminando ícones Lucide antigos e saltos visuais de layout nas atualizações OOB.
- **Instalador:** geração automática dos secrets obrigatórios (`CONTABASE_SETUP_TOKEN`, `AUTH_ENCRYPTION_KEY`, `SECURITY_MASTER_KEY`) sem exibir valores completos, preservando valores já preenchidos.
- **Instalador:** correção do modo “Domínio com HTTPS via proxy/tunnel/CDN” para orientar `TRUSTED_PROXIES`, headers `X-Forwarded-*`, URL final pública e revisão de `docker-compose.override.yml`.
- **Instalador:** correção dos logs para usar o service name `contabase` e remoção de escapes ANSI literais em mensagens de terminal.
- **Setup:** correção da restauração inicial por upload `.db` para validar corretamente CSRF em formulário `multipart/form-data`, mantendo `CONTABASE_SETUP_TOKEN` obrigatório e mensagem segura para recarregar `/setup`.
- **Setup:** correção da reabertura pós-restore bootstrap para usar rollback seguro, limpeza de WAL/SHM, permissões de escrita do banco restaurado, migrations de backups antigos compatíveis e logs técnicos seguros.
- **Migrations:** correção defensiva da migration 35 (`accounts_icon_and_wallet_type`) para restaurar backups legados com contas órfãs de workspace e tabelas financeiras referenciando `accounts`, normalizando fallbacks sem apagar saldos e validando `PRAGMA foreign_key_check` antes do commit.
- **Docs:** alinhamento final dos guias Docker/segurança e checklist ao fluxo legado de instalação/atualização, `docker-compose.override.yml` e domínio com HTTPS via proxy/tunnel/CDN.
- **Interface:** correção geral de acentuação em português (ex: "não", "configuração", "cartão", "exclusão") em labels de tela, placeholders de formulário e mensagens de erro/flash vindas do backend.
- **Metas (Limites):** correção do texto "Mais acoes" para "Mais ações" nos cards de Limites de Gastos e Caixinhas.
- **Metas (Limites):** corrigida regressão em que clicar no botão "Mais ações" do dropdown de Limites disparava o `hx-get` do card pai (`/metas/limite/historico`), abrindo o histórico indevidamente. Causa raiz: `dropdown.js` usava `stopPropagation` em listener delegado no `document` (bubble phase), ineficaz contra o handler de clique do HTMX no mesmo nível. Corrigido com listeners atrelados diretamente aos elementos `[data-dropdown-toggle]` e `[data-dropdown]`, seguindo o padrão já validado de `metas-caixinhas.js`.
- **Metas (Limites/Caixinhas):** corrigida regressão em que ações internas do dropdown ("Editar", "Ver lançamentos") disparavam também o `hx-get` do card pai, resultando em duas requisições concorrentes para `#bottom-sheet-container` — o histórico sobrescrevia o editor, e o botão Voltar falhava. **Causa raiz estrutural:** o `hx-get` do histórico estava no `<article>` pai que envolvia o dropdown, fazendo com que cliques em itens do dropdown borbulhassem até o trigger de histórico. **Correção:** movido `hx-get` de histórico do `<article>` para um `<div>` interno que contém apenas o corpo do card, deixando o dropdown como irmão (fora do trigger de histórico). `metas-caixinhas.js` ajustado para permitir propagação de cliques em elementos com `hx-get`/`hx-post` (antes bloqueava todos com `stopPropagation` incondicional).
- **Overlay Stack (Voltar):** adicionado safety timeout (800ms) para `_ownPopstateExpected` em `overlay-stack.js` — se `history.back()` programático não gerar o popstate esperado, o contador é resetado automaticamente, prevenindo que todos os eventos Voltar subsequentes sejam consumidos silenciosamente. Exposto `window._resetOverlaySentinel()` para limpeza externa do estado da sentinela.
- **Navegação HTMX (Voltar):** corrigida persistência de conteúdo órfão no `#bottom-sheet-container` entre páginas — ao navegar para nova página (swap de `#main-content`, `#settings-content` ou `#settings-dynamic-payload`), o conteúdo do bottom sheet é limpo e a sentinela resetada, evitando que `getTopOverlay()` detecte um overlay fantasma e consuma o primeiro Voltar sem efeito visível.
- **Debug (popstate):** `debug-perf.js` expandido com `activeElement`, `topOverlay`, `sentinelPushed`, `ownPopstateExpected`, `lastPopstateDecision` no log de popstate (flag `contabase_debug_nav`).
- **CSP (unsafe-eval):** confirmado que violações `unsafe-eval` em `/admin/usuarios` originam-se exclusivamente do Alpine mantido no bloco ADMIN recovery (`x-data`, `@click`, `x-show`). Pendência intencional documentada — migração em fase futura.
- **Categorias (Combobox):** corrigida regressão pós-F2.6-E3 em que o combobox de categoria pai em `/configuracoes/categorias` não abria após navegação HTMX. Causa raiz: `comboboxElements()` em `categorias-ui.js` não incluía a propriedade `container` no objeto retornado; `openCombobox` e demais helpers chamavam `state(cb.container)` com `undefined`, causando `TypeError` silencioso. Adicionado `container: container` ao retorno da função.
- **Lançamentos (Seleção em Massa — B2.1):** corrigida regressão pós-F2.6-E4-B2 em que checkboxes de seleção não funcionavam e filtros abriam editor indevidamente. **Causa raiz tripla:** (1) `htmx:afterSwap` em `lancamentos-selection.js` não tratava swaps do wrapper `#lancamentos-list-wrapper` (usados por filtros/busca/mês), deixando o novo `#transactions-list` sem delegação de eventos — cliques de checkbox e row não tinham handler. (2) `readSelectedIds()` e `readSelectionMode()` preferiam o estado Alpine (`container.__x.$data`), que após swap apontava para elemento detached ou estado transicional — `syncCheckboxes()` lia dados incorretos. (3) `toggleSelectionById()` escrevia Alpine como fonte primária, causando race condition. **Correção:** (1) `afterSwap` handler expandido para tratar `#lancamentos-list-wrapper` com full re-init (`container = null; init()`). (2) Invertida a hierarquia de estado — `state` JS é a fonte da verdade para `syncCheckboxes()`, `toggleSelectionById()`, e todos os handlers de row; Alpine é sincronizado como secundário via `pushToAlpine()`/`pullFromAlpine()`. (3) Adicionada verificação `container.isConnected` para evitar manipulação de elementos detached. (4) `container` é resetado em wrapper swaps para forçar re-attach de listeners.
- **Lançamentos (Seleção em Massa — Rollback B2/B2.1):** revertidas F2.6-E4-B2 e B2.1 por regressões persistentes em validação manual (checkboxes não funcionavam, filtros disparavam editor indevido, arquitetura híbrida row vanilla + pai Alpine instável). `lancamento-row.html` restaurado com todas as 10 diretivas Alpine (`x-on:*`, `x-show`, `x-transition`, `:checked`, `x-on:click`). `lancamentos-selection.js` reduzido ao estado B1 (API passiva, sem delegação de click/touch/change, sem re-init agressivo de wrapper). B1 preservada como infraestrutura (data attributes, script no layout, containers vazios) para futura re-tentativa.
- **Lançamentos (Filtros — Modal Indevido):** corrigido bug em que selecionar filtros de situação (Pago/Pendente/Vencido) abria indevidamente o modal "Recorrência detectada" ou editor. **Causa provável:** race condition no ciclo de vida HTMX + Alpine — após swap de `#lancamentos-list-wrapper`, o `Alpine.initTree()` no novo `#transactions-list` processava `x-show="bulkDeleteModalOpen"` em ordem que permitia breve visibilidade do modal de exclusão em série. **Correção:** adicionado handler `htmx:afterSwap` em `lancamentos-selection.js` para swaps de `#lancamentos-list-wrapper` que força `bulkDeleteModalOpen = false`, `selectionMode = false` e `selectedIds = []` no `__x.$data` Alpine recém-inicializado, como safety net.
- **Lançamentos (Filtros — POST /transacoes/bulk/delete Indevido):** corrigido bug crítico em que filtros de situação/tipo em `/lancamentos` disparavam indevidamente `POST /transacoes/bulk/delete`. **Causa raiz:** _race condition_ entre `Alpine.$nextTick` e o ciclo de swap HTMX — callbacks `$nextTick` do componente Alpine antigo podiam executar `requestSubmit()` no form de bulk delete após o swap do `#lancamentos-list-wrapper`, quando o estado `selectedIds` do componente antigo ainda estava populado mas o novo componente já estava sendo inicializado. O endpoint recebia a requisição indevida com target `#lancamentos-table-body`. **Correção (5 camadas defensivas):** (1) guards `selectedIds.length === 0` em `checkBulkDeleteSeries()` e `submitBulkDelete()` — retorno imediato se vazio; (2) `:disabled="selectedIds.length === 0"` no botão "Excluir Selecionados" com `disabled:opacity-50 disabled:cursor-not-allowed`; (3) _capture-phase_ submit listener no `document.body` que intercepta submits do `#bulk-delete-form` ANTES dos listeners bubbling do HTMX, verificando `selectedIds` no `__x.$data` e abortando via `stopPropagation()` quando vazio; (4) handler `htmx:beforeSwap` que zera `bulkDeleteModalOpen`/`selectionMode`/`selectedIds` no componente Alpine ANTES do swap do `#lancamentos-list-wrapper` + abort de requisições pendentes ao `#bulk-delete-form`; (5) handler `htmx:afterSwap` existente reforçado com reset Alpine pós-swap. Server-side já protege com `400 Bad Request` para `len(ids) == 0`. **Arquivos:** `templates/pages/lancamentos.html` (Alpine guards + :disabled), `assets/js/lancamentos-selection.js` (capture guard + beforeSwap + afterSwap). **Preserva:** seleção múltipla, exclusão real, opções `selected_only`/`with_future`, confirmação de recorrência, filtros/busca/mês/ordenação. Bug pré-existente e independente do rollback B2/B2.1.
- **Lançamentos (Filtros — Overlay Sentinela Fantasma):** corrigido bug em que filtros de situação/tipo/ordenação em `/lancamentos` geravam indevidamente `history.pushState origin: overlay-sentinel` sem abertura explícita de modal/bottom sheet. **Causa raiz (hipótese principal):** o painel "Mais" (`#lancamentosFilterPanel`), quando aberto, permanecia com `hidden` removido durante swaps HTMX de filtro — o `data-contabase-overlay` + `data-overlay-close-method="hidden"` fazia `_isVisible()` retornar `true` para o painel, mantendo a sentinela de overlay ativa mesmo após `replaceState` do HTMX. **Causa secundária defensiva:** conteúdo órfão no `#bottom-sheet-container` de operações anteriores podia ser detectado como overlay aberto. **Correção (4 camadas):** (1) `lancamentos-filters.js` — handler `change` do `document` e `selectLancamentosFilterCategory()` fecham painel "Mais" + chamam `overlayDidClose()` antes de syncar chips; (2) `lancamentos-selection.js` — `htmx:beforeSwap` limpa `#bottom-sheet-container` e reseta sentinela via `_resetOverlaySentinel()` antes de swaps do `#lancamentos-list-wrapper`; (3) `overlay-stack.js` — `_isVisible()` para método `hidden` agora também verifica `getComputedStyle(el).display !== 'none'` para evitar falsos positivos de elementos Alpine `x-show` (display:none); (4) instrumentação debug em `overlayDidOpen()` e `htmx:afterSwap` sob flag `contabase_debug_nav` para diagnóstico de overlays fantasmas. **Arquivos:** `assets/js/lancamentos-filters.js`, `assets/js/lancamentos-selection.js`, `assets/js/overlay-stack.js`. **Preserva:** fluxo normal de abertura/fechamento do painel "Mais", sentinelas legítimas, navegação Voltar, todos os overlays do sistema.
- **Lançamentos (Filtros — Modal Bulk Delete Persistente):** corrigido bug em que o modal "Recorrência detectada" / bulk delete permanecia aberto visualmente após uso de filtros em `/lancamentos`, mesmo sem POST indevido e sem overlay-sentinel no log. **Causa raiz definitiva:** `#bulk-delete-modal` dependia exclusivamente de `x-show` (`display:none` aplicado por Alpine no próximo tick) e `x-cloak` (`[x-cloak] { display: none !important }`) para ficar oculto. Durante swap HTMX de `#lancamentos-list-wrapper`, Alpine remove `x-cloak` **antes** de processar `x-show`, deixando o elemento visível via classe `flex` na janela entre os dois passos. **Correção definitiva (minimal):** adicionado `style="display: none;"` inline no `<div id="bulk-delete-modal">` — o modal começa oculto por padrão (antes de qualquer Alpine init), `x-cloak` serve como reforço `!important`, e Alpine `x-show` remove o `style.display` inline quando `bulkDeleteModalOpen=true`, abrindo legitimamente. **Correção complementar defensiva:** função `window.resetLancamentosBulkState()` com reset em 3 níveis (Alpine `__x.$data` + DOM `style.display` + limpeza de inputs/abort) chamada no `change` handler de filtros, `htmx:beforeSwap` e `htmx:afterSwap`. **Arquivos:** `templates/pages/lancamentos.html` (1 atributo: `style="display: none;"`), `assets/js/lancamentos-selection.js` (`resetLancamentosBulkState` + chamadas), `assets/js/lancamentos-filters.js` (chamada no change + selectLancamentosFilterCategory). **Preserva:** abertura legítima do modal (Alpine remove `style.display` inline), exclusão em massa real, confirmação de recorrência. **`unsafe-eval`:** permanece esperado por Alpine em `/lancamentos` (documentado). **Log confirmado:** zero `POST /transacoes/bulk/delete` e zero `overlay-sentinel` durante filtros.
- **CSP/UI — F2.6-E4 Higienização:** limpeza pós-tentativa de migração Alpine em `/lancamentos`. Removido código ponte B1 morto de `lancamentos-selection.js` (127 linhas: `LancamentosSelection` API, `syncUI()`, `state` JS paralelo, `init()` — nenhum caller externo). Removidos 10 `data-selection-*` attributes órfãos de `lancamentos.html` (criados para B1, Alpine não os usa). Encurtados comentários com referências a códigos de fase em `lancamentos-filters.js`. Mantidas correções comprovadas: `resetLancamentosBulkState()`, capture-phase submit guard, `htmx:beforeSwap`/`afterSwap` handlers, `style="display: none;"` no modal, fechamento do painel "Mais", `_isVisible()` melhorado. **Decisão:** Alpine permanece em `/lancamentos` (rows + toolbar + modal) — remoção requer migração completa toolbar+rows+modal juntas. CSP hard pendente. **Arquivos:** `assets/js/lancamentos-selection.js` (-127 linhas), `templates/pages/lancamentos.html` (-10 atributos), `assets/js/lancamentos-filters.js` (-6 linhas comentário). **Saldo:** -134 linhas net.
- **CSP/UI — F2.6-E4b Admin Recovery:** remoção do Alpine.js do bloco ADMIN recovery em `/configuracoes/admin/users`. As 15 diretivas Alpine (`x-data`, 7 `x-show`, `x-cloak`, 6 `@click`) que controlavam o toggle de `recoveryAction` (senha temporária, revogar sessões, desativar 2FA) foram substituídas por data attributes (`data-admin-recovery-root`, `data-admin-recovery-action`, `data-admin-recovery-panel`, `data-admin-recovery-info`, `data-admin-recovery-form`, `data-admin-recovery-cancel`) + módulo `admin-recovery.js` (~60 linhas) com event delegation + ESC key + `htmx:afterSwap`. Forms, endpoints, parâmetros (`user_id`, `confirm_email`), validação server-side de e-mail, `hx-confirm`, CSRF e segurança inalterados. Bloco não-admin (USER/MANAGER) já era Alpine-free — intocado. **Arquivos:** `templates/pages/configuracoes_admin_users.html` (-15 diretivas Alpine, +6 data attributes), `assets/js/admin-recovery.js` (novo), `templates/layout.html` (+1 script include), `internal/handlers/configuracoes_admin_users_rbac_test.go` (~3 linhas atualizadas). **Alpine restante:** `/lancamentos`, `lancamento-row.html`, `form_lancamento.html`.
- **CSP/InIine — Fase I2 (Handlers Triviais — Parcial):** removidos 2 `onclick` inline triviais de `contas.html` (`event.stopPropagation()` em botões de status → `data-stop-propagation`). Handler em `event-handlers.js` anexa listener `stopPropagation` diretamente a cada elemento com reidratação `htmx:afterSwap`. **Contatos e perfil mantidos com inline `onclick`** — tentativas com `data-onclick-ev`, `data-contatos-backdrop` e `data-password-form-cancel` causaram regressões, revertidas. **Correção funcional em contatos:** `closeContatosModal` removida guarda `event.target.id !== 'contatos-modal'` que quebrava botão X (chamado sem evento via `data-onclick`); X button migrado para `onclick="closeContatosModal(event)"` com `stopPropagation` para evitar GET `/transacoes/nova` indevido (clique caía no FAB por trás após `display:none`). Contatos e perfil congelados com inline explícito para fase futura. **Arquivos:** `templates/pages/contas.html` (-2 onclicks), `templates/pages/contatos.html` (-1 data-onclick, +1 onclick), `assets/js/event-handlers.js` (+16 linhas), `assets/js/contatos-modal.js` (-1 guarda, +1 stopPropagation), `internal/handlers/contas_test.go` (-1 assert).
- **Overlay Stack (Falso Positivo):** corrigido bug em que `global-confirm-modal` (e `global-delete-scope-modal`) eram detectados como overlay aberto por `_isVisible()` mesmo invisíveis. **Causa raiz:** `_isVisible` para método `'display'` só verificava `el.style.display !== 'none'`, ignorando a classe CSS `hidden` (Tailwind `display: none`) presente no estado inicial do modal — antes de qualquer abertura, `style.display` era `""` (string vazia), e `"" !== 'none'` era `true`. **Correção:** adicionada verificação de `getComputedStyle(el).display` como segunda guarda, mesmo padrão já usado no método `'hidden'`. Agora um modal com `class="hidden"` mas sem `style.display` inline é corretamente tratado como invisível. `contabaseInspectOverlays()` não reporta mais `global-confirm-modal` como topOverlay falso. **Arquivos:** `assets/js/overlay-stack.js` (~3 linhas alteradas).
- **Relatórios:** correção do mês de "Março" (anteriormente "Marco") na listagem e na DRE.
- **Cartões:** tratamento de cartões de crédito órfãos/sem configuração interna (erro 422 amigável no formulário de lançamento).
- **Cartões:** filtro de cartões órfãos removido do seletor de contas no formulário de novo lançamento.
- **Cartões:** atualização de configuração de cartão agora detecta e reporta ausência de configuração interna.
- **Lançamentos:** correção de consulta quebrada na listagem de faturas virtuais futuras.

### Segurança
- **Cookies:** padronização dos cookies de sessão, pré-2FA e CSRF para o prefixo `contabase_*`, eliminando referências legadas ao nome antigo; sessões antigas exigem novo login após a atualização.
- **Autenticação:** adição de bloqueio temporário persistente para tentativas repetidas de login e 2FA, reforçando a proteção local contra força bruta sem expor detalhes de contas.
- **Autenticação:** remoção do bypass web de 2FA por variável de ambiente; recuperação de TOTP agora exige ADMIN autenticado ou acesso local ao Admin CLI, revoga sessões/pré-auth e não altera senha, RBAC ou dados financeiros.
- **Exportações:** mitigação de segurança contra injeção de fórmulas (CSV Injection) nas exportações de relatórios, adicionando prefixos de escape seguros em campos textuais inseridos por usuários.
- **Cache:** Adição de headers anti-cache (`Cache-Control: no-store, no-cache`, `Pragma: no-cache`, `Expires: 0`) nas rotas autenticadas e parciais HTMX para reduzir a persistência indevida de dados financeiros no navegador ou proxies locais.
- **Setup:** aviso autenticado para administradores quando `CONTABASE_SETUP_TOKEN` ainda estiver configurado após o setup inicial, sem exibir ou registrar o valor do token.
- **Recuperação de acesso:** substituição do reset manual de senha por senha temporária de alta entropia, com `must_change_password`, expiração, revogação de sessões/pré-auth/lockouts e auditoria sem registrar a senha.
- **Configuração:** documentação de ambiente (`.env.docker.example`) atualizada para exigir e instruir o uso da variável `CONTABASE_SETUP_TOKEN`.
- **Bootstrap:** reforço de proteção para setup inicial e fluxos críticos de restauração/importação, reduzindo risco de tomada de instância recém-criada antes da configuração pelo operador.
- **Docker:** Hardening no runtime para que o processo principal da aplicação web rode como usuário não-root (UID 1000), mitigando riscos de RCE.
- **HTMX History Cache (F2.1 — revisado):** configurado `<meta name="htmx-config">` com `historyCacheSize=0` e `refreshOnHistoryMiss=true`. Com `historyCacheSize=0`, o HTMX remove qualquer cache existente em `localStorage['htmx-history-cache']` e não grava novos snapshots — sem prejudicar a navegação `hx-push-url` (URLs continuam mudando). `refreshOnHistoryMiss=true` garante que Back/Forward funcione via re-request ao servidor. Limpeza redundante (`localStorage.removeItem`) no carregamento de página como safety net. `debug-perf.js` atualizado para reportar config HTMX (`historyEnabled`, `historyCacheSize`, `refreshOnHistoryMiss`) em `contabaseInspectHistory()`.
- **Logout Storage Cleanup (F2.2):** logout via HTMX agora emite evento `contabase:logout` que remove `htmx-history-cache` do `localStorage` e limpa `sessionStorage`, preservando preferências não sensíveis do usuário (tema, PWA banner, debug flags).
- **Upload Cache (F2.4):** corrigida política de cache insegura em `serveUploadedImage` (`public, max-age=86400` → `no-store`). O `withAuth` já aplica `no-store` em rotas autenticadas, mas `serveUploadedImage` sobrescrevia com cache público, expondo logos de workspace autenticados via cache do navegador/proxy. Testes expandidos para verificar `Cache-Control: no-store` em uploads autenticados diretamente via `withAuth`.
- **bfcache Session Revalidation (F2.5):** adicionado endpoint leve `GET /session/check` (204 se autenticado, 303 se não) com `Cache-Control: no-store` via `withAuth`. O listener de `pageshow` em `htmx-lifecycle.js` agora revalida a sessão após restauração do bfcache: se `/session/check` não retornar 204, redireciona para `/login` — prevenindo exibição de dados financeiros após logout em outra aba ou expiração de sessão. Fallback seguro: falha de rede NÃO força logout (evita redirect loop se servidor estiver down).
- **PWA Overlay Stack (Fases D3-D8):** stack de overlays com prioridades e contrato genérico via `data-contabase-overlay`. Botão Voltar fecha modais/sheets/pickers antes de navegar entre páginas. Overlays e pickers usam `hx-push-url="false"` para não inflar histórico do navegador. Sentinelas de histórico preservam estado HTMX e garantem idempotência do `pushState`. Limpeza de overlays em bfcache e HTMX history restore.
- **Static Assets Cache-Control (F2.3):** adicionado `Cache-Control: public, max-age=3600, must-revalidate` ao `FileServer` de `/assets/`. TTL curto (1 hora) + `must-revalidate` por segurança sem hash de conteúdo nos nomes dos arquivos. Sem `immutable` nesta fase. Testes cobrem JS, CSS, arquivo inexistente e prevenção de path traversal.
- **CSP F2.6-B — Scripts Inline Simples para JS Externo:** movidos scripts inline simples de `layout.html` e `configuracoes_perfil.html` para arquivos JS externos: `theme-init.js` (detecção de tema no `<head>`, síncrono, antes do CSS para evitar FOUC), `theme-toggle.js` (lógica completa de toggle de tema com persistência `localStorage` e listener delegado `[data-theme-toggle]`), `perfil-ui.js` (toggle de formulário de senha com reidratação após swaps HTMX em `#passwordFormArea`/`#main-content`), e `htmx-lifecycle.js` (limpeza residual de `htmx-history-cache`). Nenhum comportamento funcional alterado. Reduz a dependência de `script-src 'unsafe-inline'` na CSP.

- **CSP F2.6-C — Handlers Inline Simples via Delegação JS (pré-commit local):** movidos 4 handlers inline (`onclick`) de botões dos modais globais para `data-onclick` via delegação JS existente em `event-handlers.js`. Botões migrados: cancelar/confirmar do modal global confirm, e cancelar/confirmar exclusão do modal delete scope. Adicionada função `window.cancelGlobalDelete()` em `modals-global.js`. Handlers complexos (backdrop `event.target===this`, `event.stopPropagation()`, handlers com template Go/`this`/parâmetros) mantidos inline para fase futura. Reduz a dependência de `script-src 'unsafe-inline'` na CSP.
- **CSP F2.6-D — HTMX `allowEval:false`:** configurado `htmx.config.allowEval = false` via `<meta name="htmx-config">` em `layout.html`, preservando `historyCacheSize=0` e `refreshOnHistoryMiss=true`. 6 scripts inline em fragmentos HTMX auditados (zero `eval`, zero `new Function`, zero `hx-on:*`, zero `hx-vals='js:'`). `debug-perf.js` atualizado para reportar `allowEval` em `contabaseInspectHistory()`. Navegação HTMX, forms, bottom sheets, pickers e overlays continuam funcionais via `allowScriptTags:true` (padrão) — scripts em fragmentos são inseridos no DOM e executados pelo navegador sem usar eval. `unsafe-eval` por Alpine permanece como pendência controlada (F2.6-E).
- **CSP F2.6-E1 — Alpine Inline Batch Inicial:** removidas 4 ocorrências de `x-data`/`x-text`/`@click`/`:class` de componentes simples: footer year (substituído por JS externo `footer-year.js`), role label (computado no Go template `layout.html`), sidebar active de configurações (Go template `{{if eq .Section}}` + JS `setActiveConfigSection()` em `config-sidebar.js`), e theme selector (delegação `data-onclick-tab="applyTheme"` + estado ativo dos botões via JS em `theme-toggle.js`). Reduz superfície Alpine inline sem trocar `alpine.min.js` nem alterar CSP headers.
- **CSP F2.6-E1-b1 — Alpine Inline Tabs:** removido Alpine inline de 3 grupos de tabs: dashboard (`dashboard.html` e `dashboard_conceito.html`) e contas (`contas.html`). `x-data`/`x-init`/`$watch` substituídos por módulo `tabs.js` genérico com `data-tab-group`/`data-tab-panel` e delegação `data-onclick-ev="switchTab"`. Persistência localStorage (`contas_activeTab`) mantida via `data-tab-persist`. Setup tabs deixados para fase futura (múltiplos `:class` em elementos filhos + estado extra `selectedBackupFile`).
- **CSP F2.6-E1-b2 — Alpine Inline Show-More:** removido Alpine inline de 3 componentes show-more: `dashboard-cards.html`, `dashboard_conceito.html` e `faturas.html`. `x-data`/`x-show`/`x-transition`/`@click`/`x-text` substituídos por módulo `show-more.js` com `data-show-more-group`/`data-show-more-item` e delegação `data-onclick-ev="toggleShowMore"`. Suporta dois padrões: toggle bidirecional (cards) e one-way expand (faturas).
- **CSP F2.6-E1-b3a — Alpine Inline Config Selects:** removido Alpine inline de 3 selects simples de configuração: provider select em `configuracoes_contas.html` e `configuracoes_cartoes.html`, e category parent select em `configuracoes_components.html`. `x-data`/`x-model`/`x-show`/`x-bind:disabled`/`x-bind:class`/`x-cloak` substituídos por módulo `config-selects.js` com `data-provider-select`/`data-parent-select` e bind direto de evento `change`. Custom fields condicionais e estados disabled preservados via JS externo. Correção de regressão: `hidden` movido de atributo HTML para classe CSS (`class="hidden"`) para compatibilidade com `classList`.
- **CSP F2.6-E1-b3b — Alpine Inline Money Mask (Configuração):** removido `x-on:input="maskMoneyRealTime($event)"` de 4 inputs monetários de configuração: `initial_balance` (criar conta), `credit_limit` (criar cartão), `balance` (editar conta), `credit_limit` (editar cartão). Substituído por `data-money-mask` com módulo `money-mask.js` (8 linhas) usando event delegation no `document`. Reutiliza `window.maskMoneyRealTime` de `core-utils.js`. 6 ocorrências em fluxos financeiros críticos (`metas.html`, `form_meta.html`, `form_lancamento.html`) mantidas com Alpine inline para fase futura, por exigirem validação mais rigorosa de parsing server-side.
- **CSP F2.6-E1-b3c — Alpine Inline Money Mask (Metas/Limites):** removido `x-on:input="maskMoneyRealTime($event)"` de 3 inputs monetários em `form_meta.html`: `max_amount_monthly`, `target_amount` e `monthly_recharge`. Substituído por `data-money-mask`. Aporte/resgate em `metas.html` e lançamento em `form_lancamento.html` mantidos para fases futuras (risco alto).
- **CSP F2.6-E1-b3c (correção) — FAB contexto de aba em Metas + máscara de rentabilidade:** corrigido bug em que o FAB de Metas perdia o contexto da aba ativa após OOB swaps HTMX — adicionado `data-active-tab` ao `#metas-conteudo` e `fab-controller.js` agora lê o atributo DOM como fonte primária, eliminando dependência de timing da URL. Adicionado `data-percent-mask` (módulo `percent-mask.js`) ao campo `monthly_yield_rate` em `form_meta.html`, normalizando entrada percentual (remove não numéricos, ponto → vírgula, máx 2 casas decimais, `setCustomValidity` no input + `reportValidity` no blur para feedback discreto).
- **Fix (Configurações):** Unificação do layout de Configurações. Hub page (`configuracoes.html`) agora usa o mesmo layout SaaS split (sidebar define + premium card) que as páginas de seção, eliminando divergência visual entre HTMX e URL direta. Sidebar inline duplicada removida — único `{{define "configuracoes-sidebar"}}` ativo. Conteúdo da seção default renderizado server-side (sem auto-load HTMX), eliminando flash de conteúdo vazio. Hub page e section pages agora produzem DOM idêntico.
- **Fix (Workspace logos):** Adicionada validação de existência de arquivo para logos de workspace em `queryAdminWorkspaces` (`validateWorkspaceLogoFile`). Logos com arquivo físico ausente não renderizam `<img>`, seguindo o mesmo padrão de `os.Stat` já aplicado à foto de perfil.
- **Hygiene:** Removido código morto pós-unificação de Configurações: campo `SectionURL` do struct `ConfiguracoesData`, função `configSectionURL()`, e arquivo `assets/css/relatorios_legacy.css` (sem referências). Nenhum impacto funcional.
- **Fix (Metas — percent-mask):** `percent-mask.js` não estava importado em `layout.html`, fazendo com que a máscara percentual (`data-percent-mask`) do campo `monthly_yield_rate` em `form_meta.html` nunca funcionasse. Script adicionado ao layout global (usa delegação de eventos no `document`, idempotente após HTMX swaps, não afeta campos monetários).
- **Fix (HTMX targets):** Corrigidos dois targets HTMX que referenciavam IDs inexistentes no DOM: `#configuracoes-section` na deleção de categorias (substituído por `#settings-dynamic-payload`) e `#faturas-content` no formulário de pagamento de fatura (ID adicionado ao `<main>` do template). Ambos causavam falha silenciosa no swap HTMX após a ação.
- **Fix (Faturas — pagamento 400):** `HandlePagarFatura` lia `r.FormValue("account_id")` (conta do cartao, tipo CREDIT_CARD) em vez de `r.FormValue("payment_account_id")` (conta corrente selecionada). A validacao `WHERE type IN ('CHECKING', 'SAVINGS')` sempre falhava, retornando 400. Corrigido para ler o campo correto do form.
- **Fix (Faturas — tela vazia apos pagar):** `renderInvoiceAndDashboardOOB` retornava apenas elementos OOB (`hx-swap-oob`). Como o form usa `hx-target="#faturas-content"`, o HTMX substituia o conteiner com corpo vazio, limpando a pagina. Corrigido para renderizar `faturas-content` como resposta principal + OOBs de dashboard como complemento. Pagina agora mostra fatura paga corretamente.

## [0.1.0-alpha.1] - 2026-06-03

### Adicionado
- **Core:** Arquitetura SSR Go/HTMX/SQLite de alta performance sem dependência de Node.js.
- **Interface:** PWA completo com design Premium (Tailwind, dark/light, splash screens, ícones high-res).
- **Workspace:** Suporte dual-core (Personal e Business) com alternância fluida no mesmo login.
- **Lançamentos:** Gestão purista de fluxo de caixa com filtros por conta, status e categoria, incluindo swipe actions mobile.
- **Controle de Metas:** Caixinhas/reservas com acompanhamento visual de progresso.
- **Custos:** Controle de orçamento e limites frente às despesas mensais.
- **Cartões:** Gestão inteligente de faturas, limites, fechamento e vencimento de cartões de crédito.
- **Auth & Sessão:** Login unificado com funcionalidade "Remember Me", sliding expiration seguro e expiração dinâmica.
- **Notificações:** Alertas isolados por workspace em tempo real.
- **Segurança Admin:** CLI (linha de comando) para recuperação e reset de senha de administrador root.
- **Privacidade:** Painel com modo "olho cego" e controle estrito de exibição de saldos.
- **Docker:** Configuração `docker-compose` completa com proxy de rede sugerido e endpoint `/health`.
- **Docs:** Documentação pública oficial abrangente (Instalação, Segurança, Backups e Docker).

### Alterado
- Refinamento visual extensivo em toda a interface.
- Adaptação das rotas e controladores em Go para suportar multi-tenant isolado entre Workspaces.

### Corrigido
- Pequenos ajustes em layouts responsivos mobile.

### Segurança
- **Proteção Total:** Implementação de CSP parcial, limitadores de taxa agressivos em auth e blindagem contra XSS e CSRF.
- Revogação instantânea de sessões de outros aparelhos.
- Prevenção ativa contra brute-force em login.

### Limitações conhecidas
- A exportação em lote (CSV/XLS) ainda não está totalmente disponível.
- Algumas telas Business receberão detalhamentos (DRE) em patches futuros.
