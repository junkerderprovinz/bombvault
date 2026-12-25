# Začínáme

Tato stránka tě provede od čerstvého stroje s Unraidem až k tvé první záloze.

## Požadavky {#requirements}

| Požadavek | Poznámky |
|---|---|
| **Unraid 6.12+** | Starší verze nejsou testovány. Unraid je hlavní platforma, ale BombVault běží i na obyčejném hostiteli Dockeru a na TrueNAS Scale (viz [Obecný hostitel Dockeru](#generic-docker-host) a [TrueNAS SCALE](#truenas)). |
| **Umístění restic repozitáře** | Místní cesta (doporučeno: tvoje pole nebo cache), SMB, NFS nebo libovolný rclone backend. |
| **Docker socket** | Připojen šablonou automaticky (`/var/run/docker.sock`). |
| **Unraid flash** (`/boot`) | Připojen celý šablonou automaticky (`/boot` na `/host/boot`). Pohání zálohu flashe a umožňuje obnovenému kontejneru znovu se objevit jako běžná, editovatelná aplikace Unraidu. |
| **KVM VM** (volitelné) | Záloha VM komunikuje s libvirt přes SSH, bez připojení libvirt. Nastav ji v **Nastavení, Integrace, SSH k hostiteli** (viz [Konfigurace](configuration.md)). |
| **Datové sady ZFS** (volitelné) | Stejné spojení SSH jako u záloh VM, `zfs` na hostiteli a Host Data připojené jako `/mnt` s režimem přístupu Read/Write - Slave, což je výchozí nastavení šablony. Viz [Datové sady ZFS](zfs-datasets.md). |
| **Aplikace pro Android** (nepovinné) | Android 10 nebo novější. K zálohování telefonu je potřeba 64bitový procesor ARM, ke spárování servery ve verzi 9.7.0 nebo novější. Viz [Aplikace pro Android](android.md). |

## Instalace na Unraid {#install-on-unraid}

Nejsnazší cestou je **Community Applications**.

1. Otevři záložku **Apps** v Unraidu.
2. Vyhledej **BombVault**.
3. Klikni na **Install**, nastav požadované proměnné (níže) a aplikuj.

!!! tip "Ruční instalace šablony"
    Pokud dáváš přednost ručnímu přidání šablony:

    1. Přejdi na **Docker, Add Container, Template repositories** a přidej:
       ```
       https://github.com/junkerderprovinz/unraid-apps
       ```
    2. Vyhledej **BombVault** v Templates.
    3. Nastav požadované proměnné a klikni na **Apply**.

## Obecný hostitel Dockeru {#generic-docker-host}

Nemáš Unraid? BombVault běží i jako prostý kontejner na libovolném hostiteli Dockeru. TrueNAS SCALE má vlastní kroky v [TrueNAS SCALE](#truenas).

1. Stáhni si z repozitáře soubor [`deploy/docker-compose.generic.yml`](https://github.com/junkerderprovinz/bombvault/blob/main/deploy/docker-compose.generic.yml), připravený k úpravám.
2. Nasměruj svazek Host Data na svůj skutečný kořen dat. Komentáře v souboru tě tím provedou.
3. `docker compose up -d`, poté otevři `https://<ip-hostitele>:3443/`.

V čem se to liší od Unraidu:

- **Žádná sekce Flash.** Není tu žádný zaváděcí USB disk, který by se dal zachytit nebo obnovit, sekce Flash tedy nemá co dělat. Místo toho, když Host Data sahá do `/etc` hostitele, nabízí **Přidat** na stránce Zálohy jako návrh složky **Konfigurace systému**: výchozí sadu složek `/etc`, kterou si před uložením projdeš a upravíš.
- **Žádná nativní oznámení Unraidu.** Vlastní oznamovací kanály BombVaultu (webhook, upozornění na selhání mimo lokalitu a podobně) fungují normálně. Vynechává se jen odeslání do oznamovacího systému Unraidu, protože takový systém tu není.
- **Záloha virtuálních strojů je volitelná a potřebuje samostatného hostitele libvirtd dostupného přes SSH.** Viz zakomentovaný blok v souboru compose. Obecný hostitel Dockeru sám o sobě žádného správce virtuálních strojů nemá.
- **Žádná dlaždice na dashboardu.** TollRoll je plugin pro Unraid, takže i tento krok odpadá.
- **Jak se najdou data kontejneru.** Bez konvence `appdata` z Unraidu se datová složka kontejneru najde podle segmentů v `DATA_ROOT_SEGMENTS`, pojmenovaných svazků Dockeru, pracovního adresáře projektu Compose a štítku `bombvault.data` (viz [Rozpoznávání zdrojů zálohy](configuration.md#backup-source-detection)). Pojmenovaný svazek mimo připojení Host Data se čte přes krátkodobý pomocný kontejner. Přednastavení `/etc` dosáhne jen na cesty uvnitř připojení, takže potřebuje Host Data, které pokrývá `/etc`.
- **`PLATFORM`.** Nastav ji na `generic` nebo `truenas`. Když ji nenastavíš, BombVault rozpozná Unraid podle jeho vlastní značky na připojení flash a cokoli jiného bere jako obecného hostitele, a kroky jen pro Unraid se přeskočí, místo aby se zkoušely a selhávaly.

### TrueNAS SCALE {#truenas}

BombVault je v katalogu aplikací TrueNAS: otevři **Apps, Discover Apps**, vyhledej BombVault a nainstaluj ho. Aplikace z katalogu nemá zálohy datových sad ZFS, protože katalog nepovoluje u Host Data propagaci `rslave`, kterou tyto zálohy potřebují. Pokud je chceš, nainstaluj BombVault místo toho jako vlastní aplikaci: **Apps, Discover Apps** a pak **Install via YAML** v nabídce vedle **Custom App**. YAML níže vychází z položky katalogu ve složce `truenas-apps` v repozitáři a navíc nastavuje `rslave`. Nahraď `tank` svým poolem.

```yaml
services:
  bombvault:
    image: junkerderprovinz/bombvault:latest
    hostname: bombvault
    restart: unless-stopped
    cap_drop: [ALL]
    cap_add: [CHOWN, DAC_OVERRIDE, FOWNER, SETGID, SETPCAP, SETUID, SYS_CHROOT]
    environment:
      PLATFORM: truenas
      HOST_SOURCE_ROOT: /mnt/tank
      HOST_MOUNT_ROOT: /mnt/tank
      # Pro zálohy VM:
      # LIBVIRT_URI: qemu+ssh://root@<truenas-ip>/system?socket=/run/truenas_libvirt/libvirt-sock
    volumes:
      - /mnt/tank/apps/bombvault:/config
      - /var/run/docker.sock:/var/run/docker.sock
      - type: bind
        source: /mnt/tank
        target: /mnt/tank
        bind:
          propagation: rslave
    ports:
      - "30624:3443"
```

Pak otevři `https://<truenas-ip>:30624/`. Co je uvedeno v [V čem se to liší od Unraidu](#generic-docker-host), platí i tady, a na TrueNAS navíc:

- **Capabilities.** BombVault potřebuje sedm výše uvedených. Bez `SETPCAP` zálohy VM selžou a bez `SYS_CHROOT` se každý kontejner zastaví na celou zálohu, místo aby se četl ze snímku.
- **Host Data** je cesta hostitele na datové sadě, zde `/mnt/tank`, připojená pod stejnou cestou uvnitř aplikace. Proto ji uvádějí `HOST_SOURCE_ROOT` i `HOST_MOUNT_ROOT`. `rslave` předává připojení, která hostitel vytvoří později, a ta potřebují zálohy datových sad ZFS.
- **Data v ixVolume se nezálohují.** Aplikace, jejímž úložištěm je ixVolume, drží data pod `/mnt/.ix-apps`, mimo Host Data. BombVault uloží jen definici aplikace a běh uvede složky, které vynechal. Pro každou aplikaci, jejíž data chceš zálohovat, zvol úložiště **Host Path** na datové sadě pod Host Data.
- **Zálohy VM a datových sad ZFS** se k TrueNAS připojují přes SSH jako root. Zapni službu SSH v **System, Services** a přidej veřejný klíč z **Nastavení, Integrace, SSH k hostiteli** uživateli root v **Credentials, Users**. Zálohy VM navíc potřebují `LIBVIRT_URI` jako výše, protože libvirtd na TrueNAS naslouchá na vlastním socketu. Když není nastavena `LIBVIRT_URI` ani `LIBVIRT_HOST`, BombVault použije jako hostitele výchozí bránu aplikace, protože `host.docker.internal` se v aplikaci TrueNAS nepřeloží. Podrobnosti, včetně VM na zvolech, popisuje [průvodce zálohou VM](vm-backup-ssh-setup.md#truenas-scale).
- **Replika ZFS používá jiný klíč.** Replika na druhém serveru ZFS se přihlašuje klíčem, který ukazuje dialog repliky, ne klíčem SSH k hostiteli. Ten přidej na přijímajícím serveru.
- **Smazaná aplikace se vrací ve dvou krocích.** Nejdřív ji v TrueNAS znovu nainstaluj pod stejným názvem, čímž se znovu vytvoří její síť, a pak obnov její data v BombVaultu. Do té doby kontrola před obnovou hlásí chybějící síť a obnova odmítne dřív, než cokoli změní.
- **Vedle originálu** vytvoří prostý kontejner Dockeru. Běží, ale obrazovka Apps v TrueNAS ho neukazuje.
- **Dumpy databází** fungují na připojeních datových sad. Import do datové složky, která je samostatnou datovou sadou, přesune starý obsah do složky vedle ní, takže nadřazená datová sada pro něj potřebuje místo.

### ZimaOS, CasaOS a další hostitelé {#other-hosts}

- **ZimaOS a CasaOS:** přidej [komunitní obchod](https://github.com/junkerderprovinz/zimaos-apps#install) a nainstaluj z něj BombVault. Běží tam jako `PLATFORM=generic` s Host Data na `/DATA`. ZimaOS drží data aplikací v `/DATA/AppData/<app>`, což BombVault najde sám, protože `DATA_ROOT_SEGMENTS` odpovídá `appdata` v jakékoli velikosti písmen.
- **MOS:** nainstaluj BombVault z [MOS Hub](https://mos-official.net/apps.html?search=BombVault). Běží tam jako `PLATFORM=generic` s Host Data na `/mnt/cache`.
- **Synology:** v Container Manageru vytvoř projekt z compose souboru (DSM 7.2 nebo novější).
- **Proxmox:** spusť ho ve VM nebo kontejneru LXC, který má Docker.

Bez komentářů je obecný compose soubor krátký. Nahraď `./data` složkou hostitele, která drží data tvých kontejnerů a nastav `HOST_SOURCE_ROOT` na stejnou cestu:

```yaml
services:
  bombvault:
    image: junkerderprovinz/bombvault:latest
    restart: unless-stopped
    hostname: bombvault
    container_name: bombvault
    volumes:
      - ./config:/config
      - /var/run/docker.sock:/var/run/docker.sock
      - ./data:/host/user
    environment:
      PLATFORM: generic
      HOST_SOURCE_ROOT: /host/user
    ports:
      - "3443:3443"
```

Pojmenované svazky Dockeru mimo toto připojení se zálohují přes krátkodobý pomocný kontejner, takže tady nic nepotřebují. Pomocný kontejner potřebuje capability `SYS_CHROOT`, kterou Docker přiděluje, pokud ji hostitel neodebere. Na takovém hostiteli připoj složku, která drží jak tvá data, tak datový kořen Dockeru (`docker info -f '{{.DockerRootDir}}'`, obvykle `/var/lib/docker`), a nastav na ni `HOST_SOURCE_ROOT`. Na většině hostitelů je touto složkou `/`.

## Aktualizace {#update}

Kontejner se sám nenahradí, takže BombVault aktualizuješ tam, kde jsi ho nainstaloval. **Nastavení, Info** ukáže, když vyjde novější vydání, a **Novinky** ukážou jeho poznámky. Tvoje nastavení v `/config` a tvoje zálohy zůstanou, jak jsou. Aktualizuj, když neběží žádná záloha ani obnova.

- **Unraid:** na kartě **Docker** zvol **Check for Updates** a pak **apply update** u BombVaultu.
- **Docker Compose:** ve složce se svým souborem compose spusť `docker compose pull` a pak `docker compose up -d`.
- **TrueNAS SCALE, ZimaOS, CasaOS a MOS:** aktualizuj aplikaci na stránce aplikací hostitele, ta stáhne novější image.

## Klíč {#the-one-required-setting}

BombVault nepotřebuje žádné nastavení, aby se rozběhl. Při prvním spuštění vytvoří 32bajtové tajemství, `APP_KEY`, a uloží ho do `/config/app.key`, takže svazek `/config` musí zůstat. Z něj se odvozuje heslo k restic repozitáři. `APP_KEY`, který nastavíš sám, dál funguje: BombVault ho při prvním spuštění převezme do `/config/app.key` a proměnnou pak můžeš odstranit. Jakmile nastavíš přihlašovací heslo, soubor se otevře jen na tomto serveru, viz [Jedno heslo na všechno](configuration.md#one-password). Pokud proměnná a soubor obsahují různé klíče, BombVault odmítne nastartovat a vypíše oba, takže se nic nepřepíše.

!!! danger "Neztrať svůj klíč"
    Ztráta klíče učiní tvé šifrované zálohy neobnovitelnými. Jakmile BombVault běží, nastav přihlašovací heslo a stáhni **sadu pro obnovu** v **Nastavení, Obnova** (viz [Mimo lokalitu a obnova](offsite-recovery.md#recovery-kit)). Obsahuje klíč, každý cíl a příkazy resticu. **Nastavení, Zabezpečení** umí zobrazit i samotný klíč.

Šablona za tebe také připojí Docker socket, flash (`/boot`) a kořen **Host Data** (`/mnt`). *Zdroje* i *cíle* záloh žijí pod Host Data. Kompletní referenci proměnných a nastavení mimo lokalitu najdeš v [Konfiguraci](configuration.md).

## První spuštění {#first-run}

![Uvítací stránka nové instalace s tím, co BombVault na serveru našel.](assets/screenshots/getting-started/welcome-dark.png#only-dark)
![Uvítací stránka nové instalace s tím, co BombVault na serveru našel.](assets/screenshots/getting-started/welcome-light.png#only-light)

1. Otevři webové rozhraní na `https://<your-unraid-ip>:3443` (ze startu samopodepsaný certifikát). Nová instalace se otevře na **Vítej v BombVaultu**, kde je seznam toho, co BombVault na serveru našel.
2. Zvol **Jdeme na to**. Přehled pak ukáže kartu **První kroky** se třemi kroky:
    1. **Vyber sekce**: zapni, co BombVault zálohuje (Kontejnery, VMs, Flash, Složky, Datové sady ZFS, Autozáloha). **Vybrat** otevře seznam položek sekce, kde **Pozastavit plán** jednu vynechá. Sekce zapnuté tady se spouštějí každou noc, což změníš v **Nastavení, Plán**.
    2. **Přidat cíl**: druhé místo pro zálohy. Každá sekce už má složku na tomto serveru, `/mnt/user/bombvault/{container,vms,flash,config,files,zfs}`, která se vytvoří při první záloze. Nejbezpečnější je druhý cíl mimo lokalitu, například Storage Box nebo Backblaze B2.
    3. **První záloha**: potom už běží každou noc sama. Karta zůstává, dokud první záloha neskončí.
3. Otevři **Zálohy** a uvidíš všechny položky v jednom seznamu. **Zálohovat vše nyní** spustí běh přes všechny zapnuté sekce a **Zálohovat nyní** na stránce položky zazálohuje jen tuto jednu.

![Karta První kroky se třemi kroky, druhý je otevřený.](assets/screenshots/getting-started/first-steps-dark.png#only-dark)
![Karta První kroky se třemi kroky, druhý je otevřený.](assets/screenshots/getting-started/first-steps-light.png#only-light)

Už jsi BombVault používal? **Už mám zálohy** na uvítací stránce otevře **Nouzového průvodce**, který vrátí nastavení, kontejnery, VM a složky ztraceného serveru. Viz [Mimo lokalitu a obnova](offsite-recovery.md#emergency).

!!! tip "Volitelné: zvol pořadí zálohování"
    Pokud by se některé kontejnery měly vždy zálohovat před ostatními (například databáze před aplikací, která ji používá), otevři kartu **Pořadí** v **Nastavení, Plán** a přetáhni je do požadované sekvence. Naplánované běhy a úplná záloha se jím pak řídí. Cokoli neuspořádaného se zálohuje od nejvíce po termínu.

## Příklad: tvoje první záloha kontejneru od začátku do konce {#example-first-backup}

Tady projdeš čerstvý stroj s Unraidem a několika kontejnery, mezi nimi `plex`, až do chvíle, kdy je první záloha hotová a víš, kde ji najít. Zabere to asi deset minut plus čas první zálohy.

1. **Instalace.** V záložce **Apps** v Unraidu vyhledej **BombVault** a stiskni **Install**.
2. **Otevři ho.** Jdi na `https://<your-unraid-ip>:3443` a přijmi samopodepsaný certifikát. **Vítej v BombVaultu** vypíše, co našel, třeba 12 kontejnerů, 2 VM a flashku.
3. **Jdeme na to.** Přehled se otevře s kartou **První kroky**.
4. **Vyber sekce.** **Kontejnery** jsou zapnuté od začátku. Zapni, co chceš navíc, třeba **Flash**. **Vybrat** otevře seznam nalezených kontejnerů, kde **Pozastavit plán** jeden vynechá, například testovací kontejner, na kterém ti nezáleží. Zapnuté sekce běží každou noc v úplné záloze.
5. **Přidat cíl.** Každá sekce už má vlastní složku na tomto serveru pod `/mnt/user/bombvault`, takže první záloha má kam jít. Tenhle krok přidá druhé místo a nejbezpečnější je mimo lokalitu. Můžeš to udělat hned podle [příkladu se S3](offsite-recovery.md#example-s3), nebo se k tomu vrátit po první záloze. Karta zůstává až do té doby.
6. **První záloha.** Otevři **Zálohy** a stiskni **Zálohovat vše nyní**, nebo počkej na noc. Kruh v hlavičce stavu se změní na ukazatel průběhu a počítá položky, třeba **Právě se zálohuje: 3 z 12**. Každý kontejner se zastaví, zatímco se čtou jeho data, a hned potom znovu spustí. Kontejner, jehož data leží na ZFS, stojí jen těch pár vteřin snapshotu. První záloha čte všechno, takže trvá nejdéle. Další ukládají jen to, co se změnilo.
7. **Zkontroluj ji.** Když kruh říká **Vše zálohováno**, otevři na přehledu **Historie**: každý kontejner má v **Běhy** zelený řádek. Otevři **Zálohy**, klikni na `plex` a podívej se na záložku **Zálohy**: první snapshot tam je a jako místo, které ho drží, je uvedeno **Místní**. O pár minut později záložka **Ověření** ukáže kontrolu obnovy, která obnovila vzorek zálohy a přečetla ho zpět.
8. **Chraň klíč.** Otevři **Nastavení, Zabezpečení** a nastav přihlašovací heslo. Pak otevři **Nastavení, Obnova** a v **Pro nouzové případy** stiskni **Stáhnout sadu pro obnovu**. Ulož soubor mimo server. Připomínka **Ulož si sadu pro obnovu** na přehledu zmizí, jakmile stiskneš **Uložil jsem ji bezpečně**.

Od teď se kontejnery zálohují každou noc. Dobré další kroky, v tomto pořadí: [cíl mimo lokalitu](offsite-recovery.md#example-s3), aby mrtvý server nevzal zálohy s sebou, pak [oznámení](notifications.md), aby se k tobě selhání dostalo, a pak pohled do [Plánů](schedules.md), pokud ti 03:00 nevyhovuje.

![Hlavička stavu během první zálohy, s ukazatelem průběhu a jeho stanicemi.](assets/screenshots/getting-started/status-ring-dark.png#only-dark)
![Hlavička stavu během první zálohy, s ukazatelem průběhu a jeho stanicemi.](assets/screenshots/getting-started/status-ring-light.png#only-light)

!!! note "Kontrola integrace hostitele"
    Karta **Integrace hostitele** v Přehledu prozkoumá každé připojení a CLI (Docker socket, libvirt, restic, qemu-img, rclone) a nahlásí případné chybějící části, takže si můžeš potvrdit, že je kontejner správně zapojen, dříve než se na něj budeš spoléhat. Čeká pod **Přizpůsobit**, dokud ji nepřidáš.

## Záloha VPS jako uzlu {#node}

VPS nebo jiný malý server se může k této instanci připojit jako uzel a tato instance pak plánuje jeho zálohy:

1. Nastav přihlašovací heslo v **Nastavení, Zabezpečení**, pokud ho ještě nemáš.
2. Nainstaluj na server BombVault jako v části [Obecný hostitel Dockeru](#generic-docker-host).
3. Tady otevři **Instance**, zvol **Přidat**, vyber **Server s BombVault** a zvol **Další**. **Zobrazit frázi** ukáže dvanáct slov, až se znovu přihlásíš.
4. Na serveru otevři **Nastavení, Párování**, zvol **Zadat frázi** a zadej dvanáct slov. Okno tady napíše, že se server připojil. Zvol **Další**.
5. Vyber, kam jdou jeho zálohy, třeba na přijímací server této instance, a kdy zálohuje, a pak zvol **Hotovo**.

Jakmile uzel odpoví, jeho karta říká **Připojeno** a jeho kontejnery se objeví pod **Zálohy**. Počítač s Windows nebo Linuxem se připojí stejně přes [desktopovou aplikaci](desktop.md#join). [Uzly](nodes.md) to projdou na příkladu.

## Orientace v rozhraní {#navigation}

![Nastavení jako dlaždice, vedle nich karty zvolené dlaždice. Každá změna se zapíše hned, jak ji uděláš.](assets/screenshots/getting-started/settings-rail-dark.png#only-dark)
![Nastavení jako dlaždice, vedle nich karty zvolené dlaždice. Každá změna se zapíše hned, jak ji uděláš.](assets/screenshots/getting-started/settings-rail-light.png#only-light)

V postranním panelu jsou **Přehled**, **Anomálie** (dokud je zapnuté zjišťování anomálií), **Zálohy**, **Obnova**, **Cíle** a pod **Odhlásit se** **Nastavení**. **Instance** k nim přibudou, když **Více serverů** zapne některou část skupiny, a **Snímky**, dokud je zapnutá sekce VM nebo Datové sady ZFS. Hlavní akce stránky plave vpravo dole a **Více** skrývá ty vzácné. Na telefonu lišta obsahuje Přehled, Zálohy, Obnovu a Cíle. Ozubené kolo vpravo nahoře otevře nastavení, kde najdeš i **Anomálie** a **Odhlásit se**.

Stránky a nastavení využívají celou šířku okna. Okno drží svá tlačítka v patě a to, které vede dál, je vpravo. Na telefonu pata s více než třemi tlačítky ponechá cestu ven a hlavní akci a ostatní dá pod **Více**.

![Nastavení v telefonu, dole lišta.](assets/screenshots/getting-started/phone-more-dark.png#only-dark)
![Nastavení v telefonu, dole lišta.](assets/screenshots/getting-started/phone-more-light.png#only-light)

- **Přehled** ukazuje, zda je všechno zálohované a co vyžaduje pozornost. Viz [Přehled](overview.md).
- **Zálohy** vypisují každý kontejner, VM, sadu složek, flash disk, každou datovou sadu ZFS a autozálohu jako položky. Dlaždice nad seznamem vybírají druh a **Filtry**, **Řazení** a **Hledat** výběr zužují. Každá položka má vlastní stránku se třemi záložkami: **Zálohy**, **Nastavení** a **Ověření**. Tlačítko zpět vlevo od ikony položky vede na seznam. Viz [Zálohy a položky](backups.md).
- **Obnova** je jedna stránka pro všechno: vyber sekci, vyhledej položku a zvol zálohu. Odtud začíná i Nouzový průvodce a další zdroje. Viz [Obnova](restore.md).
- **Nastavení** je patnáct dlaždic: Obecné, Vzhled, Oznámení, Plán, Cíle, Obnova, Ověření, Snímky, Instance, Zabezpečení, Párování, Integrace, Aplikace, Systém a Info. Viz [Nastavení](settings.md). Klávesa `/` prohledá všechny, i podle názvů, které stránky měly v dřívějších verzích. Ctrl+K (na Macu Cmd+K) otevře rychlé hledání ve všech stránkách, nastaveních a položkách. Dlaždice si přetáhni do vlastního pořadí pod **Vzhled**. Kde by sloupec dlaždic vedle stránky stránku zúžil, například v okně širokém asi 1200 pixelů, stanou se dlaždice pruhem nad stránkou, který se posouvá do stran. Na telefonu jsou dlaždice seznamem a každá otevře vlastní stránku.
- **Cíle**, **Instance** a **Snímky** jsou dlaždice nastavení s vlastními stránkami. **Zobrazit také v postranním panelu** na jejich dlaždici určuje, jestli je ukáže i postranní panel.

Nic nemá tlačítko Uložit a nic se nerozbaluje: vzácné věci mají vlastní kartu nebo okno a vysvětlení jsou v bublinách (i). Po aktualizaci se samo otevře okno s kartou pro každé vydání od tvé poslední verze a zelené tečky označují, co se změnilo. Klepnutím tečku skryješ. **Novinky** na kartě Verze v **Nastavení, Info** počítají, co jsi ještě neviděl, a znovu otevřou toto okno, s poznámkami ke každému vydání a jeho změnami s **Přejít tam**.

## Sestavení ze zdrojového kódu {#build-from-source}

BombVault je jediná statická binárka v Go, která obsluhuje JSON API a vestavěné rozhraní v Reactu. Nejprve sestav rozhraní, pak spusť binárku:

```bash
npm --prefix web ci
npm --prefix web run build     # writes web/dist, which the binary embeds
export APP_KEY=$(openssl rand -hex 32)
go test ./...                  # unit and integration tests, with a real restic round trip
golangci-lint run ./...
go run ./cmd/bombvault         # serves https://localhost:3443 with a self-signed certificate
```

Sestavení rozhraní je potřeba i pro `go run`. Repozitář obsahuje pod `web/dist` jen prázdnou značku, takže bez `npm --prefix web run build` binárka nic nevloží a odpoví `500 SPA index not found`, což je očekávané. Docker, libvirt a Unraid nejde v CI otestovat, takže připojení, restic a SSH spojení k VM ověř na skutečném hostiteli pomocí karty **Integrace hostitele** v Přehledu (nebo `GET /api/spike`), než otevřeš pull request.

## Další kroky {#next-steps}

- Přidej jeden nebo více cílů mimo lokalitu (každá sekce může kopírovat do několika najednou) a ulož si sadu pro obnovu, jak je popsáno v **[Mimo lokalitu a obnova](offsite-recovery.md)**. [Příklad se S3](offsite-recovery.md#example-s3) jím provede.
- Postarej se, aby se k tobě selhání dostalo, pomocí **[Oznámení](notifications.md)**.
- Zkontroluj, kdy co běží, v **[Plánech](schedules.md)**.
- Zálohuj telefon a starej se z něj o servery své skupiny pomocí **[aplikace pro Android](android.md)**.
- Zálohuj odsud VPS pomocí **[uzlu](nodes.md)**.
- **[Praktické příklady](guides.md)** provedou běžnými úkoly a **[Funkce](features.md)** vypisují všechno, co BombVault umí.
- Klonuješ sestavu nebo přecházíš na nový stroj? Přenes celou svou konfiguraci pomocí karty **Automatické zálohy**. Viz [Konfigurace](configuration.md#portable-settings-export-and-import).
- Narazil jsi na problém? Viz **[Řešení problémů](troubleshooting.md)**.
