# Backup ed elementi

Tutto ciò che BombVault salva sta in un unico elenco sotto **Backup**: container, VM, set di cartelle, la chiavetta flash, dataset ZFS e l'auto-backup. Ognuno è un **elemento** con una pagina propria. Questa pagina illustra l'elenco, la pagina dell'elemento con le sue tre schede e le impostazioni che un elemento può avere.

![L'elenco Backup con il riquadro Container selezionato: ogni riga mostra le sue ultime esecuzioni come una striscia e un unico stato.](assets/screenshots/backups/list-dark.png#only-dark)
![L'elenco Backup con il riquadro Container selezionato: ogni riga mostra le sue ultime esecuzioni come una striscia e un unico stato.](assets/screenshots/backups/list-light.png#only-light)

## Cosa salva ogni sezione {#what-is-saved}

| Sezione | Cosa viene salvato |
|---|---|
| **Container** | La cartella appdata più la definizione del container: immagine, variabili, porte, label e volumi. La scheda **Cartelle da salvare** nella scheda **Impostazioni** del container spunta con precisione quali cartelle copre il backup, con un conteggio in tempo reale dei percorsi e un elenco di ciò che hai lasciato fuori. I dati che un container tiene fuori da Host Data, per esempio in un ixVolume di TrueNAS o in un progetto Compose sotto `/opt`, non vengono salvati, e l'esecuzione nomina le cartelle che ha lasciato fuori. L'esecuzione nomina anche una cartella dentro Host Data che al momento non c'è. I percorsi di sistema come `/etc/localtime` o il socket Docker non contano come dati. |
| **VM** | Le immagini disco, la definizione XML e la NVRAM UEFI, con uno spegnimento ordinato o uno snapshot a caldo, via SSH. Vedi [Backup delle VM](vm-backup-ssh-setup.md). |
| **Flash** | Solo Unraid. L'intera chiavetta USB (`/boot`): sistema operativo, licenza, configurazione dell'array, condivisioni, rete e configurazione dei plugin. |
| **Auto-backup** | Il `/config` di BombVault stesso: il suo database delle impostazioni, le credenziali delle destinazioni, la coppia di chiavi SSH di libvirt, la chiave e le chiavi host fissate dei server ZFS e i certificati, copiati con `VACUUM INTO` di SQLite così il database non viene mai catturato nel mezzo di una scrittura. |
| **Cartelle** | Qualsiasi cartella del server come set di cartelle, per esempio una condivisione, i tuoi documenti o una libreria di foto, con pattern di esclusione opzionali. I set di cartelle hanno pianificazioni, conservazione, copie off-site, controlli e prove di ripristino come ogni altra cosa. |
| **Dataset ZFS** | Un dataset con tutti i dataset sottostanti, letto da un unico snapshot ZFS così che tutti provengano dallo stesso istante, e salvato con restic come una cartella. Un elemento ZFS può anche tenere una replica identica a livello di blocchi su un secondo server ZFS. Vedi [Dataset ZFS](zfs-datasets.md). |

Ogni backup passa da restic, quindi è incrementale e deduplicato, e nemmeno i grandi dischi di VM gonfiano il repository. BombVault non salva mai il proprio container, e quindi non lo ferma mai. Un'esecuzione può essere fermata senza rischi, perché restic scrive lo snapshot per ultimo, così un'esecuzione interrotta lascia dati senza riferimenti e nessuno snapshot. Un lock rimasto dopo un riavvio nel mezzo di un'esecuzione viene rimosso e l'esecuzione riprovata una volta, e solo dopo che il lock è rimasto dieci minuti senza essere rinnovato.

## L'elenco {#list}

I riquadri sopra l'elenco scelgono un tipo, come **Container** o **ZFS**, e ogni riquadro conta i suoi elementi. Un riquadro seleziona, non nasconde il resto della pagina.

Ogni riga mostra le ultime quattordici esecuzioni dell'elemento come piccoli quadrati e un unico stato, come **Protetto**, **Non protetto**, **Rinviato** o **Replica in corso**. Tutto il resto lo trovi nel fumetto informativo accanto al suo nome, e finché il puntatore sta sulla riga quel testo compare nella riga stessa. Un segno accanto al nome di un container dice che dall'ultimo backup è stato ricreato con un'altra immagine, altre porte, variabili o volumi. Sparisce con il backup successivo.

Tre pulsanti sopra l'elenco lo restringono:

- **Filtri**: per **Calendario** (**Tutti**, **Pianificato**, **In pausa**), per **Backup** (**Con backup**, **Mai sottoposto a backup**) e, per **Container e VM**, **Installati** o **Non installato**.
- **Ordina**: per nome, stato, IP, ultimo backup, dimensione o calendario. Ogni campo tranne l'IP si ordina in entrambi i sensi, come **Dimensione, prima i più grandi** e **Dimensione, prima i più piccoli**.
- **Cerca**: per nome, immagine o IP.

Gli elementi che non sono più installati ma hanno ancora backup stanno a parte sotto **Non installato (solo backup)**. Ripristinali, oppure elimina i loro backup per liberare spazio.

Con i [nodi](nodes.md), gli elenchi Container e Cartelle hanno una sezione per ogni nodo sotto i tuoi elementi, con l'indicazione se il nodo è connesso e quanti elementi ha. **Elementi su** e il nome del nodo nasconde gli elementi della sezione e li mostra di nuovo. Il menu di un elemento offre **Esegui backup ora**, che avvia il suo backup sul nodo, e **Apri**. La sua pagina elenca i suoi backup con **Ripristina** accanto a ciascuno, che ripristina l'elemento sul nodo. Il container del nodo stesso non compare nell'elenco. Vedi [Gli elementi di un nodo](nodes.md#entries).

L'azione principale della pagina galleggia in basso a destra: **Esegui il backup di tutto ora** avvia un'esecuzione su ogni sezione attivata. **Altro** contiene il resto:

- **Seleziona** avvia una selezione, vedi sotto.
- **Scopri backup** legge ciò che contengono le destinazioni e ne ricostruisce gli elementi, per esempio dopo un'installazione nuova. Un container senza dati propri non ha uno snapshot, e torna dalla definizione copiata accanto al repository. Le copie off-site delle sezioni ricostruite restano allora in attesa finché non adotti i loro backup per questo server, vedi [Dopo una ricostruzione](offsite-recovery.md#after-a-rebuild).
- **Connessione ZFS a questo server** apre la prova SSH della sezione ZFS, vedi [Dataset ZFS](zfs-datasets.md#requirements).
- **Replica tutto ora**, con il riquadro ZFS selezionato, invia la replica di ogni elemento ZFS.

![Lo stesso elenco su un telefono.](assets/screenshots/backups/list-phone-dark.png#only-dark)
![Lo stesso elenco su un telefono.](assets/screenshots/backups/list-phone-light.png#only-light)

## Selezionare più elementi {#select}

Scegli le righe come scegli i file in un file manager: Ctrl+clic, Maiusc+clic, Ctrl+A, oppure una pressione lunga su un telefono. Una riga scelta mostra un segno di spunta al posto della sua icona, e una barra sopra l'elenco li conta e offre **Backup selezione**, **Sospendi pianificazione** e **Riprendi pianificazione**, **Seleziona tutto** e **Annulla selezione**. Ogni riga ha anche un menu con il clic destro con le sue azioni.

Una selezione viene salvata sul server, un elemento dopo l'altro, quindi continua anche quando chiudi la scheda. Per ripristinare più elementi insieme usa la [pagina Ripristino](restore.md#several).

![Due container selezionati, con la barra sopra l'elenco.](assets/screenshots/backups/bulk-dark.png#only-dark)
![Due container selezionati, con la barra sopra l'elenco.](assets/screenshots/backups/bulk-light.png#only-light)

## Aggiungere una cartella o un dataset ZFS {#add}

Container, VM e la chiavetta flash compaiono da soli quando la loro sezione è attivata in **Impostazioni, Generale**. Cartelle e dataset ZFS li scegli tu, perché BombVault non può indovinare quali intendi. **Aggiungi** apre **Cos'altro deve salvare BombVault?**:

- **Una cartella** elenca le condivisioni che BombVault ha trovato e accetta qualsiasi altra cartella sotto Host Data. Dai un nome al set di cartelle, per esempio `Documents`. Il nome è fisso dopo il primo backup, perché gli snapshot sono salvati sotto di esso.
- **Un dataset ZFS** elenca i dataset di questo server. Scegli quello in cima a ciò che vuoi salvare, vedi [Elementi e dataset figli](zfs-datasets.md#items-and-children).
- **Configurazione di sistema** compare su un host senza Unraid il cui Host Data raggiunge `/etc`. È un set di cartelle `/etc` di partenza che controlli prima di salvare.

## Lasciare fuori un elemento {#dont-back-up}

Un elemento che lasci fuori di proposito, come un container di prova, può essere segnato **Non fare il backup**. Smette allora di contare come non protetto, e **Non escludere più** lo riporta dentro. **Sospendi pianificazione** è la via più morbida: l'elemento esce dalla pianificazione e dal backup completo, porta un badge grigio **Pianificazione sospesa**, e **Esegui backup ora** funziona ancora. Imposta lo stesso interruttore di **Nel calendario** nella scheda Impostazioni dell'elemento.

## La pagina di un elemento {#entry-page}

Un clic su una riga apre la pagina dell'elemento. L'intestazione nomina l'elemento e il suo stato in una riga, come **Ultimo backup 3 ore fa** o **Rinviato, prossimo tentativo alle 03:15**, e contiene le sue azioni: **Esegui backup ora**, **Ripristina**, e sotto **Altro** quelle rare, come **Esporta il backup più recente**, **Esporta container** o **Esporta VM**, **Collega a un elemento precedente**, **Elimina tutti i backup**, **Rimuovi elemento** e **Elimina i backup ovunque**. Un pulsante indietro a sinistra dell'icona porta all'elenco. Mentre un backup è in corso, **Annulla backup** sta accanto al suo avanzamento, e un'esecuzione annullata viene registrata come annullata, non come fallita.

**Elimina i backup ovunque** cancella in un colpo solo i backup dell'elemento in ogni destinazione, comprese le copie off-site. La finestra elenca ogni posto con quanti backup contiene, e il pulsante si sblocca appena scrivi il nome dell'elemento. Un posto impostato come append-only conserva i suoi backup e lo dice. L'elemento e le sue impostazioni restano, quindi un elemento di cui non fai più il backup resta così, e spariscono solo i suoi backup e la loro cronologia.

La pagina ha tre schede: **Backup**, **Impostazioni** e **Verifica**.

### Scheda Backup {#backups-tab}

Questa scheda elenca gli snapshot dell'elemento, il più recente per primo, con una barra per giorno. Un backup che si trova in più posti compare una volta, contrassegnato con ogni destinazione che lo contiene. Un clic su uno snapshot lo ripristina, e un clic su un punto dentro uno snapshot lo ripristina esattamente da lì.

- **Destinazioni** nomina ogni posto con backup di questo elemento e quanti. I posti off-site vengono letti solo quando premi **Verifica**, perché elencare un archivio cloud richiede un po'. Un posto su cui l'elemento non salva più è indicato come **Solo backup precedenti** e si può ancora ripristinare da lì.
- Ogni snapshot ha un menu: **Aggiungi tag** o **Cambia tag**, **Confronta con un altro backup**, che elenca i file arrivati, spariti o cambiati, **Esporta** come tar, zip o un repository restic a sé, ed eliminazione in un solo posto.
- I **Dump del database** di un container stanno in un elenco a parte, con download, salvataggio in una cartella e importazione.

Quanti snapshot restano lo decide la destinazione, vedi [Per quanto tempo conservare](offsite-recovery.md#keep).

![La scheda Backup di un container: una barra per giorno e le destinazioni che contengono ogni snapshot.](assets/screenshots/backups/entry-backups-dark.png#only-dark)
![La scheda Backup di un container: una barra per giorno e le destinazioni che contengono ogni snapshot.](assets/screenshots/backups/entry-backups-light.png#only-light)

### Scheda Impostazioni {#settings-tab}

Ogni elemento comincia con **Calendario e destinazione**:

- **Nel calendario** inserisce o toglie l'elemento dalle esecuzioni pianificate.
- **Piano proprio** dà a questo singolo elemento un piano suo, vedi [Un piano proprio per un elemento](schedules.md#own-plan). Senza, gira con il piano della sua sezione o nel backup completo.
- Una fila di pulsanti, **Locale** e uno per ogni destinazione off-site, dice dove vanno i backup. **Segue il valore predefinito** significa che l'elemento va dove va la sua sezione, e un clic su di esso apre **Destinazioni per sezione**. Vedi [Destinazioni per elemento](offsite-recovery.md#placement).
- **Repository** nomina dove vengono scritti i backup (**Salvato su**). Quel posto è fisso dal primo backup in poi, le copie possono cambiare in qualsiasi momento.

Le schede sotto dipendono dal tipo di elemento:

| Tipo | Schede |
|---|---|
| Container | **Cartelle da salvare** (quali cartelle mappate vengono salvate, con **Salta le cartelle di cache (CACHEDIR.TAG)**), **Pattern di esclusione**, **Arresta altri container**, **Comandi prima e dopo**, **Database**, **Quando l'app è occupata**, **Aggiorna dopo un backup riuscito**, **Snapshot invece dello stop**, **Nomi precedenti** |
| VM | **VM** con **Metodo** (**Ordinato (spegnimento)** o **Snapshot a caldo**) e **Solo blocchi modificati**, vedi la [guida al backup delle VM](vm-backup-ssh-setup.md#per-vm-method) |
| Set di cartelle | **Cartella**, **Pattern di esclusione** e **Salta i file più grandi di** |
| Chiavetta flash | **Esportazione zip del flash**, che scrive ogni backup della flash come semplice `.zip` in una cartella a tua scelta, in un solo passaggio così uno strumento di sincronizzazione non vede mai un file a metà. Un backup della flash che contiene meno del dovuto lascia al suo posto l'ultimo ZIP, e l'esecuzione dell'esportazione lo segnala. |
| Dataset ZFS | i dataset figli, i container da fermare e i comandi attorno allo snapshot, **Replica** e **Prova l'accesso agli snapshot**, vedi [Dataset ZFS](zfs-datasets.md) |

Le impostazioni si salvano da sole mentre le cambi.

![La scheda Impostazioni di un container, con Piano proprio nella prima scheda.](assets/screenshots/backups/entry-settings-dark.png#only-dark)
![La scheda Impostazioni di un container, con Piano proprio nella prima scheda.](assets/screenshots/backups/entry-settings-light.png#only-light)

### Scheda Verifica {#verify-tab}

- **Controlli** mostra la verifica di ripristino che segue il primo backup. **Verifica ripristino** la esegue di nuovo sul backup più recente: BombVault ripristina un campione di al massimo 100 file e 256 MiB in una cartella temporanea e fa rileggere a restic ogni file confrontandolo con i suoi hash.
- **Test di avvio**, su un container, ripristina il backup più recente in una copia isolata e la avvia: un nome che inizia con `bombvault-test-`, una rete Docker interna propria senza porte pubblicate e senza vie verso la LAN, 1 CPU e 2 GiB di memoria. Riesce se la copia risulta sana, risponde sulla sua prima porta esposta oppure, in mancanza di entrambe, resta in esecuzione. L'originale non viene mai toccato, e la copia, la sua rete e i suoi dati vengono rimossi alla fine, anche dopo un riavvio nel mezzo di un test. I container sulla rete host, quelli privilegiati, quelli con dispositivi e quelli che hanno bisogno di un altro container risultano non testabili. **Test di avvio** in **Impostazioni, Verifica, Controlli automatici** prova un container per esecuzione, quello provato da più tempo per primo.
- **Anomalie** imposta la sensibilità e il livello di notifica propri di questo elemento e mostra i suoi riscontri aperti.
- **Dimensione per cartella** mostra cosa occupa spazio nel backup più recente e quanto di esso ha portato l'ultimo backup, un livello alla volta.
- **Esecuzioni recenti** elenca le ultime esecuzioni con inizio, fine e durata. Un clic mostra i dettagli.

![La scheda Verifica di un container con Dimensione per cartella aperta.](assets/screenshots/backups/entry-verify-dark.png#only-dark)
![La scheda Verifica di un container con Dimensione per cartella aperta.](assets/screenshots/backups/entry-verify-light.png#only-light)

## Pattern di esclusione {#excludes}

La scheda **Pattern di esclusione** accetta un pattern per riga. Scrivi i percorsi come li vedi dentro il container, come `/config/Library/Application Support/Plex Media Server/Cache`, oppure un nome semplice come `.git`, che corrisponde a qualsiasi profondità. Su un set di cartelle, scrivi il percorso come lo conosce l'host, come `/mnt/user/data/cache`. Un'anteprima sotto il campo mostra a cosa corrisponde ogni riga, e avvisa quando una riga non corrisponde a nulla o escluderebbe tutto. Una riga con `/` o `*`, o una che nomina un'intera cartella salvata, viene ignorata, così un'esclusione non può mai svuotare un backup. Per lasciare fuori un'intera cartella, deselezionala invece in **Cartelle da salvare**.

Per le immagini note come Plex, Jellyfin, Sonarr, Radarr, Immich e Nextcloud la scheda propone le cartelle che l'app riempie di nuovo da sola, come cache, log e miniature. Nulla viene escluso finché non premi **Escludi selezionati**.

Un nuovo set di cartelle parte con il gruppo **Residui di sistema** attivo: `.DS_Store`, `Thumbs.db`, `desktop.ini`, `@eaDir` (Synology), `.Recycle.Bin` (il plugin Recycle Bin di Unraid), `.Trash-*` e `*.tmp`. Ognuno è un nome semplice, quindi corrisponde a qualsiasi profondità sotto la cartella, e puoi disattivarne uno qualsiasi prima di creare il set. Un set di cartelle esistente mantiene le esclusioni che ha. **Escludi residui di sistema** nella sua finestra di modifica offre le stesse righe, che entrano nel set solo dopo che premi **Escludi selezionati** e salvi.

**Salta i file più grandi di** tiene fuori dai backup di un set di cartelle ogni file sopra la dimensione che imposti, così i video grandi restano fuori senza un pattern per ogni tipo di file. Il limite lo imposti in MB o GB quando aggiungi il set o nella sua finestra di modifica, e con il campo vuoto vengono salvati file di qualsiasi dimensione.

La stessa scheda porta avvisi che la scansione di una cartella non può vedere. Immich, per esempio, tiene album, volti e date in un database PostgreSQL in un container separato, quindi un backup dei file del solo container Immich ripristina le immagini senza nulla di tutto questo, e il ripristino sembra riuscito. Salva anche il container del database.

## Dump dei database {#database-dumps}

I container PostgreSQL, MySQL e MariaDB che BombVault riconosce vengono scaricati in un dump prima di ogni backup, dal server in esecuzione, in un punto di ripristino a sé accanto ai file. Questo copre le immagini ufficiali, PostGIS, TimescaleDB, pgvector, pgautoupgrade, le immagini di database di Immich, le immagini MariaDB di linuxserver, yobasystems e jc21 e mysql-server di Oracle. Un container che somiglia soltanto a un database ottiene la stessa opzione, disattivata finché non la scegli.

Il dump scorre direttamente nel repository e non viene mai scritto su un disco. Le credenziali vengono dalle variabili del container stesso, compresi i segreti `*_FILE`, e non lo lasciano mai. La scheda **Database** nella scheda Impostazioni del container dice se la cartella dei dati viene salvata da ferma, copiata mentre gira o non salvata, e attiva o disattiva il dump per questo container. L'etichetta `bombvault.dbdump=false` fa lo stesso e prevale sulla scheda. **Dump automatici dei database** in **Impostazioni, Generale** lo imposta per tutti.

Un dump fallito non fa fallire il backup. Compare come esecuzione fallita a sé con il motivo e invia una notifica. I dump non vengono mai ricaricati da soli: scaricane uno, semplice o compresso, salvalo in una cartella oppure importalo in un database appena avviato con un clic nella scheda **Backup**. Per riavere un dump senza BombVault vedi [Riavere un dump del database](offsite-recovery.md#database-dumps). Quando uno fallisce vedi [Un dump del database è fallito](troubleshooting.md#a-database-dump-failed).

## Comandi e altri container {#commands}

- **Comandi prima e dopo** girano dentro il container con `sh -c`, per esempio per scrivere una cache su disco. Un comando prima del backup che fallisce lo interrompe. Un comando prima del backup che esce con il codice 75 rinvia invece un backup pianificato, vedi sotto.
- **Arresta altri container** nomina i container da fermare mentre questo viene salvato, come il suo database. Poi ripartono nel loro ordine `depends_on` di Compose, e di default ciascuno deve risultare sano prima che parta il successivo. L'attesa e il suo timeout si trovano sotto **Attendere che le dipendenze siano integre prima di avviare il successivo** nella scheda **Ordine** in **Impostazioni, Calendario**.
- Un container che condivide il namespace di rete, PID o IPC di uno che viene fermato, tramite `--net=container:` o `network_mode: service:` di Compose, si ferma e riparte con esso anche se non è nell'elenco, e parte dopo il container a cui si aggancia. Un container riavviato riceve una nuova rete, e uno rimasto in esecuzione sulla vecchia rete avrebbe solo il suo loopback. L'elenco stesso resta come l'hai impostato. Se non è stato possibile fermare un container del genere, l'esecuzione segnala che resta senza rete finché non viene riavviato. Lo stesso vale per il container di BombVault, che non ferma mai se stesso e non può essere messo nell'elenco.
- Un container che dopo non torna in esecuzione viene nominato nell'esecuzione e in una notifica, anche quando il backup stesso è fallito.

## Quando l'app è occupata {#app-busy}

Un backup ferma il suo container, quindi uno pianificato può aspettare mentre qualcuno usa l'app e riprovare da solo. La scheda **Quando l'app è occupata** nella scheda Impostazioni di un container lo configura:

- **Controllo attività** chiede a Plex, Jellyfin o Emby prima di un backup pianificato se qualcuno sta guardando. Plex viene interrogato con il token del suo `Preferences.xml`, quindi non c'è nulla da inserire. Jellyfin ed Emby richiedono una **Chiave API**, creata nella dashboard del server sotto API keys.
- **Ignora le sessioni in pausa dopo (min)** fa smettere di contare un film messo in pausa per la notte.
- **Esegui il backup quando il server non risponde** decide cosa succede quando non si può interrogare il server: attivo, il backup parte e il registro lo dice. Disattivo, aspetta come se qualcuno stesse guardando.
- **Attendi mentre il container invia dati** serve per le app senza un controllo simile, come un server di giochi o un downloader. Il backup aspetta finché il container ha inviato più di **Occupato da (KiB/s)** in una qualsiasi lettura degli ultimi **Tranquillo per (min)** minuti.
- **Riprova ogni (min)**, **Prova solo in una fascia oraria** con **Prova tra** e **Attendi al massimo (ore)** stabiliscono come procedono i tentativi.
- **Alla fine dell'attesa** rinuncia, il che mostra il backup sotto **Richiede attenzione** con **Riprova**, oppure fa **Esegui comunque il backup**.

Un backup in attesa viene registrato come **Rinviato**, in ambra, e il resto dell'esecuzione prosegue. La panoramica, l'elenco e l'elemento lo mostrano con il prossimo tentativo, e l'avviso di ritardo e lo stato di protezione lo aspettano fino alla sua scadenza. Ricevi una notifica quando viene rinviato e una quando finisce, non una per ogni tentativo. Un tentativo aspetta mentre gira un altro backup, e un'attesa continua dopo un riavvio. Un backup che avvii tu parte sempre subito, sia con **Esegui backup ora**, sia con **Riprova**, con una selezione, con l'API o con MCP, e uno che passa chiude un'attesa in sospeso.

La scheda Impostazioni del container ha anche un modo più vecchio e semplice: **Attendi che l'app sia inattiva** con **Attendi al massimo (ore)**. Il backup parte non appena l'app è inattiva, cosa che definisce la scheda **Inattività prima del backup** in **Impostazioni, Calendario**. I membri di uno stack Compose in programma nella stessa esecuzione aspettano insieme, e il backup in attesa non tiene alcun lock, così gli altri container proseguono.

![La scheda Quando l'app è occupata di un container Plex con il controllo attività configurato.](assets/screenshots/backups/app-busy-dark.png#only-dark)
![La scheda Quando l'app è occupata di un container Plex con il controllo attività configurato.](assets/screenshots/backups/app-busy-light.png#only-light)

### Esempio: Plex aspetta mentre qualcuno guarda {#example-plex}

Il backup completo gira ogni notte alle 03:00. Nessuno dovrebbe vedere un film interrompersi perché Plex si è fermato per il suo backup, ma il backup deve comunque avvenire prima del mattino.

1. Apri **Backup**, poi l'elemento `plex`, poi la sua scheda **Impostazioni**.
2. In **Quando l'app è occupata** imposta **Controllo attività** su Plex. Non c'è nulla da digitare.
3. Imposta **Ignora le sessioni in pausa dopo (min)** su `30`, così un film messo in pausa a mezzanotte smette di contare a mezzanotte e mezza.
4. Lascia attivo **Esegui il backup quando il server non risponde**.
5. Imposta **Riprova ogni (min)** su `15`.
6. Attiva **Prova solo in una fascia oraria** e imposta **Prova tra** su `22:00` e `06:00`.
7. Imposta **Attendi al massimo (ore)** su `3` e **Alla fine dell'attesa** su **Esegui comunque il backup**.

Cosa succede in una notte in cui qualcuno sta ancora guardando alle 03:00: BombVault interroga Plex, trova una sessione in riproduzione e registra il backup come **Rinviato** con il prossimo tentativo alle 03:15. Gli altri container dell'esecuzione vengono salvati come al solito. Quando il film finisce alle 04:10, il tentativo delle 04:15 trova Plex inattivo e lo salva, e l'attesa finisce con una notifica. Se il film fosse ancora in corso alle 06:00, l'attesa arriverebbe alla sua fine e Plex verrebbe salvato comunque, così i suoi backup non restano mai indietro di più di tre ore.

Per un tuo controllo, fai uscire il **Comando pre-backup** con il codice 75 mentre l'app è occupata, per esempio `[ "$(cat /tmp/players)" = 0 ] || exit 75`. Altri sintomi e rimedi sono in [Risoluzione dei problemi](troubleshooting.md#deferred-backups).

## Esportazioni semplici {#exports}

restic resta il motore, ma un'esportazione ti dà una copia che non richiede né BombVault né restic.

- **Esporta container** ed **Esporta VM** sotto **Altro** nella pagina di un elemento scrivono una copia com'è in questo momento, accanto al repository: le cartelle da salvare del container più il suo template Unraid, oppure le immagini disco della VM più la sua definizione, ripristinabile con `virsh define`.
- **Esporta** su uno snapshot scrive un backup salvato nella cartella di esportazione del server, come tar, zip o un repository restic a sé, e può prendere uno snapshot o tutti. Un backup della flash e un auto-backup contengono chiavi, quindi per esportarli servono una password di accesso e un accesso sull'istanza.

Con una password di accesso impostata, BombVault blocca con essa le esportazioni tar e ZIP, ZIP della flash compreso. Ogni file finisce allora in `.age` e accanto c'è un piccolo file chiave chiamato `open-with-password-….key`. Con quello, la tua password e [age](https://age-encryption.org) 1.3 o successivo, l'esportazione si apre su qualsiasi computer senza BombVault:

```bash
age -d -i open-with-password-1a2b3c4d.key -o plex.tar.gz plex.tar.gz.age
```

age chiede la password e scrive il file. Un backup della flash che scarichi arriva come un unico ZIP con dentro entrambi i file. Tieni il file chiave insieme alle sue esportazioni: dopo un cambio di password le nuove ricevono un nuovo file chiave, e le più vecchie si aprono ancora con il loro e la password di allora. Senza password di accesso le esportazioni sono file semplici. Le tue chiavi age di una versione precedente restano valide finché non le rimuovi in **Impostazioni, Sistema**.

## Cosa ti dice un'esecuzione {#run-notes}

- **Tempi.** Ogni esecuzione riporta inizio, fine e durata, e ogni elemento ha le sue **Esecuzioni recenti**.
- **Perché un backup è stato lento.** Mentre un backup gira, BombVault osserva quanto sono occupati la CPU, i dischi e la rete. Quando un backup dura molto più del solito e una cosa era chiaramente al limite, l'esecuzione lo dice, per esempio "Il disco di destinazione disk1 era occupato al 98%". Altrimenti non dice nulla.
- **Avanzamento di controlli e potature.** Il registro attività e la scheda **Controlla i backup** mostrano fin dove ha contato restic, come *12 di 47 pack*, con il tempo rimasto in quel passo quando c'è abbastanza per stimarlo.
- **File che non ha potuto leggere.** Un backup che è andato a buon fine ma ha lasciato fuori qualcosa colora di arancione la sua riga e nomina ciò che è stato lasciato fuori.
