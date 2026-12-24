// Package netns monta redes simuladas em network namespaces para os testes que
// precisam do kernel de verdade: WireGuard, rotas e nftables (spec 011, RF-16 a
// RF-18).
//
// Tudo o que faz algo fica atrás da marca de build "netns", para nunca rodar em
// um "go test ./..." comum. Como rodar, o que o ambiente precisa ter e como
// depurar: docs/rede/rede-simulada.md.
//
// O pacote só é importado por arquivos de teste.
package netns
