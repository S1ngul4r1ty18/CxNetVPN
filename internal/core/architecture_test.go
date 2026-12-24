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

// Teste de arquitetura (spec 001, "Fronteira entre os lados"; spec 011, RF-22).
//
// As listas e as proibições deste arquivo repetem a tabela da spec 001. Quem
// muda uma muda a outra, na mesma tarefa.
//
// A regra vale para todos os arquivos Go das pastas de cada lado, inclusive os
// de teste e os de subpastas, e para o que esses arquivos alcançam por pacotes
// do projeto que não são de nenhum dos dois lados. Pasta que ainda não existe
// é ignorada: enquanto a Fase 1 não cria os pacotes, o teste passa em vazio.

// networkPackages são os pacotes de rede, em internal/ (spec 001).
var networkPackages = []string{
	"ipam", "wg", "firewall", "reconcile", "routeros", "clientconf", "monitor", "netcheck",
}

// panelPackages são os pacotes do painel, em internal/ (spec 001).
var panelPackages = []string{
	"config", "store", "auth", "web", "alert", "audit", "backup",
}

// panelDirsOutsideInternal são as pastas do painel fora de internal/: o código
// Go que houver junto das migrations.
var panelDirsOutsideInternal = []string{"database/sqlite"}

// corePackage é este pacote, que os dois lados importam.
const corePackage = "core"

const (
	// netlinkModule é a biblioteca que fala com o kernel (rotas e interfaces).
	netlinkModule = "github.com/vishvananda/netlink"
	// wireguardModule é a raiz das bibliotecas do WireGuard, wgctrl inclusive.
	wireguardModule = "golang.zx2c4.com/wireguard"
	// sqliteDriver é o driver de SQLite da tabela de stack.
	sqliteDriver = "modernc.org/sqlite"
)

// coreForbidden é o que internal/core não pode importar da biblioteca padrão.
// Os dois lados importam core; ele não pode trazer o que é proibido a um deles.
var coreForbidden = []string{"net/http", "database/sql"}

// side é um lado da fronteira: as pastas dele e o que elas não podem importar.
type side struct {
	// label completa a frase "pacote ..." nas mensagens.
	label string
	// dirs são as pastas do lado, relativas à raiz do módulo, com barra.
	dirs []string
	// forbidden são os caminhos de import proibidos. Cada um vale também para
	// os subpacotes.
	forbidden []string
}

// networkDirs devolve as pastas dos pacotes de rede.
func networkDirs() []string {
	return internalDirs(networkPackages)
}

// panelDirs devolve as pastas do painel, dentro e fora de internal/.
func panelDirs() []string {
	return append(internalDirs(panelPackages), panelDirsOutsideInternal...)
}

// internalDirs devolve a pasta de cada pacote de internal/.
func internalDirs(packages []string) []string {
	dirs := make([]string, 0, len(packages))
	for _, pkg := range packages {
		dirs = append(dirs, "internal/"+pkg)
	}
	return dirs
}

// importPaths devolve o caminho de import de cada pasta do módulo.
func importPaths(module string, dirs []string) []string {
	paths := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		paths = append(paths, module+"/"+dir)
	}
	return paths
}

// boundarySides devolve os dois lados da fronteira de um módulo. Um pacote de
// rede não importa nenhum pacote do painel, nem HTTP, nem SQL. Um pacote do
// painel não importa nenhum pacote de rede, nem as bibliotecas que falam com o
// kernel.
func boundarySides(module string) []side {
	return []side{
		{
			label:     "de rede",
			dirs:      networkDirs(),
			forbidden: append(importPaths(module, panelDirs()), "net/http", "database/sql", sqliteDriver),
		},
		{
			label:     "do painel",
			dirs:      panelDirs(),
			forbidden: append(importPaths(module, networkDirs()), netlinkModule, wireguardModule),
		},
	}
}

// importMatches informa se o import é o pacote proibido ou um subpacote dele.
func importMatches(importPath, forbidden string) bool {
	return importPath == forbidden || strings.HasPrefix(importPath, forbidden+"/")
}

// matchesAny informa se o import casa com algum dos caminhos.
func matchesAny(importPath string, paths []string) bool {
	return slices.ContainsFunc(paths, func(p string) bool { return importMatches(importPath, p) })
}

