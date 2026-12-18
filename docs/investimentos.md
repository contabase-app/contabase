# Investimentos

Este guia descreve o comportamento da `v1.0.0-beta.12`. A disponibilidade depende da flag da instância e do método de instalação.

## Disponibilidade

Em instalações novas pelos instaladores oficiais Docker, source e release binário, o arquivo de ambiente é criado com `CONTABASE_FEATURE_INVESTMENTS=false`; o módulo começa desativado. Instalações existentes são preservadas: os atualizadores não acrescentam nem sobrescrevem a variável. Se ela estiver ausente, o comportamento legado continua valendo (habilitado); se estiver explícita, o valor existente é mantido. A mesma regra vale para workspaces Personal e Business; sessão, permissões e isolamento por `workspace_id` continuam obrigatórios.

| Configuração explícita | Resultado |
| --- | --- |
| Ausente | Habilitado |
| `true` ou `1` (sem distinguir maiúsculas e espaços externos) | Habilitado |
| `false` ou `0` | Desabilitado |
| Vazio, somente espaços ou valor desconhecido | Desabilitado, por compatibilidade |

Uma configuração vazia antiga não permite saber se houve desativação deliberada. Por isso ela continua desabilitando o módulo, sem sobrescrita automática. Desabilitar a flag oculta o módulo e não apaga investimentos. Mudanças no ambiente exigem reiniciar/recriar o processo para reconstruir as rotas.

Para ativar manualmente, defina `CONTABASE_FEATURE_INVESTMENTS=true` no arquivo de ambiente da instância e reinicie ou recrie o serviço. A flag é lida no startup, durante o registro das rotas, e não é aplicada em tempo real. A configuração é por instância, não por workspace.

### Configuração no Docker

No Compose fornecido pelo projeto, `.env.docker` é a fonte da flag. Em instalações novas, o exemplo já contém `CONTABASE_FEATURE_INVESTMENTS=false`. Em instalações existentes, `.env.docker` é preservado: a ausência da variável mantém o comportamento legado habilitado; `true` ou `false` explícitos permanecem como estão. Para ativar, defina `true` e recrie o serviço.

Esta versão remove o repasse implícito de `CONTABASE_FEATURE_INVESTMENTS` pelo shell. Comandos como `CONTABASE_FEATURE_INVESTMENTS=false docker compose up -d` deixam de configurar essa flag no container. Se a desativação era feita somente dessa forma, registre `CONTABASE_FEATURE_INVESTMENTS=false` em `.env.docker` antes da atualização para mantê-la. Um valor explícito em `environment` de um `docker-compose.override.yml` local continua prevalecendo sobre o arquivo, conforme o contrato do Compose. Em binário/systemd, o arquivo é `/etc/contabase/contabase.env`.

## Aplicações e posição

Na Beta 7, ao digitar números nos campos de criação, reaplicação e posição, os dois últimos são centavos: `3573922` exibe `R$ 35.739,22`. Cole valores em reais, como `35.739,22` ou `R$ 35.739,22`; inteiros colados ou restaurados pelo servidor também são reais. Sem JavaScript, informe reais com vírgula decimal, como orienta o formulário. Posição aceita zero; criação e reaplicação exigem valores positivos. Essa alteração não corrige registros anteriores.

No formulário, escolha uma conta de investimento como destino. Para aplicação com transferência automática, escolha também uma conta corrente, poupança ou carteira ativa do mesmo workspace como origem: a compra, a transferência paga e os efeitos nos dois saldos são gravados atomicamente, e o histórico identifica origem e lançamento. Para dinheiro que já está na conta de investimento, escolha a modalidade sem movimentação automática (record-only): a compra é registrada no histórico sem criar transferência e sem alterar saldos, inclusive em lote financiado. Reenviar a mesma solicitação não duplica os efeitos.

O total de compras é distinto da última posição manual e da rentabilidade estimada. A posição conhecida pode ter cobertura parcial ou estar desatualizada; não representa dinheiro disponível nem patrimônio completo. O modo privacidade oculta a apresentação dos valores e não é controle de acesso nem criptografia.

