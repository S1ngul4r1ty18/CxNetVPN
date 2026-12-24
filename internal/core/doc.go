// Package core é o contrato entre as duas metades do CxNetVPN: os pacotes de
// rede (ipam, wg, firewall, reconcile, routeros, clientconf, monitor, netcheck)
// e os do painel (config, store, auth, web, alert, audit, backup).
//
// Os pacotes de rede não conhecem HTTP nem SQL; os do painel não chamam o
// kernel. Os dois lados conversam só pelos tipos e interfaces daqui (spec 001).
// O teste de arquitetura deste pacote falha quando essa fronteira é violada.
//
// # Regras do pacote
//
//   - Só o papel arquiteto altera este pacote (spec 002).
//   - Mudar uma interface é sempre uma tarefa própria, concluída antes das
//     tarefas que dependem dela. Quem precisa de um método novo abre tarefa
//     para o arquiteto; não contorna com um tipo paralelo no próprio pacote.
//   - O pacote só importa a biblioteca padrão.
//   - Não há implementação aqui: só tipos, interfaces, erros e valores
//     derivados triviais dos próprios tipos.
//
// # Convenções
//
//   - Endereços e redes são sempre netip.Addr e netip.Prefix, do cadastro até o
//     kernel. Nenhum endereço circula como texto (ameaça A7 da spec 001).
//   - Instantes são time.Time em UTC. O instante zero significa "não se
//     aplica" (sem validade, conexão ainda aberta, nunca houve handshake).
//   - Os estados enumerados são tipos de texto. O valor da constante é o que
//     vai para o banco; o rótulo em português é responsabilidade da interface.
//   - Os identificadores são texto opaco atribuído pelo banco. Cada entidade
//     tem o seu tipo, para o compilador recusar a troca de um pelo outro.
//   - A chave privada WireGuard (PrivateKey) e o desafio de login
//     (LoginChallenge) são tipos que não se revelam em formatação, log nem
//     serialização. O único acesso ao conteúdo é o método Reveal.
//
// # Quem implementa cada interface
//
//	Allocator              internal/ipam
//	TunnelController       internal/wg
//	RouteController        internal/wg
//	TunnelStateReader      internal/wg
//	FirewallController     internal/firewall
//	PermissionResolver     internal/reconcile
//	ScriptGenerator        internal/routeros
//	ClientConfigGenerator  internal/clientconf
//	Pinger                 internal/netcheck
//	ConnectionRecorder     internal/store
//	AlertSink              internal/alert
//	AuditLogger            internal/audit
//	Authenticator          internal/auth
//	SessionStore           internal/auth
//	RoleChecker            internal/auth
//	Clock                  cmd/cxnetvpn (relógio real) e os testes (relógio simulado)
package core
