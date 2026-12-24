# Uzly

Uzel je další BombVault, který se k tvému připojil frází z dvanácti slov, třeba na VPS, na malém serveru u kamaráda nebo na počítači s [desktopovou aplikací](desktop.md). BombVault, ke kterému se připojil, na této stránce nazývaný **domovská instance**, může plánovat jeho zálohy: co zálohuje, kdy a kam zálohy jdou. Staráš se o něj z webového rozhraní domovské instance, vedle vlastních položek.

![Karta uzlu vps-falkenstein na stránce Instance: Připojeno, jeho verze, jeho zálohy na přijímacím serveru a kdy se zálohuje která sekce.](assets/screenshots/nodes/card-dark.png#only-dark)
![Karta uzlu vps-falkenstein na stránce Instance: Připojeno, jeho verze, jeho zálohy na přijímacím serveru a kdy se zálohuje která sekce.](assets/screenshots/nodes/card-light.png#only-light)

## Jak to funguje {#how-it-works}

- **Uzel si vytváří vlastní klíč.** Když ho domovská instance převezme, uzel vytvoří klíč, ze kterého se odvozuje jeho spojení i jeho zálohy, a přes skupinu předá domovské instanci kopii zapečetěnou jen pro ni. S touto kopií domovská instance na uzel dosáhne a otevře jeho zálohy.
- **Uzel nepotřebuje otevřený port.** Domovská instance a uzel spolu mluví přes přeposílač vlastním soukromým spojením. Domovská instance každý požadavek zahajuje a podepisuje a uzel po domovské instanci nechce nic kromě svého pozdravu. Jediný cíl, který otevřený port potřebuje, je [ponechání záloh na uzlu](#keep-on-node).
- **Zálohy nikdy nejdou přes přeposílač.** Uzel je posílá rovnou tam, kam vybereš: na přijímací server domovské instance, do některého z cílů domovské instance nebo na rest-server přímo na uzlu.
- **Domovská instance plánuje zálohy uzlu.** Dokud domovská instance uzel plánuje, spouští jeho zálohy, hlídá, jak probíhají, a posílá upozornění. Když je **Nechat plánovat tento server** vypnuté, uzel zůstává členem skupiny a zálohuje podle vlastního plánu.
- **Server zálohuje kontejnery a sady složek, počítač zálohuje složky.** VM, flashka, datové sady ZFS a autozáloha zůstávají plným instalacím.
- **Uzly přidané souborem compose fungují dál.** Takový uzel si ponechá svůj `APP_KEY` a `NODE_HOME` a tato stránka platí i pro něj. Nové uzly se připojují frází.

Spojení používá vlastní přeposílač domovské instance, když ho její skupina má, a jinak přeposílač projektu.

## Než začneš {#before-you-start}

- **Přihlašovací heslo na domovské instanci.** Dvanáct slov se ukáže, až se znovu přihlásíš heslem, viz [Přihlášení](configuration.md#login). Uvolnění uzlu a otevírání jeho položek přihlášení vyžadují také.
- **BombVault na nové instanci.** Na server ho nainstaluj tak, jak popisuje [Začínáme](getting-started.md#generic-docker-host). Na počítač s Windows nebo Linuxem nainstaluj [desktopovou aplikaci](desktop.md#install). BombVault, který má vlastní uzly, se sám uzlem stát nemůže.
- **Místo pro zálohy**, jedno ze tří v části [Kam jdou zálohy](#placement). Nejbezpečnější volbou je přijímací server, protože tam uzel nemůže nic smazat.

## Přidání uzlu {#add}

1. Na domovské instanci otevři **Instance** a vpravo dole zvol **Přidat**.
2. **Druh.** Vyber **Server s BombVault** nebo **Počítač** a zvol **Další**. Když je zapnutá sekce **Datové sady ZFS**, okno nabízí také **Server ZFS**, na kterém BombVault neběží a na který se dosahuje přes SSH, viz [Odeslání na server ZFS](zfs-datasets.md#replica-push).
3. **Fráze.** Zvol **Zobrazit frázi** a znovu se přihlas, pokud se domovská instance zeptá. Objeví se dvanáct slov a **Kopírovat** je uloží do schránky. Pokud domovská instance ještě není v žádné skupině, zvol místo toho **Vygenerovat frázi**. Pak slova zadej na nové instanci:

    - **Na serveru** tam otevři webové rozhraní BombVault, jdi do **Nastavení, Párování**, zvol **Zadat frázi** a zadej dvanáct slov.
    - **Na počítači** zvol při prvním spuštění desktopové aplikace **Připojit k mému serveru**, nebo později **Zadat frázi** v **Nastavení, Párování**, viz [Připojení k serveru](desktop.md#join).

    Okno čeká s textem **Čeká se, až se server připojí…** a pak napíše **vps-helsinki se připojil k tomuto serveru.** Zvol **Další**.

4. **Plánování.** **Nechat plánovat tento server** je zapnuté. Vyber, kam zálohy půjdou, a vyplň, na co se to místo ptá. **Zálohuje denně v** je čas, kdy začnou obě sekce. Domovská instance navrhne půl hodiny po svých vlastních zálohách kontejnerů, aby obě nesahaly na stejné disky naráz. Později můžeš každé sekci dát na kartě vlastní plán.

    ![Krok Plánování: vybraný přijímací server, Adresa pro uzly vyplněná adresou https a Zálohuje denně v 03:00.](assets/screenshots/nodes/add-placement-dark.png#only-dark)
    ![Krok Plánování: vybraný přijímací server, Adresa pro uzly vyplněná adresou https a Zálohuje denně v 03:00.](assets/screenshots/nodes/add-placement-light.png#only-light)

5. Zvol **Hotovo**. Domovská instance uloží plán, řekne uzlu, kam jdou jeho zálohy, ověří, že na ně dosáhne, a napíše **Zálohy jdou sem: https://backup.tower.example.org.**

Když je **Nechat plánovat tento server** vypnuté, **Hotovo** nechá uzel jako člena skupiny, který pokračuje podle vlastního plánu. Karta uzlu má stejný přepínač, kterým plánování zapneš později. Dokud uzel plánuje domovská instance, vlastní plán uzlu jeho kontejnery a složky přeskakuje a spouští je místo toho domovská instance.

Počítač funguje stejně, jen se dvěma rozdíly: zálohuje jen složky, takže **Zálohuje denně v** spouští jeho složky, a zálohy si sám držet nemůže. Pokud adresa přijímacího serveru funguje jen v tvé domácí síti, krok to řekne. Notebook mimo domov pak své zálohy zadrží, dokud nebude zase doma nebo připojený přes VPN.

### Příklad: VPS, který zálohuje na přijímací server {#example-vps}

Domovská instance je krabice s Unraidem jménem `tower`, na které běží [přijímací server](offsite-recovery.md#receiving-server). Reverzní proxy ho zveřejňuje jako `https://backup.tower.example.org`. Na VPS `vps-helsinki` běží Nextcloud a Caddy s daty pod `/srv/appdata`.

1. Na VPS spusť BombVault s obecným souborem compose, se svazkem Host Data a `HOST_SOURCE_ROOT` nastavenými na `/srv/appdata` a s vlastním `APP_KEY`, viz [Jediné povinné nastavení](getting-started.md#the-one-required-setting). Port je navázaný na `127.0.0.1`, takže webové rozhraní zůstane mimo internet:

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

2. `docker compose up -d`, pak otevři tunel příkazem `ssh -L 3443:localhost:3443 vps-helsinki` a na svém počítači otevři `https://localhost:3443`.
3. Na `tower`: **Instance**, **Přidat**, **Server s BombVault**, **Další**, **Zobrazit frázi**. Na VPS: **Nastavení, Párování**, **Zadat frázi** a zadej dvanáct slov.
4. Za pár sekund okno na `tower` napíše **vps-helsinki se připojil k tomuto serveru.** Zvol **Další**.
5. Vyber **Přijímací server této instance** a do **Adresa pro uzly** napiš `https://backup.tower.example.org`. Kontejnery domovské instance se zálohují ve 02:30, takže okno nabídne 03:00. Nech to tak a zvol **Hotovo**.
6. Ve 03:00 domovská instance spustí zálohy uzlu. Druhý den ráno ukáže karta `vps-helsinki` v části **Instance** jeho poslední zálohu a **Zálohy** vypíšou jeho kontejnery ve vlastní sekci.

Jak se data kontejneru najdou na obyčejném hostiteli s Dockerem, popisuje [Rozpoznávání zdrojů zálohy](configuration.md#backup-source-detection).

## Kam jdou zálohy {#placement}

Každý uzel má pro obě své sekce jeden cíl. **Změnit cíl** na jeho kartě ho změní, jakmile je uzel online. Nové místo dostane nové repozitáře a zálohy na starém místě zůstanou, kde jsou.

### Přijímací server této instance {#to-receiver}

Uzel zapisuje na přijímací server domovské instance v režimu append-only: zálohy přidávat může, ale žádnou nesmaže. Dostane tam vlastní přihlášení pojmenované podle uzlu a jeden repozitář na sekci ve vlastní složce. Domovská instance přidá do každého repozitáře svůj klíč a sama je uklízí, protože uzel to nedokáže.

Pokud domovská instance ještě nemá přijímací server, krok to řekne a nabídne **Nastavit přijímací server**. Skupinu k tomu domovská instance nepotřebuje. Vyber složku na sdílené složce a port, zvol **Nastavit a pokračovat** a pak **Hotovo**, jakmile okno server ukáže. Krok s ním pak pokračuje. Podrobnosti jsou v části [Přijímací server](offsite-recovery.md#receiving-server).

Uzel se k serveru dostane přes **Adresa pro uzly**, kterou nastavíš v kroku Plánování nebo v okně **Přijímací server**. Uzel obvykle posílá z internetu, takže adresa musí být jedna z těchto:

- `https://`, například za reverzní proxy, Pangolinem nebo tunelem. Když server ukazuje vlastní certifikát místo certifikátu od veřejné autority, vlož ho ve formátu PEM do **Certifikát**.
- `http://` se soukromou IP adresou, například `10.0.0.5` na spojení WireGuard nebo `100.101.102.103` v Tailscale.

Holé `http://` na veřejnou adresu se odmítne, protože by uzel posílal zálohy přes internet nešifrovaně. Když adresu změníš, domovská instance to oznámí každému uzlu na přijímači a uzel, který je zrovna pryč, se to dozví, až se vrátí.

### Cíl {#to-location}

Uzel zapisuje do některého z cílů domovské instance, na který sám dosáhne: do služby S3 nebo na REST server, přes `https://` nebo na soukromé adrese. Jeho repozitáře tam leží v `bombvault-node-<node id>-containers` a `bombvault-node-<node id>-files`.

Uzel se přihlašuje [uloženými přihlašovacími údaji](offsite-recovery.md#sign-ins) vytvořenými pro něj, které se musí lišit od těch, kterými do cíle zapisuje domovská instance. Pokud okno říká, že žádné nejsou, nejdřív je přidej. S těmito údaji může uzel v cíli obvykle mazat, co tam leží, na rozdíl od přijímacího serveru, a okno na to upozorní.

### Nechat je na uzlu {#keep-on-node}

Uzel si zálohy drží sám, za vlastním rest-serverem v režimu append-only, a domovská instance si z každé sekce stáhne kopii do svého úložiště. Hodí se to pro server, kterému domovská instance nemůže nabídnout místo. Je to jediný cíl, který potřebuje otevřený port, a počítač ho nenabízí.

![Krok Plánování s vybraným Nechat je na uzlu, adresou https://203.0.113.7:8443 a poznámkou o otevřeném portu.](assets/screenshots/nodes/add-keep-dark.png#only-dark)
![Krok Plánování s vybraným Nechat je na uzlu, adresou https://203.0.113.7:8443 a poznámkou o otevřeném portu.](assets/screenshots/nodes/add-keep-light.png#only-light)

1. Do **Adresa uzlu** napiš, kde domovská instance uzel zastihne: jeho veřejnou adresu a volný port, například `https://203.0.113.7:8443`, bez složky za ním. `http://` použij jen se soukromou adresou, jako výše.
2. Uzel na tom portu spustí kontejner `bombvault-node-rest-server` s repozitáři ve složce `bombvault-node` pod Host Data. U `https://` vytvoří pro tu adresu certifikát a domovská instance si ho připne.
3. Povol port ve firewallu uzlu, aby se k němu domovská instance dostala. Port, který na uzlu drží jiný kontejner, se odmítne i se jménem toho kontejneru.

Domovská instance stáhne sekci hned, jak na uzlu skončí její zálohy, a záložně každou hodinu ve čtvrt, i se vypnutým **Stažení**. Co domovská instance stáhla, zůstává u domovské instance jako každá [stažená kopie](offsite-recovery.md#receiver), i když uzel zmizí. Uzel si vlastní repozitáře uklízí, když ho o to domovská instance požádá, protože jeho rest-server mazání nepřijímá, a jeho sady složek vynechávají složku `bombvault-node`, takže nikdy nezálohuje vlastní zálohy.

### Kopie mimo lokalitu spolu s kopiemi domovské instance {#copy-onward}

Zapni **Kopírovat mimo místo spolu se zálohami této instance** v kroku Plánování nebo v **Změnit cíl** a domovská instance bude kopírovat kontejnery a sady složek uzlu do cílů, kam kopíruje své vlastní Kontejnery a Složky, podle stejného plánu. Uzel k tomu nepotřebuje vlastní složku ani vlastní plán kopií.

- Kopie leží ve stejných repozitářích jako kopie domovské instance, pod hostitelem uzlu. Pravidla domovské instance v cíli je nechávají být a domovská instance je uchovává podle pravidla uzlu, téhož, podle kterého [uklízí zálohy uzlu](#schedule).
- Domovská instance čte repozitáře uzlu vlastním klíčem a zapisuje vlastním přihlášením k cíli. Uzel nedostane žádné nové přihlašovací údaje a přijímací server zůstává v režimu append-only. U uzlu, který si zálohy drží sám, kopíruje domovská instance to, co stáhla.
- Repozitáře uzlu mají vlastní nastavení chunkeru, takže jejich kopie v cíli sdílejí s kopiemi domovské instance málo dat.
- V cíli append-only se nic neuklízí, stejně jako u vlastních kopií domovské instance. [Sdílený repozitář](offsite-recovery.md#shared-repository) žádné kopie uzlu nedostává, protože ho jeho vlastník uklízí podle pravidel serverů skupiny.
- Karta ukazuje **Kam jdou kopie** a cíle. Kopie, která selže, je na kartě chybou a pošle upozornění, viz [Hlídání uzlů](#watch).
- Po vypnutí už domovská instance nic nekopíruje. Kopie, které už existují, zůstávají a pravidla domovské instance je dál nechávají být.

#### Příklad: VPS kopírovaný do B2 s kontejnery domovské instance {#example-copy-onward}

`tower` uchovává v **Jak dlouho uchovávat** 7 záloh každého kontejneru a své Kontejnery kopíruje každou noc ve 04:00 do bucketu B2. Bucket uchovává posledních 14. `vps-helsinki` zálohuje na přijímací server `tower`, kde se jeho zálohy uklízejí podle stejných 7. Se zapnutým přepínačem kopíruje `tower` ve 04:00 do bucketu i kontejnery VPS. V bucketu pak je 14 záloh každého kontejneru `tower` a 7 každého kontejneru VPS.

## Kdy uzly zálohují {#schedule}

Plán každého uzlu, který domovská instance plánuje, patří jí. Karta ukazuje plán pro každou sekci, například **Kontejnery** *denně ve 2:00* a **Složky** *týdně (ne) ve 4:00*, a karta počítače ukazuje jen **Složky**. Klik otevře stejný editor jako v [Plány](schedules.md#plans) a změna se uloží hned.

![Plán kontejnerů uzlu otevřený z jeho karty, s Vypnuto, Denně, Týdně, Každých N dní a Cron.](assets/screenshots/nodes/schedule-dark.png#only-dark)
![Plán kontejnerů uzlu otevřený z jeho karty, s Vypnuto, Denně, Týdně, Každých N dní a Cron.](assets/screenshots/nodes/schedule-light.png#only-light)

- **Uzel, který byl pryč**, spustí zmeškané zálohy, jakmile se vrátí. Domovská instance se dívá každých pět minut. Počítač, který byl vypnutý nebo uspaný, to dělá stejně.
- **Zaneprázdněného uzlu** se domovská instance zeptá znovu za pět minut.
- **Počítač zadrží zálohu, která je na řadě,** když běží na baterii, je v síti s měřeným připojením, někdo u něj zálohy pozastavil nebo nedosáhne na místo, kam jeho zálohy jdou. Jeho karta pak vedle **Poslední záloha** ukazuje **Záloha čeká** s důvodem, třeba **Na baterii**.
- **Zatímco domovská instance uklízí** staré zálohy uzlu, uzel nic nespustí, dokud domovská instance neskončí. Na přijímacím serveru a na samotném uzlu se toto okno otevírá každou neděli ve 03:00 a trvá nejvýš šest hodin. V cíli se řídí plánem kopií mimo lokalitu, který má domovská instance pro ten cíl. Domovská instance uchovává zálohy podle vlastního pravidla sekce v **Jak dlouho uchovávat**, nebo podle pravidla cíle, pokud nějaké má.
- **V seznamu běhů uzlu** se zálohy a obnovy, které spustila domovská instance, ukazují jako spuštěné domovskou instancí.

## Hlídání uzlů {#watch}

Karta **Uzly** v Přehledu shrnuje tvé uzly: kolik jich je připojených a které mají chyby nebo otevřené anomálie nebo jsou neaktivní. Objeví se, jakmile máš nějaký uzel. Kliknutí vede na stránku **Instance**, kde má každý uzel vlastní kartu se svou poslední zálohou a chybami.

![Karta Uzly v Přehledu: jeden ze tří uzlů připojený, dvě chyby, jedna anomálie a jeden neaktivní uzel.](assets/screenshots/nodes/overview-card-dark.png#only-dark)
![Karta Uzly v Přehledu: jeden ze tří uzlů připojený, dvě chyby, jedna anomálie a jeden neaktivní uzel.](assets/screenshots/nodes/overview-card-light.png#only-light)

Domovská instance pošle přes své [kanály oznámení](notifications.md) jedno upozornění na epizodu a další až po skončení té epizody:

- **Záloha selhala**, například *BombVault: vps-helsinki: backup failed*, s položkou a důvodem. Epizodu ukončí pozdější záloha té položky, která projde.
- **Uzel je mimo dosah**, například *BombVault: vps-helsinki is out of reach*. Domovská instance počká tak dlouho, kolik činí nejkratší spínač mrtvého muže na repozitářích uzlu, tedy 26 hodin, pokud to nezměníš, nebo 6 hodin, dokud uzel ještě nemá cíl.
- **Kopie mimo lokalitu selhala**, například *BombVault: vps-helsinki: off-site copy failed*, když domovská instance nemohla zkopírovat zálohy uzlu do některého ze svých cílů. Epizodu ukončí další kopie, která projde.

Sledování přijímače na domovské instanci hlídá i každý repozitář uzlu, se spínačem mrtvého muže a denním `restic check` ve 04:00, viz [Přijímač a stahovač](offsite-recovery.md#receiver).

## Položky uzlu {#entries}

V **Zálohy** mají seznamy Kontejnery a Složky pod tvými vlastními položkami sekci pro každý uzel, počítač má sekci jen v seznamu Složky. Vlastní kontejner uzlu je vynechaný. **Zálohovat nyní** v nabídce položky spustí její zálohu na uzlu a **Otevřít** otevře její stránku.

V sekci uzlu v seznamu Složky přidá **Přidat sadu složek** sadu složek na uzlu a **Upravit** v nabídce sady ji změní. Obojí otevře stejné okno jako u tvých vlastních sad. Výběr složek v něm prochází složky uzlu, ale nové tam nevytváří.

![Sekce uzlu vps-falkenstein v seznamu Kontejnery: nextcloud, nextcloud-db, caddy a uptime-kuma.](assets/screenshots/nodes/backups-section-dark.png#only-dark)
![Sekce uzlu vps-falkenstein v seznamu Kontejnery: nextcloud, nextcloud-db, caddy a uptime-kuma.](assets/screenshots/nodes/backups-section-light.png#only-light)

Stránka položky uzlu říká **Na uzlu** a jméno uzlu a vypisuje její zálohy. **Obnovit** u jedné z nich obnoví položku na uzlu a nahradí to, co tam je teď. Kontejner se kvůli tomu zastaví, stejně jako na domovské instanci.

![Stránka nextcloud na vps-falkenstein s jeho zálohami a tlačítkem Obnovit u každé.](assets/screenshots/nodes/entry-dark.png#only-dark)
![Stránka nextcloud na vps-falkenstein s jeho zálohami a tlačítkem Obnovit u každé.](assets/screenshots/nodes/entry-light.png#only-light)

Přes domovskou instanci dosáhneš na pevný seznam vlastních cest uzlu: jeho kontejnery, sady složek, běhy a anomálie a jejich zálohování a obnovu. Nastavení, klíče a úložiště uzlu zůstávají mimo dosah a nic na tom seznamu nic nemaže. Viz [Uzly v API](api.md#nodes).

## Opětovné připojení a uvolnění {#replace-release}

**Znovu připojit** na kartě uzlu ukáže dvanáct slov znovu, po přihlášení heslem. Použij to, když byl uzel nainstalovaný nově, na stejném serveru nebo na jiném: nainstaluj tam BombVault, zadej slova v **Nastavení, Párování** a starý server vypni, pokud ještě běží. Uzel dostane svůj klíč zpět přes spojení skupiny a najde své zálohy. Domovská instance si u každého uzlu drží jeho sady složek, jeho kontejnery se vším, co je potřeba k jejich novému vytvoření, a jeho běhy, a před další zálohou mu to všechno vrátí, takže uzel dokáže obnovit i kontejner, který už neexistuje. Uzel, který si zálohy drží sám, začne na novém serveru s prázdnými repozitáři. Jeho dřívější zálohy zůstanou v kopiích, které si domovská instance stáhla.

BombVault, který běžel samostatně, než zaujal místo uzlu, pokračuje podle vlastního plánu a jeho karta ukazuje, že čeká na naplánování. Jakmile zapneš **Nechat plánovat tento server**, půjdou jeho zálohy tam, kam šly zálohy starého uzlu, a domovská instance mu vrátí, co si uschovala.

Uzel přidaný souborem compose se vrátí s tímtéž souborem: stejný `APP_KEY` a `NODE_HOME` z něj udělají zase tentýž uzel. Dva servery se stejným `APP_KEY` se počítají jako jeden uzel, takže nikdy neprovozuj oba.

**Uvolnit** uzel propustí. Přestane přijímat pokyny od domovské instance a už pro ni nic nezálohuje. Jeho zálohy zůstanou, kde jsou, stejně jako každá kopie, kterou domovská instance stáhla. Jeho přihlášení na přijímacím serveru zmizí a domovská instance přestane hlídat jeho repozitáře. Uzel, který je pryč, když ho uvolníš, si ponechá kartu jako **Uvolňuje se**, dokud se to nedozví. Pokud ho má domovská instance zase plánovat, přidej ho přes **Přidat** jako nový uzel.

## Zabezpečení {#security}

Pokud někdo převezme domovskou instanci, ovládá i její uzly, a serverový uzel drží Docker svého serveru, což je tam root. Chraň domovskou instanci heslem a drž ji mimo internet. Pokud někdo převezme uzel, nezíská žádný jiný uzel ani repozitář jiného uzlu a na přijímacím serveru nemůže smazat historii. Podrobnosti jsou v [Uzly v bezpečnostním modelu](configuration.md#nodes).

[Sada pro obnovu](offsite-recovery.md#recovery-kit) má kapitolu **Uzly** s klíčem každého uzlu, jeho heslem resticu a jeho repozitáři, takže uzel nebo jeho zálohy obnovíš i holým resticem.
