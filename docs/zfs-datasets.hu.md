# ZFS-adatkészletek

A ZFS-adatkészletek a **Biztonsági mentések** lista elemei, a konténerekhez és a VM-ekhez hasonlóan. Egy elem egy adatkészlet az alatta lévő összes adatkészlettel együtt. Minden mentéshez a BombVault egyetlen ZFS-pillanatképet készít a teljes fáról, így a benne lévő összes adatkészlet ugyanabban a pillanatban kerül rögzítésre. Ezután ebből a pillanatképből beolvassa az egyes adatkészletek fájljait, a resticcel ugyanúgy tárolja őket, mint egy mappát, majd rögtön eltávolítja a pillanatképet. A mentések deduplikáltak, mindegyik böngészhető, és egyes fájlok is visszaállíthatók.

A mentés soha nem küld adatfolyamot a restic felé, és soha nem görget vissza adatkészletet. A BombVault csak olyan pillanatképeket töröl, amelyeket maga hozott létre. A nem kötelező [replika](#replica) az egyetlen hely, amely `zfs send`-et használ: az adatkészleteket egy második ZFS-kiszolgálóra másolja, és nem nyúl a mentéshez.

## Követelmények {#requirements}

- **Az SSH-kapcsolat ehhez a kiszolgálóhoz.** A ZFS-adatkészletek ugyanazt a kulcsot, gazdát és felhasználót használják, mint a VM-mentések. Ha a VM-mentések már működnek, ez is működik. Egyébként kövesd a [VM-mentés SSH-n keresztül útmutatót](vm-backup-ssh-setup.md). A sablon mezői: **Host SSH: Address**, **Host SSH: Port** és **Host SSH: User**.
- **A `zfs` parancs azon a gazdán.** Az Unraid 6.12 és újabb, valamint a TrueNAS SCALE tartalmazza.
- **A Host Data `/mnt`-ként leképezve, Read/Write - Slave Access Mode-dal.** Ez a sablon alapértéke. Egy adatkészlet pillanatképe csak a BombVault indulása után jelenik meg az adatkészlet `.zfs/snapshot` mappájában, ezért a konténernek meg kell kapnia a gazda által később létrehozott csatolásokat.
- **Az adatkészletek a `/mnt` alá csatolva.** Unraidon a poolok a `/mnt/<pool>` alatt vannak, így ez már teljesül.

Kapcsold be a szakaszt a **Beállítások, Általános** alatt (ZFS-adatkészletek). A Biztonsági mentések oldalon a **Több** alatti **ZFS-kapcsolat ehhez a kiszolgálóhoz** ezután megnyitja a **Kapcsolat ezzel a kiszolgálóval** nézetet. Ez teszteli az SSH-kapcsolatot, megnevezi a felhasználót és a gazdát, amelyhez kapcsolódik, és megmondja, mi hiányzik, ha valami hiányzik. Ha a kapcsolat nem működik, a Biztonsági mentések lista ezt a **Kapcsolat megtekintése** gombbal jelzi, az Áttekintés **Hosztintegráció** kártyája pedig ugyanazt az eredményt mutatja.

## Elemek és gyermek-adatkészletek {#items-and-children}

Válaszd a Biztonsági mentések oldalon a **Hozzáadás** gombot, majd az **Egy ZFS adatkészlet** lehetőséget. A lista a kiszolgálóról jön. Válaszd ki azt az adatkészletet, amely a menteni kívánt rész legtetején van, például `cache/appdata`, és az elem lefedi azt és az alatta lévő összes adatkészletet.

- **Az új gyermek-adatkészletek maguktól csatlakoznak.** Az elem alatt később létrehozott adatkészletet a következő futás menti, és azt újként jelzi. Az első mentés egyszer teljes egészében beolvassa. Utána csak a változások kerülnek beolvasásra.
- **Egyes gyermekeket kihagyhatsz.** Kapcsolj ki egyet az elem Beállítások lapján, és az alatta lévő mindennel együtt kimarad. Egy kihagyott gyermek, amely már nem létezik a kiszolgálón, ilyenként jelölődik, és eltávolítható a listából.
- **Az olvashatatlan gyermekek kimaradnak, de soha nem csendben.** A futás felsorolja őket, az elem mutatja, hány maradt ki, és az Áttekintés **Nincs mentve** kártyája mindegyiket védtelennek számolja. A futás ettől még minden mást ment, és egy kihagyott gyermek miatt nem hiúsul meg. Az okok az [okkódok táblázatában](#reason-codes) vannak: nem csatolt adatkészlet, `canmount=off`, `legacy` vagy hiányzó csatolási pont, be nem töltött titkosítási kulcs, kikapcsolt pillanatkép-hozzáférés vagy olyan csatolási pont, amelyet a BombVault nem lát.
- **Egy kihagyott adatkészlet nem viszi magával a gyermekeit.** Egy `canmount=off` adatkészlet, amely csak más adatkészleteket tartalmaz, kimarad ("csak szerkezet"-ként jelenik meg), a csatolt gyermekei pedig mentésre kerülnek. Egy titkosított adatkészlet, amelynek kulcsa nincs betöltve, a kulcsát megosztó gyermekekkel együtt marad ki.
- **A VM-lemezként vagy rendszeradatként szolgáló gyermekek kikapcsolva indulnak** a hozzáadási párbeszédablakban, az okkal a kapcsoló mellett. Egy teljes pool hozzáadásához meg kell erősíteni egy párbeszédablakot, amely felsorolja, mit tartalmaz.

### Kötetek {#volumes}

Egy kötet (zvol) fájlok helyett virtuális lemezt tartalmaz, és egy ZFS-elem soha nem ment ilyet.

- Egy VM által használt kötetet az adott VM-mel együtt mentünk.
- Egy kötetet, amelyet egyetlen VM sem használ (iSCSI extent, leválasztott lemez), **a BombVault nem ment**. A hozzáadási ablak és a Biztonsági mentések oldal megszámolja ezeket a köteteket, és ezt jelzi is. Egy későbbi verzió menteni fogja őket.

Egy elem fájában lévő kötetek minden futáskor kimaradnak, és meg vannak nevezve.

### A Docker tárolója {#docker-storage}

A Docker ZFS-tárolóillesztőjével minden képréteg egy `legacy` csatolási pontú adatkészlet. A hozzáadási párbeszédablak ezeket szülőnként egy sorba vonja össze. Egy olyan fa, amelyben 20-nál több ilyen adatkészlet van, nem lehet elem: amíg létezik róla pillanatkép, a Docker nem tud képrétegeket eltávolítani. Helyette az alatta lévő adatkészleteket add hozzá, például `appdata`.

### Az elemek soha nem fedik egymást {#overlap}

Egy adatkészlet csak egy elemhez tartozhat. A BombVault elutasít egy új elemet, amely egy meglévőn belül van, vagy amely tartalmazna egyet. Ha több gyermekelemet egy szülőelembe szeretnél összevonni, előbb töröld a gyermekelemeket úgy, hogy megtartod a mentéseiket, majd add hozzá a szülőt. Minden adatkészlet a saját neve alatt őrzi az előzményeit, így a következő mentés ott folytatja, ahol a régi elemek abbahagyták, és nem olvas be mindent újra.

## Konténerek leállítása és parancsok a pillanatkép körül {#consistency}

Egy futó adatbázisról készült pillanatkép olyan, mint egy hirtelen áramszünet: az adatbázis általában helyreáll, de ezt meg kell tennie. Minden elem két dolgot tehet ez ellen, és mindkettő csak a pillanatkép pillanatára vonatkozik, nem az egész mentésre.

- **Állítsd le ezeket a konténereket a pillanatképhez.** A BombVault leállítja a felsorolt konténereket, elkészíti a pillanatképet, és azonnal újraindítja őket. Az azonos függőségi szintű konténerek párhuzamosan állnak le, előbb a függők, így az egész ablak általában néhány másodperc. A futás megmutatja, mennyi volt. A mentés ezután a befagyasztott pillanatképet olvassa, miközben az alkalmazások már újra futnak. Csak a futó konténerek állnak le.
- **Egy parancs a pillanatkép előtt és után.** Egy általad választott konténerben fut, például hogy közvetlenül a pillanatkép előtt kiírjon egy adatbázist az adatkészletbe, anélkül hogy bármit leállítana. Ha a pillanatkép előtti parancs sikertelen, a mentés meghiúsul, és nem készül pillanatkép. A pillanatkép utáni sikertelen parancs megjelenik a futásnál, de nem hiúsítja meg a mentést.

Mi történik, ha valami rosszul sül el:

- Ha egy konténert nem lehet leállítani, a BombVault elindítja azokat, amelyeket már leállított, és a mentés a konténer nevével meghiúsul. Soha nem tér vissza futó alkalmazások pillanatképére.
- A leállítás megvárja, amíg egy folyamatban lévő konténermentés befejeződik (kézi futásnál legfeljebb 30 percig, ütemezettnél a mentés időkorlátjáig), így a kettő soha nem állítja le és indítja el ugyanazt a konténert egyszerre.
- Mielőtt az első konténer leállna, a BombVault feljegyzi, melyeket állítja le. Ha a BombVaultot az ablakon belül leállítják, a következő indításakor újraindítja ezeket a konténereket, értesítést küld, és az elem piros megjegyzést mutat minden olyan konténernél, amelyet nem tudott elindítani.

Az automatikus [adatbázis-kiírások](backups.md#database-dumps) egy konténer saját mentésével futnak, nem egy ZFS-elemmel. Az az adatbázis, amelynek konténerét csak az adatkészletén keresztül mentik, nem kap kiírást, ezért adj neki itt egy parancsot.

Egy konténer egyszerre lehet ezen a listán, és konténerként is menthető. Az adatai ilyenkor kétszer tárolódnak, két tárolóban, és a teljes mentés kétszer állítja le. Az elem jelzi ezt.

## Visszaállítás {#restore}

Nyisd meg az elemet, és válaszd a **Visszaállítás** gombot, vagy válaszd ki a **Visszaállítás** oldalon. A visszaállítási ablak a mentést kéri, majd az **Adatkészlet** értékét. Alapértelmezés szerint ez az elem legfelső adatkészlete. A **Mit** alatt mindent visszaállíthatsz, vagy csak a kiválasztott fájlokat és mappákat. A **Hová** a következőket kínálja:

- **Visszaállítás az adatkészletbe.** A mentés fájljai az adatkészlet csatolási pontjába íródnak. Az azonos nevű fájlok felülíródnak, a többiek maradnak. Az adatkészletet soha nem görgetjük vissza és nem cseréljük le. A BombVault ellenőrzi, hogy az adatkészlet csatolva, látható és írható, egyszer a kezdés előtt, és újra közvetlenül az írás előtt. Ahol egy gyermek-adatkészlet van benne csatolva, oda semmi nem íródik: a gyermek megtartja fájljait, tulajdonosát és jogosultságait, és a saját mentéséből áll vissza.
- **Egy mappába.** Válassz egy mappát a `/mnt` alatt. A BombVault ellenőrzi, hogy a mappa csatolt poolon vagy megosztáson van-e, és van-e elég szabad hely. Ez SSH-kapcsolat nélkül és már nem létező adatkészleteknél is működik.
- **Új adatkészletbe.** Adj meg egy adatkészletet, amely még nem létezik. Az ablak a `<dataset>-restored` nevet javasolja. A BombVault létrehozza a mentésben tárolt ZFS-tulajdonságokkal, és abba állít vissza, lásd: [Visszaállítás új adatkészletként](#new-dataset).

Ha adatkészletként az **Ennek a biztonsági mentésnek az összes adatkészlete** lehetőséget választod, a fa minden adatkészlete a kiválasztott mappa saját almappájába kerül. A mentésben kihagyott adatkészletek meg vannak nevezve. Egy másik BombVault tárolójából való visszaállításhoz használd a Visszaállítás oldalon a **Régi mentési mappából** lehetőséget. Az mindig mappába állít vissza: egy mentés összes adatkészletét, mindegyiket saját almappába, vagy a fa egy adatkészletét, egészben vagy kiválasztott fájlokat.

Az elem leállítandó konténereinek listáját az adatkészletbe történő visszaállításnál is felajánlja. Ezek a konténerek az egész visszaállítás alatt leállítva maradnak, a konténermentések addig várnak.

### A biztonsági pillanatkép {#safety-snapshot}

Mielőtt írna egy adatkészletbe, a BombVault ZFS-pillanatképet készít csak arról az adatkészletről `bombvault-prerestore-<idő>` néven. Az **Előbb ZFS pillanatkép a mostani állapotról** alapértelmezés szerint be van kapcsolva. Kikapcsolásához második megerősítés kell. Ha a pillanatkép nem készíthető el, semmi nem áll vissza.

A BombVault soha nem töröl magától biztonsági pillanatképet. Az elem felsorolja őket korukkal és méretükkel, mindegyiket **Törlés** művelettel, és figyelmeztet, ha a legrégebbi 30 napnál idősebb, mert törölt és módosított adatokat tart a poolban.

Ha egy visszaállítás után vissza szeretnél lépni, másolj egyes fájlokat az adatkészletben lévő `.zfs/snapshot/bombvault-prerestore-<idő>` mappából. A `zfs rollback <dataset>@bombvault-prerestore-<idő>` csak addig működik, amíg ez az adatkészlet legújabb pillanatképe. A `zfs rollback -r` minden újabb pillanatképet töröl, az automatikusakat is.

### Visszaállítás új adatkészletként {#new-dataset}

A BombVault minden mentéssel eltárolja minden adatkészlet helyben beállított ZFS-tulajdonságait: compression, recordsize, quota, reservation, atime, xattr, acltype, casesensitivity és a saját felhasználói tulajdonságaid. Az örökölt és csak olvasható értékek kimaradnak, mert maguktól visszajönnek. Azokban a mentésekben, amelyek még azelőtt készültek, hogy a BombVault tárolta volna őket, nincsenek ilyenek.

- **Új adatkészletbe** a `zfs create` parancsot futtatja minden tárolt tulajdonsággal. A casesensitivity, a normalization és az utf8only csak így állítható be. A kvótákat és foglalásokat csak a fájlok után állítja be, hogy ne utasíthassák el azokat. A csatolási pont kimarad, hogy a másolat ne ütközzön az eredetivel, és ugyanígy a `canmount`, a `readonly` és a titkosítás is, hogy a visszaállítás írni tudjon. Egy titkosított alatti új adatkészlet átveszi annak titkosítását. A fölötte lévő adatkészletnek léteznie kell. Ha a létrehozás után valami hibára fut, az új adatkészlet a szerveren marad, mert a BombVault soha nem töröl adatkészletet.
- **Visszaállítás az adatkészletbe** a visszaállítás mellett mutatja a tárolt tulajdonságokat. Az **Ezeket a tulajdonságokat is beállítja** beállítja azokat, amelyeket egy meglévő adatkészlet még elfogad, mielőtt bármilyen fájl íródna. A kvótákat és foglalásokat csak a fájlok után állítja be, hogy ne utasíthassák el azokat. E kapcsoló nélkül az adatkészlet megtartja a beállításait.

## Mi van a mentésben {#contents}

A mentésben: minden mentett adatkészlet fájljai és mappái, tulajdonossal, jogosultságokkal, időbélyegekkel és kiterjesztett attribútumokkal, ahogy a restic tárolja őket, valamint minden adatkészlet helyben beállított ZFS-tulajdonságai.

Nincs a mentésben:

- az egyes adatkészletek legfelső mappájának saját tulajdonosa és jogosultságai (minden alatta lévő benne van). Az adatkészletbe történő visszaállítás a meglévő legfelső mappát változatlanul hagyja, a mappába történő visszaállítás `0755` jogosultsággal hozza létre,
- a meglévő ZFS-pillanatképek,
- a kihagyott vagy kizárt gyermekek,
- a kötetek.

Új poolra való visszaállításhoz hozd létre a poolt, és minden adatkészletet állíts vissza egy új adatkészletbe. Azt még nem ellenőriztük, hogy az NFSv4 ACL-ek, ahogy a TrueNAS használja őket SMB-adatkészleteken, úgy jönnek-e vissza, ahogy várod, ezért próbálj ki egy visszaállítást a saját adataidon, mielőtt rájuk hagyatkozol.

## Titkosított adatkészletek {#encryption}

Egy titkosított adatkészletet csak akkor ment, amíg a kulcsa be van töltve. Egyébként figyelmeztetéssel kimarad. Töltsd be a kulcsot a `zfs load-key` paranccsal, és csatold az adatkészletet. A BombVault visszafejtve olvassa az adatokat, és a restic tárolójában tárolja őket, amely titkosított. Ha kikapcsoltad a titkosítást a BombVaultban, az a tároló nem titkosított.

## Replika {#replica}

A replika egy elem adatkészleteinek másolata egy második ZFS-kiszolgálón. A BombVault a `zfs send` és a `zfs receive` segítségével tartja naprakészen. Az első futás mindent elküld, utána csak a megváltozott blokkok utaznak. A másik kiszolgálón a másolatot azonnal csatolhatod.

A replika soha nem helyettesíti a mentést. A régebbi verziók, az egyes fájlok és az ellenőrzés továbbra is a mentésekből származnak, a replika pedig csak annyi pillanatképet tart meg, amennyit beállítasz. Egy naprakész replika telephelyen kívüli másolatnak számít, de mentésnek nem.

A replika nem vár a mentésre. A **Minden mentés után** az elem mentési futása utánt jelenti, akár sikerült az a futás, akár hibázott, akár nem volt mit tennie. Ha a ZFS-szakaszban nincs bekapcsolva mentési cél, és az elemnek nincs saját tárolója, az elem mentési futása csak a replikát küldi el, és a Replika kártya ezt a **Mikor** melletti buborékban jelzi. A Biztonsági mentések lista, az elem fejléce és a futási előzmények mutatják a replikát: **Replikálás folyamatban**, amíg fut, és **Replikálva** az idővel, ha kész.

A Replika kártyán a **Csak replika, mentés nélkül** azt eredményezi, hogy az egész ZFS-szakasz replikákat küld, és nem készít mentéseket. A saját mappa és a telephelyen kívüli mentési célok megtartják a kapcsolóikat, így kikapcsolás után a szakasz újra oda ment, és minden ZFS-elem kártyája a szakasz kapcsolóját a tényleges állása szerint mutatja. Egy ilyen elem mentés helyett az első replikájára vár, a **Biztonsági mentés most** nála **Replikálás most** néven jelenik meg, és a pillanatkép körül leállnak a konténerei és lefutnak a parancsai, mint egy mentésnél. A replikái beleszámítanak a néhány naponkénti ütemezésbe, a késési riasztásba és a lefedettségbe.

Kapcsold be az elem Beállítások lapján a **Replika** kártyán. A kártya felsorolja az összes adatkészletet és kötetet az állapotukkal, a **Replikálás most** pedig elindít egy futást. A replikafutásnak saját zárja van, így egy hosszú első átvitel soha nem tartja fel a mentéseket.

| Mező | Mit állít be |
|---|---|
| **Ide replikál** | A cél: egy ZFS-kiszolgáló (**SSH-n keresztül** jelölve) vagy egy **párosított példány**. A **ZFS-kiszolgáló hozzáadása** újat állít be. |
| **Mikor** | **Minden mentés után**, vagyis az elem mentési futása után, vagy **Saját terv**. |
| **Megőrzés a célon** | Hány pillanatkép marad a ZFS-kiszolgálón: **Rövid**, **Kiegyensúlyozott**, **Hosszú** vagy **Saját értékek**. Egy párosított példány ezt maga dönti el. |
| **Megőrzés ezen a kiszolgálón** | A legújabb replika-pillanatképek közül hány marad ezen a kiszolgálón is. A 0 vagy az 1 csak a legutóbbit tartja meg. |
| **Csak replika, mentés nélkül** | Az egész ZFS-szakasz replikákat küld, és nem készít mentéseket. |

![Egy ZFS-elem Replika kártyája.](assets/screenshots/zfs/replica-dark.png#only-dark)
![Egy ZFS-elem Replika kártyája.](assets/screenshots/zfs/replica-light.png#only-light)

Az **Összes replikálása most**, amely a mentési műveletek mellett áll, ha a Biztonsági mentések oldalon a ZFS csempe van kiválasztva, egymás után elküldi minden ZFS-elem replikáját. A köteget a kiszolgáló futtatja, így akkor is halad, ha elhagyod az oldalt, és az az elem, amely nem tud replikálni, név szerint megjelenik és kimarad.

### Küldés ZFS-kiszolgálóra {#replica-push}

Bármely gép fogadhat, amelyen van ZFS és SSH, például egy második Unraid vagy egy TrueNAS. A BombVaultnak nem kell ott futnia.

1. A **Példányok** oldalon válaszd a **Hozzáadás** gombot, jelöld ki a **ZFS-szerver** lehetőséget, és válaszd a **Tovább** gombot. Vagy válaszd a **ZFS-kiszolgáló hozzáadása** gombot az elem **Replika** kártyáján.
2. Add meg a címet, a felhasználót és a portot. A párbeszédablak megmutatja a BombVault nyilvános kulcsát. Add hozzá a felhasználó `~/.ssh/authorized_keys` fájljához a kiszolgálón. Unraidon ez a **Users, root, SSH keys** alatt van. A **Display Settings** beállításától függően a Users a fejléc menüjében vagy a Settings alatt található. TrueNAS-on a felhasználót a **Credentials, Users** alatt szerkeszd. Ez a replika kulcsa. Más, mint a VM-ek és a gazdagép SSH-kapcsolatának kulcsa, ezért akkor is add hozzá, ha az már engedélyezett.
3. Teszteld a kapcsolatot. A párbeszédablak ezután felsorolja a kiszolgáló poolait. Válassz egyet, és add meg a gyökeret, amelynek alapértéke `<pool>/bombvault-replica`.
4. Válaszd ki az új kiszolgálót az elem **Replika** kártyáján. A kiszolgálónak ezután saját kártyája van a Példányok oldalon, és a **Megnyitás** az oldalára visz.

Rootként semmi más nem kell. Saját felhasználónak ezekre a jogosultságokra van szüksége a cél poolján, amelyeket a párbeszédablak szintén megmutat:

```
zfs allow <user> receive,create,mount,rollback,destroy,userprop,readonly,canmount <pool>
```

A forráson ugyanilyen felhasználónak ezekre van szüksége az elem legfelső adatkészletén:

```
zfs allow <user> send,snapshot,hold,release,bookmark,destroy,mount <dataset>
```

Ebben az irányban az elemet tároló BombVault olyan kulcsot is tárol, amellyel írni lehet a kiszolgálón.

A BombVault az első kapcsolódáskor elmenti a kiszolgáló által mutatott gazdagépkulcsot, és később minden mást elutasít. Ha a kiszolgálót újratelepítették, nyomd meg a kiszolgáló oldalán a **Gazdagépkulcs elfelejtése** gombot, és a következő kapcsolat elmenti az új kulcsot.

Ha ennek a kiszolgálónak a gazdája maga is eléri a ZFS-kiszolgálót, a `zfs send` kimenetét közvetlenül a saját ssh-jába vezeti a kiszolgáló felé, a replika kulcsával és az elmentett gazdakulccsal, így az adatfolyam nem halad át a BombVaulton. Egyébként az adatfolyam a BombVaulton át megy.

### Küldés párosított példányra {#replica-receive}

Egy párosított BombVault maga is fogadhatja a replikát. Senki nem kap SSH-hozzáférést a másik gazdához, és egyetlen kulcs sem kerül egy `authorized_keys` fájlba.

1. Az elem **Replika** kártyáján válaszd célnak a párosított példányt, vagy kapcsold be a **ZFS-kiszolgáló** szerepet annak a példánynak a kártyáján a Példányok oldalon, és válaszd ki ott a ZFS-elemeket. A kártya **Jóváhagyásra vár** állapotot mutat, amíg a példány nem válaszol.
2. A fogadó példányon nyisd meg a **Példányok** oldalt. A kérés jelvényként jelenik meg a küldő példány kártyáján, és a **Részletek** felsorolja. Válaszd ki a poolt és a gyökeret azon a kiszolgálón, és hogy hány pillanatkép maradjon, majd nyomd meg az **Engedélyezés** vagy az **Elutasítás** gombot.
3. Az **Engedélyezés** után a forrás a saját ütemezése szerint küld, mint bármelyik másik célra.

A fogadó példány csak azt fogadja el, amit a jóváhagyás lefed: az elem adatkészleteit, a saját gyökerébe. Maga futtatja a `zfs receive` parancsot, és a forrásnak nincs módja arra, hogy ott bármit töröljön vagy visszagörgessen. A másolat így akkor is túléli, ha valaki átvette a forrás feletti irányítást. A fogadó példány a saját megőrzését alkalmazza. A forrás csak javasol egy szabályt, amikor kéri a küldést. Egy ilyen forrás továbbra is küldhet új pillanatképeket, és ezek idővel a szabály szerint kiszorítják a régebbieket, mint bármely más pillanatkép. Az a pillanatkép, amelynek a neve a fogadó példány órájánál későbbi dátumot visel, addig nem számít bele a szabályba, amíg az az idő el nem jön.

A fogadó példányon a **Hozzáférés visszavonása** bármikor megszünteti a jóváhagyást, és értesíti a forrást, amely ekkor jelzi, hogy a jóváhagyást visszavonták, és leáll. Amit a fogadó példány már tart, az ott marad. Az elutasított kérés elutasított marad. További adatkészletek, vagy egy visszavonás utáni kérés újra jóváhagyást kérnek.

A fogadó példánynak HTTPS-en kell válaszolnia. Sima http-címre a forrás semmit nem küld, mert a token és az adatok titkosítatlanul mennének át a hálózaton. Minden átvitel ráadásul szabadon hagyja a fogadó pool egytizedét, és leáll, mielőtt hozzányúlna, így egyetlen forrás sem töltheti meg a fogadó kiszolgáló poolját.

### Hová kerülnek az adatok {#replica-target}

Minden adatkészlet ide kerül: `<root>/<server>/<pool>/<path>`. A kiszolgálómappa a forráspéldány neve, amely az első átvitelkor rögzül, így két azonos poolnevű kiszolgáló soha nem kerül egymás útjába. Például egy `tower` nevű kiszolgáló `cache/appdata` adatkészlete a `backup/bombvault-replica/tower/cache/appdata` helyre kerül.

Miután a BombVaultot újra beállították, a cél elutasítja azt a mappát, amelyet ez a BombVault korábban feltöltött. A Replika kártya ekkor felajánlja a **Mappa átvétele** lehetőséget, és a következő replika a benne lévő másolatoktól folytatja. Csak akkor vedd át, ha egyetlen másik BombVault sem replikál már abba a mappába.

A másolat a célon csak olvasható. Alapból nincs csatolva, így soha nem takar el semmit azon a kiszolgálón. Az SSH-n csatlakoztatott ZFS-kiszolgáló oldalán van egy **Csatolás csak olvashatóként a szerveren** kapcsoló: bekapcsolva a BombVault minden futás után csak olvashatóként csatolja ott a másolatokat, így a fájljaikat a célon olvashatod és másolhatod. A titkosított másolatok zárolva maradnak, amíg a kulcsuk be nem töltődik, és a kapcsoló kikapcsolása nem csatol le semmit. A replikát fogadó párosított példány csatolatlanul tartja. A ZFS-tulajdonságok vele utaznak, kivéve a csatolási pontot, a `sharenfs`-t és a `sharesmb`-t. A foglalások (`reservation` és `refreservation`) sem mennek át, így a másolat csak annyi helyet foglal, amennyit az adatai igényelnek.

### Mi kerül bele {#replica-contents}

Minden bekerül, amit az elem ment, és az alatta lévő kötetek is, amelyeket a mentés kihagy. Az a gyermek-adatkészlet, amelyet az elemben kikapcsoltál, kimarad. Egy futás összes adatkészlete egyetlen pillanatképből származik, mint a mentésnél.

Az a másolat, amelyet egy másik BombVault replikál erre a szerverre, nem megy tovább, mert az megritkítaná azt az előzményt, amelyre a forrásának még szüksége van. Ha egy elem fája tartalmaz ilyet, a futás arra az adatkészletre meghiúsul, és megmondja, miért, amíg ki nem kapcsolod az elemben. Az az elem, amely maga is ilyen másolat, egyáltalán nem replikálhat. Egy elem törlése vagy a replikájának kikapcsolása békén hagyja ezeket a másolatokat és a pillanatképeiket. Amint átveszel egy másolatot, ahogy [A replika használata](#replica-use) alatt le van írva, normál adatkészletnek számít.

### Meddig maradnak meg a pillanatképek {#replica-retention}

A célon egy új replika 7 napi és 3 heti pillanatképet tart meg. Válaszd inkább a **Rövid**, **Kiegyensúlyozott** vagy **Hosszú** lehetőséget, vagy állítsd be a **Saját értékek** értékeket. A csupa nulla saját értékek minden pillanatképet megtartanak, és a kártya ezt jelzi. Ott csak a `bombvault-replica-<14 számjegy>` nevű pillanatképek törlődnek, és soha nem a legújabb, amelyen mindkét oldal osztozik.

A forráson a BombVault a legutóbbi replika-pillanatképet tartja meg, plusz egy könyvjelzőt minden elküldött állapothoz. A könyvjelzők nem foglalnak helyet. A következő átvitel ezekből indul.

Ha a forráson is többet szeretnél megtartani, állítsd be a Replika kártyán a **Megőrzés ezen a kiszolgálón** értékét, például 7-re. Ekkor minden replika után ennyi marad a legújabb replika-pillanatképek közül ezen a kiszolgálón, a célon megtartottak mellett. A 0 vagy az 1 csak a legutóbbit tartja meg. A legutóbbin zárolás (hold) van, hogy a következő átvitel alapját senki ne törölje véletlenül. A régebbieken nincs. Minden pillanatkép megtartja az utána megváltozott blokkokat, ezért minden megtartott pillanatkép helyet foglal a poolban. Ha kikapcsolod a replikát, másik célra váltasz, vagy törlöd az elemet, ezek is eltűnnek erről a kiszolgálóról. Az alatta beágyazott másik elem pillanatképei megmaradnak. Ha a hoszt nem érhető el, amikor törlöd az elemet, a pillanatképek is megmaradnak, és az oldal ezt jelzi. Távolítsd el őket kézzel: `zfs release -r bombvault-replica <dataset>@<snapshot>`, aztán `zfs destroy`.

Egy megtartott pillanatkép fájljait azonnal olvashatod vagy másolhatod, az adatkészletben lévő `.zfs/snapshot` mappából vagy egy klónból, anélkül hogy az adatkészlethez vagy a replikához nyúlnál:

```
ls /mnt/cache/appdata/.zfs/snapshot/bombvault-replica-20261006014100
zfs clone cache/appdata@bombvault-replica-20261006014100 cache/appdata-20261006
```

A klón addig nem foglal helyet, amíg valami meg nem változik benne. Ha végeztél, töröld a `zfs destroy cache/appdata-20261006` paranccsal, mert egy klónnal rendelkező pillanatképet nem lehet eltávolítani.

A legutóbbi replika-pillanatképhez való visszatéréshez itt elég a `zfs rollback cache/appdata@<legutóbbi>` parancs, a célon pedig nincs teendő. Ha a teljes adatkészletet egy régebbihez görgeted vissza, az minden utána következő pillanatképet töröl, ezen a kiszolgálón és a célon is. A legutóbbin zárolás van, ezért előbb vedd le róla, majd itt görgesd vissza az adatkészletet:

```
zfs release -r bombvault-replica cache/appdata@bombvault-replica-20261008014200
zfs rollback -r cache/appdata@bombvault-replica-20261006014100
```

A célon lévő másolatnak is vissza kell állnia, de nem mindig ugyanarra a pillanatképre, mert a cél saját megőrzési szabályai azt már törölhették. Futtasd le egyszer a replikát. Ennél az adatkészletnél megáll, mert a célon újabb pillanatképek vannak, és a Replika kártya meg a futási előzmények megnevezik azt a pillanatképet, amelyre a célt vissza kell görgetni: a legújabbat, amelyen mindkét oldal még osztozik. Görgesd vissza erre a másolatot a ZFS-kiszolgálón, vagy annak a párosított példánynak a gazdagépén, amely a replikát fogadja, például:

```
zfs rollback -r backup/bombvault-replica/tower/cache/appdata@bombvault-replica-20261005014000
```

A `zfs rollback` egyetlen adatkészletre hat, ezért ismételd meg a visszagörgetéseket minden gyermek-adatkészletnél, amelyet szintén vissza szeretnél kapni. Ezután a **Replikálás most** a közös pillanatképtől folytatja.

### Titkosított adatkészletek replikában {#replica-encryption}

A titkosított adatkészlet nyers formában megy át. A célon titkosított marad, és a cél soha nem látja a kulcsot. Őrizd meg a kulcsot: szükséged lesz rá a másolat megnyitásához egy visszaállítás után, és a kulcs nélküli replika olvashatatlan.

### A replika használata {#replica-use}

Nyisd meg az elem **Biztonsági mentések** lapját, és kattints a **ZFS-replika** sorára azon helyek között, amelyek a pillanatképeit tartják. A lap felsorolja a cél pillanatképeit, és megmutatja a parancsokat a valódi neveiddel.

Egy régi állapot megtekintéséhez klónozz egy pillanatképet a célon. A klón addig nem foglal helyet, amíg valami meg nem változik, és a replika érintetlen marad:

```
zfs clone backup/bombvault-replica/tower/cache/appdata@bombvault-replica-20261006014100 backup/bombvault-replica/clone-appdata
```

Ha a forrás meghibásodik, tedd a másolatot normális, írható adatkészletté a célon:

```
zfs inherit -r readonly backup/bombvault-replica/tower/cache/appdata && zfs list -rH -o name -t filesystem backup/bombvault-replica/tower/cache/appdata | xargs zfs set canmount=on && zfs mount -a
```

A BombVault ezután leáll a replikálással erre az adatkészletre és a gyermekeire. A következő futás egy okkal meghiúsul, és amit írtál, megmarad. Ugyanez érvényes bármi másra, amit a legújabb pillanatképe óta a másolatra írtak: a BombVault soha nem görgeti vissza a másolatot. Ha újra oda akarsz replikálni, vidd le a másolatról, amire szükséged van, és semmisítsd meg a célon. A következő futás ezután mindent újra elküld.

Egy állapot forrásra való visszahozásához nyomd meg a **Visszaállítás új adatkészletként** gombot a lapon. A BombVault a pillanatképet egy új adatkészletbe küldi az eredeti mellé, amelynek neve `<dataset>-bombvault-restore-` és egy időbélyeg. Az eredetit soha nem írja felül. A forráson elveszett gyermek-adatkészlet is visszatér, amíg a másolat még tartalmazza azt a pillanatképet. Az a gyermek, amelyik nem tartalmazza, kimarad, és a futás ezt jelzi.

### Példa: replika egy második Unraid-gépre {#example-replica}

A `tower` szerver a `cache/appdata` adatkészletet menti ZFS-elemként. Egy második, BombVault nélküli Unraid-gép a `192.168.1.20` címen, amelyen van egy `backup` nevű pool, tartson egy másolatot, amelyet bármikor elolvashatsz.

1. Nyisd meg a **Biztonsági mentések** oldalt, majd a `cache/appdata` elemet, és annak **Beállítások** lapját. A **Replika** kártyán válaszd a **ZFS-kiszolgáló hozzáadása** lehetőséget az **Ide replikál** alatt.
2. Add meg a `192.168.1.20` címet, a `root` felhasználót és a `22` portot. A párbeszédablak megmutatja a replika kulcsát. A második gépen illeszd be a **Users, root, SSH keys** alatt, és nyomd meg az **Apply** gombot. Ez a kulcs más, mint a Host SSH kulcsa, ezért akkor is add hozzá, ha az már ott van.
3. Teszteld a kapcsolatot. Válaszd a `backup` poolt, és hagyd meg a javasolt gyökeret, a `backup/bombvault-replica` értéket.
4. Visszatérve a kártyára, az új kiszolgáló ki van választva az **Ide replikál** alatt. Hagyd a **Mikor** értékét **Minden mentés után** állapotban, a **Megőrzés a célon** értékét a 7 napi és 3 heti pillanatképen, a **Megőrzés ezen a kiszolgálón** értékét pedig állítsd `7`-re.
5. Nyomd meg a **Replikálás most** gombot. Az első futás mindent elküld, ezért 300 GB egy 1 Gbit/s-os vonalon legalább 40 percig tart. A kártya és a Biztonsági mentések lista **Replikálás folyamatban**, majd **Replikálva** állapotot mutat az idővel. A későbbi futások csak a megváltozott blokkokat küldik.

Az adatkészletek ezután a második gépen a `backup/bombvault-replica/tower/cache/appdata` helyen vannak, csak olvashatóan. Az Áttekintésen a ZFS-szakasz **Telephelyen kívüli** értéke a replikát telephelyen kívüli másolatnak számolja.

Hogy a múlt keddi állapotból kiszedj egy fájlt, három utad van:

- **Ezen a kiszolgálón**, mert a **Megőrzés ezen a kiszolgálón** hét pillanatképet tart:

    ```
    cp /mnt/cache/appdata/.zfs/snapshot/bombvault-replica-20261103014100/plex/Preferences.xml /mnt/user/restore/
    ```

- **A második gépen**, a célon lévő pillanatkép klónjával. Az elem **Biztonsági mentések** lapja a valódi neveiddel mutatja a parancsokat, ha a **ZFS-replika** sorra kattintasz. Ha végeztél, töröld a klónt a `zfs destroy` paranccsal.
- **Csatolással**, a ZFS-kiszolgáló oldalán bekapcsolva a **Csatolás csak olvashatóként a szerveren** kapcsolót. A következő futás után a másolatok csatolva és csak olvashatóan állnak a második gépen.

A replika által megtartottnál régebbi verziók továbbra is a mentésekből jönnek, ahogy a következő példa mutatja.

### Példa: egy fájl egy ZFS-mentésből {#example-zfs-file}

1. Nyisd meg a **Visszaállítás** oldalt, válaszd a **ZFS** csempét, és kattints a `cache/appdata` elemre.
2. Válaszd ki a mentést, az **Adatkészlet** alatt pedig azt az adatkészletet, amelyben a fájl van.
3. A **Mit** alatt válaszd az **Egyes fájlok** lehetőséget, és jelöld be a fájlt.
4. A **Hová** alatt válaszd az **Egy mappába** lehetőséget, és válassz egy mappát a `/mnt` alatt, például `user/restore`. Ehhez nem kell SSH-kapcsolat, és már nem létező adatkészletnél is működik.
5. Nyomd meg a **Visszaállítás** gombot. A fájl közvetlenül abba a mappába kerül, a fölötte lévő útvonal nélkül.

## Megmaradt pillanatképek {#leftover-snapshots}

Egy mentés pillanatképének neve `<dataset>@bombvault-<14 számjegy>`, például `cache/appdata@bombvault-20260924021500` (UTC). A BombVault közvetlenül a mentés után eltávolítja. Ha ez nem sikerül, például mert az adatkészlet foglalt, vagy a BombVaultot leállították, a BombVault eltávolítja:

- az adott elem következő mentése előtt,
- a BombVault indulásakor, minden elemnél, kikapcsolt tartománnyal is,
- amikor törlöd az elemet,
- amikor megnyomod az elemen az **Eltávolítás most** gombot, amely azt is mutatja, hány maradt.

Csak azok a nevek törlődnek, amelyek pontosan `bombvault-` és 14 számjegy. A biztonsági pillanatképekhez, a saját pillanatképeidhez és az automatikus pillanatképekhez soha nem nyúl. Ha kézzel szeretnél eltávolítani egyet:

```
zfs destroy -r cache/appdata@bombvault-20260924021500
```

A replika pillanatképének neve `<dataset>@bombvault-replica-<14 számjegy>`, és nem maradék. A forráson addig marad, amíg egy újabb replikafutás le nem cseréli, vagy amíg a **Megőrzés ezen a kiszolgálón** megtartja, a célon pedig addig, amíg a megőrzés tartja. A takarító soha nem nyúl hozzá, mert csak a `bombvault-` utáni pontosan 14 számjegyre illeszkedik.

## Anomáliák {#anomalies}

Egy kiürített gyermek alig változtat egy nagy fa összegén, ezért az anomáliaészlelés egy elem minden adatkészletét külön figyeli: a méretnek, a fájlszámnak, az új adatoknak és a restic-időnek mind saját előzménye van. Ez az előzmény az adatkészlet nevéhez tartozik, így megmarad, ha a fát később egy másik elem menti.

Egy adatkészlet, amelyet az előző futás mentett, de ez a futás nem tudott beolvasni, kiürítettnek számít, feltéve, hogy az elem kiválasztása nem változott. Ez lefedi a be nem töltött kulcsot, a nem csatolt adatkészletet és azt, amelyik eltűnt a fából. Egy gyermek, amelyet te magad zársz ki, megváltoztatja a kiválasztást, ezért az előzménye ilyenkor elölről kezdődik. Amíg egy elveszett adatokról szóló megállapítás nyitva van, a megőrzés csak annak az adatkészletnek a régi mentéseit tartja meg, a fa többi részét a szokásos módon ritkítja.

Minden adatkészletnek saját sora van az elem felügyeletében, amely az **Anomáliák** oldalon a **Figyelés** gombbal nyílik meg, és az elem **Ellenőrzés** lapján áll. A nyitott megállapítások minden adatkészlet mellett megjelennek. Egy megállapítás hivatkozása a visszaállítási ablakot az adatkészlet utolsó jó mentésénél nyitja meg. Azt, hogy egy futás befejeződik-e, az egész elemre nézve ítéljük meg, mert egy futás egészként sikerül vagy hiúsul meg.

Magukat az ellenőrzéseket az [Anomáliák](anomalies.md) írja le. Egy, az [MCP-kiszolgálón](mcp.md) keresztül kapcsolódó asszisztens listázhatja egy ZFS-elem visszaállítási pontjait, elindíthatja a mentését és olvashatja a megállapításokat, de egy megállapítás nyugtázása az **Anomáliák** oldalon történik.

## Okkódok {#reason-codes}

Az elem oldala, a futási előzmények és az értesítések ezek egyikével nevezik meg a problémát. A legtöbbnél a megoldás is ott van mellette az oldalon.

| Kód | Jelentés | Mi a teendő |
|---|---|---|
| `ssh-missing` | Az SSH-kapcsolat nincs beállítva ebben a konténerben. | Állítsd be az SSH-kapcsolatot, mint a VM-mentésekhez. |
| `host-placeholder` | A Host SSH: Address még mindig a mintaérték, és a `host.docker.internal` sem válaszolt. | Állítsd a Host SSH: Address értékét ennek a kiszolgálónak a LAN IP-jére. |
| `host-fallback` | A Host SSH: Address még mindig a mintaérték, és a `host.docker.internal` működik. | Semmi, vagy állítsd be a LAN IP-t. |
| `ssh-unreachable` | A kiszolgáló SSH-n nem érhető el. | Ellenőrizd a címet és a portot, és hogy az SSH be van-e kapcsolva. |
| `ssh-auth` | A kiszolgáló elutasította a BombVault kulcsát. | Futtasd egyszer a kiszolgálón a **Kapcsolat ezzel a kiszolgálóval** alatt látható parancsot. |
| `zfs-not-found` | Az SSH-gazdán nincs `zfs` parancs. | Irányítsd a Host SSH: Address értéket arra a gépre, amelyé a poolok. |
| `zfs-permission` | Az SSH-felhasználó nem futtathatja ezt a zfs-parancsot. | Használd a rootot, vagy lásd [TrueNAS SCALE](#truenas). |
| `uri-mismatch` | A `LIBVIRT_URI` más gazdát vagy felhasználót nevez meg, mint az SSH-mezők. | Hangold össze őket, vagy ürítsd ki az SSH-mezőket, hogy mindkettő az URI-ból jöjjön. |
| `zfs-error` | A zfs más hibát jelzett. | A részletek mutatják az üzenetét. |
| `propagation-missing` | A gazdán létrejövő új csatolások nem érik el a konténert. | Állítsd a Host Data Access Mode értékét Read/Write - Slave-re, és indítsd újra a BombVaultot. |
| `invalid-name` | Olyan adatkészletnév, amelyet a BombVault nem fogad el. | Nevezd át az adatkészletet. |
| `name-too-long` | A fa egyik adatkészlete túl hosszú egy pillanatkép nevéhez. | Nevezd át, vagy add hozzá elemként az alatta lévő adatkészletet. |
| `invalid-exclude` | Egy kizárási minta vagy egy kihagyott gyermek nem illik az elemhez. | Javítsd az üzenetben megnevezett bejegyzést. Egy teljes gyermek-adatkészlet kihagyásához kapcsold ki, ahelyett hogy mintát írnál. |
| `not-found` | Az adatkészlet nem létezik a kiszolgálón. | Távolítsd el az elemet, vagy hozd létre újra az adatkészletet. A mentései visszaállíthatók maradnak. |
| `not-filesystem` | Ez egy kötet, nem fájlrendszer. | Lásd [Kötetek](#volumes). |
| `overlaps-item` | Az adatkészlet átfedésben van egy meglévő elemmel. | Lásd [Az elemek soha nem fedik egymást](#overlap). |
| `docker-storage` | A fa a Docker képtárolóját tartalmazza. | Lásd [A Docker tárolója](#docker-storage). |
| `nothing-readable` | Az elem egyetlen adatkészlete sem olvasható most. | Nézd meg a kihagyott adatkészletek kódjait. |
| `snapshot-failed` | A pillanatképet nem sikerült létrehozni. | A részletek mutatják a zfs üzenetét. |
| `containers-busy` | Egy konténermentés még futott, amikor a konténereknek le kellett állniuk. | Indítsd újra később. Az ütemezett futások maguktól várnak. |
| `consistency-stop-failed` | Egy konténert nem sikerült leállítani, ezért nem készült pillanatkép. | Ellenőrizd a konténert, vagy vedd le a listáról. |
| `pre-snapshot-failed` | A pillanatkép előtti parancs sikertelen volt. | A futás részletei mutatják a kimenetét. |
| `container-unknown` | Egy felsorolt konténer nem létezik. | Vedd le a listáról. |
| `container-is-self` | A BombVault nem tudja leállítani a saját konténerét. | Vedd le a listáról. |
| `leftover-snapshots` | Olyan pillanatképek vannak még a kiszolgálón, amelyeket a BombVault nem tudott eltávolítani. | Nyomd meg az **Eltávolítás most** gombot, lásd [Megmaradt pillanatképek](#leftover-snapshots). |
| `zvol` | Egy kötet a fában, kihagyva. | Lásd [Kötetek](#volumes). |
| `canmount-off` | Soha nincs csatolva (`canmount=off`), kihagyva. | Ha adatot tartalmaz, csatold, vagy helyezd át az adatokat egy gyermek-adatkészletbe. |
| `legacy-mount` | Legacy csatolási pont, kihagyva. | Adj neki csatolási pontot a `/mnt` alatt. |
| `no-mountpoint` | Nincs csatolási pont, kihagyva. | Adj neki csatolási pontot a `/mnt` alatt. |
| `not-mounted` | Nincs csatolva a kiszolgálón, kihagyva. | Csatold a `zfs mount` paranccsal, vagy állítsd be: `canmount=on`. |
| `key-not-loaded` | Titkosított, és a kulcs nincs betöltve, kihagyva. | `zfs load-key`, majd csatold. |
| `snapdir-disabled` | A pillanatkép-hozzáférés ki van kapcsolva, kihagyva. | `zfs set snapdir=hidden <dataset>`. A `.zfs` mappa rejtve marad. |
| `not-visible` | A BombVault nem látja az adatkészlet csatolási pontját. | Helyezd a csatolási pontot a Host Data útvonal alá, vagy képezd le a konténerbe ugyanazon az útvonalon Read/Write - Slave-vel. |
| `shfs-only` | Az adatkészlet csak a `/mnt/user` útvonalon látszik, amely elrejti a pillanatképeket. | A `/mnt`-t képezd le Host Datának, ne a `/mnt/user`-t. |
| `snapshot-not-visible` | A pillanatkép elkészült, de nem jelent meg a BombVaultban. | Futtasd a **Próbáld ki a pillanatképek elérését** műveletet. Lásd lent. |
| `snapshot-loop` | A pillanatkép nem jutott el a BombVaultig, mert a Host Data nem engedi át az új csatolásokat. | Állítsd a Host Data Access Mode értékét Read/Write - Slave-re, és indítsd újra a BombVaultot. |
| `backup-failed` | A restic ennél az adatkészletnél sikertelen volt. | A futás részletei mutatják az okát. |
| `not-reached` | A futás ezen adatkészlet előtt véget ért. | Futtasd újra a mentést. |
| `gone` | Az adatkészlet már nincs a kiszolgálón. | Semmi. A mentései visszaállíthatók maradnak. |
| `read-only-mount` | A BombVault csak olvasni tudja az adatkészletet, ezért nem tud bele visszaállítani. | Állítsd a leképezést Read/Write - Slave-re, vagy állítsd vissza mappába. |
| `destination-not-mounted` | A mappa nem csatolt poolon vagy megosztáson van. | Válassz egy mappát poolon vagy megosztáson. |
| `not-enough-space` | Nincs elég szabad hely a célhelyen. | Szabadíts fel helyet, vagy válassz másik mappát. |
| `safety-snapshot-failed` | A biztonsági pillanatképet nem sikerült elkészíteni, ezért semmi nem állt vissza. | A részletek mutatják a zfs üzenetét. |
| `safety-name-too-long` | Az adatkészlet neve túl hosszú egy biztonsági pillanatképhez. | Kapcsold ki a biztonsági pillanatképet, vagy állítsd vissza mappába. |
| `dataset-exists` | Már van ilyen nevű adatkészlet. | Válassz új nevet, vagy állíts vissza magába az adatkészletbe. |
| `create-failed` | Az új adatkészletet nem sikerült létrehozni. | A részletek a zfs üzenetét mutatják. Ellenőrizd, hogy a fölötte lévő adatkészlet létezik-e. |
| `new-dataset-not-visible` | Az új adatkészlet létrejött, de a BombVault nem látja, ezért semmi sem lett visszaállítva. | Az adatkészlet a szerveren marad. Csatold a Host Data útvonal alá, és állíts vissza bele. |
| `set-properties-failed` | A tárolt tulajdonságokat nem sikerült beállítani, ezért semmi sem lett visszaállítva. | A részletek mutatják a zfs üzenetét. |
| `set-limits-failed` | A fájlok visszaálltak, de a tárolt kvótát vagy foglalást nem sikerült beállítani. | A részletek a zfs üzenetét mutatják. Állítsd be a kvótát vagy a foglalást magad a `zfs set` paranccsal. |

### Mit lát a konténer {#mountinfo}

A **Próbáld ki a pillanatképek elérését** az elem Beállítások lapján valódi pillanatképet készít a fájáról, minden adatkészlethez megkeresi a BombVaulton belül, majd újra eltávolítja. Ez a leggyorsabb módja annak, hogy az első ütemezett futás előtt igazold a teljes utat.

Ha magad szeretnéd megnézni, futtasd ezt a kiszolgálón:

```
docker exec BombVault grep zfs /proc/self/mountinfo
```

Minden sor egy csatolás a konténerben. Egy adatkészlet sora mutatja az útvonalát a konténeren belül (a `/host/user` alatt) és az adatkészlet nevét. Ha ebben a sorban van egy `master:N` mező, az azt jelenti, hogy a csatolás megkapja a gazda által később létrehozott csatolásokat, és erre van szüksége a pillanatkép-hozzáférésnek. Ha hiányzik, állítsd a Host Data Access Mode értékét Read/Write - Slave-re, és indítsd újra a BombVaultot.

## TrueNAS SCALE {#truenas}

- Ha a `LIBVIRT_URI` be van állítva (mint a VM-mentésekhez TrueNAS-on), a BombVault a zfs-parancsaihoz az SSH-gazdát, a felhasználót és a portot az URI-ból veszi, mindegyiket, amely nincs külön beállítva. VM-mentések nélkül semmit sem kell beállítani: a `host.docker.internal` egy TrueNAS-alkalmazásban nem oldható fel, ezért a BombVault az alkalmazás alapértelmezett átjáróján át éri el a gazdát, rootként a 22-es porton. A `LIBVIRT_HOST`, `LIBVIRT_SSH_USER` és `LIBVIRT_SSH_PORT` változókat akkor állítsd be az alkalmazás `environment` részében, ha másik címet vagy felhasználót szeretnél.
- Add hozzá a Gazdagép SSH kulcsát a **Beállítások, Integrációk, Gazdagép SSH** helyről a roothoz a **Credentials, Users** alatt, és kapcsold be az SSH szolgáltatást a **System, Services** alatt. Egy [replikához](#replica-push) erre vagy egy másik TrueNAS-ra a replika kulcsa is kell, amely egy másik kulcs.
- A roottól eltérő felhasználónak jogosultság kell az elem legfelső adatkészletére, amely aztán minden alatta lévő adatkészletet lefed:

  ```
  zfs allow <user> snapshot,destroy,mount <dataset>
  ```

  Az új adatkészletbe való visszaállításhoz kell még a `create` jog a fölötte lévő adatkészleten, a tárolt tulajdonságok beállításához pedig az adott tulajdonságokra vonatkozó jog.

  TrueNAS-on egy nem root SSH-munkamenet útvonalában nincs benne a `/usr/sbin`. A BombVault ilyenkor közvetlenül a `/usr/sbin/zfs` parancsot hívja.
- Az alkalmazás **Host Data** értékének az adatkészletek feletti gazdaútvonalnak kell lennie, például `/mnt/tank`, nem ixVolume-nak. Gazdaútvonallal az alkalmazás továbbadja a gazda új csatolásait a BombVaultnak (`rslave`), és erre van szüksége a pillanatkép-hozzáférésnek. A teljes alkalmazásbeállítást a [TrueNAS SCALE](getting-started.md#truenas) írja le.
