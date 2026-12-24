#!/usr/bin/env bash
#
# Instala o hook de pre-commit (specs/011-verificacao-e-ci.md, RF-21).
# Chamado por make tools. Pode ser repetido: só reescreve o próprio hook.
#
# O diretório de hooks é comum a todos os worktrees do repositório, por isso o
# hook precisa funcionar também em ramos que ainda não têm o Makefile.

set -euo pipefail

readonly MARK="cxnetvpn-pre-commit"

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."

if ! git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  printf 'erro: fora de um repositório Git; hook não instalado.\n' >&2
  exit 1
fi

# core.hooksPath pode apontar para hooks de outros projetos da máquina.
if git config --get core.hooksPath >/dev/null; then
  printf 'erro: core.hooksPath está definido; o hook não foi instalado para não alterar hooks de fora deste repositório.\n' >&2
  exit 1
fi

hooks_dir=$(git rev-parse --path-format=absolute --git-path hooks)
target=$hooks_dir/pre-commit

if [[ -e $target || -L $target ]] && ! grep -q "$MARK" "$target" 2>/dev/null; then
  printf 'erro: já existe outro hook em %s; mova-o e rode make tools de novo.\n' "$target" >&2
  exit 1
fi

mkdir -p -- "$hooks_dir"
new=$(mktemp "$hooks_dir/.pre-commit.XXXXXX")
trap 'rm -f -- "$new"' EXIT

cat >"$new" <<'HOOK'
#!/usr/bin/env bash
# cxnetvpn-pre-commit: gerado por scripts/install-hooks.sh; não edite aqui.
set -euo pipefail

if ! command -v gitleaks >/dev/null 2>&1; then
  echo "pre-commit: gitleaks não encontrado; commit bloqueado. Rode: make tools" >&2
  exit 1
fi
if ! gitleaks protect --staged --redact --no-banner; then
  echo "pre-commit: o gitleaks falhou ou achou um possível segredo; commit bloqueado." >&2
  exit 1
fi

if ! grep -qs '^verify-quick:' Makefile; then
  echo "pre-commit: este ramo não tem o alvo verify-quick; só o gitleaks rodou." >&2
  exit 0
fi

# O Git exporta GIT_DIR e GIT_INDEX_FILE ao hook; os testes que criam os
# próprios repositórios não podem herdá-los.
while IFS= read -r name; do unset "$name"; done < <(git rev-parse --local-env-vars)

if ! make --no-print-directory verify-quick; then
  echo "pre-commit: a verificação rápida falhou; commit bloqueado." >&2
  exit 1
fi
HOOK

chmod 0755 "$new"
mv -f -- "$new" "$target"
printf 'ok: hook de pre-commit em %s\n' "$target"
