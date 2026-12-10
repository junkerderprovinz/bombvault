# Android-alkalmazás

Az Android-alkalmazás a csoportod összes BombVault-szerverét a telefonodra hozza. A szervereid listájával indul, felette mindegyikük tevékenységnaplójával, ugyanazokkal a sorokkal, amelyeket az Irányítópult mutat, és annak a szervernek a telefonos nézetét nyitja meg, amelyikre koppintasz. Maga az alkalmazás semmit sem ment.

![Az alkalmazás kezdőképernyője: felül az összes szerver tevékenységnaplója, alatta a szerverek listája.](assets/screenshots/android/start-dark.png#only-dark)
![Az alkalmazás kezdőképernyője: felül az összes szerver tevékenységnaplója, alatta a szerverek listája.](assets/screenshots/android/start-light.png#only-light)

## Az alkalmazás beszerzése {#install}

- **Beállítások, Alkalmazások:** az Android-alkalmazás kártyája felkínálja a szerver által futtatott kiadás APK-ját, QR-kóddal, amelyet a telefonról lehet beolvasni, és hivatkozik az F-Droid-listára is.
- **APK:** minden kiadás oldalán ott van a `bombvault-android.apk`, és [ez a hivatkozás](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) mindig a legújabb buildet tölti le. Android 10 vagy újabb kell hozzá, és az Android egyszer megkérdezi, hogy az az alkalmazás, amellyel a fájlt megnyitod, telepíthet-e alkalmazásokat.
- **Google Play:** [A BombVault a Google Playen](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). Ugyanazzal a kulccsal van aláírva, mint az APK, így bármelyik telepíthető a másikra.
- **F-Droid:** [A BombVault az F-Droidon](https://f-droid.org/packages/bombvault.halleluja.design/). Az F-Droid maga fordítja le az alkalmazást a forráskódból, és a saját kulcsával írja alá, ezért egy új kiadás néhány nappal később ér oda. Ha váltanál az F-Droidos alkalmazás és az APK között, előbb távolítsd el a másikat.

Az alkalmazást 9.7.0-s vagy újabb verziójú szerverekkel párosítsd. Egy régebbi verziójú szerver lehet ugyanabban a csoportban, de a telefont sima példányként mutatja, és az alkalmazás csak bejelentkezés után olvassa annak a szervernek a tevékenységét.

## Párosítás QR-kóddal {#pairing}

1. A csoportod bármelyik szerverén nyisd meg a **Beállítások, Párosítás** oldalt, és válaszd a **Jelmondat megjelenítése** lehetőséget. Megjelenik a tizenkét szó, mellettük egy QR-kóddal.
2. Az alkalmazásban koppints a **QR-kód beolvasása** gombra, és irányítsd a telefont a kódra. A szavakat be is illesztheted vagy begépelheted.
3. Mielőtt bármit mentene, az alkalmazás felsorolja a csoport szervereit. A **Mind a(z) N hozzáadása** gomb mindegyiket felveszi.
4. A telefon ezután a csoport szerverein a **Beállítások, Párosítás** alatti **Jóváhagyásra vár** kártyán várakozik. Nyomd meg valamelyiken a **Jóváhagyás** gombot, és az alkalmazás **Csatlakozva** állapotban mutatja a szervereket. A szavak önmagukban egyetlen új eszközt sem engednek be, lásd [Példányok párosítása](offsite-recovery.md#pairing).

Ezután a telefon egy újabb példányként csatlakozik a csoporthoz. Azt, hogy mi fut az egyes szervereken, bejelentkezés nélkül, a csoporton keresztül olvassa: otthon közvetlenül, otthonon kívül a relén át. Magának a csoportnak a működését a [Példányok párosítása](offsite-recovery.md#pairing) írja le.

Az alkalmazás a relén keresztül csatlakozik a csoporthoz, otthon is. Ha a példányod **Nincs relay** beállításon van, a kód beolvasása előtt válassz egyet a **Beállítások, Párosítás** oldalon.

## Otthonról távol {#away}

Az alkalmazás először a szerver saját címén próbálkozik. Ha az nem válaszol, például mobilhálózaton, a szerver felületét a csoport relayén keresztül nyitja meg. A csoport olyan szervere, amelynek címét az alkalmazás még nem ismeri, ugyanígy nyílik meg. Ha sem a cím, sem a relay nem válaszol, a kezdőképernyő ezt a szerver kártyáján jelzi.

A relayen át az oldal azt éri el, amit egy párosított telefon otthon, ahogy lent le van írva. A jelszavas bejelentkezés és a fájlmentés csak a szerver saját címén működik. A folyamatjelzők kétmásodpercenként frissülnek folyamatos helyett. A felület fájljai az első látogatás után a telefonon maradnak, így a későbbi látogatások gyorsabban töltenek be. A 10.0.0-nál régebbi szerver csak a saját címén nyílik meg.

Az alkalmazás csak akkor fogad el választ, ha a szerver azt azzal a kulccsal írta alá, amelyet az alkalmazás a szerverrel való első találkozáskor rögzített. Ha a szerver később más kulccsal válaszol, a kezdőképernyő az új kulcs ujjlenyomatát mutatja, és az oldal csak azután nyílik meg, hogy megbízhatónak jelölted.

## Szerverváltás {#switch}

Ha egy szerver meg van nyitva, az áttekintése tetején a szerver neve áll, előtte egy vissza nyíllal. A nyíl az alkalmazás áttekintéséhez, a kezdőképernyőre visz, amely felsorolja az összes szervert, amelyet az alkalmazás ismer, az állapotukkal: **Csatlakozva**, **Nincs csatlakozva**, **Bejelentkezés szükséges** vagy **Tanúsítvány ellenőrzése**. A csoport olyan szervere, amely nem válaszol, **Inaktív**, szürkén, azzal együtt, hogy a csoport mikor látta utoljára, az pedig, amelyről az alkalmazás még nem hallott, **Ellenőrzés** állapotot mutat. Az alkalmazás minden csatlakozáskor beolvassa a csoport listáját az egyik példányától, így olyan példány is szerepel a listán, amellyel a relayen át soha nem találkozott, például egy olyan, amely ki volt kapcsolva, amikor a telefon csatlakozott a csoporthoz. Ott koppints egy másikra a megnyitásához, otthon közvetlenül, egyébként a relayen át.

## Bejelentkezve a párosított telefonon {#sign-in}

A csoportoddal párosított telefon a csoport minden szerverét eleve bejelentkezve nyitja meg. Mielőtt betöltene egy oldalt, a csoporton át munkamenetet kér az adott szervertől, és a szerver csak olyan tagnak ad ilyet, amely telefon.

A párosított telefon nem kap meg mindent, amit egy jelszó megad. A munkamenete az alkalmazás által mutatott dolgok rögzített listáját éri el: az áttekintést, a futásokat és a tevékenységnaplót, a megtekinthető mentéseket, az indítást, az ellenőrzést és a visszaállítást, az anomáliákat, a frissítéskeresést és a Példányok oldalt megtekintésre, a tagjai fogadott tárolói és lehívási forrásai nélkül. A mentések és az elemek oldalán ezenfelül felvehet egy elemet az ütemezésbe vagy kiveheti onnan, elutasíthatja, címkét tehet egy mentésre, eltávolíthatja egy ZFS-fa maradék pillanatképeit, és elemeket kereshet a mentési tárhelyen. Elem hozzáadása a webes felületen marad, mert az új elemet a szerver mappái közül kell kiválasztani. A mentési célok, a ZFS-szerverek és a parancsok a címük, a belépési adataik és a titkaik nélkül érkeznek vissza.

Az az eredetit felülíró visszaállítás előbb elmenti az aktuális állapotot: egy konténert, egy VM-et, egy mappakészletet, egy teljes Compose stacket a projektmappájával, egy flash-bővítményt (ekkor a flash mentődik) és egy élő adatbázisba importált adatbázis-mentést (ekkor a konténer mentődik). Ha ez a mentés nem sikerül, semmi nem cserélődik le. A mappába történő visszaállítás, és a mappába mentett adatbázis-mentés is, egy új mappába kerül a **Beállítások, Visszaállítás** alatt beállított visszaállítási mappán belül, és az ablak mást nem kínál.

A **Más források** alatt a **Régi mentési mappából** egy másik példány tárolóját nyitja meg a kulcsával vagy a helyreállítási csomagjával. A hálózati tároló azokkal a belépési adatokkal nyílik meg, amelyeket beírsz. Ezeket csak abban a munkamenetben használja, és soha nem küldi vissza. A szerveren lévő mappa csak a visszaállítási mappán belülről nyílik meg, és minden elem fájlokként érkezik vissza egy ottani új mappába: konténert vagy VM-et nem lehet a telefonról újra létrehozni. Az **Importálás az Appdata.Backup bővítményből** és a **Feladatok a Duplicatiból, a Duplicacyből vagy a Borgból** magán a szerveren történő bejelentkezést kér, mert bárhol olvasnak mappákat a szerveren, vagy mentési célokat és belépési adatokat hoznak létre.

A telefonon nyugtázott vagy várhatóként jelölt anomália megtartja a hozzá tartozó régi mentéseket, amíg valaki be nem jelentkezik a jelszóval, és a lezárt találatok között a **Régi mentések megőrzésének leállítása** lehetőséget nem választja. A kulcsok, a helyreállítási csomag, a kulcsletétek, a beállítások és a mentések törlése továbbra is magán a szerveren történő bejelentkezéshez kötött, és minden más azt válaszolja, hogy ahhoz bejelentkezés kell. A relayen át ugyanez a lista érvényes, jelszó nélküli szerveren is.

Minden telefon, amelyet a csoport beengedett, magától bejelentkezik, és ehhez nincs kapcsoló. A jelszó visszaállítása minden telefont kijelentkeztet, utána a telefonok maguktól újra bejelentkeznek. Ha egy telefont kint akarsz tartani, távolítsd el a Példányok oldalon.

## Tanúsítványok {#certificates}

Egy önaláírt tanúsítványt egyszer, az SHA-256 ujjlenyomata alapján fogadsz el megbízhatóként. Ha a szerver később másikat mutat, az alkalmazás figyelmeztet, és csak azután nyitja meg, hogy az új tanúsítványt is megbízhatónak jelölted.

## A telefon a Példányok oldalon {#instances}

A telefon saját kártyát kap a csoport minden szerverének Példányok oldalán, Android-alkalmazásként megjelölve, és azon a néven, amelyet a telefonnak adtál. Nincs eredménytáblája, mert semmit sem ment. Az **Eltávolítás** leveszi az oldalról, és azonnal lezárja a munkamenetét, ahogy az is, ha a részleteiben a **Felügyelet** alatt kikapcsolod az **Ennek a példánynak a lekérdezése** kapcsolót. A telefon továbbra is ismeri a szavakat, így újra megjelenik, amikor megnyílik az alkalmazása, de kikapcsolva, és addig nem kap munkamenetet, amíg valaki be nem kapcsolja. Elveszett telefonnál távolítsd el a kártyáját minden szerveren, vagy válaszd minden példánynál a **Csoport elhagyása** lehetőséget, és párosítsd őket újra új szavakkal.

A 10.0.0 előtt párosított telefon a frissítés utáni első látogatásakor kezdi aláírni a hívásait, és minden szerver megtartja az első kulcsot, amelyet a telefonhoz kap. Ha a telefon offline állapota alatt valaki más, aki ismeri a csoport szavait, előbb ér oda, az a szerver attól kezdve elutasítja a telefont, és az alkalmazás már nem tudja megnyitni a relayen keresztül. A javításhoz jelentkezz be arra a szerverre böngészőből, válaszd a **Kulcs elfelejtése** gombot a telefon kártyáján a Példányok oldalon, majd az **Elfelejtés megerősítése** gombot, és nyisd meg újra az alkalmazást. A szerver a következő híváskor a telefon saját kulcsát veszi át. Ha a telefont újra elutasítják, valaki másnak megvannak a szavak: válaszd minden példánynál a **Csoport elhagyása** lehetőséget, és párosítsd őket újra új szavakkal, mint elveszett telefon esetén.

## Csomópontok {#nodes}

A [csomópontokat](nodes.md) a webes felületen kezeled. Egy párosított telefon munkamenete nem éri el őket, ezért az alkalmazás nem mutat csomópontkártyákat a Példányok oldalon, **Csomópontok** kártyát az áttekintésben és csomóponti szakaszokat a **Biztonsági mentések** alatt, a **Hozzáadás** ablak **Jelmondat megjelenítése** gombja pedig azt feleli, hogy magán a szerveren kell bejelentkezni hozzá. Csomópont hozzáadásához, a mentései helyének módosításához vagy egy eleme visszaállításához nyisd meg a szervert böngészőben, és jelentkezz be a jelszóval.

## Beállítások {#settings}

A plusz melletti fogaskerék nyitja meg az alkalmazás beállításait:

- a nyelv, és az a név, amellyel a telefon a Példányok oldalon megjelenik (üresen hagyva a telefon típusa),
- a megjelenés, amely a lista első szerverét követi, amíg sajátot nem állítasz be, valamint az animációk, amelyeknek külön beállításuk van,
- a Verzió kártya, amely megnevezi a boltot, ahonnan a frissítések érkeznek (Google Play, F-Droid vagy GitHub Releases), és az **Újdonságok** alatt megnyitja ennek a verziónak a jegyzeteit, valamint az Összetevők kártya,
- egy másolható jelentés, ha hibát jelentesz. Nincs benne cím, név vagy jelmondat,
- a Névjegy kártya az adatvédelmi irányelvekkel,
- a **Minden szerver eltávolítása**, amely minden szervert eltávolít az alkalmazásból, és kilép a csoportból. Minden szerver, amelyet a telefon még elér, leveszi a telefont a Példányok oldaláról.

## Letöltések és feltöltések {#files}

A párosított telefon munkamenete egyféle fájlt ment: az adatbázis-mentés a telefon Letöltések mappájába töltődik le, ha az alkalmazás a szerver saját címén nyitja meg a szervert. Minden máshoz előbb jelentkezz be jelszóval a szerver saját címén. Így bejelentkezve az exportok, a helyreállítási csomagok és a flash ZIP-ek a telefon Letöltések mappájába kerülnek, ahogy egy böngészőből is, a beállítások importálása pedig a telefon fájlválasztóját nyitja meg. A relayen át nem mentődik fájl.

## Érintőképernyőn {#touch}

Az ujj alatt nincs rámutatás (hover), ezért egy vezérlő elhalványul, amíg nyomva tartod, egy márkalogós gomb pedig a márka színében világít, amíg fel nem emeled az ujjad. Egy gomb hosszú megnyomása lassú koppintásnak számít, és nem nyit hivatkozásmenüt. Ha egy kiszürkített gombra koppintasz, megmutatja, miért szürke, amíg máshová nem koppintasz.

## Inkább böngészőben {#browser}

A Chrome és az Edge a BombVault webes felületét saját ablakban futó alkalmazásként tudja telepíteni, telefonon ugyanúgy, mint számítógépen. Semmi sincs gyorsítótárazva, így egy frissítés azonnal látszik.

## Adatvédelem {#privacy}

Az alkalmazásban nincsenek fiókok, hirdetések és analitika, és semmit sem futtat a háttérben. Az [adatvédelmi irányelvei](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) felsorolják, mit tárol, és mit hova küld.
