# Aplikace pro Android

Aplikace pro Android umí dvě věci a ty můžeš používat jednu z nich nebo obě. Zálohuje samotný telefon s jeho aplikacemi a složkami a ovládá instance BombVault tvé skupiny. Při prvním otevření se zeptá, jestli chceš **Zálohovat tento telefon**, **Ovládat instanci**, nebo obojí. To druhé můžeš přidat později v nastavení.

Dole jsou karty **Přehled**, **Záloha**, **Obnova**, **Historie** a **Instance**. Přehled ukazuje poslední a příští zálohu, jak se daří tvým instancím, a v části **Tohle čeká na tebe** to, co ještě zbývá, třeba záchranný klíč, který sis zatím nezapsal.

## Získání aplikace {#install}

- **Nastavení, Aplikace:** karta aplikace pro Android nabízí APK pro vydání, které tvůj server provozuje, s QR kódem k naskenování z telefonu a odkazuje na záznam v F-Droidu.
- **APK:** každé vydání má na své stránce soubor `bombvault-android.apk` a [tento odkaz](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) vždy stáhne nejnovější sestavení. Aplikace vyžaduje Android 10 nebo novější a Android se jednou zeptá, zda aplikace, kterou soubor otevřeš, smí instalovat aplikace.
- **Google Play:** [BombVault na Google Play](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). Je podepsaný stejným klíčem jako APK, takže jedno lze nainstalovat přes druhé.
- **F-Droid:** [BombVault na F-Droidu](https://f-droid.org/packages/bombvault.halleluja.design/). F-Droid sestavuje aplikaci sám ze zdrojového kódu a podepisuje ji vlastním klíčem, proto tam nové vydání dorazí o pár dní později. Pokud chceš přejít mezi aplikací z F-Droidu a APK, nejdřív tu druhou odinstaluj.

Spáruj aplikaci se servery ve verzi 9.7.0 nebo novější. Server se starší verzí může být ve stejné skupině, ale telefon u sebe ukáže jako obyčejnou instanci.

## BombVault v telefonu {#phone}

BombVault běží přímo v telefonu a nepotřebuje k tomu žádný server. Telefon musí mít 64bitový procesor ARM. restic a rclone jsou součástí aplikace a každá záloha je zašifrovaná.

Dokud BombVault běží, vidíš oznámení, díky kterému ho Android neukončí. Po restartu telefonu se spustí sám. Android se jednou zeptá, jestli smí posílat oznámení.

### Místo uložení {#storage}

Vybereš ho v části **Nastavení, Místo uložení**:

- **V tomto telefonu:** složka v paměti telefonu, na SD kartě nebo na USB disku.
- **V síti:** SMB, SFTP nebo WebDAV.
- **V cloudu:** Google Drive, OneDrive, Dropbox a další s přihlášením v prohlížeči, služby jako MEGA a Proton Drive s tvými přihlašovacími údaji, jiné s klíčem API nebo tokenem z tvého účtu a Nextcloud, ownCloud, OpenCloud, OxiCloud nebo Seafile na tvém vlastním serveru. Když má tvůj účet dvoufázové přihlášení, můžeš u služeb MEGA, Proton Drive, iCloud Drive a Internxt zadat i kód.
- **Objektové úložiště:** Amazon S3, Backblaze B2, Azure Blob Storage, OpenStack Swift a mnoho dalších, k tomu **Vlastní S3** pro jakoukoli jinou službu, která funguje jako S3.

Než BombVault něco uloží, vyzkouší připojení, takže špatnou adresu nebo heslo poznáš hned. Když dochází místo, řekne ti to přehled a **Uvolnit místo** vypíše zálohy, které můžeš smazat. Chráněné zálohy a ta nejnovější vždy zůstanou.

### Aplikace, složky a plány {#plans}

Na kartě **Záloha** vybíráš aplikace a složky a také to, co dalšího se má z telefonu zálohovat: uložené sítě Wi-Fi, SMS, seznam hovorů a kontakty. Hlavní plán zálohuje všechno podle rozvrhu, který nastavíš. Když chceš, počká na Wi-Fi, na nabíječku nebo na dostatečně nabitou baterii. Můžeš si přidat vlastní plány pro aplikace, složky nebo telefon a taky plán, který maže zálohy dávno odinstalovaných aplikací. Dlaždice **Zálohovat teď** v rychlém nastavení spustí zálohu, aniž bys aplikaci otevřel.

S rootem se zálohují i oprávnění každé aplikace. Když je u některé vynechat chceš, klepni na ni v seznamu. Aplikace, které v telefonu byly už od začátku, se nezálohují. BombVault vynechává i sám sebe, jeho nastavení jde do zálohy samo.

SMS, seznam hovorů a kontakty potřebují také root, protože aplikace Android o žádné z těchto oprávnění nežádá. Přijaté i odeslané textové zprávy se zálohují, obrázky a jiné přílohy ne. Kontakty, které patří k účtu, třeba Google, se vrátí s jeho synchronizací, proto BombVault bere jen ty, které jsou pouze v telefonu. Skupiny kontaktů se nezálohují.

Poslední tři zálohy každé aplikace a všechny zálohy složky zůstávají, dokud si v plánu nezvolíš vlastní počet. V části **Historie** můžeš k záloze napsat poznámku a chránit ji. Chráněná záloha zůstane, ať je počet jakýkoli.

Když záloha selže nebo je po termínu, BombVault ti pošle oznámení. Každý druh oznámení můžeš vypnout v nastavení aplikace v části Vzhled. Pokud zálohuješ na flash disk nebo kartu, která není zasunutá, záloha počká a spustí se do minuty po zasunutí.

S rootem BombVault aplikaci zastaví, zatímco čte její data, aby se nic nezměnilo uprostřed. V Androidu 13 a novějším si aplikace ponechá budíky i naplánované úlohy. Ve starších verzích je Android pozdrží, dokud aplikaci znovu neotevřeš, takže tam po záloze jednou otevři svůj komunikátor a budík.

### Přístup {#access}

**Nastavení, Přístup** ukazuje, co BombVault v telefonu smí:

- **Všechny soubory:** bez toho BombVault tvé složky nevidí. Android otevře stránku, kde to povolíš.
- **Root:** Android nedovolí žádné aplikaci číst data jiné, takže se bez rootu zálohují jen aplikace samotné. S rootem se přidají jejich nastavení, účty a uložené hry a také sítě Wi-Fi, SMS, seznam hovorů a kontakty. Správce rootu se tě zeptá jednou a na stejné stránce root zase vypneš. Někteří správci rootu, třeba APatch a KernelSU, se neptají. Povol BombVault nejdřív v jejich seznamu aplikací.
- **Shizuku:** instaluje obnovené aplikace bez rootu a bez dotazu u každé z nich. Po každém restartu telefonu ho spouštíš sám. Aplikace vypíše varianty, ze kterých si můžeš vybrat, a otevře tu zvolenou. Samotné [Shizuku](https://shizuku.rikka.app/download/) mělo poslední vydání v květnu 2025. Forky, o které se stále někdo stará, například [Shizuku-Next](https://github.com/rushiranpise/Shizuku-Next) a [ten od HSSkyBoy](https://github.com/HSSkyBoy/Shizuku), fungují také a novějším verzím Androidu vyhovují lépe.
- **Optimalizace baterie:** pro BombVault ji vypni, jinak může Android noční zálohu ukončit.
- **Pravidla telefonu pro pozadí:** telefony Xiaomi, OnePlus, OPPO, vivo, Huawei, Samsung a Asus mají vlastní pravidla pro aplikace na pozadí. Tlačítko tě tam zavede. Povol BombVault, jinak se plánovaná záloha nemusí spustit.

### Obnovovací klíč {#key}

Klíč tvoří dvanáct slov. V části **Nastavení, Obnovovací klíč** si je napiš na papír a lístek dobře uschovej. Bez nich zálohu po ztrátě telefonu nikdo neotevře, ani ty. Než to aplikace odškrtne, zeptá se tě na tři z těch slov.

### Obnovení {#restore}

Na kartě **Obnova** vybereš zálohu a vrátíš všechno, všechny aplikace, všechny složky nebo jednotlivé položky. Rozhodneš, které části aplikace se vrátí a jestli půjdou na původní místo, nebo do složky podle tvého výběru. Bez rootu se Android ptá u každé aplikace, kterou instaluje, pokud neběží Shizuku.

Data aplikace se vrátí přesně tak, jak byla zálohována, a co si aplikace uložila od té doby, je pryč. Soubory ve sdílených složkách aplikace, třeba obrázky z komunikátoru, zůstanou. Sítě Wi-Fi se vrátí v Androidu 11 a novějším. SMS, hovory a kontakty se přidají k tomu, co v telefonu je, a nic se neobjeví dvakrát.

Když aplikace na tomto telefonu neběží, BombVault to řekne dřív, než začneš. Když znovu nainstaluješ aplikaci, která má v záloze ještě data, oznámení nabídne jejich vrácení. K tomu je potřeba root.

S rootem můžeš převzít i ID zařízení, které aplikace znají. Telefon se pak na konci jednou restartuje.

### Přechod na nový telefon {#move}

Nainstaluj aplikaci do nového telefonu a klepni na **Přenést ze starého telefonu**. Zasuň SD kartu nebo USB disk, nebo se připoj k místu, kde záloha leží. Potom zadej dvanáct slov starého telefonu. BombVault ukáže, co našel, a ty přeneseš všechno nebo výběr, i se svými plány a nastavením.

## Párování QR kódem {#pairing}

1. Na kterémkoli serveru své skupiny otevři **Nastavení, Párování** a zvol **Zobrazit frázi**. Objeví se dvanáct slov a vedle nich QR kód.
2. V aplikaci otevři **Nastavení, Instance** a klepni na **Spárovat instanci**. Klepni na **Naskenovat QR kód** a namiř telefon na kód, nebo slova vlož či napiš. Při prvním otevření skeneru si Android řekne o přístup k fotoaparátu.
3. Telefon pak čeká v kartě **Čeká na schválení** v části **Nastavení, Párování** na serverech skupiny. Na jednom z nich stiskni **Schválit**. Samotná slova žádné nové zařízení nepustí, viz [Párování instancí](offsite-recovery.md#pairing).

Telefon se připojí ke skupině jako další instance a dostane všechny její servery. Co na jednotlivých serverech běží, čte přes skupinu bez přihlášení, doma přímo a mimo domov přes relay. Jak funguje samotná skupina, popisuje [Párování instancí](offsite-recovery.md#pairing).

Aplikace se ke skupině připojuje přes její relay, i doma. Pokud mají tvoje instance relay nastavené na **Vlastní server**, naskenuj kód: obsahuje adresu relay, kterou samotných dvanáct slov nemá. U volby **Tato instance** přejde telefon spolu s tvými instancemi na toto relay a dokud nefunguje, používá **ParleyPort**.

**Odpárovat** vedle instance ji z telefonu odebere. Když odebereš poslední, telefon skupinu opustí.

## Mimo domov {#away}

Aplikace zkusí server nejdřív na jeho vlastní adrese. Když neodpoví, třeba v mobilní síti, otevře rozhraní serveru místo toho přes relay skupiny. Stejně se otevře server skupiny, jehož adresu aplikace ještě nezná. Pokud neodpoví ani adresa, ani relay, ukáže ho karta **Instance** jako **Nedostupný**.

Přes relay stránka dosáhne na to, na co spárovaný telefon dosáhne doma, jak je popsáno níže. Přihlášení heslem a ukládání souborů fungují jen na vlastní adrese serveru. Ukazatele průběhu se obnovují každé dvě sekundy, ne průběžně. Soubory rozhraní zůstanou po první návštěvě v telefonu, takže se další návštěvy načtou rychleji. Server starší než 10.0.0 se otevře jen na vlastní adrese.

Aplikace přijme odpověď jen tehdy, když ji server podepsal klíčem, který si aplikace připnula při prvním setkání s tímto serverem. Odpoví-li server později jiným klíčem, aplikace ti ukáže otisk nového klíče a stránka se otevře až poté, co mu důvěřuješ.

## Přepínání instancí {#switch}

Karta **Instance** ukazuje vždy jednu instanci s jejími úlohami, posledními běhy a stavem **Připojeno** nebo **Nedostupný**. Úlohu tu můžeš spustit nebo běžící zrušit. Máš-li instancí víc, přepínáš klepnutím na název nahoře.

Klepni na **Otevřít celé rozhraní** a stránky instance se otevřou v okně, doma přímo a jinak přes relay. Zavřeš ho šipkou zpět vedle názvu instance.

## Přihlášení na spárovaném telefonu {#sign-in}

Telefon spárovaný s tvou skupinou otevře každý z jejích serverů rovnou přihlášený. Před načtením stránky si u daného serveru přes skupinu vyžádá relaci a server ji vydá jen členovi, který je telefonem.

Spárovaný telefon nedostane všechno, co dává heslo. Jeho relace sahá k pevnému seznamu toho, co aplikace ukazuje: přehled, běhy a protokol aktivit, zálohy k prohlížení, spuštění, kontrole a obnově, anomálie, kontrolu aktualizací a stránku Instance k prohlížení, bez přijatých repozitářů a zdrojů stahování jejích členů. Na stránkách záloh a položek může také zařadit položku do plánu nebo ji z něj vyřadit, odmítnout ji, označit zálohu štítkem, odstranit zbylé snímky stromu ZFS a hledat položky v úložišti záloh. Přidání položky zůstává u webového rozhraní, protože nová položka se vybírá ze složek serveru. Cíle, servery ZFS a příkazy se vrací bez adres, přihlašovacích údajů a tajemství.

Obnova, která nahrazuje originál, nejdřív zazálohuje aktuální stav: kontejner, VM, sadu složek, celý stack Compose s jeho složkou projektu, plugin flashe (zálohuje se flash) a výpis databáze importovaný do živé databáze (zálohuje se kontejner). Když se tato záloha nepovede, nic se nenahradí. Obnova do složky, stejně jako výpis databáze uložený do složky, jde do nové složky uvnitř složky pro obnovu nastavené v **Nastavení, Obnova** a okno jinou nenabídne.

V **Další zdroje** otevře **Ze staré složky se zálohami** repozitář jiné instance s jejím klíčem nebo sadou pro obnovu. Repozitář v síti se otevře s přihlašovacími údaji, které zadáš: platí jen pro tuto relaci a nikdy se neposílají zpět. Složka na serveru se otevře jen zevnitř složky pro obnovu a každá položka se vrátí jako soubory v nové složce právě tam: kontejner ani VM se z telefonu znovu nevytvoří. **Import z pluginu Appdata.Backup** a **Úlohy z Duplicati, Duplicacy nebo Borg** potřebují přihlášení přímo na serveru, protože čtou složky kdekoli na serveru nebo vytvářejí cíle a přihlašovací údaje.

Anomálie potvrzená nebo označená jako očekávaná na telefonu drží staré zálohy, dokud se někdo nepřihlásí heslem a nezvolí **Přestat uchovávat staré zálohy** mezi uzavřenými nálezy. Klíče, sada pro obnovu, úschova klíčů, nastavení a mazání záloh zůstávají u přihlášení přímo na serveru a všechno ostatní odpoví, že toto přihlášení potřebuje. Přes relay platí stejný seznam, i na serveru bez hesla.

Každý telefon, který skupina pustila dovnitř, se přihlásí sám a žádný přepínač pro to není. Reset hesla odhlásí všechny telefony a ty se pak samy přihlásí znovu. Chceš-li jeden telefon nechat venku, odeber ho na stránce Instance.

## Certifikáty {#certificates}

Samopodepsanému certifikátu se důvěřuje jednou podle jeho otisku SHA-256. Aplikace se zeptá, když poprvé otevřeš celé rozhraní serveru. Když server později ukáže jiný, aplikace tě upozorní a otevře ho až poté, co novému certifikátu důvěřuješ.

## Telefon na stránce Instance {#instances}

Telefon dostane na stránce Instance každého serveru ve skupině vlastní kartu, označenou jako aplikace pro Android a s názvem, který má telefon v nastavení Androidu. Nemá vysvědčení, protože si telefon své zálohy nechává pro sebe. **Odebrat** ho ze stránky odstraní a hned ukončí jeho relaci, stejně jako vypnutí **Dotázat se na tuto instanci** v části **Sledování** v jeho podrobnostech. **Odebrat** také zruší přihlášení, které telefon dostal k přijímacímu serveru na tomto serveru. Jeho zálohy tam zůstanou, a jakmile telefon znovu zapneš, může se k přijímacímu serveru přihlásit ze svého přehledu. Při vypnutí telefonu toto přihlášení zůstane. Telefon slova dál zná, takže se znovu objeví, když se jeho aplikace otevře, ale vypnutý, a relaci nedostane, dokud ho někdo nezapne. U ztraceného telefonu odeber jeho kartu na každém serveru nebo nech každou instanci opustit skupinu přes **Opustit skupinu** a spáruj je znovu s novými slovy. Opuštění skupiny zruší i přihlášení všech jejích telefonů k přijímacím serverům.

Telefon spárovaný před verzí 10.0.0 začne své požadavky podepisovat při první návštěvě po aktualizaci a každý server si ponechá první klíč, který pro telefon dostane. Pokud je mu někdo jiný, kdo zná slova skupiny, v patách a telefon je offline, takový server telefon od té chvíle odmítá a aplikace ho už nemůže otevřít přes relay. Oprava: přihlas se k tomu serveru v prohlížeči, na kartě telefonu na stránce Instance zvol **Zapomenout klíč**, potom **Potvrdit zapomenutí** a aplikaci otevři znovu. Server si při dalším požadavku převezme vlastní klíč telefonu. Pokud je telefon odmítnut znovu, slova má někdo jiný: nech každou instanci **Opustit skupinu** a spáruj je znovu s novými slovy, stejně jako u ztraceného telefonu.

## Uzly {#nodes}

O [uzly](nodes.md) se staráš ve webovém rozhraní. Relace spárovaného telefonu na ně nedosáhne, takže aplikace neukazuje karty uzlů na stránce Instance, kartu **Uzly** v Přehledu ani sekce uzlů pod **Zálohy** a **Zobrazit frázi** v okně **Přidat** odpoví, že potřebuje přihlášení přímo na serveru. Chceš-li přidat uzel, změnit, kam jdou jeho zálohy, nebo obnovit některou z jeho položek, otevři server v prohlížeči a přihlas se heslem.

## Nastavení {#settings}

Ozubené kolo otevře nastavení aplikace. Kromě místa pro zálohy, rozvrhu, záchranného klíče, přístupu a instancí tam najdeš:

- **Vzhled:** světlý nebo tmavý režim, barvy, rohy, popisky, animace a další. Vzhled platí jen pro tento telefon a tvé instance nechá být. Vrátíš tu i zavřená upozornění.
- **Zámek aplikace:** při otevření aplikace chce zámek obrazovky, klidně i otisk prstu nebo obličej, a po době, kterou si zvolíš, znovu.
- **Dlaždice „Zálohovat teď“:** přidá dlaždici do rychlého nastavení.
- **Záloha nastavení:** uloží tvé instance a nastavení aplikace do souboru a zase je vrátí. S heslem je celý soubor zašifrovaný a může obsahovat i přihlašovací údaje. Než se něco nahradí, aplikace ukáže, co v souboru je. Karta **Automatické zálohy** takový soubor sama uloží každých pár dní a ponechá jich tolik, kolik nastavíš.
- **Info:** verze, **Novinky**, komponenty a **Hlášení o chybě** k uložení jako soubor ZIP, když se něco pokazí. Neobsahuje žádné heslo, klíč ani frázi.

Aplikace mluví jazykem tvého telefonu.

## Stahování a nahrávání {#files}

Relace spárovaného telefonu ukládá jen jeden druh souboru: výpis databáze se stáhne do složky Stažené soubory v telefonu, když aplikace otevře server na jeho vlastní adrese. Pro všechno ostatní se nejdřív přihlas heslem na vlastní adrese serveru. Po takovém přihlášení se exporty, sady pro obnovu a ZIPy flashe ukládají do složky Stažené soubory v telefonu, stejně jako z prohlížeče, a import nastavení otevře výběr souborů v telefonu. Přes relay se nic neukládá.

## Na dotykové obrazovce {#touch}

Pod prstem nic nereaguje na najetí, takže ovládací prvek při podržení zeslábne a tlačítko s logem značky se rozsvítí barvou značky, dokud prst nezvedneš. Dlouhý stisk tlačítka se počítá jako pomalé klepnutí a neotevře nabídku odkazu. Klepnutí na zašedlé tlačítko ukáže, proč je zašedlé, dokud neklepneš jinam.

## Místo toho v prohlížeči {#browser}

Chrome a Edge umí webové rozhraní BombVault nainstalovat jako aplikaci ve vlastním okně, v telefonu stejně jako v počítači. Nic se neukládá do mezipaměti, takže se aktualizace projeví hned.

## Soukromí {#privacy}

Aplikace nemá účty, reklamy ani analytiku. Na pozadí běží jen kvůli zálohování telefonu, když o ně stojíš. Její [zásady ochrany osobních údajů](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) uvádějí, co ukládá a co kam odesílá.
