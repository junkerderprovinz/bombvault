# Kom godt i gang

Denne side fører dig fra en frisk Unraid-boks til din første sikkerhedskopi.

## Krav {#requirements}

| Krav | Bemærkninger |
|---|---|
| **Unraid 6.12+** | Tidligere versioner er ikke testet. Unraid er hovedmålet, men BombVault kører også på en almindelig Docker-vært og på TrueNAS Scale (se [Generisk Docker-vært](#generic-docker-host) og [TrueNAS SCALE](#truenas)). |
| **Restic-repo-placering** | En lokal sti (anbefalet: dit array eller cache), SMB, NFS eller en hvilken som helst rclone-backend. |
| **Docker-socket** | Monteres automatisk af skabelonen (`/var/run/docker.sock`). |
| **Unraid-flash** (`/boot`) | Monteres i sin helhed automatisk af skabelonen (`/boot` til `/host/boot`). Driver flash-sikkerhedskopiering og lader en gendannet container dukke op igen som en normal, redigerbar Unraid-app. |
| **KVM-VM'er** (tilvalg) | VM-sikkerhedskopiering taler med libvirt over SSH, ingen libvirt-montering. Sæt det op under **Indstillinger, Integrationer, Værts-SSH** (se [Konfiguration](configuration.md)). |
| **ZFS-datasæt** (tilvalg) | Den samme SSH-forbindelse som til VM-sikkerhedskopier, `zfs` på værten og Host Data tilknyttet som `/mnt` med adgangstilstanden Read/Write - Slave, skabelonens standard. Se [ZFS-datasæt](zfs-datasets.md). |
| **Android-app** (valgfri) | Android 10 eller nyere. Sikkerhedskopiering af telefonen kræver 64-bit ARM, og parring kræver servere på version 9.7.0 eller nyere. Se [Android-app](android.md). |

## Installer på Unraid {#install-on-unraid}

Den nemmeste vej er **Community Applications**.

1. Åbn fanen **Apps** i Unraid.
2. Søg efter **BombVault**.
3. Klik på **Install**, angiv de nødvendige variabler (nedenfor), og anvend.

!!! tip "Manuel skabeloninstallation"
    Hvis du foretrækker at tilføje skabelonen manuelt:

    1. Gå til **Docker, Add Container, Template repositories**, og tilføj:
       ```
       https://github.com/junkerderprovinz/unraid-apps
       ```
    2. Søg efter **BombVault** under Templates.
    3. Angiv de nødvendige variabler, og klik på **Apply**.

## Generisk Docker-vært {#generic-docker-host}

Ikke Unraid? BombVault kører også som almindelig container på enhver Docker-vært. TrueNAS SCALE har sine egne trin under [TrueNAS SCALE](#truenas).

1. Hent den redigeringsklare [`deploy/docker-compose.generic.yml`](https://github.com/junkerderprovinz/bombvault/blob/main/deploy/docker-compose.generic.yml) fra arkivet.
2. Peg Host Data-diskenheden på din rigtige datarod. Kommentarerne i filen gennemgår det.
3. `docker compose up -d`, åbn derefter `https://<vært-ip>:3443/`.

Hvad der er anderledes end på Unraid:

- **Intet Flash-område.** Der er ingen boot-USB at indfange eller genskabe, så Flash-området har intet at lave her. I stedet tilbyder **Tilføj** på siden Sikkerhedskopier, når Host Data når værtens `/etc`, **Systemkonfiguration** som mappeforslag: et mappesæt med `/etc` til at begynde med, som du gennemgår og retter, før du gemmer.
- **Ingen Unraid-egne meddelelser.** BombVaults egne meddelelseskanaler (webhook, advarsler om mislykket off-site og lignende) virker som sædvanlig. Kun den Unraid-specifikke besked til dens eget meddelelsessystem udelades, da et sådant system ikke findes her.
- **Sikkerhedskopiering af virtuelle maskiner er valgfri og kræver en separat libvirtd-vært, der kan nås over SSH.** Se den udkommenterede blok i compose-filen. En generisk Docker-vært har ingen indbygget VM-styring.
- **Ingen dashboard-flise.** TollRoll er et Unraid-plugin, så det trin springes også over.
- **At finde en containers data.** Uden Unraids `appdata`-konvention findes en containers datamappe ud fra segmenterne i `DATA_ROOT_SEGMENTS`, navngivne Docker-volumener, et Compose-projekts arbejdsmappe og labelen `bombvault.data` (se [Genkendelse af sikkerhedskopiernes kilder](configuration.md#backup-source-detection)). En navngiven volumen uden for Host Data-monteringen læses gennem en kortlivet hjælpecontainer. `/etc`-forudindstillingen når kun stier inden for monteringen, så den kræver en Host Data, der dækker `/etc`.
- **`PLATFORM`.** Sæt den til `generic` eller `truenas`. Uden værdi genkender BombVault Unraid på dets egen markør på flash-monteringen og behandler alt andet som generisk, og de trin, der kun gælder Unraid, springes over i stedet for at blive forsøgt og fejle.

### TrueNAS SCALE {#truenas}

BombVault er i TrueNAS' app-katalog: åbn **Apps, Discover Apps**, søg efter BombVault, og installér den. Katalog-appen har ingen sikkerhedskopier af ZFS-datasæt, fordi kataloget ikke tillader den `rslave`-propagation på Host Data, som de kræver. Hvis du vil have dem, så installér BombVault som en brugerdefineret app i stedet: **Apps, Discover Apps**, derefter **Install via YAML** i menuen ved siden af **Custom App**. YAML'en nedenfor følger katalogposten i repositoriets mappe `truenas-apps` og sætter også `rslave`. Erstat `tank` med din pool.

```yaml
services:
  bombvault:
    image: junkerderprovinz/bombvault:latest
    hostname: bombvault
    restart: unless-stopped
    cap_drop: [ALL]
    cap_add: [CHOWN, DAC_OVERRIDE, FOWNER, SETGID, SETPCAP, SETUID, SYS_CHROOT]
    environment:
      PLATFORM: truenas
      HOST_SOURCE_ROOT: /mnt/tank
      HOST_MOUNT_ROOT: /mnt/tank
      # Til VM-sikkerhedskopier:
      # LIBVIRT_URI: qemu+ssh://root@<truenas-ip>/system?socket=/run/truenas_libvirt/libvirt-sock
    volumes:
      - /mnt/tank/apps/bombvault:/config
      - /var/run/docker.sock:/var/run/docker.sock
      - type: bind
        source: /mnt/tank
        target: /mnt/tank
        bind:
          propagation: rslave
    ports:
      - "30624:3443"
```

Åbn derefter `https://<truenas-ip>:30624/`. Det, der står under [Hvad der er anderledes end på Unraid](#generic-docker-host), gælder også her, og på TrueNAS:

- **Capabilities.** BombVault skal have de syv ovenfor. VM-sikkerhedskopier fejler uden `SETPCAP`, og uden `SYS_CHROOT` stoppes hver container under hele sin sikkerhedskopi i stedet for at blive læst fra et snapshot.
- **Host Data** er en værtssti på et datasæt, her `/mnt/tank`, monteret på samme sti inde i appen. Derfor angiver `HOST_SOURCE_ROOT` og `HOST_MOUNT_ROOT` begge den sti. `rslave` sender de monteringer videre, som værten laver senere, og dem kræver sikkerhedskopier af ZFS-datasæt.
- **Data i et ixVolume sikkerhedskopieres ikke.** En app, hvis lager er et ixVolume, gemmer sine data under `/mnt/.ix-apps`, uden for Host Data. BombVault gemmer så kun appens definition, og kørslen nævner de mapper, den udelod. Vælg **Host Path**-lager på et datasæt under Host Data for hver app, hvis data du vil have sikkerhedskopieret.
- **Sikkerhedskopier af VM'er og ZFS-datasæt** når TrueNAS over SSH som root. Slå SSH-tjenesten til under **System, Services**, og føj den offentlige nøgle fra **Indstillinger, Integrationer, Værts-SSH** til brugeren root under **Credentials, Users**. VM-sikkerhedskopier kræver desuden `LIBVIRT_URI` som ovenfor, fordi TrueNAS' libvirtd lytter på sin egen socket. Er hverken `LIBVIRT_URI` eller `LIBVIRT_HOST` sat, bruger BombVault appens standardgateway som vært, da `host.docker.internal` ikke kan slås op i en TrueNAS-app. [VM-guiden](vm-backup-ssh-setup.md#truenas-scale) dækker detaljerne, også VM'er på zvols.
- **En ZFS-replika bruger en anden nøgle.** En replika på en anden ZFS-server logger ind med den nøgle, som replikadialogen viser, ikke med Værts-SSH-nøglen. Tilføj den på den modtagende server.
- **En slettet app kommer tilbage i to trin.** Geninstallér den først i TrueNAS under samme navn, hvilket opretter dens netværk igen, og gendan derefter dens data i BombVault. Indtil da melder tjekket før gendannelsen det manglende netværk, og gendannelsen afviser, før den ændrer noget.
- **Ved siden af originalen** opretter en almindelig Docker-container. Den kører, men TrueNAS' skærm Apps viser den ikke.
- **Databasedumps** virker på datasæt-monteringer. En import til en datamappe, der er sit eget datasæt, flytter det gamle indhold til en mappe ved siden af, så datasættet ovenover skal have plads til det.

### ZimaOS, CasaOS og andre værter {#other-hosts}

- **ZimaOS og CasaOS:** Tilføj [community-butikken](https://github.com/junkerderprovinz/zimaos-apps#install), og installér BombVault derfra. Den kører dér som `PLATFORM=generic` med Host Data på `/DATA`. ZimaOS gemmer appdata i `/DATA/AppData/<app>`, som BombVault selv finder, da `DATA_ROOT_SEGMENTS` passer på `appdata` uanset store og små bogstaver.
- **MOS:** Installér BombVault fra [MOS Hub](https://mos-official.net/apps.html?search=BombVault). Den kører dér som `PLATFORM=generic` med Host Data på `/mnt/cache`.
- **Synology:** Opret et projekt ud fra compose-filen i Container Manager (DSM 7.2 eller nyere).
- **Proxmox:** Kør den i en VM eller en LXC-container med Docker.

Uden kommentarer er den generiske compose-fil kort. Erstat `./data` med den værtsmappe, der rummer dine containeres data, og sæt `HOST_SOURCE_ROOT` til den samme sti:

```yaml
services:
  bombvault:
    image: junkerderprovinz/bombvault:latest
    restart: unless-stopped
    hostname: bombvault
    container_name: bombvault
    volumes:
      - ./config:/config
      - /var/run/docker.sock:/var/run/docker.sock
      - ./data:/host/user
    environment:
      PLATFORM: generic
      HOST_SOURCE_ROOT: /host/user
    ports:
      - "3443:3443"
```

Navngivne Docker-volumener uden for denne montering sikkerhedskopieres gennem en kortlivet hjælpecontainer, så de behøver intet her. Hjælpecontaineren skal have capability'en `SYS_CHROOT`, som Docker giver, medmindre værten fjerner den. På sådan en vært skal du montere en mappe, der rummer både dine data og Dockers datarod (`docker info -f '{{.DockerRootDir}}'`, som regel `/var/lib/docker`), og sætte `HOST_SOURCE_ROOT` til den. På de fleste værter er den mappe `/`.

## Opdatering {#update}

En container erstatter ikke sig selv, så du opdaterer BombVault dér, hvor du installerede den. **Indstillinger, Info** viser, når en nyere udgivelse er ude, og **Nyheder** viser dens noter. Dine indstillinger i `/config` og dine sikkerhedskopier forbliver, som de er. Opdater, mens ingen sikkerhedskopiering eller gendannelse kører.

- **Unraid:** vælg **Check for Updates** på fanen **Docker** og derefter **apply update** ved BombVault.
- **Docker Compose:** kør `docker compose pull` og derefter `docker compose up -d` i mappen med din compose-fil.
- **TrueNAS SCALE, ZimaOS, CasaOS og MOS:** opdater appen på værtens app-side, som henter det nyere image.

## Nøglen {#the-one-required-setting}

BombVault kræver ingen indstilling for at komme i gang. Ved første start laver den en 32-byte hemmelighed, `APP_KEY`, og gemmer den i `/config/app.key`, så diskenheden `/config` skal blive. Restic-repositoriets adgangskode udledes af den. En `APP_KEY`, du selv sætter, virker stadig: BombVault overtager den i `/config/app.key` ved første start, og variablen kan fjernes bagefter. Så snart du angiver en login-adgangskode, kan filen kun åbnes på denne server, se [Én adgangskode til det hele](configuration.md#one-password). Hvis variablen og filen rummer forskellige nøgler, nægter BombVault at starte og nævner begge, så intet bliver overskrevet.

!!! danger "Mist ikke din nøgle"
    Mister du nøglen, kan dine krypterede sikkerhedskopier ikke gendannes. Når BombVault kører, skal du angive en login-adgangskode og hente **Gendannelseskit** under **Indstillinger, Gendannelse** (se [Off-site og gendannelse](offsite-recovery.md#recovery-kit)). Det indeholder nøglen, hver destination og restic-kommandoerne. **Indstillinger, Sikkerhed** kan også vise selve nøglen.

Skabelonen monterer også Docker-socket'en, flashen (`/boot`) og **Host Data**-roden (`/mnt`) for dig. Både *kilder* og *destinationer* for sikkerhedskopier lever under Host Data. For den fulde variabelreference og off-site-opsætningen, se [Konfiguration](configuration.md).

## Første kørsel {#first-run}

![Velkomstsiden på en ny installation med det, BombVault fandt på serveren.](assets/screenshots/getting-started/welcome-dark.png#only-dark)
![Velkomstsiden på en ny installation med det, BombVault fandt på serveren.](assets/screenshots/getting-started/welcome-light.png#only-light)

1. Åbn web-UI'en på `https://<your-unraid-ip>:3443` (selvsigneret certifikat fra start). En ny installation åbner på **Velkommen til BombVault**, som oplister, hvad BombVault fandt på serveren.
2. Vælg **Kom i gang**. Oversigten viser så kortet **Første trin** med tre trin:
    1. **Vælg områder**: slå til, hvad BombVault sikkerhedskopierer (Containers, VMs, Flash, Mapper, ZFS-datasæt, Auto-sikkerhedskopi). **Vælg** åbner listen over et områdes elementer, hvor **Sæt tidsplan på pause** udelader ét. De områder, du slår til her, kører hver nat, hvilket du ændrer under **Indstillinger, Tidsplan**.
    2. **Tilføj destination**: et andet sted til sikkerhedskopierne. Hvert område har allerede en mappe på denne server, `/mnt/user/bombvault/{container,vms,flash,config,files,zfs}`, som oprettes ved den første sikkerhedskopi. Sikrest er en ekstra destination uden for huset, for eksempel en Storage Box eller Backblaze B2.
    3. **Første sikkerhedskopi**: derefter kører det af sig selv hver nat. Kortet bliver stående, indtil den første sikkerhedskopi er færdig.
3. Åbn **Sikkerhedskopier** for at se alle elementer på én liste. **Sikkerhedskopiér alt nu** starter en kørsel over alle områder, der er slået til, og **Sikkerhedskopier nu** på et elements side tager kun det ene.

![Kortet Første trin med sine tre trin, hvor det andet er åbent.](assets/screenshots/getting-started/first-steps-dark.png#only-dark)
![Kortet Første trin med sine tre trin, hvor det andet er åbent.](assets/screenshots/getting-started/first-steps-light.png#only-light)

Har du brugt BombVault før? **Jeg har allerede sikkerhedskopier** på velkomstsiden åbner **Nødguiden**, som henter indstillinger, containere, VM'er og mapper fra en tabt server tilbage. Se [Off-site og gendannelse](offsite-recovery.md#emergency).

!!! tip "Valgfrit: vælg en sikkerhedskopi-rækkefølge"
    Hvis nogle containere altid skal sikkerhedskopieres før andre (for eksempel en database før den app, der bruger den), så åbn kortet **Rækkefølge** under **Indstillinger, Tidsplan**, og træk dem ind i den ønskede rækkefølge. Planlagte kørsler og den fulde sikkerhedskopi følger den derefter. Alt, du lader stå uordnet, sikkerhedskopieres med den mest forsinkede først.

## Eksempel: din første containersikkerhedskopi, fra start til slut {#example-first-backup}

Her følger vi en frisk Unraid-boks med nogle få containere, blandt dem `plex`, til den første sikkerhedskopi er færdig, og du ved, hvor du finder den. Det tager omkring ti minutter plus tiden for den første sikkerhedskopi.

1. **Installér.** Søg efter **BombVault** i fanen **Apps** i Unraid, og tryk på **Install**.
2. **Åbn den.** Gå til `https://<your-unraid-ip>:3443`, og accepter det selvsignerede certifikat. **Velkommen til BombVault** viser, hvad den fandt, for eksempel 12 containere, 2 VM'er og flashdrevet.
3. **Kom i gang.** Oversigten åbner med kortet **Første trin**.
4. **Vælg områder.** **Containers** er slået til fra start. Slå til, hvad du ellers vil have, for eksempel **Flash**. **Vælg** åbner listen over de containere, den fandt, hvor **Sæt tidsplan på pause** udelader én, for eksempel en testcontainer, du ikke går op i. Områder, der er slået til, kører hver nat i den fulde sikkerhedskopi.
5. **Tilføj destination.** Hvert område har allerede sin egen mappe på denne server under `/mnt/user/bombvault`, så den første sikkerhedskopi har et sted at havne. Dette trin tilføjer et andet sted, og det sikreste er uden for huset. Du kan gøre det nu med [S3-eksemplet](offsite-recovery.md#example-s3) eller vende tilbage til det, når den første sikkerhedskopi er færdig. Kortet bliver stående til da.
6. **Første sikkerhedskopi.** Åbn **Sikkerhedskopier**, og tryk på **Sikkerhedskopiér alt nu**, eller vent til natten. Ringen i statusdelen bliver til en fremdriftsring og tæller posterne, for eksempel **Tager backup nu: 3 af 12**. Hver container stoppes, mens dens data læses, og startes igen lige bagefter. En container, hvis data ligger på ZFS, er kun nede i de få sekunder, et snapshot tager. Den første sikkerhedskopi læser alt, så den tager længst. Senere gemmer kun det, der er ændret.
7. **Tjek den.** Når ringen siger **Alt er sikkerhedskopieret**, så åbn **Historik** på oversigten: Hver container har en grøn linje under **Kørsler**. Åbn **Sikkerhedskopier**, klik på `plex`, og se på dens fane **Sikkerhedskopier**: Det første gendannelsespunkt er der med **Lokal** som det sted, der rummer det. Et par minutter senere viser dens fane **Verificering** gendannelsestjekket, som gendannede en stikprøve af sikkerhedskopien og læste den tilbage.
8. **Beskyt nøglen.** Åbn **Indstillinger, Sikkerhed**, og sæt en loginadgangskode. Åbn så **Indstillinger, Gendannelse**, og tryk på **Download gendannelseskit** under **Til nødsituationer**. Gem filen uden for serveren. Påmindelsen **Gem dit gendannelseskit** på oversigten forsvinder, når du trykker på **Jeg har gemt det sikkert**.

Fra nu af bliver containerne sikkerhedskopieret hver nat. Gode næste skridt, i denne rækkefølge: en [off-site-destination](offsite-recovery.md#example-s3), så en død server ikke tager sikkerhedskopierne med sig, derefter [notifikationer](notifications.md), så en fejl når dig, og så et kig på [Tidsplaner](schedules.md), hvis kl. 03:00 ikke passer dig.

![Statusdelen, mens den første sikkerhedskopi kører, med fremdriftsringen og dens stationer.](assets/screenshots/getting-started/status-ring-dark.png#only-dark)
![Statusdelen, mens den første sikkerhedskopi kører, med fremdriftsringen og dens stationer.](assets/screenshots/getting-started/status-ring-light.png#only-light)

!!! note "Vært-integrationstjek"
    Kortet **Vært-integration** på oversigten prober hver montering og hvert CLI (Docker-socket, libvirt, restic, qemu-img, rclone) og rapporterer eventuelle manglende dele, så du kan bekræfte, at containeren er korrekt forbundet, før du forlader dig på den. Det venter under **Tilpas**, til du tilføjer det.

## Sikkerhedskopiér en VPS som node {#node}

En VPS eller en anden lille server kan slutte sig til denne instans som node, og så planlægger denne instans dens sikkerhedskopier:

1. Sæt en login-adgangskode under **Indstillinger, Sikkerhed**, hvis du ikke har gjort det endnu.
2. Installér BombVault på serveren som under [Generisk Docker-vært](#generic-docker-host).
3. Åbn **Instanser** her, vælg **Tilføj**, vælg **Server med BombVault**, og vælg **Næste**. **Vis sætning** viser de tolv ord, når du har logget ind igen.
4. Åbn **Indstillinger, Parring** på serveren, vælg **Indtast sætning**, og indtast de tolv ord. Vinduet her siger, at serveren har sluttet sig til. Vælg **Næste**.
5. Vælg, hvor dens sikkerhedskopier skal hen, for eksempel denne instans' modtageserver, og hvornår den tager sikkerhedskopi, og vælg så **Færdig**.

Når noden svarer, siger dens kort **Forbundet**, og dens containere dukker op under **Sikkerhedskopier**. En Windows- eller Linux-computer slutter sig til på samme måde med [skrivebordsappen](desktop.md#join). [Noder](nodes.md) gennemgår det med et eksempel.

## Find rundt {#navigation}

![Indstillinger som fliser, med kortene for den valgte flise ved siden af. Hver ændring skrives, mens du laver den.](assets/screenshots/getting-started/settings-rail-dark.png#only-dark)
![Indstillinger som fliser, med kortene for den valgte flise ved siden af. Hver ændring skrives, mens du laver den.](assets/screenshots/getting-started/settings-rail-light.png#only-light)

Sidepanelet rummer **Oversigt**, **Afvigelser** (så længe afvigelsesgenkendelse er slået til), **Sikkerhedskopier**, **Gendannelse**, **Destinationer** og under **Log ud** **Indstillinger**. **Instanser** kommer til, når **Flere servere** slår en del af en gruppe til, og **Snapshots**, så længe området VMs eller ZFS-datasæt er slået til. En sides hovedhandling flyder nederst til højre, og **Mere** rummer de sjældne. På en telefon rummer bjælken Oversigt, Sikkerhedskopier, Gendannelse og Destinationer. Tandhjulet øverst til højre åbner indstillingerne, hvor du også finder **Afvigelser** og **Log ud**.

Sider og indstillinger bruger vinduets fulde bredde. Et vindue har sine knapper i bunden, og den, der går fremad, står til højre. På en telefon beholder en bund med mere end tre knapper vejen ud og hovedhandlingen og lægger resten under **Mere**.

![Indstillingerne på en telefon med bjælken nederst.](assets/screenshots/getting-started/phone-more-dark.png#only-dark)
![Indstillingerne på en telefon med bjælken nederst.](assets/screenshots/getting-started/phone-more-light.png#only-light)

- **Oversigt** viser, om alt er sikkerhedskopieret, og hvad der kræver opmærksomhed. Se [Oversigt](overview.md).
- **Sikkerhedskopier** oplister hver container, VM, hvert mappesæt, flashdrevet, hvert ZFS-datasæt og auto-sikkerhedskopien som elementer. Fliser over listen vælger en slags, og **Filtre**, **Sortér** og **Søg** indsnævrer den. Hvert element har en side for sig med tre faner: **Sikkerhedskopier**, **Indstillinger** og **Verificering**. En tilbageknap til venstre for elementets ikon fører til listen. Se [Sikkerhedskopier og poster](backups.md).
- **Gendannelse** er én side til alt: vælg et område, søg efter et element, og vælg en sikkerhedskopi. Nødguiden og de andre kilder starter også her. Se [Gendannelse](restore.md).
- **Indstillinger** er femten fliser: Generelt, Udseende, Notifikationer, Tidsplan, Destinationer, Gendannelse, Verificering, Snapshots, Instanser, Sikkerhed, Parring, Integrationer, Apps, System og Info. Se [Indstillinger](settings.md). Tryk på `/` for at søge i dem alle, også efter de navne, siderne havde i tidligere versioner. Ctrl+K (Cmd+K på en Mac) åbner hurtig søgning i alle sider, indstillinger og poster. Træk fliserne i din egen rækkefølge under **Udseende**. Hvor en kolonne af fliser ved siden af siden ville presse den sammen, som i et vindue omkring 1200 pixel bredt, bliver fliserne en stribe over siden, der ruller sidelæns. På en telefon er fliserne en liste, og hver af dem åbner sin egen side.
- **Destinationer**, **Instanser** og **Snapshots** er indstillingsfliser med sider for sig. **Vis også i sidepanelet** på deres flise bestemmer, om sidepanelet også viser dem.

Intet har en Gem-knap, og intet folder sig ud: sjældne ting har et kort eller et vindue for sig, og forklaringer står i (i)-boblerne. Efter en opdatering åbner et vindue sig selv med et kort for hver udgivelse siden din sidste version, og grønne prikker markerer, hvad der er ændret. Et klik skjuler en prik. **Nyheder** i kortet Version under **Indstillinger, Info** tæller det, du endnu ikke har set, og åbner det vindue igen, med noterne for hver udgivelse og dens ændringer med **Gå derhen**.

## Byg fra kildekoden {#build-from-source}

BombVault er én statisk Go-binærfil, der leverer en JSON-API og en indlejret React-grænseflade. Byg grænsefladen først, og kør derefter binærfilen:

```bash
npm --prefix web ci
npm --prefix web run build     # skriver web/dist, som binærfilen indlejrer
export APP_KEY=$(openssl rand -hex 32)
go test ./...                  # enheds- og integrationstest, med en rigtig restic-tur frem og tilbage
golangci-lint run ./...
go run ./cmd/bombvault         # leverer https://localhost:3443 med et selvsigneret certifikat
```

Grænsefladebygget er også nødvendigt for `go run`. Repositoriet indeholder kun en tom markør under `web/dist`, så uden `npm --prefix web run build` indlejrer binærfilen intet og svarer `500 SPA index not found`, hvilket er forventet. Docker, libvirt og Unraid kan ikke testes i CI, så kontrollér monteringer, restic og VM-SSH-forbindelsen på en rigtig vært med kortet **Vært-integration** på oversigten (eller `GET /api/spike`), før du åbner en pull request.

## Næste skridt {#next-steps}

- Tilføj en eller flere destinationer uden for huset (hvert område kan kopiere til flere på én gang), og gem dit gendannelseskit, som beskrevet under **[Off-site og gendannelse](offsite-recovery.md)**. [S3-eksemplet](offsite-recovery.md#example-s3) gennemgår en.
- Sørg for, at en fejl når dig, med **[Notifikationer](notifications.md)**.
- Se, hvornår tingene kører, under **[Tidsplaner](schedules.md)**.
- Sikkerhedskopiér din telefon, og hold øje med serverne i din gruppe fra den med **[Android-appen](android.md)**.
- Tag sikkerhedskopi af en VPS herfra med en **[node](nodes.md)**.
- De **[gennemgåede eksempler](guides.md)** følger de almindelige jobs, og **[Funktioner](features.md)** viser alt, BombVault kan.
- Kloner du en opsætning eller flytter til en ny boks? Bær hele din konfiguration over med kortet **Automatiske sikkerhedskopier**. Se [Konfiguration](configuration.md#portable-settings-export-and-import).
- Løb ind i et problem? Se **[Fejlfinding](troubleshooting.md)**.
