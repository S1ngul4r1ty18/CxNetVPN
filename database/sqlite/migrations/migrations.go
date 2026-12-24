// Package migrations embute no binário os arquivos SQL do esquema do banco.
// Só carrega os arquivos: quem confere e aplica é internal/store.
package migrations

import "embed"

// FS contém os arquivos NNNN_descricao.sql.
//
//go:embed *.sql
var FS embed.FS