// parseImports devolve os caminhos que um arquivo Go importa.
func parseImports(fset *token.FileSet, path string) ([]string, error) {
	file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
	if err != nil {
		return nil, fmt.Errorf("ler imports de %s: %w", path, err)
	}
	var paths []string
	for _, spec := range file.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, fmt.Errorf("import inválido em %s: %w", path, err)
		}
		paths = append(paths, importPath)
	}
	return paths, nil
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
		paths, err := parseImports(fset, path)
		if err != nil {
			return err
		}
		if len(paths) > 0 {
			imports[path] = paths
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return imports, nil
}

// packageImports devolve o que o pacote da pasta dir leva para quem o importa:
// os imports dos arquivos Go que estão direto em dir e não são de teste, sem
// repetição e em ordem. Se dir não existir, devolve vazio.
func packageImports(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	fset := token.NewFileSet()
	var imports []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		paths, err := parseImports(fset, filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		imports = append(imports, paths...)
	}
	slices.Sort(imports)
	return slices.Compact(imports), nil
}

// indirectHit é um import proibido alcançado por pacotes do projeto.
type indirectHit struct {
	// forbidden é o import proibido.
	forbidden string
	// via são os pacotes percorridos, do que foi importado até o que importa o
	// proibido.
	via []string
}

// boundaryWalker procura, para um lado, o que um pacote do projeto de fora dos
// dois lados leva a quem o importa.
type boundaryWalker struct {
	root   string
	module string
	side   side
	// reached guarda o resultado por pacote de partida.
	reached map[string][]indirectHit
}

// neutral informa se o import é um pacote do projeto pelo qual a busca segue:
// não é do próprio lado (conferido nas pastas dele) nem é core (conferido à
// parte, com regra própria). Só é chamado para import que não é proibido.
func (w *boundaryWalker) neutral(importPath string) bool {
	if !importMatches(importPath, w.module) {
		return false
	}
	if importMatches(importPath, w.module+"/internal/"+corePackage) {
		return false
	}
	return !matchesAny(importPath, importPaths(w.module, w.side.dirs))
}

// dirOf devolve a pasta de um pacote do projeto.
func (w *boundaryWalker) dirOf(importPath string) string {
	rel := strings.TrimPrefix(strings.TrimPrefix(importPath, w.module), "/")
	return filepath.Join(w.root, filepath.FromSlash(rel))
}

// reach devolve os imports proibidos alcançados a partir do pacote start, cada
// um com o caminho mais curto até ele. Ciclos entre pacotes não prendem a
// busca: cada pacote é lido uma vez.
func (w *boundaryWalker) reach(start string) ([]indirectHit, error) {
	if hits, ok := w.reached[start]; ok {
		return hits, nil
	}
	var hits []indirectHit
	found := map[string]bool{}
	visited := map[string]bool{start: true}
	queue := [][]string{{start}}
	for len(queue) > 0 {
		via := queue[0]
		queue = queue[1:]
		imports, err := packageImports(w.dirOf(via[len(via)-1]))
		if err != nil {
			return nil, err
		}
		for _, importPath := range imports {
			switch {
			case matchesAny(importPath, w.side.forbidden):
				if !found[importPath] {
					found[importPath] = true
					hits = append(hits, indirectHit{forbidden: importPath, via: via})
				}
			case w.neutral(importPath) && !visited[importPath]:
				visited[importPath] = true
				queue = append(queue, append(slices.Clone(via), importPath))
			}
		}
	}
	w.reached[start] = hits
	return hits, nil
}

// describeVia escreve o caminho percorrido com as pastas relativas ao módulo.
func (w *boundaryWalker) describeVia(via []string) string {
	dirs := make([]string, 0, len(via))
	for _, importPath := range via {
		if importPath == w.module {
			dirs = append(dirs, "raiz do módulo")
			continue
		}
		dirs = append(dirs, strings.TrimPrefix(importPath, w.module+"/"))
	}
	return strings.Join(dirs, " → ")
}