As transferências mantêm a política existente de saldo, inclusive saldo negativo permitido. Registros patrimoniais legados não recebem débito retroativo; não use a nova aplicação para reconciliar dinheiro que já foi transferido. Reaplicações sem origem em inventário já financiado são aceitas como registro record-only, sem transferência e sem efeito de saldo.

### Cancelamento e estorno

O cancelamento integral do investimento com transferências vinculadas é elegível quando o contrato da schema 79 permite: a compensação inverte as transferências originais, preserva o histórico e grava recibo imutável. O cancelamento não é um estorno parcial.

Compras adicionais (não iniciais) podem ser estornadas individualmente. Em compra com transferência automática, o estorno cria uma transferência compensatória entre as mesmas contas; em compra record-only, não há movimentação financeira. Em ambos os casos a compra permanece no histórico com status Estornada, fora do principal ativo, e o recibo é imutável e idempotente. As demais compras não são afetadas.

O lote inicial sem transferência automática pode ser cancelado pelo fluxo de registro record-only (schema 81), sem movimentação financeira e com recibo imutável. O estorno individual continua restrito a compras adicionais.

Após um estorno individual, contas e lote não ficam congelados: movimentos, renomeação e transições de ciclo de vida permitidas pelas regras existentes continuam funcionando (schema 82).

## Acesso por papel

A partir da Beta 12, ADMIN, MANAGER e USER do mesmo workspace visualizam os mesmos valores consolidados no Dashboard, nos indicadores patrimoniais e na composição de contas. A resolução financeira e patrimonial não depende do papel do visualizador; fórmulas, saldos e regras financeiras permanecem inalterados.

O papel USER tem acesso somente leitura ao módulo de Investimentos: navegação, carteira, indicadores, distribuição, detalhes e metadados de cobertura ficam disponíveis, sem ações de gerenciamento. O backend continua exigindo permissão de escrita, CSRF e autorização de papel em todas as rotas mutáveis, inclusive quando a flag do módulo está desligada. ADMIN e MANAGER preservam leitura e escrita conforme os controles do workspace, e a alternância entre workspaces Personal e Business reaplica as permissões do workspace ativo.

## Patrimônio, conferência e tipos

A Beta 11 permite que o Dashboard use o valor atualizado apurado dos investimentos de cada conta de investimento. A fonte efetiva é `PATRIMONY` por padrão e pode ser alterada para `FINANCIAL` na própria conta; quando a conferência não é comprovável, o Dashboard mostra o saldo registrado na conta com o motivo do fallback. A confirmação dos investimentos é append-only e exige uma declaração explícita do usuário.

O valor atualizado dos investimentos considera aportes e operações elegíveis, resgates conciliados e estornos já registrados. Ele não cria receita, despesa, transferência ou movimentação de saldo: `accounts.current_balance` continua sendo a fonte financeira operacional. Dashboard e Investimentos usam o mesmo resolvedor, então o valor efetivo de cada conta é o mesmo nas duas telas.

Posições manuais importadas da Beta 10 não possuem fechamento de operações, porque esse metadado nasceu na Beta 11. A leitura reconhece essas posições históricas quando não há operação na mesma data: operações anteriores já representadas entram automaticamente e aportes posteriores ajustam o valor uma única vez. Operações na mesma data ou registradas retroativamente exigem confirmação explícita. Nenhum fechamento ou evidência é fabricado, e um resgate posterior sem redução C2A confirmada continua tornando a posição indisponível.

O valor individual e a distribuição por tipo permanecem visíveis mesmo quando os investimentos da conta ainda não foram conferidos. Nesse caso, o Dashboard mantém o saldo registrado na conta até que o usuário confirme os investimentos; as duas bases não são somadas. O caminho de conferência fica na revisão da conta e informa as pendências que impedirem a declaração.

Aplicações encerradas ou arquivadas sem patrimônio remanescente não bloqueiam indefinidamente a conferência das demais aplicações da conta. O encerramento legado só é reconhecido quando o lote está `RESGATADA`, possui data de encerramento, a última posição é a observação dessa data e o resgate de encerramento tem alocações que representam o valor recebido. A igualdade entre a última posição e o resgate, isoladamente, não é prova suficiente. Se houver posição remanescente, compra posterior à última posição ou informações insuficientes, a pendência continua explícita. Nenhum encerramento, settlement ou movimentação é fabricado.

