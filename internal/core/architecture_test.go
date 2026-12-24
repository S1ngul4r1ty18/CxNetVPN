package core

import (
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Teste de arquitetura (spec 001, critério de aceite; spec 011, RF-22).
//
// A regra vale para os imports diretos de todos os arquivos Go de cada pacote,
// inclusive os de teste e os de subpastas. Pacote que ainda não existe é
// ignorado: enquanto a Fase 1 não cria os pacotes, o teste passa em vazio.

// networkPackages são os pacotes de rede, em internal/ (spec 001).
var networkPackages = []string{
	"ipam", "wg", "firewall", "reconcile", "routeros", "clientconf", "monitor", "netcheck",
}

// panelPackages são os pacotes do painel, em internal/ (spec 001).
var panelPackages = []string{
	"config", "store", "auth", "web", "alert", "audit", "backup",
}

// corePackage é este pacote, que os dois lados importam.
const corePackage = "core"

// netlinkModule é a biblioteca que fala com o kernel (rotas e interfaces).
const netlinkModule = "github.com/vishvananda/netlink"

// forbiddenForNetwork devolve o que um pacote de rede não pode importar.
func forbiddenForNetwork(module string) []string {
	return []string{module + "/internal/web", module + "/internal/store", "net/http"}
}

// forbiddenForPanel devolve o que um pacote do painel não pode importar.
func forbiddenForPanel(module string) []string {
	return []string{module + "/internal/wg", module + "/internal/firewall", netlinkModule}
}

// importMatches informa se o import é o pacote proibido ou um subpacote dele.
func importMatches(importPath, forbidden string) bool {
	return importPath == forbidden || strings.HasPrefix(importPath, forbidden+"/")
}

// fileImports devolve, para cada arquivo Go sob dir, os caminhos que ele
// importa. Ignora pastas testdata e as que começam com ponto ou sublinhado,
// como faz a ferramenta go. Se dir não existir, devolve vazio.
func fileImports(dir string) (map[string][]string, error) {
	imports := map[string][]string{}
	fset := token.NewFileSet()

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == dir && errors.Is(err, fs.ErrNotExist) {
				return fs.SkipAll
			}
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if path != dir && (name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return fmt.Errorf("ler imports de %s: %w", path, err)
		}
		for _, spec := range file.Imports {
			importPath, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return fmt.Errorf("import inválido em %s: %w", path, err)
			}
			imports[path] = append(imports[path], importPath)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return imports, nil
}

// boundaryViolations confere a fronteira entre rede e painel na árvore em
// root, de um módulo de caminho module. Devolve uma linha por violação, em
// ordem estável.
func boundaryViolations(root, module string) ([]string, error) {
	var violations []string

	check := func(side string, packages, forbidden []string) error {
		for _, pkg := range packages {
			imports, err := fileImports(filepath.Join(root, "internal", pkg))
			if err != nil {
				return err
			}
			for file, paths := range imports {
				rel, err := filepath.Rel(root, file)
				if err != nil {
					return err
				}
				for _, importPath := range paths {
					for _, f := range forbidden {
						if importMatches(importPath, f) {
							violations = append(violations, fmt.Sprintf(
								"%s: pacote %s (internal/%s) não pode importar %s",
								filepath.ToSlash(rel), side, pkg, importPath))
						}
					}
				}
			}
		}
		return nil
	}

	if err := check("de rede", networkPackages, forbiddenForNetwork(module)); err != nil {
		return nil, err
	}
	if err := check("do painel", panelPackages, forbiddenForPanel(module)); err != nil {
		return nil, err
	}
	slices.Sort(violations)
	return violations, nil
}

// unclassified devolve o que existe em internal/ e escapa das listas deste
// teste: pastas que não estão classificadas como pacote de rede nem do painel,
// e arquivos Go soltos direto em internal/ (que formariam o pacote "internal",
// também fora das listas). Um pacote novo precisa ser classificado, senão
// escaparia da regra sem ninguém perceber.
func unclassified(root string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, "internal"))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var unknown []string
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() {
			if strings.HasSuffix(name, ".go") {
				unknown = append(unknown, name)
			}
			continue
		}
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			continue
		}
		if name == corePackage || slices.Contains(networkPackages, name) || slices.Contains(panelPackages, name) {
			continue
		}
		unknown = append(unknown, name)
	}
	slices.Sort(unknown)
	return unknown, nil
}

// nonStdlibImports devolve os imports de dir que não são da biblioteca padrão.
// Um caminho da biblioteca padrão não tem ponto no primeiro elemento.
func nonStdlibImports(dir string) ([]string, error) {
	imports, err := fileImports(dir)
	if err != nil {
		return nil, err
	}
	var external []string
	for file, paths := range imports {
		for _, importPath := range paths {
			first, _, _ := strings.Cut(importPath, "/")
			if strings.Contains(first, ".") {
				external = append(external, fmt.Sprintf("%s importa %s", filepath.Base(file), importPath))
			}
		}
	}
	slices.Sort(external)
	return external, nil
}

