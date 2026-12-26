# Innstillinger

**Innstillinger** består av femten fliser. Hver flis er en side med kort, og hver endring skrives mens du gjør den, med et kort glimt på kontrollen, eller et rist når serveren avviser den. Noen få vinduer beholder en **Lagre**-knapp fordi det ville vært utrygt å lagre dem halvferdige, for eksempel en pålogging eller innloggingspassordet. Forklaringer står i (i)-boblene ved siden av hver kontroll.

Trykk `/` hvor som helst i innstillingene for å søke i alle, også etter navnene sider hadde i tidligere versjoner. Ctrl+K (Cmd+K på Mac) åpner hurtigsøk i alle sider, innstillinger og oppføringer. Rekkefølgen på flisene kan endres under **Utseende**. Der en flisrekke ved siden av siden ville presse den sammen, som i et vindu rundt 1200 piksler bredt, blir flisene en stripe over siden som ruller sideveis. På en telefon er flisene en liste, og hver av dem åpner sin egen side.

![Innstillinger med flisen Generelt åpen.](assets/screenshots/getting-started/settings-rail-dark.png#only-dark)
![Innstillinger med flisen Generelt åpen.](assets/screenshots/getting-started/settings-rail-light.png#only-light)

Denne siden lister hver flis og kortene i den, og lenker til siden som forklarer hver av dem i dybden.

## Generelt {#general}

- **Områder** slår hvert område av eller på: **Kontainere**, **VM-er**, **Flash**, **Mapper**, **ZFS-datasett** og **Auto-sikkerhetskopi**. Et område som er av, sikkerhetskopieres ikke etter noen tidsplan, heller ikke etter den egne planen til et element, og elementene i det telles ikke. **Sikkerhetskopier nå** virker fortsatt. **Flash** vises bare på Unraid.
    - **Automatiske databasedumper** gjelder for alle containere. Alt som påvirker én container, står på siden til containeren. Se [Databasedumper](backups.md#database-dumps).

## Utseende {#look}

- **Utseende**: **Språk** (42 språk), **Vis hastigheter i** (**MB/s** eller **Mbit/s**), **Tema** (**Mørkt**, **Lyst** eller **System**) med **OLED** under, som gir OLED- og AMOLED-skjermer ekte svart så lenge det mørke temaet vises, **Hjørner**, **Animasjon** (**Av**, **Diskret**, **Vill** eller **Stormende**), **Stille varsler**, som skjuler suksessmeldinger som lagringsbekreftelser, og **Rekkefølgen på innstillingssidene**, der du holder en flis og drar den på plass, eller bruker Alt og piltastene.
- **Etiketter**: hvor mye av en kontroll som vises, separat for **Knapper**, **Sidefelt**, **Faner** og **Bunnfelt**: **Tekst**, **Tekst og symbol**, **Symbol** eller **Reaktiv**, som viser bare symbolet og skyver ordene inn når du peker på det. **Sidefelt** påvirker bare skrivebordsvisningen og **Bunnfelt** bare telefonvisningen.
- **Farger**: én **Aksentfarge**, eller **Regnbuemodus**, der hver rad i en liste får sin egen farge fra en palett på åtte. Regnbuemodus legger til **Diskomodus**, der fargene glir sakte over i den neste, **Reaktiv modus**, der en rads farge bare vises mens du peker på den, den kjører eller er valgt, **Fargerotasjon** og selve **Fargepalett**. Tryllestaven først blant aksentfargene, **Systemfarge**, tar enhetens egen farge: Material You i Android-appen fra Android 12, og systemfargen i Firefox og Safari. Den vises bare der enheten har en slik farge.

BombVault husker utseendet på serveren. En nettleser som kommer for første gang, overtar det. **OLED** og **Systemfarge** er unntaket: hver enhet beholder dem for seg selv, siden de avhenger av skjermen. Når systemet ditt ber om mindre bevegelse, vinner det alltid over **Animasjon**.

## Varsler {#notifications}

**Varsler** med oppsummeringene, **Varsle om forsinkede sikkerhetskopier** og **Ukentlig oppsummering**, og **Kanaler**, en liste over Unraid-, ntfy-, Gotify-, Discord-, Slack-, Matrix-, e-post-, Apprise-, webhook- og Healthchecks-kanaler, hver med sin egen bryter, **Varsle** og **Send test**. Se [Varsler](notifications.md).

## Tidsplan {#schedule}

**Uke**, **Full sikkerhetskopi**, **Tidsplaner per område**, **Off-site-kopier per område**, **Planlagte elementer**, **Rekkefølge**, **Kontainere** og **Ro før sikkerhetskopi**. Se [Tidsplaner](schedules.md).

## Mål {#storage-locations}

- Listen over målene dine, med **Legg til mål**. Et klikk åpner siden til et mål, se [Siden til et mål](offsite-recovery.md#location-page).
    - **Vis også i sidefeltet** fester siden Mål til sidefeltet.
- **Pålogginger**: de lagrede påloggingene med standardstjernen, se [Pålogginger](offsite-recovery.md#sign-ins).
- **Mål per område**: 3-2-1-flyten, der hver linje er en bryter, se [Standarder per område](offsite-recovery.md#placement-defaults).
- **Depoter**: depoter laget for enkeltelementer, se [Plassering per element](offsite-recovery.md#placement).
- **Hvor lenge det beholdes** viser **Hva neste kjøring ville fjerne**, per depot og per element, før det skjer. Den endrer ingenting og låser ingenting, så den svarer også mens en sikkerhetskopi kjører.
- **Eksterne kopier**: én rad per område med **Test tilkobling**, **Replikér nå** og **Sett opp** eller **Rediger**, og **Ingen off-site-kopier** så lenge ingen områder kopierer off-site, se [Eksterne kopier](offsite-recovery.md#off-site-copies).
- **Ekstern båndbredde**: **Opplastingsgrense** og **Nedlastingsgrense** for alle kopier. 0 betyr ubegrenset.

Kortet **Strømming**, som senker opplastingsgrensen mens Plex, Jellyfin eller Emby strømmer, ligger på selve siden Mål.

## Gjenoppretting {#restore}

- **Mapper for gjenoppretting**: **Standard gjenopprettingsmappe** for en gjenoppretting til en mappe, med **Undermappe per område** og et **Unntak** per område. Se [Hvor en gjenoppretting til en mappe havner](restore.md#folders).
- **Container-registre**: pålogginger for private registre, for eksempel et `ghcr.io`-image bak sponsorlås. En gjenoppretting bruker dem til å hente et manglende image, og en oppdatering etter sikkerhetskopien til å se etter et nyere. Offentlige images hentes uten. **Legg til register** tilbyr offentlige registre, selvhostede, registre hos en skyleverandør og **Annet register** for hvilken som helst adresse.
- **For nødstilfeller**: **Last ned gjenopprettingssett**, som krever et innloggingspassord. Se [Gjenopprettingssett](offsite-recovery.md#recovery-kit).
    - En lenke til siden **Gjenoppretting**.

## Verifisering {#verify}

- **Kontroller sikkerhetskopier**: resultatet av den siste `restic check` per område, med **Lås opp** og **Beskjær** under **Mer** i hver rad. **Lås opp** fjerner en gammel lås og lar en som fortsatt blir fornyet, være i fred, og **Beskjær** bruker beholdningsreglene på forespørsel.
- **Automatiske kontroller**: den planlagte gjenopprettingskontrollen med **Datautvalg** og testmål, **Starttest**, som også gjenoppretter én container til en isolert kopi og starter den, den **Planlagt off-site DR-øvelse** og **Kontroller slettebeskyttelse**, den planlagte tamper-testen. Se [DR-øvelser](offsite-recovery.md#dr-drills) og [Tamper-test](offsite-recovery.md#tamper-test).
- **Avvik**: oppdagelse, følsomhet og hvilke funn som sender en melding. Se [Avvik](anomalies.md).

## Øyeblikksbilder {#snapshots}

- **Tidsplaner for øyeblikksbilder** tar øyeblikksbilder av et ZFS-datasett, et btrfs-undervolum eller en VM og beholder de nyeste. En tidsplan fjerner bare øyeblikksbilder den har tatt selv, og aldri et du holder eller har gitt nytt navn.
- En lenke til siden **Øyeblikksbilder**, som viser alle ZFS-, btrfs- og VM-øyeblikksbilder på serveren, også dem fra andre verktøy. Der tar du dem, gir dem nytt navn, holder dem og sletter dem. Et øyeblikksbilde ligger på samme disk som dataene og går tapt sammen med den, så det erstatter ikke en sikkerhetskopi.
    - **Vis også i sidefeltet** fester siden Øyeblikksbilder til sidefeltet.

## Instanser {#instances}

- **Flere servere** slår på delene av en gruppe: **Instanser**, siden med et kort for hvert medlem, **Mottaker** og **Henting**. Se [Instanser og roller](offsite-recovery.md#roles).
    - En lenke til siden Instanser, med delene som er på.
    - **Vis også i sidefeltet** fester siden Instanser til sidefeltet.

## Sikkerhet {#security}

Kortet **Innlogging**:

- **Passord**: innloggingspassordet, uansett lengde. Under 12 tegn foreslår siden et lengre. Å endre eller fjerne det krever det nåværende og, med tofaktorautentisering på, koden.
- **Tofaktorautentisering**: en kode fra en autentiseringsapp i tillegg til passordet, med åtte gjenopprettingskoder som vises én gang.
- **Passnøkler**: logg inn med en nøkkel på telefonen, laptopen eller en sikkerhetsnøkkel. De trenger et ekte domenenavn og et sertifikat nettleseren stoler på.
- Når et passord er satt, kan **Krev innlogging** slås av, så alle på nettverket ditt åpner BombVault uten det. Det den lagrer, forblir kryptert.
- **Adressen til denne instansen**: adressen du åpner BombVault på, for eksempel `https://bombvault.example.com`. Passnøkler og innloggingstjenester følger den.

Kortet **Kryptering**:

- Om passordet krypterer det BombVault selv lagrer, og gjenopprettingskodene som åpner det på en annen maskin. Se [Ett passord for alt](configuration.md#one-password).
- **Krypter sikkerhetskopier**, på som standard.
- **Åpne sikkerhetskopier med passordet ditt**, på som standard: etter et totalt tap holder det med passordet ditt for å komme til sikkerhetskopiene. Kortet sier hvilke mål som fortsatt venter på det. Se [Åpne sikkerhetskopier med passordet](configuration.md#password-opens-backups).
- **Gjenopprettingssett**: **Åpne** fører til **Innstillinger, Gjenoppretting**, der du laster det ned.

Flere ting krever et innloggingspassord, som gjenopprettingssettet og nøkkeldeponering. Se [Sikkerhetsmodell](configuration.md#security-model).

## Paring {#pairing}

**Paring** med trinnkortene og **Generer frase** eller **Angi frase**. Når BombVault har en frase, rommer kortet **Denne instansen** navnet dens, **Vis frase** og **Bytt**, og de samme ordene tar inn instansene dine, telefonene dine og de andre appene i familien. **Forlat gruppen** tar BombVault ut av gruppen. Paringen med de andre enhetene og appene dine opphører. Under det kommer enhetene som venter på **Godkjenn**, medlemmene som kortene fra siden Instanser, de andre appene i gruppen med en bryter for hver tillatelse mellom appene og **Gi sikkerhetskopier tilbake til apper**, og kortet **Relay** med sine tre former og **Hva relayet ser**. Se [Paring av instanser](offsite-recovery.md#pairing) og [Andre apper i gruppen](offsite-recovery.md#fortress).

## Integrasjoner {#integrations}

- **MCP-server**: nøkler for AI-assistenter, **Velg en klient** og loggen til hver nøkkel. Se [MCP-server](mcp.md).
- **API-tokener**: navngitte tokener for skript og dashbord. Se [Tokener](api.md#tokens).
- **Tjenester**: **Home Assistant** over MQTT, **Finn på nettverket** (mDNS som `bombvault.local`) og **Eksponer /metrics** for Prometheus, med et **Scrape-token (valgfritt)**. Se [Home Assistant](api.md#home-assistant) og [Finn BombVault på nettverket](api.md#mdns).
- **Dashbord-widget**: et skrivebeskyttet token og en adresse for et hvilket som helst dashbord som viser en iframe, for eksempel Homepage eller Heimdall, med bare den levende aktivitetsloggen. Se [Dashbord-widget](api.md#dashboard-widget).
- **Verts-SSH**: BombVaults offentlige nøkkel og **Test tilkobling**, for sikkerhetskopier av VM-er og ZFS-datasett og for Unraid-varsler. Se [VM-veiledningen](vm-backup-ssh-setup.md).

## Apper {#apps}

- **Android-app**: APK-en for utgaven serveren din kjører, med en QR-kode, og F-Droid-oppføringen. Se [Android-app](android.md#install).
- **ParleyPort**: relay-containeren med Unraid-malen og Docker-kommandoen som starter den.
- **TollRoll**: én flis på Unraid-dashbordet for BombVault og de andre appene i gruppen din. Installer den fra Community Applications og la den bli med i gruppen. Den leser appene gjennom gruppen og trenger ikke noe token. Se [Andre apper i gruppen](offsite-recovery.md#fortress).

## System {#system}

- **Automatiske sikkerhetskopier**: BombVault sikkerhetskopierer sine egne innstillinger hver dag kl. 03:00 og beholder de siste sju filene. Dager, tidspunkt, antall og mappe endres på kortet. **Eksporter innstillinger** og **Importer innstillinger** gjør det samme for hånd: hele konfigurasjonen din som en flyttbar JSON-fil, med eller uten påloggingsdataene. Import viser **Denne filen inneholder** først og utelater lenker til mål som er borte. Når et påloggingspassord er satt, er filen låst med det, og bryteren **Påloggingsdetaljer** avgjør om de blir med. Se [Flyttbare innstillinger](configuration.md#portable-settings-export-and-import).
- **Ytelse**: **CPU-tråder**, **Grense for hurtigbufferstørrelse** for restics buffer under `/config`, og **Minnegrense per sikkerhetskopi**, en myk grense som får en stor sikkerhetskopi til å gå saktere i stedet for å bli drept for å gå tom for minne.

## Info {#info}

- **Versjon**: BombVaults versjon og hvordan oppdateringene står. **Se etter oppdateringer** spør GitHub om den nyeste utgivelsen. **Nyheter** teller endringene du ikke har sett ennå og åpner et vindu som viser dem. Venter en nyere utgivelse, viser det i stedet notatene for den, og **Slik oppdaterer du** åpner [Oppdatering](getting-started.md#update).
- **Komponenter**: rclone, restic og GlimStone, i versjonene denne utgivelsen har med seg. Hvert nummer åpner den nyeste utgivelsen til prosjektet sitt.
- **Hjelp**: **Håndbok** åpner denne dokumentasjonen, og **Feilrapport** laster ned en renset ZIP for en GitHub-sak. Den krever et innloggingspassord.
- **Om**: prosjektet, lisensen og hvordan du når utvikleren.
