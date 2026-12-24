# Android-app

Android-appen gör två saker, och du kan använda den ena eller båda. Den säkerhetskopierar själva telefonen med dess appar och mappar, och den styr BombVault-instanserna i din grupp. Första gången du öppnar den frågar den om du vill **Säkerhetskopiera den här telefonen**, **Styr en instans** eller båda delarna. Det andra kan du lägga till senare i inställningarna.

Längst ner finns flikarna **Översikt**, **Backup**, **Återställ**, **Historik** och **Instanser**. Översikten visar den senaste och nästa säkerhetskopia, hur dina instanser mår och under **Här behövs du** vad som återstår, till exempel en återställningsnyckel som du inte har skrivit ner än.

## Skaffa appen {#install}

- **Inställningar, Appar:** Android-appens kort erbjuder APK:n för den version din server kör, med en QR-kod att skanna från telefonen, och länkar till F-Droid-listningen.
- **APK:** varje release har `bombvault-android.apk` på sin releasesida, och [den här länken](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) laddar alltid ner det senaste bygget. Den kräver Android 10 eller senare, och Android frågar en gång om appen du öppnar filen med får installera appar.
- **Google Play:** [BombVault på Google Play](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). Den är signerad med samma nyckel som APK:n, så den ena kan installeras ovanpå den andra.
- **F-Droid:** [BombVault på F-Droid](https://f-droid.org/packages/bombvault.halleluja.design/). F-Droid bygger appen själv från källkoden och signerar den med en egen nyckel, så en ny version når dit några dagar senare. Vill du byta mellan F-Droid-appen och APK:n, avinstallera den andra först.

Parkoppla appen med servrar på version 9.7.0 eller senare. En server på en äldre version kan finnas i samma grupp, men den visar telefonen som en vanlig instans.

## BombVault på telefonen {#phone}

BombVault körs på själva telefonen och behöver ingen server för det. Det krävs en telefon med 64-bitars ARM. restic och rclone följer med appen, och varje säkerhetskopia är krypterad.

Så länge BombVault körs ser du en avisering som ser till att Android inte stänger det. Efter en omstart av telefonen startar det av sig självt igen. Android frågar en gång om appen får skicka aviseringar.

### Lagringsplats {#storage}

Du väljer den under **Inställningar, Lagringsplats**:

- **På den här telefonen:** en mapp i telefonens lagring, på ett SD-kort eller på ett USB-minne.
- **På nätverket:** SMB, SFTP eller WebDAV.
- **I molnet:** Google Drive, OneDrive, Dropbox och andra med inloggning i webbläsaren, tjänster som MEGA och Proton Drive med dina inloggningsuppgifter, andra med en API-nyckel eller token från ditt konto, och Nextcloud, ownCloud, OpenCloud, OxiCloud eller Seafile på din egen server. Har ditt konto tvåstegsverifiering kan du också ange koden för MEGA, Proton Drive, iCloud Drive och Internxt.
- **Objektlagring:** Amazon S3, Backblaze B2, Azure Blob Storage, OpenStack Swift och många fler, och **Egen S3** för alla andra tjänster som fungerar som S3.

BombVault provar anslutningen innan något sparas, så en felaktig adress eller ett felaktigt lösenord märks direkt. När utrymmet börjar ta slut säger översikten till, och **Gör plats** visar vilka säkerhetskopior du kan ta bort. Skyddade säkerhetskopior och den nyaste ligger alltid kvar.

### Appar, mappar och planer {#plans}

Under **Backup** väljer du appar och mappar, och vad mer från telefonen som ska följa med: de sparade wifi-nätverken, sms, samtalsloggen och kontakterna. Huvudplanen säkerhetskopierar allt enligt schemat du ställer in. Om du vill väntar den på wifi, på laddaren eller på tillräckligt med batteri. Du kan lägga till egna planer för appar, mappar eller telefonen och en plan som tar bort säkerhetskopior av appar du avinstallerade för länge sedan. Rutan **Säkerhetskopiera nu** i snabbinställningarna startar en säkerhetskopiering utan att du öppnar appen.

Med root säkerhetskopieras även varje apps behörigheter. Tryck på en app i listan om du vill lämna dess behörigheter utanför. Appar som följde med telefonen säkerhetskopieras inte. BombVault lämnar också sig självt utanför, och dess inställningar följer med säkerhetskopian av sig själva.

Sms, samtalsloggen och kontakter behöver också root, eftersom appen inte ber Android om någon av de behörigheterna. Mottagna och skickade textmeddelanden säkerhetskopieras, men inte bilder och andra bilagor. Kontakter som hör till ett konto, till exempel Google, kommer tillbaka med kontots synkronisering, så BombVault tar bara med dem som enbart finns på telefonen. Kontaktgrupper lämnas utanför.

De tre senaste säkerhetskopiorna av varje app och alla säkerhetskopior av en mapp behålls tills du väljer ett eget antal i planen. Under **Historik** kan du skriva en anteckning på en säkerhetskopia och skydda den. En skyddad säkerhetskopia blir kvar oavsett vad antalet säger.

När en säkerhetskopia misslyckas eller är försenad säger BombVault till med en avisering. Du kan stänga av varje typ av avisering i appens inställningar under Utseende. Om dina säkerhetskopior går till ett USB-minne eller ett kort som inte sitter i, väntar en planerad säkerhetskopia och startar inom en minut när du sätter i det.

Med root stoppar BombVault en app medan den läser dess data, så att inget ändras halvvägs. På Android 13 och senare behåller appen sina alarm och schemalagda jobb. På äldre versioner håller Android tillbaka dem tills du öppnar appen igen, så öppna din meddelandeapp och din väckarklocka en gång efter en säkerhetskopia där.

### Åtkomst {#access}

**Inställningar, Åtkomst** visar vad BombVault får göra på telefonen:

- **Alla filer:** utan den här åtkomsten ser BombVault inte dina mappar. Android öppnar sidan där du ger den.
- **Root:** Android låter ingen app läsa en annans data, så utan root säkerhetskopieras bara själva apparna. Med root följer deras inställningar, konton och sparade spel med, och även wifi-nätverken, sms, samtalsloggen och kontakterna. Din root-hanterare frågar dig en gång, och på samma sida kan du stänga av root igen. Vissa root-hanterare, till exempel APatch och KernelSU, frågar inte. Tillåt BombVault i deras applista först.
- **Shizuku:** installerar återställda appar utan root och utan att fråga dig om var och en. Du startar det själv efter varje omstart av telefonen. Appen listar utgåvorna du kan välja mellan och öppnar den du väljer. [Shizuku](https://shizuku.rikka.app/download/) självt fick sin senaste utgåva i maj 2025. Forkar som fortfarande underhålls, till exempel [Shizuku-Next](https://github.com/rushiranpise/Shizuku-Next) och [den från HSSkyBoy](https://github.com/HSSkyBoy/Shizuku), fungerar också och passar bättre för nyare Android-versioner.
- **Batterioptimering:** stäng av den för BombVault, annars kan Android stoppa en säkerhetskopiering på natten.
- **Telefonens bakgrundsregler:** telefoner från Xiaomi, OnePlus, OPPO, vivo, Huawei, Samsung och Asus har egna regler för appar i bakgrunden. Knappen tar dig dit. Tillåt BombVault, annars kanske en planerad säkerhetskopia inte startar.

### Återställningsnyckel {#key}

Nyckeln är tolv ord. Skriv dem på papper under **Inställningar, Återställningsnyckel** och förvara lappen på ett säkert ställe. Utan dem kan ingen öppna säkerhetskopian när telefonen är borta, inte ens du. Innan appen bockar av det frågar den dig efter tre av orden.

### Återställa {#restore}

Under **Återställ** väljer du en säkerhetskopia och hämtar tillbaka allt, alla appar, alla mappar eller enstaka poster. Du bestämmer vilka delar av en app som kommer tillbaka och om de ska till den ursprungliga platsen eller till en mapp du väljer. Utan root frågar Android dig om varje app som installeras, om inte Shizuku körs.

En apps data kommer tillbaka precis som de säkerhetskopierades, och det appen har sparat sedan dess är borta. Filer i en apps delade mappar, till exempel bilderna i en meddelandeapp, blir kvar. Wifi-nätverk kommer tillbaka på Android 11 och senare. Sms, samtal och kontakter läggs till det som finns på telefonen, och inget dyker upp två gånger.

Om en app inte fungerar på den här telefonen säger BombVault det innan du börjar. När du installerar om en app som fortfarande har data i en säkerhetskopia erbjuder en avisering att hämta tillbaka dem. Det kräver root.

Med root kan du också ta över apparnas enhets-ID. Telefonen startar då om en gång på slutet.

### Flytta till en ny telefon {#move}

Installera appen på den nya telefonen och tryck på **Flytta från en gammal telefon**. Sätt i SD-kortet eller USB-minnet, eller anslut till platsen där säkerhetskopian finns. Skriv sedan in den gamla telefonens tolv ord. BombVault visar vad det hittade, och du tar över allt eller ett urval, tillsammans med dina planer och inställningar.

## Parkoppling med QR-kod {#pairing}

1. Öppna **Inställningar, Parkoppling** på valfri server i din grupp och välj **Visa fras**. De tolv orden visas med en QR-kod bredvid.
2. Öppna **Inställningar, Instanser** i appen och tryck på **Parkoppla instans**. Tryck på **Skanna QR-kod** och rikta telefonen mot koden, eller klistra in eller skriv orden. Första gången du öppnar skannern frågar Android om kameran.
3. Telefonen väntar sedan i kortet **Väntar på godkännande** under **Inställningar, Parkoppling** på gruppens servrar. Tryck på **Godkänn** på en av dem. Orden ensamma släpper inte in någon ny enhet, se [Parkoppling av instanser](offsite-recovery.md#pairing).

Telefonen går med i gruppen som ännu en instans och får alla servrar i den. Den läser via gruppen vad som körs på varje server utan inloggning, direkt hemma och via reläet borta. Hur själva gruppen fungerar beskrivs under [Parkoppling av instanser](offsite-recovery.md#pairing).

Appen går med i gruppen via gruppens relä, även hemma. Står reläet för dina instanser på **Självhostad** skannar du koden: den innehåller reläets adress, och det gör inte de tolv orden ensamma. Med **Den här instansen** följer telefonen dina instanser till det reläet och använder **ParleyPort** så länge det är nere.

**Koppla från** bredvid en instans tar bort den från telefonen. När du tar bort den sista lämnar telefonen gruppen.

## Borta från hemmet {#away}

Appen provar först en server på dess egen adress. Svarar den inte, till exempel i mobilnätet, öppnar appen i stället serverns gränssnitt via gruppens relä. En server i gruppen vars adress appen ännu inte känner till öppnas på samma sätt. Svarar varken adressen eller reläet visar fliken **Instanser** servern som **Onåbar**.

Via reläet når sidan det en parkopplad telefon når hemma, som beskrivs nedan. Inloggning med lösenordet och sparande av filer fungerar bara på serverns egen adress. Förloppsindikatorer uppdateras varannan sekund i stället för löpande. Gränssnittets filer blir kvar på telefonen efter det första besöket, så senare besök laddas snabbare. En server äldre än 10.0.0 öppnas bara på sin egen adress.

Appen tar bara emot ett svar om servern har signerat det med nyckeln som appen fäste när den första gången träffade servern. Svarar servern senare med en annan nyckel visar appen dig den nya nyckelns fingeravtryck, och sidan öppnas först när du litar på den.

## Byta instans {#switch}

Fliken **Instanser** visar en instans i taget, med dess jobb, de senaste körningarna och om den är **Ansluten** eller **Onåbar**. Där kan du starta ett jobb eller avbryta ett som pågår. Har du flera instanser trycker du på namnet högst upp för att byta.

Tryck på **Öppna hela gränssnittet** så öppnas instansens egna sidor i ett fönster, direkt hemma och annars via reläet. Bakåtpilen bredvid instansens namn stänger det.

## Inloggad på en parkopplad telefon {#sign-in}

En telefon som är parkopplad med din grupp öppnar varje server i gruppen redan inloggad. Innan den laddar en sida ber den servern om en session via gruppen, och en server lämnar bara ut en till en medlem som är en telefon.

En parkopplad telefon får inte allt som ett lösenord ger. Dess session når en fast lista över det appen visar: översikten, körningarna och aktivitetsloggen, säkerhetskopiorna att titta på, start, kontroll och återställning, avvikelserna, uppdateringskontrollen och sidan Instanser att titta på, utan medlemmarnas mottagna repositorier och hämtningskällor. På sidorna för säkerhetskopior och poster kan den också ta in en post i schemat eller ta ut den, avböja den, tagga en säkerhetskopia, rensa kvarlämnade snapshots i ett ZFS-träd och leta efter poster i säkerhetskopielagringen. Att lägga till en post kräver webbgränssnittet, eftersom den nya posten väljs bland serverns mappar. Mål, ZFS-servrar och kommandon når den utan adresser, inloggningsuppgifter och hemligheter.

En återställning som ersätter originalet säkerhetskopierar först det nuvarande läget: en container, en VM, en mappuppsättning, en hel Compose-stack med sin projektmapp, ett flash-plugin (då säkerhetskopieras flashminnet) och en databasdump som importeras till den körande databasen (då säkerhetskopieras containern). Om den säkerhetskopieringen misslyckas ersätts ingenting. En återställning till en mapp och en databasdump som sparas i en mapp hamnar i en ny mapp inuti den återställningsmapp som är inställd under **Inställningar, Återställning**, och fönstret erbjuder ingen annan.

Under **Andra källor** öppnar **Från en gammal säkerhetskopiemapp** en annan instans repository med dess nyckel eller återställningskit. Ett repository i nätverket öppnas med de inloggningsuppgifter du skriver in. De gäller bara för den sessionen och skickas aldrig tillbaka. En mapp på servern öppnas bara inifrån återställningsmappen, och varje post kommer tillbaka som filer i en ny mapp där: en container eller en VM återskapas inte från telefonen. **Importera från pluginet Appdata.Backup** och **Jobb från Duplicati, Duplicacy eller Borg** kräver en inloggning på servern själv, eftersom de läser mappar var som helst på servern eller skapar mål och inloggningsuppgifter.

En avvikelse som kvitterats eller markerats som väntad på telefonen behåller de gamla säkerhetskopior den håller kvar tills någon loggar in med lösenordet och väljer **Sluta behålla gamla säkerhetskopior** bland de stängda fynden. Nycklar, återställningskitet, nyckeldepositioner, inställningar och borttagning av säkerhetskopior kräver en inloggning på servern själv, och allt annat svarar att det behöver den inloggningen. Via reläet gäller samma lista, även på en server utan lösenord.

Varje telefon som gruppen har släppt in loggar in av sig själv, och det finns inget reglage för det. En återställning av lösenordet loggar ut alla telefoner, och telefonerna loggar sedan in igen av sig själva. För att hålla en telefon ute tar du bort den på Instanser-sidan.

## Certifikat {#certificates}

Ett självsignerat certifikat betros en gång utifrån sitt SHA-256-fingeravtryck. Appen frågar första gången du öppnar serverns fullständiga gränssnitt. Om servern senare visar ett annat varnar appen dig och öppnar servern först när du litar på det nya certifikatet.

## Telefonen på Instanser-sidan {#instances}

Telefonen får ett eget kort på Instanser-sidan på varje server i gruppen, markerat som Android-app och med det namn telefonen har i Androids inställningar. Den har inget poängkort eftersom telefonen behåller sina egna säkerhetskopior för sig själv. **Ta bort** tar bort den från sidan och avslutar dess session direkt, precis som när du stänger av **Fråga av den här instansen** under **Övervakning** i dess detaljer. **Ta bort** drar också in inloggningen som telefonen fick till den här serverns mottagarserver. Dess säkerhetskopior där ligger kvar, och när du slår på telefonen igen kan den logga in på mottagarservern från sin översikt. Stänger du bara av en telefon behåller den inloggningen. Telefonen kan fortfarande orden, så den dyker upp igen när dess app öppnas, men avstängd, och den får ingen session förrän någon slår på den. För en borttappad telefon tar du bort dess kort på varje server, eller låter varje instans välja **Lämna gruppen** och parkopplar dem på nytt med nya ord. När gruppen lämnas dras också alla dess telefoners inloggningar till mottagarservrarna in.

En telefon som parkopplades före 10.0.0 börjar signera sina anrop vid första besöket efter uppdateringen, och varje server behåller den första nyckeln den får för telefonen. Om någon annan som kan gruppens ord hinner först medan telefonen är offline, avvisar den servern telefonen från och med då, och appen kan inte längre öppna den via reläet. Så här åtgärdar du det: logga in på den servern i en webbläsare, välj **Glöm nyckeln** på telefonens kort på Instanser-sidan och sedan **Bekräfta att glömma**, och öppna appen igen. Servern tar telefonens egen nyckel vid nästa anrop. Avvisas telefonen igen har någon annan orden: låt varje instans välja **Lämna gruppen** och parkoppla dem på nytt med nya ord, som för en borttappad telefon.

## Noder {#nodes}

[Noder](nodes.md) sköts i webbgränssnittet. En parkopplad telefons session når inte fram till dem, så appen visar inga nodkort på sidan Instanser, inget kort **Noder** i översikten och inga nodavsnitt under **Säkerhetskopior**, och **Visa fras** i fönstret **Lägg till** svarar att det krävs en inloggning på själva servern. Öppna servern i en webbläsare och logga in med lösenordet för att lägga till en nod, ändra vart dess säkerhetskopior går eller återställa en av dess poster.

## Inställningar {#settings}

Kugghjulet öppnar appens inställningar. Förutom lagringsplats, schema, återställningsnyckel, åtkomst och instanser finns där:

- **Utseende:** ljust eller mörkt, färger, hörn, etiketter, animationer och mer. Utseendet gäller bara den här telefonen och lämnar dina instanser som de är. Meddelanden du har stängt får du också tillbaka här.
- **Applås:** ber om ditt skärmlås när du öppnar appen, med fingeravtryck eller ansikte om du vill, och igen efter den tid du väljer.
- **Rutan ”Säkerhetskopiera nu”:** lägger rutan i snabbinställningarna.
- **Säkerhetskopia av inställningar:** sparar dina instanser och appens inställningar i en fil och hämtar tillbaka dem. Med ett lösenord är hela filen krypterad och kan innehålla dina inloggningar. Innan något ersätts visar appen vad filen innehåller. Kortet **Automatiska säkerhetskopior** sparar en sådan fil av sig självt med några dagars mellanrum och behåller så många du ställer in.
- **Info:** versionen, **Nyheter**, komponenterna och en **Felrapport** att spara som ZIP-fil när något går fel. Den innehåller inget lösenord, ingen nyckel och ingen fras.

Appen talar din telefons språk.

## Nedladdningar och uppladdningar {#files}

En parkopplad telefons session sparar en enda sorts fil: en databasdump hamnar i telefonens mapp Nedladdningar när appen öppnar servern på dess egen adress. För allt annat loggar du först in med lösenordet på serverns egen adress. Med en sådan inloggning hamnar exporter, återställningskit och flash-ZIP-filer i telefonens mapp Nedladdningar, precis som från en webbläsare, och en import av inställningar öppnar telefonens filväljare. Via reläet sparas ingen fil.

## På en pekskärm {#touch}

Ingenting svävar under ett finger, så en kontroll tonas ner medan den hålls nere, och en knapp med en varumärkeslogotyp lyser i sin varumärkesfärg tills fingret lyfts. En lång tryckning på en knapp räknas som ett långsamt tryck och öppnar ingen länkmeny. Ett tryck på en gråtonad knapp visar varför den är gråtonad, tills du trycker någon annanstans.

## I en webbläsare i stället {#browser}

Chrome och Edge kan installera BombVaults webbgränssnitt som en app i ett eget fönster, i en telefon precis som på en dator. Ingenting cachas, så en uppdatering syns direkt.

## Integritet {#privacy}

Appen har inga konton, ingen reklam och ingen analys. Den körs i bakgrunden bara för att säkerhetskopiera telefonen, om du har bett om det. Dess [integritetspolicy](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) listar vad den sparar och vad den skickar vart.
