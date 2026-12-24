# Android-app

Android-appen gjør to ting, og du kan bruke den ene eller begge. Den sikkerhetskopierer selve telefonen med appene og mappene, og den styrer BombVault-instansene i gruppen din. Første gang du åpner den, spør den om du vil **Ta sikkerhetskopi av denne telefonen**, **Styre en instans** eller begge deler. Det andre kan du legge til senere i innstillingene.

Nederst finner du fanene **Oversikt**, **Sikkerhetskopi**, **Gjenopprett**, **Historikk** og **Instanser**. Oversikten viser den siste og den neste sikkerhetskopien, hvordan det går med instansene dine, og under **Her trengs du** det som gjenstår, for eksempel en gjenopprettingsnøkkel du ikke har skrevet ned ennå.

## Skaff deg appen {#install}

- **Innstillinger, Apper:** kortet for Android-appen tilbyr APK-en for utgivelsen serveren din kjører, med en QR-kode du kan skanne fra telefonen, og lenker til F-Droid-oppføringen.
- **APK:** hver utgivelse har `bombvault-android.apk` på utgivelsessiden, og [denne lenken](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) laster alltid ned det nyeste bygget. Den krever Android 10 eller nyere, og Android spør én gang om appen du åpner filen med, kan installere apper.
- **Google Play:** [BombVault på Google Play](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). Den er signert med samme nøkkel som APK-en, så den ene kan installeres over den andre.
- **F-Droid:** [BombVault på F-Droid](https://f-droid.org/packages/bombvault.halleluja.design/). F-Droid bygger appen selv fra kildekoden og signerer den med sin egen nøkkel, så en ny utgivelse kommer dit noen dager senere. Vil du bytte mellom F-Droid-appen og APK-en, avinstaller den andre først.

Par appen med servere på versjon 9.7.0 eller nyere. En server på en eldre versjon kan være i samme gruppe, men den viser telefonen som en vanlig instans.

## BombVault på telefonen {#phone}

BombVault kjører på selve telefonen og trenger ingen server til det. Det kreves en telefon med 64-biters ARM. restic og rclone følger med appen, og hver sikkerhetskopi er kryptert.

Så lenge BombVault kjører, ser du et varsel som sørger for at Android ikke lukker det. Etter en omstart av telefonen starter det av seg selv igjen. Android spør én gang om appen kan sende varsler.

### Lagringssted {#storage}

Du velger det under **Innstillinger, Lagringssted**:

- **På denne telefonen:** en mappe i lagringen på telefonen, på et SD-kort eller på en minnepinne.
- **På nettverket:** SMB, SFTP eller WebDAV.
- **I skyen:** Google Drive, OneDrive, Dropbox og andre med pålogging i nettleseren, tjenester som MEGA og Proton Drive med påloggingen din, andre med en API-nøkkel eller et token fra kontoen din, og Nextcloud, ownCloud, OpenCloud, OxiCloud eller Seafile på din egen server. Bruker kontoen din totrinnspålogging, kan du også skrive inn koden for MEGA, Proton Drive, iCloud Drive og Internxt.
- **Objektlagring:** Amazon S3, Backblaze B2, Azure Blob Storage, OpenStack Swift og mange flere, med **Egen S3** for alle andre tjenester som virker som S3.

BombVault prøver tilkoblingen før det lagrer noe, så en feil adresse eller et feil passord merkes med en gang. Når det begynner å bli fullt, sier oversikten fra, og **Lag plass** viser hvilke sikkerhetskopier du kan slette. Beskyttede sikkerhetskopier og den nyeste blir alltid liggende.

### Apper, mapper og planer {#plans}

Under **Sikkerhetskopi** velger du apper og mapper, og hva annet fra telefonen som skal være med: de lagrede wifi-nettverkene, SMS-er, anropsloggen og kontaktene. Hovedplanen sikkerhetskopierer alt etter tidsplanen du setter. Hvis du vil, venter den på wifi, på laderen eller på nok batteri. Du kan legge til egne planer for apper, mapper eller telefonen, og en plan som sletter sikkerhetskopier av apper du fjernet for lenge siden. Feltet **Ta sikkerhetskopi nå** i hurtiginnstillingene starter en sikkerhetskopi uten at du åpner appen.

Med root blir også tillatelsene til hver app sikkerhetskopiert. Trykk på en app i listen hvis du vil holde tillatelsene dens utenfor. Apper som fulgte med telefonen blir ikke sikkerhetskopiert. BombVault holder også seg selv utenfor, og innstillingene følger med sikkerhetskopien av seg selv.

SMS-er, anropsloggen og kontakter trenger også root, fordi appen ikke ber Android om noen av disse tillatelsene. Mottatte og sendte tekstmeldinger blir sikkerhetskopiert, men ikke bilder og andre vedlegg. Kontakter som hører til en konto, for eksempel Google, kommer tilbake med synkroniseringen av den, så BombVault tar bare med dem som bare finnes på telefonen. Kontaktgrupper blir ikke med.

De siste tre sikkerhetskopiene av hver app og alle sikkerhetskopier av en mappe beholdes til du velger et eget antall i planen. Under **Historikk** kan du skrive et notat på en sikkerhetskopi og beskytte den. En beskyttet sikkerhetskopi blir værende uansett hva antallet sier.

Når en sikkerhetskopi mislykkes eller er forsinket, sier BombVault fra med et varsel. Du kan slå av hver type varsel i appens innstillinger under Utseende. Hvis sikkerhetskopiene dine går til en minnepinne eller et kort som ikke er satt inn, venter en planlagt sikkerhetskopi og starter innen ett minutt etter at du setter det inn.

Med root stopper BombVault en app mens den leser dataene, så ingenting endrer seg underveis. På Android 13 og nyere beholder appen alarmene og de planlagte jobbene sine. På eldre versjoner holder Android dem tilbake til du åpner appen igjen, så åpne meldingsappen og vekkerklokken din én gang etter en sikkerhetskopi der.

### Tilgang {#access}

**Innstillinger, Tilgang** viser hva BombVault har lov til på telefonen:

- **Alle filer:** uten denne tilgangen ser ikke BombVault mappene dine. Android åpner siden der du gir den.
- **Root:** Android lar ingen app lese dataene til en annen, så uten root blir bare selve appene sikkerhetskopiert. Med root blir innstillingene, kontoene og de lagrede spillene med, og det samme gjelder wifi-nettverkene, SMS-ene, anropsloggen og kontaktene. Root-behandleren spør deg én gang, og på samme side kan du slå av root igjen. Noen root-behandlere, som APatch og KernelSU, spør ikke. Tillat BombVault i applisten deres først.
- **Shizuku:** installerer gjenopprettede apper uten root og uten å spørre deg om hver enkelt. Du starter det selv etter hver omstart av telefonen. Appen viser utgavene du kan velge mellom, og åpner den du velger. [Shizuku](https://shizuku.rikka.app/download/) selv fikk sin siste utgivelse i mai 2025. Forker som fortsatt vedlikeholdes, for eksempel [Shizuku-Next](https://github.com/rushiranpise/Shizuku-Next) og [den fra HSSkyBoy](https://github.com/HSSkyBoy/Shizuku), fungerer også og passer bedre til nyere Android-versjoner.
- **Batterioptimalisering:** slå den av for BombVault, ellers kan Android stoppe en sikkerhetskopi om natten.
- **Telefonens bakgrunnsregler:** telefoner fra Xiaomi, OnePlus, OPPO, vivo, Huawei, Samsung og Asus har egne regler for apper i bakgrunnen. Knappen tar deg dit. Tillat BombVault, ellers starter kanskje ikke en planlagt sikkerhetskopi.

### Gjenopprettingsnøkkel {#key}

Nøkkelen er tolv ord. Skriv dem på papir under **Innstillinger, Gjenopprettingsnøkkel**, og ta godt vare på lappen. Uten dem kan ingen åpne sikkerhetskopien når telefonen er borte, ikke du heller. Før appen krysser av for dette, ber den deg om tre av ordene.

### Gjenoppretting {#restore}

Under **Gjenopprett** velger du en sikkerhetskopi og henter tilbake alt, alle apper, alle mapper eller enkelte oppføringer. Du bestemmer hvilke deler av en app som kommer tilbake, og om de skal til den opprinnelige plassen eller til en mappe du velger. Uten root spør Android deg om hver app som installeres, med mindre Shizuku kjører.

Dataene til en app kommer tilbake akkurat slik de ble sikkerhetskopiert, og det appen har lagret siden da er borte. Filer i de delte mappene til en app, for eksempel bildene i en meldingsapp, blir værende. Wifi-nettverk kommer tilbake på Android 11 og nyere. SMS-er, anrop og kontakter legges til det som er på telefonen, og ingenting dukker opp to ganger.

Hvis en app ikke kan kjøre på denne telefonen, sier BombVault det før du begynner. Når du installerer en app på nytt og den fortsatt har data i en sikkerhetskopi, tilbyr et varsel å hente dem tilbake. Dette krever root.

Med root kan du også ta over enhets-ID-en til appene. Da starter telefonen på nytt én gang til slutt.

### Flytte til en ny telefon {#move}

Installer appen på den nye telefonen, og trykk på **Flytt fra en gammel telefon**. Sett inn SD-kortet eller minnepinnen, eller koble til stedet der sikkerhetskopien ligger. Skriv så inn de tolv ordene fra den gamle telefonen. BombVault viser hva det fant, og du tar med deg alt eller et utvalg, sammen med planene og innstillingene dine.

## Paring med QR-kode {#pairing}

1. Åpne **Innstillinger, Paring** på en hvilken som helst server i gruppen din, og velg **Vis frase**. De tolv ordene vises med en QR-kode ved siden av.
2. Åpne **Innstillinger, Instanser** i appen, og trykk på **Par instans**. Trykk på **Skann QR-kode**, og hold telefonen mot koden, eller lim inn eller tast inn ordene. Første gang du åpner skanneren, spør Android om kameraet.
3. Telefonen venter så i kortet **Venter på godkjenning** under **Innstillinger, Paring** på serverne i gruppen. Trykk **Godkjenn** på en av dem. Ordene alene slipper ingen ny enhet inn, se [Koble instanser sammen](offsite-recovery.md#pairing).

Telefonen blir med i gruppen som enda en instans og får alle serverne i den. Den leser via gruppen hva som kjører på hver server, uten pålogging, direkte hjemme og over relayet når du er borte. Hvordan selve gruppen fungerer, står under [Koble instanser sammen](offsite-recovery.md#pairing).

Appen blir med i gruppen via gruppens relay, også hjemme. Står relayet til instansene dine på **Selvhostet**, skanner du koden: Den inneholder adressen til relayet, og det gjør ikke de tolv ordene alene. Med **Denne instansen** følger telefonen instansene dine over til det relayet og bruker **ParleyPort** så lenge det er nede.

**Fjern paring** ved siden av en instans tar den bort fra telefonen. Når du fjerner den siste, forlater telefonen gruppen.

## Borte fra hjemmet {#away}

Appen prøver først en server på dens egen adresse. Svarer den ikke, for eksempel på mobilnettet, åpner appen i stedet grensesnittet til serveren via relayet til gruppen. En server i gruppen som appen ikke kjenner adressen til ennå, åpnes på samme måte. Svarer verken adressen eller relayet, viser fanen **Instanser** den som **Utilgjengelig**.

Via relayet når siden det en paret telefon når hjemme, som beskrevet nedenfor. Pålogging med passordet og lagring av filer fungerer bare på serverens egen adresse. Fremdriftslinjer oppdateres hvert andre sekund i stedet for fortløpende. Filene til grensesnittet blir liggende på telefonen etter det første besøket, så senere besøk laster raskere. En server eldre enn 10.0.0 åpnes bare på sin egen adresse.

Appen tar bare imot et svar hvis serveren har signert det med nøkkelen appen festet første gang den møtte serveren. Svarer serveren senere med en annen nøkkel, viser appen deg fingeravtrykket til den nye nøkkelen, og siden åpnes først når du stoler på den.

## Bytte instans {#switch}

Fanen **Instanser** viser én instans om gangen, med jobbene, de siste kjøringene og om den er **Tilkoblet** eller **Utilgjengelig**. Der kan du starte en jobb eller avbryte en som kjører. Har du flere instanser, trykker du på navnet øverst for å bytte.

Trykk på **Åpne hele grensesnittet**, så åpnes sidene til instansen i et vindu, direkte hjemme og ellers over relayet. Tilbakepilen ved siden av navnet på instansen lukker det.

## Pålogget på en paret telefon {#sign-in}

En telefon som er paret med gruppen din, åpner hver server i gruppen allerede pålogget. Før den laster en side, ber den serveren om en økt via gruppen, og en server gir bare ut en økt til et medlem som er en telefon.

En paret telefon får ikke alt et passord gir. Økten når en fast liste over det appen viser: oversikten, kjøringene og aktivitetsloggen, sikkerhetskopiene man kan se på, starte, kontrollere og gjenopprette, avvikene, oppdateringssjekken og Instanser-siden man kan se på, uten de mottatte repositoryene og henting-kildene til medlemmene. På sidene for sikkerhetskopier og elementer kan den også ta et element inn i tidsplanen eller ut av den, avslå det, gi en sikkerhetskopi en tagg, rydde bort gjenværende snapshots i et ZFS-tre og lete etter elementer i sikkerhetskopilageret. Å legge til et element hører fortsatt til nettgrensesnittet, fordi det nye elementet velges blant mappene på serveren. Mål, ZFS-servere og kommandoer kommer tilbake uten adresser, påloggingsdata og hemmeligheter.

En gjenoppretting som erstatter originalen, tar først en sikkerhetskopi av dagens tilstand: av en container, en VM, et mappesett, en hel Compose-stack med prosjektmappen sin, et flash-programtillegg (da tas sikkerhetskopi av flashminnet) og en databasedump som importeres i den kjørende databasen (da tas sikkerhetskopi av containeren). Mislykkes den sikkerhetskopien, blir ingenting erstattet. En gjenoppretting til en mappe og en databasedump som lagres i en mappe, havner i en ny mappe inne i gjenopprettingsmappen som er satt under **Innstillinger, Gjenoppretting**, og vinduet tilbyr ingen annen.

Under **Andre kilder** åpner **Fra en gammel sikkerhetskopimappe** repositoryet til en annen instans med nøkkelen eller gjenopprettingssettet. Et repository på nettverket åpnes med påloggingsdataene du skriver inn. De brukes bare for den økten og sendes aldri tilbake. En mappe på serveren åpnes bare innenfra gjenopprettingsmappen, og hvert element kommer tilbake som filer i en ny mappe der: en container eller en VM blir ikke gjenskapt fra telefonen. **Importer fra Appdata.Backup-programtillegget** og **Jobber fra Duplicati, Duplicacy eller Borg** trenger en pålogging på selve serveren, fordi de leser mapper hvor som helst på serveren eller oppretter mål og påloggingsdata.

Et avvik som er kvittert eller merket som forventet på telefonen, beholder de gamle sikkerhetskopiene det holder tilbake, til noen logger på med passordet og velger **Slutte å beholde gamle sikkerhetskopier** blant de lukkede funnene. Nøkler, gjenopprettingssettet, nøkkeldeponeringer, innstillinger og sletting av sikkerhetskopier hører til en pålogging på selve serveren, og alt annet svarer at det trenger den påloggingen. Via relayet gjelder den samme listen, også på en server uten passord.

Hver telefon gruppen har sluppet inn, logger seg på selv, og det finnes ingen bryter for det. En tilbakestilling av passordet logger ut alle telefoner, og telefonene logger seg deretter på igjen selv. For å holde én telefon ute fjerner du den på Instanser-siden.

## Sertifikater {#certificates}

Et selvsignert sertifikat blir klarert én gang ut fra SHA-256-fingeravtrykket. Appen spør første gang du åpner hele grensesnittet til serveren. Viser serveren senere et annet, advarer appen deg og åpner serveren først når du stoler på det nye sertifikatet.

## Telefonen på Instanser-siden {#instances}

Telefonen får sitt eget kort på Instanser-siden på hver server i gruppen, merket som Android-app og med navnet telefonen har i innstillingene til Android. Den har ikke noe poengkort, fordi telefonen holder sine egne sikkerhetskopier for seg selv. **Fjern** tar den bort fra siden og avslutter økten dens med en gang, det samme gjør det å slå av **Spør ut denne instansen** under **Overvåking** i detaljene. **Fjern** trekker også tilbake påloggingen telefonen fikk til mottaksserveren på denne serveren. Sikkerhetskopiene der blir værende, og når du slår på telefonen igjen, kan den logge på mottaksserveren fra oversikten sin. Slår du bare av en telefon, beholder den påloggingen. Telefonen kjenner fortsatt ordene, så den dukker opp igjen når appen åpnes, men slått av, og den får ingen økt før noen slår den på. For en mistet telefon fjerner du kortet på hver server, eller lar hver instans bruke **Forlat gruppen** og parer dem på nytt med nye ord. Når gruppen forlates, trekkes også påloggingene til mottaksserverne tilbake for alle telefonene i den.

En telefon som ble paret før 10.0.0, begynner å signere kallene sine ved første besøk etter oppdateringen, og hver server beholder den første nøkkelen den får for telefonen. Hvis noen andre som kjenner gruppens ord, kommer først mens telefonen er frakoblet, avviser den serveren telefonen fra da av, og appen kan ikke lenger åpne den over relayet. Slik løser du det: logg inn på den serveren i en nettleser, velg **Glem nøkkelen** på telefonens kort på Instanser-siden og deretter **Bekreft glemming**, og åpne appen igjen. Serveren tar telefonens egen nøkkel ved neste kall. Blir telefonen avvist igjen, har noen andre ordene: la hver instans bruke **Forlat gruppen** og par dem på nytt med nye ord, som for en mistet telefon.

## Noder {#nodes}

[Noder](nodes.md) styres i nettgrensesnittet. Økten til en paret telefon når ikke frem til dem, så appen viser ingen nodekort på siden Instanser, ikke noe kort **Noder** i oversikten og ingen nodeområder under **Sikkerhetskopier**, og **Vis frase** i vinduet **Legg til** svarer at det trengs en pålogging på selve serveren. Åpne serveren i en nettleser og logg på med passordet for å legge til en node, endre hvor sikkerhetskopiene dens går, eller gjenopprette et av elementene dens.

## Innstillinger {#settings}

Tannhjulet åpner innstillingene til appen. I tillegg til lagringssted, tidsplan, gjenopprettingsnøkkel, tilgang og instanser finner du der:

- **Utseende:** lyst eller mørkt, farger, hjørner, etiketter, animasjoner og mer. Utseendet gjelder bare denne telefonen og lar instansene dine være som de er. Meldinger du har lukket, får du også tilbake her.
- **Applås:** ber om skjermlåsen når du åpner appen, med fingeravtrykk eller ansikt hvis du vil, og igjen etter tiden du velger.
- **Feltet «Ta sikkerhetskopi nå»:** legger feltet i hurtiginnstillingene.
- **Sikkerhetskopi av innstillinger:** lagrer instansene dine og innstillingene til appen i en fil og henter dem tilbake. Med et passord er hele filen kryptert og kan inneholde påloggingene dine. Før noe blir erstattet, viser appen hva filen inneholder. Kortet **Automatiske sikkerhetskopier** lagrer en slik fil av seg selv med noen dagers mellomrom og beholder så mange du velger.
- **Info:** versjonen, **Nyheter**, komponentene og en **Feilrapport** du kan lagre som ZIP-fil når noe går galt. Den inneholder ikke noe passord, ingen nøkkel og ingen frase.

Appen snakker språket til telefonen din.

## Nedlastinger og opplastinger {#files}

Økten til en paret telefon lagrer én type fil: en databasedump havner i mappen Nedlastinger på telefonen når appen åpner serveren på dens egen adresse. For alt annet logger du først på med passordet på serverens egen adresse. Med en slik pålogging havner eksporter, gjenopprettingssett og flash-ZIP-filer i mappen Nedlastinger på telefonen, akkurat som fra en nettleser, og en import av innstillinger åpner filvelgeren på telefonen. Via relayet lagres ingen fil.

## På en berøringsskjerm {#touch}

Ingenting svever under en finger, så en kontroll dempes mens den holdes nede, og en knapp med en merkelogo lyser i merkefargen sin til fingeren slipper. Et langt trykk på en knapp teller som et sakte trykk og åpner ingen lenkemeny. Et trykk på en gråtonet knapp viser hvorfor den er gråtonet, til du trykker et annet sted.

## I en nettleser i stedet {#browser}

Chrome og Edge kan installere webgrensesnittet til BombVault som en app i et eget vindu, på en telefon som på en datamaskin. Ingenting bufres, så en oppdatering vises med en gang.

## Personvern {#privacy}

Appen har ingen kontoer, ingen reklame og ingen analyse. I bakgrunnen kjører den bare for å sikkerhetskopiere telefonen, hvis du har bedt om det. [Personvernerklæringen](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) viser hva den lagrer og hva den sender hvor.
