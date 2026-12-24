# Nodi

Un nodo è un altro BombVault che si è unito al tuo con la frase di dodici parole, per esempio su un VPS, su un piccolo server a casa di un amico o su un computer con l'[app desktop](desktop.md). Il BombVault a cui si è unito, che in questa pagina chiamiamo **istanza madre**, può pianificare i suoi backup: di cosa fa il backup, quando e dove vanno i backup. Lo gestisci dall'interfaccia web dell'istanza madre, accanto ai tuoi elementi.

![La scheda del nodo vps-falkenstein nella pagina Istanze: Connessa, la sua versione, i suoi backup sul server ricevente e quando fa il backup ogni sezione.](assets/screenshots/nodes/card-dark.png#only-dark)
![La scheda del nodo vps-falkenstein nella pagina Istanze: Connessa, la sua versione, i suoi backup sul server ricevente e quando fa il backup ogni sezione.](assets/screenshots/nodes/card-light.png#only-light)

## Come funziona {#how-it-works}

- **Il nodo crea la propria chiave.** Quando l'istanza madre lo prende in carico, il nodo crea la chiave da cui derivano il suo collegamento e i suoi backup e ne consegna una copia all'istanza madre attraverso il gruppo, sigillata solo per lei. Con quella copia l'istanza madre raggiunge il nodo e apre i suoi backup.
- **Il nodo non ha bisogno di porte aperte.** L'istanza madre e il nodo parlano attraverso il relay su un collegamento privato tutto loro. L'istanza madre avvia ogni chiamata e la firma, e il nodo non le chiede nulla se non il suo saluto. L'unica destinazione che richiede una porta aperta è [tenere i backup sul nodo](#keep-on-node).
- **I backup non passano mai dal relay.** Il nodo li manda direttamente nel posto che hai scelto: il server ricevente dell'istanza madre, una delle sue destinazioni o un rest-server sul nodo stesso.
- **L'istanza madre pianifica i backup del nodo.** Finché l'istanza madre pianifica un nodo, avvia i suoi backup, controlla come vanno e manda gli avvisi. Con **Fai pianificare da questo server** disattivato, il nodo resta membro del gruppo e fa il backup secondo la propria pianificazione.
- **Un server fa il backup di container e set di cartelle, un computer di cartelle.** VM, chiavetta flash, dataset ZFS e auto-backup restano alle installazioni complete.
- **I nodi aggiunti con un file compose continuano a funzionare.** Un nodo del genere mantiene la sua `APP_KEY` e il suo `NODE_HOME`, e questa pagina vale anche per lui. I nuovi nodi si uniscono con la frase.

Il collegamento usa il relay dell'istanza madre quando il suo gruppo ne ha uno, altrimenti il relay del progetto.

## Prima di iniziare {#before-you-start}

- **Una password di accesso sull'istanza madre.** Le dodici parole compaiono solo dopo un nuovo accesso con la password, vedi [Accesso](configuration.md#login). Anche rilasciare un nodo e aprire i suoi elementi richiedono un accesso.
- **BombVault sulla nuova istanza.** Su un server, installalo come descritto in [Primi passi](getting-started.md#generic-docker-host). Su un computer Windows o Linux, installa l'[app desktop](desktop.md#install). Un BombVault che ha nodi propri non può diventare a sua volta un nodo.
- **Un posto per i backup**, uno dei tre descritti in [Dove vanno i backup](#placement). Il server ricevente è la scelta più sicura, perché lì il nodo non può eliminare nulla.

## Aggiungere un nodo {#add}

1. Sull'istanza madre, apri **Istanze** e scegli **Aggiungi** in basso a destra.
2. **Tipo.** Scegli **Server con BombVault** o **Computer** e poi **Avanti**. Finché la sezione **Dataset ZFS** è attiva, la finestra offre anche **Server ZFS**, che non esegue BombVault e si raggiunge via SSH, vedi [Invio a un server ZFS](zfs-datasets.md#replica-push).
3. **Frase.** Scegli **Mostra frase** e accedi di nuovo se l'istanza madre lo chiede. Compaiono le dodici parole, e **Copia** le mette negli appunti. Se l'istanza madre non è ancora in nessun gruppo, scegli invece **Genera frase**. Poi inserisci le parole sulla nuova istanza:

    - **Su un server**, apri lì l'interfaccia web di BombVault, vai in **Impostazioni, Associazione**, scegli **Inserisci frase** e inserisci le dodici parole.
    - **Su un computer**, scegli **Collega al mio server** al primo avvio dell'app desktop, oppure più avanti **Inserisci frase** in **Impostazioni, Associazione**, vedi [Unirsi a un server](desktop.md#join).

    La finestra attende con **In attesa che il server si unisca…** e poi dice **vps-helsinki si è unito a questo server.** Scegli **Avanti**.

4. **Pianificazione.** **Fai pianificare da questo server** è attivo. Scegli dove vanno i backup e compila ciò che quel posto richiede. **Fa il backup ogni giorno alle** è l'ora in cui partono entrambe le sezioni. L'istanza madre propone mezz'ora dopo i propri backup dei container, così i due non usano gli stessi dischi nello stesso momento. Più avanti puoi dare a ogni sezione una propria pianificazione dalla scheda.

    ![Il passo di pianificazione: il server ricevente scelto, Indirizzo per i nodi compilato con un indirizzo https e Fa il backup ogni giorno alle 03:00.](assets/screenshots/nodes/add-placement-dark.png#only-dark)
    ![Il passo di pianificazione: il server ricevente scelto, Indirizzo per i nodi compilato con un indirizzo https e Fa il backup ogni giorno alle 03:00.](assets/screenshots/nodes/add-placement-light.png#only-light)

5. Scegli **Fatto**. L'istanza madre salva la pianificazione, comunica al nodo dove vanno i suoi backup, controlla che li raggiunga e dice **I backup vanno a https://backup.tower.example.org.**

Con **Fai pianificare da questo server** disattivato, **Fatto** lascia il nodo come membro del gruppo, che continua con la propria pianificazione. La sua scheda ha lo stesso interruttore per attivare la pianificazione in seguito. Finché l'istanza madre pianifica il nodo, la pianificazione propria del nodo salta i suoi container e le sue cartelle, e li avvia invece l'istanza madre.

Un computer funziona allo stesso modo, con due differenze: fa il backup solo di cartelle, quindi **Fa il backup ogni giorno alle** avvia le sue cartelle, e non può tenere i backup da sé. Se l'indirizzo del server ricevente funziona solo dentro la tua rete di casa, il passo lo segnala. Un portatile fuori casa trattiene allora i suoi backup finché non è di nuovo a casa o collegato tramite una VPN.

### Esempio: un VPS che fa il backup sul server ricevente {#example-vps}

L'istanza madre è una macchina Unraid chiamata `tower` che gestisce il [server ricevente](offsite-recovery.md#receiving-server). Un reverse proxy lo pubblica come `https://backup.tower.example.org`. Il VPS `vps-helsinki` fa girare Nextcloud e Caddy, con i loro dati in `/srv/appdata`.

1. Sul VPS, avvia BombVault con il file compose generico, con il volume Host Data e `HOST_SOURCE_ROOT` impostati su `/srv/appdata` e una `APP_KEY` propria, vedi [L'unica impostazione obbligatoria](getting-started.md#the-one-required-setting). La porta è legata a `127.0.0.1`, così l'interfaccia web resta fuori da internet:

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

2. `docker compose up -d`, poi apri un tunnel con `ssh -L 3443:localhost:3443 vps-helsinki` e apri `https://localhost:3443` sul tuo computer.
3. Su `tower`: **Istanze**, **Aggiungi**, **Server con BombVault**, **Avanti**, **Mostra frase**. Sul VPS: **Impostazioni, Associazione**, **Inserisci frase**, e inserisci le dodici parole.
4. Pochi secondi dopo, la finestra su `tower` dice **vps-helsinki si è unito a questo server.** Scegli **Avanti**.
5. Scegli **Il server ricevente di questa istanza** e scrivi `https://backup.tower.example.org` in **Indirizzo per i nodi**. I container dell'istanza madre fanno il backup alle 02:30, quindi la finestra propone le 03:00. Lascia così e scegli **Fatto**.
6. Alle 03:00 l'istanza madre avvia i backup del nodo. La mattina dopo, la scheda di `vps-helsinki` in **Istanze** mostra il suo ultimo backup, e **Backup** elenca i suoi container in una sezione a parte.

Come BombVault trova i dati di un container su un semplice host Docker è descritto in [Rilevamento delle sorgenti di backup](configuration.md#backup-source-detection).

## Dove vanno i backup {#placement}

Ogni nodo ha una sola destinazione per entrambe le sezioni. **Cambia destinazione** sulla sua scheda la cambia appena il nodo è online. Il nuovo posto riceve nuovi repository, e i backup nel posto precedente restano dove sono.

### Il server ricevente di questa istanza {#to-receiver}

Il nodo scrive sul server ricevente dell'istanza madre in modalità append-only: può aggiungere backup ma non eliminarne nessuno. Lì riceve un accesso proprio, col nome del nodo, e un repository per sezione nella propria cartella. L'istanza madre aggiunge la propria chiave a ogni repository e li pota da sé, visto che il nodo non può farlo.

Se l'istanza madre non ha ancora un server ricevente, il passo lo dice e offre **Configura server ricevente**. All'istanza madre non serve nessun gruppo per questo. Scegli una cartella su una condivisione e una porta, poi **Configura e continua** e infine **Fatto** quando la finestra mostra il server: il passo prosegue con quello. I dettagli sono in [Server ricevente](offsite-recovery.md#receiving-server).

Il nodo raggiunge il server all'**Indirizzo per i nodi**, che imposti nel passo di pianificazione o nella finestra **Server ricevente**. Di solito un nodo invia da internet, quindi l'indirizzo deve essere uno di questi:

- `https://`, per esempio dietro un reverse proxy, Pangolin o un tunnel. Se il server mostra un certificato proprio invece di uno di un'autorità pubblica, incollalo in formato PEM in **Certificato**.
- `http://` con un indirizzo IP privato, come `10.0.0.5` su un collegamento WireGuard o `100.101.102.103` su Tailscale.

Un semplice `http://` verso un indirizzo pubblico viene rifiutato, perché il nodo manderebbe i suoi backup attraverso internet senza cifratura. Quando cambi l'indirizzo, l'istanza madre lo comunica a ogni nodo del ricevitore, e un nodo assente lo viene a sapere appena torna.

### Una destinazione {#to-location}

Il nodo scrive su una delle destinazioni dell'istanza madre che riesce a raggiungere da solo: un servizio S3 o un server REST, su `https://` o a un indirizzo privato. I suoi repository stanno lì in `bombvault-node-<node id>-containers` e `bombvault-node-<node id>-files`.

Il nodo accede con delle [credenziali salvate](offsite-recovery.md#sign-ins) create apposta per lui, che devono essere diverse da quelle con cui l'istanza madre scrive sulla destinazione. Se la finestra dice che non ce ne sono, aggiungine prima di tutto. Con queste credenziali il nodo di solito può eliminare ciò che si trova sulla destinazione, a differenza del server ricevente, e la finestra lo segnala.

### Tenerli sul nodo {#keep-on-node}

Il nodo tiene i backup da sé, dietro un proprio rest-server in modalità append-only, e l'istanza madre preleva una copia di ogni sezione nel proprio spazio. Va bene per un server a cui l'istanza madre non può offrire spazio. È l'unica destinazione che richiede una porta aperta, e un computer non la offre.

![Il passo di pianificazione con Tenerli sul nodo scelto, l'indirizzo https://203.0.113.7:8443 e la nota sulla porta aperta.](assets/screenshots/nodes/add-keep-dark.png#only-dark)
![Il passo di pianificazione con Tenerli sul nodo scelto, l'indirizzo https://203.0.113.7:8443 e la nota sulla porta aperta.](assets/screenshots/nodes/add-keep-light.png#only-light)

1. In **Indirizzo del nodo**, scrivi dove l'istanza madre raggiunge il nodo: il suo indirizzo pubblico e una porta libera, come `https://203.0.113.7:8443`, senza cartella dopo. Usa `http://` solo con un indirizzo privato, come sopra.
2. Il nodo avvia il container `bombvault-node-rest-server` su quella porta, con i suoi repository nella cartella `bombvault-node` dentro Host Data. Con `https://` crea un certificato per quell'indirizzo, e l'istanza madre lo fissa.
3. Apri la porta nel firewall del nodo, così l'istanza madre può raggiungerla. Una porta già occupata da un altro container sul nodo viene rifiutata con il nome di quel container.

L'istanza madre preleva una sezione subito dopo la fine dei backup del nodo per quella sezione, e come riserva ogni ora e un quarto, anche con **Prelievo** disattivato. Ciò che l'istanza madre ha prelevato resta presso di lei come ogni [copia prelevata](offsite-recovery.md#receiver), anche dopo che il nodo non c'è più. Il nodo pota i propri repository quando l'istanza madre glielo chiede, perché il suo rest-server non accetta eliminazioni, e i suoi set di cartelle lasciano fuori la cartella `bombvault-node`, così non fa mai il backup dei propri backup.

### Copie off-site con quelle dell'istanza madre {#copy-onward}

Attiva **Copia off-site con i backup di questa istanza** nel passo di pianificazione o in **Cambia destinazione**, e l'istanza madre copia i container e i set di cartelle del nodo nelle destinazioni in cui copia i propri Container e Cartelle, con la stessa pianificazione. Per questo il nodo non ha bisogno di una cartella né di una pianificazione di copia propria.

- Le copie stanno negli stessi repository delle copie dell'istanza madre, sotto l'host del nodo. Le regole dell'istanza madre per la destinazione non le toccano, e l'istanza madre le conserva secondo la regola del nodo, la stessa con cui [pota i backup del nodo](#schedule).
- L'istanza madre legge i repository del nodo con la propria chiave e scrive con le proprie credenziali per la destinazione. Il nodo non riceve nuove credenziali, e il server ricevente resta append-only. Per un nodo che tiene i backup da sé, l'istanza madre copia ciò che ha prelevato.
- I repository del nodo hanno impostazioni del chunker proprie, quindi le loro copie condividono pochi dati con quelle dell'istanza madre nella destinazione.
- In una destinazione append-only non viene potato nulla, come per le copie proprie dell'istanza madre. Un [repository condiviso](offsite-recovery.md#shared-repository) non riceve copie di un nodo, perché il suo proprietario lo pota secondo le regole dei server del gruppo.
- La scheda mostra **Le copie vanno a** e le destinazioni. Una copia che non riesce conta come errore sulla scheda e manda un avviso, vedi [Tenere d'occhio i nodi](#watch).
- Con l'interruttore disattivato, l'istanza madre non copia più nulla. Le copie già presenti restano, e le regole dell'istanza madre continuano a non toccarle.

#### Esempio: un VPS copiato su B2 con i container dell'istanza madre {#example-copy-onward}

`tower` tiene 7 backup di ogni container in **Per quanto tempo conservare** e copia i suoi Container in un bucket B2 ogni notte alle 04:00. Il bucket tiene gli ultimi 14. `vps-helsinki` fa il backup sul server ricevente di tower, dove i suoi backup vengono potati secondo gli stessi 7. Con l'interruttore attivo, tower copia alle 04:00 anche i container del VPS nel bucket. Il bucket contiene allora 14 backup di tower per ogni container e 7 per ciascuno di quelli del VPS.

## Quando fanno il backup i nodi {#schedule}

L'istanza madre gestisce la pianificazione di ogni nodo che pianifica. La scheda mostra un piano per sezione, come **Container** *Ogni giorno alle 2:00* e **Cartelle** *Settimanale (dom) alle 4:00*, e la scheda di un computer mostra solo **Cartelle**. Un clic apre lo stesso editor di [Pianificazioni](schedules.md#plans), e una modifica viene salvata subito.

![Il piano dei container di un nodo aperto dalla sua scheda, con Disattivato, Giornaliero, Settimanale, Ogni N giorni e Cron.](assets/screenshots/nodes/schedule-dark.png#only-dark)
![Il piano dei container di un nodo aperto dalla sua scheda, con Disattivato, Giornaliero, Settimanale, Ogni N giorni e Cron.](assets/screenshots/nodes/schedule-light.png#only-light)

- **Un nodo che era assente** avvia i backup persi appena torna. L'istanza madre controlla ogni cinque minuti. Un computer che era spento o in sospensione fa lo stesso.
- **A un nodo occupato** viene chiesto di nuovo cinque minuti dopo.
- **Un computer trattiene un backup in scadenza** mentre va a batteria, è su una rete a consumo, è stato messo in pausa da chi lo sta usando o non riesce a raggiungere il posto dove vanno i suoi backup. La sua scheda mostra allora **Backup in attesa** con il motivo, per esempio **A batteria**, accanto a **Ultimo backup**.
- **Mentre l'istanza madre pota** i vecchi backup di un nodo, il nodo non avvia nulla finché lei non ha finito. Sul server ricevente e sul nodo stesso questa finestra si apre ogni domenica alle 03:00 e dura fino a sei ore. Su una destinazione segue la pianificazione della copia off-site dell'istanza madre per quella destinazione. L'istanza madre conserva i backup secondo la propria regola per la sezione in **Per quanto tempo conservare**, oppure secondo la regola della destinazione, se ne ha una.
- **Nell'elenco delle esecuzioni del nodo**, i backup e i ripristini avviati dall'istanza madre compaiono come avviati da lei.

## Tenere d'occhio i nodi {#watch}

La scheda **Nodi** nella panoramica riassume i tuoi nodi: quanti sono connessi e quali hanno errori o anomalie aperte o sono inattivi. Compare appena hai un nodo. Un clic porta a **Istanze**, dove ogni nodo ha una scheda propria con l'ultimo backup e gli errori.

![La scheda Nodi nella panoramica: uno di tre nodi connesso, due errori, un'anomalia e un nodo inattivo.](assets/screenshots/nodes/overview-card-dark.png#only-dark)
![La scheda Nodi nella panoramica: uno di tre nodi connesso, due errori, un'anomalia e un nodo inattivo.](assets/screenshots/nodes/overview-card-light.png#only-light)

L'istanza madre manda un avviso per episodio attraverso i suoi [canali di notifica](notifications.md), e il successivo solo quando quell'episodio è finito:

- **Un backup non è riuscito**, per esempio *BombVault: vps-helsinki: backup failed*, con l'elemento e il motivo. Un backup successivo di quell'elemento che va a buon fine chiude l'episodio.
- **Il nodo non è raggiungibile**, per esempio *BombVault: vps-helsinki is out of reach*. L'istanza madre aspetta quanto l'interruttore dell'uomo morto più breve tra i repository del nodo, 26 ore se non lo cambi, oppure 6 ore finché il nodo non ha ancora una destinazione.
- **Una copia off-site non è riuscita**, per esempio *BombVault: vps-helsinki: off-site copy failed*, quando l'istanza madre non è riuscita a copiare i backup del nodo in una delle sue destinazioni. La copia successiva che va a buon fine chiude l'episodio.

Il monitoraggio del ricevitore dell'istanza madre si occupa anche di ogni repository di un nodo, con un interruttore dell'uomo morto e un `restic check` giornaliero alle 04:00, vedi [Ricevitore e prelevatore](offsite-recovery.md#receiver).

## Gli elementi di un nodo {#entries}

In **Backup**, gli elenchi Container e Cartelle hanno una sezione per ogni nodo sotto i tuoi elementi, e un computer ne ha una solo nell'elenco Cartelle. Il container del nodo stesso non compare. **Esegui backup ora** nel menu di un elemento avvia il suo backup sul nodo, e **Apri** apre la sua pagina.

Nella sezione di un nodo dell'elenco Cartelle, **Aggiungi set di cartelle** aggiunge un set di cartelle sul nodo, e **Modifica** nel menu di un set lo cambia. Entrambi aprono la stessa finestra dei tuoi set. Il selettore di cartelle della finestra sfoglia le cartelle del nodo, ma non vi crea cartelle nuove.

![La sezione del nodo vps-falkenstein nell'elenco Container: nextcloud, nextcloud-db, caddy e uptime-kuma.](assets/screenshots/nodes/backups-section-dark.png#only-dark)
![La sezione del nodo vps-falkenstein nell'elenco Container: nextcloud, nextcloud-db, caddy e uptime-kuma.](assets/screenshots/nodes/backups-section-light.png#only-light)

La pagina di un elemento di un nodo dice **Su** e il nome del nodo, ed elenca i suoi backup. **Ripristina** su uno di essi ripristina l'elemento sul nodo e sostituisce ciò che c'è adesso. Per farlo il container viene fermato, come sull'istanza madre.

![La pagina di nextcloud su vps-falkenstein con i suoi backup e un pulsante Ripristina accanto a ciascuno.](assets/screenshots/nodes/entry-dark.png#only-dark)
![La pagina di nextcloud su vps-falkenstein con i suoi backup e un pulsante Ripristina accanto a ciascuno.](assets/screenshots/nodes/entry-light.png#only-light)

Attraverso l'istanza madre raggiungi un elenco fisso di percorsi del nodo: i suoi container, set di cartelle, esecuzioni e anomalie, e il loro backup e ripristino. Le impostazioni, le chiavi e lo spazio di archiviazione del nodo restano fuori portata, e nulla in quell'elenco elimina. Vedi [I nodi nell'API](api.md#nodes).

## Riconnettere e rilasciare {#replace-release}

**Riconnetti** sulla scheda di un nodo mostra di nuovo le dodici parole, dopo un accesso con la password. Usalo quando il nodo è stato reinstallato, sullo stesso server o su un altro: installa lì BombVault, inserisci le parole in **Impostazioni, Associazione** e spegni il vecchio server se è ancora acceso. Il nodo riceve di nuovo la sua chiave attraverso il collegamento del gruppo e ritrova i suoi backup. L'istanza madre conserva di ogni nodo i set di cartelle, i container con ciò che serve per ricrearli e le esecuzioni, e gli restituisce tutto prima del backup successivo, così il nodo può ripristinare un container che non esiste più. Su un server nuovo, un nodo che tiene i backup da sé parte con repository vuoti. I suoi backup precedenti restano nelle copie che l'istanza madre ha prelevato.

Un BombVault che funzionava da solo prima di prendere il posto del nodo continua con la propria pianificazione, e la sua scheda indica che attende di essere pianificato. Appena attivi **Fai pianificare da questo server**, i suoi backup vanno dove andavano quelli del vecchio nodo, e l'istanza madre gli restituisce ciò che ha conservato.

Un nodo aggiunto con un file compose torna con lo stesso file: la stessa `APP_KEY` e lo stesso `NODE_HOME` lo rendono di nuovo lo stesso nodo. Due server con la stessa `APP_KEY` contano come un solo nodo, quindi non farli mai girare entrambi.

**Rilascia** lascia andare un nodo. Smette di prendere ordini dall'istanza madre e non fa più nessun backup per lei. I suoi backup restano dove sono, come ogni copia che l'istanza madre ha prelevato. Il suo accesso sul server ricevente sparisce, e l'istanza madre smette di controllare i suoi repository. Un nodo assente al momento del rilascio mantiene la sua scheda come **In fase di rilascio** finché non lo viene a sapere. Per farlo pianificare di nuovo dall'istanza madre, aggiungilo con **Aggiungi** come nuovo nodo.

## Sicurezza {#security}

Se qualcuno prende il controllo dell'istanza madre, controlla anche i suoi nodi, e un nodo server ha in mano Docker sul suo server, cioè root. Proteggi l'istanza madre con una password e tienila lontana da internet. Se qualcuno prende il controllo di un nodo, non ottiene nessun altro nodo e nessun repository di un altro nodo, e non può cancellare la cronologia sul server ricevente. I dettagli sono in [I nodi nel modello di sicurezza](configuration.md#nodes).

Il [kit di ripristino](offsite-recovery.md#recovery-kit) ha un capitolo **Nodes** con la chiave di ogni nodo, la sua password restic e i suoi repository, così puoi riportare in vita un nodo o ripristinarne i backup con il solo restic.
