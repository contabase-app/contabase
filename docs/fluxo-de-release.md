# ContaBase — Versões e releases

O ContaBase usa SemVer. A tag pública, o arquivo `VERSION`, o changelog e a nota da release devem representar a mesma versão.

## Estágios

- `alpha`: validação inicial;
- `beta`: validação pública controlada, com limitações conhecidas;
- `stable`: versão considerada adequada para uso amplo.

## Versões publicadas

- `v0.1.0-beta.1` — primeira Beta pública. Tag, GitHub Release, GHCR e assets disponíveis nos canais públicos.
- `v0.1.0-beta.7` — Beta pública anterior, preservada como caminho de atualização suportado.
- `v0.1.0-beta.8` — Beta publicada e posteriormente retirada; tag, Release e assets permanecem como histórico imutável.
- `v0.1.0-beta.9` — última Beta pública da linha 0.1. Tag, GitHub Release, GHCR e assets permanecem disponíveis.
- `v1.0.0-beta.2` — segunda candidata da linha 1.0, materializada como prerelease pública com artifacts, GHCR e canal Beta.
- `v1.0.0-beta.3` — terceira candidata da linha 1.0, materializada como prerelease pública com artifacts, GHCR e canal Beta.
- `v1.0.0-beta.4` — quarta candidata da linha 1.0, materializada como prerelease pública.
- `v1.0.0-beta.5` — quinta candidata da linha 1.0, publicada como prerelease.
- `v1.0.0-beta.6` — sexta candidata da linha 1.0, publicada como prerelease.
- `v1.0.0-beta.7` — sétima candidata da linha 1.0, publicada como prerelease com artifacts Linux amd64/arm64, checksums e imagem GHCR; a promoção do canal Beta depende do smoke real de instalação e atualização.
- `v1.0.0-beta.8` — oitava candidata da linha 1.0, materializada como prerelease com artifacts, GHCR versionada e schema 83. Os tarballs publicados não incluíram `contabase/lib/contabase-update-wrapper.sh`, e a instalação nova pelo instalador standalone ficou bloqueada com falha fechada. A tag, a Release, os artifacts e o histórico permanecem imutáveis.
- `v1.0.0-beta.9` — nona candidata da linha 1.0, publicada como prerelease com artifacts Linux amd64/arm64, checksums, GHCR e canal Beta. Corrigiu a distribuição standalone da Beta 8 e endureceu o instalador Release. A tag e os artifacts permanecem imutáveis.
- `v1.0.0-beta.10` — décima candidata da linha 1.0, publicada como prerelease com artifacts Linux amd64/arm64, checksums, GHCR e canal Beta. Corrigiu as permissões do bundle Release e adicionou o preflight de acesso pelo usuário do serviço. Schema 83, sem migration nova. A tag e os artifacts permanecem imutáveis.
- `v1.0.0-beta.11` — décima primeira candidata da linha 1.0, materializada como prerelease com artifacts Linux amd64/arm64, checksums, GHCR e canal Beta. Integrou o patrimônio dos investimentos ao Dashboard e ao módulo de Investimentos, com a migration 84 e schema 84. A tag e os artifacts permanecem imutáveis.

## ContaBase v1.0.0-beta.12

- **Novidades da Beta 12:** correção da consistência financeira entre ADMIN, MANAGER e USER do mesmo workspace, acesso somente leitura ao módulo de Investimentos para o papel USER, liquidação operacional de receitas e despesas, pagamento integral e parcial de faturas com proteção contra duplicidade, comprovantes operacionais compartilhados, interface ajustada por permissões e retrocompatibilidade cumulativa de backups com gate obrigatório. Schema 84, sem migration nova.
- **Beta 11 publicada:** a versão anterior integrou o patrimônio dos investimentos ao Dashboard e ao módulo de Investimentos e permanece imutável.

## Processo de publicação

As versões públicas são preparadas e validadas antes de serem disponibilizadas.
Cada snapshot passa por verificações de versão, documentação, artifacts,
checksums e instalação em ambiente descartável.

Uma versão é considerada materializada assim que qualquer superfície oficial
de distribuição existir: Release publicada ou com assets, artifacts finais,
imagem GHCR, canal ou promoção para instalação. A partir daí, sua tag e seu
identificador são imutáveis. Toda tag pública `v*` é imutável desde a criação:
não há remoção, movimentação, force-push nem reutilização de identificador para
publicar código diferente.

