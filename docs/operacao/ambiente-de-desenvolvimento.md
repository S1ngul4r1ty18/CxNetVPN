# Ambiente de desenvolvimento

Como preparar uma máquina para desenvolver e testar o CxNetVPN. Feito pela primeira vez em 2026-12-24, em Debian 13 (trixie), amd64, como root. As regras de verificação que usam estas ferramentas estão em [specs/011-verificacao-e-ci.md](../../specs/011-verificacao-e-ci.md).

## O que é preciso

| Ferramenta | Versão instalada | Origem | Para quê |
|---|---|---|---|
| Go | 1.27.5 | Pacote oficial de go.dev, em `/usr/local/go` | Compilar e testar |
| wireguard-tools (`wg`) | 1.0.20210914 | Debian | Testes de rede simulada |
| Módulo WireGuard do kernel | kernel 6.12 | Já vem no kernel do Debian | Testes de rede simulada |
| golangci-lint | 2.16.0 | Binário oficial do GitHub, em `/usr/local/bin` | Análise estática |
| govulncheck | 1.11.0 | `go install`, em `/usr/local/bin` | Vulnerabilidades em dependências |
| shellcheck | 0.10.0 | Debian | Análise dos scripts de shell |
| gitleaks | 8.16.0 | Debian | Detectar segredo antes de commitar |
| gh | 2.46.0 | Debian | PRs, releases e proteção de ramo no GitHub |
| sqlite3 | 3.46.1 | Debian | Inspecionar o banco à mão |
| age | 1.2.1 | Debian | Testar backup e restauração à mão |

Já estavam na máquina: Git 2.47, Docker 26.1, `nft`, `ip` e `unshare`.

A versão do Go a fixar no `go.mod` é **1.27.5** (tarefa 003).

## Como instalar

Nada é instalado por `curl | sh`. Usa-se o pacote do Debian quando ele existe; o binário oficial, com a soma conferida, quando não existe ou é antigo demais.

### Pacotes do Debian

```sh
apt-get update
apt-get install -y --no-install-recommends wireguard-tools shellcheck gh sqlite3 age gitleaks
```

Efeito colateral observado: a `libsqlite3-0` do sistema foi atualizada junto (para 3.46.1-7+deb13u2), por ser dependência do `sqlite3`.

### Go

O Debian 13 traz o Go 1.24, mais antigo que a versão estável. Usa-se o pacote oficial.

1. Consultar a versão estável e a soma SHA-256 em <https://go.dev/dl/> (ou `https://go.dev/dl/?mode=json`).
2. Baixar, conferir e instalar:

```sh
V=go1.27.5
SUM=174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91   # de go.dev, para esta versão
curl -fsSL -o "$V.linux-amd64.tar.gz" "https://go.dev/dl/$V.linux-amd64.tar.gz"
echo "$SUM  $V.linux-amd64.tar.gz" | sha256sum -c -
rm -rf /usr/local/go && tar -C /usr/local -xzf "$V.linux-amd64.tar.gz"
ln -sf /usr/local/go/bin/go /usr/local/bin/go
ln -sf /usr/local/go/bin/gofmt /usr/local/bin/gofmt
```

Os dois links em `/usr/local/bin` fazem `go` e `gofmt` funcionarem em qualquer shell, inclusive nos não interativos usados pelos agentes. O arquivo `/etc/profile.d/go.sh` acrescenta ao `PATH` de shells de login o diretório de binários do Go e o `GOPATH/bin`.

### govulncheck

```sh
GOBIN=/usr/local/bin go install golang.org/x/vuln/cmd/govulncheck@latest
```

A integridade é garantida pelo banco de somas do Go (`sum.golang.org`).

### golangci-lint

Não há pacote no Debian 13. Usa-se o binário oficial, conferido contra o arquivo de somas da mesma versão:

```sh
V=2.16.0
B=https://github.com/golangci/golangci-lint/releases/download/v$V
curl -fsSL -O "$B/golangci-lint-$V-checksums.txt" -O "$B/golangci-lint-$V-linux-amd64.tar.gz"
grep " golangci-lint-$V-linux-amd64.tar.gz$" "golangci-lint-$V-checksums.txt" | sha256sum -c -
tar -xzf "golangci-lint-$V-linux-amd64.tar.gz" "golangci-lint-$V-linux-amd64/golangci-lint"
install -m 0755 "golangci-lint-$V-linux-amd64/golangci-lint" /usr/local/bin/golangci-lint
```

Soma da versão 2.16.0 para linux-amd64: `9bb2f6f4a1d527a30f4dbf185efcb6435e86578f3bef62eb0a476467ca15e758`.

A soma e o binário vêm da mesma página de release: a conferência protege contra download corrompido, não contra uma release adulterada na origem.

O binário precisa ter sido compilado com uma versão do Go igual ou mais nova que a do `go.mod`, senão recusa analisar o código. A 2.16.0 foi compilada com Go 1.27.4, o que atende.

## Como conferir

```sh
go version
wg --version
golangci-lint version
govulncheck -version
shellcheck --version
gitleaks version
gh --version
age --version
sqlite3 --version
```

Teste do WireGuard do kernel, em um namespace descartável que não toca a rede da máquina:

```sh
NS=cxt-probe
ip netns add "$NS"
ip -n "$NS" link add wgprobe type wireguard
ip netns exec "$NS" wg show wgprobe
ip netns del "$NS"
```

Se `ip link add ... type wireguard` falhar, o módulo do kernel não está disponível (`modinfo wireguard`).

Resultado em 2026-12-24: todos os comandos responderam; a interface foi criada e removida; nenhum namespace `cxt-` sobrou; interfaces e rotas da máquina ficaram iguais antes e depois. O teste deixa o módulo `wireguard` carregado no kernel, o que é esperado.

## Observações

- **gitleaks:** o pacote do Debian responde `version is set by build process` em `gitleaks version`, por não ter a versão embutida. A versão real é a do pacote (`dpkg -s gitleaks`): 8.16.0. É uma versão de 2023; se alguma regra nova fizer falta, troca-se pelo binário oficial com soma conferida.
- **golangci-lint 2.x:** o arquivo `.golangci.yml` usa o formato da versão 2 (começa com `version: "2"`), diferente dos exemplos antigos da versão 1. Vale para a tarefa 005.
- **gh:** instalado, mas ainda não autenticado. A autenticação (`gh auth login`) é feita pelo humano na tarefa 002.
- **Privilégio:** os testes de rede simulada criam namespaces e exigem root ou `sudo` sem senha. Nesta máquina o trabalho é feito como root.
- **Docker:** está presente, mas o projeto não depende dele (ADR 0003).

## Como atualizar

- Go: repetir a seção "Go" com a nova versão e a nova soma, e atualizar o `go.mod` por tarefa do arquiteto. O CI usa a versão do `go.mod`.
- golangci-lint e govulncheck: repetir as seções acima. Atualizar esta tabela.
- Pacotes do Debian: `apt-get install --only-upgrade <pacote>`.

Ao mudar uma versão, atualize a tabela do início deste arquivo no mesmo PR.
