# Noder

En node er en annen BombVault som har blitt med i din med frasen på tolv ord, for eksempel på en VPS, på en liten server hos en venn eller på en datamaskin med [skrivebordsappen](desktop.md). Den BombVault den ble med i, som denne siden kaller **hjemmeinstansen**, kan planlegge sikkerhetskopiene dens: hva den tar sikkerhetskopi av, når, og hvor kopiene skal. Du styrer den fra nettgrensesnittet til hjemmeinstansen, ved siden av dine egne elementer.

![Kortet til noden vps-falkenstein på siden Instanser: Tilkoblet, versjonen, sikkerhetskopiene på mottaksserveren og når hvert område tar sikkerhetskopi.](assets/screenshots/nodes/card-dark.png#only-dark)
![Kortet til noden vps-falkenstein på siden Instanser: Tilkoblet, versjonen, sikkerhetskopiene på mottaksserveren og når hvert område tar sikkerhetskopi.](assets/screenshots/nodes/card-light.png#only-light)

## Slik virker det {#how-it-works}

- **Noden lager sin egen nøkkel.** Når hjemmeinstansen tar den inn, lager noden nøkkelen som forbindelsen og sikkerhetskopiene dens utledes fra, og gir hjemmeinstansen en kopi over gruppen, forseglet slik at bare hjemmeinstansen kan åpne den. Med den kopien når hjemmeinstansen noden og åpner sikkerhetskopiene dens.
- **Noden trenger ingen åpen port.** Hjemmeinstansen og noden snakker gjennom relayet over en egen privat forbindelse. Hjemmeinstansen starter hvert kall og signerer det, og noden ber den ikke om noe annet enn sitt hei. Det eneste målet som trenger en åpen port, er [å beholde sikkerhetskopiene på noden](#keep-on-node).
- **Sikkerhetskopier går aldri over relayet.** Noden sender dem rett til stedet du valgte: mottaksserveren til hjemmeinstansen, et av målene dens eller en rest-server på selve noden.
- **Hjemmeinstansen planlegger sikkerhetskopiene til noden.** Så lenge hjemmeinstansen planlegger en node, starter den sikkerhetskopiene dens, følger med på hvordan de går, og sender alarmene. Med **La denne serveren planlegge** slått av forblir noden medlem av gruppen og tar sikkerhetskopi etter sin egen plan.
- **En server tar sikkerhetskopi av containere og mappesett, en datamaskin av mapper.** VM-er, flash-stasjonen, ZFS-datasett og auto-sikkerhetskopien blir hos fullstendige installasjoner.
- **Noder som ble lagt til med en compose-fil, virker fortsatt.** En slik node beholder `APP_KEY` og `NODE_HOME`, og denne siden gjelder også for den. Nye noder blir med ved hjelp av frasen.

Forbindelsen bruker hjemmeinstansens eget relay når gruppen har et, og ellers prosjektets relay.

## Før du begynner {#before-you-start}

- **Et påloggingspassord på hjemmeinstansen.** De tolv ordene vises først etter at du har logget inn på nytt med passordet, se [Pålogging](configuration.md#login). Å frigi en node og åpne elementene dens krever også en pålogging.
- **BombVault på den nye instansen.** På en server installerer du den slik [Kom i gang](getting-started.md#generic-docker-host) beskriver. På en Windows- eller Linux-datamaskin installerer du [skrivebordsappen](desktop.md#install). En BombVault som har egne noder, kan ikke selv bli en node.
- **Et sted til sikkerhetskopiene**, ett av de tre under [Hvor sikkerhetskopiene går](#placement). Mottaksserveren er det tryggeste valget, fordi noden ikke kan slette noe der.

## Legge til en node {#add}

1. Åpne **Instanser** på hjemmeinstansen og velg **Legg til** nede til høyre.
2. **Type.** Velg **Server med BombVault** eller **Datamaskin** og velg **Neste**. Mens området **ZFS-datasett** er slått på, tilbyr vinduet også **ZFS-server**, som ikke kjører BombVault og nås over SSH, se [Send til en ZFS-server](zfs-datasets.md#replica-push).
3. **Frase.** Velg **Vis frase** og logg inn på nytt hvis hjemmeinstansen ber om det. De tolv ordene vises, og **Kopier** legger dem på utklippstavlen. Er hjemmeinstansen ikke med i noen gruppe ennå, velger du **Generer frase** i stedet. Skriv så inn ordene på den nye instansen:

    - **På en server** åpner du nettgrensesnittet til BombVault der, går til **Innstillinger, Paring**, velger **Angi frase** og skriver inn de tolv ordene.
    - **På en datamaskin** velger du **Koble til serveren min** første gang skrivebordsappen starter, eller **Angi frase** under **Innstillinger, Paring** senere, se [Bli med i en server](desktop.md#join).

    Vinduet venter med **Venter på at serveren blir med…** og sier deretter **vps-helsinki har blitt med i denne serveren.** Velg **Neste**.

4. **Planlegging.** **La denne serveren planlegge** er slått på. Velg hvor sikkerhetskopiene skal, og fyll ut det stedet ber om. **Tar sikkerhetskopi daglig kl.** er tidspunktet begge områdene starter. Hjemmeinstansen foreslår en halvtime etter sine egne containerkopier, så de to ikke bruker de samme diskene samtidig. Senere kan du gi hvert område sin egen plan på kortet.

    ![Steget Planlegging: mottaksserveren valgt, Adresse for noder fylt ut med en https-adresse og Tar sikkerhetskopi daglig kl. 03:00.](assets/screenshots/nodes/add-placement-dark.png#only-dark)
    ![Steget Planlegging: mottaksserveren valgt, Adresse for noder fylt ut med en https-adresse og Tar sikkerhetskopi daglig kl. 03:00.](assets/screenshots/nodes/add-placement-light.png#only-light)

5. Velg **Ferdig**. Hjemmeinstansen lagrer planen, sier fra til noden hvor sikkerhetskopiene skal, sjekker at den når dit, og sier **Sikkerhetskopiene går til https://backup.tower.example.org.**

Med **La denne serveren planlegge** slått av lar **Ferdig** noden fortsette som medlem av gruppen, etter sin egen plan. Kortet til noden har den samme bryteren, så du kan slå på planleggingen senere. Så lenge hjemmeinstansen planlegger noden, hopper nodens egen tidsplan over containerne og mappene dens, og hjemmeinstansen starter dem i stedet.

En datamaskin fungerer på samme måte, med to forskjeller: den tar bare sikkerhetskopi av mapper, så **Tar sikkerhetskopi daglig kl.** starter mappene dens, og den kan ikke beholde sikkerhetskopiene selv. Hvis adressen til mottaksserveren bare virker inne i hjemmenettverket ditt, sier steget fra om det. En bærbar maskin som er hjemmefra, holder da sikkerhetskopiene tilbake til den er hjemme igjen eller koblet til over VPN.

### Eksempel: en VPS som tar sikkerhetskopi til mottaksserveren {#example-vps}

Hjemmeinstansen er en Unraid-boks som heter `tower` og kjører [mottaksserveren](offsite-recovery.md#receiving-server). En omvendt proxy publiserer den som `https://backup.tower.example.org`. VPS-en `vps-helsinki` kjører Nextcloud og Caddy, med dataene under `/srv/appdata`.

1. Start BombVault på VPS-en med den generiske compose-filen, med volumet Host Data og `HOST_SOURCE_ROOT` satt til `/srv/appdata` og en egen `APP_KEY`, se [Den ene påkrevde innstillingen](getting-started.md#the-one-required-setting). Porten er bundet til `127.0.0.1`, så nettgrensesnittet holdes unna internett:

    ```yaml
    services:
      bombvault:
        image: junkerderprovinz/bombvault:latest
        restart: unless-stopped
        hostname: vps-helsinki
        container_name: bombvault
        volumes:
          - ./config:/config
          - /var/run/docker.sock:/var/run/docker.sock
          - /srv/appdata:/host/user
        environment:
          APP_KEY: "<64 hex characters>"
          PLATFORM: generic
          HOST_SOURCE_ROOT: /srv/appdata
        ports:
          - "127.0.0.1:3443:3443"
    ```

2. `docker compose up -d`, åpne så en tunnel med `ssh -L 3443:localhost:3443 vps-helsinki` og åpne `https://localhost:3443` på din egen maskin.
3. På `tower`: **Instanser**, **Legg til**, **Server med BombVault**, **Neste**, **Vis frase**. På VPS-en: **Innstillinger, Paring**, **Angi frase**, og skriv inn de tolv ordene.
4. Noen sekunder senere sier vinduet på `tower` **vps-helsinki har blitt med i denne serveren.** Velg **Neste**.
5. Velg **Mottaksserveren til denne instansen** og skriv `https://backup.tower.example.org` under **Adresse for noder**. Containerne til hjemmeinstansen tar sikkerhetskopi kl. 02:30, så vinduet foreslår 03:00. Behold det og velg **Ferdig**.
6. Kl. 03:00 starter hjemmeinstansen sikkerhetskopiene til noden. Neste morgen viser kortet til `vps-helsinki` under **Instanser** den siste sikkerhetskopien, og **Sikkerhetskopier** lister containerne dens i et eget område.

Hvordan BombVault finner dataene til en container på en vanlig Docker-vert, står under [Gjenkjenning av sikkerhetskopiens kilder](configuration.md#backup-source-detection).

## Hvor sikkerhetskopiene går {#placement}

Hver node har ett mål for begge områdene sine. **Endre mål** på kortet endrer det når noden er tilkoblet. Det nye stedet får nye repositoryer, og sikkerhetskopiene på det gamle stedet blir der de er.

### Mottaksserveren til denne instansen {#to-receiver}

Noden skriver til mottaksserveren til hjemmeinstansen i append-only-modus: den kan legge til sikkerhetskopier, men ikke slette noen. Den får en egen pålogging der, oppkalt etter noden, og ett repository per område i sin egen mappe. Hjemmeinstansen legger sin egen nøkkel til i hvert repository og beskjærer dem selv, fordi noden ikke kan.

Kjører hjemmeinstansen ingen mottaksserver ennå, sier trinnet det og tilbyr **Sett opp mottaksserver**. Hjemmeinstansen trenger ingen gruppe til det. Velg en mappe på en deling og en port, velg **Sett opp og fortsett** og deretter **Ferdig** når vinduet viser serveren, så fortsetter trinnet med den. Detaljene står under [Mottaksserver](offsite-recovery.md#receiving-server).

Noden når serveren på **Adresse for noder**, som du setter i steget Planlegging eller i vinduet **Mottaksserver**. En node sender som regel fra internett, så adressen må være en av disse:

- `https://`, for eksempel bak en omvendt proxy, Pangolin eller en tunnel. Viser serveren sitt eget sertifikat i stedet for et fra en offentlig utsteder, lim det inn i PEM-format under **Sertifikat**.
- `http://` med en privat IP-adresse, som `10.0.0.5` på en WireGuard-forbindelse eller `100.101.102.103` på Tailscale.

Vanlig `http://` til en offentlig adresse avvises, fordi noden da ville sende sikkerhetskopiene sine ukryptert over internett. Når du endrer adressen, gir hjemmeinstansen beskjed til hver node på mottakeren, og en node som er borte, får vite det så snart den er tilbake.

### Et mål {#to-location}

Noden skriver til et av målene til hjemmeinstansen som den selv kan nå: en S3-tjeneste eller en REST-server, over `https://` eller på en privat adresse. Repositoryene dens ligger der i `bombvault-node-<node id>-containers` og `bombvault-node-<node id>-files`.

Noden logger på med en [lagret pålogging](offsite-recovery.md#sign-ins) som er laget for den, og den må være en annen enn den hjemmeinstansen skriver til målet med. Legg til en først hvis vinduet sier at det ikke finnes noen. Med den påloggingen kan noden som regel slette det som ligger på målet, i motsetning til på mottaksserveren, og vinduet sier fra om det.

### Behold dem på noden {#keep-on-node}

Noden beholder sikkerhetskopiene sine selv, bak sin egen rest-server i append-only-modus, og hjemmeinstansen henter en kopi av hvert område inn i sin egen lagring. Det passer for en server som hjemmeinstansen ikke kan tilby plass. Det er det eneste målet som trenger en åpen port, og en datamaskin tilbyr det ikke.

![Steget Planlegging med Behold dem på noden valgt, adressen https://203.0.113.7:8443 og merknaden om den åpne porten.](assets/screenshots/nodes/add-keep-dark.png#only-dark)
![Steget Planlegging med Behold dem på noden valgt, adressen https://203.0.113.7:8443 og merknaden om den åpne porten.](assets/screenshots/nodes/add-keep-light.png#only-light)

1. Under **Nodens adresse** skriver du hvor hjemmeinstansen når noden: den offentlige adressen og en ledig port, som `https://203.0.113.7:8443`, uten noen mappe etter. Bruk `http://` bare med en privat adresse, som ovenfor.
2. Noden starter containeren `bombvault-node-rest-server` på den porten, med repositoryene sine i mappen `bombvault-node` under Host Data. Med `https://` lager den et sertifikat for den adressen, og hjemmeinstansen fester det.
3. Slipp porten gjennom brannmuren til noden, så hjemmeinstansen når den. En port som en annen container på noden allerede har, avvises med navnet på den containeren.

Hjemmeinstansen henter et område rett etter at nodens sikkerhetskopier av det er ferdige, og som reserve hver time kvart over, også med **Henting** slått av. Det hjemmeinstansen har hentet, blir hos den som enhver [hentet kopi](offsite-recovery.md#receiver), også etter at noden er borte. Noden beskjærer sine egne repositoryer når hjemmeinstansen ber om det, fordi rest-serveren dens ikke tar imot slettinger, og mappesettene dens utelater mappen `bombvault-node`, så den aldri tar sikkerhetskopi av sine egne sikkerhetskopier.

### Eksterne kopier sammen med hjemmeinstansens {#copy-onward}

Slå på **Kopier eksternt sammen med denne instansens sikkerhetskopier** i steget Planlegging eller under **Endre mål**, så kopierer hjemmeinstansen nodens containere og mappesett til de målene som dens egne Kontainere og Mapper kopieres til, etter samme plan. Noden trenger ingen egen mappe og ingen egen kopieringsplan for dette.

- Kopiene ligger i de samme repositoryene som hjemmeinstansens kopier, under nodens vert. Hjemmeinstansens regler på målet lar dem være i fred, og hjemmeinstansen beholder dem etter nodens regel, den samme som den [beskjærer nodens sikkerhetskopier](#schedule) etter.
- Hjemmeinstansen leser nodens repositoryer med sin egen nøkkel og skriver med sine egne påloggingsopplysninger for målet. Noden får ingen nye påloggingsopplysninger, og mottaksserveren forblir append-only. For en node som beholder sikkerhetskopiene sine selv, kopierer hjemmeinstansen det den har hentet.
- Nodens repositoryer har egne chunker-innstillinger, så kopiene deres deler lite data med hjemmeinstansens på målet.
- På et append-only-mål beskjæres ingenting, som med hjemmeinstansens egne kopier. Et [felles repositorium](offsite-recovery.md#shared-repository) får ingen kopier av en node, fordi eieren beskjærer det etter reglene til gruppens servere.
- Kortet viser **Kopier går til** og målene. En kopi som feiler, er en feil på kortet og sender en alarm, se [Følge med på nodene dine](#watch).
- Slått av kopierer hjemmeinstansen ikke noe mer. Kopiene som allerede finnes, blir værende, og hjemmeinstansens regler lar dem fortsatt være i fred.

#### Eksempel: en VPS kopiert til B2 med hjemmeinstansens containere {#example-copy-onward}

`tower` beholder 7 sikkerhetskopier av hver container under **Hvor lenge det beholdes** og kopierer Kontainere til en B2-bucket hver natt kl. 04:00. Bucketen beholder de siste 14. `vps-helsinki` tar sikkerhetskopi til mottaksserveren til `tower`, der sikkerhetskopiene beskjæres etter de samme 7. Med bryteren på kopierer `tower` også containerne til VPS-en til bucketen kl. 04:00. Bucketen har da 14 sikkerhetskopier av hver container fra `tower` og 7 av hver container fra VPS-en.

## Når noder tar sikkerhetskopi {#schedule}

Hjemmeinstansen eier tidsplanen til hver node den planlegger. Kortet viser en plan per område, som **Kontainere** *Daglig kl. 2:00* og **Mapper** *Ukentlig (søn) kl. 4:00*, og kortet til en datamaskin viser bare **Mapper**. Et klikk åpner den samme redigereren som under [Tidsplaner](schedules.md#plans), og en endring lagres med en gang.

![Planen for containerne til en node, åpnet fra kortet, med Av, Daglig, Ukentlig, Hver N. dag og Cron.](assets/screenshots/nodes/schedule-dark.png#only-dark)
![Planen for containerne til en node, åpnet fra kortet, med Av, Daglig, Ukentlig, Hver N. dag og Cron.](assets/screenshots/nodes/schedule-light.png#only-light)

- **En node som var borte,** starter sikkerhetskopiene den gikk glipp av så snart den er tilbake. Hjemmeinstansen ser etter hvert femte minutt. En datamaskin som var slått av eller i hvilemodus, gjør det samme.
- **En node som er opptatt,** blir spurt igjen fem minutter senere.
- **En datamaskin holder en forfalt sikkerhetskopi tilbake** mens den går på batteri, er på et nettverk med datagrense, er satt på pause av noen som sitter ved den, eller ikke når stedet sikkerhetskopiene skal. Kortet viser da **Sikkerhetskopien venter** med årsaken, for eksempel **På batteri**, ved siden av **Siste sikkerhetskopi**.
- **Mens hjemmeinstansen beskjærer** de gamle sikkerhetskopiene til en node, starter noden ingenting før den er ferdig. På mottaksserveren og på selve noden åpner dette vinduet hver søndag kl. 03:00 og varer opptil seks timer. På et mål følger det hjemmeinstansens plan for den eksterne kopien til det målet. Hjemmeinstansen beholder sikkerhetskopiene etter sin egen regel for området under **Hvor lenge det beholdes**, eller etter målets regel der målet har en.
- **I listen over kjøringer på noden** vises sikkerhetskopiene og gjenopprettingene som hjemmeinstansen startet, som startet av hjemmeinstansen.

## Følge med på nodene dine {#watch}

Kortet **Noder** i oversikten oppsummerer nodene dine: hvor mange som er tilkoblet, og hvilke som har feil eller åpne avvik eller er inaktive. Det dukker opp så snart du har en node. Et klikk fører til **Instanser**, der hver node har sitt eget kort med den siste sikkerhetskopien og feilene.

![Kortet Noder i oversikten: én av tre noder tilkoblet, to feil, ett avvik og én inaktiv node.](assets/screenshots/nodes/overview-card-dark.png#only-dark)
![Kortet Noder i oversikten: én av tre noder tilkoblet, to feil, ett avvik og én inaktiv node.](assets/screenshots/nodes/overview-card-light.png#only-light)

Hjemmeinstansen sender én alarm per hendelse gjennom [varslingskanalene](notifications.md) sine, og den neste først når den hendelsen er over:

- **En sikkerhetskopi feilet**, for eksempel *BombVault: vps-helsinki: backup failed*, med elementet og årsaken. En senere sikkerhetskopi av det elementet som lykkes, avslutter hendelsen.
- **Noden kan ikke nås**, for eksempel *BombVault: vps-helsinki is out of reach*. Hjemmeinstansen venter like lenge som den korteste dødmannsbryteren på repositoryene til noden, 26 timer med mindre du endrer det, eller 6 timer så lenge noden ennå ikke har noe mål.
- **En ekstern kopi feilet**, for eksempel *BombVault: vps-helsinki: off-site copy failed*, når hjemmeinstansen ikke kunne kopiere nodens sikkerhetskopier til et av sine mål. Den neste kopien som går gjennom, avslutter hendelsen.

Mottakerovervåkingen til hjemmeinstansen passer også på hvert repository for en node, med en dødmannsbryter og en daglig `restic check` kl. 04:00, se [Mottaker og henter](offsite-recovery.md#receiver).

## Elementene til en node {#entries}

Under **Sikkerhetskopier** har listene Kontainere og Mapper et område for hver node under dine egne elementer, og en datamaskin har bare et i listen Mapper. Nodens egen container er ikke med. **Sikkerhetskopier nå** i menyen til et element starter sikkerhetskopien på noden, og **Åpne** åpner siden til elementet.

I en nodes område i listen Mapper legger **Legg til mappesett** til et mappesett på noden, og **Rediger** i menyen til et sett endrer det. Begge åpner det samme vinduet som for dine egne sett. Mappevelgeren der blar gjennom nodens mapper, men lager ikke nye mapper der.

![Området for noden vps-falkenstein i listen Kontainere: nextcloud, nextcloud-db, caddy og uptime-kuma.](assets/screenshots/nodes/backups-section-dark.png#only-dark)
![Området for noden vps-falkenstein i listen Kontainere: nextcloud, nextcloud-db, caddy og uptime-kuma.](assets/screenshots/nodes/backups-section-light.png#only-light)

Siden til et element på en node sier **På** og navnet på noden, og lister sikkerhetskopiene. **Gjenopprett** på en av dem gjenoppretter elementet på noden og erstatter det som er der nå. En container stoppes for det, akkurat som på hjemmeinstansen.

![Siden til nextcloud på vps-falkenstein med sikkerhetskopiene og en knapp Gjenopprett ved siden av hver.](assets/screenshots/nodes/entry-dark.png#only-dark)
![Siden til nextcloud på vps-falkenstein med sikkerhetskopiene og en knapp Gjenopprett ved siden av hver.](assets/screenshots/nodes/entry-light.png#only-light)

Gjennom hjemmeinstansen når du en fast liste over nodens egne ruter: containerne, mappesettene, kjøringene og avvikene, og å ta sikkerhetskopi av og gjenopprette dem. Innstillingene, nøklene og lagringen til noden er utenfor rekkevidde, og ingenting på den listen sletter noe. Se [Noder i API-et](api.md#nodes).

## Koble til igjen og frigi {#replace-release}

**Koble til igjen** på kortet til en node viser de tolv ordene på nytt, etter en pålogging med passordet. Bruk det når noden er satt opp på nytt, på samme server eller på en annen: installer BombVault der, skriv inn ordene under **Innstillinger, Paring**, og slå av den gamle serveren hvis den fortsatt kjører. Noden får nøkkelen sin tilbake over gruppens forbindelse og finner sikkerhetskopiene sine. Hjemmeinstansen tar vare på mappesettene til hver node, containerne med det som trengs for å lage dem på nytt, og kjøringene, og gir den alt dette tilbake før neste sikkerhetskopi, så noden kan gjenopprette en container som er borte. På en ny server starter en node som beholder sikkerhetskopiene sine selv, med tomme repositoryer. De tidligere sikkerhetskopiene blir liggende i kopiene hjemmeinstansen har hentet.

En BombVault som kjørte for seg selv før den tok nodens plass, fortsetter etter sin egen plan, og kortet viser at den venter på å bli planlagt. Så snart du slår på **La denne serveren planlegge**, går sikkerhetskopiene dens dit den gamle nodens gikk, og hjemmeinstansen gir tilbake det den har tatt vare på.

En node som ble lagt til med en compose-fil, kommer tilbake med den samme filen: samme `APP_KEY` og `NODE_HOME` gjør den til den samme noden igjen. To servere med samme `APP_KEY` regnes som én node, så kjør aldri begge.

**Frigi** lar en node gå. Den slutter å ta imot oppdrag fra hjemmeinstansen og tar ingen flere sikkerhetskopier for den. Sikkerhetskopiene dens blir der de er, og det samme gjør hver kopi hjemmeinstansen har hentet. Påloggingen dens på mottaksserveren forsvinner, og hjemmeinstansen slutter å overvåke repositoryene dens. En node som er borte når du frigir den, beholder kortet som **Frigis** til den får vite det. Skal hjemmeinstansen planlegge den igjen, legger du den til som en ny node med **Legg til**.

## Sikkerhet {#security}

Blir hjemmeinstansen tatt over, styrer angriperen også nodene dens, og en servernode har Docker på serveren sin i hendene, noe som er root der. Beskytt hjemmeinstansen med et passord og hold den unna internett. Blir en node tatt over, får angriperen ingen annen node og ikke noe repository som tilhører en annen node, og kan ikke slette historikk på mottaksserveren. Detaljene står under [Noder i sikkerhetsmodellen](configuration.md#nodes).

[Gjenopprettingssettet](offsite-recovery.md#recovery-kit) har et kapittel **Nodes** med nøkkelen til hver node, restic-passordet og repositoryene, så du kan hente tilbake en node eller gjenopprette sikkerhetskopiene dens med bare restic.
