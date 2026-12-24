# Aplicação Android

A aplicação Android faz duas coisas, e podes usar uma delas ou ambas. Faz backup do próprio telemóvel, com as suas aplicações e pastas, e controla as instâncias BombVault do teu grupo. Quando a abres pela primeira vez, pergunta se queres **Fazer backup deste celular**, **Controlar uma instância** ou as duas coisas. A outra podes acrescentar mais tarde nas definições.

Em baixo estão os separadores **Visão geral**, **Backup**, **Restaurar**, **Histórico** e **Instâncias**. A visão geral mostra o último backup e o próximo, como estão as tuas instâncias e, em **Precisa de você**, o que ainda falta, por exemplo uma chave de recuperação que ainda não anotaste.

## Obter a aplicação {#install}

- **Definições, Aplicações:** o cartão da aplicação Android oferece o APK da versão que o teu servidor executa, com um código QR para ler a partir do telemóvel, e liga a página da aplicação no F-Droid.
- **APK:** cada versão tem `bombvault-android.apk` na sua página de release, e [esta ligação](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) descarrega sempre a compilação mais recente. Precisa de Android 10 ou posterior, e o Android pergunta uma vez se a aplicação com que abre o ficheiro pode instalar aplicações.
- **Google Play:** [BombVault no Google Play](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). É assinada com a mesma chave que o APK, por isso uma instala-se por cima da outra.
- **F-Droid:** [BombVault no F-Droid](https://f-droid.org/packages/bombvault.halleluja.design/). O F-Droid compila a aplicação a partir do código-fonte e assina-a com a sua própria chave, por isso uma versão nova chega lá alguns dias depois. Para trocar entre a aplicação do F-Droid e o APK, desinstala primeiro a outra.

Emparelha a aplicação com servidores na versão 9.7.0 ou posterior. Um servidor numa versão mais antiga pode estar no mesmo grupo, mas mostra o telemóvel como uma instância normal.

## BombVault no telemóvel {#phone}

O BombVault corre no próprio telemóvel e não precisa de nenhum servidor para isso. É preciso um telemóvel com ARM de 64 bits. O restic e o rclone vêm com a aplicação, e cada backup é cifrado.

Enquanto o BombVault está a correr, vês uma notificação que evita que o Android o feche. Depois de reiniciares o telemóvel, volta a arrancar sozinho. O Android pergunta uma vez se a aplicação pode enviar notificações.

### Local de armazenamento {#storage}

Escolhe-lo em **Ajustes, Local de armazenamento**:

- **Neste celular:** uma pasta na memória do telemóvel, num cartão SD ou numa pen USB.
- **Na rede:** SMB, SFTP ou WebDAV.
- **Na nuvem:** Google Drive, OneDrive, Dropbox e outros com início de sessão no navegador, serviços como o MEGA e o Proton Drive com os teus dados de acesso, outros com uma chave de API ou um token da tua conta, e Nextcloud, ownCloud, OpenCloud, OxiCloud ou Seafile no teu próprio servidor. Se a tua conta usa a verificação em dois passos, no MEGA, Proton Drive, iCloud Drive e Internxt também podes escrever o código.
- **Armazenamento de objetos:** Amazon S3, Backblaze B2, Azure Blob Storage, OpenStack Swift e muitos mais, com **S3 personalizado** para qualquer outro serviço que funcione como o S3.

O BombVault experimenta a ligação antes de guardar seja o que for, por isso um endereço ou uma palavra-passe errada nota-se logo. Quando o espaço começa a faltar, a visão geral avisa-te e **Liberar espaço** mostra os backups que podes apagar. Os backups protegidos e o mais recente ficam sempre.

### Aplicações, pastas e planos {#plans}

Em **Backup** escolhes as aplicações e as pastas, e o que mais do telemóvel vai também: as redes Wi-Fi guardadas, as SMS, o registo de chamadas e os contactos. O plano principal guarda tudo segundo o horário que definires. Se quiseres, espera pelo Wi-Fi, pelo carregador ou por bateria suficiente. Podes acrescentar planos teus para aplicações, pastas ou o telemóvel, e um que apaga os backups de aplicações que removeste há muito tempo. O bloco **Fazer backup agora** nas definições rápidas inicia um backup sem abrires a aplicação.

Com root, as permissões de cada aplicação também são guardadas. Toca numa aplicação da lista se quiseres deixar as dela de fora. As aplicações que já vinham no telemóvel não entram no backup. O BombVault também se deixa de fora, as suas definições vão no backup por si.

As SMS, o registo de chamadas e os contactos também precisam de root, porque a aplicação não pede ao Android nenhuma destas permissões. As mensagens de texto recebidas e enviadas são guardadas, mas as imagens e outros anexos não. Os contactos que pertencem a uma conta, como a Google, voltam com a sincronização dela, por isso o BombVault só leva os que existem apenas no telemóvel. Os grupos de contactos ficam de fora.

Os três últimos backups de cada aplicação e todos os backups de uma pasta são mantidos até escolheres um número teu no plano. Em **Histórico** podes escrever uma nota num backup e protegê-lo. Um backup protegido fica, diga o número o que disser.

Quando um backup falha ou está atrasado, o BombVault avisa-te com uma notificação. Podes desligar cada tipo de notificação nos ajustes da aplicação, em Aparência. Se os teus backups vão para uma pen ou um cartão que não está ligado, um backup previsto espera e começa no espaço de um minuto depois de o ligares.

Com root, o BombVault para uma aplicação enquanto lê os seus dados, para que nada mude a meio. No Android 13 e posteriores a aplicação mantém os seus alarmes e tarefas agendadas. Em versões mais antigas o Android retém-nos até voltares a abrir a aplicação, por isso abre lá uma vez a tua aplicação de mensagens e o despertador depois de um backup.

### Acesso {#access}

**Ajustes, Acesso** mostra o que o BombVault pode fazer no telemóvel:

- **Todos os arquivos:** sem este acesso, o BombVault não vê as tuas pastas. O Android abre a página onde o concedes.
- **Root:** o Android não deixa nenhuma aplicação ler os dados de outra, por isso sem root só as próprias aplicações são guardadas. Com root vêm também as suas definições, contas e jogos guardados, e ainda as redes Wi-Fi, as SMS, o registo de chamadas e os contactos. O teu gestor de root pergunta-te uma vez, e na mesma página podes voltar a desligar o root. Alguns gestores de root, como o APatch e o KernelSU, não perguntam. Permite primeiro o BombVault na lista de aplicações deles.
- **Shizuku:** instala as aplicações restauradas sem root e sem te perguntar por cada uma. És tu que o inicias depois de cada reinício do telemóvel. A aplicação mostra as edições à escolha e abre a que escolheres. A última versão do próprio [Shizuku](https://shizuku.rikka.app/download/) é de maio de 2025. Os forks que continuam a ser mantidos, como o [Shizuku-Next](https://github.com/rushiranpise/Shizuku-Next) e [o de HSSkyBoy](https://github.com/HSSkyBoy/Shizuku), também funcionam e dão-se melhor com as versões mais recentes do Android.
- **Otimização de bateria:** desliga-a para o BombVault, senão o Android pode parar um backup durante a noite.
- **Regras de segundo plano do celular:** os telemóveis Xiaomi, OnePlus, OPPO, vivo, Huawei, Samsung e Asus têm regras próprias para aplicações em segundo plano. O botão leva-te até lá. Permite o BombVault, ou um backup agendado pode não começar.

### Chave de recuperação {#key}

A chave são doze palavras. Escreve-as em papel em **Ajustes, Chave de recuperação** e guarda a folha num lugar seguro. Sem elas ninguém consegue abrir o backup quando o telemóvel se perder, nem sequer tu. Antes de dar isto por feito, a aplicação pede-te três das palavras.

### Restaurar {#restore}

Em **Restaurar** escolhes um backup e recuperas tudo, todas as aplicações, todas as pastas ou itens soltos. Tu decides que partes de uma aplicação voltam e se vão para o lugar original ou para uma pasta à tua escolha. Sem root, o Android pergunta-te por cada aplicação que instala, a não ser que o Shizuku esteja a correr.

Os dados de uma aplicação voltam exatamente como foram guardados, e o que a aplicação guardou desde então perde-se. Os ficheiros nas pastas partilhadas de uma aplicação, como as imagens de uma aplicação de mensagens, ficam. As redes Wi-Fi voltam no Android 11 e posteriores. As SMS, as chamadas e os contactos juntam-se ao que está no telemóvel, e nada aparece duas vezes.

Se uma aplicação não funcionar neste telemóvel, o BombVault diz isso antes de começares. Quando voltas a instalar uma aplicação que ainda tem dados num backup, uma notificação propõe trazê-los de volta. Isto precisa de root.

Com root também podes manter o ID do dispositivo das aplicações. O telemóvel reinicia-se então uma vez no fim.

### Mudar para um telemóvel novo {#move}

Instala a aplicação no telemóvel novo e toca em **Trazer de um celular antigo**. Insere o cartão SD ou a pen USB, ou liga-te ao lugar onde está o backup. Depois escreve as doze palavras do telemóvel antigo. O BombVault mostra o que encontrou, e trazes tudo ou uma seleção, juntamente com os teus planos e definições.

## Emparelhar por código QR {#pairing}

1. Em qualquer servidor do teu grupo, abre **Definições, Emparelhamento** e escolhe **Mostrar frase**. As doze palavras aparecem com um código QR ao lado.
2. Na aplicação, abre **Ajustes, Instâncias** e toca em **Emparelhar instância**. Toca em **Digitalizar código QR** e aponta o telemóvel para o código, ou cola ou escreve as palavras. Da primeira vez que abres o leitor, o Android pede acesso à câmara.
3. O telemóvel fica depois à espera no cartão **À espera de aprovação** em **Definições, Emparelhamento** nos servidores do grupo. Carrega em **Aprovar** num deles. As palavras sozinhas não deixam entrar nenhum dispositivo novo, vê [Emparelhamento de instâncias](offsite-recovery.md#pairing).

O telemóvel junta-se ao grupo como mais uma instância e recebe todos os servidores que lá estão. Lê o que corre em cada servidor através do grupo sem iniciar sessão, diretamente em casa e através do retransmissor fora de casa. O funcionamento do próprio grupo está descrito em [Emparelhamento de instâncias](offsite-recovery.md#pairing).

A aplicação junta-se ao grupo através do retransmissor dele, também em casa. Se o retransmissor das tuas instâncias estiver em **Auto-alojado**, digitaliza o código: ele traz o endereço do retransmissor, e as doze palavras sozinhas não. Com **Esta instância**, o telemóvel segue as tuas instâncias para esse retransmissor e usa o **ParleyPort** enquanto esse retransmissor não funciona.

**Desemparelhar**, ao lado de uma instância, retira-a do telemóvel. Quando retiras a última, o telemóvel sai do grupo.

## Fora de casa {#away}

A aplicação tenta primeiro o servidor no seu próprio endereço. Quando esse não responde, por exemplo na rede móvel, abre antes a interface do servidor através do retransmissor do grupo. Um servidor do grupo cujo endereço a aplicação ainda não conhece abre da mesma forma. Se nem o endereço nem o retransmissor responderem, o separador **Instâncias** mostra-o como **Inacessível**.

Através do retransmissor, a página chega ao que um telemóvel emparelhado alcança em casa, como descrito mais abaixo. Iniciar sessão com a palavra-passe e guardar ficheiros só funcionam no endereço do próprio servidor. As barras de progresso atualizam a cada dois segundos, em vez de continuamente. Os ficheiros da interface ficam no telemóvel depois da primeira visita, por isso as visitas seguintes carregam mais depressa. Um servidor anterior à 10.0.0 só abre no seu próprio endereço.

A aplicação só aceita uma resposta se o servidor a assinou com a chave que a aplicação fixou da primeira vez que encontrou esse servidor. Se o servidor responder mais tarde com outra chave, a aplicação mostra-te a impressão digital da nova chave e a página só abre depois de confiares nela.

## Mudar de instância {#switch}

O separador **Instâncias** mostra uma instância de cada vez, com as suas tarefas, as últimas execuções e se está **Conectado** ou **Inacessível**. Podes iniciar aí uma tarefa ou cancelar uma que esteja a correr. Se tiveres mais de uma instância, toca no nome em cima para mudar.

Toca em **Abrir a interface completa** e as páginas da instância abrem numa janela, diretamente em casa e através do retransmissor fora dela. A seta para trás ao lado do nome da instância fecha-a.

## Sessão iniciada num telemóvel emparelhado {#sign-in}

Um telemóvel emparelhado com o teu grupo abre cada um dos servidores já com sessão iniciada. Antes de carregar uma página, pede uma sessão a esse servidor através do grupo, e um servidor só a concede a um membro que seja um telemóvel.

Um telemóvel emparelhado não recebe tudo o que uma palavra-passe dá. A sessão dele chega a uma lista fixa do que a aplicação mostra: a visão geral, as execuções e o registo de atividade, os backups para ver, iniciar, verificar e restaurar, as anomalias, a procura de atualizações e a página Instâncias para ver, sem os repositórios recebidos e as origens de recolha dos seus membros. Nas páginas dos backups e das entradas pode também pôr uma entrada no agendamento ou tirá-la de lá, recusá-la, etiquetar um backup, remover os instantâneos restantes de uma árvore ZFS e procurar entradas no armazenamento dos backups. Adicionar uma entrada continua a ficar com a interface web, porque a nova entrada é escolhida entre as pastas do servidor. Os destinos, os servidores ZFS e os comandos voltam sem os endereços, as credenciais e os segredos.

Um restauro que substitui o original faz primeiro backup do estado atual: um container, uma VM, um conjunto de pastas, uma stack Compose inteira com a sua pasta de projeto, um plugin do flash (é feito backup do flash) e um dump de base de dados importado para a base de dados em uso (é feito backup do container). Se esse backup falhar, nada é substituído. Um restauro para uma pasta, e um dump de base de dados guardado numa pasta, vai para uma pasta nova dentro da pasta de restauro definida em **Definições, Restauro**, e a janela não oferece outra.

Em **Outras origens**, **De uma pasta de backups antiga** abre o repositório de outra instância com a sua chave ou o seu kit de recuperação. Um repositório na rede abre com as credenciais que escreves, que só servem para essa sessão e nunca são devolvidas. Uma pasta no servidor só abre a partir da pasta de restauro, e cada entrada volta como ficheiros numa pasta nova lá dentro: um container ou uma VM não é recriado a partir do telemóvel. **Importar do plugin Appdata.Backup** e **Tarefas do Duplicati, do Duplicacy ou do Borg** precisam de um início de sessão no próprio servidor, porque leem pastas em qualquer parte do servidor ou criam destinos e credenciais.

Uma anomalia confirmada ou marcada como esperada no telemóvel mantém os backups antigos que retém até alguém iniciar sessão com a palavra-passe e escolher **Deixar de guardar os backups antigos** entre as deteções fechadas. As chaves, o kit de recuperação, os depósitos de chaves, as definições e a eliminação de backups ficam com um início de sessão no próprio servidor, e tudo o resto responde que precisa desse início de sessão. Através do retransmissor aplica-se a mesma lista, também num servidor sem palavra-passe.

Cada telemóvel que o grupo deixou entrar inicia sessão sozinho, e não há nenhum interruptor para isso. Uma reposição da palavra-passe termina a sessão de todos os telemóveis, e os telemóveis voltam depois a iniciar sessão sozinhos. Para deixar um telemóvel de fora, remove-o na página Instâncias.

## Certificados {#certificates}

Um certificado autoassinado é aceite uma vez pela sua impressão digital SHA-256. A aplicação pergunta da primeira vez que abres a interface completa do servidor. Se mais tarde o servidor mostrar outro, a aplicação avisa-te e só o abre depois de confiares no novo certificado.

## O telemóvel na página Instâncias {#instances}

O telemóvel recebe um cartão próprio na página Instâncias de cada servidor do grupo, marcado como aplicação Android e com o nome que o telemóvel tem nas definições do Android. Não tem scorecard porque o telemóvel guarda os seus próprios backups para si. **Remover** retira-o da página e termina logo a sua sessão, tal como desligar **Consultar esta instância** em **Monitorização** nos seus detalhes. **Remover** retira também o acesso que o telemóvel recebeu para o servidor recetor deste servidor. Os backups dele ficam lá e, assim que voltares a ligar o telemóvel, ele pode iniciar sessão no servidor recetor a partir da sua visão geral. Se desligares um telemóvel, ele mantém esse acesso. O telemóvel continua a conhecer as palavras, por isso volta a aparecer quando a sua aplicação abre, mas desligado, e não recebe sessão até alguém o ligar. Para um telemóvel perdido, remove o seu cartão em cada servidor, ou faz **Sair do grupo** em cada instância e emparelha-as de novo com palavras novas. Sair do grupo retira também o acesso de todos os seus telemóveis aos servidores recetores.

Um telemóvel emparelhado antes da 10.0.0 começa a assinar as suas chamadas na primeira visita depois da atualização, e cada servidor guarda a primeira chave que recebe para o telemóvel. Se outra pessoa que conhece as palavras do grupo chegar primeiro enquanto o telemóvel está offline, esse servidor passa a recusar o telemóvel, e a aplicação já não consegue abri-lo através do relay. Para resolver, inicia sessão nesse servidor num navegador, escolhe **Esquecer a chave** no cartão do telemóvel na página Instâncias e depois **Confirmar esquecimento**, e abre a aplicação de novo. O servidor fica com a chave própria do telemóvel na chamada seguinte. Se o telemóvel for recusado outra vez, outra pessoa tem as palavras: faz **Sair do grupo** em cada instância e emparelha-as de novo com palavras novas, como para um telemóvel perdido.

## Nós {#nodes}

Os [nós](nodes.md) geres-os na interface web. A sessão de um telemóvel emparelhado não chega até eles, por isso a aplicação não mostra cartões de nós na página Instâncias, nem o cartão **Nós** na visão geral, nem secções de nós em **Backups**, e **Mostrar frase** na janela **Adicionar** responde que precisa de um início de sessão no próprio servidor. Abre o servidor num navegador e inicia sessão com a palavra-passe para adicionar um nó, mudar para onde vão os seus backups ou restaurar uma das suas entradas.

## Definições {#settings}

A roda dentada abre as definições da aplicação. Além do local de armazenamento, do horário, da chave de recuperação, do acesso e das instâncias, encontras lá:

- **Aparência:** claro ou escuro, cores, cantos, etiquetas, animações e mais. O aspeto é só deste telemóvel e deixa as tuas instâncias como estão. Aqui também recuperas os avisos que fechaste.
- **Bloqueio do app:** pede o bloqueio de ecrã quando abres a aplicação, com impressão digital ou rosto se quiseres, e outra vez depois do tempo que escolheres.
- **Bloco “Fazer backup agora”:** coloca o bloco nas definições rápidas.
- **Backup das configurações:** guarda as tuas instâncias e as definições da aplicação num ficheiro e recupera-as. Com uma palavra-passe, todo o ficheiro é cifrado e pode conter os teus dados de acesso. Antes de substituir alguma coisa, a aplicação mostra o que o ficheiro contém. O cartão **Cópias automáticas** grava sozinho um ficheiro destes de poucos em poucos dias e guarda tantos quantos definires.
- **Info:** a versão, **Novidades**, os componentes e um **Relatório de erros** para guardar como ficheiro ZIP quando algo corre mal. Não contém nenhuma palavra-passe, chave ou frase.

A aplicação fala a língua do teu telemóvel.

## Transferências e envios {#files}

A sessão de um telemóvel emparelhado guarda um único tipo de ficheiro: um dump de base de dados é transferido para a pasta Transferências do telemóvel quando a aplicação abre o servidor no endereço dele. Para tudo o resto, inicia primeiro sessão com a palavra-passe no endereço do próprio servidor. Depois de iniciares sessão assim, exportações, kits de recuperação e ZIP do flash vão para a pasta Transferências do telemóvel, tal como a partir de um browser, e uma importação de definições abre o seletor de ficheiros do telemóvel. Através do retransmissor não se guarda nenhum ficheiro.

## Num ecrã tátil {#touch}

Debaixo de um dedo não há hover, por isso um controlo escurece enquanto está premido, e um botão com o logótipo de uma marca acende-se na cor dessa marca até o dedo se levantar. Um toque longo num botão conta como um toque lento e não abre nenhum menu de ligação. Um toque num botão esbatido mostra porque está esbatido, até tocares noutro sítio.

## Ou num browser {#browser}

O Chrome e o Edge conseguem instalar a interface web do BombVault como uma aplicação numa janela própria, tanto num telemóvel como num computador. Nada fica em cache, por isso uma atualização aparece de imediato.

## Privacidade {#privacy}

A aplicação não tem contas, publicidade nem análises. Só corre em segundo plano para fazer backup do telemóvel, se o pediste. A sua [política de privacidade](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) indica o que guarda e o que envia, e para onde.
