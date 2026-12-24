#!/usr/bin/env bash
#
# Testes de verify.sh, install-hooks.sh e do hook de pre-commit. Rodam no nível
# completo (make verify-full) ou direto: scripts/verify_test.sh
#
# Tudo acontece em repositórios descartáveis, em diretório temporário; o
# repositório do projeto só é lido.

set -euo pipefail

export LC_ALL=C.UTF-8
# Nada da configuração do Git desta máquina interfere no resultado.
while IFS= read -r name; do unset "$name"; done < <(git rev-parse --local-env-vars)
# make verify-full ARGS=--e2e repassaria o ARGS aos make chamados aqui.
unset MAKEFLAGS MAKEOVERRIDES MFLAGS MAKELEVEL ARGS
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null
export GIT_AUTHOR_NAME=Teste GIT_AUTHOR_EMAIL=teste@example.net
export GIT_COMMITTER_NAME=Teste GIT_COMMITTER_EMAIL=teste@example.net

source_root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT

for tool in go git make gitleaks golangci-lint shellcheck openssl; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    printf 'erro: %s não encontrado; rode: make tools\n' "$tool" >&2
    exit 1
  fi
done

# O govulncheck consulta a rede; aqui só importa que o passo o chame.
mkdir "$work/stub"
printf '#!/bin/sh\necho "govulncheck simulado"\n' >"$work/stub/govulncheck"
chmod +x "$work/stub/govulncheck"
real_lint_path="$work/stub:$PATH"

# O lint de verdade custa segundos por chamada: só os cenários que dependem dele
# usam real_lint_path; os demais conferem apenas a orquestração dos passos.
mkdir "$work/fast"
printf '#!/bin/sh\necho "golangci-lint simulado"\n' >"$work/fast/golangci-lint"
chmod +x "$work/fast/golangci-lint"
export PATH="$work/fast:$real_lint_path"

failures=0
output=""
status=0
repo=""
count=0

begin() { printf -- '- %s\n' "$1"; }

problem() {
  printf '  FALHOU: %s\n' "$1"
  printf '%s\n' "$output" | sed 's/^/    | /'
  failures=$((failures + 1))
}

# Roda um comando no repositório de teste guardando saída e código.
run() {
  status=0
  output=$(cd "$repo" && "$@" 2>&1) || status=$?
}

expect_status() {
  if [[ $status -ne $1 ]]; then problem "código $status, esperado $1"; fi
}

expect_failure() {
  if [[ $status -eq 0 ]]; then problem "deveria falhar e terminou com 0"; fi
}

expect_line() {
  if ! grep -Eq -- "$1" <<<"$output"; then problem "faltou na saída: $1"; fi
}

expect_no_line() {
  if grep -Eq -- "$1" <<<"$output"; then problem "não devia aparecer: $1"; fi
}

# go_package <pasta> [importado]: pacote com uma função e o teste dela.
go_package() {
  local dir=$1 name import=${2:-} body='return 1'
  name=$(basename "$dir")
  mkdir -p "$repo/$dir"
  {
    printf '// Package %s é de teste.\npackage %s\n\n' "$name" "$name"
    if [[ -n $import ]]; then
      printf 'import "example.test/m/%s"\n\n' "$import"
      body="return $(basename "$import").Value()"
    fi
    printf '// Value devolve 1.\nfunc Value() int { %s }\n' "$body"
  } >"$repo/$dir/$name.go"
  printf 'package %s\n\nimport "testing"\n\nfunc TestValue(t *testing.T) {\n\tif Value() != 1 {\n\t\tt.Fatal("valor errado")\n\t}\n}\n' \
    "$name" >"$repo/$dir/${name}_test.go"
}

# Repositório novo, no ramo "tarefa", com main íntegro:
#   base <- mid; base <- only (só no teste); alone; internal/core; internal/net
new_repo() {
  count=$((count + 1))
  repo=$work/repo$count
  mkdir -p "$repo/scripts" "$repo/specs"
  cp "$source_root/Makefile" "$source_root/.golangci.yml" "$repo/"
  cp "$source_root/scripts/verify.sh" "$source_root/scripts/install-hooks.sh" "$repo/scripts/"
  printf 'module example.test/m\n\ngo %s\n' "$(cd "$source_root" && go list -m -f '{{.GoVersion}}')" >"$repo/go.mod"
  printf '# Spec\n' >"$repo/specs/000.md"
  go_package base
  go_package mid base
  go_package alone
  go_package only
  printf 'package only_test\n\nimport (\n\t"testing"\n\n\t"example.test/m/base"\n)\n\nfunc TestBase(t *testing.T) {\n\tif base.Value() != 1 {\n\t\tt.Fatal("valor errado")\n\t}\n}\n' \
    >"$repo/only/base_test.go"
  go_package internal/core
  go_package internal/net
  git -C "$repo" init -q -b main
  git -C "$repo" add -A
  git -C "$repo" commit -q -m inicial
  git -C "$repo" switch -q -c tarefa
}

