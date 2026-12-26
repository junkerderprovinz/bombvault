# Řešení problémů

Krátké FAQ. Kompletní tabulku řešení problémů na straně hostitele pro VM přes SSH (permission-denied, ověření hostitelského klíče, chybějící proměnné šablony a další) najdeš v [průvodci Záloha VM přes SSH](vm-backup-ssh-setup.md).

## Něco není správně zapojeno {#something-is-not-wired-up-correctly}

Přidej kartu **Integrace hostitele** do Přehledu pod **Přizpůsobit**. Kontrola integrace hostitele prozkoumá každé připojení a CLI (Docker socket, libvirt, restic, qemu-img, rclone) a nahlásí případné chybějící části a **Zkontrolovat nyní** ji spustí znovu. Začni zde, než budeš předpokládat chybu: chybějící připojení nebo nedosažitelný hostitel se objeví okamžitě.

## Nemohu se dostat k webovému rozhraní {#i-cannot-reach-the-web-ui}

BombVault obsluhuje HTTPS rovnou z krabice na portu `3443` (samopodepsaný certifikát), takže otevři `https://<your-unraid-ip>:3443`. Přijmi varování o samopodepsaném certifikátu, nebo umísti BombVault za reverzní proxy s vlastním certifikátem. Pokud běžíš s `HTTP_ONLY=true`, obsluhuje místo toho prosté HTTP na portu `3000` (určeno pro použití za proxy terminující TLS).

## Ztratil jsem svůj APP_KEY {#i-lost-my-app_key}