Os tipos de investimento predefinidos, personalizados e legados são preservados pela migration 84. Na edição, o tipo usa o mesmo seletor do cadastro: uma opção predefinida correspondente é selecionada; um tipo personalizado ou legado abre a opção personalizada com o texto original. Alterar nome, instituição, vencimento, tributação ou observações não altera o tipo; a reclassificação manual é permitida e também não altera saldos, aportes, resgates ou valores. Os tipos existentes continuam disponíveis nos filtros, agrupamentos e gráficos de distribuição.

O formulário de valor do investimento só exibe a confirmação de operações quando há ambiguidade real: operação na mesma data de referência ou aporte registrado depois da observação. A aplicação inicial e aportes anteriores já registrados são considerados automaticamente; aportes posteriores seguem o ajuste normal. Nenhuma opção é pré-selecionada e a pergunta usa a linguagem “O valor informado já inclui este aporte?”. Com JavaScript desabilitado, a seção permanece oculta; uma operação ambígua é gravada como pendente e o valor fica indisponível até a regularização, sem inclusão silenciosa.

### Configuração da avaliação por conta

Em **Configurações → Contas**, a lista é compacta e cada conta de investimento recebe um indicador discreto: **Investimentos conferidos**, **Revisão necessária** ou **Saldo registrado na conta**, quando essa for a escolha explícita. O formulário de criação e a edição abrem em um painel lateral; a seção técnica completa fica dentro da edição da conta.

Nas opções avançadas, a preferência **Usar o valor atualizado dos investimentos** é o padrão. Ela só se torna o valor efetivo no Dashboard quando existem posições disponíveis e os investimentos estão conferidos. Se houver pendências, o Dashboard continua usando o saldo registrado na conta e a tela explica o motivo; salvar a preferência não confirma a conferência nem ignora pendências. A escolha explícita por **Usar o saldo registrado na conta** é respeitada e não gera aviso de revisão pendente.

Em **Investimentos → Revisar contas de investimento**, o cabeçalho mostra quantas contas usam o valor atualizado e quantas precisam de atenção. Quando nenhuma precisa, a mensagem é **Todas as contas de investimento estão conferidas.** Contas regularizadas exibem apenas o valor usado no Dashboard, o estado **Investimentos conferidos** e a ação **Configurar**. Contas com pendência mostram o valor apresentado no Dashboard, o patrimônio investido apurado quando diferente, a explicação objetiva e a ação **Resolver pendências**, que abre diretamente a aplicação ou operação histórica responsável — inclusive quando ela já está encerrada ou arquivada. A conferência e a revogação continuam protegidas pelos mecanismos existentes e aparecem somente quando aplicáveis. A confirmação da cobertura não significa atualização automática ou em tempo real das posições; as datas de referência permanecem as datas informadas.

A página de Investimentos mostra um aviso discreto quando há contas com aplicações, preferência pelo valor atualizado e fonte efetiva financeira, com a ação **Revisar contas de investimento**. Não há confirmação em massa: a conferência é sempre revisada por conta.

### Indicadores, gráficos e listagem

Os indicadores da carteira seguem a hierarquia: **Patrimônio investido**, **Valorização**, **Valor no Dashboard**, quando diferente do patrimônio investido, e **Capital aplicado**. Quando o patrimônio investido e o valor no Dashboard coincidem e a situação está regularizada, o quarto indicador monetário redundante não é exibido; uma indicação discreta informa **Valor atualizado no Dashboard**. A divergência não é classificada como perda, receita, dinheiro disponível ou inconsistência financeira. Quando há três indicadores, as larguras são redistribuídas.

As datas de referência são exibidas de forma discreta. Se todas as posições tiverem a mesma data, aparece uma data; se houver datas diferentes, aparece o intervalo, sem apresentar uma data única como se todas as posições tivessem sido avaliadas no mesmo dia. Posições sem data são contabilizadas separadamente. O módulo não sugere cotação automática, atualização em tempo real ou rentabilidade líquida.

A distribuição mantém a rosca e a alternância **Por conta** e **Por tipo**, identificando a base de cada visão. A visão por conta usa o valor exibido no Dashboard e avisa quando alguma conta ainda está em revisão; a visão por tipo usa as posições apuradas das aplicações. Nenhum valor é inventado para completar a rosca ou calcular percentuais sobre bases incompatíveis.

