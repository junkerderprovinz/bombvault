# Noder

En node er en anden BombVault, der har sluttet sig til din med sætningen på tolv ord, for eksempel på en VPS, på en lille server hos en ven eller på en computer med [skrivebordsappen](desktop.md). Den BombVault, den har sluttet sig til, som denne side kalder **hjemmeinstansen**, kan planlægge dens sikkerhedskopier: hvad den tager sikkerhedskopi af, hvornår, og hvor sikkerhedskopierne skal hen. Du passer den fra hjemmeinstansens brugerflade, ved siden af dine egne poster.

![Kortet for noden vps-falkenstein på siden Instanser: Forbundet, dens version, dens sikkerhedskopier på modtageserveren og hvornår hvert område tager sikkerhedskopi.](assets/screenshots/nodes/card-dark.png#only-dark)
![Kortet for noden vps-falkenstein på siden Instanser: Forbundet, dens version, dens sikkerhedskopier på modtageserveren og hvornår hvert område tager sikkerhedskopi.](assets/screenshots/nodes/card-light.png#only-light)

## Sådan virker det {#how-it-works}

- **Noden laver sin egen nøgle.** Når hjemmeinstansen tager den til sig, laver noden den nøgle, som dens forbindelse og dens sikkerhedskopier afledes af, og giver hjemmeinstansen en kopi over gruppen, forseglet, så kun hjemmeinstansen kan åbne den. Med den kopi når hjemmeinstansen noden og åbner dens sikkerhedskopier.
- **Noden har ikke brug for en åben port.** Hjemmeinstansen og noden taler sammen gennem videresenderen over deres egen private forbindelse. Hjemmeinstansen starter hvert kald og signerer det, og noden beder den ikke om andet end sit goddag. Den eneste destination, der kræver en åben port, er [at beholde sikkerhedskopierne på noden](#keep-on-node).
- **Sikkerhedskopier går aldrig over videresenderen.** Noden sender dem direkte til det sted, du har valgt: hjemmeinstansens modtageserver, en af dens destinationer eller en rest-server på selve noden.
- **Hjemmeinstansen planlægger nodens sikkerhedskopier.** Så længe hjemmeinstansen planlægger en node, starter den dens sikkerhedskopier, holder øje med, hvordan de går, og sender advarslerne. Med **Lad denne server planlægge det** slået fra bliver noden i gruppen som medlem og tager sikkerhedskopier efter sin egen plan.
- **En server tager sikkerhedskopier af containere og mappesæt, en computer af mapper.** VM'er, flashdrevet, ZFS-datasæt og auto-sikkerhedskopien bliver hos fulde installationer.
- **Noder, der blev tilføjet med en compose-fil, virker fortsat.** Sådan en node beholder sin `APP_KEY` og sin `NODE_HOME`, og denne side gælder også for den. Nye noder slutter sig til med sætningen.

Forbindelsen bruger hjemmeinstansens egen videresender, når dens gruppe har en, og ellers projektets videresender.

## Før du går i gang {#before-you-start}

- **En login-adgangskode på hjemmeinstansen.** De tolv ord vises først, når du har logget ind igen med adgangskoden, se [Login](configuration.md#login). At frigive en node og åbne dens poster kræver også et login.
- **BombVault på den nye instans.** På en server installerer du den som beskrevet under [Kom godt i gang](getting-started.md#generic-docker-host). På en Windows- eller Linux-computer installerer du [skrivebordsappen](desktop.md#install). En BombVault, der selv har noder, kan ikke selv blive en node.
- **Et sted til sikkerhedskopierne**, et af de tre under [Hvor sikkerhedskopierne går hen](#placement). Modtageserveren er det sikreste valg, fordi noden ikke kan slette noget dér.

## Tilføj en node {#add}

1. Åbn **Instanser** på hjemmeinstansen, og vælg **Tilføj** nederst til højre.
2. **Type.** Vælg **Server med BombVault** eller **Computer**, og vælg **Næste**. Så længe området **ZFS-datasæt** er slået til, tilbyder vinduet også **ZFS-server**, som ikke kører BombVault og nås over SSH, se [Push til en ZFS-server](zfs-datasets.md#replica-push).
3. **Sætning.** Vælg **Vis sætning**, og log ind igen, hvis hjemmeinstansen beder om det. De tolv ord vises, og **Kopier** lægger dem i udklipsholderen. Er hjemmeinstansen endnu ikke i nogen gruppe, så vælg **Generer sætning** i stedet. Indtast derefter ordene på den nye instans:

    - **På en server** åbner du BombVaults brugerflade dér, går til **Indstillinger, Parring**, vælger **Indtast sætning** og indtaster de tolv ord.
    - **På en computer** vælger du **Forbind til min server**, første gang skrivebordsappen starter, eller senere **Indtast sætning** under **Indstillinger, Parring**, se [Slut dig til en server](desktop.md#join).

    Vinduet venter med **Venter på, at serveren tilslutter sig…** og siger derefter **vps-helsinki har tilsluttet sig denne server.** Vælg **Næste**.

4. **Planlæg.** **Lad denne server planlægge det** er slået til. Vælg, hvor sikkerhedskopierne skal hen, og udfyld det, stedet beder om. **Sikkerhedskopierer dagligt kl.** er tidspunktet, hvor begge områder starter. Hjemmeinstansen foreslår en halv time efter sine egne containerkopier, så de to ikke bruger de samme diske på samme tid. Senere kan du give hvert område sin egen plan på kortet.

    ![Trinnet Planlæg: modtageserveren valgt, Adresse til noder udfyldt med en https-adresse og Sikkerhedskopierer dagligt kl. 03:00.](assets/screenshots/nodes/add-placement-dark.png#only-dark)
    ![Trinnet Planlæg: modtageserveren valgt, Adresse til noder udfyldt med en https-adresse og Sikkerhedskopierer dagligt kl. 03:00.](assets/screenshots/nodes/add-placement-light.png#only-light)

5. Vælg **Færdig**. Hjemmeinstansen gemmer planen, fortæller noden, hvor dens sikkerhedskopier skal hen, tjekker, at den kan nå dem, og siger **Sikkerhedskopierne går til https://backup.tower.example.org.**

Med **Lad denne server planlægge det** slået fra efterlader **Færdig** noden som medlem af gruppen, og den fortsætter med sin egen plan. Dens kort har den samme kontakt, så du kan slå planlægningen til senere. Mens hjemmeinstansen planlægger noden, springer nodens egen tidsplan dens containere og mapper over, og hjemmeinstansen starter dem i stedet.

En computer fungerer på samme måde, med to forskelle: Den tager kun sikkerhedskopier af mapper, så **Sikkerhedskopierer dagligt kl.** starter dens mapper, og den kan ikke selv beholde sine sikkerhedskopier. Virker modtageserverens adresse kun inden for dit hjemmenetværk, siger trinnet det. En bærbar computer, der er væk hjemmefra, holder så sine sikkerhedskopier tilbage, indtil den er hjemme igen eller forbundet over en VPN.

### Eksempel: en VPS, der tager sikkerhedskopier til modtageserveren {#example-vps}

Hjemmeinstansen er en Unraid-boks ved navn `tower`, der kører [modtageserveren](offsite-recovery.md#receiving-server). En reverse proxy udgiver den som `https://backup.tower.example.org`. VPS'en `vps-helsinki` kører Nextcloud og Caddy, med deres data under `/srv/appdata`.

1. Start BombVault på VPS'en med den generiske compose-fil, med volumen Host Data og `HOST_SOURCE_ROOT` sat til `/srv/appdata` og en `APP_KEY` for sig selv, se [Den ene påkrævede indstilling](getting-started.md#the-one-required-setting). Porten er bundet til `127.0.0.1`, så brugerfladen holdes væk fra internettet:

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

2. `docker compose up -d`, åbn derefter en tunnel med `ssh -L 3443:localhost:3443 vps-helsinki`, og åbn `https://localhost:3443` på din computer.
3. På `tower`: **Instanser**, **Tilføj**, **Server med BombVault**, **Næste**, **Vis sætning**. På VPS'en: **Indstillinger, Parring**, **Indtast sætning**, og indtast de tolv ord.
4. Et par sekunder senere siger vinduet på `tower` **vps-helsinki har tilsluttet sig denne server.** Vælg **Næste**.
5. Vælg **Denne instans' modtageserver**, og skriv `https://backup.tower.example.org` under **Adresse til noder**. Hjemmeinstansens containere tager sikkerhedskopi kl. 02:30, så vinduet foreslår 03:00. Behold det, og vælg **Færdig**.
6. Kl. 03:00 starter hjemmeinstansen nodens sikkerhedskopier. Næste morgen viser kortet for `vps-helsinki` under **Instanser** dens seneste sikkerhedskopi, og **Sikkerhedskopier** viser dens containere i et område for sig.

Hvordan BombVault finder en containers data på en almindelig Docker-vært, står under [Genkendelse af sikkerhedskopiernes kilder](configuration.md#backup-source-detection).

## Hvor sikkerhedskopierne går hen {#placement}

Hver node har én destination for begge sine områder. **Skift destination** på dens kort ændrer den, når noden er online. Det nye sted får nye repositories, og sikkerhedskopierne på det gamle sted bliver, hvor de er.

### Denne instans' modtageserver {#to-receiver}

Noden skriver til hjemmeinstansens modtageserver i append-only-tilstand: den kan tilføje sikkerhedskopier, men ikke slette nogen. Den får sit eget login dér, opkaldt efter noden, og ét repository pr. område i sin egen mappe. Hjemmeinstansen tilføjer sin egen nøgle til hvert repository og beskærer dem selv, da noden ikke kan.

Kører hjemmeinstansen endnu ingen modtageserver, siger trinnet det og tilbyder **Opsæt modtageserver**. Hjemmeinstansen behøver ingen gruppe til det. Vælg en mappe på en share og en port, vælg **Opsæt og fortsæt** og derefter **Færdig**, når vinduet viser serveren, så fortsætter trinnet med den. Detaljerne står under [Modtageserver](offsite-recovery.md#receiving-server).

Noden når serveren på **Adresse til noder**, som du sætter i trinnet Planlæg eller i vinduet **Modtageserver**. En node sender som regel fra internettet, så adressen skal være en af disse:

- `https://`, for eksempel bag en reverse proxy, Pangolin eller en tunnel. Viser serveren sit eget certifikat i stedet for et fra en offentlig udsteder, så indsæt det i PEM-format under **Certifikat**.
- `http://` med en privat IP-adresse, som `10.0.0.5` på en WireGuard-forbindelse eller `100.101.102.103` på Tailscale.

Almindelig `http://` til en offentlig adresse afvises, fordi noden ellers ville sende sine sikkerhedskopier ukrypteret over internettet. Når du ændrer adressen, giver hjemmeinstansen besked til hver node på modtageren, og en node, der er væk, hører det, så snart den er tilbage.

### En destination {#to-location}

Noden skriver til en af hjemmeinstansens destinationer, som den selv kan nå: en S3-tjeneste eller en REST-server, over `https://` eller på en privat adresse. Dens repositories ligger dér i `bombvault-node-<node id>-containers` og `bombvault-node-<node id>-files`.

Noden logger ind med [gemte adgangsoplysninger](offsite-recovery.md#sign-ins), der er lavet til den, og de skal være andre end dem, hjemmeinstansen skriver til destinationen med. Tilføj nogle først, hvis vinduet siger, at der ikke er nogen. Med de adgangsoplysninger kan noden som regel slette det, der ligger på destinationen, i modsætning til på modtageserveren, og vinduet siger det.

### Behold dem på noden {#keep-on-node}

Noden beholder selv sine sikkerhedskopier, bag sin egen rest-server i append-only-tilstand, og hjemmeinstansen henter en kopi af hvert område ind i sin egen lagring. Det passer til en server, som hjemmeinstansen ikke kan tilbyde plads. Det er den eneste destination, der kræver en åben port, og en computer tilbyder den ikke.

![Trinnet Planlæg med Behold dem på noden valgt, adressen https://203.0.113.7:8443 og bemærkningen om den åbne port.](assets/screenshots/nodes/add-keep-dark.png#only-dark)
![Trinnet Planlæg med Behold dem på noden valgt, adressen https://203.0.113.7:8443 og bemærkningen om den åbne port.](assets/screenshots/nodes/add-keep-light.png#only-light)

1. Under **Nodens adresse** skriver du, hvor hjemmeinstansen når noden: dens offentlige adresse og en ledig port, som `https://203.0.113.7:8443`, uden mappe efter. Brug kun `http://` med en privat adresse, som ovenfor.
2. Noden starter containeren `bombvault-node-rest-server` på den port, med sine repositories i mappen `bombvault-node` under Host Data. Med `https://` laver den et certifikat til den adresse, og hjemmeinstansen fastlåser det.
3. Åbn porten i nodens firewall, så hjemmeinstansen kan nå den. En port, som en anden container på noden allerede holder, afvises med den containers navn.

Hjemmeinstansen henter et område lige efter, at nodens sikkerhedskopier af det er færdige, og som reserve hver time kvart over, også med **Hentning** slået fra. Det, hjemmeinstansen har hentet, bliver hos den som enhver [hentet kopi](offsite-recovery.md#receiver), også efter at noden er væk. Noden beskærer sine egne repositories, når hjemmeinstansen beder om det, da dens rest-server ikke tager imod sletninger, og dens mappesæt udelader mappen `bombvault-node`, så den aldrig tager sikkerhedskopi af sine egne sikkerhedskopier.

### Off-site-kopier sammen med hjemmeinstansens {#copy-onward}

Slå **Kopiér eksternt sammen med denne instans' sikkerhedskopier** til i trinnet Planlæg eller under **Skift destination**, så kopierer hjemmeinstansen nodens containere og mappesæt til de destinationer, som dens egne Containers og Mapper kopierer til, efter samme plan. Noden skal ikke have sin egen mappe eller sin egen kopiplan til det.

- Kopierne ligger i de samme repositories som hjemmeinstansens kopier, under nodens vært. Hjemmeinstansens regler på destinationen lader dem være, og hjemmeinstansen beholder dem efter nodens regel, den samme, som den [beskærer nodens sikkerhedskopier](#schedule) efter.
- Hjemmeinstansen læser nodens repositories med sin egen nøgle og skriver med sit eget login til destinationen. Noden får ingen nye loginoplysninger, og modtageserveren forbliver append-only. For en node, der selv beholder sine sikkerhedskopier, kopierer hjemmeinstansen det, den har hentet.
- Nodens repositories har deres egne chunker-indstillinger, så deres kopier deler kun lidt data med hjemmeinstansens på destinationen.
- På en append-only-destination bliver intet beskåret, som med hjemmeinstansens egne kopier. Et [delt arkiv](offsite-recovery.md#shared-repository) får ingen kopier af en node, fordi dets ejer beskærer det efter reglerne for gruppens servere.
- Kortet viser **Kopier går til** og destinationerne. En kopi, der mislykkes, er en fejl på kortet og sender en advarsel, se [Hold øje med dine noder](#watch).
- Slået fra kopierer hjemmeinstansen ikke mere. De kopier, der allerede er der, bliver, og hjemmeinstansens regler lader dem stadig være.

#### Eksempel: en VPS kopieret til B2 med hjemmeinstansens containere {#example-copy-onward}

`tower` beholder 7 sikkerhedskopier af hver container under **Hvor længe der gemmes** og kopierer sine Containers til en B2-bucket hver nat kl. 04:00. Bucketen beholder de seneste 14. `vps-helsinki` tager sikkerhedskopi til modtageserveren på `tower`, hvor dens sikkerhedskopier beskæres efter de samme 7. Med kontakten slået til kopierer `tower` også VPS'ens containere til bucketen kl. 04:00. Bucketen rummer så 14 sikkerhedskopier af hver container fra `tower` og 7 af hver af VPS'ens.

## Hvornår noder tager sikkerhedskopi {#schedule}

Hjemmeinstansen ejer tidsplanen for hver node, den planlægger. Kortet viser en plan pr. område, som **Containers** *Dagligt kl. 2:00* og **Mapper** *Ugentligt (søn) kl. 4:00*, og en computers kort viser kun **Mapper**. Et klik åbner den samme editor som under [Tidsplaner](schedules.md#plans), og en ændring gemmes med det samme.

![Planen for en nodes containere åbnet fra dens kort, med Fra, Dagligt, Ugentligt, Hver N. dag og Cron.](assets/screenshots/nodes/schedule-dark.png#only-dark)
![Planen for en nodes containere åbnet fra dens kort, med Fra, Dagligt, Ugentligt, Hver N. dag og Cron.](assets/screenshots/nodes/schedule-light.png#only-light)

- **En node, der har været væk,** starter de sikkerhedskopier, den gik glip af, så snart den er tilbage. Hjemmeinstansen kigger hvert femte minut. En computer, der har været slukket eller i dvale, gør det samme.
- **En node, der er optaget,** bliver spurgt igen fem minutter senere.
- **En computer holder en sikkerhedskopi, der skal tages, tilbage,** mens den kører på batteri, er på et forbrugsafregnet netværk, er sat på pause af nogen ved den eller ikke kan nå det sted, dens sikkerhedskopier skal hen. Dens kort viser så **Sikkerhedskopi venter** med årsagen, som **På batteri**, ved siden af **Seneste sikkerhedskopi**.
- **Mens hjemmeinstansen beskærer** en nodes gamle sikkerhedskopier, starter noden intet, før den er færdig. På modtageserveren og på selve noden åbner dette vindue hver søndag kl. 03:00 og varer op til seks timer. På en destination følger det hjemmeinstansens plan for off-site-kopien til den destination. Hjemmeinstansen beholder sikkerhedskopierne efter sin egen regel for området under **Hvor længe der gemmes**, eller efter destinationens regel, hvor den har en.
- **I nodens liste over kørsler** vises de sikkerhedskopieringer og gendannelser, hjemmeinstansen har startet, som startet af hjemmeinstansen.

## Hold øje med dine noder {#watch}

Kortet **Noder** i oversigten sammenfatter dine noder: hvor mange der er forbundet, og hvilke der har fejl eller åbne afvigelser eller er inaktive. Det dukker op, så snart du har en node. Et klik fører til **Instanser**, hvor hver node har sit eget kort med sin seneste sikkerhedskopi og sine fejl.

![Kortet Noder i oversigten: én af tre noder forbundet, to fejl, én afvigelse og én inaktiv node.](assets/screenshots/nodes/overview-card-dark.png#only-dark)
![Kortet Noder i oversigten: én af tre noder forbundet, to fejl, én afvigelse og én inaktiv node.](assets/screenshots/nodes/overview-card-light.png#only-light)

Hjemmeinstansen sender én advarsel pr. hændelse gennem sine [notifikationskanaler](notifications.md), og den næste først, når den hændelse er overstået:

- **En sikkerhedskopiering mislykkedes**, for eksempel *BombVault: vps-helsinki: backup failed*, med posten og årsagen. En senere sikkerhedskopiering af den post, der lykkes, afslutter hændelsen.
- **Noden kan ikke nås**, for eksempel *BombVault: vps-helsinki is out of reach*. Hjemmeinstansen venter lige så længe som den korteste dødmandsknap på nodens repositories, 26 timer, medmindre du ændrer det, eller 6 timer, så længe noden endnu ikke har en destination.
- **En off-site-kopi mislykkedes**, for eksempel *BombVault: vps-helsinki: off-site copy failed*, når hjemmeinstansen ikke kunne kopiere nodens sikkerhedskopier til en af sine destinationer. Den næste kopi, der går igennem, afslutter hændelsen.

Hjemmeinstansens modtagerovervågning holder også øje med hvert repository for en node, med en dødmandsknap og et dagligt `restic check` kl. 04:00, se [Modtager og henter](offsite-recovery.md#receiver).

## En nodes poster {#entries}

Under **Sikkerhedskopier** har listerne Containers og Mapper et område for hver node under dine egne poster, og en computer har kun et i listen Mapper. Nodens egen container er ikke med. **Sikkerhedskopier nu** i en posts menu starter dens sikkerhedskopiering på noden, og **Åbn** åbner dens side.

I en nodes område i listen Mapper tilføjer **Tilføj mappesæt** et mappesæt på noden, og **Rediger** i et sæts menu ændrer det. Begge åbner det samme vindue som for dine egne sæt. Mappevælgeren i det gennemser nodens mapper, men laver ikke nye mapper der.

![Området for noden vps-falkenstein i listen Containers: nextcloud, nextcloud-db, caddy og uptime-kuma.](assets/screenshots/nodes/backups-section-dark.png#only-dark)
![Området for noden vps-falkenstein i listen Containers: nextcloud, nextcloud-db, caddy og uptime-kuma.](assets/screenshots/nodes/backups-section-light.png#only-light)

Siden for en post på en node siger **På** og nodens navn og viser dens sikkerhedskopier. **Gendan** på en af dem gendanner posten på noden og erstatter det, der er der nu. En container stoppes til det, ligesom på hjemmeinstansen.

![Siden for nextcloud på vps-falkenstein med dens sikkerhedskopier og en knap Gendan ved siden af hver.](assets/screenshots/nodes/entry-dark.png#only-dark)
![Siden for nextcloud på vps-falkenstein med dens sikkerhedskopier og en knap Gendan ved siden af hver.](assets/screenshots/nodes/entry-light.png#only-light)

Gennem hjemmeinstansen når du en fast liste over nodens egne ruter: dens containere, mappesæt, kørsler og afvigelser, og at sikkerhedskopiere og gendanne dem. Nodens indstillinger, nøgler og lagring er uden for rækkevidde, og intet på den liste sletter noget. Se [Noder i API'et](api.md#nodes).

## Forbind igen og frigiv {#replace-release}

**Forbind igen** på en nodes kort viser de tolv ord igen efter et login med adgangskoden. Brug det, når noden er sat op på ny, på den samme server eller på en anden: installer BombVault dér, indtast ordene under **Indstillinger, Parring**, og luk den gamle server ned, hvis den stadig kører. Noden får sin nøgle tilbage over gruppens forbindelse og finder sine sikkerhedskopier. Hjemmeinstansen gemmer hver nodes mappesæt, dens containere med det, der skal til for at genskabe dem, og dens kørsler, og giver den det hele tilbage før næste sikkerhedskopi, så noden kan gendanne en container, der er væk. På en ny server starter en node, der selv beholder sine sikkerhedskopier, med tomme repositories. Dens tidligere sikkerhedskopier bliver i de kopier, hjemmeinstansen har hentet.

En BombVault, der kørte for sig selv, før den tog nodens plads, fortsætter med sin egen plan, og dens kort viser, at den venter på at blive planlagt. Så snart du slår **Lad denne server planlægge det** til, går dens sikkerhedskopier derhen, hvor den gamle nodes gik, og hjemmeinstansen giver den tilbage, hvad den har gemt.

En node, der blev tilføjet med en compose-fil, kommer tilbage med den samme fil: Samme `APP_KEY` og `NODE_HOME` gør den til den samme node igen. To servere med samme `APP_KEY` tæller som én node, så kør aldrig begge.

**Frigiv** lader en node gå. Den holder op med at tage imod ordrer fra hjemmeinstansen og tager ikke flere sikkerhedskopier for den. Dens sikkerhedskopier bliver, hvor de er, og det gør hver kopi, hjemmeinstansen har hentet, også. Dens login på modtageserveren forsvinder, og hjemmeinstansen holder op med at overvåge dens repositories. En node, der er væk, når du frigiver den, beholder sit kort som **Frigives**, indtil den hører det. Skal hjemmeinstansen planlægge den igen, så tilføj den med **Tilføj** som en ny node.

## Sikkerhed {#security}

Bliver hjemmeinstansen overtaget, styrer angriberen også dens noder, og en servernode har Docker på sin server i hænderne, hvilket er root dér. Beskyt hjemmeinstansen med en adgangskode, og hold den væk fra internettet. Bliver en node overtaget, får angriberen ingen anden node og ingen anden nodes repository og kan ikke slette historik på modtageserveren. Detaljerne står under [Noder i sikkerhedsmodellen](configuration.md#nodes).

[Gendannelseskittet](offsite-recovery.md#recovery-kit) har et kapitel **Nodes** med hver nodes nøgle, dens restic-adgangskode og dens repositories, så du kan få en node tilbage eller gendanne dens sikkerhedskopier med restic alene.