// moduleRoot sobe a partir da pasta atual até achar o go.mod e devolve a pasta
// e o caminho do módulo declarado nele.
func moduleRoot(t *testing.T) (root, module string) {
	t.Helper()

	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("pasta atual: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod não encontrado acima da pasta do teste")
		}
		dir = parent
	}

	content, err := fs.ReadFile(os.DirFS(dir), "go.mod")
	if err != nil {
		t.Fatalf("ler go.mod: %v", err)
	}
	for line := range strings.Lines(string(content)) {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return dir, strings.TrimSpace(rest)
		}
	}
	t.Fatal("go.mod sem a linha module")
	return "", ""
}

func TestArchitectureBoundary(t *testing.T) {
	root, module := moduleRoot(t)

	violations, err := boundaryViolations(root, module)
	if err != nil {
		t.Fatalf("conferir a fronteira: %v", err)
	}
	for _, v := range violations {
		t.Error(v)
	}
	if len(violations) > 0 {
		t.Log("rede e painel só conversam por internal/core (spec 001). " +
			"Se falta um tipo ou método no contrato, abra uma tarefa para o arquiteto.")
	}
}

func TestEverythingInInternalIsClassified(t *testing.T) {
	root, _ := moduleRoot(t)

	unknown, err := unclassified(root)
	if err != nil {
		t.Fatalf("listar internal/: %v", err)
	}
	for _, name := range unknown {
		t.Errorf("internal/%s não está classificado como pacote de rede nem do painel; "+
			"abra uma tarefa para o arquiteto incluir o pacote na spec 001 e neste teste", name)
	}
}

func TestCoreImportsOnlyStandardLibrary(t *testing.T) {
	root, module := moduleRoot(t)

	external, err := nonStdlibImports(filepath.Join(root, "internal", corePackage))
	if err != nil {
		t.Fatalf("ler imports de internal/core: %v", err)
	}
	for _, e := range external {
		t.Errorf("internal/core só pode importar a biblioteca padrão: %s", e)
	}

	// O caminho do módulo tem ponto no primeiro elemento, então um import de
	// outro pacote do projeto já cai na conferência acima. Garante que essa
	// premissa continua valendo.
	if first, _, _ := strings.Cut(module, "/"); !strings.Contains(first, ".") {
		t.Fatalf("o módulo %q não tem domínio no caminho; a conferência de biblioteca padrão precisa ser revista", module)
	}
}

// writeGoFile grava um arquivo Go mínimo, do pacote pkg, com os imports dados.
func writeGoFile(t *testing.T, path, pkg string, imports ...string) {
	t.Helper()

	var src strings.Builder
	fmt.Fprintf(&src, "package %s\n\n", pkg)
	for _, importPath := range imports {
		fmt.Fprintf(&src, "import _ %q\n", importPath)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("criar pasta: %v", err)
	}
	if err := os.WriteFile(path, []byte(src.String()), 0o600); err != nil {
		t.Fatalf("gravar %s: %v", path, err)
	}
}