A **Composição do patrimônio** substitui as duas barras independentes por uma representação única: com valorização positiva, capital aplicado + valorização = patrimônio investido; com valorização negativa, valor atual + perda nominal = capital aplicado. A participação da valorização no patrimônio é exibida separadamente da valorização percentual sobre o capital. Quando os valores não são comparáveis, a composição fica indisponível ou mostra um subtotal identificado.

O gráfico **Valorização por tipo** usa barras horizontais com referência zero e escala comum. O percentual é calculado sobre o capital comparável agregado de cada tipo, nunca pela média simples dos percentuais individuais. Estimativas e grupos com base incompleta aparecem como parciais ou indisponíveis.

A listagem **Minhas aplicações** organiza cada tipo em um bloco próprio quando o agrupamento está habilitado. O cabeçalho do grupo mostra quantidade, patrimônio, valorização monetária e percentual e participação na carteira; os grupos são recolhíveis. Os subtotais informam se representam a carteira ativa inteira ou apenas as aplicações exibidas pelos filtros. A visão em cartões no mobile, a busca, os filtros, a ordenação, os vencimentos e os menus contextuais são preservados.

O formulário de resgate foi reorganizado em **Tipo de resgate**, **Data do resgate**, **Valor recebido**, **Aplicações que serão resgatadas**, **Capital resgatado** opcional e observações. Quando apenas uma aplicação está selecionada, o valor recebido total é usado para ela e o campo de distribuição não é solicitado. Com várias aplicações, a distribuição é explícita e validada. O capital resgatado é opcional e desconhecido não vira zero. Um resgate total encerra apenas as aplicações selecionadas, não necessariamente o investimento inteiro. O registro preserva a regra de que o resgate não movimenta dinheiro automaticamente entre contas.

O formulário de novo aporte reutiliza os padrões do cadastro: superfícies de origem, ajuda monetária curta, organização em etapas e seletor de tipo com opção personalizada. Os detalhes deste aporte (instituição, vencimento, tributação e observações) ficam em detalhes complementares e valem apenas para aquela compra. As regras financeiras, de tributação, validação e permissão não foram alteradas.

### Evolução reservada para uma versão futura

A reconstrução da evolução patrimonial histórica não integra esta etapa. Ficam reservados para uma versão futura: evolução do patrimônio, capital aplicado acumulado, aportes e resgates por período, valorização histórica, filtros temporais e comparação patrimonial de 30 dias no Dashboard.

## Limites da versão

- O fluxo de aplicações usa o schema 84; as migrations 79 a 84 permanecem aplicadas e a migration experimental 78 não integra o startup.
- As operações de investimento não dependem mais de referências de Reservas. A remoção de Reservas não altera o principal aplicado, o histórico de compras nem os recibos.
- Adoção histórica e resgates financeiros das novas aplicações permanecem indisponíveis. As proteções do backend recusam as saídas não suportadas desse inventário.
- A compra inicial não é elegível ao estorno individual. O lote inicial record-only pode ser cancelado pelo fluxo próprio da schema 81; não há estorno individual da compra inicial.
- `CONTABASE_FEATURE_INVESTMENT_OPERATIONS`, `CONTABASE_FEATURE_INVESTMENT_SETTLEMENTS` e `CONTABASE_FEATURE_INVESTMENT_SETTLEMENT_EFFECTS` continuam desabilitadas por padrão e exigem `true` ou `1`, além das flags anteriores na hierarquia. São controles de operações financeiras, não pré-requisitos para cadastro e aplicações com origem. Habilitá-las não homologa adoção histórica ou saídas das novas aplicações.
- Não altere por SQL os comprovantes gerados nem use código antigo para editar esses vínculos.

A evolução patrimonial de 30 dias permanece indisponível quando a fonte histórica não é comprovável; nesses casos, contas financeiras mantêm a série atual e aplicações sem base suficiente aparecem como indisponíveis, sem valor inferido.

A migration 84 não possui down migration. Faça backup antes de atualizar e siga o [guia de atualização](atualizacao.md). A disponibilização do módulo não executa reconciliação, aplicação financeira ou transformação retroativa dos dados.
