# Noder

En nod är en annan BombVault som har gått med i din med frasen på tolv ord, till exempel på en VPS, på en liten server hemma hos en vän eller på en dator med [skrivbordsappen](desktop.md). Den BombVault som den gick med i, som den här sidan kallar **hemmainstansen**, kan planera dess säkerhetskopior: vad den säkerhetskopierar, när och vart kopiorna ska. Du sköter den från hemmainstansens webbgränssnitt, bredvid dina egna poster.

![Kortet för noden vps-falkenstein på sidan Instanser: Ansluten, dess version, dess säkerhetskopior på mottagarservern och när varje avsnitt säkerhetskopieras.](assets/screenshots/nodes/card-dark.png#only-dark)
![Kortet för noden vps-falkenstein på sidan Instanser: Ansluten, dess version, dess säkerhetskopior på mottagarservern och när varje avsnitt säkerhetskopieras.](assets/screenshots/nodes/card-light.png#only-light)

## Så fungerar det {#how-it-works}

- **Noden skapar sin egen nyckel.** När hemmainstansen tar in den skapar noden nyckeln som dess länk och dess säkerhetskopior härleds från, och ger hemmainstansen en kopia via gruppen, förseglad så att bara hemmainstansen kan öppna den. Med den kopian når hemmainstansen noden och öppnar dess säkerhetskopior.
- **Noden behöver ingen öppen port.** Hemmainstansen och noden pratar via reläet över en egen privat länk. Hemmainstansen startar varje anrop och signerar det, och noden ber den inte om något annat än sitt hej. Det enda mål som behöver en öppen port är [att behålla säkerhetskopiorna på noden](#keep-on-node).
- **Säkerhetskopior går aldrig över reläet.** Noden skickar dem direkt till platsen du valde: hemmainstansens mottagarserver, ett av dess lagringsmål eller en rest-server på själva noden.
- **Hemmainstansen planerar nodens säkerhetskopior.** Så länge hemmainstansen planerar en nod startar den dess säkerhetskopior, följer hur de går och skickar larmen. Med **Låt den här servern planera** avslaget förblir noden medlem i gruppen och säkerhetskopierar enligt sin egen plan.
- **En server säkerhetskopierar containrar och mappuppsättningar, en dator säkerhetskopierar mappar.** VM:ar, flashenheten, ZFS-datauppsättningar och auto-säkerhetskopian stannar hos fullständiga installationer.
- **Noder som lagts till med en compose-fil fungerar som förut.** En sådan nod behåller sin `APP_KEY` och sin `NODE_HOME`, och den här sidan gäller för den också. Nya noder går med via frasen.

Länken använder hemmainstansens eget relä när dess grupp har ett, och annars projektets relä.

## Innan du börjar {#before-you-start}

- **Ett inloggningslösenord på hemmainstansen.** De tolv orden visas först när du har loggat in igen med lösenordet, se [Inloggning](configuration.md#login). Att släppa en nod och öppna dess poster kräver också en inloggning.
- **BombVault på den nya instansen.** På en server installerar du den som [Kom igång](getting-started.md#generic-docker-host) beskriver. På en dator med Windows eller Linux installerar du [skrivbordsappen](desktop.md#install). En BombVault som har egna noder kan inte själv bli en nod.
- **En plats för säkerhetskopiorna**, en av de tre under [Vart säkerhetskopiorna går](#placement). Mottagarservern är det säkraste valet, eftersom noden inte kan radera något där.

## Lägga till en nod {#add}

1. Öppna **Instanser** på hemmainstansen och välj **Lägg till** nere till höger.
2. **Typ.** Välj **Server med BombVault** eller **Dator** och välj **Nästa**. När avsnittet **ZFS-datauppsättningar** är påslaget erbjuder fönstret också **ZFS-server**, som inte kör någon BombVault och nås via SSH, se [Skicka till en ZFS-server](zfs-datasets.md#replica-push).
3. **Fras.** Välj **Visa fras** och logga in igen om hemmainstansen ber om det. De tolv orden visas, och **Kopiera** lägger dem i urklipp. Om hemmainstansen inte är med i någon grupp än väljer du **Skapa fras** i stället. Ange sedan orden på den nya instansen:

    - **På en server** öppnar du BombVaults webbgränssnitt där, går till **Inställningar, Parkoppling**, väljer **Ange fras** och anger de tolv orden.
    - **På en dator** väljer du **Anslut till min server** när skrivbordsappen startar första gången, eller senare **Ange fras** under **Inställningar, Parkoppling**, se [Gå med i en server](desktop.md#join).

    Fönstret väntar med **Väntar på att servern ska gå med…** och säger sedan **vps-helsinki har gått med i den här servern.** Välj **Nästa**.

4. **Planering.** **Låt den här servern planera** är påslaget. Välj vart säkerhetskopiorna ska och fyll i det som platsen frågar efter. **Säkerhetskopierar dagligen kl.** är tiden då båda avsnitten startar. Hemmainstansen föreslår en halvtimme efter sina egna containerkopior, så att de två inte använder samma diskar samtidigt. Senare kan du ge varje avsnitt ett eget schema på kortet.

    ![Planeringssteget: mottagarservern vald, Adress för noder ifylld med en https-adress och Säkerhetskopierar dagligen kl. 03:00.](assets/screenshots/nodes/add-placement-dark.png#only-dark)
    ![Planeringssteget: mottagarservern vald, Adress för noder ifylld med en https-adress och Säkerhetskopierar dagligen kl. 03:00.](assets/screenshots/nodes/add-placement-light.png#only-light)

5. Välj **Klar**. Hemmainstansen sparar planen, talar om för noden vart dess säkerhetskopior går och kontrollerar att den når dit, och säger **Säkerhetskopiorna går till https://backup.tower.example.org.**

Med **Låt den här servern planera** avslaget lämnar **Klar** noden som medlem i gruppen, och den fortsätter enligt sin egen plan. Nodens kort har samma reglage, så att du kan slå på planeringen senare. Medan hemmainstansen planerar noden hoppar nodens eget schema över dess containrar och mappar, och hemmainstansen startar dem i stället.

En dator fungerar på samma sätt, med två skillnader: den säkerhetskopierar bara mappar, så **Säkerhetskopierar dagligen kl.** startar dess mappar, och den kan inte behålla sina säkerhetskopior själv. Om mottagarserverns adress bara fungerar i ditt hemnätverk säger steget det. En bärbar dator som är hemifrån håller då inne med sina säkerhetskopior tills den är hemma igen eller ansluten via VPN.

### Exempel: en VPS som säkerhetskopierar till mottagarservern {#example-vps}

Hemmainstansen är en Unraid-låda som heter `tower` och kör [mottagarservern](offsite-recovery.md#receiving-server). En omvänd proxy publicerar den som `https://backup.tower.example.org`. VPS:en `vps-helsinki` kör Nextcloud och Caddy, med sin data under `/srv/appdata`.

1. Starta BombVault på VPS:en med den generiska compose-filen, med volymen Host Data och `HOST_SOURCE_ROOT` satta till `/srv/appdata` och en egen `APP_KEY`, se [Den enda obligatoriska inställningen](getting-started.md#the-one-required-setting). Porten är bunden till `127.0.0.1`, så webbgränssnittet syns inte från internet:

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

2. `docker compose up -d`, öppna sedan en tunnel med `ssh -L 3443:localhost:3443 vps-helsinki` och öppna `https://localhost:3443` på din dator.
3. På `tower`: **Instanser**, **Lägg till**, **Server med BombVault**, **Nästa**, **Visa fras**. På VPS:en: **Inställningar, Parkoppling**, **Ange fras**, och ange de tolv orden.
4. Några sekunder senare säger fönstret på `tower` **vps-helsinki har gått med i den här servern.** Välj **Nästa**.
5. Välj **Den här instansens mottagarserver** och skriv `https://backup.tower.example.org` under **Adress för noder**. Hemmainstansens containrar säkerhetskopieras 02:30, så fönstret föreslår 03:00. Behåll det och välj **Klar**.
6. Klockan 03:00 startar hemmainstansen nodens säkerhetskopior. Nästa morgon visar kortet för `vps-helsinki` under **Instanser** dess senaste säkerhetskopia, och **Säkerhetskopior** listar dess containrar i ett eget avsnitt.

Hur BombVault hittar en containers data på en vanlig Docker-värd beskrivs under [Igenkänning av säkerhetskopieringens källor](configuration.md#backup-source-detection).

## Vart säkerhetskopiorna går {#placement}

Varje nod har ett enda mål för båda sina avsnitt. **Ändra mål** på dess kort ändrar det när noden är online. Den nya platsen får nya repositorier, och säkerhetskopiorna på den gamla platsen ligger kvar där de är.

### Den här instansens mottagarserver {#to-receiver}

Noden skriver till hemmainstansens mottagarserver i append-only-läge: den kan lägga till säkerhetskopior men inte radera några. Den får en egen inloggning där, uppkallad efter noden, och ett repositorium per avsnitt i sin egen mapp. Hemmainstansen lägger till sin egen nyckel i varje repositorium och rensar dem själv, eftersom noden inte kan.

Kör hemmainstansen ingen mottagarserver än, säger steget det och erbjuder **Ställ in mottagarserver**. Hemmainstansen behöver ingen grupp för det. Välj en mapp på en delad resurs och en port, välj **Ställ in och fortsätt** och sedan **Klar** när fönstret visar servern, så fortsätter steget med den. Detaljerna finns under [Mottagarserver](offsite-recovery.md#receiving-server).

Noden når servern på **Adress för noder**, som du anger i planeringssteget eller i fönstret **Mottagarserver**. En nod skickar oftast från internet, så adressen måste vara en av de här:

- `https://`, till exempel bakom en omvänd proxy, Pangolin eller en tunnel. När servern visar ett eget certifikat i stället för ett från en offentlig utfärdare, klistra in det i PEM-format under **Certifikat**.
- `http://` med en privat IP-adress, som `10.0.0.5` på en WireGuard-länk eller `100.101.102.103` på Tailscale.

Vanlig `http://` till en offentlig adress nekas, eftersom noden då skulle skicka sina säkerhetskopior okrypterade över internet. När du ändrar adressen meddelar hemmainstansen varje nod på mottagaren, och en nod som är borta får veta det så snart den är tillbaka.

### Ett lagringsmål {#to-location}

Noden skriver till ett av hemmainstansens lagringsmål som den själv kan nå: en S3-tjänst eller en REST-server, över `https://` eller på en privat adress. Dess repositorier ligger där i `bombvault-node-<node id>-containers` och `bombvault-node-<node id>-files`.

Noden loggar in med en [sparad inloggning](offsite-recovery.md#sign-ins) som skapats för den, och den måste vara en annan än den hemmainstansen skriver till lagringsmålet med. Lägg till en först om fönstret säger att det inte finns någon. Med den inloggningen kan noden oftast radera det som ligger på lagringsmålet, till skillnad från på mottagarservern, och fönstret säger det.

### Behåll dem på noden {#keep-on-node}

Noden behåller sina säkerhetskopior själv, bakom en egen rest-server i append-only-läge, och hemmainstansen hämtar en kopia av varje avsnitt till sin egen lagring. Det passar en server som hemmainstansen inte kan erbjuda någon plats. Det är det enda mål som behöver en öppen port, och en dator erbjuder det inte.

![Planeringssteget med Behåll dem på noden valt, adressen https://203.0.113.7:8443 och anteckningen om den öppna porten.](assets/screenshots/nodes/add-keep-dark.png#only-dark)
![Planeringssteget med Behåll dem på noden valt, adressen https://203.0.113.7:8443 och anteckningen om den öppna porten.](assets/screenshots/nodes/add-keep-light.png#only-light)

1. Under **Nodens adress** skriver du var hemmainstansen når noden: dess offentliga adress och en ledig port, som `https://203.0.113.7:8443`, utan någon mapp efter. Använd `http://` bara med en privat adress, som ovan.
2. Noden startar containern `bombvault-node-rest-server` på den porten, med sina repositorier i mappen `bombvault-node` under Host Data. Med `https://` skapar den ett certifikat för den adressen, och hemmainstansen fäster det.
3. Släpp igenom porten i nodens brandvägg, så att hemmainstansen når den. En port som en annan container på noden redan håller nekas, med den containerns namn.

Hemmainstansen hämtar ett avsnitt direkt efter att nodens säkerhetskopior av det är klara, och som reserv varje timme kvart över, även med **Hämtning** avslaget. Det hemmainstansen har hämtat stannar hos den som alla [hämtade kopior](offsite-recovery.md#receiver), även när noden är borta. Noden rensar sina egna repositorier när hemmainstansen ber om det, eftersom dess rest-server inte tar emot några raderingar, och dess mappuppsättningar utesluter mappen `bombvault-node`, så att den aldrig säkerhetskopierar sina egna säkerhetskopior.

### Off-site-kopior med hemmainstansens {#copy-onward}

Slå på **Kopiera externt med den här instansens säkerhetskopior** i planeringssteget eller under **Ändra mål**, så kopierar hemmainstansen nodens containrar och mappuppsättningar till de lagringsmål som dess egna Containers och Mappar kopierar till, enligt samma plan. Noden behöver ingen egen mapp och ingen egen kopieringsplan för det.

- Kopiorna ligger i samma repositorier som hemmainstansens kopior, under nodens värd. Hemmainstansens regler på lagringsmålet lämnar dem i fred, och hemmainstansen behåller dem efter nodens regel, samma som den [rensar nodens säkerhetskopior](#schedule) efter.
- Hemmainstansen läser nodens repositorier med sin egen nyckel och skriver med sin egen inloggning för lagringsmålet. Noden får inga nya inloggningsuppgifter, och mottagarservern förblir append-only. För en nod som behåller sina säkerhetskopior själv kopierar hemmainstansen det den har hämtat.
- Nodens repositorier har egna chunker-inställningar, så deras kopior delar lite data med hemmainstansens på lagringsmålet.
- På ett append-only-lagringsmål gallras ingenting, precis som med hemmainstansens egna kopior. Ett [gemensamt arkiv](offsite-recovery.md#shared-repository) får inga kopior av en nod, eftersom dess ägare gallrar det efter reglerna för gruppens servrar.
- Kortet visar **Kopior går till** och lagringsmålen. En kopia som misslyckas räknas som ett fel på kortet och skickar ett larm, se [Hålla koll på dina noder](#watch).
- Avslaget kopierar hemmainstansen inget mer. Kopiorna som redan finns stannar kvar, och hemmainstansens regler lämnar dem fortfarande i fred.

#### Exempel: en VPS kopierad till B2 med hemmainstansens containrar {#example-copy-onward}

`tower` behåller 7 säkerhetskopior av varje container under **Hur länge det bevaras** och kopierar sina Containers till en B2-bucket varje natt kl. 04:00. Bucketen behåller de senaste 14. `vps-helsinki` säkerhetskopierar till mottagarservern på tower, där dess säkerhetskopior gallras efter samma 7. Med reglaget påslaget kopierar tower även VPS:ens containrar till bucketen kl. 04:00. Bucketen rymmer sedan 14 av towers säkerhetskopior av varje container och 7 av varje container på VPS:en.

## När noder säkerhetskopierar {#schedule}

Hemmainstansen äger schemat för varje nod som den planerar. Kortet visar ett schema per avsnitt, som **Containers** *Dagligen kl. 2:00* och **Mappar** *Veckovis (sön) kl. 4:00*, och en dators kort visar bara **Mappar**. Ett klick öppnar samma redigerare som under [Scheman](schedules.md#plans), och en ändring sparas direkt.

![Schemat för en nods containrar öppnat från dess kort, med Av, Dagligen, Veckovis, Var N:e dag och Cron.](assets/screenshots/nodes/schedule-dark.png#only-dark)
![Schemat för en nods containrar öppnat från dess kort, med Av, Dagligen, Veckovis, Var N:e dag och Cron.](assets/screenshots/nodes/schedule-light.png#only-light)

- **En nod som var borta** startar de säkerhetskopior den missade så snart den är tillbaka. Hemmainstansen tittar var femte minut. En dator som var avstängd eller i viloläge gör likadant.
- **En nod som är upptagen** blir tillfrågad igen fem minuter senare.
- **En dator håller inne med en säkerhetskopia som är dags** medan den går på batteri, använder en anslutning med datapriser, har pausats av någon vid datorn eller inte når platsen dit dess säkerhetskopior går. Dess kort visar då **Säkerhetskopian väntar** med orsaken, till exempel **Går på batteri**, bredvid **Senaste säkerhetskopia**.
- **Medan hemmainstansen rensar** en nods gamla säkerhetskopior startar noden ingenting förrän den är klar. På mottagarservern och på själva noden öppnas det här fönstret varje söndag kl. 03:00 och varar upp till sex timmar. På ett lagringsmål följer det hemmainstansens schema för off-site-kopian till det lagringsmålet. Hemmainstansen behåller säkerhetskopiorna efter sin egen regel för avsnittet under **Hur länge det bevaras**, eller efter lagringsmålets regel där det har en.
- **I nodens lista över körningar** visas de säkerhetskopieringar och återställningar som hemmainstansen startade som startade av hemmainstansen.

## Hålla koll på dina noder {#watch}

Kortet **Noder** i översikten sammanfattar dina noder: hur många som är anslutna, och vilka som har fel eller öppna avvikelser eller är inaktiva. Det dyker upp så snart du har en nod. Ett klick leder till **Instanser**, där varje nod har ett eget kort med sin senaste säkerhetskopia och sina fel.

![Kortet Noder i översikten: en av tre noder ansluten, två fel, en avvikelse och en inaktiv nod.](assets/screenshots/nodes/overview-card-dark.png#only-dark)
![Kortet Noder i översikten: en av tre noder ansluten, två fel, en avvikelse och en inaktiv nod.](assets/screenshots/nodes/overview-card-light.png#only-light)

Hemmainstansen skickar ett larm per händelse via sina [aviseringskanaler](notifications.md), och nästa först när den händelsen är över:

- **En säkerhetskopiering misslyckades**, till exempel *BombVault: vps-helsinki: backup failed*, med posten och orsaken. En senare säkerhetskopiering av den posten som lyckas avslutar händelsen.
- **Noden går inte att nå**, till exempel *BombVault: vps-helsinki is out of reach*. Hemmainstansen väntar lika länge som den kortaste död mans knapp på nodens repositorier, 26 timmar om du inte ändrar det, eller 6 timmar medan noden ännu inte har något mål.
- **En off-site-kopia misslyckades**, till exempel *BombVault: vps-helsinki: off-site copy failed*, när hemmainstansen inte kunde kopiera nodens säkerhetskopior till ett av sina lagringsmål. Nästa kopia som går igenom avslutar händelsen.

Hemmainstansens mottagarövervakning tar också hand om varje repositorium för en nod, med en död mans knapp och en daglig `restic check` kl. 04:00, se [Mottagare och hämtare](offsite-recovery.md#receiver).

## En nods poster {#entries}

Under **Säkerhetskopior** har listorna Containers och Mappar ett avsnitt för varje nod under dina egna poster, och en dator har ett bara i listan Mappar. Nodens egen container visas inte där. **Säkerhetskopiera nu** i en posts meny startar dess säkerhetskopiering på noden, och **Öppna** öppnar dess sida.

I en nods avsnitt i listan Mappar lägger **Lägg till mappuppsättning** till en mappuppsättning på noden, och **Redigera** i en uppsättnings meny ändrar den. Båda öppnar samma fönster som för dina egna uppsättningar. Mappväljaren i det bläddrar bland nodens mappar men skapar inga nya mappar där.

![Avsnittet för noden vps-falkenstein i listan Containers: nextcloud, nextcloud-db, caddy och uptime-kuma.](assets/screenshots/nodes/backups-section-dark.png#only-dark)
![Avsnittet för noden vps-falkenstein i listan Containers: nextcloud, nextcloud-db, caddy och uptime-kuma.](assets/screenshots/nodes/backups-section-light.png#only-light)

Sidan för en post på en nod säger **På** och nodens namn, och listar dess säkerhetskopior. **Återställ** på en av dem återställer posten på noden och ersätter det som finns där nu. En container stoppas för det, precis som på hemmainstansen.

![Sidan för nextcloud på vps-falkenstein med dess säkerhetskopior och en knapp Återställ bredvid var och en.](assets/screenshots/nodes/entry-dark.png#only-dark)
![Sidan för nextcloud på vps-falkenstein med dess säkerhetskopior och en knapp Återställ bredvid var och en.](assets/screenshots/nodes/entry-light.png#only-light)

Genom hemmainstansen når du en fast lista över nodens egna rutter: dess containrar, mappuppsättningar, körningar och avvikelser, och att säkerhetskopiera och återställa dem. Nodens inställningar, nycklar och lagring ligger utom räckhåll, och ingenting på den listan raderar något. Se [Noder i API:et](api.md#nodes).

## Ansluta igen och släppa {#replace-release}

**Anslut igen** på en nods kort visar de tolv orden igen, efter en inloggning med lösenordet. Använd det när noden har installerats på nytt, på samma server eller på en annan: installera BombVault där, ange orden under **Inställningar, Parkoppling** och stäng av den gamla servern om den fortfarande kör. Noden får tillbaka sin nyckel via gruppens länk och hittar sina säkerhetskopior. Hemmainstansen sparar varje nods mappuppsättningar, dess containrar med det som behövs för att skapa dem på nytt och dess körningar, och ger tillbaka allt detta före nästa säkerhetskopia, så att noden kan återställa en container som är borta. På en ny server börjar en nod som behåller sina säkerhetskopior själv med tomma repositorier. Dess tidigare säkerhetskopior finns kvar i kopiorna som hemmainstansen har hämtat.

En BombVault som körde på egen hand innan den tog nodens plats fortsätter enligt sin egen plan, och dess kort visar att den väntar på att planeras. Så snart du slår på **Låt den här servern planera** går dess säkerhetskopior dit den gamla nodens gick, och hemmainstansen lämnar tillbaka det den har sparat.

En nod som lagts till med en compose-fil kommer tillbaka med samma fil: samma `APP_KEY` och `NODE_HOME` gör den till samma nod igen. Två servrar med samma `APP_KEY` räknas som en nod, så kör aldrig båda.

**Släpp** låter en nod gå. Den slutar ta emot order från hemmainstansen och säkerhetskopierar ingenting åt den längre. Dess säkerhetskopior ligger kvar där de är, liksom varje kopia som hemmainstansen hämtat. Dess inloggning på mottagarservern försvinner, och hemmainstansen slutar övervaka dess repositorier. En nod som är borta när du släpper den behåller sitt kort som **Släpps** tills den får veta det. Om du vill att hemmainstansen ska planera den igen lägger du till den som en ny nod med **Lägg till**.

## Säkerhet {#security}

Om hemmainstansen tas över styr angriparen också dess noder, och en servernod har Docker på sin server i sin hand, vilket är root där. Skydda hemmainstansen med ett lösenord och håll den borta från internet. Om en nod tas över får angriparen ingen annan nod och inget repositorium som hör till en annan nod, och kan inte radera historik på mottagarservern. Detaljerna finns under [Noder i säkerhetsmodellen](configuration.md#nodes).

[Återställningskitet](offsite-recovery.md#recovery-kit) har ett kapitel **Nodes** med varje nods nyckel, dess restic-lösenord och dess repositorier, så att du kan ta tillbaka en nod eller återställa dess säkerhetskopior med bara restic.