// boundaryViolations confere a fronteira entre rede e painel na árvore em
// root, de um módulo de caminho module. Devolve uma linha por violação, em
// ordem estável.
func boundaryViolations(root, module string) ([]string, error) {
	var violations []string

	for _, s := range boundarySides(module) {
		walker := &boundaryWalker{root: root, module: module, side: s, reached: map[string][]indirectHit{}}
		for _, dir := range s.dirs {
			imports, err := fileImports(filepath.Join(root, filepath.FromSlash(dir)))
			if err != nil {
				return nil, err
			}
			for file, paths := range imports {
				rel, err := filepath.Rel(root, file)
				if err != nil {
					return nil, err
				}
				rel = filepath.ToSlash(rel)
				for _, importPath := range paths {
					if matchesAny(importPath, s.forbidden) {
						violations = append(violations, fmt.Sprintf(
							"%s: pacote %s (%s) não pode importar %s", rel, s.label, dir, importPath))
						continue
					}
					if !walker.neutral(importPath) {
						continue
					}
					hits, err := walker.reach(importPath)
					if err != nil {
						return nil, err
					}
					for _, hit := range hits {
						violations = append(violations, fmt.Sprintf(
							"%s: pacote %s (%s) não pode alcançar %s (por %s)",
							rel, s.label, dir, hit.forbidden, walker.describeVia(hit.via)))
					}
				}
			}
		}
	}
	slices.Sort(violations)
	return slices.Compact(violations), nil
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

// forbiddenImports devolve os imports de dir que casam com algum dos caminhos
// proibidos, ou com um subpacote deles.
func forbiddenImports(dir string, forbidden []string) ([]string, error) {
	imports, err := fileImports(dir)
	if err != nil {
		return nil, err
	}
	var found []string
	for file, paths := range imports {
		for _, importPath := range paths {
			if matchesAny(importPath, forbidden) {
				found = append(found, fmt.Sprintf("%s importa %s", filepath.Base(file), importPath))
			}
		}
	}
	slices.Sort(found)
	return found, nil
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
		t.Log("rede e painel só conversam por internal/core (spec 001, \"Fronteira entre os lados\"). " +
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

	forbidden, err := forbiddenImports(filepath.Join(root, "internal", corePackage), coreForbidden)
	if err != nil {
		t.Fatalf("ler imports de internal/core: %v", err)
	}
	for _, f := range forbidden {
		t.Errorf("internal/core não pode trazer HTTP nem SQL para os dois lados: %s", f)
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

// O teste de arquitetura passa em vazio enquanto os pacotes não existem. Os
// testes abaixo montam árvores de mentira para provar que ele acusa o que deve
// acusar e deixa passar o que é permitido.
func TestBoundaryViolationsDetectsEachRule(t *testing.T) {
	const module = "example.test/hub"
	root := t.TempDir()
	in := func(parts ...string) string {
		return filepath.Join(append([]string{root, "internal"}, parts...)...)
	}
	const wgctrl = wireguardModule + "/wgctrl"

	// Violações: rede importando painel, HTTP e SQL.
	writeGoFile(t, in("ipam", "http.go"), "ipam", "net/http")
	writeGoFile(t, in("reconcile", "store.go"), "reconcile", module+"/internal/store")
	writeGoFile(t, in("monitor", "web.go"), "monitor", module+"/internal/web/static")
	writeGoFile(t, in("netcheck", "probe_test.go"), "netcheck", "net/http/httptest")
	writeGoFile(t, in("wg", "sub", "deep.go"), "sub", module+"/internal/store")
	writeGoFile(t, in("firewall", "sql.go"), "firewall", "database/sql")
	writeGoFile(t, in("routeros", "driver_test.go"), "routeros", "database/sql/driver")
	writeGoFile(t, in("clientconf", "sqlite.go"), "clientconf", sqliteDriver)
	writeGoFile(t, in("monitor", "auth.go"), "monitor", module+"/internal/auth")
	writeGoFile(t, in("ipam", "migrations.go"), "ipam", module+"/database/sqlite")
	// Violações: painel importando rede e kernel.
	writeGoFile(t, in("web", "wg.go"), "web", module+"/internal/wg")
	writeGoFile(t, in("store", "fw.go"), "store", module+"/internal/firewall")
	writeGoFile(t, in("auth", "nl_test.go"), "auth", netlinkModule+"/nl")
	writeGoFile(t, in("alert", "nl.go"), "alert", netlinkModule)
	writeGoFile(t, in("backup", "wgctrl.go"), "backup", wgctrl)
	writeGoFile(t, in("config", "wgtypes_test.go"), "config", wgctrl+"/wgtypes")
	writeGoFile(t, in("audit", "reconcile.go"), "audit", module+"/internal/reconcile")
	// Violação: o código Go junto das migrations é do painel.
	writeGoFile(t, filepath.Join(root, "database", "sqlite", "embed.go"), "sqlite", module+"/internal/wg")
	// A cadeia monitor → alert → net/http é acusada no primeiro passo.
	writeGoFile(t, in("monitor", "alert.go"), "monitor", module+"/internal/alert")
	writeGoFile(t, in("alert", "telegram.go"), "alert", "net/http")

	// Permitido: os dois lados importam core e a biblioteca padrão.
	writeGoFile(t, in("reconcile", "ok.go"), "reconcile", module+"/internal/core", "net/netip")
	writeGoFile(t, in("web", "ok.go"), "web", module+"/internal/core", "net/http", module+"/internal/store")
	// Permitido: cada lado usa o que é seu.
	writeGoFile(t, in("wg", "ok.go"), "wg", netlinkModule, wgctrl, module+"/internal/firewall")
	writeGoFile(t, in("store", "ok.go"), "store", "net/http", module+"/internal/web",
		"database/sql", sqliteDriver, module+"/database/sqlite")
	writeGoFile(t, filepath.Join(root, "database", "sqlite", "ok.go"), "sqlite", "embed", "database/sql")
	// Permitido: nome parecido não é o pacote proibido.
	writeGoFile(t, in("ipam", "similar.go"), "ipam", "net/httpx", module+"/internal/webhook",
		"database/sqlx", sqliteDriver+"x", module+"/database/sqlite2")
	writeGoFile(t, in("web", "similar.go"), "web", module+"/internal/wgx", netlinkModule+"x", wireguardModule+"x")
	// Ignorado: testdata e pastas ocultas não são código do pacote.
	writeGoFile(t, in("ipam", "testdata", "fixture.go"), "fixture", "net/http")
	writeGoFile(t, in("web", "_rascunho", "x.go"), "x", module+"/internal/wg")
	writeGoFile(t, in("web", ".cache", "x.go"), "x", module+"/internal/wg")
	// Permitido: a composição liga os dois lados e não é conferida.
	writeGoFile(t, filepath.Join(root, "cmd", "cxnetvpn", "main.go"), "main",
		module+"/internal/web", module+"/internal/wg", "net/http", netlinkModule)
	writeGoFile(t, filepath.Join(root, "test", "netns", "e2e_test.go"), "netns",
		module+"/internal/web", module+"/internal/reconcile", "net/http", wgctrl)

	got, err := boundaryViolations(root, module)
	if err != nil {
		t.Fatalf("boundaryViolations falhou: %v", err)
	}
	want := []string{
		"database/sqlite/embed.go: pacote do painel (database/sqlite) não pode importar " + module + "/internal/wg",
		"internal/alert/nl.go: pacote do painel (internal/alert) não pode importar " + netlinkModule,
		"internal/audit/reconcile.go: pacote do painel (internal/audit) não pode importar " + module + "/internal/reconcile",
		"internal/auth/nl_test.go: pacote do painel (internal/auth) não pode importar " + netlinkModule + "/nl",
		"internal/backup/wgctrl.go: pacote do painel (internal/backup) não pode importar " + wgctrl,
		"internal/clientconf/sqlite.go: pacote de rede (internal/clientconf) não pode importar " + sqliteDriver,
		"internal/config/wgtypes_test.go: pacote do painel (internal/config) não pode importar " + wgctrl + "/wgtypes",
		"internal/firewall/sql.go: pacote de rede (internal/firewall) não pode importar database/sql",
		"internal/ipam/http.go: pacote de rede (internal/ipam) não pode importar net/http",
		"internal/ipam/migrations.go: pacote de rede (internal/ipam) não pode importar " + module + "/database/sqlite",
		"internal/monitor/alert.go: pacote de rede (internal/monitor) não pode importar " + module + "/internal/alert",
		"internal/monitor/auth.go: pacote de rede (internal/monitor) não pode importar " + module + "/internal/auth",
		"internal/monitor/web.go: pacote de rede (internal/monitor) não pode importar " + module + "/internal/web/static",
		"internal/netcheck/probe_test.go: pacote de rede (internal/netcheck) não pode importar net/http/httptest",
		"internal/reconcile/store.go: pacote de rede (internal/reconcile) não pode importar " + module + "/internal/store",
		"internal/routeros/driver_test.go: pacote de rede (internal/routeros) não pode importar database/sql/driver",
		"internal/store/fw.go: pacote do painel (internal/store) não pode importar " + module + "/internal/firewall",
		"internal/web/wg.go: pacote do painel (internal/web) não pode importar " + module + "/internal/wg",
		"internal/wg/sub/deep.go: pacote de rede (internal/wg) não pode importar " + module + "/internal/store",
	}
	if !slices.Equal(got, want) {
		t.Errorf("violações encontradas:\n  %s\nesperadas:\n  %s",
			strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// Cada pacote de um lado é proibido a cada pacote do outro. As listas estão
// escritas aqui por extenso, de propósito: tirar um pacote ou uma biblioteca
// das listas do teste de arquitetura faz este teste falhar.
func TestBoundaryViolationsCoversEveryPackage(t *testing.T) {
	const module = "example.test/hub"
	network := []string{
		"internal/ipam", "internal/wg", "internal/firewall", "internal/reconcile",
		"internal/routeros", "internal/clientconf", "internal/monitor", "internal/netcheck",
	}
	panel := []string{
		"internal/config", "internal/store", "internal/auth", "internal/web",
		"internal/alert", "internal/audit", "internal/backup", "database/sqlite",
	}
	forbiddenForNetwork := append(importPaths(module, panel), "net/http", "database/sql", "modernc.org/sqlite")
	forbiddenForPanel := append(importPaths(module, network),
		"github.com/vishvananda/netlink", "golang.zx2c4.com/wireguard/wgctrl")

	root := t.TempDir()
	var want []string
	plant := func(label string, dirs, forbidden []string) {
		for _, dir := range dirs {
			writeGoFile(t, filepath.Join(root, filepath.FromSlash(dir), "all.go"), "all", forbidden...)
			for _, importPath := range forbidden {
				want = append(want, fmt.Sprintf("%s/all.go: pacote %s (%s) não pode importar %s",
					dir, label, dir, importPath))
			}
		}
	}
	plant("de rede", network, forbiddenForNetwork)
	plant("do painel", panel, forbiddenForPanel)
	slices.Sort(want)

	got, err := boundaryViolations(root, module)
	if err != nil {
		t.Fatalf("boundaryViolations falhou: %v", err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("violações encontradas:\n  %s\nesperadas:\n  %s",
			strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// Um lado não alcança o que lhe é proibido passando por um pacote do projeto
// que não é de nenhum dos dois lados.
func TestBoundaryViolationsFollowsNeutralPackages(t *testing.T) {
	const module = "example.test/hub"
	root := t.TempDir()
	at := func(parts ...string) string {
		return filepath.Join(append([]string{root}, parts...)...)
	}

	// Violação: rede → utilitário → net/http.
	writeGoFile(t, at("internal", "monitor", "probe.go"), "monitor", module+"/test/httpfake")
	writeGoFile(t, at("test", "httpfake", "fake.go"), "httpfake", "net/http", "fmt")
	// Violação: rede → dois utilitários → pacote do painel. O caminho aparece
	// inteiro na mensagem.
	writeGoFile(t, at("internal", "ipam", "seed_test.go"), "ipam", module+"/test/seed")
	writeGoFile(t, at("test", "seed", "seed.go"), "seed", module+"/test/fixtures")
	writeGoFile(t, at("test", "fixtures", "db.go"), "fixtures", module+"/internal/store", "database/sql")
	// Violação: painel → utilitário → kernel, e → pacote de rede.
	writeGoFile(t, at("internal", "web", "sim_test.go"), "web", module+"/test/netsim")
	writeGoFile(t, at("test", "netsim", "sim.go"), "netsim", netlinkModule, module+"/internal/wg")
	// Violação: pasta não classificada em internal/ também serve de ponte.
	writeGoFile(t, at("internal", "firewall", "util.go"), "firewall", module+"/internal/util")
	writeGoFile(t, at("internal", "util", "util.go"), "util", "net/http/httputil")
	// Violação: pacote na raiz do módulo.
	writeGoFile(t, at("internal", "backup", "root.go"), "backup", module)
	writeGoFile(t, at("root.go"), "hub", wireguardModule+"/wgctrl")

	// Permitido: o mesmo utilitário serve ao lado a que ele não fere. A rede
	// pode importar netsim; o painel pode importar httpfake e fixtures.
	writeGoFile(t, at("internal", "wg", "sim_test.go"), "wg", module+"/test/netsim")
	writeGoFile(t, at("internal", "alert", "fake_test.go"), "alert", module+"/test/httpfake", module+"/test/seed")
	// Permitido: arquivo de teste de um pacote do caminho não entra na
	// compilação de quem o importa.
	writeGoFile(t, at("internal", "netcheck", "clean.go"), "netcheck", module+"/test/clean")
	writeGoFile(t, at("test", "clean", "clean.go"), "clean", "net/netip")
	writeGoFile(t, at("test", "clean", "clean_test.go"), "clean", "net/http", module+"/internal/web")
	// Permitido: só o pacote importado conta, não as subpastas dele.
	writeGoFile(t, at("test", "clean", "sub", "sub.go"), "sub", "net/http")
	// Permitido: ciclo entre utilitários sem nada proibido. A busca termina.
	writeGoFile(t, at("internal", "routeros", "loop.go"), "routeros", module+"/test/loopa")
	writeGoFile(t, at("test", "loopa", "a.go"), "loopa", module+"/test/loopb")
	writeGoFile(t, at("test", "loopb", "b.go"), "loopb", module+"/test/loopa", module+"/internal/routeros")
	// Permitido: utilitário que importa um pacote de fora do projeto. A busca
	// não entra em biblioteca externa.
	writeGoFile(t, at("internal", "clientconf", "qr.go"), "clientconf", module+"/test/ext")
	writeGoFile(t, at("test", "ext", "ext.go"), "ext", "example.org/lib")
	// Permitido: utilitário importado que não existe em disco não é violação
	// (o compilador acusa).
	writeGoFile(t, at("internal", "reconcile", "ghost.go"), "reconcile", module+"/test/ghost")
	// core é conferido à parte: aqui não gera violação, nem por alcance.
	writeGoFile(t, at("internal", "reconcile", "core.go"), "reconcile", module+"/internal/core")
	writeGoFile(t, at("internal", "core", "bad.go"), "core", "net/http", "database/sql")

	got, err := boundaryViolations(root, module)
	if err != nil {
		t.Fatalf("boundaryViolations falhou: %v", err)
	}
	want := []string{
		"internal/backup/root.go: pacote do painel (internal/backup) não pode alcançar " + wireguardModule + "/wgctrl (por raiz do módulo)",
		"internal/firewall/util.go: pacote de rede (internal/firewall) não pode alcançar net/http/httputil (por internal/util)",
		"internal/ipam/seed_test.go: pacote de rede (internal/ipam) não pode alcançar database/sql (por test/seed → test/fixtures)",
		"internal/ipam/seed_test.go: pacote de rede (internal/ipam) não pode alcançar " + module + "/internal/store (por test/seed → test/fixtures)",
		"internal/monitor/probe.go: pacote de rede (internal/monitor) não pode alcançar net/http (por test/httpfake)",
		"internal/web/sim_test.go: pacote do painel (internal/web) não pode alcançar " + module + "/internal/wg (por test/netsim)",
		"internal/web/sim_test.go: pacote do painel (internal/web) não pode alcançar " + netlinkModule + " (por test/netsim)",
	}
	if !slices.Equal(got, want) {
		t.Errorf("violações encontradas:\n  %s\nesperadas:\n  %s",
			strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// Um pacote do caminho que não dá para ler não pode ser tratado como "sem
// violação".
func TestBoundaryViolationsReportsUnreadableNeutralPackage(t *testing.T) {
	const module = "example.test/hub"
	root := t.TempDir()
	writeGoFile(t, filepath.Join(root, "internal", "ipam", "x.go"), "ipam", module+"/test/broken")
	path := filepath.Join(root, "test", "broken", "broken.go")
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("criar pasta: %v", err)
	}
	if err := os.WriteFile(path, []byte("isto não é Go"), 0o600); err != nil {
		t.Fatalf("gravar arquivo: %v", err)
	}

	if _, err := boundaryViolations(root, module); err == nil {
		t.Error("esperado erro ao ler um arquivo Go inválido em pacote do caminho")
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

func TestForbiddenImports(t *testing.T) {
	dir := t.TempDir()
	writeGoFile(t, filepath.Join(dir, "ok.go"), "core", "net/netip", "net/httpx", "database/sqlx", "context")
	writeGoFile(t, filepath.Join(dir, "bad.go"), "core", "net/http", "database/sql/driver")
	writeGoFile(t, filepath.Join(dir, "bad_test.go"), "core", "net/http/httptest", "database/sql")

	got, err := forbiddenImports(dir, coreForbidden)
	if err != nil {
		t.Fatalf("forbiddenImports falhou: %v", err)
	}
	want := []string{
		"bad.go importa database/sql/driver",
		"bad.go importa net/http",
		"bad_test.go importa database/sql",
		"bad_test.go importa net/http/httptest",
	}
	if !slices.Equal(got, want) {
		t.Errorf("forbiddenImports = %v, esperado %v", got, want)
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
