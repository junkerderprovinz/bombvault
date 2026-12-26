# Beállítások

A **Beállítások** tizenöt csempéből állnak. Minden csempe egy kártyákból álló oldal, és minden változás azonnal kiíródik, ahogy megteszed, a vezérlő rövid felvillanásával, vagy megrázkódásával, ha a szerver elutasítja. Néhány ablak megtartja a **Mentés** gombot, mert félkészen elmenteni veszélyes lenne, például egy bejelentkezést vagy a belépési jelszót. A magyarázatok az egyes vezérlők melletti (i) buborékokban vannak.

A beállításokban bárhol a `/` lenyomásával mindben kereshetsz, a korábbi verziókban használt oldalnevekre is. A Ctrl+K (Macen Cmd+K) megnyitja a gyorskeresést az összes oldalon, beállításban és bejegyzésben. A csempék sorrendje a **Megjelenés** alatt módosítható. Ahol az oldal melletti csempeoszlop összeszorítaná az oldalt, például egy kb. 1200 pixel széles ablakban, a csempék az oldal fölötti sávvá válnak, amely oldalra görgethető. Telefonon a csempék listát alkotnak, és mindegyik a saját oldalát nyitja meg.

![A Beállítások az Általános csempével megnyitva.](assets/screenshots/getting-started/settings-rail-dark.png#only-dark)
![A Beállítások az Általános csempével megnyitva.](assets/screenshots/getting-started/settings-rail-light.png#only-light)

Ez az oldal felsorolja az összes csempét és a kártyáikat, és arra az oldalra mutat, amely mindegyiket részletesen elmagyarázza.

## Általános {#general}

- A **Szakaszok** szakaszonként be- vagy kikapcsolja: **Konténerek**, **VM-ek**, **Flash**, **Mappák**, **ZFS-adatkészletek** és **Önmentés**. A kikapcsolt szakaszról semmilyen ütemezés szerint nem készül mentés, egy elem saját tervét is beleértve, és az elemei nem számítanak. A **Biztonsági mentés most** továbbra is működik. A **Flash** csak Unraidon látszik.
    - Az **Automatikus adatbázis-mentések** minden konténerre vonatkozik. Ami egyetlen konténert érint, az a konténer oldalán van. Lásd: [Adatbázis-mentések](backups.md#database-dumps).

## Megjelenés {#look}

- **Megjelenés**: **Nyelv** (42 nyelv), **A sebesség mértékegysége** (**MB/s** vagy **Mbit/s**), **Téma** (**Sötét**, **Világos** vagy **Rendszer**), alatta az **OLED**, amely valódi feketét ad az OLED és AMOLED kijelzőknek, amíg a sötét téma látszik, **Sarkok**, **Animáció** (**Ki**, **Visszafogott**, **Vad** vagy **Viharos**), **Csendes értesítések**, amely elrejti a sikerértesítéseket, például a mentés visszajelzéseit, és **A beállítási oldalak sorrendje**, ahol egy csempét megfogsz és a helyére húzod, vagy az Alt és a nyílbillentyűk segítségével mozgatod.
- **Feliratok**: mennyit mutat egy vezérlőből, külön a **Gombok**, az **Oldalsáv**, a **Lapok** és az **Alsó sáv** esetén: **Szöveg**, **Szöveg és szimbólum**, **Szimbólum**, vagy **Reaktív**, amely csak a szimbólumot mutatja, és becsúsztatja a szavakat, ha rámutatsz. Az **Oldalsáv** csak az asztali elrendezést érinti, az **Alsó sáv** csak a telefonosat.
- **Színek**: egy **Kiemelőszín**, vagy a **Szivárvány mód**, ahol a lista minden sora saját színt kap egy nyolcszínű palettáról. A Szivárvány mód hozzáadja a **Diszkó módot**, ahol a színek lassan átsiklanak a következőre, a **Reaktív módot**, ahol a sor színe csak akkor látszik, ha rámutatsz, fut, vagy ki van jelölve, a **Színforgatást** és magát a **Színpalettát**. A kiemelőszínek elején álló varázspálca, a **Rendszerszín**, átveszi az eszközöd saját színét: az Android-alkalmazásban Android 12-től a Material You színét, Firefoxban és Safariban pedig a rendszer színét. Csak ott jelenik meg, ahol az eszköznek van ilyen színe.

A BombVault a megjelenést a szerveren tárolja. Az első alkalommal érkező böngésző átveszi. Az **OLED** és a **Rendszerszín** kivétel: ezeket minden eszköz magának tartja meg, mert a képernyőjétől függnek. Ha a rendszered kevesebb mozgást kér, az mindig erősebb az **Animációnál**.

## Értesítések {#notifications}

**Értesítések** az összegzésekkel, a **Késő mentések jelentése** és a **Heti összefoglaló** beállításokkal, valamint **Csatornák**: Unraid-, ntfy-, Gotify-, Discord-, Slack-, Matrix-, e-mail-, Apprise-, webhook- és Healthchecks-csatornák listája, mindegyik saját kapcsolóval, **Értesítés** beállítással és **Teszt küldése** gombbal. Lásd: [Értesítések](notifications.md).

## Ütemezések {#schedule}

**Hét**, **Teljes biztonsági mentés**, **Ütemezések szakaszonként**, **Telephelyen kívüli másolatok szakaszonként**, **Ütemezett elemek**, **Sorrend**, **Konténerek** és **Nyugalom biztonsági mentés előtt**. Lásd: [Ütemezések](schedules.md).

## Célok {#storage-locations}

- A céljaid listája a **Cél hozzáadása** gombbal. Egy kattintás megnyitja a cél oldalát, lásd: [Egy cél oldala](offsite-recovery.md#location-page).
    - A **Mutatás az oldalsávban is** kitűzi a Célok oldalt az oldalsávra.
- **Bejelentkezések**: az elmentett bejelentkezések az alapértelmezett csillaggal, lásd: [Bejelentkezések](offsite-recovery.md#sign-ins).
- **Célok szakaszonként**: a 3-2-1 folyamat, ahol minden sor egy kapcsoló, lásd: [Alapértelmezések szakaszonként](offsite-recovery.md#placement-defaults).
- **Tárolók**: az egyes elemekhez készült tárolók, lásd: [Elhelyezés elemenként](offsite-recovery.md#placement).
- A **Meddig őrizze meg** megmutatja a **Mit törölne a következő futás** listát, tárolónként és elemenként, mielőtt megtörténne. Semmit nem változtat és semmit nem zár le, ezért futó mentés közben is válaszol.
- **Telephelyen kívüli másolatok**: szakaszonként egy sor a **Kapcsolat tesztelése**, a **Replikálás most** és a **Beállítás** vagy **Szerkesztés** gombbal, valamint a **Nincsenek telephelyen kívüli másolatok** kapcsoló, amíg egyetlen szakasz sem másol a telephelyen kívülre, lásd: [Telephelyen kívüli másolatok](offsite-recovery.md#off-site-copies).
- **Telephelyen kívüli sávszélesség**: **Feltöltési korlát** és **Letöltési korlát** minden másolatra. A 0 korlátlant jelent.

A **Streamelés** kártya, amely lejjebb viszi a feltöltési korlátot, amíg a Plex, a Jellyfin vagy az Emby streamel, magán a Célok oldalon áll.

## Visszaállítás {#restore}

- **Visszaállítási mappák**: az **Alapértelmezett visszaállítási mappa** egy mappába történő visszaállításhoz, az **Almappa szakaszonként** beállítással és szakaszonkénti **Kivétellel**. Lásd: [Hová kerül egy mappába történő visszaállítás](restore.md#folders).
- **Container registry-k**: bejelentkezések privát registry-khez, például egy szponzorokhoz kötött `ghcr.io` image-hez. A visszaállítás ezekkel tölti le a hiányzó image-et, a mentés utáni frissítés pedig ezekkel ellenőrzi, van-e újabb. A nyilvános image-ek bejelentkezés nélkül töltődnek le. A **Registry hozzáadása** nyilvános registry-ket, saját üzemeltetésűeket, felhőszolgáltatóknál lévőket és a **Másik registry** lehetőséget kínálja bármely címhez.
- **Vészhelyzetre**: **Helyreállítási csomag letöltése**, amihez belépési jelszó kell. Lásd: [Helyreállítási csomag](offsite-recovery.md#recovery-kit).
    - Egy hivatkozás a **Visszaállítás** oldalra.

## Ellenőrzés {#verify}

- **Mentések ellenőrzése**: az utolsó `restic check` eredménye szakaszonként, a **Feloldás** és a **Nyesés** műveletekkel a **Több** alatt minden sorban. A **Feloldás** feloldja a megmaradt zárat, a még frissülőt viszont meghagyja, a **Nyesés** pedig kérésre alkalmazza a megőrzési szabályokat.
- **Automatikus ellenőrzések**: az ütemezett visszaállítás-ellenőrzés az **Adatminta** értékével és a teszt célokkal, az **Indítási teszt**, amely egy konténert is visszaállít egy elszigetelt másolatba, és elindítja, az **Ütemezett telephelyen kívüli DR-próba** és a **Törlésvédelem ellenőrzése**, az ütemezett manipulációs teszt. Lásd: [DR-próbák](offsite-recovery.md#dr-drills) és [Manipulációs teszt](offsite-recovery.md#tamper-test).
- **Anomáliák**: a felismerés, az érzékenység, és hogy mely leletek küldenek üzenetet. Lásd: [Anomáliák](anomalies.md).

## Pillanatképek {#snapshots}

- A **Pillanatkép-ütemezések** pillanatképeket készítenek egy ZFS-adatkészletről, egy btrfs-alkötetről vagy egy VM-ről, és a legújabbakat tartják meg. Egy ütemezés csak a saját maga készítette pillanatképeket törli, és soha nem olyat, amelyet visszatartasz vagy átneveztél.
- Egy hivatkozás a **Pillanatképek** oldalra, amely a szerver összes ZFS-, btrfs- és VM-pillanatképét felsorolja, a más eszközökkel készülteket is. Ott készítheted el, nevezheted át, tarthatod vissza és törölheted őket. A pillanatkép ugyanazon a lemezen marad, mint az adatok, és azzal együtt vész el, ezért nem helyettesíti a biztonsági mentést.
    - A **Mutatás az oldalsávban is** kitűzi a Pillanatképek oldalt az oldalsávra.

## Példányok {#instances}

- A **Több szerver** bekapcsolja egy csoport részeit: a **Példányok** oldalt, amelyen minden taghoz tartozik egy kártya, a **Fogadót** és a **Lehívást**. Lásd: [Példányok és szerepek](offsite-recovery.md#roles).
    - Egy hivatkozás a Példányok oldalra, a bekapcsolt részekkel.
    - A **Mutatás az oldalsávban is** kitűzi a Példányok oldalt az oldalsávra.

## Biztonság {#security}

A **Bejelentkezés** kártya:

- **Jelszó**: a belépési jelszó, bármilyen hosszú lehet. 12 karakter alatt az oldal hosszabbat javasol. Megváltoztatása vagy törlése a jelenlegit kéri, és bekapcsolt kétlépcsős azonosításnál a kódot is.
- **Kétlépcsős azonosítás**: egy hitelesítő alkalmazás kódja a jelszó mellett, nyolc helyreállítási kóddal, amelyeket egyszer mutat meg.
- **Hozzáférési kulcsok**: bejelentkezés a telefonodon, laptopodon vagy biztonsági kulcsodon lévő kulccsal. Valódi domainnévre és a böngésző által elfogadott tanúsítványra van szükségük.
- Ha van jelszó, a **Bejelentkezés megkövetelése** kikapcsolható, így a hálózatodon mindenki jelszó nélkül nyitja meg a BombVaultot. Amit tárol, az titkosítva marad.
- **Ennek a példánynak a címe**: ahol a BombVaultot megnyitod, például `https://bombvault.example.com`. A hozzáférési kulcsok és a bejelentkezési szolgáltatások ehhez igazodnak.

A **Titkosítás** kártya:

- Titkosítja-e a jelszó azt, amit a BombVault maga tárol, és a helyreállítási kódok, amelyek egy másik gépen megnyitják. Lásd: [Egy jelszó mindenhez](configuration.md#one-password).
- **Mentések titkosítása**, alapértelmezés szerint bekapcsolva.
- **Mentések megnyitása a jelszavaddal**, alapértelmezés szerint bekapcsolva: teljes veszteség után a jelszavad elég ahhoz, hogy hozzáférj a mentésekhez. A kártya megmondja, mely célok várnak még rá. Lásd: [A mentések megnyitása a jelszóval](configuration.md#password-opens-backups).
- **Helyreállítási csomag**: a **Megnyitás** a **Beállítások, Visszaállítás** oldalra visz, ahol letöltheted.

Néhány dologhoz belépési jelszó kell, például a helyreállítási csomaghoz és a kulcsletétekhez. Lásd: [Biztonsági modell](configuration.md#security-model).

## Párosítás {#pairing}

A **Párosítás** a lépéskártyákkal és a **Jelmondat létrehozása** vagy a **Jelmondat megadása** lehetőséggel. Amint a BombVaultnak van jelmondata, az **Ez a példány** kártyán ott van a neve, a **Jelmondat megjelenítése** és a **Módosítás**, és ugyanezek a szavak hozzák be a példányaidat, a telefonjaidat és a család többi alkalmazását. A **Csoport elhagyása** kiveszi a BombVaultot a csoportból, és a párosítás a többi eszközöddel és alkalmazásoddal megszűnik. Alatta jönnek a **Jóváhagyás** gombra váró eszközök, a tagok a Példányok oldal kártyáiként, a csoport többi alkalmazása az alkalmazások közötti minden engedélyhez saját kapcsolóval és a **Mentések visszaadása az alkalmazásoknak** elemmel, valamint a **Relay** kártya a három formájával és a **Mit lát a relay** résszel. Lásd: [Példányok párosítása](offsite-recovery.md#pairing) és [A csoport többi alkalmazása](offsite-recovery.md#fortress).

## Integrációk {#integrations}

- **MCP-kiszolgáló**: kulcsok MI-asszisztensekhez, **Kliens kiválasztása** és az egyes kulcsok naplója. Lásd: [MCP-kiszolgáló](mcp.md).
- **API-tokenek**: elnevezett tokenek szkriptekhez és irányítópultokhoz. Lásd: [Tokenek](api.md#tokens).
- **Szolgáltatások**: **Home Assistant** MQTT-n át, **Megtalálás a hálózaton** (mDNS `bombvault.local` néven) és a **/metrics közzététele** a Prometheushoz, **Lekérdezési token (opcionális)** beállítással. Lásd: [Home Assistant](api.md#home-assistant) és [A BombVault megtalálása a hálózaton](api.md#mdns).
- **Irányítópult-widget**: egy csak olvasható token és egy cím bármely iframe-et mutató irányítópulthoz, például a Homepage-hez vagy a Heimdallhoz, csak az élő tevékenységnaplóval. Lásd: [Irányítópult-widget](api.md#dashboard-widget).
- **Gazdagép SSH**: a BombVault nyilvános kulcsa és a **Kapcsolat tesztelése**, a VM- és ZFS-adatkészlet-mentésekhez, valamint az Unraid-értesítésekhez. Lásd: [VM-mentési útmutató](vm-backup-ssh-setup.md).

## Alkalmazások {#apps}

- **Android-alkalmazás**: a szervered kiadásához tartozó APK QR-kóddal, és az F-Droid-lista. Lásd: [Android-alkalmazás](android.md#install).
- **ParleyPort**: a relay konténer az Unraid-sablonjával és az őt elindító Docker-paranccsal.
- **TollRoll**: egyetlen csempe az Unraid vezérlőpultján a BombVaultnak és a csoportod többi alkalmazásának. Telepítsd a Community Applications segítségével, és hagyd, hogy csatlakozzon a csoporthoz. Az alkalmazásokat a csoporton keresztül olvassa, és nincs szüksége tokenre. Lásd: [A csoport többi alkalmazása](offsite-recovery.md#fortress).

## Rendszer {#system}

- **Automatikus mentések**: A BombVault minden nap 03:00-kor menti a saját beállításait, és az utolsó hét fájlt tartja meg. A napok, az időpont, a darabszám és a mappa a kártyán állítható. A **Beállítások exportálása** és a **Beállítások importálása** gomb ugyanezt kézzel végzi el: a teljes konfigurációd hordozható JSON-fájlként, a hitelesítő adatokkal vagy nélkülük. Az import először az **Ez a fájl tartalmazza** részt mutatja, és kihagyja a már nem létező célokra mutató hivatkozásokat. Ha van beállított bejelentkezési jelszó, a fájlt az zárja le, a **Belépési adatok** kapcsoló pedig eldönti, hogy azok is bekerüljenek-e. Lásd: [Hordozható beállítások](configuration.md#portable-settings-export-and-import).
- **Teljesítmény**: **Processzorszálak**, **Gyorsítótár méretkorlátja** a restic `/config` alatti gyorsítótárához, és **Memóriakorlát mentésenként**, egy lágy korlát, amely miatt egy nagy mentés lelassul ahelyett, hogy memóriahiány miatt kilőnék.

## Információ {#info}

- **Verzió**: a BombVault verziója és a frissítései állása. A **Frissítések keresése** megkérdezi a GitHubot a legújabb kiadásról. Az **Újdonságok** megszámolja a még nem látott változásokat, és megnyit egy ablakot, amely felsorolja őket. Ha újabb kiadás vár, helyettük annak a kiadásnak a jegyzeteit mutatja, **A frissítés módja** pedig megnyitja a [Frissítés](getting-started.md#update) részt.
- **Összetevők**: rclone, restic és GlimStone, azokkal a verziókkal, amelyeket ez a kiadás hoz. Minden szám a saját projektje legújabb kiadását nyitja meg.
- **Súgó**: a **Kézikönyv** megnyitja ezt a dokumentációt, a **Hibajelentés** pedig letölt egy kitakart ZIP-et egy GitHub-hibajegyhez. Belépési jelszó kell hozzá.
- **Névjegy**: a projekt, a licence és az, hogyan érhető el a szerző.
