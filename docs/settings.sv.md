# Inställningar

**Inställningar** består av femton brickor. Varje bricka är en sida med kort, och varje ändring skrivs medan du gör den, med en kort blinkning på reglaget, eller ett skakande när servern nekar. Några fönster behåller en knapp **Spara** eftersom det vore osäkert att spara dem halvfärdiga, till exempel en inloggning eller inloggningslösenordet. Förklaringar finns i (i)-bubblorna bredvid varje reglage.

Tryck `/` var som helst i inställningarna för att söka i alla, även efter de namn sidorna hade i tidigare versioner. Ctrl+K (Cmd+K på Mac) öppnar snabbsök bland alla sidor, inställningar och poster. Brickornas ordning kan ändras under **Utseende**. Där en kolumn med brickor bredvid sidan skulle klämma ihop den, som i ett fönster på omkring 1200 pixlar, blir brickorna en list ovanför sidan som rullar i sidled. På en telefon är brickorna en lista, och var och en öppnar en egen sida.

![Inställningar med brickan Allmänt öppen.](assets/screenshots/getting-started/settings-rail-dark.png#only-dark)
![Inställningar med brickan Allmänt öppen.](assets/screenshots/getting-started/settings-rail-light.png#only-light)

Den här sidan listar varje bricka och dess kort, och länkar till sidan som förklarar var och en på djupet.

## Allmänt {#general}

- **Avsnitt** slår på eller av varje avsnitt: **Containers**, **VMs**, **Flash**, **Mappar**, **ZFS-datauppsättningar** och **Auto-säkerhetskopia**. Ett avsnitt som är av säkerhetskopieras inte enligt något schema, inte heller enligt en posts egen plan, och dess poster räknas inte. **Säkerhetskopiera nu** fungerar fortfarande. **Flash** visas bara på Unraid.
    - **Automatiska databasdumpar** gäller för alla containrar. Allt som rör en enda container finns på dess sida. Se [Databasdumpar](backups.md#database-dumps).

## Utseende {#look}

- **Utseende**: **Språk** (42 språk), **Visa hastigheter i** (**MB/s** eller **Mbit/s**), **Tema** (**Mörkt**, **Ljust** eller **System**) med **OLED** under, som ger OLED- och AMOLED-skärmar äkta svart så länge det mörka temat visas, **Hörn**, **Animation** (**Av**, **Subtil**, **Vild** eller **Stormig**), **Tysta aviseringar**, som döljer lyckade meddelanden som sparbekräftelser, och **Ordning på inställningssidorna**, där du håller en bricka och drar den på plats, eller använder Alt och piltangenterna.
- **Etiketter**: hur mycket av ett reglage som visas, separat för **Knappar**, **Sidofält**, **Flikar** och **Nedre fält**: **Text**, **Text och symbol**, **Symbol** eller **Reaktiv**, som visar bara symbolen och låter orden glida in när du pekar på den. **Sidofält** påverkar bara skrivbordslayouten och **Nedre fält** bara telefonlayouten.
- **Färger**: en **Accentfärg**, eller **Regnbågsläge**, där varje rad i en lista får sin egen färg från en palett på åtta. Regnbågsläget lägger till **Discoläge**, där färgerna sakta glider till nästa, **Reaktivt läge**, där en rads färg visas bara medan du pekar på den, den körs eller är vald, **Färgrotation** och själva **Färgpaletten**. Trollstaven först bland accentfärgerna, **Systemfärg**, tar enhetens egen färg: Material You i Android-appen från Android 12, och systemfärgen i Firefox och Safari. Den visas bara där enheten har en sådan färg.

BombVault sparar utseendet på servern. En webbläsare som kommer för första gången tar över det. **OLED** och **Systemfärg** är undantaget: varje enhet behåller dem för sig själv, eftersom de beror på dess skärm. När ditt system ber om mindre rörelse gäller det alltid före **Animation**.

## Aviseringar {#notifications}

**Aviseringar** med sammanfattningarna, **Rapportera försenade säkerhetskopior** och **Veckosammanfattning**, och **Kanaler**, en lista med Unraid-, ntfy-, Gotify-, Discord-, Slack-, Matrix-, e-post-, Apprise-, webhook- och Healthchecks-kanaler, var och en med egen omkopplare, **Avisera** och **Skicka test**. Se [Aviseringar](notifications.md).

## Schema {#schedule}

**Vecka**, **Total säkerhetskopia**, **Scheman per avsnitt**, **Externa kopior per avsnitt**, **Schemalagda poster**, **Ordning**, **Containers** och **Vila före säkerhetskopia**. Se [Scheman](schedules.md).

## Mål {#storage-locations}

- Listan över dina mål, med **Lägg till mål**. Ett klick öppnar ett måls sida, se [Ett måls sida](offsite-recovery.md#location-page).
    - **Visa även i sidofältet** fäster sidan Mål i sidofältet.
- **Inloggningar**: de sparade inloggningarna med standardstjärnan, se [Inloggningar](offsite-recovery.md#sign-ins).
- **Mål per avsnitt**: 3-2-1-flödet, där varje rad är en omkopplare, se [Standard per avsnitt](offsite-recovery.md#placement-defaults).
- **Arkiv**: repositorier som gjorts för enskilda poster, se [Placering per post](offsite-recovery.md#placement).
- **Hur länge det bevaras** visar **Vad nästa körning skulle ta bort**, per repositorium och per post, innan det händer. Det ändrar ingenting och låser ingenting, så det svarar även medan en säkerhetskopiering pågår.
- **Externa kopior**: en rad per avsnitt med **Testa anslutning**, **Replikera nu** och **Konfigurera** eller **Redigera**, och **Inga externa kopior** så länge inget avsnitt kopierar off-site, se [Externa kopior](offsite-recovery.md#off-site-copies).
- **Off-site-bandbredd**: **Uppladdningsgräns** och **Nedladdningsgräns** för varje kopia. 0 betyder obegränsat.

Kortet **Streaming**, som sänker uppladdningsgränsen medan Plex, Jellyfin eller Emby strömmar, finns på sidan Mål.

## Återställning {#restore}

- **Mappar för återställning**: **Standardmapp för återställning** för en återställning till en mapp, med **Undermapp per avsnitt** och ett **Undantag** per avsnitt. Se [Vart en återställning till en mapp går](restore.md#folders).
- **Container-register**: inloggningar för privata register, till exempel en `ghcr.io`-image bakom sponsring. En återställning använder dem för att hämta en saknad image, och en uppdatering efter säkerhetskopian för att leta efter en nyare. Publika images hämtas utan. **Lägg till register** erbjuder publika register, egna register, register hos en molnleverantör och **Annat register** för vilken adress som helst.
- **För nödfall**: **Ladda ner återställningskit**, som kräver ett inloggningslösenord. Se [Återställningskit](offsite-recovery.md#recovery-kit).
    - En länk till sidan **Återställning**.

## Verifiera {#verify}

- **Kontrollera säkerhetskopior**: resultatet av den senaste `restic check` per avsnitt, med **Lås upp** och **Rensa** under **Mer** på varje rad. **Lås upp** rensar ett gammalt lås och låter ett som fortfarande förnyas vara kvar, och **Rensa** tillämpar behållreglerna på begäran.
- **Automatiska kontroller**: den schemalagda återställningskontrollen med sitt **Dataurval** och sina testmål, **Starttest**, som också återställer en container till en isolerad kopia och startar den, den **Schemalagda off-site DR-övningen** och **Kontrollera raderingsskydd**, det schemalagda manipuleringstestet. Se [DR-övningar](offsite-recovery.md#dr-drills) och [Manipuleringstest](offsite-recovery.md#tamper-test).
- **Avvikelser**: upptäckt, känslighet och vilka fynd som skickar ett meddelande. Se [Avvikelser](anomalies.md).

## Ögonblicksbilder {#snapshots}

- **Scheman för ögonblicksbilder** tar ögonblicksbilder av en ZFS-datauppsättning, en btrfs-undervolym eller en VM och behåller de nyaste. Ett schema tar bara bort ögonblicksbilder som det självt har tagit, och aldrig en som du håller kvar eller har bytt namn på.
- En länk till sidan **Ögonblicksbilder**, som listar alla ZFS-, btrfs- och VM-ögonblicksbilder på servern, även dem från andra verktyg. Där tar du dem, byter namn på dem, håller kvar dem och tar bort dem. En ögonblicksbild ligger kvar på samma disk som dina data och går förlorad med den, så den ersätter inte en säkerhetskopia.
    - **Visa även i sidofältet** fäster sidan Ögonblicksbilder i sidofältet.

## Instanser {#instances}

- **Flera servrar** slår på delarna av en grupp: **Instanser**, sidan med ett kort för varje medlem, **Mottagare** och **Hämtning**. Se [Instanser och roller](offsite-recovery.md#roles).
    - En länk till sidan Instanser, med de delar som är på.
    - **Visa även i sidofältet** fäster sidan Instanser i sidofältet.

## Säkerhet {#security}

Kortet **Inloggning**:

- **Lösenord**: inloggningslösenordet, valfri längd. Under 12 tecken föreslår sidan ett längre. Att ändra eller ta bort det kräver det nuvarande och, med tvåfaktorsautentisering på, koden.
- **Tvåfaktorsautentisering**: en kod från en autentiseringsapp utöver lösenordet, med åtta återställningskoder som visas en gång.
- **Lösennycklar**: logga in med en nyckel på telefonen, laptopen eller en säkerhetsnyckel. De kräver ett riktigt domännamn och ett certifikat som webbläsaren litar på.
- När ett lösenord är satt kan **Kräv inloggning** stängas av, så att alla i ditt nätverk öppnar BombVault utan det. Det som sparas förblir krypterat.
- **Adress till den här instansen**: där du öppnar BombVault, till exempel `https://bombvault.example.com`. Lösennycklar och inloggningstjänster utgår från den.

Kortet **Kryptering**:

- Om lösenordet krypterar det som BombVault själv sparar, och återställningskoderna som öppnar det på en annan maskin. Se [Ett lösenord för allt](configuration.md#one-password).
- **Kryptera säkerhetskopior**, på som standard.
- **Öppna säkerhetskopior med ditt lösenord**, på som standard: efter en total förlust räcker ditt lösenord för att komma åt säkerhetskopiorna. Kortet säger vilka mål som fortfarande väntar på det. Se [Öppna säkerhetskopior med lösenordet](configuration.md#password-opens-backups).
- **Återställningskit**: **Öppna** leder till **Inställningar, Återställning**, där du laddar ner det.

Flera saker kräver ett inloggningslösenord, till exempel återställningskitet och nyckeldepositioner. Se [Säkerhetsmodell](configuration.md#security-model).

## Parkoppling {#pairing}

**Parkoppling** med stegkorten och **Skapa fras** eller **Ange fras**. När BombVault har en fras rymmer kortet **Den här instansen** dess namn, **Visa fras** och **Byt**, och samma ord tar in dina instanser, dina telefoner och familjens andra appar. **Lämna gruppen** tar ut BombVault ur gruppen. Parkopplingen med dina andra enheter och appar upphör. Under det kommer enheterna som väntar på **Godkänn**, medlemmarna som korten från sidan Instanser, gruppens andra appar med en brytare för varje behörighet mellan apparna och **Ge tillbaka säkerhetskopior till appar**, och kortet **Relä** med sina tre former och **Vad reläet ser**. Se [Parkoppla instanser](offsite-recovery.md#pairing) och [Andra appar i gruppen](offsite-recovery.md#fortress).

## Integrationer {#integrations}

- **MCP-server**: nycklar för AI-assistenter, **Välj en klient** och varje nyckels logg. Se [MCP-server](mcp.md).
- **API-token**: namngivna token för skript och instrumentpaneler. Se [Token](api.md#tokens).
- **Tjänster**: **Home Assistant** över MQTT, **Hitta i nätverket** (mDNS som `bombvault.local`) och **Exponera /metrics** för Prometheus, med en **Scrape-token (valfritt)**. Se [Home Assistant](api.md#home-assistant) och [Hitta BombVault i nätverket](api.md#mdns).
- **Dashboard-widget**: en skrivskyddad token och en adress för vilken instrumentpanel som helst som visar en iframe, till exempel Homepage eller Heimdall, med bara den levande aktivitetsloggen. Se [Dashboard-widget](api.md#dashboard-widget).
- **Värd-SSH**: BombVaults publika nyckel och **Testa anslutning**, för VM- och ZFS-säkerhetskopior och Unraid-aviseringar. Se [guiden för VM-säkerhetskopiering](vm-backup-ssh-setup.md).

## Appar {#apps}

- **Android-app**: APK-filen för den version din server kör med en QR-kod, och F-Droid-listningen. Se [Android-appen](android.md#install).
- **ParleyPort**: relä-containern med sin Unraid-mall och Docker-kommandot som startar den.
- **TollRoll**: en enda bricka på Unraids Dashboard för BombVault och de andra apparna i din grupp. Installera den från Community Applications och låt den gå med i gruppen. Den läser apparna genom gruppen och behöver inget token. Se [Andra appar i gruppen](offsite-recovery.md#fortress).

## System {#system}

- **Automatiska säkerhetskopior**: BombVault säkerhetskopierar sina egna inställningar varje dag kl. 03:00 och behåller de sju senaste filerna. Dagar, tid, antal och mapp ändras på kortet. **Exportera inställningar** och **Importera inställningar** gör samma sak för hand: hela din konfiguration som en portabel JSON-fil, med eller utan inloggningsuppgifterna. Importen visar först **Den här filen innehåller** och utelämnar länkar till mål som inte finns längre. När ett inloggningslösenord är satt är filen låst med det, och reglaget **Inloggningsuppgifter** avgör om de följer med. Se [Portabla inställningar](configuration.md#portable-settings-export-and-import).
- **Prestanda**: **CPU-trådar**, **Gräns för cachestorlek** för restics cache under `/config`, och **Minnesgräns per säkerhetskopia**, en mjuk gräns som får en stor säkerhetskopiering att gå långsammare i stället för att dödas för att minnet tar slut.

## Info {#info}

- **Version**: BombVaults version och hur det står till med uppdateringarna. **Sök efter uppdateringar** frågar GitHub efter den senaste utgåvan. **Nyheter** räknar de ändringar du inte sett än och öppnar ett fönster som listar dem. Väntar en nyare utgåva visar det i stället dess anteckningar, och **Så uppdaterar du** öppnar [Uppdatering](getting-started.md#update).
- **Komponenter**: rclone, restic och GlimStone i de versioner som den här utgåvan har med sig. Varje nummer öppnar den senaste utgåvan av sitt projekt.
- **Hjälp**: **Manual** öppnar den här dokumentationen, och **Felrapport** laddar ner en redigerad ZIP-fil för ett GitHub-ärende. Den kräver ett inloggningslösenord.
- **Om**: projektet, dess licens och hur du når upphovsmannen.