`APP_KEY` odvozuje heslo k restic repozitáři. Když je pryč, tvoje přihlašovací heslo pořád otevře zálohy v každém cíli, který pro něj má [klíč](configuration.md#password-opens-backups), a stejně tak sada pro obnovu a úschova klíče ve tvé skupině. Bez čehokoli z toho nelze šifrované zálohy obnovit. Proto Přehled ukazuje **Ulož si sadu pro obnovu**, dokud ji nestáhneš. Viz [Mimo lokalitu a obnova](offsite-recovery.md#recovery-kit). BombVault vytvoří klíč při prvním spuštění samo a uloží ho do `/config/app.key`. Stáhni si sadu pro obnovu a ulož ji mimo server, dříve než se budeš spoléhat na jakoukoli zálohu.

## Zapomněl jsem přihlašovací heslo {#i-forgot-the-login-password}

Zvol **Zapomenuté heslo?** na přihlašovací stránce. BombVault zapíše kód o 12 znacích do logu svého kontejneru (na Unraidu: záložka Docker, ikona BombVault, **Logy**). Zadej ho s novým heslem do 10 minut. Reset také vypne dvoufázové ověření, odstraní všechny passkeys, zruší všechny API tokeny, klíče MCP a přihlášení OAuth, ukončí všechny ostatní relace a odhlásí všechny telefony, které se pak samy přihlásí znovu. Passkeys přidej znovu v **Nastavení, Zabezpečení** a nové tokeny a klíče vytvoř tam, kde je ještě potřebuješ. Viz [Bezpečnostní model](configuration.md#login).

## BombVault chce heslo, než se spustí {#locked-after-a-move}

`/config` pochází z jiného stroje, nebo se vyměnila základní deska. Zadej přihlašovací heslo nebo jeden z pěti záchranných kódů. BombVault se pak spustí a od příštího spuštění se na tomto stroji otevře sám. Pokud nemáš ani jedno, stačí sada pro obnovu: nastav proměnnou `APP_KEY` na APP_KEY ze sady a spusť ho znovu. Po tomto spuštění můžeš proměnnou odstranit. Sada funguje i s prázdným `/config`, viz [Nouzový průvodce](offsite-recovery.md#emergency).

## BombVault se nespustí a hlásí, že chybí app.key {#app-key-missing}

Databáze v `/config` je zašifrovaná a soubor s jejím klíčem je pryč. BombVault nic nemění a nevytvoří nový klíč, protože nový by databázi neotevřel. Vrať `/config/app.key` z kopie, nebo nastav proměnnou `APP_KEY` na APP_KEY ze své sady pro obnovu a spusť ho znovu. BombVault pak soubor zapíše znovu a proměnnou můžeš odstranit. Potom se jednou přihlas heslem, aby byl soubor zase zašifrovaný.

## Zálohy se zastavily a hlásí, že klíč už nejde otevřít {#backups-stopped-and-say-the-key-can-no-longer-be-opened}

Tento server převzal v Nouzovém průvodci zálohovací klíč jiného serveru a `APP_KEY` se potom změnil. Převzatý klíč je zapečetěný starým APP_KEY, takže ho BombVault neotevře a raději nezálohuje nic, než aby zapisoval špatným klíčem. Pojmenuje ho **Vyžaduje pozornost** v Přehledu. Nastav APP_KEY zpět na původní hodnotu, nebo znovu nahraj sadu pro obnovu na stránce Obnova pod **Nouze**.

## Telefon skončí na přihlašovací stránce {#a-phone-lands-on-the-login-page}

Spárovaný telefon dostane relaci přes skupinu, dokud je jeho karta na stránce Instance na místě a zapnutá. Aplikace starší než server také nedostane relaci, dokud se neaktualizuje. Telefon odebraný ze stránky Instance se po dalším otevření aplikace vrátí vypnutý. Abys ho pustil dovnitř, zapni v jeho podrobnostech v části **Sledování** volbu **Dotázat se na tuto instanci**.

## Záloha VM se nepřipojí {#vm-backup-will-not-connect}

Záloha VM komunikuje s libvirt přes SSH, nikdy přes připojení.

- Potvrď, že SSH je povoleno na hostiteli a veřejný klíč BombVaultu je autorizovaný v `/root/.ssh/authorized_keys` (Nastavení, Integrace, SSH k hostiteli zobrazuje klíč a tlačítko **Otestovat připojení**).
- Na vlastní síti `br0.x` nastav `LIBVIRT_HOST` na svou LAN IP Unraidu (kontejner tam nemůže dosáhnout na hostitele přes `host.docker.internal`). Povol **Settings, Docker, Host access to custom networks**.
- Pokud jsi změnil SSH port Unraidu, nastav `LIBVIRT_SSH_PORT`, aby odpovídal.
- Na TrueNAS nastav `LIBVIRT_URI` s vlastním socketem libvirt z TrueNAS, dej aplikaci capability `SETPCAP` a přidej klíč uživateli root v **Credentials, Users** (viz [TrueNAS SCALE](getting-started.md#truenas)).
- Kompletní krok za krokem diagnóza (test dosažitelnosti, směrování VLAN, `Permission denied (publickey)`, `Host key verification failed`) je v [průvodci Záloha VM přes SSH](vm-backup-ssh-setup.md).

## Živý snímek VM neproběhl {#a-live-vm-snapshot-did-not-run}

Živé snímky potřebují disk na `/mnt/cache` (nebo `/mnt/diskX`), nikoli `/mnt/user`. S qemu guest agentem ve VM je snímek klidný a bez něj je crash-konzistentní. Na vypnuté VM se živý automaticky vrátí k šetrnému. Šetrná záloha VM vypne, zálohuje disky, poté ji znovu spustí, takže je vždy konzistentní. Čeká až deset minut, než se host vypne, a nikdy ho nevypíná násilím, takže host s Windows, který zrovna instaluje aktualizace, se nepřeruší v půlce. Host, který potom stále běží, zůstane nedotčen a tato záloha selže s uvedením důvodu.

## Záloha selhala s "repository is already locked" {#a-backup-failed-with-repository-is-already-locked}

Toto je obvykle osiřelý restic zámek zanechaný, když byl kontejner aktualizován nebo restartován uprostřed operace. BombVault detekuje prokazatelně osiřelý zámek, vyčistí jej a jednou zopakuje, automaticky. Po restartu čeká, dokud takový zámek nebude deset minut bez obnovení. Restic, který ještě běží, svůj zámek obnovuje každých pět minut, a BombVault nikdy neodstraní zámek, který se stále obnovuje, protože může patřit druhému BombVaultu, který zapisuje do stejného repozitáře. Zámek, který byl 30 minut bez obnovení, se odstraní bez ohledu na to, kdo ho vytvořil. Pokud chyba přetrvává, otevři kartu **Zkontrolovat zálohy** v **Nastavení, Ověření** a zvol **Odemknout** pod **Více** na řádku postižené sekce k ručnímu vyčištění zaseklého zámku. **Odemknout** také ponechá zámek, který se stále obnovuje, a řekne ti, kdy byl naposledy obnoven. Skutečný problém se stále objeví, místo aby byl skryt.

## Moje kopie mimo lokalitu neproběhla po záloze {#my-off-site-copy-did-not-happen-after-a-backup}

Replikace mimo lokalitu je na základě nejlepší snahy záměrně, takže zádrhel mimo lokalitu nikdy nezhatí místní zálohu. Zkontroluj, kdy cíl kopíruje: jeho karta **Kopírovat** říká **Po každé záloze** nebo uvádí vlastní plán a **Nastavení, Plán, Kopie mimo lokalitu podle sekcí** může dát sekci vlastní plán. Použij **Replikovat nyní** v řádku sekce na kartě **Kopie mimo lokalitu** v **Nastavení, Cíle** pro běh na vyžádání a sleduj hlavičku stavu v Přehledu, která za běhu říká **Probíhá kopie mimo lokalitu**. Neúspěšná kopie se ukáže pod **Vyžaduje pozornost**.

## Certifikátu rest-serveru se nedůvěřuje {#a-rest-servers-certificate-is-not-trusted}

restic odmítne certifikát, který nezná, a chybová zpráva řekne, kam ho dát. Zkopíruj samopodepsaný certifikát rest-serveru, nebo certifikát autority, která ho podepsala, jako soubor PEM do složky `certs` v datové složce BombVaultu (`/config/certs` v kontejneru, `appdata/bombvault/certs` na Unraidu) a otestuj znovu. Restart není potřeba.

## Záloha hlásí, že data mimo Host Data nebyla zálohována {#data-outside-host-data}

Kontejner má data ve složce, kterou BombVault přes Host Data nepřečte. Záloha uloží definici a každou složku, ke které se dostane, obarví svůj řádek v protokolu aktivit oranžově a vyjmenuje složky, které vynechala. Běžným případem je ixVolume na TrueNAS pod `/mnt/.ix-apps`. Karta **Zálohované složky** na záložce **Nastavení** kontejneru ukazuje každou takovou složku s její cestou uvnitř kontejneru a cestou na hostiteli, označenou červeně.

Pojmenovaný svazek Dockeru pod `/var/lib/docker/volumes`, třeba svazek s databází ze stacku compose, se zálohuje přes krátkodobý pomocný kontejner a karta ho ukáže s šedou poznámkou. Hlásí se jen tam, kde kontejneru BombVaultu chybí capability `SYS_CHROOT`, kterou pomocný kontejner potřebuje, například na TrueNAS, který ji svým aplikacím odebírá. Viz [Rozpoznávání zdrojů zálohy](configuration.md#backup-source-detection).

Anonymní svazek Dockeru se nehlásí. Docker ho sám vytvoří pro složku, kterou image deklaruje a nikdo ji nenamapoval, pojmenuje ho 64 šestnáctkovými číslicemi a uloží pod `/var/lib/docker/volumes`. Většinou v něm je mezipaměť, proto záloha zůstane zelená a karta ho jen uvede s poznámkou, že je anonymní.

- **Chceš ta data zálohovat.** Namapuj složku na cestu na hostiteli pod Host Data, třeba na složku ve sdílení appdata, a další záloha ji zahrne. U pojmenovaného svazku pomůže také vrátit kontejneru BombVaultu `SYS_CHROOT` (`cap_add` v souboru compose).
- **Nepotřebuješ je.** Přidej jednu z jejích dvou cest jako řádek do karty **Vzory vyloučení** na stejné záložce: cestu uvnitř kontejneru, třeba `/cache`, nebo cestu na hostiteli, kterou varování uvádí, třeba `/var/lib/docker/volumes/jellyfin_cache/_data`. Od další zálohy varování tuto složku vynechá a náhled pod polem řekne proč. Řádek pro nadřazenou složku funguje také, samotný název nebo `/` ne.

## Záloha hlásí Odloženo {#deferred-backups}

Aplikace kontejneru byla zaneprázdněná, takže jeho záloha čeká a sama se zkusí znovu. Řádek v protokolu aktivit říká proč a kdy přijde další pokus. Karta **Když je aplikace zaneprázdněná** na záložce **Nastavení** kontejneru říká totéž a navíc, kdy čekání skončí. Nemusíš nic dělat. Chceš-li zálohovat hned, použij **Zálohovat nyní**: záloha, kterou spustíš sám, nikdy nečeká, ani při návratovém kódu 75.

- **Vlastní kontrola.** Nech **Příkaz před zálohou** skončit s kódem 75, dokud je aplikace zaneprázdněná, například `[ "$(cat /tmp/players)" = 0 ] || exit 75`. Jakýkoli jiný kód než 0 nechá zálohu selhat jako dosud, takže rozbitý skript se dál ukáže v **Vyžaduje pozornost**.
- **Na Plex, Jellyfin ani Emby nikdy nepřijde dotaz.** BombVault se nejdřív zeptá serveru na vlastní adrese kontejneru, a když tam nic neodpoví, spustí curl nebo wget uvnitř kontejneru. Image bez obou se přes sebe samu zeptat nedá. Protokol to pak uvede. Se zapnutým **Zálohovat, když server neodpovídá** taková záloha stejně proběhne, s vypnutým čeká.
- **Jellyfin nebo Emby odmítá.** Zkontroluj **Klíč API**. Vytvoříš ho v dashboardu serveru v části API keys.
- **Plex odmítá.** BombVault čte token z `Preferences.xml` ve složce připojené na `/config`. Server, ke kterému se nikdo nikdy nepřihlásil, žádný token nemá a odpovídá jen tam, kde povoluje přístup bez tokenu.
- **Pozastavený film nechá zálohu čekat celou noc.** Nastav **Ignorovat pozastavené relace po**, třeba na 30 min.
- **Kontrola provozu zálohu nikdy nepustí.** Zvyš **Vytíženo od** nad to, co kontejner odesílá, když ho nikdo nepoužívá. Hned po startu BombVaultu kontrola čeká, dokud kontejner nesleduje **Klid po dobu** minut.
- **Záloha v noci nikdy neproběhne.** S nastaveným oknem přicházejí pokusy jen uvnitř něj. Čekání, které dosáhne svého termínu mimo okno, skončí v termínu i tak.

## Velká záloha byla ukončena kvůli nedostatku paměti {#a-large-backup-was-killed-for-running-out-of-memory}

Nastav **Limit paměti na jednu zálohu** v kartě **Výkon** v **Nastavení, Systém** výrazně pod to, co smí kontejner použít. Blízko limitu restic častěji uvolňuje paměť, což stojí trochu rychlosti, takže záloha zpomalí, místo aby byla ukončena.

## Obnova se přerušila dříve, než začala {#a-restore-aborted-before-it-started}

Než se cokoli zastaví nebo odebere, obnova spustí předletovou kontrolu konfliktů: ověří, že statická IP kontejneru a publikované hostitelské porty jsou volné. Pokud je jeden z nich již držen jiným kontejnerem, přeruší se s jasnou, akceschopnou zprávou místo toho, aby zanechala napůl dokončenou obnovu. Uvolni konfliktní port nebo IP, poté opakuj.

Pokud síť kontejneru neexistuje, síť typu bridge, kterou záloha zaznamenala, například síť projektu Compose nebo aplikace TrueNAS, se s obnovou vrátí tak, jak byla. U každé jiné chybějící sítě ji kontrola před obnovou uvede a obnova odmítne dřív, než cokoli změní. Síť macvlan nebo ipvlan znovu nastav v nastavení Dockeru na Unraidu nebo v nastavení sítě na TrueNAS a pak obnov. Záloha pořízená starším BombVaultem síť nezaznamenala: u smazané aplikace TrueNAS nainstaluj aplikaci v TrueNAS znovu pod stejným názvem, čímž se síť znovu vytvoří, a pak obnov její data.

## Prostý export selhal místo zapsání souboru {#a-plain-export-failed-instead-of-writing-a-file}

Stává se to, když se tvoje exporty ještě pečetí pro tvoje vlastní klíče age a žádný z nich není platný. Odeber je v **Nastavení, Systém**. Přihlašovací heslo zamyká exporty bez jakýchkoli klíčů. Viz [Prosté exporty](backups.md#exports).

## Výpis databáze selhal {#a-database-dump-failed}

Neúspěšný výpis nikdy nepoloží zálohu kolem sebe. Zapíše se jako vlastní neúspěšný běh a důvod říká, co spravit.

- **Odmítnuté přihlášení.** Výpis se přihlašuje proměnnými s heslem samotného kontejneru (`POSTGRES_PASSWORD`, `MARIADB_ROOT_PASSWORD`, `MYSQL_ROOT_PASSWORD` nebo jejich verzemi `_FILE`). Zkontroluj je na kontejneru s databází. Proměnná `_FILE` ukazující na tajemství, které uživatel kontejneru nesmí číst, dopadne stejně.
- **Chybějící oprávnění.** S náhodným heslem roota se výpis přihlásí jen jako uživatel aplikace, obsáhne tedy jen tu jednu databázi, a MySQL 8.4 a novější ho může odmítnout úplně. Dej kontejneru skutečné heslo roota, nebo mu výpis vypni.
- **Systémové tabulky potřebují povýšit.** MariaDB odmítá výpis, když její systémové tabulky pocházejí ze starší verze (chyba 1558). Přidej proměnnou `MARIADB_AUTO_UPGRADE=1` a restartuj kontejner, nebo v něm jednou spusť `mariadb-upgrade`.
- **Žádný nástroj pro výpis.** Odlehčený nebo vlastnoručně sestavený image bez `pg_dump`, `mysqldump` či `mariadb-dump` vypsat nejde. Vezmi oficiální image, nebo výpis vypni.
- **Časový limit.** Výpis dostane `DB_DUMP_MAX_HOURS` (výchozí 6), záloha kolem něj `BACKUP_MAX_HOURS`, a výpis, který přestane postupovat, se utne po `BACKUP_STALL_HOURS`. Za posledním případem bývá zámek držený aplikací. Zvedni limit, který zabral, nebo vypisuj, když je aplikace v klidu.
- **Kontejner je pozastavený nebo se restartuje.** Výpis mluví s běžícím serverem. Pokud se kontejner restartuje pořád dokola, jeho vlastní log řekne proč.
- **Poškozený výpis se nepodařilo odstranit.** Výpis, který BombVault nedokázal dokončit, se zase smaže. Když se to smazání nepovede, výpis zůstane v seznamu označený jako poškozený a můžeš ho tam smazat.

## Import selhal {#an-import-failed}

Import zastaví kontejner, odsune jeho datovou složku stranou a nechá image vytvořit na jejím místě prázdnou. Selže-li krok před samotným importem, stará složka se vrátí sama. Selže-li import, kontejner si nechá čerstvou složku a stará zůstane vedle jako `<datová složka>.bombvault-before-import-<časová značka>`. Chybová hláška běhu uvádí přesnou cestu.

Datovou složku, která je samostatnou datovou sadou, jako na TrueNAS, nejde přejmenovat. Import pak složku nechá na místě a její obsah přesune do zachované složky vedle ní, takže nadřazená datová sada pro něj potřebuje místo. Import to ověří dřív, než kontejner zastaví.

Ruční návrat: zastav kontejner, přejmenuj současnou datovou složku stranou, přejmenuj zachovanou složku zpět na původní název a kontejner spusť. U datové sady místo přejmenování složek přesuň obsah. Na Unraidu to zvládne správce souborů na záložce Shares.

## Záloha datové sady ZFS selhala nebo nějakou sadu přeskočila {#zfs-datasets}

Každý problém nese kód důvodu v hranatých závorkách a stránka [Datové sady ZFS](zfs-datasets.md#reason-codes) je uvádí všechny i s nápravou. Tři nejčastější:

- **`snapshot-loop`**: snímek se k BombVaultu nedostal, protože Host Data nepředává nová připojení. Uprav kontejner, nastav Access Mode u Host Data na Read/Write - Slave a restartuj BombVault.
- **`key-not-loaded`**: šifrovaná datová sada bez načteného klíče se přeskočí. Načti klíč pomocí `zfs load-key` a připoj sadu. Příští záloha ji zahrne.
- **`ssh-auth`**: server odmítl klíč BombVaultu. **Připojení ZFS k tomuto serveru**, které otevře **Zobrazit připojení** na stránce Zálohy, ukazuje příkaz, který ho povolí. Spusť ho jednou na serveru.

## Položka zůstává na "Učí se N/10" {#an-entry-stays-at-learning-n10}

Většina kontrol anomálií začíná po 10 úspěšných zálohách položky a počítání začne znovu po **Označit jako očekávané** a po změně výběru položky. Položka bez plánu se neučí a kontejner bez appdata se nemá z čeho učit, což říká i jeho odznak. **Průběh učení** na stránce Anomálie ukazuje u každé položky kruh o deseti dílech.

## Uchovávání přestalo mazat staré zálohy jedné položky {#retention-stopped-deleting-old-backups-of-one-entry}

Drží je otevřená kritická anomálie: zdroj položky je téměř prázdný, výrazně se zmenšil, nebo záloha znovu uložila většinu dat. Otevři anomálii z odznaku u položky. Pokud data chybí nebo byla zašifrována, obnov nejprve z odkazované poslední dobré zálohy. Pak anomálii potvrď, nebo ji označ jako očekávanou, pokud změna pochází od tebe, a další běh uklidí jako obvykle. Náhled uchovávání takovou položku označí jako ponechanou. U položky ZFS si staré zálohy ponechá jen datová sada, kterou anomálie jmenuje, a ostatní datové sady stromu se pročistí jako obvykle.

## Ruční čištění hlásí, že některé položky byly ponechány {#manual-prune-says-some-entries-were-kept}

Stejná příčina: čištění nechá staré zálohy položky s takovou anomálií na pokoji a uvede ji ve své zprávě. Všechno ostatní se vyčistí jako obvykle.

## Záloha selže s "on no mounted pool or share" {#no-mounted-pool}

Na Unraidu žije `/mnt` v paměti, takže složka tam, na které není připojený žádný pool, při dalším restartu zmizí, a jakmile je pool zpět, zakryje ji. BombVault do ní odmítne zapsat zálohu nebo ZIP flashky, i když v té složce už leží repozitář z dřívějšího zápisu. Připoj pool a spusť zálohu znovu.

## Import historie hlásí, že repozitář nešlo přečíst {#history-import-says-a-repository-could-not-be-read}

Po aktualizaci BombVault jednou načte velikosti dřívějších záloh z každého repozitáře. Repozitář, který v tu chvíli nebyl dostupný, například nefunkční cíl mimo lokalitu nebo nepřipojená sdílená složka, je započítán na kartě **Anomálie** v **Nastavení, Ověření** a zkouší se znovu jednou denně. Jeho položky se mezitím učí z nových záloh.

## Varování o místě na disku nesouhlasí s přehledem Unraidu {#the-disk-space-warning-does-not-match-the-unraid-dashboard}

Na uživatelské sdílené složce Unraidu (`/mnt/user`) je volné místo celého pole, ne jednoho disku. Vzdálené cíle, ke kterým se BombVault dostává přes rclone, například SFTP, Hetzner Storage Box, SMB, WebDAV nebo cloudový disk, se měří, když druhá strana hlásí své volné místo, a stejně tak adresa `sftp:` zadaná ručně. Repozitáře S3, B2 a REST žádný údaj nemají: jejich cíl říká **Velikost neznámá** a karta **Anomálie** je uvádí jako neměřené.

## Asistent s umělou inteligencí se nepřipojí {#an-ai-assistant-cannot-connect}

Stránka [Server MCP](mcp.md#troubleshooting) uvádí, co znamená každý stavový kód a každé odmítnutí koncového bodu MCP a co s tím dělat.

## Kontejner se stále restartuje nebo vypadá unhealthy {#the-container-keeps-restarting-or-looks-unhealthy}

BombVault hlásí healthy/unhealthy ze svého vlastního `/api/health`. Nástroj pro automatické hojení (například Autoheal) jej může restartovat automaticky, pokud se engine kdy zasekne. Zkontroluj log kontejneru a kartu **Integrace hostitele** pro základní příčinu.

## Cíl se odmítá uložit {#location-refused}

BombVault cíl před uložením zkontroluje a odmítnutí řekne důvod jednou větou. Obvyklé případy:

- **„Toto místo leží uvnitř jiného repozitáře nebo cíle, nebo ho obsahuje.“** Repozitář uvnitř repozitáře by pokazil oba. Zpráva jmenuje to druhé místo. Vyber jinou složku, nebo to druhé místo nejdřív odeber.
- **Je to repozitář, který jsi založil.** Cíl je jeden z řádků pod **Repozitáře**, nebo leží uvnitř jednoho z nich či kolem něj. Zvol jiné místo, nebo ten repozitář nejdřív odeber.
- **Stejné místo jako vlastní složka sekce.** Kopie na vlastní složku sekce by při každém běhu kopírovala její zálohy samy na sebe, proto se odmítá. Vyber jiné místo, nebo viz [Vlastní složka sekce](offsite-recovery.md#own-folder).
- **„To není cíl mimo lokalitu této sekce“** pocházelo z odkazu na cíl, který byl odebrán. Aktuální verze takové odkazy při startu a při importu vyčistí. Pokud to přesto vidíš, aktualizuj BombVault.
- **Úplná cesta na hostiteli**, například `/mnt/user/backups`. BombVault běží v kontejneru, takže chce cestu pod Host Data, `user/backups`, a zpráva jmenuje tu, kterou zadat.

## Vzdálený cíl hlásí, že jeho repozitář je pryč {#repository-gone}

Cíl, který držel zálohy a najednou už žádný repozitář nedrží, nedostane sám nový, prázdný, protože ten by zakryl skutečný, jakmile se disk vrátí. Obvyklou příčinou je rest-server, jehož disk se nepřipojil, takže disk připoj znovu a spusť zálohu nebo kopii ještě jednou. Jen když jsi starý repozitář vyprázdnil nebo smazal schválně, stiskni na stránce cíle **Založit tu nový repozitář**. Začne od začátku pro všechny sekce toho cíle najednou.

## Přihlášení do cloudu vypršelo {#cloud-sign-in-expired}

Test nebo příští kopie pak řekne, že přihlášení vypršelo. **Změnit připojení** na stránce cíle se přihlásí znovu.

- **Box, Jottacloud a další s jednorázovými obnovovacími tokeny:** BombVault drží token, který rclone obnovil, i přes restarty a v sadě pro obnovu. Po obnově ze starší zálohy nastavení může být token v ní už prošlý, takže se přihlas ještě jednou. Repozitář zůstává, jak je.
- **iCloud Drive:** Apple ukončí přihlášení po 30 dnech. Potřebuje nový token důvěry a cookies z `rclone config`.
- **OneDrive:** přihlášení s více disky se zeptá, který použít, takže cíl bez výběru zůstane nepoužitelný, dokud nevybereš. K OneDrive Business a Google Drive viz poznámku o odstraněných datech v [Cílech](offsite-recovery.md#destinations).

## „Kopie poslední zálohy mimo lokalitu stále běží“ {#copy-still-running}

Záloha před ní skončila a její kopie je stále na cestě, což blokuje novou zálohu té sekce. Počkej, až hlavička stavu přestane říkat **Probíhá kopie mimo lokalitu**. Tlačítka, která spouštějí zálohu, říkají totéž, dokud čekají. První kopie do nového cíle může trvat hodiny, viz [příklad se S3](offsite-recovery.md#example-s3).

## Replika ZFS se zastaví, protože cíl drží novější snímky {#replica-target-newer}

Cíl drží snímky novější, než je ten nejnovější, který sdílí s tímto serverem, například protože datová sada tady byla vrácena zpět nebo se kopie na cíli změnila. Karta Replika a historie běhů jmenují snímek pod **Vrátit cíl zpět na**. Spusť na cíli `zfs rollback -r` na ten snímek, pro každou datovou sadu, kterou běh jmenuje, a stiskni **Replikovat nyní**. Viz [Jak dlouho snímky zůstávají](zfs-datasets.md#replica-retention).

## VM se snapshoty Unraidu selže a jmenuje soubor {#vm-chain}

BombVault sleduje řetěz podkladových souborů každého disku a zálohuje každý soubor v něm. Řetěz, který nejde sledovat až do konce, zálohu raději shodí, než aby vynechal část disku, a zpráva jmenuje soubor. Zkontroluj, že soubor existuje pod `/mnt` a že snapshot je pořád vypsán ve VM Manageru. Soubor mimo Host Data nejde přečíst vůbec. Viz [VM se snapshoty Unraidu](vm-backup-ssh-setup.md#unraid-snapshots).

## Kopie mimo lokalitu po opětovném sestavení čekají na tvé rozhodnutí {#copies-paused}

Po **Objevit zálohy** nebo po Nouzovém průvodci bez obnovených nastavení, nebo když sekce najde vlastní zálohy z doby před touto databází, čekají kopie mimo lokalitu této sekce, protože BombVault už neví, které položky jsi vynechal. **Vyžaduje pozornost** a stránka cíle se na to ptají. Stiskni **Převzít pro tento server**, aby kopie pokračovaly, nebo **Nejdřív zkontrolovat pravidla**, abys předtím prohlédl pravidla sekce. Import souboru s nastavením za tebe nerozhodne. Viz [Po opětovném sestavení](offsite-recovery.md#after-a-rebuild).

## Oznámení nedorazí {#notifications-do-not-arrive}

Začni s **Odeslat test** u kanálu v **Nastavení, Oznámení**. Řádek pod kanálem říká, co se stalo.

- **Neodchází vůbec nic.** Zkontroluj, že je kanál zapnutý, a podívej se na jeho **Oznámit**. S **Nikdy** nepošle nic a s **Pouze při selhání** zůstává dobrý běh potichu. Se zapnutým **Shrnout naplánované běhy** pošle naplánovaný běh na svém konci jeden souhrn.
- **Nová adresa.** Když změníš, kam kanál posílá, třeba server u Matrixu, Gotify či ntfy nebo hostitele e-mailového kanálu, pole se znovu zeptá na token nebo heslo a nová adresa se uloží, až ho napíšeš. BombVault staré tajemství na nové místo neposílá.
- **Gotify** říká, že server odmítl token aplikace: zkopíruj ho znovu z aplikace v Gotify. **URL serveru** je základní adresa, bez `/message`.
- **Discord, Slack a ntfy** jsou samostatné kanály. Adresa Discordu v kanálu **Webhook** dostane JSON, kterému Discord nerozumí, takže pro ni přidej kanál **Discord**.
- **Webhook:** zástupný symbol, který BombVault nezná, zůstane tak, jak je napsaný, takže zkontroluj pravopis, třeba `%%title%%`. U těla v JSON nech hlavičku `Content-Type` na `application/json`, aby se hodnoty escapovaly jako JSON.
- **Oznámení Unraid** běží přes spojení SSH k hostiteli, proto ho nejdřív otestuj v **Nastavení, Integrace**. Na jiné platformě zůstávají vypnutá a kanál to říká.
- **E-mail s oznámením nikdy nepřijde.** Zkontroluj **Šifrování** proti portu, obvykle **STARTTLS** na 587 nebo **TLS (implicit)** na 465.

Pingy Healthchecks nezávisejí na **Oznámit**, viz [Healthchecks](notifications.md#healthchecks).

## Aplikace pro Android neotevře server {#android-cannot-open}

Aplikace ti řekne proč, na kartě **Server** nebo když otevřeš celé rozhraní:

- **Nedostupný:** neodpovídá ani adresa serveru, ani relay.
- **Certifikát se změnil:** server ukazuje jiný certifikát než ten, kterému jsi důvěřoval. Aplikace ho otevře, až když novému důvěřuješ, takže se ujisti, že ta změna je tvoje.
- **Klíč serveru se změnil:** server odpověděl přes relay jiným klíčem, než jaký aplikace zná. Ukáže ti otisk nového klíče a stránku otevře, až mu důvěřuješ. Viz [Mimo domov](android.md#away).

Viz také [Telefon skončí na přihlašovací stránce](#a-phone-lands-on-the-login-page).

## Uzel zůstává na "Čeká se na uzel" {#node-waiting}

Uzel domovské instanci ještě neodpověděl. Uzel připojený frází dosahuje na domovskou instanci přes skupinu: zkontroluj, že běží, že je stále vidět na stránce **Instance** domovské instance a že dosáhne na přeposílač. Spojení jde ven z uzlu, takže nepotřebuje otevřený port.

U uzlu přidaného souborem compose otevři log jeho kontejneru na serveru uzlu (`docker logs bombvault-node`):

- **`node mode, waiting for home`** a za tím id domovské instance: uzel běží a čeká na přeposílači. Zkontroluj, že server dosáhne na adresu přeposílače.
- **`NODE_HOME is not set`**: soubor compose přišel o své hodnoty. Vrať do něj `APP_KEY` a `NODE_HOME`, se kterými běžel. `POST /api/nodes/{id}/compose` na domovské instanci je vrátí znovu, viz [Uzly v API](api.md#nodes). Nebo nainstaluj BombVault znovu a nech ho připojit přes **Znovu připojit** na kartě uzlu.
- **`NODE_HOME does not belong to this APP_KEY`**: obě hodnoty pocházejí z různých uzlů. Vezmi obě ze stejného uzlu.
- **`this node belongs to the home ... and NODE_HOME names ...`**: uzel si převzala jiná domovská instance. Nejdřív ho tam uvolni, nebo server spusť znovu s prázdnou složkou `config` a přidej ho sem frází.
- **`MODE=... is neither full nor node`**: nastav `MODE: node`. Instance, která se připojuje frází, `MODE` nepotřebuje.

## Uzel nedosáhne na své repozitáře {#node-reach}

Po umístění domovská instance pro každou sekci řekne, zda uzel otevřel svůj repozitář, například **Uzel se nedostane k repozitáři pro Kontejnery** s důvodem od resticu. Ze serveru uzlu ověř, že adresa odpovídá. Na přijímacím serveru je to **Adresa pro uzly**: reverzní proxy ji musí předávat na rest-server a server s vlastním certifikátem potřebuje ten certifikát v **Certifikát**. U cíle zkontroluj přihlašovací údaje vytvořené pro uzel. Pak zvol **Změnit cíl** a znovu **Uložit**. Viz [Kam jdou zálohy](nodes.md#placement).

U uzlu, který si zálohy drží sám, se port, který na uzlu drží jiný kontejner, odmítne i se jménem toho kontejneru, takže vyber jiný. Když domovská instance nemůže stahovat, povol port ve firewallu uzlu.

## Uvolněný uzel se nevrací {#node-released}

Uzel připojený frází po uvolnění zůstává ve skupině. Pokud ho má domovská instance zase plánovat, přidej ho přes **Přidat** jako nový uzel, viz [Přidání uzlu](nodes.md#add). Uzel přidaný souborem compose se svým starým `APP_KEY` žádnou domovskou instanci nepřijme a jeho složka `config` si uvolnění pamatuje. Spusť ho jako obyčejný BombVault s prázdnou složkou `config`, bez `MODE` a `NODE_HOME`, a přidej ho frází. Jeho staré zálohy zůstanou, kde byly, stejně jako každá kopie, kterou domovská instance stáhla.

## Jiný uživatel nemůže číst místní repozitář {#repository-permissions}

Místní repozitář zůstává čitelný pro ostatní uživatele, například pro uživatele synchronizace přes SMB. Před 10.4.1 mohly soubory, které zapsalo čištění, štítkování, stahování, přesun sekce, smazání nebo záloha stacku, zůstat do příští noci nečitelné. Aktualizuj BombVault a budou čitelné hned. Repozitář autozálohy zůstává čitelný jen pro roota, schválně, protože drží nastavení BombVaultu.

## Pořád to nejde? {#still-stuck}

- Přečti si kompletní stránky [Konfigurace](configuration.md) a [Mimo lokalitu a obnova](offsite-recovery.md).
- **Hlášení chyby** v kartě **Nápověda** v **Nastavení, Info** stáhne ZIP pro issue na GitHubu: kontrolu hostitele, tvou konfiguraci s odstraněnými tajemstvími, nedávné běhy, co je naplánováno dál a nedávný log od posledního startu kontejneru. Obsahuje také poslední výpis každé databáze, položky ZFS s jejich připojeními, otevřené anomálie a kolik existuje klíčů MCP. Hesla, tokeny a konfigurace rclone jsou odstraněny a balíček to říká ve svém vlastním manifestu. Kromě toho obsahuje systém s limity kontejneru, pětisekundový profil CPU, gorutiny a paměť, verze restic, rclone a Dockeru, stav párování a mDNS a to, zda odpovídá každé umístění záloh. ZIP začíná souborem `summary.md`, krátkým textem k vložení do issue, a **Souhrn** vedle tlačítka zkopíruje stejný text. Vyžaduje přihlašovací heslo. U pádu, který kontejner restartoval, se podívej do `docker logs`.
- Zeptej se ve [vlákně podpory Unraid](https://forums.unraid.net/topic/199509-support-junkerderprovinz-bombvault/).
- Otevři [GitHub issue](https://github.com/junkerderprovinz/bombvault/issues).
