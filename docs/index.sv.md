# BombVault

**Dina Unraid-data, förseglade i ett valv. Släpp en säkerhetskopia. Detonera en återställning.**

![Översikten: statushuvudet, det som behöver dig, skyddet för varje avsnitt, målen och historiken.](assets/screenshots/overview/home-dark.png#only-dark)
![Översikten: statushuvudet, det som behöver dig, skyddet för varje avsnitt, målen och historiken.](assets/screenshots/overview/home-light.png#only-light)

BombVault är en självhostad webbapp för **säkerhetskopiering och fullständig katastrofåterställning** på Unraid och andra Docker-värdar, till exempel TrueNAS SCALE, ZimaOS eller en vanlig Linux-låda. Den säkerhetskopierar Docker-containrar, KVM/libvirt-VM:ar, mappar, ZFS-datauppsättningar och Unraids flashenhet. Den körs som en enda multi-arch Docker-container, ger dig ett webbgränssnitt med mörkt, ljust eller systemets tema, och sköter hela livscykeln: säkerhetskopiera, schemalägg, verifiera och återställ.

Återställningar är automatiska. På Unraid dyker containrar upp igen i Docker-fliken precis som förut, och VM:ar återdefinieras i VM Manager med sina diskar och UEFI NVRAM återkopplade. Ingen manuell ominstallation, ingen omkonfiguration, inget krångel. På TrueNAS körs en container som återställs bredvid originalet som en vanlig Docker-container, som skärmen Apps inte listar.

Drivs av [restic](https://restic.net), så varje säkerhetskopia är deduplicerad, inkrementell och krypterad som standard.

!!! note "Skydda din APP_KEY"
    BombVault härleder restic-repositoriets lösenord från en 32-byte hemlighet vid namn `APP_KEY`. Om du förlorar den tillsammans med återställningskitet kommer du bara in med ett inloggningslösenord som [öppnar säkerhetskopiorna](configuration.md#password-opens-backups) eller med en nyckeldeposition. BombVault skapar nyckeln själv vid första starten och sparar den i `/config/app.key`. Ladda ner återställningskitet och förvara det på en säker plats. Se [Konfiguration](configuration.md).

## Vad BombVault skyddar {#what-bombvault-protects}

Varje container, VM, mappuppsättning, flashenheten, varje ZFS-datauppsättning och BombVaults egna inställningar är en **post** med en egen sida. Poster av samma slag bildar ett **avsnitt**, som du slår på under **Inställningar, Allmänt**.

| Avsnitt | Vad som sparas |
|---|---|
| **Containers** | Appdata-katalogen plus containerdefinitionen (image, miljövariabler, portar, etiketter, volymer). |
| **VMs** | VM-diskavbild(er), XML-definitionen och UEFI NVRAM, säkerhetskopierade över SSH (ingen libvirt-montering). |
| **Flash** | Hela USB-flashen (`/boot`): OS, licens, array-config, resurser, nätverks- och plugin-config. |
| **Auto-säkerhetskopia** | BombVaults egen `/config`: dess inställningsdatabas, inloggningarna till dess mål, libvirt-SSH-nyckelparet, ZFS-servrarnas nyckel och fästa värdnycklar samt certifikaten. |
| **Mappar** | Valfri mapp på servern som en mappuppsättning, var och en med valfria exkluderingsmönster. |
| **ZFS-datauppsättningar** | En datauppsättning med alla uppsättningar under den, läst från en ZFS-ögonblicksbild och sparad som en mapp. Se [ZFS-datauppsättningar](zfs-datasets.md). |

## Återställning är stjärnan {#restore-is-the-star}

Efter att data har kopierats tillbaka från restic-ögonblicksbilden spelar BombVault upp den sparade containerdefinitionen mot Docker-API:et, så containern dyker upp igen i Unraids Docker-flik som om den alltid hade varit där (samma image, samma inställningar, samma portmappningar). VM:ar får sin XML återdefinierad över SSH och sina diskar och UEFI NVRAM återkopplade, även efter att VM:en har raderats.

Ett enda fönster återställer alla slags poster. Som standard väljer det **Bredvid originalet**, som tar tillbaka säkerhetskopian som en kopia och lämnar originalet orört. **Ersätt originalet** säkerhetskopierar först det nuvarande läget, så en återställning går att ångra. En mapp eller en ny ZFS-datauppsättning är de andra målen.

När en säkerhetskopiering stoppar beroende containrar kommer de tillbaka i rätt ordning: BombVault startar om dem i deras Compose-`depends_on`-ordning och väntar på att var och en rapporterar frisk innan de som är beroende av den startas, så att inget rusar iväg före en databas eller en gateway som ännu inte är uppe. Se [Återställning](restore.md) och [Kommandon och andra containrar](backups.md#commands).

## Så fungerar det {#how-it-works}

```
Browser --HTTPS--> BombVault container
                   |- Go binary: JSON API + embedded React UI
                   |- Background worker (per-section scheduler + job executor)
                   |
                   |- /var/run/docker.sock  -> Docker API (container stop/inspect/recreate)
                   |- qemu+ssh://host       -> libvirt / KVM on the HOST over SSH (no mount)
                   |- /mnt/ -> /host/user   -> appdata, VM disks + restic repos (read/write)
                   |- /boot/ -> /host/boot  -> Unraid flash backup (whole USB)
                   |- /config               -> BombVault's own settings + sign-ins (self-backup)
                   '- <repo path>           -> restic repository (local or remote: rclone/s3/rest/sftp)
```

BombVault använder Docker-socketen för att stoppa containrar före en säkerhetskopiering och återskapa dem efter en återställning. För VM:ar kör den `virsh` på värden över SSH (`qemu+ssh://`) för att stänga av en VM på ett kontrollerat sätt eller ta en live-ögonblicksbild. Den bind-monterar aldrig en libvirt-sökväg, så den kan inte störa VM Manager på värden.

BombVault är orkestrerings- och gränssnittslagret, inte lagringsmotorn. All faktisk dataförflyttning går genom restic.

## Snabbstart {#quick-start}

Ny här? Gå till **[Kom igång](getting-started.md)** för att installera BombVault och köra din första säkerhetskopiering, och sätt sedan upp **[Off-site och återställning](offsite-recovery.md)**. De **[genomgångna exemplen](guides.md)** går igenom de vanliga uppgifterna från början till slut, sidan **[Inställningar](settings.md)** listar varje kort, och **[Funktioner](features.md)** är den korta katalogen över allt BombVault gör.

Varje avsnitt kan kopiera till flera mål samtidigt, en parkopplad BombVault kan hålla dina off-site-kopior på en server som vägrar radering, och **Nödguide** tar tillbaka en förlorad server från dess återställningskit, via din grupp eller med det inskrivna lösenordet eller den inskrivna nyckeln. Om du vill flytta din konfiguration till en ny box använder du kortet **Automatiska säkerhetskopior**. Se [Off-site och återställning](offsite-recovery.md) och [Konfiguration](configuration.md#portable-settings-export-and-import).

**[Android-appen](android.md)** säkerhetskopierar din telefon på egen hand och ger dig alla servrar i din grupp i den.

Dokumentationen finns på 26 språk och gränssnittet på 42. Sidor som ännu saknar översättning visas på engelska.

## Ord som används här {#glossary}

Några ord har en fast betydelse i BombVault och på de här sidorna.

| Ord | Betydelse |
|---|---|
| **Post** | En sak som BombVault säkerhetskopierar: en container, en VM, en mappuppsättning, flashenheten, en ZFS-datauppsättning med de under den, eller BombVaults egna inställningar. Varje post har en egen sida. |
| **Avsnitt** | Alla poster av samma slag, till exempel Containers. Du slår på avsnitt under **Inställningar, Allmänt**. |
| **Mål** | En plats dit säkerhetskopior går: en mapp på den här servern, en delad resurs, en egen server eller en molntjänst. Se [Mål](offsite-recovery.md#destinations). |
| **Lokal** | Det mål på den här servern som rymmer avsnittens mappar. |
| **Egen mapp** | Det repositorium som ett avsnitt skriver sina säkerhetskopior till först. Som standard ligger det på den här servern, och det kan ligga i ett mål. Se [Ett avsnitts egna mapp](offsite-recovery.md#own-folder). |
| **Kopia** | En säkerhetskopia som kopierats från den egna mappen till ett annat mål med `restic copy`. |
| **Direkt repositorium** | Ett repositorium på en off-site-plats som poster säkerhetskopierar rakt till, utan en lokal kopia emellan. Se [Direkta repositorier](offsite-recovery.md#direct-repositories). |
| **Inloggning** | Den sparade nyckeln eller det sparade lösenordet för en S3-tjänst eller en rest-server. En av dem är standard. Se [Inloggningar](offsite-recovery.md#sign-ins). |
| **Placering** | Vilka mål som får en posts säkerhetskopior, inställt på posten eller som dess avsnitts standard. Se [Placering per post](offsite-recovery.md#placement). |
| **Replik** | En blockexakt kopia av en ZFS-post på en andra ZFS-server, gjord med `zfs send`. Den står bredvid säkerhetskopian och ersätter den inte. Se [Replik](zfs-datasets.md#replica). |
| **Roll** | Något som en instans i din grupp gör åt en annan: Mottagare, Hämtare, ZFS-server eller Nyckelförvarare. Se [Instanser och roller](offsite-recovery.md#roles). |
| **Nod** | En annan BombVault, till exempel på en VPS eller en dator, som har gått med via de tolv orden och som en annan instans, dess hemmainstans, kan tala om för vad den ska säkerhetskopiera, när och vart. Se [Noder](nodes.md). |
| **Hemmainstans** | Instansen som lade till en nod. Den har en kopia av nodens nyckel och talar om för noden, så länge den planerar den, vad den ska säkerhetskopiera, när och vart. Se [Noder](nodes.md). |

## Tack till {#credits}

- **[VolumeVault](https://github.com/Darkdragon14/VolumeVault)** av [@Darkdragon14](https://github.com/Darkdragon14) (Apache-2.0) gav BombVault dess utgångsidé: säkerhetskopiering med ett klick och automatisk ominstallation av Docker-containrar. BombVault är en separat implementation i Go och restic som för idén vidare till VM:ar, flashen och mer.
- **[restic](https://restic.net/)** är den snabba, säkra, deduplicerande säkerhetskopieringsmotorn som BombVault styr.
- **[rclone](https://rclone.org/)** står för molnbackendarna.
- De flesta symboler på knappar kommer från den kostnadsfria Core Solid-uppsättningen från **[Streamline](https://streamlinehq.com)** ([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/), [källa](https://github.com/webalys-hq/streamline-vectors)). Resten kommer från Font Awesome Free, Material Design Icons, Simple Icons och Tabler Icons eller har ritats för projektet.

## Licens {#license}

Copyright (C) 2026 Junker der Provinz. BombVault är fri programvara under **GNU Affero General Public License v3.0** ([LICENSE](https://github.com/junkerderprovinz/bombvault/blob/main/LICENSE)). Du får köra, studera, dela och ändra det. Om du distribuerar det, eller kör en ändrad version som en nätverkstjänst, måste du publicera din källkod under samma licens och behålla befintliga upphovsrätts- och attributionsmeddelanden.

Namnet och varumärket omfattas inte av licensen. AGPL täcker endast källkoden: "BombVault", dess logotyp och dess varumärke förblir förbehållna, så en fork måste använda ett eget namn och ett eget varumärke och får inte utge sig för att vara BombVault.

## Länkar {#links}

- **Källkod:** [github.com/junkerderprovinz/bombvault](https://github.com/junkerderprovinz/bombvault)
- **Unraid-supporttråd:** [forums.unraid.net](https://forums.unraid.net/topic/199509-support-junkerderprovinz-bombvault/)
- **Ärenden:** [github.com/junkerderprovinz/bombvault/issues](https://github.com/junkerderprovinz/bombvault/issues)

!!! warning "Root-likvärdig kontroll över värden"
    Via Docker-socketen kan BombVault stoppa, ta bort och återskapa containrar och läsa/skriva appdata, och för VM-säkerhetskopiering loggar den in på värden över SSH för att köra `virsh`. Vem som helst som kan nå dess webbgränssnitt har i praktiken root på värden. Kör BombVault endast på ett betrott, icke-exponerat nätverk, och sätt ett inloggningslösenord under **Inställningar, Säkerhet**. Återställningskitet, nyckeldepositioner, flash-ZIP-filen och export av en flash- eller auto-säkerhetskopia kräver ett. Se [Konfiguration](configuration.md#security-model) för hela säkerhetsmodellen.
