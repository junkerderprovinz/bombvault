# Nodes

Een node is een andere BombVault die zich met de frase van twaalf woorden bij de jouwe heeft aangesloten, bijvoorbeeld op een VPS, op een kleine server bij een vriend of op een computer met de [desktop-app](desktop.md). De BombVault waarbij hij zich heeft aangesloten, op deze pagina de **thuisinstantie** genoemd, kan zijn back-ups plannen: waarvan hij een back-up maakt, wanneer, en waar de back-ups heen gaan. Je beheert hem vanuit de webinterface van de thuisinstantie, naast je eigen items.

![De kaart van de node vps-falkenstein op de pagina Instanties: Verbonden, zijn versie, zijn back-ups op de ontvangserver en wanneer elk onderdeel een back-up maakt.](assets/screenshots/nodes/card-dark.png#only-dark)
![De kaart van de node vps-falkenstein op de pagina Instanties: Verbonden, zijn versie, zijn back-ups op de ontvangserver en wanneer elk onderdeel een back-up maakt.](assets/screenshots/nodes/card-light.png#only-light)

## Zo werkt het {#how-it-works}

- **De node maakt zijn eigen sleutel.** Als de thuisinstantie hem opneemt, maakt de node de sleutel waarvan zijn verbinding en zijn back-ups worden afgeleid, en geeft hij de thuisinstantie via de groep een kopie, zo verzegeld dat alleen zij hem kan openen. Met die kopie bereikt de thuisinstantie de node en opent ze zijn back-ups.
- **De node heeft geen open poort nodig.** De thuisinstantie en de node praten via de relay over een eigen privéverbinding. De thuisinstantie begint elke aanroep en ondertekent hem, en de node vraagt haar om niets behalve zijn hallo. De enige bestemming die een open poort nodig heeft, is [de back-ups op de node bewaren](#keep-on-node).
- **Back-ups gaan nooit over de relay.** De node stuurt ze rechtstreeks naar de plek die je hebt gekozen: de ontvangserver van de thuisinstantie, een van haar bestemmingen of een rest-server op de node zelf.
- **De thuisinstantie plant de back-ups van de node.** Zolang de thuisinstantie een node plant, start ze zijn back-ups, houdt ze bij hoe ze verlopen en stuurt ze de waarschuwingen. Staat **Laat deze server het plannen** uit, dan blijft de node lid van de groep en maakt hij back-ups volgens zijn eigen planning.
- **Een server maakt back-ups van containers en mappensets, een computer van mappen.** VM's, de flash, ZFS-datasets en de zelf-back-up blijven bij volledige installaties.
- **Nodes die met een compose-bestand zijn toegevoegd, blijven werken.** Zo'n node houdt zijn `APP_KEY` en `NODE_HOME`, en deze pagina geldt ook voor hem. Nieuwe nodes sluiten zich aan met de frase.

De verbinding gebruikt de eigen relay van de thuisinstantie als haar groep er een heeft, en anders de relay van het project.

## Voordat je begint {#before-you-start}

- **Een inlogwachtwoord op de thuisinstantie.** De twaalf woorden verschijnen pas nadat je je opnieuw met het wachtwoord hebt aangemeld, zie [Inloggen](configuration.md#login). Een node vrijgeven en zijn items openen vragen ook een aanmelding.
- **BombVault op de nieuwe instantie.** Installeer het op een server zoals [Aan de slag](getting-started.md#generic-docker-host) beschrijft. Installeer op een Windows- of Linux-computer de [desktop-app](desktop.md#install). Een BombVault met eigen nodes kan zelf geen node worden.
- **Een plek voor de back-ups**, een van de drie onder [Waar de back-ups heen gaan](#placement). De ontvangserver is de veiligste keuze, omdat de node daar niets kan verwijderen.

## Een node toevoegen {#add}

1. Open op de thuisinstantie **Instanties** en kies rechtsonder **Toevoegen**.
2. **Soort.** Kies **Server met BombVault** of **Computer** en kies **Volgende**. Zolang het onderdeel **ZFS-datasets** aan staat, biedt het venster ook **ZFS-server** aan. Die draait geen BombVault en wordt via SSH bereikt, zie [Naar een ZFS-server pushen](zfs-datasets.md#replica-push).
3. **Frase.** Kies **Frase tonen** en meld je opnieuw aan als de thuisinstantie daarom vraagt. De twaalf woorden verschijnen, en **Kopiëren** zet ze op het klembord. Zit de thuisinstantie nog in geen enkele groep, kies dan **Frase genereren**. Voer de woorden daarna in op de nieuwe instantie:

    - **Op een server** open je daar de webinterface van BombVault, ga je naar **Instellingen, Koppeling**, kies je **Frase invoeren** en voer je de twaalf woorden in.
    - **Op een computer** kies je bij de eerste start van de desktop-app **Verbinden met mijn server**, of later **Frase invoeren** onder **Instellingen, Koppeling**, zie [Aansluiten bij een server](desktop.md#join).

    Het venster wacht met **Wachten tot de server zich aansluit…** en zegt daarna **vps-helsinki heeft zich bij deze server aangesloten.** Kies **Volgende**.

4. **Plannen.** **Laat deze server het plannen** staat aan. Kies waar de back-ups heen gaan en vul in wat die plek vraagt. **Maakt dagelijks back-ups om** is het tijdstip waarop beide onderdelen starten. De thuisinstantie stelt een half uur na haar eigen containerback-ups voor, zodat de twee niet tegelijk dezelfde schijven gebruiken. Later kun je elk onderdeel op de kaart een eigen planning geven.

    ![De stap Plannen: de ontvangserver gekozen, Adres voor nodes ingevuld met een https-adres en Maakt dagelijks back-ups om 03:00.](assets/screenshots/nodes/add-placement-dark.png#only-dark)
    ![De stap Plannen: de ontvangserver gekozen, Adres voor nodes ingevuld met een https-adres en Maakt dagelijks back-ups om 03:00.](assets/screenshots/nodes/add-placement-light.png#only-light)

5. Kies **Klaar**. De thuisinstantie slaat de planning op, vertelt de node waar zijn back-ups heen gaan, controleert of hij die plek bereikt en zegt **Back-ups gaan naar https://backup.tower.example.org.**

Staat **Laat deze server het plannen** uit, dan blijft de node na **Klaar** lid van de groep en gaat hij door met zijn eigen planning. Zijn kaart heeft dezelfde schakelaar om het plannen later aan te zetten. Zolang de thuisinstantie de node plant, slaat de eigen planning van de node zijn containers en mappen over, en de thuisinstantie start ze in plaats daarvan.

Een computer werkt op dezelfde manier, met twee verschillen: hij maakt alleen back-ups van mappen, dus **Maakt dagelijks back-ups om** start zijn mappen, en hij kan zijn back-ups niet zelf bewaren. Werkt het adres van de ontvangserver alleen binnen je thuisnetwerk, dan meldt de stap dat. Een laptop die niet thuis is, houdt zijn back-ups dan tegen tot hij weer thuis is of via een VPN verbonden is.

### Voorbeeld: een VPS die back-ups maakt naar de ontvangserver {#example-vps}

De thuisinstantie is een Unraid-machine met de naam `tower` die de [ontvangserver](offsite-recovery.md#receiving-server) draait. Een reverse proxy publiceert hem als `https://backup.tower.example.org`. De VPS `vps-helsinki` draait Nextcloud en Caddy, met hun data onder `/srv/appdata`.

1. Start op de VPS BombVault met het gewone compose-bestand, met het volume Host Data en `HOST_SOURCE_ROOT` op `/srv/appdata` en een eigen `APP_KEY`, zie [De enige vereiste instelling](getting-started.md#the-one-required-setting). De poort is gebonden aan `127.0.0.1`, zodat de webinterface van het internet af blijft:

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

2. `docker compose up -d`, open dan een tunnel met `ssh -L 3443:localhost:3443 vps-helsinki` en open `https://localhost:3443` op je computer.
3. Op `tower`: **Instanties**, **Toevoegen**, **Server met BombVault**, **Volgende**, **Frase tonen**. Op de VPS: **Instellingen, Koppeling**, **Frase invoeren**, en voer de twaalf woorden in.
4. Een paar seconden later zegt het venster op `tower` **vps-helsinki heeft zich bij deze server aangesloten.** Kies **Volgende**.
5. Kies **Ontvangserver van deze instantie** en typ `https://backup.tower.example.org` onder **Adres voor nodes**. De containers van de thuisinstantie maken om 02:30 een back-up, dus het venster stelt 03:00 voor. Laat dat zo en kies **Klaar**.
6. Om 03:00 start de thuisinstantie de back-ups van de node. De volgende ochtend toont de kaart van `vps-helsinki` onder **Instanties** zijn laatste back-up, en **Back-ups** toont zijn containers in een eigen onderdeel.

Hoe BombVault de data van een container op een gewone Docker-host vindt, staat onder [Detectie van back-upbronnen](configuration.md#backup-source-detection).

## Waar de back-ups heen gaan {#placement}

Elke node heeft één bestemming voor beide onderdelen. **Bestemming wijzigen** op zijn kaart past die aan zodra de node online is. De nieuwe plek krijgt nieuwe repository's, en de back-ups op de oude plek blijven waar ze zijn.

### Ontvangserver van deze instantie {#to-receiver}

De node schrijft in append-only-modus naar de ontvangserver van de thuisinstantie: hij kan back-ups toevoegen, maar er geen verwijderen. Hij krijgt daar een eigen login, genoemd naar de node, en één repository per onderdeel in zijn eigen map. De thuisinstantie voegt haar eigen sleutel aan elk repository toe en schoont ze zelf op, omdat de node dat niet kan.

Draait de thuisinstantie nog geen ontvangserver, dan zegt de stap dat en biedt **Ontvangserver instellen** aan. De thuisinstantie heeft daar geen groep voor nodig. Kies een map op een share en een poort, kies **Instellen en doorgaan** en daarna **Klaar** zodra het venster de server toont, en de stap gaat ermee verder. De details staan onder [Ontvangserver](offsite-recovery.md#receiving-server).

De node bereikt de server op het **Adres voor nodes**, dat je instelt bij de stap Plannen of in het venster **Ontvangserver**. Een node verstuurt meestal vanaf het internet, dus het adres moet een van deze zijn:

- `https://`, bijvoorbeeld achter een reverse proxy, Pangolin of een tunnel. Toont de server een eigen certificaat in plaats van een certificaat van een publieke instantie, plak het dan in PEM-formaat onder **Certificaat**.
- `http://` met een privé-IP-adres, zoals `10.0.0.5` op een WireGuard-verbinding of `100.101.102.103` op Tailscale.

Gewoon `http://` naar een publiek adres wordt geweigerd, omdat de node zijn back-ups dan onversleuteld over het internet zou sturen. Wijzig je het adres, dan laat de thuisinstantie het elke node op de ontvanger weten, en een node die weg is, hoort het zodra hij terug is.

### Een bestemming {#to-location}

De node schrijft naar een bestemming van de thuisinstantie die hij zelf kan bereiken: een S3-dienst of een REST-server, via `https://` of op een privéadres. Zijn repository's staan daar in `bombvault-node-<node id>-containers` en `bombvault-node-<node id>-files`.

De node meldt zich aan met [opgeslagen inloggegevens](offsite-recovery.md#sign-ins) die voor hem zijn gemaakt, en die moeten verschillen van de inloggegevens waarmee de thuisinstantie naar de bestemming schrijft. Voeg ze eerst toe als het venster zegt dat er geen zijn. Met die inloggegevens kan de node meestal verwijderen wat er op de bestemming staat, anders dan op de ontvangserver, en het venster wijst je daarop.

### Op de node bewaren {#keep-on-node}

De node bewaart zijn back-ups zelf, achter een eigen rest-server in append-only-modus, en de thuisinstantie haalt van elk onderdeel een kopie op naar haar eigen opslag. Dat past bij een server waaraan de thuisinstantie geen plek kan bieden. Het is de enige bestemming die een open poort nodig heeft, en een computer biedt hem niet aan.

![De stap Plannen met Op de node bewaren gekozen, het adres https://203.0.113.7:8443 en de opmerking over de open poort.](assets/screenshots/nodes/add-keep-dark.png#only-dark)
![De stap Plannen met Op de node bewaren gekozen, het adres https://203.0.113.7:8443 en de opmerking over de open poort.](assets/screenshots/nodes/add-keep-light.png#only-light)

1. Typ onder **Adres van de node** waar de thuisinstantie de node bereikt: zijn publieke adres en een vrije poort, zoals `https://203.0.113.7:8443`, zonder map erachter. Gebruik `http://` alleen met een privéadres, zoals hierboven.
2. De node start de container `bombvault-node-rest-server` op die poort, met zijn repository's in de map `bombvault-node` onder Host Data. Met `https://` maakt hij een certificaat voor dat adres, en de thuisinstantie pint het vast.
3. Zet de poort open in de firewall van de node, zodat de thuisinstantie hem kan bereiken. Een poort die een andere container op de node al bezet, wordt geweigerd met de naam van die container.

De thuisinstantie haalt een onderdeel op direct nadat de back-ups van de node voor dat onderdeel klaar zijn, en als reserve elk uur om kwart over, ook als **Ophalen** uitstaat. Wat de thuisinstantie heeft opgehaald, blijft bij haar zoals elke [opgehaalde kopie](offsite-recovery.md#receiver), ook als de node weg is. De node schoont zijn eigen repository's op als de thuisinstantie daarom vraagt, omdat zijn rest-server geen verwijderingen aanneemt, en zijn mappensets slaan de map `bombvault-node` over, zodat hij nooit een back-up van zijn eigen back-ups maakt.

### Off-site-kopieën samen met die van de thuisinstantie {#copy-onward}

Zet **Off-site kopiëren met de back-ups van deze instantie** aan in de stap Plannen of onder **Bestemming wijzigen**, en de thuisinstantie kopieert de containers en mappensets van de node naar de bestemmingen waar haar eigen Containers en Mappen naartoe kopiëren, volgens dezelfde planning. De node heeft hiervoor geen eigen map en geen eigen kopieerplanning nodig.

- De kopieën liggen in dezelfde repository's als de kopieën van de thuisinstantie, onder de host van de node. De regels van de thuisinstantie op de bestemming laten ze met rust, en de thuisinstantie bewaart ze volgens de regel van de node, dezelfde waarmee ze [de back-ups van de node opschoont](#schedule).
- De thuisinstantie leest de repository's van de node met haar eigen sleutel en schrijft met haar eigen inloggegevens voor de bestemming. De node krijgt geen nieuwe inloggegevens, en de ontvangserver blijft append-only. Bij een node die zijn back-ups zelf bewaart, kopieert de thuisinstantie wat ze heeft opgehaald.
- De repository's van de node hebben eigen chunker-instellingen, dus hun kopieën delen op de bestemming weinig gegevens met die van de thuisinstantie.
- Op een append-only-bestemming wordt niets opgeschoond, net als bij de eigen kopieën van de thuisinstantie. Een [gedeelde repository](offsite-recovery.md#shared-repository) krijgt geen kopieën van een node, omdat de eigenaar haar opschoont volgens de regels van de servers van de groep.
- De kaart toont **Kopieën gaan naar** en de bestemmingen. Een kopie die mislukt, is een fout op de kaart en stuurt een waarschuwing, zie [Je nodes in de gaten houden](#watch).
- Uitgeschakeld kopieert de thuisinstantie niets meer. De kopieën die er al zijn, blijven, en de regels van de thuisinstantie laten ze nog steeds met rust.

#### Voorbeeld: een VPS naar B2 gekopieerd met de containers van de thuisinstantie {#example-copy-onward}

`tower` bewaart onder **Hoe lang bewaren** 7 back-ups van elke container en kopieert zijn Containers elke nacht om 04:00 naar een B2-bucket. De bucket bewaart de laatste 14. `vps-helsinki` maakt back-ups naar de ontvangserver van `tower`, waar zijn back-ups worden opgeschoond volgens dezelfde 7. Met de schakelaar aan kopieert `tower` om 04:00 ook de containers van de VPS naar de bucket. De bucket bevat dan 14 back-ups van elke container van `tower` en 7 van elke container van de VPS.

## Wanneer nodes back-ups maken {#schedule}

De thuisinstantie beheert de planning van elke node die ze plant. De kaart toont een planning per onderdeel, zoals **Containers** *Dagelijks om 2:00* en **Mappen** *Wekelijks (zo) om 4:00*, en de kaart van een computer toont alleen **Mappen**. Een klik opent dezelfde editor als onder [Planningen](schedules.md#plans), en een wijziging is meteen opgeslagen.

![De planning voor de containers van een node, geopend vanaf zijn kaart, met Uit, Dagelijks, Wekelijks, Elke N dagen en Cron.](assets/screenshots/nodes/schedule-dark.png#only-dark)
![De planning voor de containers van een node, geopend vanaf zijn kaart, met Uit, Dagelijks, Wekelijks, Elke N dagen en Cron.](assets/screenshots/nodes/schedule-light.png#only-light)

- **Een node die weg was**, start de gemiste back-ups zodra hij terug is. De thuisinstantie kijkt elke vijf minuten. Een computer die uit stond of sliep, doet hetzelfde.
- **Een node die bezig is**, krijgt vijf minuten later opnieuw de vraag.
- **Een computer houdt een geplande back-up tegen** zolang hij op de batterij draait, op een netwerk met een datalimiet zit, door iemand achter de computer is gepauzeerd of de plek waar zijn back-ups heen gaan niet bereikt. Zijn kaart toont dan **Back-up wacht** met de reden, zoals **Op batterij**, naast **Laatste back-up**.
- **Terwijl de thuisinstantie** de oude back-ups van een node opschoont, start de node niets tot ze klaar is. Op de ontvangserver en op de node zelf gaat dat venster elke zondag om 03:00 open en duurt het tot zes uur. Op een bestemming volgt het de planning voor off-site-kopieën die de thuisinstantie voor die bestemming heeft. De thuisinstantie bewaart de back-ups volgens haar eigen regel voor het onderdeel onder **Hoe lang bewaren**, of volgens de regel van de bestemming als die er een heeft.
- **In de lijst met runs van de node** staan de back-ups en herstelacties die de thuisinstantie heeft gestart, als gestart door de thuisinstantie.

## Je nodes in de gaten houden {#watch}

De kaart **Nodes** in het overzicht vat je nodes samen: hoeveel er verbonden zijn, en welke fouten of openstaande anomalieën hebben of inactief zijn. Ze verschijnt zodra je een node hebt. Een klik leidt naar **Instanties**, waar elke node een eigen kaart heeft met zijn laatste back-up en zijn fouten.

![De kaart Nodes in het overzicht: een van drie nodes verbonden, twee fouten, een anomalie en een inactieve node.](assets/screenshots/nodes/overview-card-dark.png#only-dark)
![De kaart Nodes in het overzicht: een van drie nodes verbonden, twee fouten, een anomalie en een inactieve node.](assets/screenshots/nodes/overview-card-light.png#only-light)

De thuisinstantie stuurt één waarschuwing per voorval via haar [meldingskanalen](notifications.md), en de volgende pas als dat voorval voorbij is:

- **Een back-up is mislukt**, bijvoorbeeld *BombVault: vps-helsinki: backup failed*, met het item en de reden. Een latere back-up van dat item die slaagt, sluit het voorval af.
- **De node is onbereikbaar**, bijvoorbeeld *BombVault: vps-helsinki is out of reach*. De thuisinstantie wacht zo lang als de kortste dodemansknop op de repository's van de node, 26 uur tenzij je dat wijzigt, of 6 uur zolang de node nog geen bestemming heeft.
- **Een off-site-kopie is mislukt**, bijvoorbeeld *BombVault: vps-helsinki: off-site copy failed*, als de thuisinstantie de back-ups van de node niet naar een van haar bestemmingen kon kopiëren. De volgende kopie die slaagt, sluit het voorval af.

De ontvangerbewaking van de thuisinstantie houdt ook elk repository van een node in de gaten, met een dodemansknop en een dagelijkse `restic check` om 04:00, zie [Ontvanger en ophaler](offsite-recovery.md#receiver).

## De items van een node {#entries}

Onder **Back-ups** hebben de lijsten Containers en Mappen onder je eigen items een onderdeel voor elke node, en een computer heeft er alleen een in de lijst Mappen. De eigen container van de node staat er niet bij. **Nu back-up maken** in het menu van een item start zijn back-up op de node, en **Openen** opent zijn pagina.

In het onderdeel van een node in de lijst Mappen voegt **Mappenset toevoegen** een mappenset op de node toe, en **Bewerken** in het menu van een set wijzigt die. Beide openen hetzelfde venster als voor je eigen sets. De mappenkiezer daarin bladert door de mappen van de node, maar maakt daar geen nieuwe mappen aan.

![Het onderdeel van de node vps-falkenstein in de lijst Containers: nextcloud, nextcloud-db, caddy en uptime-kuma.](assets/screenshots/nodes/backups-section-dark.png#only-dark)
![Het onderdeel van de node vps-falkenstein in de lijst Containers: nextcloud, nextcloud-db, caddy en uptime-kuma.](assets/screenshots/nodes/backups-section-light.png#only-light)

De pagina van een item op een node zegt **Op** en de naam van de node, en toont zijn back-ups. **Herstellen** bij een daarvan herstelt het item op de node en vervangt wat er nu staat. Een container wordt daarvoor gestopt, net als op de thuisinstantie.

![De pagina van nextcloud op vps-falkenstein met zijn back-ups en een knop Herstellen naast elke back-up.](assets/screenshots/nodes/entry-dark.png#only-dark)
![De pagina van nextcloud op vps-falkenstein met zijn back-ups en een knop Herstellen naast elke back-up.](assets/screenshots/nodes/entry-light.png#only-light)

Via de thuisinstantie bereik je een vaste lijst van routes van de node zelf: zijn containers, mappensets, runs en anomalieën, en het back-uppen en herstellen daarvan. De instellingen, sleutels en opslag van de node blijven buiten bereik, en niets op die lijst verwijdert iets. Zie [Nodes in de API](api.md#nodes).

## Opnieuw verbinden en vrijgeven {#replace-release}

**Opnieuw verbinden** op de kaart van een node toont de twaalf woorden opnieuw, na een aanmelding met het wachtwoord. Gebruik het als de node opnieuw is ingericht, op dezelfde server of op een andere: installeer daar BombVault, voer de woorden in onder **Instellingen, Koppeling** en zet de oude server uit als die nog draait. De node krijgt zijn sleutel terug via de verbinding van de groep en vindt zijn back-ups. De thuisinstantie bewaart van elke node de mappensets, de containers met wat nodig is om ze opnieuw te maken, en de runs, en geeft hem dat allemaal terug vóór de volgende back-up, zodat de node een container kan herstellen die er niet meer is. Op een nieuwe server begint een node die zijn back-ups zelf bewaart met lege repository's. Zijn eerdere back-ups blijven in de kopieën die de thuisinstantie heeft opgehaald.

Een BombVault die op zichzelf draaide voordat hij de plaats van de node innam, gaat door met zijn eigen planning, en zijn kaart laat zien dat hij op planning wacht. Zodra je **Laat deze server het plannen** aanzet, gaan zijn back-ups naar de plek waar die van de oude node heen gingen, en de thuisinstantie geeft terug wat ze bewaard heeft.

Een node die met een compose-bestand is toegevoegd, komt terug met datzelfde bestand: dezelfde `APP_KEY` en dezelfde `NODE_HOME` maken hem weer dezelfde node. Twee servers met dezelfde `APP_KEY` tellen als één node, laat ze dus nooit allebei draaien.

**Vrijgeven** laat een node gaan. Hij neemt geen opdrachten meer aan van de thuisinstantie en maakt geen back-ups meer voor haar. Zijn back-ups blijven waar ze zijn, net als elke kopie die de thuisinstantie heeft opgehaald. Zijn login op de ontvangserver verdwijnt, en de thuisinstantie houdt zijn repository's niet meer in de gaten. Een node die weg is als je hem vrijgeeft, houdt zijn kaart als **Wordt vrijgegeven** tot hij het hoort. Wil je dat de thuisinstantie hem weer plant, voeg hem dan met **Toevoegen** toe als nieuwe node.

## Beveiliging {#security}

Wordt de thuisinstantie overgenomen, dan beheerst de aanvaller ook haar nodes, en een servernode heeft Docker op zijn server in handen, en dus root. Bescherm de thuisinstantie met een wachtwoord en houd haar van het internet af. Wordt een node overgenomen, dan krijgt de aanvaller geen andere node en geen repository van een andere node, en kan hij op de ontvangserver geen geschiedenis wissen. De details staan onder [Nodes in het beveiligingsmodel](configuration.md#nodes).

De [herstelkit](offsite-recovery.md#recovery-kit) heeft een hoofdstuk **Nodes** met de sleutel van elke node, zijn restic-wachtwoord en zijn repository's, zodat je een node kunt terughalen of zijn back-ups met alleen restic kunt herstellen.
