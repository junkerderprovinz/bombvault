# Android-alkalmazás

Az Android-alkalmazás két dolgot tud, és használhatod az egyiket vagy mindkettőt. Menti magát a telefont az alkalmazásaival és a mappáival, és irányítja a csoportod BombVault-példányait. Az első megnyitáskor megkérdezi, mit szeretnél: **Ennek a telefonnak a mentése**, **Példány távvezérlése** vagy mindkettő. A másikat később is hozzáadhatod a beállításokban.

Alul a következő lapok vannak: **Áttekintés**, **Mentés**, **Visszaállítás**, **Előzmények** és **Példányok**. Az áttekintés megmutatja a legutóbbi és a következő mentést, hogy vannak a példányaid, és a **Itt rád van szükség** részben azt, ami még hátravan, például egy helyreállítási kulcsot, amelyet még nem írtál le.

## Az alkalmazás beszerzése {#install}

- **Beállítások, Alkalmazások:** az Android-alkalmazás kártyája felkínálja a szerver által futtatott kiadás APK-ját, QR-kóddal, amelyet a telefonról lehet beolvasni, és hivatkozik az F-Droid-listára is.
- **APK:** minden kiadás oldalán ott van a `bombvault-android.apk`, és [ez a hivatkozás](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) mindig a legújabb buildet tölti le. Android 10 vagy újabb kell hozzá, és az Android egyszer megkérdezi, hogy az az alkalmazás, amellyel a fájlt megnyitod, telepíthet-e alkalmazásokat.
- **Google Play:** [A BombVault a Google Playen](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). Ugyanazzal a kulccsal van aláírva, mint az APK, így bármelyik telepíthető a másikra.
- **F-Droid:** [A BombVault az F-Droidon](https://f-droid.org/packages/bombvault.halleluja.design/). Az F-Droid maga fordítja le az alkalmazást a forráskódból, és a saját kulcsával írja alá, ezért egy új kiadás néhány nappal később ér oda. Ha váltanál az F-Droidos alkalmazás és az APK között, előbb távolítsd el a másikat.

Az alkalmazást 9.7.0-s vagy újabb verziójú szerverekkel párosítsd. Egy régebbi verziójú szerver lehet ugyanabban a csoportban, de a telefont sima példányként mutatja.

## BombVault a telefonon {#phone}

A BombVault magán a telefonon fut, és ehhez nincs szüksége szerverre. 64 bites ARM-telefon kell hozzá. A restic és az rclone az alkalmazás része, és minden mentés titkosított.

Amíg a BombVault fut, egy értesítést látsz, amely gondoskodik róla, hogy az Android ne zárja be. A telefon újraindítása után magától újra elindul. Az Android egyszer megkérdezi, küldhet-e értesítéseket az alkalmazás.

### Tárhely {#storage}

A **Beállítások, Tárhely** oldalon választod ki:

- **Ezen a telefonon:** mappa a telefon tárhelyén, egy SD-kártyán vagy egy pendrive-on.
- **A hálózaton:** SMB, SFTP vagy WebDAV.
- **A felhőben:** Google Drive, OneDrive, Dropbox és mások böngészős bejelentkezéssel, olyan szolgáltatások, mint a MEGA és a Proton Drive a belépési adataiddal, mások a fiókodból származó API-kulccsal vagy tokennel, valamint Nextcloud, ownCloud, OpenCloud, OxiCloud vagy Seafile a saját szervereden. Ha a fiókod kétlépcsős bejelentkezést használ, a MEGA, a Proton Drive, az iCloud Drive és az Internxt esetén a kódot is megadhatod.
- **Objektumtár:** Amazon S3, Backblaze B2, Azure Blob Storage, OpenStack Swift és még sok más, az S3-hoz hasonlóan működő többi szolgáltatáshoz pedig ott az **Egyéni S3**.

A BombVault kipróbálja a kapcsolatot, mielőtt bármit elmentene, így a hibás cím vagy jelszó azonnal kiderül. Ha fogy a hely, az áttekintés szól, a **Hely felszabadítása** pedig felsorolja a törölhető mentéseket. A védett mentések és a legfrissebb mindig megmaradnak.

### Alkalmazások, mappák és tervek {#plans}

A **Mentés** lapon választod ki az alkalmazásokat és a mappákat, és azt is, hogy mi kerüljön még be a telefonról: a mentett wifi-hálózatok, az SMS-ek, a hívásnapló és a névjegyek. A fő terv mindent az általad beállított ütemezés szerint ment. Ha szeretnéd, megvárja a wifit, a töltőt vagy az elegendő töltöttséget. Saját terveket is hozzáadhatsz alkalmazásokhoz, mappákhoz vagy a telefonhoz, és olyat is, amely törli a rég eltávolított alkalmazások mentéseit. A gyorsbeállításokban lévő **Mentés most** csempe az alkalmazás megnyitása nélkül indít mentést.

Roottal az egyes alkalmazások engedélyei is bekerülnek a mentésbe. Koppints egy alkalmazásra a listában, ha az övéit ki szeretnéd hagyni. A telefonnal együtt érkezett alkalmazások nem kerülnek a mentésbe. A BombVault saját magát is kihagyja, a beállításai maguktól a mentéssel mennek.

Az SMS-ekhez, a hívásnaplóhoz és a névjegyekhez is root kell, mert az alkalmazás egyik ilyen engedélyt sem kéri az Androidtól. A kapott és elküldött szöveges üzenetek bekerülnek a mentésbe, a képek és más mellékletek nem. A fiókhoz, például a Google-fiókhoz tartozó névjegyek a fiók szinkronizálásával térnek vissza, ezért a BombVault csak azokat viszi, amelyek kizárólag a telefonon vannak. A névjegycsoportok kimaradnak.

Minden alkalmazás utolsó három mentése és egy mappa összes mentése megmarad, amíg a tervben saját számot nem választasz. Az **Előzmények** lapon jegyzetet írhatsz egy mentéshez, és védetté teheted. A védett mentés megmarad, bármit mond is a szám.

Ha egy mentés sikertelen vagy késik, a BombVault értesítést küld. Az értesítések minden fajtáját kikapcsolhatod az alkalmazás beállításaiban, a Megjelenés alatt. Ha a mentéseid olyan pendrive-ra vagy kártyára mennek, amely nincs csatlakoztatva, az esedékes mentés vár, és a csatlakoztatás után egy percen belül elindul.

Roottal a BombVault leállítja az alkalmazást, amíg az adatait olvassa, hogy közben semmi ne változzon. Android 13-on és újabbon az alkalmazás megtartja az ébresztéseit és az ütemezett feladatait. Régebbi verziókon az Android visszatartja őket, amíg újra meg nem nyitod az alkalmazást, ezért ott egy mentés után nyisd meg egyszer az üzenetküldődet és az ébresztőórádat.

### Hozzáférés {#access}

A **Beállítások, Hozzáférés** oldal megmutatja, mit tehet a BombVault a telefonon:

- **Minden fájl:** enélkül a BombVault nem látja a mappáidat. Az Android megnyitja azt az oldalt, ahol megadhatod.
- **Root:** az Android egyetlen alkalmazásnak sem engedi, hogy egy másik adatait olvassa, ezért root nélkül csak maguk az alkalmazások kerülnek mentésre. Roottal a beállításaik, fiókjaik és játékállásaik is velük mennek, és a wifi-hálózatok, az SMS-ek, a hívásnapló és a névjegyek is. A rootkezelőd egyszer kérdez meg, és ugyanazon az oldalon a rootot ki is kapcsolhatod. Néhány rootkezelő, például az APatch és a KernelSU, nem kérdez. Előbb engedélyezd a BombVaultot az alkalmazáslistájukban.
- **Shizuku:** root nélkül telepíti a visszaállított alkalmazásokat, és nem kérdez rá mindegyikre. A telefon minden újraindítása után te indítod el. Az alkalmazás felsorolja a választható változatokat, és megnyitja azt, amelyiket kiválasztod. Magának a [Shizukunak](https://shizuku.rikka.app/download/) az utolsó kiadása 2025 májusában jelent meg. A ma is karbantartott változatok, például a [Shizuku-Next](https://github.com/rushiranpise/Shizuku-Next) és [HSSkyBoy változata](https://github.com/HSSkyBoy/Shizuku), szintén működnek, és jobban illenek az újabb Android-verziókhoz.
- **Akkumulátor-optimalizálás:** kapcsold ki a BombVaultnál, különben az Android éjszaka leállíthat egy mentést.
- **A telefon háttérszabályai:** a Xiaomi, OnePlus, OPPO, vivo, Huawei, Samsung és Asus telefonoknak saját szabályaik vannak a háttérben futó alkalmazásokra. A gomb odavisz. Engedélyezd a BombVaultot, különben előfordulhat, hogy egy ütemezett mentés nem indul el.

### Helyreállítási kulcs {#key}

A kulcs tizenkét szó. Írd fel őket papírra a **Beállítások, Helyreállítási kulcs** oldalon, és tedd a cetlit biztos helyre. Nélkülük senki sem tudja megnyitni a mentést, ha a telefon elveszett, még te sem. Mielőtt az alkalmazás ezt kipipálja, megkérdez tőled hármat a szavak közül.

### Visszaállítás {#restore}

A **Visszaállítás** lapon kiválasztasz egy mentést, és visszahozol mindent, az összes alkalmazást, az összes mappát vagy egyes elemeket. Te döntöd el, egy alkalmazás mely részei térjenek vissza, és hogy az eredeti helyükre vagy egy általad választott mappába kerüljenek. Root nélkül az Android minden telepített alkalmazásnál megkérdez, hacsak nem fut a Shizuku.

Egy alkalmazás adatai pontosan úgy térnek vissza, ahogy a mentésbe kerültek, és amit az alkalmazás azóta mentett, elvész. Az alkalmazás megosztott mappáiban lévő fájlok, például egy üzenetküldő képei, megmaradnak. A wifi-hálózatok Android 11-en és újabbon térnek vissza. Az SMS-ek, a hívások és a névjegyek hozzáadódnak ahhoz, ami a telefonon van, és semmi sem jelenik meg kétszer.

Ha egy alkalmazás nem fut ezen a telefonon, a BombVault ezt még a kezdés előtt jelzi. Ha újratelepítesz egy alkalmazást, amelynek még vannak adatai egy mentésben, egy értesítés felajánlja a visszahozásukat. Ehhez root kell.

Roottal az alkalmazások eszközazonosítóját is átveheted. A telefon ilyenkor a végén egyszer újraindul.

### Költözés új telefonra {#move}

Telepítsd az alkalmazást az új telefonra, és koppints az **Áthozás régi telefonról** gombra. Tedd be az SD-kártyát vagy a pendrive-ot, vagy csatlakozz ahhoz a helyhez, ahol a mentés van. Ezután írd be a régi telefon tizenkét szavát. A BombVault megmutatja, mit talált, te pedig áthozol mindent vagy egy részét, a terveiddel és a beállításaiddal együtt.

## Párosítás QR-kóddal {#pairing}

1. A csoportod bármelyik szerverén nyisd meg a **Beállítások, Párosítás** oldalt, és válaszd a **Jelmondat megjelenítése** lehetőséget. Megjelenik a tizenkét szó, mellettük egy QR-kóddal.
2. Az alkalmazásban nyisd meg a **Beállítások, Példányok** oldalt, és koppints a **Példány párosítása** gombra. Koppints a **QR-kód beolvasása** gombra, és irányítsd a telefont a kódra, vagy illeszd be, illetve gépeld be a szavakat. A beolvasó első megnyitásakor az Android engedélyt kér a kamerához.
3. A telefon ezután a csoport szerverein a **Beállítások, Párosítás** alatti **Jóváhagyásra vár** kártyán várakozik. Nyomd meg valamelyiken a **Jóváhagyás** gombot. A szavak önmagukban egyetlen új eszközt sem engednek be, lásd [Példányok párosítása](offsite-recovery.md#pairing).

A telefon újabb példányként csatlakozik a csoporthoz, és megkapja annak minden szerverét. Azt, hogy mi fut az egyes szervereken, bejelentkezés nélkül, a csoporton keresztül olvassa: otthon közvetlenül, otthonon kívül a relén át. Magának a csoportnak a működését a [Példányok párosítása](offsite-recovery.md#pairing) írja le.

Az alkalmazás a csoport reléjén keresztül csatlakozik, otthon is. Ha a példányaid reléje **Saját szerver** beállításon van, olvasd be a kódot: abban benne van a relay címe, a tizenkét szóban önmagában nincs. Az **Ez a példány** választásakor a telefon követi a példányaidat arra a relayre, és amíg az nem működik, a **ParleyPort** relayt használja.

A példány mellett lévő **Leválasztás** leveszi azt a telefonról. Amikor az utolsót is leveszed, a telefon kilép a csoportból.

## Otthonról távol {#away}

Az alkalmazás először a szerver saját címén próbálkozik. Ha az nem válaszol, például mobilhálózaton, a szerver felületét a csoport relayén keresztül nyitja meg. A csoport olyan szervere, amelynek címét az alkalmazás még nem ismeri, ugyanígy nyílik meg. Ha sem a cím, sem a relay nem válaszol, a **Példányok** lapon ez látszik: **Nem elérhető**.

A relayen át az oldal azt éri el, amit egy párosított telefon otthon, ahogy lent le van írva. A jelszavas bejelentkezés és a fájlmentés csak a szerver saját címén működik. A folyamatjelzők kétmásodpercenként frissülnek folyamatos helyett. A felület fájljai az első látogatás után a telefonon maradnak, így a későbbi látogatások gyorsabban töltenek be. A 10.0.0-nál régebbi szerver csak a saját címén nyílik meg.

Az alkalmazás csak akkor fogad el választ, ha a szerver azt azzal a kulccsal írta alá, amelyet az alkalmazás a szerverrel való első találkozáskor rögzített. Ha a szerver később más kulccsal válaszol, az alkalmazás megmutatja az új kulcs ujjlenyomatát, és az oldal csak azután nyílik meg, hogy megbízhatónak jelölted.

## Példányváltás {#switch}

A **Példányok** lap egyszerre egy példányt mutat a feladataival, az utolsó futásaival és az állapotával, amely **Csatlakozva** vagy **Nem elérhető**. Itt elindíthatsz egy feladatot, vagy megszakíthatsz egy futót. Ha több példányod van, felül a névre koppintva váltasz.

Koppints a **Teljes felület megnyitása** gombra, és a példány saját oldalai egy ablakban nyílnak meg, otthon közvetlenül, máskor a relayen át. A példány neve melletti vissza nyíl bezárja.

## Bejelentkezve a párosított telefonon {#sign-in}

A csoportoddal párosított telefon a csoport minden szerverét eleve bejelentkezve nyitja meg. Mielőtt betöltene egy oldalt, a csoporton át munkamenetet kér az adott szervertől, és a szerver csak olyan tagnak ad ilyet, amely telefon.

A párosított telefon nem kap meg mindent, amit egy jelszó megad. A munkamenete az alkalmazás által mutatott dolgok rögzített listáját éri el: az áttekintést, a futásokat és a tevékenységnaplót, a megtekinthető mentéseket, az indítást, az ellenőrzést és a visszaállítást, az anomáliákat, a frissítéskeresést és a Példányok oldalt megtekintésre, a tagjai fogadott tárolói és lehívási forrásai nélkül. A mentések és az elemek oldalán ezenfelül felvehet egy elemet az ütemezésbe vagy kiveheti onnan, elutasíthatja, címkét tehet egy mentésre, eltávolíthatja egy ZFS-fa maradék pillanatképeit, és elemeket kereshet a mentési tárhelyen. Elem hozzáadása a webes felületen marad, mert az új elemet a szerver mappái közül kell kiválasztani. A mentési célok, a ZFS-szerverek és a parancsok a címük, a belépési adataik és a titkaik nélkül érkeznek vissza.

Az az eredetit felülíró visszaállítás előbb elmenti az aktuális állapotot: egy konténert, egy VM-et, egy mappakészletet, egy teljes Compose stacket a projektmappájával, egy flash-bővítményt (ekkor a flash mentődik) és egy élő adatbázisba importált adatbázis-mentést (ekkor a konténer mentődik). Ha ez a mentés nem sikerül, semmi nem cserélődik le. A mappába történő visszaállítás, és a mappába mentett adatbázis-mentés is, egy új mappába kerül a **Beállítások, Visszaállítás** alatt beállított visszaállítási mappán belül, és az ablak mást nem kínál.

A **Más források** alatt a **Régi mentési mappából** egy másik példány tárolóját nyitja meg a kulcsával vagy a helyreállítási csomagjával. A hálózati tároló azokkal a belépési adatokkal nyílik meg, amelyeket beírsz. Ezeket csak abban a munkamenetben használja, és soha nem küldi vissza. A szerveren lévő mappa csak a visszaállítási mappán belülről nyílik meg, és minden elem fájlokként érkezik vissza egy ottani új mappába: konténert vagy VM-et nem lehet a telefonról újra létrehozni. Az **Importálás az Appdata.Backup bővítményből** és a **Feladatok a Duplicatiból, a Duplicacyből vagy a Borgból** magán a szerveren történő bejelentkezést kér, mert bárhol olvasnak mappákat a szerveren, vagy mentési célokat és belépési adatokat hoznak létre.

A telefonon nyugtázott vagy várhatóként jelölt anomália megtartja a hozzá tartozó régi mentéseket, amíg valaki be nem jelentkezik a jelszóval, és a lezárt találatok között a **Régi mentések megőrzésének leállítása** lehetőséget nem választja. A kulcsok, a helyreállítási csomag, a kulcsletétek, a beállítások és a mentések törlése továbbra is magán a szerveren történő bejelentkezéshez kötött, és minden más azt válaszolja, hogy ahhoz bejelentkezés kell. A relayen át ugyanez a lista érvényes, jelszó nélküli szerveren is.

Minden telefon, amelyet a csoport beengedett, magától bejelentkezik, és ehhez nincs kapcsoló. A jelszó visszaállítása minden telefont kijelentkeztet, utána a telefonok maguktól újra bejelentkeznek. Ha egy telefont kint akarsz tartani, távolítsd el a Példányok oldalon.

## Tanúsítványok {#certificates}

Egy önaláírt tanúsítványt egyszer, az SHA-256 ujjlenyomata alapján fogadsz el megbízhatóként. Az alkalmazás akkor kérdez rá, amikor először nyitod meg a szerver teljes felületét. Ha a szerver később másikat mutat, az alkalmazás figyelmeztet, és csak azután nyitja meg, hogy az új tanúsítványt is megbízhatónak jelölted.

## A telefon a Példányok oldalon {#instances}

A telefon saját kártyát kap a csoport minden szerverének Példányok oldalán, Android-alkalmazásként megjelölve, és azon a néven, amelyet a telefon az Android beállításaiban visel. Nincs eredménytáblája, mert a telefon megtartja magának a saját mentéseit. Az **Eltávolítás** leveszi az oldalról, és azonnal lezárja a munkamenetét, ahogy az is, ha a részleteiben a **Felügyelet** alatt kikapcsolod az **Ennek a példánynak a lekérdezése** kapcsolót. Az **Eltávolítás** azt a belépést is visszavonja, amelyet a telefon ennek a szervernek a fogadószerveréhez kapott. Az ottani mentései megmaradnak, és amint újra bekapcsolod a telefont, az áttekintéséből be tud jelentkezni a fogadószerverre. Ha csak kikapcsolod a telefont, ez a belépés megmarad. A telefon továbbra is ismeri a szavakat, így újra megjelenik, amikor megnyílik az alkalmazása, de kikapcsolva, és addig nem kap munkamenetet, amíg valaki be nem kapcsolja. Elveszett telefonnál távolítsd el a kártyáját minden szerveren, vagy válaszd minden példánynál a **Csoport elhagyása** lehetőséget, és párosítsd őket újra új szavakkal. A csoport elhagyása az összes telefonjának a fogadószerverekhez kapott belépését is visszavonja.

A 10.0.0 előtt párosított telefon a frissítés utáni első látogatásakor kezdi aláírni a hívásait, és minden szerver megtartja az első kulcsot, amelyet a telefonhoz kap. Ha a telefon offline állapota alatt valaki más, aki ismeri a csoport szavait, előbb ér oda, az a szerver attól kezdve elutasítja a telefont, és az alkalmazás már nem tudja megnyitni a relayen keresztül. A javításhoz jelentkezz be arra a szerverre böngészőből, válaszd a **Kulcs elfelejtése** gombot a telefon kártyáján a Példányok oldalon, majd az **Elfelejtés megerősítése** gombot, és nyisd meg újra az alkalmazást. A szerver a következő híváskor a telefon saját kulcsát veszi át. Ha a telefont újra elutasítják, valaki másnak megvannak a szavak: válaszd minden példánynál a **Csoport elhagyása** lehetőséget, és párosítsd őket újra új szavakkal, mint elveszett telefon esetén.

## Csomópontok {#nodes}

A [csomópontokat](nodes.md) a webes felületen kezeled. Egy párosított telefon munkamenete nem éri el őket, ezért az alkalmazás nem mutat csomópontkártyákat a Példányok oldalon, **Csomópontok** kártyát az áttekintésben és csomóponti szakaszokat a **Biztonsági mentések** alatt, a **Hozzáadás** ablak **Jelmondat megjelenítése** gombja pedig azt feleli, hogy magán a szerveren kell bejelentkezni hozzá. Csomópont hozzáadásához, a mentései helyének módosításához vagy egy eleme visszaállításához nyisd meg a szervert böngészőben, és jelentkezz be a jelszóval.

## Beállítások {#settings}

A fogaskerék megnyitja az alkalmazás beállításait. A tárhely, az ütemezés, a helyreállítási kulcs, a hozzáférés és a példányok mellett ezeket találod ott:

- **Megjelenés:** világos vagy sötét, színek, sarkok, címkék, animációk és még több. A megjelenés csak erre a telefonra vonatkozik, a példányaid maradnak, ahogy vannak. A bezárt értesítéseket is itt hozhatod vissza.
- **Appzár:** az alkalmazás megnyitásakor a képernyőzárat kéri, ha szeretnéd, ujjlenyomattal vagy arccal, és a választott idő után újra.
- **„Mentés most” csempe:** felveszi a csempét a gyorsbeállításokba.
- **Beállítások biztonsági mentése:** fájlba menti a példányaidat és az alkalmazás beállításait, és vissza is hozza őket. Jelszóval az egész fájl titkosított, és a belépési adataidat is tartalmazhatja. Mielőtt bármit lecserélne, az alkalmazás megmutatja, mi van a fájlban. Az **Automatikus mentések** kártya néhány naponta magától ment egy ilyen fájlt, és annyit tart meg, amennyit beállítasz.
- **Infó:** a verzió, **Újdonságok**, az összetevők és egy ZIP-fájlként menthető **Hibajelentés**, ha valami elromlik. Nincs benne jelszó, kulcs vagy jelmondat.

Az alkalmazás a telefonod nyelvén beszél.

## Letöltések és feltöltések {#files}

A párosított telefon munkamenete egyféle fájlt ment: az adatbázis-mentés a telefon Letöltések mappájába töltődik le, ha az alkalmazás a szerver saját címén nyitja meg a szervert. Minden máshoz előbb jelentkezz be jelszóval a szerver saját címén. Így bejelentkezve az exportok, a helyreállítási csomagok és a flash ZIP-ek a telefon Letöltések mappájába kerülnek, ahogy egy böngészőből is, a beállítások importálása pedig a telefon fájlválasztóját nyitja meg. A relayen át nem mentődik fájl.

## Érintőképernyőn {#touch}

Az ujj alatt nincs rámutatás (hover), ezért egy vezérlő elhalványul, amíg nyomva tartod, egy márkalogós gomb pedig a márka színében világít, amíg fel nem emeled az ujjad. Egy gomb hosszú megnyomása lassú koppintásnak számít, és nem nyit hivatkozásmenüt. Ha egy kiszürkített gombra koppintasz, megmutatja, miért szürke, amíg máshová nem koppintasz.

## Inkább böngészőben {#browser}

A Chrome és az Edge a BombVault webes felületét saját ablakban futó alkalmazásként tudja telepíteni, telefonon ugyanúgy, mint számítógépen. Semmi sincs gyorsítótárazva, így egy frissítés azonnal látszik.

## Adatvédelem {#privacy}

Az alkalmazásban nincsenek fiókok, hirdetések és analitika. A háttérben csak a telefon mentéséért fut, ha ezt kérted. Az [adatvédelmi irányelvei](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) felsorolják, mit tárol, és mit hova küld.
