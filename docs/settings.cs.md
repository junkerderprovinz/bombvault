# Nastavení

**Nastavení** je patnáct dlaždic. Každá dlaždice je stránka karet a každá změna se zapíše hned, jak ji uděláš, s krátkým probliknutím ovládacího prvku, nebo zachvěním, když ji server odmítne. Několik oken si nechává tlačítko **Uložit**, protože uložení napůl hotového by nebylo bezpečné, například přihlášení nebo přihlašovací heslo. Vysvětlení najdeš v bublinách (i) vedle každého ovládacího prvku.

Stiskni `/` kdekoli v nastavení a prohledáš všechna, i podle názvů, které stránky měly v dřívějších verzích. Ctrl+K (na Macu Cmd+K) otevře rychlé hledání ve všech stránkách, nastaveních a položkách. Pořadí dlaždic se dá změnit pod **Vzhled**. Tam, kde by sloupec dlaždic vedle stránky stránku stlačil, třeba v okně široké asi 1200 pixelů, se dlaždice změní v pás nad stránkou, který se posouvá do stran. Na telefonu jsou dlaždice seznamem a každá otevře vlastní stránku.

![Nastavení s otevřenou dlaždicí Obecné.](assets/screenshots/getting-started/settings-rail-dark.png#only-dark)
![Nastavení s otevřenou dlaždicí Obecné.](assets/screenshots/getting-started/settings-rail-light.png#only-light)

Tato stránka vypisuje každou dlaždici a její karty a odkazuje na stránku, která každou z nich vysvětluje do hloubky.

## Obecné {#general}

- **Sekce** zapíná a vypíná každou sekci: **Kontejnery**, **VM**, **Flash**, **Složky**, **Datové sady ZFS** a **Autozáloha**. Sekce, která je vypnutá, se nezálohuje podle žádného plánu, ani podle vlastního plánu položky, a její položky se nepočítají. **Zálohovat nyní** pořád funguje. **Flash** se ukazuje jen na Unraidu.
    - **Automatické výpisy databází** platí pro každý kontejner. Cokoli, co se týká jednoho kontejneru, je na jeho stránce. Viz [Výpisy databází](backups.md#database-dumps).

## Vzhled {#look}

- **Vzhled**: **Jazyk** (42 jazyků), **Zobrazovat rychlosti v** (**MB/s** nebo **Mbit/s**), **Motiv** (**Tmavý**, **Světlý** nebo **Systémový**) s volbou **OLED** pod ním, která dá obrazovkám OLED a AMOLED opravdovou černou, dokud je vidět tmavý motiv, **Rohy**, **Animace** (**Vypnuto**, **Jemné**, **Divoké** nebo **Bouřlivé**), **Tichá oznámení**, která skrývají oznámení o úspěchu, například potvrzení uložení, a **Pořadí stránek nastavení**, kde dlaždici podržíš a přetáhneš na místo, nebo použiješ Alt a šipky.
- **Popisky**: kolik z ovládacího prvku se ukáže, zvlášť pro **Tlačítka**, **Postranní panel**, **Karty** a **Spodní panel**: **Text**, **Text a symbol**, **Symbol**, nebo **Reaktivní**, které ukáže jen symbol a slova vysune, když na něj ukážeš. **Postranní panel** ovlivňuje jen rozvržení na počítači a **Spodní panel** jen rozvržení v telefonu.
- **Barvy**: jedna **Barva zvýraznění**, nebo **Duhový režim**, kde každý řádek seznamu dostane vlastní barvu z palety osmi. Duhový režim přidává **Režim disko**, kde barvy pomalu přeplouvají na další, **Reaktivní režim**, kde se barva řádku ukazuje, jen když na něj ukážeš, běží nebo je vybraný, **Rotace barev** a samotnou **Barevnou paletu**. Kouzelná hůlka na začátku barev zvýraznění, **Barva systému**, převezme vlastní barvu tvého zařízení: Material You v aplikaci pro Android od Androidu 12 a systémovou barvu ve Firefoxu a Safari. Ukáže se jen tam, kde zařízení takovou barvu má.

BombVault drží vzhled na serveru. Prohlížeč, který přijde poprvé, ho převezme. **OLED** a **Barva systému** jsou výjimka: každé zařízení si je drží samo, protože závisí na jeho obrazovce. Když tvůj systém žádá méně pohybu, vždy to vyhraje nad **Animace**.

## Oznámení {#notifications}

**Oznámení** se souhrny, **Hlásit zálohy po termínu** a **Týdenní souhrn**, dále **Kanály**, seznam kanálů Unraid, ntfy, Gotify, Discord, Slack, Matrix, e-mail, Apprise, webhook a Healthchecks, každý s vlastním přepínačem, **Oznámit** a **Odeslat test**. Viz [Oznámení](notifications.md).

## Plán {#schedule}

**Týden**, **Úplná záloha**, **Plány podle sekcí**, **Kopie mimo lokalitu podle sekcí**, **Naplánované položky**, **Pořadí**, **Kontejnery** a **Klid před zálohou**. Viz [Plány](schedules.md).

## Cíle {#storage-locations}

- Seznam tvých cílů s **Přidat cíl**. Klik otevře stránku cíle, viz [Stránka cíle](offsite-recovery.md#location-page).
    - **Zobrazit také v postranním panelu** připne stránku Cíle do postranního panelu.
- **Přihlašovací údaje**: uložená přihlášení s výchozí hvězdičkou, viz [Přihlašovací údaje](offsite-recovery.md#sign-ins).
- **Cíle podle sekcí**: tok 3-2-1, kde je každý řádek přepínač, viz [Výchozí nastavení podle sekcí](offsite-recovery.md#placement-defaults).
- **Repozitáře**: repozitáře vytvořené pro jednotlivé položky, viz [Umístění podle položky](offsite-recovery.md#placement).
- **Jak dlouho uchovávat** ukáže **Co by odstranilo příští spuštění**, podle repozitáře a podle položky, než se to stane. Nic nemění a nic nezamyká, takže odpoví i za běhu zálohy.
- **Kopie mimo lokalitu**: jeden řádek na sekci s **Otestovat připojení**, **Replikovat nyní** a **Nastavit** nebo **Upravit**, a **Žádné kopie mimo lokalitu**, dokud žádná sekce nekopíruje mimo lokalitu, viz [Kopie mimo lokalitu](offsite-recovery.md#off-site-copies).
- **Šířka pásma mimo lokalitu**: **Limit nahrávání** a **Limit stahování** pro každou kopii. 0 znamená bez omezení.

Karta **Streamování**, která snižuje limit nahrávání, zatímco streamuje Plex, Jellyfin nebo Emby, sedí přímo na stránce Cíle.

## Obnova {#restore}

- **Složky pro obnovu**: **Výchozí složka pro obnovu** pro obnovu do složky, s **Podsložka pro každou sekci** a **Výjimka** pro každou sekci. Viz [Kam míří obnova do složky](restore.md#folders).
- **Registry kontejnerů**: přihlášení k soukromým registrům, například k image `ghcr.io` za sponzorskou závorou. Obnova je používá ke stažení chybějícího image a aktualizace po záloze ke zjištění novějšího. Veřejné image se stahují bez něj. **Přidat registr** nabízí veřejné registry, vlastní hostované, ty u cloudového poskytovatele a **Jiný registr** pro jakoukoli adresu.
- **Pro nouzové případy**: **Stáhnout sadu pro obnovu**, která vyžaduje přihlašovací heslo. Viz [Sada pro obnovu](offsite-recovery.md#recovery-kit).
    - Odkaz na stránku **Obnova**.

## Ověření {#verify}

- **Zkontrolovat zálohy**: výsledek posledního `restic check` pro každou sekci, s **Odemknout** a **Vyčistit** pod **Více** v každém řádku. **Odemknout** uvolní zastaralý zámek, ale ponechá ten, který se stále obnovuje, a **Vyčistit** použije pravidla uchovávání na požádání.
- **Automatické kontroly**: plánovaná kontrola obnovy s **Vzorek dat** a testovanými cíli, **Test spuštění**, který také obnoví jeden kontejner do izolované kopie a spustí ho, **Naplánované cvičení DR mimo lokalitu** a **Kontrola ochrany proti smazání**, plánovaný tamper test. Viz [Cvičení DR](offsite-recovery.md#dr-drills) a [Tamper test](offsite-recovery.md#tamper-test).
- **Anomálie**: rozpoznávání, citlivost a které nálezy pošlou zprávu. Viz [Anomálie](anomalies.md).

## Snímky {#snapshots}

- **Plány snímků** pořizují snímky datové sady ZFS, podsvazku btrfs nebo VM a nechávají si ty nejnovější. Plán odstraňuje jen snímky, které pořídil sám, a nikdy ne ten, který držíš nebo který má nový název.
- Odkaz na stránku **Snímky**, která vypisuje všechny snímky ZFS, btrfs a VM na serveru, i ty od jiných nástrojů. Tam je pořizuješ, přejmenováváš, držíš a mažeš. Snímek zůstává na stejném disku jako data a zmizí spolu s ním, takže zálohu nenahrazuje.
    - **Zobrazit také v postranním panelu** připne stránku Snímky do postranního panelu.

## Instance {#instances}

- **Více serverů** zapíná části skupiny: **Instance**, stránku s kartou pro každého člena, **Přijímač** a **Stažení**. Viz [Instance a role](offsite-recovery.md#roles).
    - Odkaz na stránku Instance, s částmi, které jsou zapnuté.
    - **Zobrazit také v postranním panelu** připne stránku Instance do postranního panelu.

## Zabezpečení {#security}

Karta **Přihlašování**:

- **Heslo**: přihlašovací heslo libovolné délky. Pod 12 znaků stránka navrhne delší. Změna nebo smazání žádá o současné a při zapnutém dvoufaktorovém ověření i o kód.
- **Dvoufaktorové ověření**: kód z aplikace autentizátoru navíc k heslu, s osmi záložními kódy zobrazenými jednou.
- **Přístupové klíče**: přihlášení klíčem v telefonu, notebooku nebo na bezpečnostní tyčince. Potřebují skutečné doménové jméno a certifikát, kterému prohlížeč důvěřuje.
- S nastaveným heslem jde **Vyžadovat přihlášení** vypnout, takže každý v tvé síti otevře BombVault bez něj. Co ukládá, zůstává zašifrované.
- **Adresa této instance**: na které BombVault otevíráš, třeba `https://bombvault.example.com`. Řídí se jí přístupové klíče a přihlašovací služby.

Karta **Šifrování**:

- Jestli heslo šifruje to, co si ukládá sám BombVault, a záchranné kódy, které to otevřou na jiném stroji. Viz [Jedno heslo na všechno](configuration.md#one-password).
- **Šifrovat zálohy**, ve výchozím stavu zapnuto.
- **Otevírat zálohy tvým heslem**, ve výchozím stavu zapnuto: po úplné ztrátě se k zálohám dostaneš jen se svým heslem. Karta říká, které cíle na něj ještě čekají. Viz [Otevírání záloh heslem](configuration.md#password-opens-backups).
- **Sada pro obnovu**: **Otevřít** vede do **Nastavení, Obnova**, kde si ji stáhneš.

Několik věcí vyžaduje přihlašovací heslo, například sada pro obnovu a uložení klíčů u strážce. Viz [Bezpečnostní model](configuration.md#security-model).

## Párování {#pairing}

**Párování** s kartami kroků a **Vygenerovat frázi** nebo **Zadat frázi**. Jakmile má BombVault frázi, karta **Tato instance** obsahuje její jméno, **Zobrazit frázi** a **Změnit**, a stejná slova přivedou tvoje instance, tvoje telefony i ostatní aplikace z rodiny. **Opustit skupinu** vyjme BombVault ze skupiny. Spárování s tvými dalšími zařízeními a aplikacemi skončí. Pod ní jsou zařízení čekající na **Schválit**, členové jako karty ze stránky Instance, ostatní aplikace skupiny s přepínačem pro každé oprávnění mezi aplikacemi a **Vracet zálohy aplikacím** a karta **Přeposílač** se svými třemi podobami a **Co přeposílač vidí**. Viz [Párování instancí](offsite-recovery.md#pairing) a [Další aplikace ve skupině](offsite-recovery.md#fortress).

## Integrace {#integrations}

- **Server MCP**: klíče pro asistenty AI, **Vybrat klienta** a log každého klíče. Viz [Server MCP](mcp.md).
- **Tokeny API**: pojmenované tokeny pro skripty a dashboardy. Viz [Tokeny](api.md#tokens).
- **Služby**: **Home Assistant** přes MQTT, **Najít v síti** (mDNS jako `bombvault.local`) a **Zpřístupnit /metrics** pro Prometheus, s **Scrape token (volitelné)**. Viz [Home Assistant](api.md#home-assistant) a [Najít BombVault v síti](api.md#mdns).
- **Widget pro dashboard**: token jen pro čtení a adresa pro libovolný dashboard, který umí zobrazit iframe, například Homepage nebo Heimdall, jen s živým protokolem aktivity. Viz [Widget pro dashboard](api.md#dashboard-widget).
- **SSH k hostiteli**: veřejný klíč BombVaultu a **Otestovat připojení**, pro zálohy VM a datových sad ZFS a oznámení Unraidu. Viz [průvodce zálohou VM](vm-backup-ssh-setup.md).

## Aplikace {#apps}

- **Aplikace pro Android**: APK pro vydání, se kterým tvůj server běží, s QR kódem, a záznam v F-Droidu. Viz [Aplikace pro Android](android.md#install).
- **ParleyPort**: kontejner přeposílače s jeho šablonou pro Unraid a příkazem Dockeru, který ho spustí.
- **TollRoll**: jedna dlaždice na dashboardu Unraidu pro BombVault a ostatní aplikace tvé skupiny. Nainstaluj ho z Community Applications a nech ho vstoupit do skupiny. Aplikace čte přes skupinu a nepotřebuje žádný token. Viz [Další aplikace ve skupině](offsite-recovery.md#fortress).

## Systém {#system}

- **Automatické zálohy**: BombVault zálohuje vlastní nastavení každý den ve 03:00 a nechává si posledních sedm souborů. Dny, čas, počet a složka se nastavují na kartě. **Exportovat nastavení** a **Importovat nastavení** dělají totéž ručně: celá tvoje konfigurace jako přenosný soubor JSON, s přihlašovacími údaji nebo bez nich. Import nejdřív ukáže **Tento soubor obsahuje** a vynechá odkazy na cíle, které už neexistují. S nastaveným přihlašovacím heslem je jím soubor zamčený a přepínač **Přihlašovací údaje** určuje, jestli půjdou s ním. Viz [Přenosné nastavení](configuration.md#portable-settings-export-and-import).
- **Výkon**: **Vlákna procesoru**, **Limit velikosti mezipaměti** pro cache resticu pod `/config` a **Limit paměti na jednu zálohu**, měkký limit, který velkou zálohu zpomalí, místo aby ji nechal zabít pro nedostatek paměti.

## Info {#info}

- **Verze**: verze BombVaultu a jak jsou na tom aktualizace. **Hledat aktualizace** se zeptá GitHubu na nejnovější vydání. **Novinky** spočítá změny, které jsi ještě neviděl, a otevře okno, které je vypíše. Když čeká novější vydání, ukáže místo toho jeho poznámky a **Jak aktualizovat** otevře [Aktualizace](getting-started.md#update).
- **Komponenty**: rclone, restic a GlimStone ve verzích, které toto vydání přináší. Každé číslo otevře nejnovější vydání svého projektu.
- **Nápověda**: **Příručka** otevře tuto dokumentaci a **Hlášení chyby** stáhne vyčištěné ZIP pro issue na GitHubu. Vyžaduje přihlašovací heslo.
- **O aplikaci**: projekt, jeho licence a jak autora zastihnout.
