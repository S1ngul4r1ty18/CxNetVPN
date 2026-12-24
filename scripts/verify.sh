#!/usr/bin/env bash
#
# Verificação em dois níveis (specs/011-verificacao-e-ci.md).
#
#   scripts/verify.sh quick [-- alvos]   só o que mudou; roda todos os passos
#   scripts/verify.sh full [--e2e]       tudo; para na primeira falha
#   scripts/verify.sh tools              confere as ferramentas (make tools)
#
# Alvos são pacotes, seguidos ou não de opções do go test:
#   scripts/verify.sh quick -- ./internal/ipam -run TestConflito
#
# Saída: 0 tudo certo, 1 algum passo falhou, 2 uso incorreto.

set -euo pipefail

# Cobertura mínima, em %, de cada pacote da lista (spec 011, RF-15).
readonly COVERAGE_MIN=80
readonly COVERAGE_PACKAGES=(
  internal/ipam
  internal/firewall
  internal/reconcile
  internal/routeros
  internal/clientconf
  internal/auth
)

# Ferramentas Go com versão fixada: comando, módulo, versão, pacote a instalar.
# Ao mudar uma versão, atualize docs/operacao/ambiente-de-desenvolvimento.md.
readonly GO_TOOLS=(
  "golangci-lint github.com/golangci/golangci-lint/v2 v2.16.0 cmd/golangci-lint"
  "govulncheck golang.org/x/vuln v1.11.0 cmd/govulncheck"
)

# Ferramentas do sistema: comando e pacote do Debian/Ubuntu que o traz.
readonly SYSTEM_TOOLS=(
  "git git"
  "make make"
  "shellcheck shellcheck"
  "gitleaks gitleaks"
  "wg wireguard-tools"
  "nft nftables"
  "ip iproute2"
)

# Marca de build dos testes de rede simulada: entra em vet e lint para que esse
# código também seja analisado, mesmo quando os testes não rodam.
readonly NETNS_TAG=netns

# Fixa ponto decimal, ordenação e idioma das ferramentas em qualquer máquina.
export LC_ALL=C.UTF-8

tmp=""
level=""
e2e=0

# --- Apoio ------------------------------------------------------------------

info() { printf '%s\n' "$*"; }
warn() { printf 'aviso: %s\n' "$*" >&2; }
fail() { printf 'erro: %s\n' "$*" >&2; }

usage() {
  sed -n '3,12s/^# \{0,1\}//p' "${BASH_SOURCE[0]}" >&2
  exit 2
}

need() {
  command -v "$1" >/dev/null 2>&1 && return 0
  fail "$1 não encontrado; rode: make tools"
  return 1
}

# Lista, separados por NUL, os arquivos do projeto com a extensão pedida:
# versionados e novos, sem os ignorados. Fora do Git, varre o disco.
project_files() {
  local ext=$1 file
  if [[ $in_git -eq 1 ]]; then
    git ls-files -z --cached --others --exclude-standard -- "*.$ext"
  else
    find . -name '.?*' -prune -o -type f -name "*.$ext" -print0
  fi | while IFS= read -r -d '' file; do
    # Arquivo apagado mas ainda no índice não interessa.
    if [[ -f $file ]]; then printf '%s\0' "$file"; fi
  done
}

# --- Passos e resumo --------------------------------------------------------

step_names=()
step_results=()
step_times=()
failed=0
skip_reason=""

# Um passo que não se aplica chama skip e retorna 0.
skip() { skip_reason=$1; }

record() {
  step_names+=("$1")
  step_results+=("$2")
  step_times+=("$3")
}

# run_step <nome> <função>: roda, cronometra e registra o resultado.
run_step() {
  local name=$1 action=$2 start end result
  if [[ $level == full && $failed -eq 1 ]]; then
    record "$name" "pulado (um passo anterior falhou)" "-"
    return 0
  fi

  info ""
  info "==> $name"
  skip_reason=""
  start=${EPOCHREALTIME/./}
  # Dentro de um if o set -e não vale: cada passo devolve o próprio código.
  if "$action"; then
    if [[ -n $skip_reason ]]; then
      result="pulado ($skip_reason)"
      info "$result"
    else
      result="✓"
    fi
  else
    result="✗"
    failed=1
  fi
  end=${EPOCHREALTIME/./}
  record "$name" "$result" "$(awk -v us=$((end - start)) 'BEGIN { printf "%.1fs", us / 1e6 }')"
}

