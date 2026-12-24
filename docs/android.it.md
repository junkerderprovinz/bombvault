# App Android

L'app Android fa due cose, e puoi usarne una o entrambe. Fa il backup del telefono stesso, con le sue app e cartelle, e controlla le istanze BombVault del tuo gruppo. Alla prima apertura chiede cosa vuoi fare: **Fai il backup di questo telefono**, **Controlla un'istanza** o tutte e due. L'altra la puoi aggiungere più avanti nelle impostazioni.

In basso ci sono le schede **Panoramica**, **Backup**, **Ripristina**, **Cronologia** e **Istanze**. La panoramica mostra l'ultimo backup e il prossimo, come stanno le tue istanze e, in **Qui servi tu**, cosa resta da fare, per esempio una chiave di ripristino che non hai ancora annotato.

## Come ottenere l'app {#install}

- **Impostazioni, App:** la scheda dell'app Android offre l'APK per la release che gira sul tuo server, con un codice QR da inquadrare con il telefono, e rimanda alla scheda su F-Droid.
- **APK:** ogni release ha `bombvault-android.apk` sulla sua pagina, e [questo link](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) scarica sempre l'ultima versione. Serve Android 10 o successivo, e Android chiede una volta se l'app con cui apri il file può installare app.
- **Google Play:** [BombVault su Google Play](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). È firmata con la stessa chiave dell'APK, quindi l'una si installa sopra l'altra.
- **F-Droid:** [BombVault su F-Droid](https://f-droid.org/packages/bombvault.halleluja.design/). F-Droid compila l'app dal sorgente e la firma con la propria chiave, quindi una nuova release gli arriva dopo qualche giorno. Per passare dall'app F-Droid all'APK, disinstalla prima l'altra.

Associa l'app a server con la versione 9.7.0 o successiva. Un server con una versione più vecchia può stare nello stesso gruppo, ma mostra il telefono come una semplice istanza.

## BombVault sul telefono {#phone}

BombVault gira sul telefono stesso e per farlo non ha bisogno di un server. Serve un telefono con ARM a 64 bit. restic e rclone sono già nell'app, e ogni backup è cifrato.

Finché BombVault è attivo vedi una notifica, che evita che Android lo chiuda. Dopo un riavvio del telefono riparte da solo. Android chiede una volta se l'app può inviare notifiche.

### Posizione di archiviazione {#storage}

La scegli in **Impostazioni, Posizione di archiviazione**:

- **Su questo telefono:** una cartella nella memoria del telefono, su una scheda SD o su una chiavetta USB.
- **In rete:** SMB, SFTP o WebDAV.
- **Nel cloud:** Google Drive, OneDrive, Dropbox e altri con accesso nel browser, servizi come MEGA e Proton Drive con i tuoi dati di accesso, altri con una chiave API o un token del tuo account, e Nextcloud, ownCloud, OpenCloud, OxiCloud o Seafile sul tuo server. Se il tuo account usa la verifica in due passaggi, per MEGA, Proton Drive, iCloud Drive e Internxt puoi inserire anche il codice.
- **Archiviazione a oggetti:** Amazon S3, Backblaze B2, Azure Blob Storage, OpenStack Swift e molti altri, con **S3 personalizzato** per qualsiasi altro servizio che funziona come S3.

BombVault prova la connessione prima di salvare qualcosa, quindi un indirizzo o una password sbagliata si nota subito. Quando lo spazio scarseggia la panoramica te lo dice, e **Fai spazio** elenca i backup che puoi eliminare. I backup protetti e il più recente restano sempre.

### App, cartelle e piani {#plans}

In **Backup** scegli le app e le cartelle, e cos'altro del telefono includere: le reti Wi-Fi salvate, gli SMS, il registro chiamate e i contatti. Il piano principale salva tutto secondo l'orario che imposti. Se vuoi, aspetta il Wi-Fi, il caricabatterie o una batteria abbastanza carica. Puoi aggiungere piani tuoi per app, cartelle o il telefono, e uno che elimina i backup delle app che hai tolto da tempo. Il riquadro **Fai il backup ora** nelle impostazioni rapide avvia un backup senza aprire l'app.

Con il root vengono salvate anche le autorizzazioni di ogni app. Tocca un'app nell'elenco se vuoi lasciare fuori le sue. Le app già presenti sul telefono non entrano nel backup. BombVault lascia fuori anche se stesso, le sue impostazioni vanno nel backup da sole.

Anche gli SMS, il registro chiamate e i contatti richiedono il root, perché l'app non chiede ad Android nessuna di queste autorizzazioni. I messaggi di testo ricevuti e inviati vengono salvati, le immagini e gli altri allegati no. I contatti che appartengono a un account, come Google, tornano con la sua sincronizzazione, quindi BombVault prende solo quelli che si trovano unicamente sul telefono. I gruppi di contatti restano fuori.

Gli ultimi tre backup di ogni app e tutti i backup di una cartella restano finché non scegli un numero tuo nel piano. In **Cronologia** puoi scrivere una nota su un backup e proteggerlo. Un backup protetto resta, qualunque sia il numero.

Quando un backup fallisce o è in ritardo, BombVault ti avvisa con una notifica. Puoi disattivare ogni tipo di notifica nelle impostazioni dell'app, in Aspetto. Se i tuoi backup vanno su una chiavetta o una scheda non inserita, il backup previsto aspetta e parte entro un minuto da quando la inserisci.

Con il root, BombVault ferma un'app mentre ne legge i dati, così nulla cambia a metà. Su Android 13 e successivi l'app conserva le sue sveglie e le attività pianificate. Sulle versioni precedenti Android le trattiene finché non riapri l'app, quindi lì, dopo un backup, apri una volta la tua app di messaggi e la sveglia.

### Accesso {#access}

**Impostazioni, Accesso** mostra cosa può fare BombVault sul telefono:

- **Tutti i file:** senza questo permesso BombVault non vede le tue cartelle. Android apre la pagina in cui lo concedi.
- **Root:** Android non lascia che un'app legga i dati di un'altra, quindi senza root vengono salvate solo le app stesse. Con il root si aggiungono le loro impostazioni, gli account e i salvataggi dei giochi, e anche le reti Wi-Fi, gli SMS, il registro chiamate e i contatti. Il tuo gestore root te lo chiede una volta, e nella stessa pagina puoi disattivarlo di nuovo. Alcuni gestori root, come APatch e KernelSU, non chiedono nulla. Consenti prima BombVault nel loro elenco di app.
- **Shizuku:** installa le app ripristinate senza root e senza chiederti ogni volta. Lo avvii tu dopo ogni riavvio del telefono. L'app elenca le edizioni tra cui puoi scegliere e apre quella che scegli. L'ultima versione di [Shizuku](https://shizuku.rikka.app/download/) stesso è di maggio 2025. Funzionano anche i fork ancora mantenuti, come [Shizuku-Next](https://github.com/rushiranpise/Shizuku-Next) e [quello di HSSkyBoy](https://github.com/HSSkyBoy/Shizuku), e si adattano meglio alle versioni più recenti di Android.
- **Ottimizzazione della batteria:** disattivala per BombVault, altrimenti Android potrebbe fermare un backup di notte.
- **Regole in background del telefono:** i telefoni Xiaomi, OnePlus, OPPO, vivo, Huawei, Samsung e Asus hanno regole proprie per le app in background. Il pulsante ti porta lì. Consenti BombVault, altrimenti un backup pianificato potrebbe non partire.

### Chiave di ripristino {#key}

La chiave è fatta di dodici parole. Scrivile su carta in **Impostazioni, Chiave di ripristino** e conserva il foglio in un posto sicuro. Senza di esse nessuno può aprire il backup quando il telefono non c'è più, nemmeno tu. Prima di segnarla come fatta, l'app ti chiede tre delle parole.

### Ripristinare {#restore}

In **Ripristina** scegli un backup e recuperi tutto, tutte le app, tutte le cartelle o singole voci. Decidi tu quali parti di un'app tornano e se vanno al posto originale o in una cartella a tua scelta. Senza root Android ti chiede conferma per ogni app che installa, a meno che Shizuku non sia attivo.

I dati di un'app tornano esattamente come sono stati salvati, e ciò che l'app ha salvato da allora va perso. I file nelle cartelle condivise di un'app, come le immagini di un'app di messaggi, restano. Le reti Wi-Fi tornano su Android 11 e successivi. SMS, chiamate e contatti si aggiungono a ciò che c'è sul telefono, e nulla compare due volte.

Se un'app non funziona su questo telefono, BombVault lo dice prima che inizi. Quando reinstalli un'app che ha ancora dati in un backup, una notifica propone di riportarli. Per questo serve il root.

Con il root puoi riprendere anche l'ID dispositivo delle app. In quel caso il telefono si riavvia una volta alla fine.

### Passare a un telefono nuovo {#move}

Installa l'app sul telefono nuovo e tocca **Trasferisci da un vecchio telefono**. Inserisci la scheda SD o la chiavetta USB, oppure collegati al posto in cui si trova il backup. Poi inserisci le dodici parole del vecchio telefono. BombVault mostra cosa ha trovato, e tu porti con te tutto o una selezione, insieme ai tuoi piani e alle impostazioni.

## Associazione con il codice QR {#pairing}

1. Su un server qualsiasi del tuo gruppo apri **Impostazioni, Associazione** e scegli **Mostra frase**. Compaiono le dodici parole con un codice QR accanto.
2. Nell'app apri **Impostazioni, Istanze** e tocca **Associa un'istanza**. Tocca **Inquadra codice QR** e punta il telefono sul codice, oppure incolla o digita le parole. La prima volta che apri lo scanner, Android chiede l'accesso alla fotocamera.
3. Il telefono aspetta poi nella scheda **In attesa di approvazione** in **Impostazioni, Associazione** sui server del gruppo. Premi **Approva** su uno di essi. Le parole da sole non fanno entrare nessun nuovo dispositivo, vedi [Associare le istanze](offsite-recovery.md#pairing).

Il telefono entra nel gruppo come un'altra istanza e riceve tutti i suoi server. Legge ciò che gira su ogni server attraverso il gruppo senza un accesso, a casa direttamente e fuori casa tramite il relay. Come funziona il gruppo in sé è descritto in [Associare le istanze](offsite-recovery.md#pairing).

L'app entra nel gruppo tramite il suo relay, anche a casa. Se il relay delle tue istanze è su **Auto-ospitato**, inquadra il codice: contiene l'indirizzo del relay, le dodici parole da sole no. Con **Questa istanza** il telefono segue le tue istanze su quel relay e usa **ParleyPort** finché quel relay non risponde.

**Dissocia** accanto a un'istanza la toglie dal telefono. Quando togli l'ultima, il telefono esce dal gruppo.

## Fuori casa {#away}

L'app prova prima un server al suo indirizzo. Quando non risponde, come sulla rete mobile, apre invece l'interfaccia del server tramite il relay del gruppo. Un server del gruppo di cui l'app non conosce ancora l'indirizzo si apre allo stesso modo. Se né l'indirizzo né il relay rispondono, la scheda **Istanze** lo mostra come **Non raggiungibile**.

Tramite il relay la pagina raggiunge ciò che un telefono associato raggiunge a casa, come descritto più sotto. L'accesso con la password e il salvataggio di file funzionano solo all'indirizzo del server. Le barre di avanzamento si aggiornano ogni due secondi invece che in continuo. I file dell'interfaccia restano sul telefono dopo la prima visita, così le visite successive si caricano più in fretta. Un server più vecchio della 10.0.0 si apre solo al suo indirizzo.

L'app accetta una risposta solo se il server l'ha firmata con la chiave che l'app ha fissato quando ha incontrato quel server per la prima volta. Se in seguito il server risponde con un'altra chiave, l'app ti mostra l'impronta della nuova chiave, e la pagina si apre solo dopo che ti sei fidato.

## Cambiare istanza {#switch}

La scheda **Istanze** mostra un'istanza alla volta, con i suoi job, le ultime esecuzioni e se è **Connesso** o **Non raggiungibile**. Da lì puoi avviare un job o annullarne uno in corso. Se hai più istanze, tocca il nome in alto per cambiare.

Tocca **Apri l'interfaccia completa** e le pagine dell'istanza si aprono in una finestra, a casa direttamente e altrimenti tramite il relay. La freccia indietro accanto al nome dell'istanza la chiude.

## Accesso su un telefono associato {#sign-in}

Un telefono associato al tuo gruppo apre ciascuno dei suoi server già con l'accesso effettuato. Prima di caricare una pagina chiede a quel server, attraverso il gruppo, una sessione, e un server la consegna solo a un membro che è un telefono.

Un telefono associato non ottiene tutto ciò che ottiene una password. La sua sessione raggiunge un elenco fisso di ciò che l'app mostra: la panoramica, le esecuzioni e il registro attività, i backup da consultare, avvio, verifica e ripristino, le anomalie, il controllo degli aggiornamenti e la pagina Istanze da consultare, senza i repository ricevuti e le sorgenti di prelievo dei suoi membri. Nelle pagine dei backup e degli elementi può anche inserire un elemento nella pianificazione o toglierlo, rifiutarlo, aggiungere un tag a un backup, rimuovere gli snapshot rimasti di un albero ZFS e cercare elementi nello spazio dei backup. L'aggiunta di un elemento resta all'interfaccia web, perché il nuovo elemento si sceglie tra le cartelle del server. Destinazioni, server ZFS e comandi tornano senza indirizzi, credenziali e segreti.

Un ripristino che sostituisce l'originale esegue prima il backup dello stato attuale: un container, una VM, un set di cartelle, un intero stack Compose con la sua cartella di progetto, un plugin della flash (viene salvata la flash) e un dump di database importato nel database in uso (viene salvato il container). Se quel backup non riesce, non viene sostituito nulla. Un ripristino in una cartella, come un dump di database salvato in una cartella, finisce in una nuova cartella dentro la cartella di ripristino impostata in **Impostazioni, Ripristino**, e la finestra non ne offre altre.

In **Altre sorgenti**, **Da una vecchia cartella di backup** apre il repository di un'altra istanza con la sua chiave o il suo kit di ripristino. Un repository in rete si apre con le credenziali che inserisci, usate solo per quella sessione e mai rimandate indietro. Una cartella sul server si apre solo da dentro la cartella di ripristino, e ogni elemento torna come file in una nuova cartella lì: un container o una VM non viene ricreato dal telefono. **Importa dal plugin Appdata.Backup** e **Job da Duplicati, Duplicacy o Borg** richiedono un accesso sul server stesso, perché leggono cartelle in qualsiasi punto del server o creano destinazioni e credenziali.

Un'anomalia confermata o segnata come attesa sul telefono mantiene i backup vecchi che trattiene finché qualcuno non accede con la password e sceglie **Non conservare più i backup vecchi** tra i rilevamenti chiusi. Chiavi, kit di ripristino, depositi della chiave, impostazioni ed eliminazione dei backup restano legati a un accesso sul server stesso, e tutto il resto risponde che serve quell'accesso. Tramite il relay vale lo stesso elenco, anche su un server senza password.

Ogni telefono che il gruppo ha fatto entrare accede da solo, e non c'è nessun interruttore per questo. Un reset della password fa uscire ogni telefono, e i telefoni poi accedono di nuovo da soli. Per tenere fuori un telefono, rimuovilo nella pagina Istanze.

## Certificati {#certificates}

Un certificato autofirmato viene considerato attendibile una volta, tramite la sua impronta SHA-256. L'app te lo chiede la prima volta che apri l'interfaccia completa del server. Quando in seguito il server ne mostra uno diverso, l'app ti avvisa e lo apre solo dopo che ti fidi del nuovo certificato.

## Il telefono nella pagina Istanze {#instances}

Il telefono ha una scheda propria nella pagina Istanze di ogni server del gruppo, contrassegnata come app Android e col nome che il telefono ha nelle impostazioni di Android. Non ha un riepilogo, perché il telefono tiene per sé i propri backup. **Rimuovi** la toglie dalla pagina e termina subito la sua sessione, come fa anche disattivare **Interroga questa istanza** sotto **Monitoraggio** nei suoi dettagli. **Rimuovi** ritira anche l'accesso che il telefono ha ricevuto per il server ricevente di questo server. I suoi backup lì restano e, appena riattivi il telefono, può accedere al server ricevente dalla sua panoramica. Se disattivi un telefono, conserva questo accesso. Il telefono conosce ancora le parole, quindi riappare quando si apre la sua app, ma disattivato, e non riceve una sessione finché qualcuno non lo riattiva. Per un telefono perso rimuovi la sua scheda su ogni server, oppure fai **Lascia il gruppo** a ogni istanza e associale di nuovo con parole nuove. Lasciare il gruppo ritira anche gli accessi di tutti i suoi telefoni ai server riceventi.

Un telefono associato prima della 10.0.0 comincia a firmare le sue chiamate alla prima visita dopo l'aggiornamento, e ogni server tiene la prima chiave che riceve per il telefono. Se qualcun altro che conosce le parole del gruppo arriva prima mentre il telefono è offline, quel server respinge da quel momento il telefono, e l'app non riesce più ad aprirlo tramite il relay. Per rimediare, accedi a quel server in un browser, scegli **Dimentica chiave** sulla scheda del telefono nella pagina Istanze e poi **Conferma di dimenticare**, e riapri l'app. Il server prende la chiave del telefono alla chiamata successiva. Se il telefono viene respinto di nuovo, qualcun altro ha le parole: fai **Lascia il gruppo** a ogni istanza e associale di nuovo con parole nuove, come per un telefono perso.

## Nodi {#nodes}

I [nodi](nodes.md) si gestiscono nell'interfaccia web. La sessione di un telefono associato non li raggiunge, quindi l'app non mostra schede dei nodi nella pagina Istanze, né la scheda **Nodi** nella panoramica, né sezioni dei nodi in **Backup**, e **Mostra frase** nella finestra **Aggiungi** risponde che serve un accesso sul server stesso. Apri il server in un browser e accedi con la password per aggiungere un nodo, cambiare dove vanno i suoi backup o ripristinare uno dei suoi elementi.

## Impostazioni {#settings}

L'ingranaggio apre le impostazioni dell'app. Oltre a posizione di archiviazione, orario, chiave di ripristino, accesso e istanze ci trovi:

- **Aspetto:** chiaro o scuro, colori, angoli, etichette, animazioni e altro. L'aspetto vale solo per questo telefono e lascia le tue istanze come sono. Qui recuperi anche gli avvisi che hai chiuso.
- **Blocco dell'app:** chiede il blocco schermo quando apri l'app, con impronta o volto se vuoi, e di nuovo dopo il tempo che scegli.
- **Riquadro «Fai il backup ora»:** aggiunge il riquadro alle impostazioni rapide.
- **Backup delle impostazioni:** salva le tue istanze e le impostazioni dell'app in un file e le recupera. Con una password tutto il file è cifrato e può contenere i tuoi dati di accesso. Prima di sostituire qualcosa, l'app mostra cosa contiene il file. La scheda **Backup automatici** salva da sola un file così ogni pochi giorni e ne tiene quanti ne imposti.
- **Info:** la versione, **Novità**, i componenti e un **Rapporto errori** da salvare come file ZIP quando qualcosa va storto. Non contiene password, chiavi o frasi.

L'app parla la lingua del tuo telefono.

## Download e upload {#files}

La sessione di un telefono associato salva un solo tipo di file: un dump di database si scarica nella cartella Download del telefono quando l'app apre il server al suo indirizzo. Per tutto il resto accedi prima con la password all'indirizzo del server. Con questo accesso, esportazioni, kit di ripristino e ZIP della flash finiscono nella cartella Download del telefono, come farebbero da un browser, e l'importazione delle impostazioni apre il selettore di file del telefono. Tramite il relay non viene salvato alcun file.

## Su uno schermo touch {#touch}

Sotto un dito nulla scorre in hover, quindi un controllo si attenua finché lo tieni premuto, e un pulsante con il logo di un marchio si illumina nel colore del marchio finché il dito non si solleva. Una pressione lunga su un pulsante vale come un tocco lento e non apre alcun menu dei link. Un tocco su un pulsante disattivato mostra perché lo è, finché non tocchi altrove.

## In un browser {#browser}

Chrome ed Edge possono installare l'interfaccia web di BombVault come app in una finestra propria, sul telefono come sul computer. Non viene messo in cache nulla, quindi un aggiornamento si vede subito.

## Privacy {#privacy}

L'app non ha account, pubblicità né analytics. Lavora in background solo per fare il backup del telefono, se lo hai chiesto tu. La sua [informativa sulla privacy](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) elenca cosa memorizza e cosa invia e dove.