break_test() { sed -i 's/!= 1/!= 2/' "$repo/$1/$(basename "$1")_test.go"; }
break_format() { printf 'func  extra( ) {}\n' >>"$repo/$1/$(basename "$1").go"; }

# --- Nível rápido -----------------------------------------------------------

begin "rápido: só o pacote alterado e os dependentes, inclusive os de teste"
new_repo
printf '\n// Mudança.\n' >>"$repo/base/base.go"
run make verify-quick
expect_status 0
expect_line '^Pacotes testados: +\./base \./mid \./only$'
expect_line 'go test +[0-9.]+s +✓'
expect_line 'rede simulada .*pulado'
expect_no_line 'm/alone'

begin "rápido: mudança já commitada e arquivo novo contam"
git -C "$repo" commit -qam mudanca
go_package fresh
run make verify-quick
expect_status 0
expect_line '^Pacotes testados: +\./base \./fresh \./mid \./only$'

begin "rápido: teste quebrado não impede os demais passos"
new_repo
break_test alone
printf '#!/bin/sh\necho ok\n' >"$repo/scripts/novo.sh"
run make verify-quick
expect_failure
expect_line 'go test +[0-9.]+s +✗'
expect_line 'shellcheck +[0-9.]+s +✓'
expect_line '^Resultado: FALHOU$'

begin "rápido: gofmt, go vet, lint e shellcheck reprovam"
new_repo
break_format alone
# shellcheck disable=SC2016
printf '#!/bin/sh\necho $1\n' >"$repo/scripts/ruim.sh"
printf 'package alone\n\nimport "fmt"\n\nfunc bad() { fmt.Printf("%%d", "x") }\n' >"$repo/alone/bad.go"
PATH=$real_lint_path run make verify-quick
expect_failure
expect_line 'gofmt +[0-9.]+s +✗'
expect_line 'go vet +[0-9.]+s +✗'
expect_line 'golangci-lint +[0-9.]+s +✗'
expect_line 'shellcheck +[0-9.]+s +✗'

begin "rápido: mudança só em specs/ informa que não há código alterado"
new_repo
printf 'texto\n' >>"$repo/specs/000.md"
run make verify-quick
expect_status 0
expect_line '^Não há código alterado\.$'
expect_line 'go test .*pulado'

begin "rápido: alvo explícito substitui a heurística"
printf '\n// Mudança.\n' >>"$repo/internal/net/net.go"
run make verify-quick 'ARGS=-- ./alone -run TestValue -v'
expect_status 0
expect_line '^Pacotes testados: +\./alone$'
expect_line '^--- PASS: TestValue'
expect_no_line 'm/internal'

begin "rápido: mudança em internal/ inclui internal/core nos testes"
run make verify-quick
expect_status 0
expect_line '^Pacotes analisados: +\./internal/net$'
expect_line '^Pacotes testados: +\./internal/net \./internal/core$'

begin "rápido: testdata pertence ao pacote; go.mod e pacote removido valem por tudo"
new_repo
mkdir "$repo/alone/testdata"
printf 'x\n' >"$repo/alone/testdata/com espaço.txt"
run make verify-quick
expect_status 0
expect_line '^Pacotes testados: +\./alone$'
printf '\n// nota\n' >>"$repo/go.mod"
run make verify-quick
expect_line '^Pacotes testados: +\./\.\.\.$'
git -C "$repo" checkout -q go.mod
rm -r "$repo/base"
run make verify-quick
expect_failure
expect_line '^Pacotes testados: +\./\.\.\.$'

begin "rápido: arquivo só com a marca netns é analisado, mas não testado"
new_repo
mkdir -p "$repo/test/netns"
printf '//go:build netns\n\npackage netns\n\nimport "testing"\n\nfunc TestTunnel(t *testing.T) { t.Log("ok") }\n' >"$repo/test/netns/tunnel_test.go"
run make verify-quick
expect_status 0
expect_line '^Pacotes analisados: +\./test/netns$'
expect_line '^Pacotes testados: +nenhum$'

begin "rápido: sem main e fora do Git, verifica tudo e avisa"
new_repo
git -C "$repo" branch -q -D main
run make verify-quick
expect_status 0
expect_line 'aviso: ramo main não encontrado'
expect_line '^Pacotes testados: +\./\.\.\.$'
rm -rf "$repo/.git"
run make verify-quick
expect_status 0
expect_line 'aviso: fora de um repositório Git'

# --- Nível completo ---------------------------------------------------------

begin "completo: para na primeira falha"
new_repo
break_test alone
run make verify-full
expect_failure
expect_line 'golangci-lint +[0-9.]+s +✓'
expect_line 'go test -race +[0-9.]+s +✗'
expect_line 'govulncheck +- +pulado \(um passo anterior falhou\)'
expect_no_line 'govulncheck simulado'

begin "completo: cobertura abaixo do mínimo reprova, inclusive pacote sem teste"
new_repo
go_package internal/ipam
printf '\n// Other não tem teste.\nfunc Other() int { return 2 }\n' >>"$repo/internal/ipam/ipam.go"
go_package internal/auth
rm "$repo/internal/auth/auth_test.go"
run make verify-full
expect_failure
expect_line 'internal/ipam: 50% \(mínimo 80%\)'
expect_line 'internal/auth: 0% \(mínimo 80%\)'
expect_line 'aviso: internal/firewall ainda não existe'
expect_line 'cobertura mínima +[0-9.]+s +✗'

