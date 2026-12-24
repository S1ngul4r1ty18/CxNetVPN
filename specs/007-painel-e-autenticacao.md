# 007 — Painel e autenticação

Status: rascunho
Depende de: 001, 004, 006

## Contexto

O painel web é onde Admin e Operador gerenciam e acompanham a VPN. Ele fica em HTTPS público restrito a uma lista de IPs de origem (ADR 0006) e também é alcançável por dentro da VPN. Como controla o acesso à rede de gerência do provedor, é o alvo mais valioso do sistema.

Modelo de ameaça resumido: o atacante é (a) alguém na internet tentando entrar, (b) um usuário autenticado tentando ir além do seu papel, (c) alguém com uma sessão ou credencial roubada. Toda entrada HTTP é hostil até ser validada.

## Requisitos

### Acesso e transporte
- RF-01: o painel atende em HTTPS na porta 443, pelo próprio binário. Sem HTTP, exceto a porta 80 no modo com domínio, que responde só ao desafio do Let's Encrypt e redireciona o resto para HTTPS.
- RF-02: dois modos de certificado, por configuração: `acme` (domínio + Let's Encrypt) e `proprio` (autoridade certificadora interna gerada na primeira execução). Sem domínio definido, vale `proprio` (ADR 0007).
- RF-03: pelo IP do hub na VPN, o painel sempre apresenta certificado da autoridade interna, nos dois modos. A CLI exporta o certificado da autoridade para instalação nos navegadores (spec 009).
- RF-04: a lista de IPs autorizados é aplicada em duas camadas: no firewall (spec 004) e na aplicação. A aplicação usa o endereço de origem da conexão e ignora cabeçalhos como `X-Forwarded-For`.
- RF-05: Admin gerencia a lista de IPs autorizados (endereço ou bloco, descrição), com as proteções contra trancar a si mesmo da spec 004.

### Login
- RF-06: login com e-mail e senha, seguido de código TOTP. Só entra no painel quem tem papel `operador` ou `admin` e está `ativa`.
- RF-07: TOTP obrigatório (RFC 6238, 6 dígitos, 30 segundos, tolerância de um passo para cada lado). Um mesmo código não é aceito duas vezes.
- RF-08: no primeiro login, a pessoa define a senha (a partir de uma senha provisória de uso único, válida por 24 horas, gerada pelo Admin ou pela CLI), cadastra o TOTP e recebe 10 códigos de recuperação de uso único, exibidos uma única vez.
- RF-09: senha com no mínimo 12 caracteres, sem regras de composição, recusando as senhas de uma lista embutida das 10 mil mais comuns e as que contenham o e-mail ou o nome da pessoa.
- RF-10: limite de tentativas: 5 por minuto por IP de origem; 10 falhas em 15 minutos bloqueiam a conta por 15 minutos, dobrando a cada novo bloqueio até 1 hora. Cada bloqueio gera alerta no Telegram e registro de auditoria.
- RF-11: a resposta a uma falha de login é a mesma para e-mail inexistente, senha errada, conta sem papel e conta bloqueada, e leva o mesmo tempo (cálculo de senha sempre executado).
- RF-12: trocar a senha, redefinir o TOTP, mudar o papel ou suspender a pessoa encerra todas as sessões dela.
- RF-13: Admin pode redefinir senha e TOTP de outra pessoa (gera senha provisória; ação auditada). Ninguém redefine o próprio TOTP sem informar um código atual ou um código de recuperação. Último recurso: CLI na VPS.
- RF-14: ações sensíveis pedem a senha de novo se a última confirmação tiver mais de 15 minutos: mudar papel, redefinir credenciais de outra pessoa, editar a lista de IPs, remover site ou pessoa, gerar novo script de site.

### Sessão
- RF-15: sessão guardada no servidor. O cookie carrega só um identificador aleatório de 256 bits; o banco guarda o seu resumo SHA-256.
- RF-16: cookie `__Host-cxsid`, com `HttpOnly`, `Secure`, `SameSite=Strict`, `Path=/`.
- RF-17: a sessão expira com 12 horas de inatividade ou 7 dias de vida, o que vier primeiro. O identificador é trocado no login. Sair apaga a sessão no servidor.
- RF-18: cada pessoa vê as próprias sessões ativas (IP, navegador, início) e pode encerrá-las.

### Autorização
- RF-19: negar por padrão. Toda rota declara o papel mínimo no registro; rota sem declaração não é servida.
- RF-20: papéis:

| Ação | Operador | Admin |
|---|---|---|
| Ver sites, redes, equipamentos, grupos, pessoas, equipes, conectados, histórico, alertas | sim | sim |
| Rodar teste de alcance | sim | sim |
| Ver a própria conta e sessões; trocar a própria senha e TOTP | sim | sim |
| Criar, editar, desativar, remover sites, redes, equipamentos, grupos | não | sim |
| Gerar script de site | não | sim |
| Criar, editar, suspender, remover pessoas e equipes; criar e revogar dispositivos | não | sim |
| Ver configuração sem chave de dispositivo | não | sim |
| Ver auditoria | não | sim |
| Editar lista de IPs e configurações | não | sim |

- RF-21: a verificação de papel acontece no servidor, em cada requisição, inclusive nos fragmentos HTMX. Esconder um botão não é controle.

### Proteções web
- RF-22: toda requisição que altera estado usa POST e exige token anti-CSRF ligado à sessão (campo de formulário ou cabeçalho enviado pelo HTMX), além da verificação do cabeçalho `Origin`. GET nunca altera estado.
- RF-23: cabeçalhos em todas as respostas: `Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'`; `X-Content-Type-Options: nosniff`; `Referrer-Policy: no-referrer`; `Permissions-Policy` negando câmera, microfone e localização; `Strict-Transport-Security` de 1 ano no modo `acme`.
- RF-24: nenhum script ou estilo embutido na página; todos os arquivos estáticos (inclusive o HTMX) são servidos pelo próprio binário. O HTMX é configurado sem avaliação de código (`allowEval` desligado).
- RF-25: toda saída usa o escape automático do `html/template`. Não se marca conteúdo vindo de usuário como HTML confiável.
- RF-26: toda entrada é validada no servidor por tipo, tamanho e lista de caracteres. Corpo de requisição limitado a 64 KB. Só os campos esperados são lidos.
- RF-27: identificadores em URL são ULIDs, não sequenciais.
- RF-28: páginas com segredo (script de site, configuração de dispositivo, códigos de recuperação, senha provisória) são respostas diretas a um POST, com `Cache-Control: no-store`, e não podem ser reabertas.
- RF-29: erros mostram mensagem genérica com um identificador de correlação; o detalhe vai para o log. Nunca se mostra rastro de pilha.

### Interface
- RF-30: páginas geradas no servidor, com HTMX para atualizar trechos (conectados, estado do site após colar o script, resultado do teste de alcance) sem recarregar.
- RF-31: telas: entrar; painel inicial (resumo: sites conectados e offline, pessoas conectadas, alertas abertos, pendências); sites; grupos; pessoas; equipes; conectados; histórico; alertas; auditoria; lista de IPs; minha conta; sobre (versão, saúde).
- RF-32: utilizável em celular (largura a partir de 360 px) e por teclado; contraste mínimo AA.
- RF-33: o painel se apresenta com um **nome de exibição** configurável, mostrado em três lugares: o título de todas as páginas (`<title>`), a tela de entrar e o cabeçalho das páginas com sessão.
  - O valor vem do campo `display_name` da seção `[web]` do `config.toml`. Ausente ou vazio, vale `CxNetVPN`.
  - É texto puro de até 60 caracteres (contados em caracteres Unicode, não em bytes), sem caractere de controle (o que inclui quebra de linha e tabulação); os espaços das pontas são descartados. Valor fora dessas regras impede o serviço de iniciar, com erro que aponta o campo.
  - Sai sempre pelo escape automático (RF-25).
  - O nome real do provedor não é fixo no código nem escrito em arquivo versionado, teste ou exemplo (spec 002, "Dados reais"): existe só no `config.toml` da VPS (spec 010, RF-25).
  - Fora desses três lugares e do prefixo das mensagens de alerta (spec 008, RF-28), o sistema se identifica pelo nome neutro `CxNetVPN`: certificados, `/healthz`, emissor do TOTP, nomes de arquivo gerados e o comentário que marca os itens do script RouterOS (spec 005).

### Não funcionais
- RNF-01: TLS 1.2 no mínimo.
- RNF-02: Argon2id com 19 MiB de memória, 2 iterações, 1 linha de execução; no máximo 2 cálculos simultâneos (protege a RAM da VPS).
- RNF-03: segredo do TOTP gravado cifrado (AES-256-GCM) com chave que fica em `/etc/cxnetvpn/app.key`, fora do banco. Códigos de recuperação e senha provisória gravados só como resumo.
- RNF-04: páginas do painel respondem em menos de 300 ms (p95) com 50 sites e 30 dispositivos.
- RNF-05: nenhum segredo em URL, log ou auditoria.

## Comportamento

### Casos de erro e bordas

| Situação | Comportamento |
|---|---|
| Origem fora da lista de IPs (aplicação) | Conexão encerrada sem resposta de conteúdo; contador no log |
| Sessão expirada em requisição HTMX | Resposta que instrui o HTMX a redirecionar para a tela de entrar |
| Token anti-CSRF ausente ou inválido | 403 genérico; registro no log |
| Operador chamando rota de Admin | 403 genérico; registro de auditoria `acesso negado` |
| Relógio do aparelho da pessoa fora de sincronia | TOTP falha; a tela orienta a conferir a hora do aparelho |
| Todos os códigos de recuperação usados | Aviso no painel para gerar novos |
| Renovação do certificado falhando | Aviso no painel e no `/healthz` com 14 dias de antecedência |

### Registro de segurança

São registrados em auditoria (spec 008), com IP e navegador, sem nenhum segredo: login com sucesso, falha de login, bloqueio, saída, troca de senha, cadastro e redefinição de TOTP, uso de código de recuperação, acesso negado, confirmação de senha em ação sensível.

## Interfaces e contratos

- Sem API JSON. Fragmentos HTMX são HTML e seguem as mesmas regras de autorização e CSRF.
- `GET /healthz`: sem login, sujeito à lista de IPs (spec 010).
- Interfaces em `internal/core/`: `Authenticator`, `SessionStore`, `RoleChecker`.
- Banco: `people` (papel, resumo da senha, segredo TOTP cifrado), `sessions`, `recovery_codes`, `login_attempts`, `allowed_ips` em [database/sqlite/](../database/sqlite/README.md).
- Configuração (`config.toml`, seção `[web]`): `tls_mode` (`acme` ou `proprio`), `domain`, `listen`, `session_idle`, `session_max`, `display_name` (opcional; RF-33).

## Dados

- Sessões: até expirar. Tentativas de login: 24 horas. Demais conforme a spec 001.
- Chave da aplicação (`app.key`) e chave da autoridade interna: arquivos `0600` em `/etc/cxnetvpn/`, incluídos no backup cifrado.

## Critérios de aceite
- [ ] Teste: uma varredura do registro de rotas falha se alguma rota não declarar papel mínimo.
- [ ] Teste: para cada rota de Admin, uma requisição de Operador recebe 403; sem sessão, redireciona para entrar.
- [ ] Teste: POST sem token anti-CSRF ou com `Origin` de outro site é recusado.
- [ ] Teste: a 11ª falha em 15 minutos bloqueia a conta; a resposta e o tempo são iguais para e-mail inexistente e senha errada (diferença menor que 50 ms na média de 20 tentativas).
- [ ] Teste: o mesmo código TOTP é recusado na segunda vez.
- [ ] Teste: trocar a senha encerra as outras sessões da pessoa.
- [ ] Teste: todas as respostas têm os cabeçalhos de RF-23; nenhuma página contém script ou estilo embutido.
- [ ] Teste: senha de 11 caracteres e senha da lista de comuns são recusadas.
- [ ] Teste: a página de configuração de dispositivo não pode ser reaberta por GET nem por reenvio.
- [ ] Teste: requisição com `X-Forwarded-For` de IP autorizado, vinda de IP não autorizado, é recusada.
- [ ] Teste de ponta a ponta: primeiro login completo (senha provisória → nova senha → TOTP → códigos de recuperação → painel).
- [ ] Teste: com `display_name` fictício (`Provedor Exemplo - VPN de Gerência`), o título, a tela de entrar e o cabeçalho mostram esse valor; sem o campo, mostram `CxNetVPN`; um valor contendo `<b>` sai escapado; um valor de 60 caracteres acentuados é aceito, e um de 61 caracteres ou com quebra de linha impede a carga da configuração.

## Fora de escopo
- Login por provedor externo (Google, Microsoft), WebAuthn.
- Recuperação de senha por e-mail (não há envio de e-mail no sistema).
- API para integrações.
- Tema escuro e personalização visual (logotipo, cores). A única personalização é o nome de exibição de RF-33.

## Decisões relacionadas
- [0001 — Decisões iniciais](decisions/0001-decisoes-iniciais.md)
- [0006 — Painel HTTPS público com lista de IPs](decisions/0006-painel-https-publico-com-lista-de-ips.md)
- [0007 — Endereço público do hub sem domínio definido](decisions/0007-endereco-publico-do-hub.md)
