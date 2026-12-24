# Nós

Um nó é outro BombVault que se juntou ao teu com a frase de doze palavras, por exemplo num VPS, num pequeno servidor em casa de um amigo ou num computador com a [aplicação de ambiente de trabalho](desktop.md). O BombVault a que se juntou, a que esta página chama **instância base**, pode planear os seus backups: do que faz backup, quando e para onde vão os backups. Geres o nó a partir da interface web da instância base, ao lado das tuas próprias entradas.

![O cartão do nó vps-falkenstein na página Instâncias: Ligada, a sua versão, os seus backups no servidor recetor e quando cada secção faz backup.](assets/screenshots/nodes/card-dark.png#only-dark)
![O cartão do nó vps-falkenstein na página Instâncias: Ligada, a sua versão, os seus backups no servidor recetor e quando cada secção faz backup.](assets/screenshots/nodes/card-light.png#only-light)

## Como funciona {#how-it-works}

- **O nó cria a sua própria chave.** Quando a instância base o acolhe, o nó cria a chave de que derivam a sua ligação e os seus backups e entrega à instância base uma cópia pelo grupo, selada de forma que só ela a possa abrir. Com essa cópia, a instância base chega ao nó e abre os seus backups.
- **O nó não precisa de nenhuma porta aberta.** A instância base e o nó falam pelo relay através de uma ligação privada só deles. A instância base inicia cada chamada e assina-a, e o nó não lhe pede nada além do seu olá. O único destino que precisa de uma porta aberta é [guardar os backups no nó](#keep-on-node).
- **Os backups nunca passam pelo relay.** O nó envia-os diretamente para o sítio que escolheste: o servidor recetor da instância base, um dos seus destinos ou um rest-server no próprio nó.
- **A instância base planeia os backups do nó.** Enquanto a instância base planeia um nó, inicia os seus backups, acompanha como correm e envia os alertas. Com **Deixar este servidor planear** desligado, o nó continua membro do grupo e faz backup segundo o seu próprio plano.
- **Um servidor faz backup de containers e conjuntos de pastas, um computador faz backup de pastas.** As VMs, a unidade flash, os conjuntos de dados ZFS e o auto-backup ficam para as instalações completas.
- **Os nós adicionados com um ficheiro compose continuam a funcionar.** Um nó assim mantém a sua `APP_KEY` e o seu `NODE_HOME`, e esta página também se aplica a ele. Os nós novos juntam-se com a frase.

A ligação usa o relay próprio da instância base quando o seu grupo tem um, e caso contrário o relay do projeto.

## Antes de começar {#before-you-start}

- **Uma palavra-passe de início de sessão na instância base.** As doze palavras só aparecem depois de voltares a iniciar sessão com a palavra-passe, vê [Início de sessão](configuration.md#login). Libertar um nó e abrir as suas entradas também exigem um início de sessão.
- **BombVault na nova instância.** Num servidor, instala-o como descreve a [Introdução](getting-started.md#generic-docker-host). Num computador com Windows ou Linux, instala a [aplicação de ambiente de trabalho](desktop.md#install). Um BombVault que tem nós próprios não pode tornar-se ele próprio um nó.
- **Um sítio para os backups**, um dos três descritos em [Para onde vão os backups](#placement). O servidor recetor é a escolha mais segura, porque lá o nó não consegue apagar nada.

## Adicionar um nó {#add}

1. Na instância base, abre **Instâncias** e escolhe **Adicionar** em baixo à direita.
2. **Tipo.** Escolhe **Servidor com BombVault** ou **Computador** e escolhe **Seguinte**. Enquanto a secção **Conjuntos de dados ZFS** estiver ligada, a janela também oferece **Servidor ZFS**, que não corre o BombVault e é alcançado por SSH, vê [Enviar para um servidor ZFS](zfs-datasets.md#replica-push).
3. **Frase.** Escolhe **Mostrar frase** e volta a iniciar sessão se a instância base o pedir. Aparecem as doze palavras, e **Copiar** põe-nas na área de transferência. Se a instância base ainda não estiver em nenhum grupo, escolhe antes **Gerar frase**. Depois introduz as palavras na nova instância:

    - **Num servidor**, abre lá a interface web do BombVault, vai a **Definições, Emparelhamento**, escolhe **Introduzir frase** e introduz as doze palavras.
    - **Num computador**, escolhe **Ligar ao meu servidor** no primeiro arranque da aplicação de ambiente de trabalho, ou mais tarde **Introduzir frase** em **Definições, Emparelhamento**, vê [Juntar-se a um servidor](desktop.md#join).

    A janela espera com **À espera que o servidor se junte…** e depois diz **vps-helsinki juntou-se a este servidor.** Escolhe **Seguinte**.

4. **Planeamento.** **Deixar este servidor planear** está ligado. Escolhe para onde vão os backups e preenche o que esse sítio pede. **Faz backup todos os dias às** é a hora a que as duas secções começam. A instância base sugere meia hora depois dos seus próprios backups de containers, para que os dois não usem os mesmos discos ao mesmo tempo. Mais tarde podes dar a cada secção o seu próprio plano no cartão.

    ![O passo Planeamento: o servidor recetor escolhido, Endereço para os nós preenchido com um endereço https e Faz backup todos os dias às 03:00.](assets/screenshots/nodes/add-placement-dark.png#only-dark)
    ![O passo Planeamento: o servidor recetor escolhido, Endereço para os nós preenchido com um endereço https e Faz backup todos os dias às 03:00.](assets/screenshots/nodes/add-placement-light.png#only-light)

5. Escolhe **Concluído**. A instância base guarda o plano, diz ao nó para onde vão os seus backups, verifica que ele lá chega e diz **Os backups vão para https://backup.tower.example.org.**

Com **Deixar este servidor planear** desligado, depois de **Concluído** o nó continua membro do grupo e segue com o seu próprio plano. O seu cartão tem o mesmo interruptor para ligar o planeamento mais tarde. Enquanto a instância base planeia o nó, o agendamento próprio do nó salta os seus containers e pastas, e é a instância base que os inicia.

Um computador funciona da mesma maneira, com duas diferenças: só faz backup de pastas, por isso **Faz backup todos os dias às** inicia as suas pastas, e não pode guardar ele próprio os seus backups. Se o endereço do servidor recetor só funcionar dentro da tua rede de casa, o passo avisa. Um portátil fora de casa adia então os backups até voltar a casa ou se ligar por VPN.

### Exemplo: um VPS que faz backup para o servidor recetor {#example-vps}

A instância base é uma máquina Unraid chamada `tower` que corre o [servidor recetor](offsite-recovery.md#receiving-server). Um proxy reverso publica-o como `https://backup.tower.example.org`. O VPS `vps-helsinki` corre o Nextcloud e o Caddy, com os dados em `/srv/appdata`.

1. No VPS, arranca o BombVault com o ficheiro compose genérico, com o volume Host Data e o `HOST_SOURCE_ROOT` definidos para `/srv/appdata` e uma `APP_KEY` própria, vê [A única definição obrigatória](getting-started.md#the-one-required-setting). A porta fica ligada a `127.0.0.1`, por isso a interface web fica fora da internet:

    ```yaml
    services:
      bombvault:
        image: junkerderprovinz/bombvault:latest
        restart: unless-stopped
        hostname: vps-helsinki
        container_name: bombvault
        volumes:
          - ./config:/config
          - /var/run/docker.sock:/var/run/docker.sock
          - /srv/appdata:/host/user
        environment:
          APP_KEY: "<64 hex characters>"
          PLATFORM: generic
          HOST_SOURCE_ROOT: /srv/appdata
        ports:
          - "127.0.0.1:3443:3443"
    ```

2. `docker compose up -d`, depois abre um túnel com `ssh -L 3443:localhost:3443 vps-helsinki` e abre `https://localhost:3443` no teu computador.
3. Em `tower`: **Instâncias**, **Adicionar**, **Servidor com BombVault**, **Seguinte**, **Mostrar frase**. No VPS: **Definições, Emparelhamento**, **Introduzir frase**, e introduz as doze palavras.
4. Uns segundos depois, a janela em `tower` diz **vps-helsinki juntou-se a este servidor.** Escolhe **Seguinte**.
5. Escolhe **Servidor recetor desta instância** e escreve `https://backup.tower.example.org` em **Endereço para os nós**. Os containers da instância base fazem backup às 02:30, por isso a janela sugere as 03:00. Deixa ficar e escolhe **Concluído**.
6. Às 03:00 a instância base inicia os backups do nó. Na manhã seguinte, o cartão de `vps-helsinki` em **Instâncias** mostra o seu último backup, e **Backups** lista os seus containers numa secção própria.

A forma como o BombVault encontra os dados de um container num host Docker simples está descrita em [Deteção das fontes de backup](configuration.md#backup-source-detection).

## Para onde vão os backups {#placement}

Cada nó tem um único destino para as suas duas secções. **Alterar destino** no cartão muda-o assim que o nó está online. O sítio novo recebe repositórios novos, e os backups no sítio antigo ficam onde estão.

### Servidor recetor desta instância {#to-receiver}

O nó escreve no servidor recetor da instância base em modo append-only: pode adicionar backups, mas não pode apagar nenhum. Recebe lá um início de sessão próprio, com o nome do nó, e um repositório por secção na sua própria pasta. A instância base junta a sua própria chave a cada repositório e poda-os ela mesma, já que o nó não pode.

Se a instância base ainda não tem servidor recetor, o passo di-lo e oferece **Configurar servidor recetor**. A instância base não precisa de nenhum grupo para isso. Escolhe uma pasta numa partilha e uma porta, carrega em **Configurar e continuar** e depois em **Concluído** quando a janela mostrar o servidor, e o passo continua com ele. Os detalhes estão em [Servidor recetor](offsite-recovery.md#receiving-server).

O nó chega ao servidor pelo **Endereço para os nós**, que defines no passo Planeamento ou na janela **Servidor recetor**. Um nó costuma enviar a partir da internet, por isso o endereço tem de ser um destes:

- `https://`, por exemplo atrás de um proxy reverso, do Pangolin ou de um túnel. Quando o servidor mostra um certificado próprio em vez de um de uma autoridade pública, cola-o em formato PEM em **Certificado**.
- `http://` com um endereço IP privado, como `10.0.0.5` numa ligação WireGuard ou `100.101.102.103` no Tailscale.

Um `http://` simples para um endereço público é recusado, porque o nó enviaria os backups pela internet sem encriptação. Quando mudas o endereço, a instância base avisa cada nó do recetor, e um nó que esteja ausente fica a saber assim que voltar.

### Um destino {#to-location}

O nó escreve num dos destinos da instância base a que consegue chegar sozinho: um serviço S3 ou um servidor REST, por `https://` ou num endereço privado. Os seus repositórios ficam lá em `bombvault-node-<node id>-containers` e `bombvault-node-<node id>-files`.

O nó inicia sessão com umas [credenciais guardadas](offsite-recovery.md#sign-ins) criadas para ele, que têm de ser diferentes das que a instância base usa para escrever nesse destino. Se a janela disser que não há nenhumas, adiciona-as primeiro. Com essas credenciais o nó costuma conseguir apagar o que está no destino, ao contrário do servidor recetor, e a janela avisa disso.

### Guardá-los no nó {#keep-on-node}

O nó guarda ele próprio os seus backups, atrás de um rest-server seu em modo append-only, e a instância base recolhe uma cópia de cada secção para o seu próprio armazenamento. Serve para um servidor a quem a instância base não pode oferecer espaço. É o único destino que precisa de uma porta aberta, e um computador não o oferece.

![O passo Planeamento com Guardá-los no nó escolhido, o endereço https://203.0.113.7:8443 e a nota sobre a porta aberta.](assets/screenshots/nodes/add-keep-dark.png#only-dark)
![O passo Planeamento com Guardá-los no nó escolhido, o endereço https://203.0.113.7:8443 e a nota sobre a porta aberta.](assets/screenshots/nodes/add-keep-light.png#only-light)

1. Em **Endereço do nó**, escreve onde a instância base chega ao nó: o seu endereço público e uma porta livre, como `https://203.0.113.7:8443`, sem pasta a seguir. Usa `http://` só com um endereço privado, como acima.
2. O nó arranca o container `bombvault-node-rest-server` nessa porta, com os seus repositórios na pasta `bombvault-node` dentro de Host Data. Com `https://` cria um certificado para esse endereço, e a instância base fixa-o.
3. Abre a porta na firewall do nó, para que a instância base lá consiga chegar. Uma porta que outro container do nó já ocupe é recusada, com o nome desse container.

A instância base recolhe uma secção logo a seguir ao fim dos backups do nó nessa secção, e como reserva a cada hora e um quarto, mesmo com a **Recolha** desligada. O que a instância base recolheu fica com ela como qualquer [cópia recolhida](offsite-recovery.md#receiver), mesmo depois de o nó desaparecer. O nó poda os seus próprios repositórios quando a instância base lho pede, já que o seu rest-server não aceita eliminações, e os seus conjuntos de pastas deixam de fora a pasta `bombvault-node`, para que nunca faça backup dos seus próprios backups.

### Cópias externas com as da instância base {#copy-onward}

Liga **Copiar para fora do local com os backups desta instância** no passo Planeamento ou em **Alterar destino**, e a instância base copia os containers e os conjuntos de pastas do nó para os destinos para onde copiam os seus próprios Containers e Pastas, no mesmo plano. O nó não precisa de pasta nem de plano de cópia próprios para isto.

- As cópias ficam nos mesmos repositórios que as cópias da instância base, sob o host do nó. As regras da instância base nesse destino deixam-nas em paz, e a instância base guarda-as pela regra do nó, a mesma pela qual [poda os backups do nó](#schedule).
- A instância base lê os repositórios do nó com a sua própria chave e escreve com as suas próprias credenciais para o destino. O nó não recebe credenciais novas, e o servidor recetor continua append-only. Num nó que guarda ele próprio os seus backups, a instância base copia o que recolheu.
- Os repositórios do nó têm definições de chunker próprias, por isso as suas cópias partilham poucos dados com as da instância base nesse destino.
- Num destino append-only nada é podado, como nas cópias próprias da instância base. Um [repositório partilhado](offsite-recovery.md#shared-repository) não recebe cópias de um nó, porque o seu dono o poda pelas regras dos servidores do grupo.
- O cartão mostra **As cópias vão para** e os destinos. Uma cópia que falha é um erro no cartão e envia um alerta, vê [Acompanhar os teus nós](#watch).
- Desligado, a instância base não copia mais nada. As cópias que já lá estão ficam, e as regras da instância base continuam a deixá-las em paz.

#### Exemplo: um VPS copiado para o B2 com os containers da instância base {#example-copy-onward}

`tower` guarda 7 backups de cada container em **Durante quanto tempo guardar** e copia os seus Containers para um bucket B2 todas as noites às 04:00. O bucket guarda os últimos 14. `vps-helsinki` faz backup para o servidor recetor de `tower`, onde os seus backups são podados pelos mesmos 7. Com o interruptor ligado, `tower` copia às 04:00 também os containers do VPS para o bucket. O bucket tem então 14 backups de cada container de `tower` e 7 de cada container do VPS.

## Quando os nós fazem backup {#schedule}

A instância base gere o agendamento de cada nó que planeia. O cartão mostra um plano por secção, como **Containers** *Diariamente às 2:00* e **Pastas** *Semanal (dom) às 4:00*, e o cartão de um computador mostra só **Pastas**. Um clique abre o mesmo editor que em [Agendamentos](schedules.md#plans), e uma alteração fica guardada de imediato.

![O plano dos containers de um nó aberto a partir do cartão, com Desativado, Diário, Semanal, A cada N dias e Cron.](assets/screenshots/nodes/schedule-dark.png#only-dark)
![O plano dos containers de um nó aberto a partir do cartão, com Desativado, Diário, Semanal, A cada N dias e Cron.](assets/screenshots/nodes/schedule-light.png#only-light)

- **Um nó que esteve ausente** inicia os backups que perdeu assim que volta. A instância base verifica a cada cinco minutos. Um computador que esteve desligado ou em suspensão faz o mesmo.
- **A um nó ocupado** volta a perguntar-se cinco minutos depois.
- **Um computador adia um backup previsto** enquanto funciona com bateria, está numa rede com tráfego limitado, foi posto em pausa por quem está ao computador ou não consegue chegar ao sítio para onde vão os seus backups. O cartão mostra então **Backup à espera** com o motivo, como **Na bateria**, ao lado de **Último backup**.
- **Enquanto a instância base poda** os backups antigos de um nó, o nó não inicia nada até ela acabar. No servidor recetor e no próprio nó, esta janela abre todos os domingos às 03:00 e dura até seis horas. Num destino, segue o plano de cópia externa da instância base para esse destino. A instância base guarda os backups pela sua própria regra para a secção em **Durante quanto tempo guardar**, ou pela regra do destino quando este tem uma.
- **Na lista de execuções do nó**, os backups e os restauros que a instância base iniciou aparecem como iniciados por ela.

## Acompanhar os teus nós {#watch}

O cartão **Nós** na visão geral resume os teus nós: quantos estão ligados e quais têm erros ou anomalias em aberto ou estão inativos. Aparece assim que tens um nó. Um clique leva a **Instâncias**, onde cada nó tem um cartão próprio com o último backup e os erros.

![O cartão Nós na visão geral: um de três nós ligado, dois erros, uma anomalia e um nó inativo.](assets/screenshots/nodes/overview-card-dark.png#only-dark)
![O cartão Nós na visão geral: um de três nós ligado, dois erros, uma anomalia e um nó inativo.](assets/screenshots/nodes/overview-card-light.png#only-light)

A instância base envia um alerta por episódio pelos seus [canais de notificação](notifications.md), e o seguinte só depois de esse episódio terminar:

- **Um backup falhou**, por exemplo *BombVault: vps-helsinki: backup failed*, com a entrada e o motivo. Um backup posterior dessa entrada que corra bem termina o episódio.
- **O nó está fora de alcance**, por exemplo *BombVault: vps-helsinki is out of reach*. A instância base espera o tempo do interruptor de homem morto mais curto dos repositórios do nó, 26 horas se não o mudares, ou 6 horas enquanto o nó ainda não tem destino.
- **Uma cópia externa falhou**, por exemplo *BombVault: vps-helsinki: off-site copy failed*, quando a instância base não conseguiu copiar os backups do nó para um dos seus destinos. A próxima cópia que corra bem termina o episódio.

A monitorização do recetor da instância base trata também de cada repositório de um nó, com um interruptor de homem morto e um `restic check` diário às 04:00, vê [Recetor e recolhedor](offsite-recovery.md#receiver).

## As entradas de um nó {#entries}

Em **Backups**, as listas Containers e Pastas têm uma secção para cada nó por baixo das tuas próprias entradas, e um computador só tem uma na lista Pastas. O container do próprio nó não aparece. **Fazer backup agora** no menu de uma entrada inicia o backup dela no nó, e **Abrir** abre a sua página.

Na secção de um nó da lista Pastas, **Adicionar conjunto de pastas** adiciona um conjunto de pastas no nó, e **Editar** no menu de um conjunto altera-o. Ambos abrem a mesma janela que para os teus próprios conjuntos. O seletor de pastas dessa janela percorre as pastas do nó, mas não cria pastas novas lá.

![A secção do nó vps-falkenstein na lista Containers: nextcloud, nextcloud-db, caddy e uptime-kuma.](assets/screenshots/nodes/backups-section-dark.png#only-dark)
![A secção do nó vps-falkenstein na lista Containers: nextcloud, nextcloud-db, caddy e uptime-kuma.](assets/screenshots/nodes/backups-section-light.png#only-light)

A página de uma entrada de um nó diz **Em** e o nome do nó, e lista os seus backups. **Restaurar** num deles restaura a entrada no nó e substitui o que lá está agora. Para isso o container é parado, como na instância base.

![A página do nextcloud em vps-falkenstein com os seus backups e um botão Restaurar ao lado de cada um.](assets/screenshots/nodes/entry-dark.png#only-dark)
![A página do nextcloud em vps-falkenstein com os seus backups e um botão Restaurar ao lado de cada um.](assets/screenshots/nodes/entry-light.png#only-light)

Através da instância base chegas a uma lista fixa de rotas do próprio nó: os seus containers, conjuntos de pastas, execuções e anomalias, e o backup e restauro deles. As definições, as chaves e o armazenamento do nó ficam fora de alcance, e nada nessa lista apaga. Vê [Os nós na API](api.md#nodes).

## Voltar a ligar e libertar {#replace-release}

**Voltar a ligar** no cartão de um nó mostra outra vez as doze palavras, depois de um início de sessão com a palavra-passe. Usa-o quando o nó foi instalado de novo, no mesmo servidor ou noutro: instala lá o BombVault, introduz as palavras em **Definições, Emparelhamento** e desliga o servidor antigo, se ainda estiver a correr. O nó recebe a sua chave de volta pela ligação do grupo e encontra os seus backups. A instância base guarda de cada nó os conjuntos de pastas, os containers com o que é preciso para os recriar e as execuções, e devolve-lhe tudo isso antes do backup seguinte, por isso o nó consegue restaurar um container que já não existe. Num servidor novo, um nó que guarda ele próprio os seus backups começa com repositórios vazios. Os backups anteriores ficam nas cópias que a instância base recolheu.

Um BombVault que funcionava sozinho antes de ocupar o lugar do nó segue com o seu próprio plano, e o seu cartão mostra que está à espera de ser planeado. Assim que ligares **Deixar este servidor planear**, os seus backups vão para onde iam os do nó antigo, e a instância base devolve-lhe o que guardou.

Um nó adicionado com um ficheiro compose volta com esse mesmo ficheiro: a mesma `APP_KEY` e o mesmo `NODE_HOME` fazem dele outra vez o mesmo nó. Dois servidores com a mesma `APP_KEY` contam como um só nó, por isso nunca corras os dois.

**Libertar** deixa um nó ir embora. Deixa de receber ordens da instância base e não faz mais nenhum backup para ela. Os seus backups ficam onde estão, tal como cada cópia que a instância base recolheu. O seu início de sessão no servidor recetor desaparece, e a instância base deixa de vigiar os seus repositórios. Um nó que esteja ausente quando o libertas mantém o cartão como **A ser libertado** até ficar a saber. Para a instância base voltar a planeá-lo, adiciona-o com **Adicionar** como um nó novo.

## Segurança {#security}

Se alguém tomar a instância base, controla também os seus nós, e um nó servidor tem nas mãos o Docker do seu servidor, que lá equivale a root. Protege a instância base com uma palavra-passe e mantém-na fora da internet. Se alguém tomar um nó, não fica com nenhum outro nó nem com o repositório de nenhum outro nó, e não consegue apagar o histórico no servidor recetor. Os pormenores estão em [Os nós no modelo de segurança](configuration.md#nodes).

O [kit de recuperação](offsite-recovery.md#recovery-kit) tem um capítulo **Nodes** com a chave de cada nó, a sua palavra-passe do restic e os seus repositórios, para poderes trazer um nó de volta ou restaurar os seus backups só com o restic.
