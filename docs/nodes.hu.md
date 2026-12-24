# Csomópontok

A csomópont egy másik BombVault, amely a tizenkét szavas jelmondattal csatlakozott a tiédhez, például egy VPS-en, egy barátodnál álló kis szerveren vagy egy számítógépen az [asztali alkalmazással](desktop.md). Az a BombVault, amelyhez csatlakozott, ezen az oldalon az **anyapéldány**, megtervezheti a mentéseit: mit ment, mikor és hová kerülnek a mentések. A csomópontot az anyapéldány webes felületéről kezeled, a saját elemeid mellett.

![A vps-falkenstein csomópont kártyája a Példányok oldalon: Csatlakozva, a verziója, a mentései a fogadószerveren és hogy melyik szakasz mikor ment.](assets/screenshots/nodes/card-dark.png#only-dark)
![A vps-falkenstein csomópont kártyája a Példányok oldalon: Csatlakozva, a verziója, a mentései a fogadószerveren és hogy melyik szakasz mikor ment.](assets/screenshots/nodes/card-light.png#only-light)

## Hogyan működik {#how-it-works}

- **A csomópont maga készíti a kulcsát.** Amikor az anyapéldány átveszi, a csomópont elkészíti azt a kulcsot, amelyből a kapcsolata és a mentései származnak, és a csoporton át átad belőle egy másolatot az anyapéldánynak, úgy lezárva, hogy csak az anyapéldány nyithassa meg. Ezzel a másolattal éri el az anyapéldány a csomópontot, és ezzel nyitja meg a mentéseit.
- **A csomópontnak nem kell nyitott port.** Az anyapéldány és a csomópont a relayen át, egy saját, privát kapcsolaton beszél. Minden hívást az anyapéldány kezd és ír alá, a csomópont pedig a köszönésén kívül semmit sem kér tőle. Az egyetlen cél, amelyhez nyitott port kell, [a mentések megtartása a csomóponton](#keep-on-node).
- **A mentések soha nem mennek át a relayen.** A csomópont egyenesen oda küldi őket, ahová választod: az anyapéldány fogadószerverére, az anyapéldány egyik mentési céljába vagy egy rest-serverre magán a csomóponton.
- **Az anyapéldány tervezi a csomópont mentéseit.** Amíg az anyapéldány tervez egy csomópontot, ő indítja a mentéseit, figyeli, hogyan mennek, és küldi a riasztásokat. Kikapcsolt **Ez a szerver tervezze** mellett a csomópont a csoport tagja marad, és a saját terve szerint ment.
- **A szerver konténereket és mappakészleteket ment, a számítógép mappákat.** A VM-ek, a flash, a ZFS-adatkészletek és az önmentés a teljes telepítéseknél maradnak.
- **A compose fájllal hozzáadott csomópontok továbbra is működnek.** Egy ilyen csomópont megtartja az `APP_KEY` és a `NODE_HOME` értékét, és ez az oldal rá is vonatkozik. Az új csomópontok a jelmondattal csatlakoznak.

A kapcsolat az anyapéldány saját relayét használja, ha a csoportjának van ilyen, egyébként a projekt relayét.

## Mielőtt elkezded {#before-you-start}

- **Bejelentkezési jelszó az anyapéldányon.** A tizenkét szó csak akkor jelenik meg, ha újra bejelentkezel a jelszóval, lásd: [Bejelentkezés](configuration.md#login). A csomópont elengedéséhez és az elemei megnyitásához is bejelentkezés kell.
- **BombVault az új példányon.** Szerverre úgy telepítsd, ahogy a [Kezdő lépések](getting-started.md#generic-docker-host) leírja. Windowsos vagy linuxos számítógépre az [asztali alkalmazást](desktop.md#install) telepítsd. Az a BombVault, amelynek saját csomópontjai vannak, maga nem lehet csomópont.
- **Hely a mentéseknek**, a [Hová kerülnek a mentések](#placement) alatti három közül az egyik. A fogadószerver a legbiztonságosabb választás, mert ott a csomópont semmit sem tud törölni.

## Csomópont hozzáadása {#add}

1. Az anyapéldányon nyisd meg a **Példányok** oldalt, és válaszd jobb alul a **Hozzáadás** gombot.
2. **Típus.** Válaszd a **Szerver BombVaulttal** vagy a **Számítógép** lehetőséget, majd a **Tovább** gombot. Amíg a **ZFS-adatkészletek** szakasz be van kapcsolva, az ablak a **ZFS-szerver** lehetőséget is kínálja, amely nem futtat BombVaultot, és SSH-n át érhető el, lásd: [Küldés ZFS-kiszolgálóra](zfs-datasets.md#replica-push).
3. **Jelmondat.** Válaszd a **Jelmondat megjelenítése** gombot, és jelentkezz be újra, ha az anyapéldány kéri. Megjelenik a tizenkét szó, a **Másolás** pedig a vágólapra teszi őket. Ha az anyapéldány még nincs csoportban, válaszd inkább a **Jelmondat létrehozása** gombot. Ezután add meg a szavakat az új példányon:

    - **Szerveren** nyisd meg ott a BombVault webes felületét, menj a **Beállítások, Párosítás** részhez, válaszd a **Jelmondat megadása** gombot, és add meg a tizenkét szót.
    - **Számítógépen** az asztali alkalmazás első indításakor válaszd a **Csatlakozás a szerveremhez** lehetőséget, vagy később a **Jelmondat megadása** gombot a **Beállítások, Párosítás** alatt, lásd: [Csatlakozás egy szerverhez](desktop.md#join).

    Az ablak a **Várakozás, hogy a szerver csatlakozzon…** felirattal vár, majd ezt írja: **vps-helsinki csatlakozott ehhez a szerverhez.** Válaszd a **Tovább** gombot.

4. **Tervezés.** Az **Ez a szerver tervezze** be van kapcsolva. Válaszd ki, hová kerüljenek a mentések, és töltsd ki, amit az a hely kér. A **Naponta ment ekkor:** az az időpont, amikor mindkét szakasz elindul. Az anyapéldány fél órával a saját konténermentései utánra javasolja, hogy a kettő ne egyszerre nyúljon ugyanazokhoz a lemezekhez. Később a kártyán minden szakasznak saját tervet adhatsz.

    ![A tervezési lépés: kiválasztott fogadószerver, https-címmel kitöltött Cím a csomópontoknak, és Naponta ment ekkor: 03:00.](assets/screenshots/nodes/add-placement-dark.png#only-dark)
    ![A tervezési lépés: kiválasztott fogadószerver, https-címmel kitöltött Cím a csomópontoknak, és Naponta ment ekkor: 03:00.](assets/screenshots/nodes/add-placement-light.png#only-light)

5. Válaszd a **Kész** gombot. Az anyapéldány elmenti a tervet, közli a csomóponttal, hová kerülnek a mentései, ellenőrzi, hogy eléri-e azokat, és ezt írja: **A biztonsági mentések ide kerülnek: https://backup.tower.example.org.**

Kikapcsolt **Ez a szerver tervezze** mellett a **Kész** a csomópontot a csoport tagjaként hagyja, és az a saját terve szerint folytatja. A kártyáján ugyanez a kapcsoló van, hogy később bekapcsolhasd a tervezést. Amíg az anyapéldány tervezi a csomópontot, a csomópont saját ütemezése kihagyja a konténereit és mappáit, és helyette az anyapéldány indítja el őket.

A számítógép ugyanígy működik, két különbséggel: csak mappákat ment, így a **Naponta ment ekkor:** a mappáit indítja, és a mentéseit nem tudja maga megőrizni. Ha a fogadószerver címe csak az otthoni hálózatodon belül működik, a lépés jelzi ezt. Az otthonától távol lévő laptop ilyenkor visszatartja a mentéseit, amíg újra otthon nem lesz, vagy VPN-en át nem csatlakozik.

### Példa: egy VPS, amely a fogadószerverre ment {#example-vps}

Az anyapéldány egy `tower` nevű Unraid-gép, amely a [fogadószervert](offsite-recovery.md#receiving-server) futtatja. Egy fordított proxy `https://backup.tower.example.org` címen teszi elérhetővé. A `vps-helsinki` VPS Nextcloudot és Caddyt futtat, az adataik a `/srv/appdata` alatt vannak.

1. A VPS-en indítsd el a BombVaultot az általános compose fájllal úgy, hogy a Host Data kötete és a `HOST_SOURCE_ROOT` a `/srv/appdata` útvonalra mutasson, és saját `APP_KEY` kulcsa legyen, lásd: [Az egyetlen kötelező beállítás](getting-started.md#the-one-required-setting). A port a `127.0.0.1` címhez van kötve, így a webes felület nem látszik az internetről:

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

2. `docker compose up -d`, majd nyiss egy alagutat az `ssh -L 3443:localhost:3443 vps-helsinki` paranccsal, és a számítógépeden nyisd meg a `https://localhost:3443` címet.
3. A `tower` gépen: **Példányok**, **Hozzáadás**, **Szerver BombVaulttal**, **Tovább**, **Jelmondat megjelenítése**. A VPS-en: **Beállítások, Párosítás**, **Jelmondat megadása**, és add meg a tizenkét szót.
4. Néhány másodperc múlva a `tower` ablakában ez áll: **vps-helsinki csatlakozott ehhez a szerverhez.** Válaszd a **Tovább** gombot.
5. Válaszd az **Ennek a példánynak a fogadószervere** lehetőséget, és a **Cím a csomópontoknak** mezőbe írd be: `https://backup.tower.example.org`. Az anyapéldány konténerei 02:30-kor mentenek, ezért az ablak 03:00-t kínál. Hagyd így, és válaszd a **Kész** gombot.
6. 03:00-kor az anyapéldány elindítja a csomópont mentéseit. Másnap reggel a `vps-helsinki` kártyája a **Példányok** oldalon mutatja az utolsó mentését, a **Biztonsági mentések** pedig külön szakaszban sorolja fel a konténereit.

Hogy egy sima Docker-hoszton hogyan találja meg a BombVault egy konténer adatait, azt [A mentési források felismerése](configuration.md#backup-source-detection) írja le.

## Hová kerülnek a mentések {#placement}

Minden csomópontnak egyetlen célja van mindkét szakaszához. A kártyáján a **Cél módosítása** megváltoztatja, ha a csomópont online. Az új hely új tárolókat kap, a régi helyen lévő mentések pedig ott maradnak, ahol vannak.

### Ennek a példánynak a fogadószervere {#to-receiver}

A csomópont append-only módban ír az anyapéldány fogadószerverére: mentéseket hozzáadhat, de egyet sem törölhet. Saját, a csomópontról elnevezett bejelentkezést kap ott, és szakaszonként egy tárolót a saját mappájában. Az anyapéldány minden tárolóhoz hozzáadja a saját kulcsát, és maga tartja rendben őket, mert a csomópont erre nem képes.

Ha az anyapéldány még nem futtat fogadószervert, a lépés ezt jelzi, és felkínálja a **Fogadószerver beállítása** gombot. Az anyapéldánynak ehhez nem kell csoport. Válassz egy mappát egy megosztáson és egy portot, kattints a **Beállítás és tovább**, majd a **Kész** gombra, amikor az ablak már a szervert mutatja, és a lépés azzal folytatódik. A részletek a [Fogadószerver](offsite-recovery.md#receiving-server) részben vannak.

A csomópont a **Cím a csomópontoknak** címen éri el a szervert, amelyet a tervezési lépésben vagy a **Fogadószerver** ablakban állítasz be. Egy csomópont általában az internetről küld, ezért a cím ezek egyike legyen:

- `https://`, például fordított proxy, Pangolin vagy alagút mögött. Ha a szerver nyilvános hitelesítésszolgáltatótól kapott tanúsítvány helyett sajátot mutat, illeszd be PEM formában a **Tanúsítvány** mezőbe.
- `http://` privát IP-címmel, például `10.0.0.5` egy WireGuard-kapcsolaton vagy `100.101.102.103` Tailscale-en.

A sima `http://` nyilvános címre el van utasítva, mert a csomópont titkosítatlanul küldené a mentéseit az interneten át. Ha megváltoztatod a címet, az anyapéldány szól minden csomópontnak a fogadón, az éppen távol lévő csomópont pedig akkor értesül, amikor visszatér.

### Egy cél {#to-location}

A csomópont az anyapéldány egyik olyan mentési céljába ír, amelyet maga is elér: egy S3-szolgáltatásba vagy egy REST-szerverre, `https://` címen vagy privát címen. A tárolói ott a `bombvault-node-<node id>-containers` és a `bombvault-node-<node id>-files` alatt vannak.

A csomópont egy neki készült [mentett bejelentkezéssel](offsite-recovery.md#sign-ins) jelentkezik be, amelynek különböznie kell attól, amellyel az anyapéldány a célba ír. Ha az ablak szerint nincs ilyen, előbb vegyél fel egyet. Ezzel a bejelentkezéssel a csomópont a célban általában törölni is tudja, ami ott van, a fogadószerverrel ellentétben, és ezt az ablak jelzi is.

### Maradjanak a csomóponton {#keep-on-node}

A csomópont maga őrzi a mentéseit, egy saját, append-only módú rest-server mögött, az anyapéldány pedig minden szakaszról másolatot hív le a saját tárolójába. Ez annak a szervernek való, amelynek az anyapéldány nem tud helyet kínálni. Ez az egyetlen cél, amelyhez nyitott port kell, és számítógépen nem választható.

![A tervezési lépés a kiválasztott Maradjanak a csomóponton lehetőséggel, a https://203.0.113.7:8443 címmel és a nyitott portról szóló megjegyzéssel.](assets/screenshots/nodes/add-keep-dark.png#only-dark)
![A tervezési lépés a kiválasztott Maradjanak a csomóponton lehetőséggel, a https://203.0.113.7:8443 címmel és a nyitott portról szóló megjegyzéssel.](assets/screenshots/nodes/add-keep-light.png#only-light)

1. **A csomópont címe** mezőbe írd be, hol éri el az anyapéldány a csomópontot: a nyilvános címét és egy szabad portot, például `https://203.0.113.7:8443`, mappa nélkül a végén. A `http://` címet csak privát címmel használd, ahogy fent.
2. A csomópont ezen a porton elindítja a `bombvault-node-rest-server` konténert, a tárolóit a Host Data alatti `bombvault-node` mappában tartva. `https://` esetén tanúsítványt készít erre a címre, az anyapéldány pedig rögzíti.
3. Engedd át a portot a csomópont tűzfalán, hogy az anyapéldány elérje. Ha a portot egy másik konténer foglalja a csomóponton, a BombVault elutasítja, és megnevezi a konténert.

Az anyapéldány egy szakaszt rögtön azután hív le, hogy a csomóponton véget értek a mentései, tartalékként pedig óránként negyed után, akkor is, ha a **Lehívás** ki van kapcsolva. Amit az anyapéldány lehívott, az nála marad, mint bármely [lehívott másolat](offsite-recovery.md#receiver), akkor is, ha a csomópont már nincs meg. A csomópont kérésre maga tartja rendben a tárolóit, mert a rest-servere nem fogad törlést, a mappakészletei pedig kihagyják a `bombvault-node` mappát, így soha nem menti a saját mentéseit.

### Telephelyen kívüli másolatok az anyapéldányéival {#copy-onward}

Kapcsold be a **Külső helyre másolás ennek a példánynak a mentéseivel** kapcsolót a tervezési lépésben vagy a **Cél módosítása** alatt, és az anyapéldány a csomópont konténereit és mappakészleteit ugyanazokra a célokra másolja, ahová a saját Konténereit és Mappáit, ugyanazon terv szerint. A csomópontnak ehhez nem kell saját mappa és saját másolási terv.

- A másolatok ugyanazokban a tárolókban vannak, mint az anyapéldány másolatai, a csomópont gazdagépe alatt. Az anyapéldány szabályai a célon nem nyúlnak hozzájuk, és az anyapéldány a csomópont szabálya szerint őrzi meg őket, ugyanazzal, amellyel [rendet rak a csomópont mentései között](#schedule).
- Az anyapéldány a saját kulcsával olvassa a csomópont tárolóit, és a cél saját bejelentkezésével ír. A csomópont nem kap új hitelesítő adatokat, és a fogadószerver append-only marad. Ha a csomópont maga őrzi a mentéseit, az anyapéldány azt másolja, amit lehívott.
- A csomópont tárolóinak saját chunker-beállításai vannak, ezért a másolataik a célon kevés adatot osztanak meg az anyapéldányéival.
- Append-only célon nincs rendrakás, ahogy az anyapéldány saját másolatainál sem. Egy [közös tároló](offsite-recovery.md#shared-repository) nem kap másolatot csomóponttól, mert a tulajdonosa a csoport szervereinek szabályai szerint rak benne rendet.
- A kártyán ott van **A másolatok helye** és a célok. A sikertelen másolás hibának számít a kártyán, és riasztást küld, lásd: [A csomópontok figyelése](#watch).
- Kikapcsolva az anyapéldány nem másol többet. A már meglévő másolatok maradnak, és az anyapéldány szabályai továbbra sem nyúlnak hozzájuk.

#### Példa: egy VPS az anyapéldány konténereivel a B2-re másolva {#example-copy-onward}

A `tower` konténerenként 7 mentést tart meg a **Meddig őrizze meg** alatt, és minden éjjel 04:00-kor egy B2 bucketbe másolja a Konténereit. A bucket az utolsó 14-et tartja meg. A `vps-helsinki` a tower fogadószerverére ment, ahol a mentései között ugyanazon 7 szerint folyik a rendrakás. Bekapcsolt kapcsolóval a tower 04:00-kor a VPS konténereit is a bucketbe másolja. A bucketben ezután konténerenként 14 mentés van a towertől, és a VPS minden konténeréből 7.

## Mikor mentenek a csomópontok {#schedule}

Minden csomópont ütemezése, amelyet az anyapéldány tervez, az anyapéldányé. A kártya szakaszonként mutat egy tervet, például **Konténerek** *naponta 2:00-kor* és **Mappák** *hetente (V) 4:00-kor*, a számítógép kártyája pedig csak a **Mappák** tervét. Egy kattintás ugyanazt a szerkesztőt nyitja meg, mint az [Ütemezések](schedules.md#plans) alatt, és a módosítás azonnal mentődik.

![Egy csomópont konténereinek terve a kártyájáról megnyitva, Ki, Naponta, Hetente, N naponta és Cron lehetőséggel.](assets/screenshots/nodes/schedule-dark.png#only-dark)
![Egy csomópont konténereinek terve a kártyájáról megnyitva, Ki, Naponta, Hetente, N naponta és Cron lehetőséggel.](assets/screenshots/nodes/schedule-light.png#only-light)

- **A távol lévő csomópont**, amint visszatér, elindítja a kimaradt mentéseit. Az anyapéldány ötpercenként néz rá. A kikapcsolt vagy alvó állapotból visszatérő számítógép ugyanígy tesz.
- **A foglalt csomópontot** öt perc múlva újra megkérdezi.
- **A számítógép visszatart egy esedékes mentést**, amíg akkumulátorról működik, forgalomkorlátos hálózaton van, valaki a gépnél szüneteltette, vagy nem éri el azt a helyet, ahová a mentései kerülnek. A kártyáján ilyenkor az **Utolsó mentés** mellett **A mentés vár** látszik az okkal, például **Akkumulátorról működik**.
- **Amíg az anyapéldány rendet rak** egy csomópont régi mentései között, a csomópont semmit sem indít, amíg az anyapéldány el nem készül. A fogadószerveren és magán a csomóponton ez az időablak minden vasárnap 03:00-kor nyílik, és legfeljebb hat óráig tart. Egy célnál az anyapéldány ahhoz a célhoz tartozó telephelyen kívüli másolási tervét követi. Az anyapéldány a mentéseket a szakasz saját szabálya szerint őrzi meg a **Meddig őrizze meg** alatt, vagy a cél szabálya szerint, ha annak van ilyen.
- **A csomópont futáslistájában** az anyapéldány által indított mentések és visszaállítások az anyapéldány indításaként jelennek meg.

## A csomópontok figyelése {#watch}

Az áttekintés **Csomópontok** kártyája összefoglalja a csomópontjaidat: hány csatlakozik, és melyiknek vannak hibái vagy nyitott anomáliái, vagy melyik inaktív. Akkor jelenik meg, amikor már van csomópontod. Egy kattintás a **Példányok** oldalra visz, ahol minden csomópontnak saját kártyája van az utolsó mentésével és a hibáival.

![Az áttekintés Csomópontok kártyája: háromból egy csomópont csatlakozva, két hiba, egy anomália és egy inaktív csomópont.](assets/screenshots/nodes/overview-card-dark.png#only-dark)
![Az áttekintés Csomópontok kártyája: háromból egy csomópont csatlakozva, két hiba, egy anomália és egy inaktív csomópont.](assets/screenshots/nodes/overview-card-light.png#only-light)

Az anyapéldány epizódonként egy riasztást küld az [értesítési csatornáin](notifications.md), a következőt pedig csak akkor, ha az az epizód véget ért:

- **Egy mentés sikertelen**, például *BombVault: vps-helsinki: backup failed*, az elemmel és az okkal. Az epizódot az elem egy későbbi, sikeres mentése zárja le.
- **A csomópont nem érhető el**, például *BombVault: vps-helsinki is out of reach*. Az anyapéldány a csomópont tárolóin beállított legrövidebb holtember-kapcsoló idejéig vár, ami 26 óra, ha nem módosítod, vagy 6 óra, amíg a csomópontnak még nincs célja.
- **Egy telephelyen kívüli másolás sikertelen**, például *BombVault: vps-helsinki: off-site copy failed*, ha az anyapéldány nem tudta a csomópont mentéseit az egyik céljára másolni. Az epizódot a következő sikeres másolás zárja le.

Az anyapéldány fogadófigyelése a csomópont minden tárolójára is ügyel, holtember-kapcsolóval és napi `restic check` futtatással 04:00-kor, lásd: [Fogadó és lehívó](offsite-recovery.md#receiver).

## Egy csomópont elemei {#entries}

A **Biztonsági mentések** alatt a Konténerek és a Mappák lista a saját elemeid alatt minden csomópontnak külön szakaszt ad, a számítógépnek csak a Mappák listában. A csomópont saját konténere kimarad. Egy elem menüjében a **Biztonsági mentés most** elindítja a mentését a csomóponton, a **Megnyitás** pedig megnyitja az oldalát.

Egy csomópont szakaszában a Mappák listában a **Mappakészlet hozzáadása** mappakészletet ad a csomóponthoz, egy készlet menüjében a **Szerkesztés** pedig módosítja azt. Mindkettő ugyanazt az ablakot nyitja meg, mint a saját készleteidnél. Az ablak mappaválasztója a csomópont mappáit böngészi, de új mappát nem hoz létre ott.

![A vps-falkenstein csomópont szakasza a Konténerek listában: nextcloud, nextcloud-db, caddy és uptime-kuma.](assets/screenshots/nodes/backups-section-dark.png#only-dark)
![A vps-falkenstein csomópont szakasza a Konténerek listában: nextcloud, nextcloud-db, caddy és uptime-kuma.](assets/screenshots/nodes/backups-section-light.png#only-light)

Egy csomóponti elem oldalán az **Itt:** felirat és a csomópont neve áll, alatta a mentései. Az egyik melletti **Visszaállítás** a csomóponton állítja vissza az elemet, és lecseréli azt, ami most ott van. A konténer ehhez leáll, ugyanúgy, mint az anyapéldányon.

![A nextcloud oldala a vps-falkenstein csomóponton, a mentéseivel és mindegyik mellett egy Visszaállítás gombbal.](assets/screenshots/nodes/entry-dark.png#only-dark)
![A nextcloud oldala a vps-falkenstein csomóponton, a mentéseivel és mindegyik mellett egy Visszaállítás gombbal.](assets/screenshots/nodes/entry-light.png#only-light)

Az anyapéldányon át a csomópont saját útvonalainak egy rögzített listáját éred el: a konténereit, mappakészleteit, futásait és anomáliáit, valamint ezek mentését és visszaállítását. A csomópont beállításai, kulcsai és tárolója elérhetetlenek maradnak, és a listán semmi sem töröl. Lásd: [Csomópontok az API-ban](api.md#nodes).

## Újracsatlakozás és elengedés {#replace-release}

A csomópont kártyáján az **Újracsatlakozás** jelszavas bejelentkezés után újra megmutatja a tizenkét szót. Akkor használd, ha a csomópontot újratelepítetted, ugyanazon vagy egy másik szerveren: telepítsd ott a BombVaultot, add meg a szavakat a **Beállítások, Párosítás** alatt, és állítsd le a régi szervert, ha még fut. A csomópont a csoport kapcsolatán át visszakapja a kulcsát, és megtalálja a mentéseit. Az anyapéldány minden csomóponttól megőrzi a mappakészleteit, a konténereit mindazzal, ami az újbóli létrehozásukhoz kell, és a futásait, és a következő mentés előtt mindezt visszaadja neki, így a csomópont egy már nem létező konténert is vissza tud állítani. Új szerveren az a csomópont, amely maga őrzi a mentéseit, üres tárolókkal kezd. A korábbi mentései az anyapéldány által lehívott másolatokban maradnak.

Az a BombVault, amely önállóan futott, mielőtt átvette a csomópont helyét, a saját terve szerint folytatja, és a kártyája jelzi, hogy tervezésre vár. Amint bekapcsolod az **Ez a szerver tervezze** kapcsolót, a mentései oda kerülnek, ahová a régi csomópont mentései kerültek, és az anyapéldány visszaadja, amit megőrzött.

A compose fájllal hozzáadott csomópont ugyanazzal a fájllal tér vissza: ugyanaz az `APP_KEY` és `NODE_HOME` ugyanazzá a csomóponttá teszi újra. Két szerver ugyanazzal az `APP_KEY` kulccsal egy csomópontnak számít, ezért soha ne futtasd mindkettőt.

Az **Elengedés** elengedi a csomópontot. Többé nem fogad utasítást az anyapéldánytól, és semmit sem ment neki. A mentései ott maradnak, ahol vannak, ahogy minden másolat is, amelyet az anyapéldány lehívott. A bejelentkezése a fogadószerveren megszűnik, és az anyapéldány már nem figyeli a tárolóit. Ha a csomópont távol van, amikor elengeded, a kártyája **Elengedés folyamatban** állapotban marad, amíg értesül róla. Ha azt szeretnéd, hogy az anyapéldány újra tervezze, add hozzá a **Hozzáadás** gombbal új csomópontként.

## Biztonság {#security}

Ha valaki átveszi az anyapéldányt, a csomópontjait is irányítja, a szervercsomópont pedig kezében tartja a szervere Dockerét, ami ott root jogot jelent. Védd az anyapéldányt jelszóval, és tartsd távol az internettől. Ha valaki egy csomópontot vesz át, nem kap meg más csomópontot vagy más csomópont tárolóját, és a fogadószerveren nem tud előzményeket törölni. A részletek a [Csomópontok a biztonsági modellben](configuration.md#nodes) alatt vannak.

A [helyreállítási csomag](offsite-recovery.md#recovery-kit) **Csomópontok** fejezete tartalmazza minden csomópont kulcsát, restic-jelszavát és tárolóit, így a csomópontot vagy a mentéseit sima restickel is visszahozhatod.