// O teste de arquitetura passa em vazio enquanto os pacotes não existem. Este
// teste monta uma árvore de mentira para provar que ele acusa o que deve
// acusar e deixa passar o que é permitido.
func TestBoundaryViolationsDetectsEachRule(t *testing.T) {
	const module = "example.test/hub"
	root := t.TempDir()
	in := func(parts ...string) string {
		return filepath.Join(append([]string{root, "internal"}, parts...)...)
	}

	// Violações: rede importando painel e HTTP.
	writeGoFile(t, in("ipam", "http.go"), "ipam", "net/http")
	writeGoFile(t, in("reconcile", "store.go"), "reconcile", module+"/internal/store")
	writeGoFile(t, in("monitor", "web.go"), "monitor", module+"/internal/web/static")
	writeGoFile(t, in("netcheck", "probe_test.go"), "netcheck", "net/http/httptest")
	writeGoFile(t, in("wg", "sub", "deep.go"), "sub", module+"/internal/store")
	// Violações: painel importando rede e kernel.
	writeGoFile(t, in("web", "wg.go"), "web", module+"/internal/wg")
	writeGoFile(t, in("store", "fw.go"), "store", module+"/internal/firewall")
	writeGoFile(t, in("auth", "nl_test.go"), "auth", netlinkModule+"/nl")
	writeGoFile(t, in("alert", "nl.go"), "alert", netlinkModule)

	// Permitido: os dois lados importam core e a biblioteca padrão.
	writeGoFile(t, in("reconcile", "ok.go"), "reconcile", module+"/internal/core", "net/netip")
	writeGoFile(t, in("web", "ok.go"), "web", module+"/internal/core", "net/http", module+"/internal/store")
	// Permitido: cada lado usa o que é seu.
	writeGoFile(t, in("wg", "ok.go"), "wg", netlinkModule, module+"/internal/firewall")
	writeGoFile(t, in("store", "ok.go"), "store", "net/http", module+"/internal/web")
	// Permitido: nome parecido não é o pacote proibido.
	writeGoFile(t, in("ipam", "similar.go"), "ipam", "net/httpx", module+"/internal/webhook")
	writeGoFile(t, in("web", "similar.go"), "web", module+"/internal/wgx", netlinkModule+"x")
	// Ignorado: testdata e pastas ocultas não são código do pacote.
	writeGoFile(t, in("ipam", "testdata", "fixture.go"), "fixture", "net/http")
	writeGoFile(t, in("web", "_rascunho", "x.go"), "x", module+"/internal/wg")
	writeGoFile(t, in("web", ".cache", "x.go"), "x", module+"/internal/wg")

	got, err := boundaryViolations(root, module)
	if err != nil {
		t.Fatalf("boundaryViolations falhou: %v", err)
	}
	want := []string{
		"internal/alert/nl.go: pacote do painel (internal/alert) não pode importar " + netlinkModule,
		"internal/auth/nl_test.go: pacote do painel (internal/auth) não pode importar " + netlinkModule + "/nl",
		"internal/ipam/http.go: pacote de rede (internal/ipam) não pode importar net/http",
		"internal/monitor/web.go: pacote de rede (internal/monitor) não pode importar " + module + "/internal/web/static",
		"internal/netcheck/probe_test.go: pacote de rede (internal/netcheck) não pode importar net/http/httptest",
		"internal/reconcile/store.go: pacote de rede (internal/reconcile) não pode importar " + module + "/internal/store",
		"internal/store/fw.go: pacote do painel (internal/store) não pode importar " + module + "/internal/firewall",
		"internal/web/wg.go: pacote do painel (internal/web) não pode importar " + module + "/internal/wg",
		"internal/wg/sub/deep.go: pacote de rede (internal/wg) não pode importar " + module + "/internal/store",
	}
	if !slices.Equal(got, want) {
		t.Errorf("violações encontradas:\n  %s\nesperadas:\n  %s",
			strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func TestBoundaryViolationsEmptyTree(t *testing.T) {
	got, err := boundaryViolations(t.TempDir(), "example.test/hub")
	if err != nil {
		t.Fatalf("boundaryViolations em árvore vazia falhou: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("árvore vazia não deveria ter violações: %v", got)
	}
}

func TestBoundaryViolationsReportsUnreadableSource(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "internal", "ipam", "broken.go")
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("criar pasta: %v", err)
	}
	if err := os.WriteFile(path, []byte("isto não é Go"), 0o600); err != nil {
		t.Fatalf("gravar arquivo: %v", err)
	}

	// Um arquivo que não dá para ler não pode ser tratado como "sem violação".
	if _, err := boundaryViolations(root, "example.test/hub"); err == nil {
		t.Error("esperado erro ao ler um arquivo Go inválido")
	}
}

func TestUnclassified(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"core", "ipam", "web", "novo", "outro", ".oculto", "_rascunho"} {
		if err := os.MkdirAll(filepath.Join(root, "internal", name), 0o750); err != nil {
			t.Fatalf("criar pasta: %v", err)
		}
	}
	// Arquivo Go solto em internal/ é um pacote fora das listas, inclusive
	// quando é só de teste. Arquivo que não é Go não é pacote.
	writeGoFile(t, filepath.Join(root, "internal", "solto.go"), "internal", "net/http")
	writeGoFile(t, filepath.Join(root, "internal", "solto_test.go"), "internal")
	if err := os.WriteFile(filepath.Join(root, "internal", "README.md"), nil, 0o600); err != nil {
		t.Fatalf("gravar arquivo: %v", err)
	}

	got, err := unclassified(root)
	if err != nil {
		t.Fatalf("unclassified falhou: %v", err)
	}
	if want := []string{"novo", "outro", "solto.go", "solto_test.go"}; !slices.Equal(got, want) {
		t.Errorf("unclassified = %v, esperado %v", got, want)
	}

	empty, err := unclassified(t.TempDir())
	if err != nil || len(empty) != 0 {
		t.Errorf("sem a pasta internal/: got %v, err %v; esperado vazio e sem erro", empty, err)
	}
}

func TestNonStdlibImports(t *testing.T) {
	dir := t.TempDir()
	writeGoFile(t, filepath.Join(dir, "ok.go"), "core", "net/netip", "log/slog", "encoding/json")
	writeGoFile(t, filepath.Join(dir, "bad.go"), "core", "example.test/hub/internal/store", "golang.org/x/crypto/argon2")

	got, err := nonStdlibImports(dir)
	if err != nil {
		t.Fatalf("nonStdlibImports falhou: %v", err)
	}
	want := []string{
		"bad.go importa example.test/hub/internal/store",
		"bad.go importa golang.org/x/crypto/argon2",
	}
	if !slices.Equal(got, want) {
		t.Errorf("nonStdlibImports = %v, esperado %v", got, want)
	}
}
