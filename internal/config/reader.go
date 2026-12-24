package config

import (
	"fmt"
	"maps"
	"math"
	"net/netip"
	"slices"
	"time"
)

// reader acumula os erros de leitura, para o administrador ver todos de uma vez.
//
// A leitura é feita campo a campo, e não direto na estrutura, porque a
// biblioteca de TOML ignora maiúsculas nos nomes, lê um número solto como
// nanossegundos em durações e devolve erros de tipo em inglês.
type reader struct {
	errs []error
}

// section é uma tabela do arquivo. Cada campo lido sai de values; o que sobra
// é desconhecido.
type section struct {
	reader *reader
	name   string
	values map[string]any
}

// section retira de root a tabela name. Ausente, os padrões valem.
func (r *reader) section(root map[string]any, name string) *section {
	s := &section{reader: r, name: name}
	value, ok := root[name]
	if !ok {
		return s
	}
	delete(root, name)
	if s.values, ok = value.(map[string]any); !ok {
		r.errs = append(r.errs, fmt.Errorf("%s: deve ser uma seção, escrita como [%s]", name, name))
	}
	return s
}

func (r *reader) rejectUnknownSections(root map[string]any) {
	for _, name := range slices.Sorted(maps.Keys(root)) {
		r.errs = append(r.errs, fmt.Errorf("%s: seção ou campo desconhecido", name))
	}
}

func (s *section) rejectUnknown() {
	for _, key := range slices.Sorted(maps.Keys(s.values)) {
		s.fail(key, "campo desconhecido")
	}
}

func (s *section) fail(key, reason string) {
	s.reader.errs = append(s.reader.errs, fieldError(s.name+"."+key, reason))
}

func fieldError(field, reason string) error {
	return fmt.Errorf("%s: %s", field, reason)
}

// take retira o campo key, conferindo o tipo. O segundo retorno é falso se o
// campo está ausente ou tem outro tipo; neste caso o erro já foi registrado.
func take[T any](s *section, key, expected string) (T, bool) {
	var zero T
	raw, ok := s.values[key]
	if !ok {
		return zero, false
	}
	delete(s.values, key)
	value, ok := raw.(T)
	if !ok {
		s.fail(key, "deve ser "+expected)
	}
	return value, ok
}

func (s *section) text(key string, dst *string) {
	if v, ok := take[string](s, key, "um texto entre aspas"); ok {
		*dst = v
	}
}

func (s *section) int64(key string, dst *int64) {
	if v, ok := take[int64](s, key, "um número inteiro, sem aspas"); ok {
		*dst = v
	}
}

func (s *section) integer(key string, dst *int) {
	v := int64(*dst)
	s.int64(key, &v)
	if v < math.MinInt32 || v > math.MaxInt32 {
		s.fail(key, "número fora da faixa aceita")
		return
	}
	*dst = int(v)
}

func (s *section) port(key string, dst *uint16) {
	v := int64(*dst)
	s.int64(key, &v)
	if v < 1 || v > math.MaxUint16 {
		s.fail(key, "a porta deve estar entre 1 e 65535")
		return
	}
	*dst = uint16(v)
}

func (s *section) duration(key string, dst *time.Duration) {
	const expected = `uma duração entre aspas, como "5m" ou "12h"`
	text, ok := take[string](s, key, expected)
	if !ok {
		return
	}
	d, err := time.ParseDuration(text)
	if err != nil {
		s.fail(key, "deve ser "+expected)
		return
	}
	*dst = d
}

func (s *section) addr(key string, dst *netip.Addr) {
	text, ok := take[string](s, key, "um endereço IPv4 entre aspas")
	if !ok {
		return
	}
	addr, err := netip.ParseAddr(text)
	if err != nil || !addr.Is4() {
		s.fail(key, "deve ser um endereço IPv4, como 10.255.0.1")
		return
	}
	*dst = addr
}

func (s *section) prefix(key string, dst *netip.Prefix) {
	if text, ok := take[string](s, key, "um bloco IPv4 entre aspas"); ok {
		s.parsePrefix(key, text, dst)
	}
}

func (s *section) prefixes(key string, dst *[]netip.Prefix) {
	const expected = `uma lista de blocos IPv4, como ["10.255.1.0/24"]`
	items, ok := take[[]any](s, key, expected)
	if !ok {
		return
	}
	if len(items) == 0 {
		s.fail(key, "informe ao menos um bloco")
		return
	}
	list := make([]netip.Prefix, len(items))
	for i, item := range items {
		text, ok := item.(string)
		if !ok {
			s.fail(key, "deve ser "+expected)
			return
		}
		s.parsePrefix(key, text, &list[i])
	}
	*dst = list
}

func (s *section) parsePrefix(key, text string, dst *netip.Prefix) {
	prefix, err := netip.ParsePrefix(text)
	switch {
	case err != nil || !prefix.Addr().Is4():
		s.fail(key, "deve ser um bloco IPv4 no formato endereço/prefixo, como 10.255.0.0/16")
	case prefix != prefix.Masked():
		s.fail(key, fmt.Sprintf("o endereço não é o início do bloco; o correto seria %s", prefix.Masked()))
	case prefix.Bits() < 8 || prefix.Bits() > 30:
		s.fail(key, "o prefixo deve estar entre /8 e /30")
	default:
		*dst = prefix
	}
}
