# Instellingen

**Instellingen** zijn vijftien tegels. Elke tegel is een pagina met kaarten, en elke wijziging wordt opgeslagen terwijl je haar maakt, met een korte flits op het bedieningselement, of een schudding als de server haar weigert. Een paar vensters houden een knop **Opslaan**, omdat half opslaan onveilig zou zijn, zoals bij inloggegevens of het inlogwachtwoord. Uitleg staat in de (i)-bubbels naast elk bedieningselement.

Druk overal in de instellingen op `/` om ze allemaal te doorzoeken, ook op de namen die pagina's in eerdere versies hadden. Ctrl+K (Cmd+K op een Mac) opent snel zoeken in alle pagina's, instellingen en items. De volgorde van de tegels kan worden gewijzigd onder **Uiterlijk**. Waar een kolom met tegels naast de pagina haar zou samenknijpen, zoals in een venster van ongeveer 1200 pixels breed, worden de tegels een strook boven de pagina die zijwaarts scrolt. Op een telefoon zijn de tegels een lijst, en elke tegel opent een eigen pagina.

![Instellingen met de tegel Algemeen geopend.](assets/screenshots/getting-started/settings-rail-dark.png#only-dark)
![Instellingen met de tegel Algemeen geopend.](assets/screenshots/getting-started/settings-rail-light.png#only-light)

Deze pagina toont elke tegel en zijn kaarten, en linkt naar de pagina die elk ervan diepgaand uitlegt.

## Algemeen {#general}

- **Onderdelen** schakelt elk onderdeel in of uit: **Containers**, **VM's**, **Flash**, **Mappen**, **ZFS-datasets** en **Zelf-back-up**. Een onderdeel dat uitstaat, wordt volgens geen enkele planning geback-upt, ook niet volgens de eigen planning van een item, en zijn items tellen niet mee. **Nu back-up maken** werkt nog steeds. **Flash** verschijnt alleen op Unraid.
    - **Automatische databasedumps** geldt voor elke container. Alles wat één container raakt, staat op zijn pagina. Zie [Databasedumps](backups.md#database-dumps).

## Uiterlijk {#look}

- **Uiterlijk**: **Taal** (42 talen), **Snelheden tonen in** (**MB/s** of **Mbit/s**), **Thema** (**Donker**, **Licht** of **Systeem**) met **OLED** eronder, dat OLED- en AMOLED-schermen echt zwart geeft zolang het donkere thema te zien is, **Hoeken**, **Animatie** (**Uit**, **Subtiel**, **Wild** of **Razend**), **Stille meldingen**, die succesmeldingen zoals bevestigingen van opslaan verbergt, en **Volgorde van de instellingenpagina's**, waar je een tegel vasthoudt en op zijn plek sleept, of Alt en de pijltjestoetsen gebruikt.
- **Labels**: hoeveel van een bedieningselement wordt getoond, apart voor **Knoppen**, **Zijbalk**, **Tabbladen** en **Onderbalk**: **Tekst**, **Tekst en symbool**, **Symbool**, of **Reactief**, dat alleen het symbool toont en de woorden inschuift als je erop wijst. **Zijbalk** geldt alleen voor de desktopindeling en **Onderbalk** alleen voor de telefoonindeling.
- **Kleuren**: één **Accentkleur**, of **Regenboogmodus**, waarin elke rij van een lijst een eigen kleur uit een palet van acht krijgt. De Regenboogmodus voegt **Discomodus** toe, waarin de kleuren langzaam naar de volgende glijden, **Reactieve modus**, waarin de kleur van een rij alleen zichtbaar is terwijl je erop wijst, hij loopt of is geselecteerd, **Kleurrotatie** en het **Kleurenpalet** zelf. Het toverstafje aan het begin van de accentkleuren, **Systeemkleur**, neemt de eigen kleur van je apparaat over: Material You in de Android-app vanaf Android 12, en de systeemkleur in Firefox en Safari. Het verschijnt alleen waar het apparaat zo'n kleur heeft.

BombVault houdt het uiterlijk op de server. Een browser die voor het eerst komt, neemt het over. **OLED** en **Systeemkleur** zijn de uitzondering: elk apparaat houdt ze voor zichzelf, omdat ze van zijn scherm afhangen. Vraagt je systeem om minder beweging, dan wint dat altijd van **Animatie**.

## Meldingen {#notifications}

**Meldingen** met de samenvattingen, **Achterstallige back-ups melden** en de **Wekelijkse samenvatting**, en **Kanalen**, een lijst met Unraid-, ntfy-, Gotify-, Discord-, Slack-, Matrix-, e-mail-, Apprise-, webhook- en Healthchecks-kanalen, elk met een eigen schakelaar, **Melden** en **Test versturen**. Zie [Meldingen](notifications.md).

## Planning {#schedule}

**Week**, **Volledige back-up**, **Planningen per onderdeel**, **Off-site-kopieën per onderdeel**, **Geplande items**, **Volgorde**, **Containers** en **Rust voor de back-up**. Zie [Planningen](schedules.md).

## Bestemmingen {#storage-locations}

- De lijst met je bestemmingen, met **Bestemming toevoegen**. Een klik opent de pagina van een bestemming, zie [De pagina van een bestemming](offsite-recovery.md#location-page).
    - **Ook in de zijbalk tonen** zet de pagina Bestemmingen vast in de zijbalk.
- **Inloggegevens**: de opgeslagen inloggegevens met de standaardster, zie [Inloggegevens](offsite-recovery.md#sign-ins).
- **Bestemmingen per onderdeel**: de 3-2-1-stroom, waarin elke lijn een schakelaar is, zie [Standaarden per onderdeel](offsite-recovery.md#placement-defaults).
- **Repository's**: repository's die voor losse items zijn gemaakt, zie [Plaatsing per item](offsite-recovery.md#placement).
- **Hoe lang bewaren** toont **Wat de volgende uitvoering zou verwijderen**, per repository en per item, voordat het gebeurt. Het verandert niets en neemt geen lock, dus het antwoordt ook terwijl er een back-up loopt.
- **Offsite-kopieën**: één rij per onderdeel met **Verbinding testen**, **Nu repliceren** en **Instellen** of **Bewerken**, en **Geen off-site-kopieën** zolang geen enkel onderdeel off-site kopieert, zie [Off-site-kopieën](offsite-recovery.md#off-site-copies).
- **Off-site bandbreedte**: **Uploadlimiet** en **Downloadlimiet** voor elke kopie. 0 betekent onbeperkt.

De kaart **Streaming**, die de uploadlimiet verlaagt terwijl Plex, Jellyfin of Emby streamen, staat op de pagina Bestemmingen zelf.

## Herstel {#restore}

- **Herstelmappen**: de **Standaard herstelmap** voor een herstel naar een map, met **Submap per onderdeel** en een **Uitzondering** per onderdeel. Zie [Waar een herstel naar een map terechtkomt](restore.md#folders).
- **Container-registry's**: inloggegevens voor privéregistry's, zoals een `ghcr.io`-image achter een sponsorpoort. Een herstel gebruikt ze om een ontbrekende image op te halen, en een update na de back-up om een nieuwere te zoeken. Openbare images worden zonder opgehaald. **Registry toevoegen** biedt openbare registry's, zelfgehoste, die van een cloudprovider en **Andere registry** voor elk adres.
- **Voor noodgevallen**: **Herstelkit downloaden**, wat een inlogwachtwoord vereist. Zie [Herstelkit](offsite-recovery.md#recovery-kit).
    - Een link naar de pagina **Herstel**.

## Verificatie {#verify}

- **Back-ups controleren**: het resultaat van de laatste `restic check` per onderdeel, met **Ontgrendelen** en **Opschonen** onder **Meer** in elke rij. **Ontgrendelen** wist een verouderde lock en laat er een staan die nog wordt ververst, en **Opschonen** past de bewaarregels op verzoek toe.
- **Automatische controles**: de geplande herstelcontrole met zijn **Datasteekproef** en testdoelen, **Starttest**, die ook één container in een geïsoleerde kopie herstelt en start, de **Geplande off-site DR-test** en **Verwijderbeveiliging controleren**, de geplande sabotagetest. Zie [DR-oefeningen](offsite-recovery.md#dr-drills) en [Sabotagetest](offsite-recovery.md#tamper-test).
- **Anomalieën**: detectie, gevoeligheid en welke bevindingen een bericht sturen. Zie [Anomalieën](anomalies.md).

## Snapshots {#snapshots}

- **Snapshotplanningen** maken snapshots van een ZFS-dataset, een btrfs-subvolume of een VM en bewaren de nieuwste. Een planning verwijdert alleen snapshots die ze zelf heeft gemaakt, en nooit een snapshot die je vasthoudt of hebt hernoemd.
- Een link naar de pagina **Snapshots**, die elke ZFS-, btrfs- en VM-snapshot op de server toont, ook die van andere tools. Daar kun je ze maken, hernoemen, vasthouden en verwijderen. Een snapshot blijft op dezelfde schijf als de data en gaat daarmee verloren, dus hij vervangt geen back-up.
    - **Ook in de zijbalk tonen** zet de pagina Snapshots vast in de zijbalk.

## Instanties {#instances}

- **Meerdere servers** schakelt de delen van een groep in: **Instanties**, de pagina met een kaart voor elk lid, **Ontvanger** en **Ophalen**. Zie [Instanties en rollen](offsite-recovery.md#roles).
    - Een link naar de pagina Instanties, met de delen die aanstaan.
    - **Ook in de zijbalk tonen** zet de pagina Instanties vast in de zijbalk.

## Beveiliging {#security}

De kaart **Inloggen**:

- **Wachtwoord**: het inlogwachtwoord, van elke lengte. Onder 12 tekens stelt de pagina een langer wachtwoord voor. Wijzigen of wissen vraagt om het huidige en, met tweefactorauthenticatie aan, om de code.
- **Tweefactorauthenticatie**: een code uit een authenticator-app bovenop het wachtwoord, met acht herstelcodes die één keer worden getoond.
- **Passkeys**: meld je aan met een sleutel op je telefoon, laptop of beveiligingsstick. Ze hebben een echte domeinnaam en een certificaat nodig dat de browser vertrouwt.
- Is er een wachtwoord ingesteld, dan kan **Inloggen verplicht** uit, zodat iedereen in je netwerk BombVault zonder wachtwoord opent. Wat het bewaart, blijft versleuteld.
- **Adres van deze instantie**: waar je BombVault opent, bijvoorbeeld `https://bombvault.example.com`. Passkeys en inlogdiensten gaan daarvan uit.

De kaart **Versleuteling**:

- Of het wachtwoord versleutelt wat BombVault zelf bewaart, en de herstelcodes die het op een andere machine openen. Zie [Eén wachtwoord voor alles](configuration.md#one-password).
- **Back-ups versleutelen**, standaard aan.
- **Back-ups openen met je wachtwoord**, standaard aan: na een totaal verlies is je wachtwoord genoeg om bij de back-ups te komen. De kaart zegt welke bestemmingen er nog op wachten. Zie [Back-ups openen met het wachtwoord](configuration.md#password-opens-backups).
- **Herstelkit**: **Openen** brengt je naar **Instellingen, Herstel**, waar je hem downloadt.

Een aantal dingen vraagt om een inlogwachtwoord, zoals de herstelkit en bewaarkopieën van de sleutel. Zie [Beveiligingsmodel](configuration.md#security-model).

## Koppeling {#pairing}

**Koppeling** met de stapkaarten en **Frase genereren** of **Frase invoeren**. Zodra BombVault een frase heeft, bevat de kaart **Deze instantie** haar naam, **Frase tonen** en **Wijzigen**, en dezelfde woorden halen je instanties, je telefoons en de andere apps van de familie binnen. **Groep verlaten** haalt BombVault uit de groep. De koppeling met je andere apparaten en apps stopt. Daaronder komen de apparaten die op **Goedkeuren** wachten, de leden als de kaarten van de pagina Instanties, de andere apps van de groep met een schakelaar voor elke toestemming tussen de apps en **Back-ups teruggeven aan apps**, en de kaart **Relay** met zijn drie vormen en **Wat de relay ziet**. Zie [Instanties koppelen](offsite-recovery.md#pairing) en [Andere apps in de groep](offsite-recovery.md#fortress).

## Integraties {#integrations}

- **MCP-server**: sleutels voor AI-assistenten, **Kies een client** en het logboek van elke sleutel. Zie [MCP-server](mcp.md).
- **API-tokens**: tokens met een naam voor scripts en dashboards. Zie [Tokens](api.md#tokens).
- **Diensten**: **Home Assistant** via MQTT, **Vinden op het netwerk** (mDNS als `bombvault.local`) en **/metrics beschikbaar maken** voor Prometheus, met een **Scrape-token (optioneel)**. Zie [Home Assistant](api.md#home-assistant) en [BombVault vinden op het netwerk](api.md#mdns).
- **Dashboardwidget**: een token om alleen te lezen en een adres voor elk dashboard dat een iframe toont, zoals Homepage of Heimdall, met alleen het live activiteitenlogboek. Zie [Dashboardwidget](api.md#dashboard-widget).
- **Host-SSH**: de publieke sleutel van BombVault en **Verbinding testen**, voor back-ups van VM's en ZFS-datasets en Unraid-meldingen. Zie de [VM-back-upgids](vm-backup-ssh-setup.md).

## Apps {#apps}

- **Android-app**: de APK voor de release die je server draait met een QR-code, en de vermelding op F-Droid. Zie [Android-app](android.md#install).
- **ParleyPort**: de relaycontainer met zijn Unraid-template en de Docker-opdracht die hem start.
- **TollRoll**: één tegel op het Unraid-dashboard voor BombVault en de andere apps van je groep. Installeer het via Community Applications en laat het bij de groep aansluiten. Het leest de apps via de groep en heeft geen token nodig. Zie [Andere apps in de groep](offsite-recovery.md#fortress).

## Systeem {#system}

- **Automatische back-ups**: BombVault maakt elke dag om 03:00 een back-up van zijn eigen instellingen en bewaart de laatste zeven bestanden. Dagen, tijd, aantal en map stel je op de kaart in. **Instellingen exporteren** en **Instellingen importeren** doen hetzelfde met de hand: je hele configuratie als draagbaar JSON-bestand, met of zonder de inloggegevens. Import toont eerst **Dit bestand bevat** en laat verwijzingen naar bestemmingen die weg zijn weg. Is er een inlogwachtwoord ingesteld, dan is het bestand ermee vergrendeld, en de schakelaar **Inloggegevens** bepaalt of ze meegaan. Zie [Draagbare instellingen](configuration.md#portable-settings-export-and-import).
- **Prestaties**: **CPU-threads**, **Limiet voor de cachegrootte** voor de cache van restic onder `/config`, en **Geheugenlimiet per back-up**, een zachte limiet waardoor een grote back-up vertraagt in plaats van te worden gedood omdat het geheugen opraakt.

## Info {#info}

- **Versie**: de versie van BombVault en hoe het met de updates staat. **Zoeken naar updates** vraagt GitHub naar de nieuwste release. **Nieuw** telt de wijzigingen die je nog niet hebt gezien en opent een venster dat ze opsomt. Wacht er een nieuwere release, dan toont het in plaats daarvan de notities van die release, en **Zo werk je bij** opent [Bijwerken](getting-started.md#update).
- **Onderdelen**: rclone, restic en GlimStone, met de versies die deze release meebrengt. Elk nummer opent de nieuwste release van zijn project.
- **Help**: **Handleiding** opent deze documentatie, en **Bugrapport** downloadt een geredigeerde ZIP voor een GitHub-issue. Het vereist een inlogwachtwoord.
- **Over**: het project, zijn licentie en hoe je de auteur bereikt.
