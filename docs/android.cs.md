# Aplikace pro Android

Aplikace pro Android ti dá do telefonu všechny servery BombVault z tvé skupiny. Začíná seznamem tvých serverů, nad kterým je protokol aktivit všech z nich, tytéž řádky, jaké ukazuje Přehled, a po klepnutí na server otevře jeho zobrazení pro telefon. Sama aplikace nic nezálohuje.

![Úvodní obrazovka aplikace: nahoře protokol aktivit všech serverů, pod ním seznam serverů.](assets/screenshots/android/start-dark.png#only-dark)
![Úvodní obrazovka aplikace: nahoře protokol aktivit všech serverů, pod ním seznam serverů.](assets/screenshots/android/start-light.png#only-light)

## Získání aplikace {#install}

- **Nastavení, Aplikace:** karta aplikace pro Android nabízí APK pro vydání, které tvůj server provozuje, s QR kódem k naskenování z telefonu a odkazuje na záznam v F-Droidu.
- **APK:** každé vydání má na své stránce soubor `bombvault-android.apk` a [tento odkaz](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) vždy stáhne nejnovější sestavení. Aplikace vyžaduje Android 10 nebo novější a Android se jednou zeptá, zda aplikace, kterou soubor otevři, smí instalovat aplikace.
- **Google Play:** [BombVault na Google Play](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). Je podepsaný stejným klíčem jako APK, takže jedno lze nainstalovat přes druhé.
- **F-Droid:** [BombVault na F-Droidu](https://f-droid.org/packages/bombvault.halleluja.design/). F-Droid sestavuje aplikaci sám ze zdrojového kódu a podepisuje ji vlastním klíčem, proto tam nové vydání dorazí o pár dní později. Pokud chceš přejít mezi aplikací z F-Droidu a APK, nejdřív tu druhou odinstaluj.

Spáruj aplikaci se servery ve verzi 9.7.0 nebo novější. Server se starší verzí může být ve stejné skupině, ale telefon u sebe ukáže jako obyčejnou instanci a aplikace čte aktivitu tohoto serveru až po přihlášení.

## Párování QR kódem {#pairing}

1. Na kterémkoli serveru své skupiny otevři **Nastavení, Párování** a zvol **Zobrazit frázi**. Objeví se dvanáct slov a vedle nich QR kód.
2. V aplikaci klepni na **Naskenovat QR kód** a namiř telefon na kód. Slova můžeš také vložit nebo napsat.
3. Než aplikace cokoli uloží, vypíše servery dané skupiny. **Přidat všech** přidá každý z nich.
4. Telefon pak čeká v kartě **Čeká na schválení** v části **Nastavení, Párování** na serverech skupiny. Na jednom z nich stiskni **Schválit** a aplikace ukáže servery jako **Připojeno**. Samotná slova žádné nové zařízení nepustí, viz [Párování instancí](offsite-recovery.md#pairing).

Telefon se pak připojí ke skupině jako další instance. Co na jednotlivých serverech běží, čte přes skupinu bez přihlášení, doma přímo a mimo domov přes relay. Jak funguje samotná skupina, popisuje [Párování instancí](offsite-recovery.md#pairing).

Aplikace se ke skupině připojuje přes relay, i doma. Pokud je tvoje instance nastavená na **Bez přeposílače**, vyber v **Nastavení, Párování** relay dřív, než kód naskenuješ.

## Mimo domov {#away}

Aplikace zkusí server nejdřív na jeho vlastní adrese. Když neodpoví, třeba v mobilní síti, otevře rozhraní serveru místo toho přes relay skupiny. Stejně se otevře server skupiny, jehož adresu aplikace ještě nezná. Pokud neodpoví ani adresa, ani relay, uvede to úvodní obrazovka na kartě serveru.

Přes relay stránka dosáhne na to, na co spárovaný telefon dosáhne doma, jak je popsáno níže. Přihlášení heslem a ukládání souborů fungují jen na vlastní adrese serveru. Ukazatele průběhu se obnovují každé dvě sekundy, ne průběžně. Soubory rozhraní zůstanou po první návštěvě v telefonu, takže se další návštěvy načtou rychleji. Server starší než 10.0.0 se otevře jen na vlastní adrese.

Aplikace přijme odpověď jen tehdy, když ji server podepsal klíčem, který si aplikace připnula při prvním setkání s tímto serverem. Odpoví-li server později jiným klíčem, úvodní obrazovka ukáže otisk nového klíče a stránka se otevře až poté, co mu důvěřuješ.

## Přepínání serverů {#switch}

Když je server otevřený, nahoře v jeho přehledu stojí jeho název a před ním šipka zpět. Šipka vede do přehledu aplikace, na úvodní obrazovku, která vypíše každý server, který aplikace zná, s jeho stavem: **Připojeno**, **Nepřipojeno**, **Je nutné přihlášení** nebo **Zkontrolovat certifikát**. Server skupiny, který neodpovídá, je **Neaktivní**, šedý a s údajem, kdy ho skupina viděla naposledy, a server, od kterého aplikace ještě nic neslyšela, ukazuje **Ověřuje se**. Při každém připojení aplikace načte seznam skupiny z jedné z jejích instancí, takže v seznamu je i instance, kterou přes relay nikdy nepotkala, třeba taková, která byla vypnutá, když se telefon ke skupině připojoval. Klepnutím na jiný ho tam otevřeš, doma přímo a jinak přes relay.

## Přihlášení na spárovaném telefonu {#sign-in}

Telefon spárovaný s tvou skupinou otevře každý z jejích serverů rovnou přihlášený. Před načtením stránky si u daného serveru přes skupinu vyžádá relaci a server ji vydá jen členovi, který je telefonem.

Spárovaný telefon nedostane všechno, co dává heslo. Jeho relace sahá k pevnému seznamu toho, co aplikace ukazuje: přehled, běhy a protokol aktivit, zálohy k prohlížení, spuštění, kontrole a obnově, anomálie, kontrolu aktualizací a stránku Instance k prohlížení, bez přijatých repozitářů a zdrojů stahování jejích členů. Na stránkách záloh a položek může také zařadit položku do plánu nebo ji z něj vyřadit, odmítnout ji, označit zálohu štítkem, odstranit zbylé snímky stromu ZFS a hledat položky v úložišti záloh. Přidání položky zůstává u webového rozhraní, protože nová položka se vybírá ze složek serveru. Cíle, servery ZFS a příkazy se vrací bez adres, přihlašovacích údajů a tajemství.

Obnova, která nahrazuje originál, nejdřív zazálohuje aktuální stav: kontejner, VM, sadu složek, celý stack Compose s jeho složkou projektu, plugin flashe (zálohuje se flash) a výpis databáze importovaný do živé databáze (zálohuje se kontejner). Když se tato záloha nepovede, nic se nenahradí. Obnova do složky, stejně jako výpis databáze uložený do složky, jde do nové složky uvnitř složky pro obnovu nastavené v **Nastavení, Obnova** a okno jinou nenabídne.

V **Další zdroje** otevře **Ze staré složky se zálohami** repozitář jiné instance s jejím klíčem nebo sadou pro obnovu. Repozitář v síti se otevře s přihlašovacími údaji, které zadáš: platí jen pro tuto relaci a nikdy se neposílají zpět. Složka na serveru se otevře jen zevnitř složky pro obnovu a každá položka se vrátí jako soubory v nové složce právě tam: kontejner ani VM se z telefonu znovu nevytvoří. **Import z pluginu Appdata.Backup** a **Úlohy z Duplicati, Duplicacy nebo Borg** potřebují přihlášení přímo na serveru, protože čtou složky kdekoli na serveru nebo vytvářejí cíle a přihlašovací údaje.

Anomálie potvrzená nebo označená jako očekávaná na telefonu drží staré zálohy, dokud se někdo nepřihlásí heslem a nezvolí **Přestat uchovávat staré zálohy** mezi uzavřenými nálezy. Klíče, sada pro obnovu, úschova klíčů, nastavení a mazání záloh zůstávají u přihlášení přímo na serveru a všechno ostatní odpoví, že toto přihlášení potřebuje. Přes relay platí stejný seznam, i na serveru bez hesla.

Každý telefon, který skupina pustila dovnitř, se přihlásí sám a žádný přepínač pro to není. Reset hesla odhlásí všechny telefony a ty se pak samy přihlásí znovu. Chceš-li jeden telefon nechat venku, odeber ho na stránce Instance.

## Certifikáty {#certificates}

Samopodepsanému certifikátu se důvěřuje jednou podle jeho otisku SHA-256. Když server později ukáže jiný, aplikace tě upozorní a otevře ho až poté, co novému certifikátu důvěřuješ.

## Telefon na stránce Instance {#instances}

Telefon dostane na stránce Instance každého serveru ve skupině vlastní kartu, označenou jako aplikace pro Android a pojmenovanou podle názvu, který jsi telefonu dal. Nemá vysvědčení, protože nic nezálohuje. **Odebrat** ho ze stránky odstraní a hned ukončí jeho relaci, stejně jako vypnutí **Dotázat se na tuto instanci** v části **Sledování** v jeho podrobnostech. Telefon slova dál zná, takže se znovu objeví, když se jeho aplikace otevře, ale vypnutý, a relaci nedostane, dokud ho někdo nezapne. U ztraceného telefonu odeber jeho kartu na každém serveru nebo nech každou instanci opustit skupinu přes **Opustit skupinu** a spáruj je znovu s novými slovy.

Telefon spárovaný před verzí 10.0.0 začne své požadavky podepisovat při první návštěvě po aktualizaci a každý server si ponechá první klíč, který pro telefon dostane. Pokud je mu někdo jiný, kdo zná slova skupiny, v patách a telefon je offline, takový server telefon od té chvíle odmítá a aplikace ho už nemůže otevřít přes relay. Oprava: přihlas se k tomu serveru v prohlížeči, na kartě telefonu na stránce Instance zvol **Zapomenout klíč**, potom **Potvrdit zapomenutí** a aplikaci otevři znovu. Server si při dalším požadavku převezme vlastní klíč telefonu. Pokud je telefon odmítnut znovu, slova má někdo jiný: nech každou instanci **Opustit skupinu** a spáruj je znovu s novými slovy, stejně jako u ztraceného telefonu.

## Uzly {#nodes}

O [uzly](nodes.md) se staráš ve webovém rozhraní. Relace spárovaného telefonu na ně nedosáhne, takže aplikace neukazuje karty uzlů na stránce Instance, kartu **Uzly** v Přehledu ani sekce uzlů pod **Zálohy** a **Zobrazit frázi** v okně **Přidat** odpoví, že potřebuje přihlášení přímo na serveru. Chceš-li přidat uzel, změnit, kam jdou jeho zálohy, nebo obnovit některou z jeho položek, otevři server v prohlížeči a přihlas se heslem.

## Nastavení {#settings}

Ozubené kolo vedle plusu otevře nastavení aplikace:

- jazyk a název, pod kterým se telefon zobrazuje na stránce Instance (prázdné pole znamená model telefonu),
- vzhled, který se řídí prvním serverem v seznamu, dokud si nenastavíš vlastní, a animace, které mají vlastní nastavení,
- kartu Verze, která uvádí obchod, odkud přicházejí aktualizace (Google Play, F-Droid nebo GitHub Releases), a pod **Novinky** otevře poznámky této verze, a kartu Komponenty,
- hlášení ke zkopírování, když hlásíš problém. Neobsahuje žádnou adresu, název ani frázi,
- kartu O aplikaci se zásadami ochrany osobních údajů,
- **Odebrat všechny servery**, které z aplikace odebere všechny servery a opustí skupinu. Každý server, na který telefon ještě dosáhne, ho odebere ze své stránky Instance.

## Stahování a nahrávání {#files}

Relace spárovaného telefonu ukládá jen jeden druh souboru: výpis databáze se stáhne do složky Stažené soubory v telefonu, když aplikace otevře server na jeho vlastní adrese. Pro všechno ostatní se nejdřív přihlas heslem na vlastní adrese serveru. Po takovém přihlášení se exporty, sady pro obnovu a ZIPy flashe ukládají do složky Stažené soubory v telefonu, stejně jako z prohlížeče, a import nastavení otevře výběr souborů v telefonu. Přes relay se nic neukládá.

## Na dotykové obrazovce {#touch}

Pod prstem nic nereaguje na najetí, takže ovládací prvek při podržení zeslábne a tlačítko s logem značky se rozsvítí barvou značky, dokud prst nezvedneš. Dlouhý stisk tlačítka se počítá jako pomalé klepnutí a neotevře nabídku odkazu. Klepnutí na zašedlé tlačítko ukáže, proč je zašedlé, dokud neklepneš jinam.

## Místo toho v prohlížeči {#browser}

Chrome a Edge umí webové rozhraní BombVault nainstalovat jako aplikaci ve vlastním okně, v telefonu stejně jako v počítači. Nic se neukládá do mezipaměti, takže se aktualizace projeví hned.

## Soukromí {#privacy}

Aplikace nemá účty, reklamy ani analytiku a na pozadí nic nespouští. Její [zásady ochrany osobních údajů](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) uvádějí, co ukládá a co kam odesílá.