# Colunas alinhadas por caractere: o %-Ns do printf conta bytes.
print_row() {
  printf '  %s%*s  %*s%s  %s\n' "$1" $((width - ${#1})) "" $((7 - ${#2})) "" "$2" "$3"
}

print_summary() {
  local i width=5
  for i in "${!step_names[@]}"; do
    if ((${#step_names[i]} > width)); then width=${#step_names[i]}; fi
  done
  info ""
  info "Resumo da verificação ($level)"
  print_row "Passo" "Tempo" "Resultado"
  for i in "${!step_names[@]}"; do
    print_row "${step_names[i]}" "${step_times[i]}" "${step_results[i]}"
  done
  info ""
  if [[ $failed -eq 1 ]]; then
    info "Resultado: FALHOU"
  else
    info "Resultado: OK"
  fi
}

# --- Seleção do que verificar -----------------------------------------------

in_git=0
base=""            # commit de comparação; vazio = verificar tudo
packages=()        # pacotes para vet e lint
test_packages=()   # pacotes para go test
test_flags=()
go_files=()
sh_files=()

select_all() {
  packages=(./...)
  test_packages=(./...)
  mapfile -d '' -t go_files < <(project_files go)
  mapfile -d '' -t sh_files < <(project_files sh)
}

# Define base: merge-base com o main local ou, no CI, com o origin/main.
find_base() {
  local ref
  for ref in main origin/main; do
    if git rev-parse --verify --quiet "$ref^{commit}" >/dev/null &&
      base=$(git merge-base HEAD "$ref" 2>/dev/null); then
      return 0
    fi
  done
  base=""
  return 1
}

# Lê "pacote<TAB>dependências" de go list -test e imprime os pacotes pedidos em
# changed (um por linha) e todos os que dependem deles, inclusive só nos testes.
affected_packages() {
  awk -F '\t' '
    # "p [q.test]", "p_test [p.test]" e "p.test" são variantes de teste.
    function plain(name) { sub(/ \[.*/, "", name); return name }
    NR == FNR { changed[$1] = 1; next }
    {
      owner = $2 != "" ? $2 : plain($1)
      if ($3 == "main") sub(/\.test$/, "", owner)
      if (plain($1) in changed) hit[owner] = 1
      n = split($4, deps, ",")
      for (i = 1; i <= n; i++) if (plain(deps[i]) in changed) hit[owner] = 1
    }
    END { for (p in hit) print p }
  ' "$1" "$2" | sort
}

# Preenche packages e test_packages a partir dos arquivos alterados.
select_packages() {
  local module file dir pkg touches_internal=0
  local -A known=() testable=()
  local import_paths=()

  for file in "$@"; do
    case $file in
      go.mod | go.sum)
        info "$file mudou: todos os pacotes entram."
        packages=(./...)
        test_packages=(./...)
        return 0
        ;;
      internal/*) touches_internal=1 ;;
    esac
  done

  if ! need go || ! module=$(go list -m) ||
    ! go list -e -tags "$NETNS_TAG" ./... >"$tmp/known" ||
    ! go list -e ./... >"$tmp/testable" ||
    ! go list -e -test -tags "$NETNS_TAG" \
      -f '{{.ImportPath}}{{"\t"}}{{.ForTest}}{{"\t"}}{{.Name}}{{"\t"}}{{join .Deps ","}}' \
      ./... >"$tmp/graph"; then
    warn "não foi possível listar os pacotes; verificando todos."
    packages=(./...)
    test_packages=(./...)
    return 0
  fi
  while IFS= read -r pkg; do known[$pkg]=1; done <"$tmp/known"
  while IFS= read -r pkg; do testable[$pkg]=1; done <"$tmp/testable"

  # Cada arquivo pertence ao pacote da pasta mais próxima acima dele, o que
  # cobre testdata/, modelos e SQL embutidos.
  : >"$tmp/changed"
  for file in "$@"; do
    dir=$file
    while [[ $dir == */* ]]; do
      dir=${dir%/*}
      if [[ -n ${known[$module/$dir]:-} ]]; then
        printf '%s\n' "$module/$dir" >>"$tmp/changed"
        continue 2
      fi
      if [[ $file == *.go && ! -e $file ]]; then
        # Pacote removido: quem dependia dele não aparece mais no grafo.
        info "O pacote de $file foi removido: todos os pacotes entram."
        packages=(./...)
        test_packages=(./...)
        return 0
      fi
    done
    if [[ $file == *.go && -n ${known[$module]:-} ]]; then
      printf '%s\n' "$module" >>"$tmp/changed"
    fi
  done

  mapfile -t import_paths < <(affected_packages "$tmp/changed" "$tmp/graph")
  for pkg in "${import_paths[@]}"; do
    dir=.${pkg#"$module"}
    packages+=("$dir")
    if [[ -n ${testable[$pkg]:-} ]]; then test_packages+=("$dir"); fi
  done

  # O teste de arquitetura mora em internal/core, que não depende de ninguém:
  # entra sempre que algo em internal/ mudar.
  if [[ $touches_internal -eq 1 && -n ${testable[$module/internal/core]:-} &&
    " ${test_packages[*]} " != *" ./internal/core "* ]]; then
    test_packages+=(./internal/core)
  fi
}

select_changed() {
  local file changed=()

  if [[ $in_git -eq 0 ]]; then
    warn "fora de um repositório Git; verificando todos os pacotes."
    select_all
    return 0
  fi
  if ! find_base; then
    warn "ramo main não encontrado; verificando todos os pacotes."
    select_all
    return 0
  fi

  git diff --name-only --no-renames -z "$base" -- >"$tmp/files"
  git ls-files --others --exclude-standard -z >>"$tmp/files"
  mapfile -d '' -t changed <"$tmp/files"

  for file in "${changed[@]}"; do
    if [[ ! -f $file ]]; then continue; fi
    case $file in
      *.go) go_files+=("$file") ;;
      *.sh) sh_files+=("$file") ;;
    esac
  done
  if [[ ${#changed[@]} -gt 0 ]]; then select_packages "${changed[@]}"; fi

  info "Base de comparação: ${base:0:12} (${#changed[@]} arquivo(s) alterado(s))"
}

# Alvos explícitos substituem os pacotes calculados (RF-09).
select_targets() {
  packages=()
  while [[ $# -gt 0 && $1 != -* ]]; do
    packages+=("$1")
    shift
  done
  if [[ ${#packages[@]} -eq 0 ]]; then
    fail "informe ao menos um pacote depois de --"
    exit 2
  fi
  test_packages=("${packages[@]}")
  test_flags=("$@")
}

# --- Ações dos passos -------------------------------------------------------

step_gofmt() {
  local output
  if [[ ${#go_files[@]} -eq 0 ]]; then
    skip "nenhum arquivo Go alterado"
    return 0
  fi
  need gofmt || return 1
  output=$(gofmt -l -- "${go_files[@]}") || return 1
  if [[ -n $output ]]; then
    fail "arquivos fora do formato; rode: make fmt"
    printf '%s\n' "$output" >&2
    return 1
  fi
}

step_vet() {
  if [[ ${#packages[@]} -eq 0 ]]; then
    skip "nenhum pacote afetado"
    return 0
  fi
  need go && go vet -tags "$NETNS_TAG" "${packages[@]}"
}

step_lint() {
  local args=(--allow-parallel-runners)
  if [[ ${#packages[@]} -eq 0 ]]; then
    skip "nenhum pacote afetado"
    return 0
  fi
  if [[ -n $base ]]; then args+=("--new-from-rev=$base"); fi
  need golangci-lint && golangci-lint run "${args[@]}" "${packages[@]}"
}

step_test_quick() {
  if [[ ${#test_packages[@]} -eq 0 ]]; then
    skip "nenhum pacote afetado"
    return 0
  fi
  need go && go test "${test_packages[@]}" "${test_flags[@]}"
}

step_test_full() {
  need go && go test -race -count=1 -covermode=atomic \
    -coverprofile="$tmp/coverage.out" ./...
}

step_coverage() {
  local module pkg percent checked=0 low=0
  module=$(go list -m) || return 1
  for pkg in "${COVERAGE_PACKAGES[@]}"; do
    if ! compgen -G "$pkg/*.go" >/dev/null; then
      warn "$pkg ainda não existe; cobertura não conferida."
      continue
    fi
    checked=$((checked + 1))
    # Linha do perfil: módulo/pacote/arquivo.go:início,fim instruções execuções
    percent=$(awk -v prefix="$module/$pkg/" '
      index($1, prefix) == 1 {
        file = substr($1, length(prefix) + 1); sub(/:.*/, "", file)
        if (file ~ /\//) next
        total += $2; if ($3 > 0) covered += $2
      }
      # Trunca: 79,99% não pode aparecer como 80%.
      END { if (total) printf "%d", covered * 100 / total; else print "vazio" }
    ' "$tmp/coverage.out") || return 1
    if [[ $percent == vazio ]]; then
      info "$pkg: sem instruções a cobrir"
    elif ((percent < COVERAGE_MIN)); then
      fail "$pkg: $percent% (mínimo $COVERAGE_MIN%)"
      low=1
    else
      info "$pkg: $percent%"
    fi
  done
  if [[ $checked -eq 0 ]]; then skip "nenhum pacote da lista existe ainda"; fi
  return "$low"
}

step_build() {
  need go && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /dev/null ./...
}

step_netns() {
  local exec_args=()
  if [[ ! -d test/netns ]]; then
    skip "test/netns/ ainda não existe; tarefa 007"
    return 0
  fi
  need go || return 1
  # Sem privilégio os testes se declaram pulados e o go test sai com sucesso:
  # por isso a conferência vem antes.
  if [[ $(id -u) -ne 0 ]]; then
    if ! sudo -n true 2>/dev/null; then
      fail "a rede simulada exige root ou sudo sem senha"
      return 1
    fi
    # Compila como o usuário comum e só executa o teste com privilégio.
    exec_args=(-exec "sudo -n -E")
  fi
  # Só uma rede simulada roda por vez na máquina; a espera conta no -timeout.
  go test -count=1 -timeout 20m -tags "$NETNS_TAG" "${exec_args[@]}" ./test/netns/...
}

# Os dois passos abaixo esperam as tarefas que criam os testes: quem os criar
# troca o skip pelo comando.
step_backup() { skip "teste ainda não existe; Fase 4"; }
step_e2e() { skip "testes ainda não existem; Fase 2"; }

step_vuln() { need govulncheck && govulncheck ./...; }

step_shellcheck() {
  if [[ ${#sh_files[@]} -eq 0 ]]; then
    skip "nenhum script alterado"
    return 0
  fi
  need shellcheck && shellcheck -x -- "${sh_files[@]}"
}

step_script_tests() {
  if [[ ! -f scripts/verify_test.sh ]]; then
    skip "scripts/verify_test.sh não existe"
    return 0
  fi
  bash scripts/verify_test.sh
}

# --- Níveis -----------------------------------------------------------------

run_quick() {
  select_changed
  if [[ $# -gt 0 ]]; then select_targets "$@"; fi

  if [[ ${#packages[@]} -eq 0 && ${#test_packages[@]} -eq 0 &&
    ${#go_files[@]} -eq 0 && ${#sh_files[@]} -eq 0 ]]; then
    info "Não há código alterado."
  else
    info "Pacotes analisados: ${packages[*]:-nenhum}"
    info "Pacotes testados:   ${test_packages[*]:-nenhum}"
  fi

  run_step "gofmt" step_gofmt
  run_step "go vet" step_vet
  run_step "golangci-lint" step_lint
  run_step "go test" step_test_quick
  run_step "shellcheck" step_shellcheck
  record "rede simulada" "pulado (só no nível completo)" "-"
}

run_full() {
  select_all
  run_step "gofmt" step_gofmt
  run_step "go vet" step_vet
  run_step "golangci-lint" step_lint
  run_step "go test -race" step_test_full
  run_step "cobertura mínima" step_coverage
  run_step "build linux/amd64" step_build
  run_step "rede simulada" step_netns
  run_step "backup e restauração" step_backup
  run_step "govulncheck" step_vuln
  run_step "shellcheck" step_shellcheck
  run_step "testes dos scripts" step_script_tests
  if [[ $e2e -eq 1 ]]; then run_step "ponta a ponta" step_e2e; fi
}

# Confere as ferramentas. Instala só ferramenta Go ausente; não altera o que já
# existe e não instala pacote do sistema.
run_tools() {
  local entry cmd module version path found missing=() status=0

  if ! need_go_version; then status=1; fi

  for entry in "${GO_TOOLS[@]}"; do
    read -r cmd module version path <<<"$entry"
    if ! command -v "$cmd" >/dev/null 2>&1; then
      if ! command -v go >/dev/null 2>&1; then
        fail "$cmd ausente e sem Go para instalá-lo"
        status=1
        continue
      fi
      info "$cmd ausente; instalando $version..."
      # A integridade é conferida pelo banco de somas do Go (sum.golang.org).
      if ! go install "$module/$path@$version"; then
        fail "não foi possível instalar $cmd"
        status=1
        continue
      fi
      hash -r
    fi
    found=$(go version -m "$(command -v "$cmd")" 2>/dev/null |
      awk '$1 == "mod" { print $3; exit }') || found=""
    if [[ $found == "$version" ]]; then
      info "ok: $cmd $found"
    else
      warn "$cmd está na versão ${found:-desconhecida}; o projeto usa $version (nada foi alterado)."
    fi
  done

  for entry in "${SYSTEM_TOOLS[@]}"; do
    read -r cmd path <<<"$entry"
    if command -v "$cmd" >/dev/null 2>&1; then
      info "ok: $cmd"
    else
      fail "$cmd não encontrado (pacote $path)"
      missing+=("$path")
    fi
  done
  if [[ ${#missing[@]} -gt 0 ]]; then
    fail "instale como root: apt-get install -y --no-install-recommends ${missing[*]}"
    status=1
  fi
  return "$status"
}

# Com GOTOOLCHAIN=auto o próprio go baixa a versão do go.mod; aqui basta que o
# comando exista e aceite o módulo.
need_go_version() {
  local version
  if ! command -v go >/dev/null 2>&1; then
    fail "go não encontrado; veja docs/operacao/ambiente-de-desenvolvimento.md"
    return 1
  fi
  if ! version=$(go env GOVERSION) || ! go list -m >/dev/null; then
    fail "o Go instalado não atende ao go.mod"
    return 1
  fi
  info "ok: $version"
}

# --- Entrada ----------------------------------------------------------------

main() {
  local targets=() has_targets=0 root

  [[ $# -gt 0 ]] || usage
  level=$1
  shift
  case $level in quick | full | tools) ;; *) usage ;; esac

  while [[ $# -gt 0 ]]; do
    case $1 in
      --e2e)
        e2e=1
        shift
        ;;
      --)
        has_targets=1
        shift
        targets=("$@")
        break
        ;;
      *) usage ;;
    esac
  done
  if [[ $e2e -eq 1 && $level != full ]]; then
    fail "--e2e só vale para o nível completo"
    exit 2
  fi
  if [[ $has_targets -eq 1 && $level != quick ]]; then
    fail "alvos só valem para o nível rápido; o completo roda sempre tudo"
    exit 2
  fi
  if [[ $has_targets -eq 1 && ${#targets[@]} -eq 0 ]]; then
    fail "informe ao menos um pacote depois de --"
    exit 2
  fi

  root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
  cd -- "$root"

  # Onde o go install deixa os binários e onde ficam nft e ip fora do root.
  if command -v go >/dev/null 2>&1; then
    PATH=$PATH:$(go env GOPATH)/bin
    if [[ -n $(go env GOBIN) ]]; then PATH=$PATH:$(go env GOBIN); fi
  fi
  PATH=$PATH:/usr/sbin:/sbin
  export PATH

  if [[ $level == tools ]]; then
    run_tools
    return
  fi

  tmp=$(mktemp -d)
  trap 'rm -rf -- "$tmp"' EXIT
  if git rev-parse --is-inside-work-tree >/dev/null 2>&1; then in_git=1; fi

  if [[ $level == quick ]]; then
    run_quick "${targets[@]}"
  else
    run_full
  fi
  print_summary
  return "$failed"
}

main "$@"
