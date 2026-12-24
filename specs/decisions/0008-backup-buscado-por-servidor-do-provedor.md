# 0008 — Backup buscado por servidor do provedor

Status: aceita
Data: 2026-12-24

## Contexto

O hub é único e precisa ser reconstruído em até 1 hora, com perda máxima de 24 horas. Para isso o backup diário tem de ficar fora da VPS. O backup contém a chave privada do hub, sem a qual todos os sites teriam de ser reconfigurados.

## Decisão

- Backup diário, gerado pelo próprio serviço, **cifrado com `age` para uma chave pública**. A chave de leitura fica só com o humano, fora da VPS e fora do servidor de backup.
- **Um servidor do provedor busca o backup por SSH** todos os dias, com um usuário restrito que só lê o diretório de backups. Retenção de 30 dias no destino e de 7 dias na VPS.
- A VPS registra cada busca e alerta se nenhuma ocorrer em 48 horas.
- Restauração testada automaticamente na verificação completa e ensaiada a cada 3 meses.

A recomendação técnica era enviar o backup para um armazenamento de objetos **fora da Oracle e fora da rede do provedor**. O responsável preferiu manter o dado em um servidor próprio.

## Alternativas consideradas

- **Armazenamento de objetos em outro provedor:** sobrevive à perda da conta Oracle e segue acessível com a fibra rompida.
- **Object Storage da própria Oracle:** se a conta gratuita for encerrada, hub e backup somem juntos.
- **Dois destinos:** mais seguro, mais configuração.

## Consequências

- **Risco aceito:** o servidor de backup está na rede do provedor. Durante um rompimento, que é quando a reconstrução do hub seria mais urgente, ele pode estar inacessível para quem conduz a reconstrução. Mitigação sugerida no roteiro: manter também uma cópia recente do arquivo cifrado com o responsável (o arquivo é inútil sem a chave de leitura).
- O modelo de busca (o servidor do provedor inicia a conexão) evita guardar na VPS uma credencial de acesso à rede do provedor.
- O servidor de backup precisa estar na lista de IPs autorizados para o SSH.
- A perda da chave de leitura torna todos os backups inúteis. O roteiro exige guardá-la em dois lugares.
- Gatilho para rever: primeiro ensaio de reconstrução em que o backup não esteja alcançável, ou perda de um backup.