Antes da disponibilização, a versão passa por testes automatizados, validação
da documentação, geração dos artifacts Linux amd64 e arm64 e conferência dos
checksums. A criação dos artifacts não publica automaticamente uma GitHub
Release; a disponibilização é uma etapa separada.

Uma Stable é promovida depois da validação controlada de uma Beta, com
artifacts e checksums válidos e testes de instalação e atualização.

## Artifacts

A release contém:

- `contabase-linux-amd64.tar.gz`;
- `contabase-linux-arm64.tar.gz`;
- `checksums.txt`.

Os artifacts são gerados a partir do snapshot público validado, com CSS e testes executados antes do empacotamento, e acompanhados de checksums SHA-256.

A partir da Beta 8, o canal de instalação também publica o manifesto autenticado do updater em `updaters/vX.Y.Z-beta.N/updater.sha256`, com commit, versão, SHA-256 do bundle e métodos suportados. Ele não é um asset da GitHub Release e só pode apontar para uma tag/release existente.

## Instalação por método

- **Docker via GHCR:** tag fixa de versão e `beta` como canal mutável; sem `latest`;
- **release artifact:** recomendado para VPS/LXC Debian sem Docker;
- **source/build local (Source legado):** avançado, para desenvolvimento e customização.

A entrada recomendada é o [Guia Completo de Instalação](https://contabase.pages.dev/setup/) no site oficial. A URL de distribuição do script abaixo é um endpoint separado; a mudança do endereço do site não altera esse endpoint.

```bash
curl -fsSLo /tmp/contabase-install.sh https://get-contabase.pages.dev/install.sh && bash /tmp/contabase-install.sh
```

## Atualizações

Os updates Docker e Release exigem backup canônico e verificam o healthcheck. Backup não significa rollback automático: nos fluxos legados e no Release, a recuperação só pode usar uma cópia qualificada da Beta 6, com identidade exata, prova administrativa local válida e antes de qualquer tentativa de startup da candidata. Beta 7, Beta 8 e versões desconhecidas não são destinos de rollback automático; a recuperação automática avançada da Beta 8 fica adiada.

O método `docker-image`, fixado por digest, não realiza rollback automático nem emite ou consome provas de recuperação. O update do Source legado possui script próprio e preserva as mesmas restrições da recuperação histórica.

O Source Bootstrap não possui atualização automática suportada; para novas instalações VPS/LXC, prefira o release artifact.

Após tentativa de startup da candidata, falhas não autorizam executar automaticamente código antigo sobre dados potencialmente migrados. Pode haver indisponibilidade até intervenção administrativa especializada com artefato verificado compatível com o schema atual. Preserve banco, WAL, uploads, configuração, chaves e backup. Restore de dados é uma operação separada, exige decisão explícita e nunca é automático.

## Onde acompanhar

- [CHANGELOG](../CHANGELOG.md)
- [Release Notes](../RELEASE_NOTES.md)
- [GitHub Releases](https://github.com/contabase-app/contabase/releases)
- [GHCR](https://github.com/contabase-app/contabase/pkgs/container/contabase)
- [Nota da v1.0.0-beta.12](releases/v1.0.0-beta.12.md)
- [Nota da v1.0.0-beta.11 — publicada](releases/v1.0.0-beta.11.md)
- [Nota da v1.0.0-beta.10 — publicada](releases/v1.0.0-beta.10.md)
- [Nota da v1.0.0-beta.9 — publicada](releases/v1.0.0-beta.9.md)
- [Nota da v1.0.0-beta.8](releases/v1.0.0-beta.8.md)
- [Nota da v1.0.0-beta.7 — publicada](releases/v1.0.0-beta.7.md)
- [Nota da v1.0.0-beta.5 — publicada](releases/v1.0.0-beta.5.md)
- [Nota da v1.0.0-beta.4 — publicada](releases/v1.0.0-beta.4.md)
- [Nota da v1.0.0-beta.3 — publicada](releases/v1.0.0-beta.3.md)
- [Nota da v1.0.0-beta.2 — publicada](releases/v1.0.0-beta.2.md)
- [Nota da v0.1.0-beta.9](releases/v0.1.0-beta.9.md)
- [Nota da v0.1.0-beta.8](releases/v0.1.0-beta.8.md)
- [Nota da v0.1.0-beta.7](releases/v0.1.0-beta.7.md)
- [Acessar a Página Oficial](https://contabase.pages.dev/)
