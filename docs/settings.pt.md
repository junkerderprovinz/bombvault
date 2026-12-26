# Definições

As **Definições** são quinze mosaicos. Cada mosaico é uma página de cartões, e cada alteração é escrita à medida que a fazes, com um breve clarão no controlo, ou um abanão quando o servidor a recusa. Algumas janelas mantêm um botão **Guardar** porque guardá-las a meio seria arriscado, por exemplo um início de sessão ou a palavra-passe de acesso. As explicações estão nos balões (i) ao lado de cada controlo.

Carrega em `/` em qualquer ponto das definições para pesquisar em todas elas, também pelos nomes que as páginas tinham em versões anteriores. Ctrl+K (Cmd+K no Mac) abre a pesquisa rápida em todas as páginas, definições e entradas. A ordem dos mosaicos pode ser mudada em **Aspeto**. Onde uma coluna de mosaicos ao lado da página a apertaria, como numa janela com cerca de 1200 píxeis de largura, os mosaicos passam a uma faixa por cima da página que desliza para os lados. Num telemóvel os mosaicos são uma lista, e cada um abre a sua própria página.

![As Definições com o mosaico Geral aberto.](assets/screenshots/getting-started/settings-rail-dark.png#only-dark)
![As Definições com o mosaico Geral aberto.](assets/screenshots/getting-started/settings-rail-light.png#only-light)

Esta página lista cada mosaico e os seus cartões, e liga à página que explica cada um em profundidade.

## Geral {#general}

- **Secções** liga ou desliga cada secção: **Containers**, **VMs**, **Flash**, **Pastas**, **Conjuntos de dados ZFS** e **Auto-backup**. Uma secção desligada não é copiada por nenhum agendamento, nem pelo plano próprio de uma entrada, e as suas entradas não contam. **Fazer backup agora** continua a funcionar. O **Flash** só aparece no Unraid.
    - **Despejos automáticos das bases de dados** aplica-se a todos os containers. Tudo o que afeta um só container está na página dele. Vê [Despejos da base de dados](backups.md#database-dumps).

## Aspeto {#look}

- **Aspeto**: **Idioma** (42 idiomas), **Mostrar velocidades em** (**MB/s** ou **Mbit/s**), **Tema** (**Escuro**, **Claro** ou **Sistema**) com **OLED** por baixo, que dá preto verdadeiro aos ecrãs OLED e AMOLED enquanto o tema escuro está visível, **Cantos**, **Animação** (**Desativado**, **Subtil**, **Selvagem** ou **Furioso**), **Notificações discretas**, que esconde avisos de sucesso como as confirmações de gravação, e **Ordem das páginas de definições**, onde seguras um mosaico e o arrastas para o lugar, ou usas Alt e as setas.
- **Rótulos**: quanto de um controlo é mostrado, em separado para **Botões**, **Barra lateral**, **Separadores** e **Barra inferior**: **Texto**, **Texto e símbolo**, **Símbolo**, ou **Reativo**, que mostra só o símbolo e desliza as palavras quando apontas para ele. A **Barra lateral** afeta só a disposição de secretária e a **Barra inferior** só a do telemóvel.
- **Cores**: uma **Cor de destaque**, ou o **Modo arco-íris**, em que cada linha de uma lista tem a sua própria cor de uma paleta de oito. O Modo arco-íris acrescenta o **Modo disco**, em que as cores deslizam devagar para a seguinte, o **Modo reativo**, em que a cor de uma linha só aparece enquanto apontas para ela, ela corre ou está selecionada, a **Rotação de cores** e a própria **Paleta de cores**. A varinha no início das cores de destaque, **Cor do sistema**, usa a cor própria do teu dispositivo: Material You na app Android a partir do Android 12, e a cor do sistema no Firefox e no Safari. Só aparece onde o dispositivo tem uma cor assim.

O BombVault guarda o aspeto no servidor. Um navegador que chega pela primeira vez adota-o. **OLED** e **Cor do sistema** são a exceção: cada dispositivo guarda-os para si, já que dependem do seu ecrã. Quando o teu sistema pede menos movimento, isso ganha sempre à **Animação**.

## Notificações {#notifications}

**Notificações** com os resumos, **Comunicar backups em atraso** e o **Resumo semanal**, e **Canais**, uma lista de canais Unraid, ntfy, Gotify, Discord, Slack, Matrix, e-mail, Apprise, webhook e Healthchecks, cada um com o seu próprio interruptor, **Notificar** e **Enviar teste**. Vê [Notificações](notifications.md).

## Agendamento {#schedule}

**Semana**, **Backup total**, **Agendamentos por secção**, **Cópias externas por secção**, **Entradas agendadas**, **Ordem**, **Containers** e **Inatividade antes do backup**. Vê [Agendamentos](schedules.md).

## Destinos {#storage-locations}

- A lista dos teus destinos, com **Adicionar destino**. Um clique abre a página de um destino, vê [A página de um destino](offsite-recovery.md#location-page).
    - **Mostrar também na barra lateral** fixa a página Destinos na barra lateral.
- **Credenciais**: os inícios de sessão guardados com a estrela de predefinição, vê [Credenciais](offsite-recovery.md#sign-ins).
- **Destinos por secção**: o fluxo 3-2-1, em que cada linha é um interruptor, vê [Predefinições por secção](offsite-recovery.md#placement-defaults).
- **Repositórios**: repositórios feitos para entradas individuais, vê [Localização por entrada](offsite-recovery.md#placement).
- **Durante quanto tempo guardar** mostra **O que a próxima execução iria remover**, por repositório e por entrada, antes de acontecer. Não muda nada e não bloqueia nada, por isso responde mesmo enquanto um backup corre.
- **Cópias externas**: uma linha por secção com **Testar ligação**, **Replicar agora** e **Configurar** ou **Editar**, e **Sem cópias externas** enquanto nenhuma secção copiar para fora, vê [Cópias externas](offsite-recovery.md#off-site-copies).
- **Largura de banda externa**: **Limite de envio** e **Limite de receção** para todas as cópias. 0 significa sem limite.

O cartão **Streaming**, que baixa o limite de envio enquanto o Plex, o Jellyfin ou o Emby transmitem, fica na própria página Destinos.

## Restauro {#restore}

- **Pastas de restauro**: a **Pasta de restauro predefinida** para uma restauração para uma pasta, com **Subpasta por secção** e uma **Exceção** por secção. Vê [Para onde vai uma restauração para uma pasta](restore.md#folders).
- **Registries de containers**: inícios de sessão para registries privados, por exemplo uma imagem `ghcr.io` reservada a patrocinadores. Uma restauração usa-os para transferir uma imagem em falta, e uma atualização depois do backup para verificar se há uma mais recente. As imagens públicas são transferidas sem eles. **Adicionar registry** oferece registries públicos, alojados por ti, os de um fornecedor de nuvem e **Outro registry** para qualquer endereço.
- **Para emergências**: **Descarregar kit de recuperação**, que precisa de uma palavra-passe de acesso. Vê [Kit de recuperação](offsite-recovery.md#recovery-kit).
    - Uma ligação à página **Restauração**.

## Verificação {#verify}

- **Verificar os backups**: o resultado do último `restic check` por secção, com **Desbloquear** e **Podar** em **Mais** em cada linha. **Desbloquear** limpa um bloqueio antigo e deixa ficar um que ainda está a ser renovado, e **Podar** aplica as regras de retenção a pedido.
- **Verificações automáticas**: a verificação de restauro agendada com a sua **Amostra de dados** e alvos de teste, o **Teste de arranque**, que também restaura um container numa cópia isolada e o arranca, o **Teste DR externo agendado** e **Verificar proteção contra eliminação**, o teste de adulteração agendado. Vê [Testes DR](offsite-recovery.md#dr-drills) e [Teste de adulteração](offsite-recovery.md#tamper-test).
- **Anomalias**: a deteção, a sensibilidade e que achados enviam uma mensagem. Vê [Anomalias](anomalies.md).

## Instantâneos {#snapshots}

- Os **Agendamentos de instantâneos** criam instantâneos de um conjunto de dados ZFS, de um subvolume btrfs ou de uma VM e guardam os mais recentes. Um agendamento só remove instantâneos que ele próprio criou, e nunca um que estejas a reter ou tenhas renomeado.
- Uma ligação à página **Instantâneos**, que lista todos os instantâneos ZFS, btrfs e de VMs no servidor, incluindo os de outras ferramentas. É aí que os crias, renomeias, reténs e eliminas. Um instantâneo fica no mesmo disco que os dados e perde-se com ele, por isso não substitui um backup.
    - **Mostrar também na barra lateral** fixa a página Instantâneos na barra lateral.

## Instâncias {#instances}

- **Vários servidores** liga as partes de um grupo: **Instâncias**, a página com um cartão para cada membro, **Recetor** e **Recolha**. Vê [Instâncias e funções](offsite-recovery.md#roles).
    - Uma ligação à página Instâncias, com as partes que estão ligadas.
    - **Mostrar também na barra lateral** fixa a página Instâncias na barra lateral.

## Segurança {#security}

O cartão **Início de sessão**:

- **Palavra-passe**: a palavra-passe de acesso, de qualquer comprimento. Abaixo de 12 caracteres a página sugere uma mais longa. Mudá-la ou limpá-la pede a atual e, com a autenticação de dois fatores ligada, o código.
- **Autenticação de dois fatores**: um código de uma aplicação de autenticação por cima da palavra-passe, com oito códigos de recuperação mostrados uma só vez.
- **Chaves de acesso**: inicia sessão com uma chave no telemóvel, no portátil ou numa chave de segurança. Precisam de um nome de domínio verdadeiro e de um certificado em que o navegador confie.
- Com uma palavra-passe definida, podes desligar **Exigir início de sessão**, e todos na tua rede abrem o BombVault sem ela. O que ele guarda continua encriptado.
- **Endereço desta instância**: onde abre o BombVault, por exemplo `https://bombvault.example.com`. As chaves de acesso e os serviços de início de sessão regem-se por ele.

O cartão **Encriptação**:

- Se a palavra-passe encripta o que o próprio BombVault guarda, e os códigos de recuperação que o abrem noutra máquina. Vê [Uma palavra-passe para tudo](configuration.md#one-password).
- **Encriptar backups**, ligado por predefinição.
- **Abrir os backups com a tua palavra-passe**, ligado por predefinição: depois de uma perda total, a tua palavra-passe basta para chegares aos backups. O cartão diz que destinos ainda estão à espera dela. Vê [Abrir os backups com a palavra-passe](configuration.md#password-opens-backups).
- **Kit de recuperação**: **Abrir** leva a **Definições, Restauro**, onde o descarregas.

Várias coisas precisam de uma palavra-passe de acesso, como o kit de recuperação e os depósitos de chaves. Vê [Modelo de segurança](configuration.md#security-model).

## Emparelhamento {#pairing}

**Emparelhamento** com os cartões de passos e **Gerar frase** ou **Introduzir frase**. Assim que o BombVault tem uma frase, o cartão **Esta instância** reúne o nome dela, **Mostrar frase** e **Alterar**, e as mesmas palavras trazem as tuas instâncias, os teus telemóveis e as outras apps da família. **Sair do grupo** tira o BombVault do grupo, e o emparelhamento com os teus outros dispositivos e apps termina. Por baixo vêm os dispositivos à espera de **Aprovar**, os membros nos cartões da página Instâncias, as outras apps do grupo com um interruptor para cada permissão entre as apps e **Devolver backups às apps**, e o cartão **Relay** com as suas três formas e **O que o relay vê**. Vê [Emparelhar instâncias](offsite-recovery.md#pairing) e [Outras apps do grupo](offsite-recovery.md#fortress).

## Integrações {#integrations}

- **Servidor MCP**: chaves para assistentes de IA, **Escolher um cliente** e o registo de cada chave. Vê [Servidor MCP](mcp.md).
- **Tokens da API**: tokens com nome para scripts e painéis. Vê [Tokens](api.md#tokens).
- **Serviços**: **Home Assistant** por MQTT, **Encontrar na rede** (mDNS como `bombvault.local`) e **Expor /metrics** para o Prometheus, com um **Token de scrape (opcional)**. Vê [Home Assistant](api.md#home-assistant) e [Encontrar o BombVault na rede](api.md#mdns).
- **Widget de painel**: um token só de leitura e um endereço para qualquer painel que mostre um iframe, como o Homepage ou o Heimdall, só com o registo de atividade em direto. Vê [Widget de painel](api.md#dashboard-widget).
- **SSH do anfitrião**: a chave pública do BombVault e **Testar ligação**, para os backups de VMs e de conjuntos de dados ZFS e para as notificações do Unraid. Vê o [guia de backup de VMs](vm-backup-ssh-setup.md).

## Aplicações {#apps}

- **App para Android**: o APK da versão que o teu servidor corre, com um código QR, e a entrada no F-Droid. Vê [Aplicação Android](android.md#install).
- **ParleyPort**: o container de relay com o seu template Unraid e o comando Docker que o inicia.
- **TollRoll**: um único mosaico no painel do Unraid para o BombVault e as outras apps do teu grupo. Instala-o a partir das Community Applications e deixa-o entrar no grupo. Lê as apps através do grupo e não precisa de token. Vê [Outras apps do grupo](offsite-recovery.md#fortress).

## Sistema {#system}

- **Cópias automáticas**: O BombVault guarda uma cópia das suas próprias configurações todos os dias às 03:00 e mantém os últimos sete ficheiros. Os dias, a hora, a quantidade e a pasta mudam-se no cartão. **Exportar configurações** e **Importar configurações** fazem o mesmo à mão: toda a tua configuração como um ficheiro JSON portátil, com ou sem as credenciais. A importação mostra primeiro **Este ficheiro contém** e deixa de fora as ligações a destinos que já não existem. Com uma palavra-passe de início de sessão definida, o ficheiro fica bloqueado com ela, e o interruptor **Credenciais** decide se vão incluídas. Vê [Configurações portáteis](configuration.md#portable-settings-export-and-import).
- **Desempenho**: **Threads do CPU**, **Limite de tamanho da cache** para a cache do restic em `/config`, e **Limite de memória por backup**, um limite suave que faz um backup grande abrandar em vez de ser morto por falta de memória.

## Info {#info}

- **Versão**: a versão do BombVault e o ponto das suas atualizações. **Procurar atualizações** pergunta ao GitHub pela versão mais recente. **Novidades** conta as alterações que ainda não viste e abre uma janela que as lista. Quando espera uma versão mais nova, mostra em vez disso as notas dessa versão, e **Como atualizar** abre [Atualizar](getting-started.md#update).
- **Componentes**: rclone, restic e GlimStone, nas versões que esta versão traz. Cada número abre a versão mais recente do seu projeto.
- **Ajuda**: o **Manual** abre esta documentação, e o **Relatório de erro** descarrega um ZIP com dados ocultados para um issue do GitHub. Precisa de uma palavra-passe de acesso.
- **Sobre**: o projeto, a sua licença e como contactar o autor.