begin "completo: com tudo certo passa; --e2e acrescenta o passo"
new_repo
go_package internal/ipam
PATH=$real_lint_path run make verify-full
expect_status 0
expect_no_line 'golangci-lint simulado'
expect_line 'internal/ipam: 100%'
expect_line 'govulncheck simulado'
expect_line 'rede simulada .*pulado'
expect_line 'backup e restauração .*pulado'
expect_no_line 'ponta a ponta'
run make verify-full ARGS=--e2e
expect_status 0
expect_line 'ponta a ponta .*pulado'

begin "completo: rede simulada falha sem privilégio e roda por sudo com privilégio"
mkdir -p "$repo/test/netns" "$work/usuario"
printf '//go:build netns\n\npackage netns\n\nimport "testing"\n\nfunc TestTunnel(t *testing.T) { t.Log("ok") }\n' >"$repo/test/netns/tunnel_test.go"
printf '#!/bin/sh\necho 1000\n' >"$work/usuario/id"
printf '#!/bin/sh\nexit 1\n' >"$work/usuario/sudo"
chmod +x "$work/usuario/id" "$work/usuario/sudo"
PATH=$work/usuario:$PATH run make verify-full
expect_failure
expect_line 'exige root ou sudo sem senha'
expect_line 'rede simulada +[0-9.]+s +✗'
# shellcheck disable=SC2016
printf '#!/bin/sh\n[ "$2" = -E ] || exit 0\n: >"${0%%/*}/usado"\nshift 2\nexec "$@"\n' >"$work/usuario/sudo"
PATH=$work/usuario:$PATH run make verify-full
expect_status 0
expect_line '^ok[[:space:]]+example\.test/m/test/netns'
if [[ ! -e $work/usuario/usado ]]; then problem "o teste não rodou por sudo"; fi
expect_line 'rede simulada +[0-9.]+s +✓'

begin "uso incorreto devolve 2"
for args in "" "outro" "quick --e2e" "full -- ./base" "quick --" "quick ./base"; do
  # shellcheck disable=SC2086
  run scripts/verify.sh $args
  expect_status 2
done

# --- Hook de pre-commit -----------------------------------------------------

# try_commit <arquivo...>: prepara e tenta o commit, com o hook ativo.
try_commit() {
  git -C "$repo" add -- "$@"
  run git commit -q -m tentativa
}

begin "hook: instalação repetível, sem apagar hook alheio"
new_repo
run scripts/install-hooks.sh
expect_status 0
run scripts/install-hooks.sh
expect_status 0
printf '#!/bin/sh\nexit 0\n' >"$repo/.git/hooks/pre-commit"
run scripts/install-hooks.sh
expect_failure
expect_line 'já existe outro hook'
rm "$repo/.git/hooks/pre-commit"
git -C "$repo" config core.hooksPath "$work/alheio"
run scripts/install-hooks.sh
expect_failure
git -C "$repo" config --unset core.hooksPath

begin "hook: bloqueia erro de formatação e deixa passar o corrigido"
run scripts/install-hooks.sh
expect_status 0
break_format alone
try_commit alone
expect_failure
expect_line 'gofmt +[0-9.]+s +✗'
git -C "$repo" checkout -q HEAD -- alone
printf '\n// Mudança.\n' >>"$repo/alone/alone.go"
try_commit alone
expect_status 0

begin "hook: bloqueia chave privada sem mostrá-la, e o commit sem ela passa"
openssl genpkey -algorithm ed25519 -out "$repo/notas.txt" 2>/dev/null
secret=$(sed -n 2p "$repo/notas.txt")
printf 'texto\n' >>"$repo/specs/000.md"
try_commit notas.txt specs
expect_failure
expect_line 'gitleaks falhou ou achou um possível segredo'
if grep -qF -- "$secret" <<<"$output"; then problem "a chave apareceu na saída"; fi
git -C "$repo" rm -q --cached notas.txt
rm "$repo/notas.txt"
try_commit specs
expect_status 0

begin "hook: ramo sem Makefile segue só com o gitleaks"
git -C "$repo" rm -q Makefile
run git commit -q -m "sem makefile"
expect_status 0
expect_line 'só o gitleaks rodou'

begin "hook: sem gitleaks, bloqueia"
mkdir "$work/semgitleaks"
for tool in bash env git; do ln -s "$(command -v "$tool")" "$work/semgitleaks/$tool"; done
printf 'mais\n' >>"$repo/specs/000.md"
git -C "$repo" add specs
run env PATH="$work/semgitleaks" git commit -q -m "sem gitleaks"
expect_failure
expect_line 'gitleaks não encontrado; commit bloqueado'

if [[ $failures -gt 0 ]]; then
  printf '\n%d verificação(ões) falharam\n' "$failures"
  exit 1
fi
printf '\nTodos os testes dos scripts passaram\n'
