# Android-app

Android-appen kan to ting, og du kan bruge den ene eller begge. Den sikkerhedskopierer selve telefonen med dens apps og mapper, og den styrer BombVault-instanserne i din gruppe. Første gang du åbner den, spørger den, om du vil **Sikkerhedskopiér denne telefon**, **Styr en instans** eller begge dele. Det andet kan du tilføje senere i indstillingerne.

Fanerne nederst er **Oversigt**, **Sikkerhedskopi**, **Gendan**, **Historik** og **Instanser**. Oversigten viser den seneste og den næste sikkerhedskopi, hvordan dine instanser har det, og under **Her er der brug for dig** hvad der stadig mangler, for eksempel en gendannelsesnøgle, du ikke har skrevet ned endnu.

## Hent appen {#install}

- **Indstillinger, Apps:** Android-appens kort tilbyder APK'en til den udgivelse, din server kører, med en QR-kode, du kan scanne fra telefonen, og linker til opslaget på F-Droid.
- **APK:** hver udgivelse har `bombvault-android.apk` på sin udgivelsesside, og [dette link](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) henter altid det nyeste build. Den kræver Android 10 eller nyere, og Android spørger én gang, om den app, du åbner filen med, må installere apps.
- **Google Play:** [BombVault på Google Play](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). Den er signeret med samme nøgle som APK'en, så den ene kan installeres oven på den anden.
- **F-Droid:** [BombVault på F-Droid](https://f-droid.org/packages/bombvault.halleluja.design/). F-Droid bygger selv appen fra kildekoden og signerer den med sin egen nøgle, så en ny udgivelse når frem dertil et par dage senere. Vil du skifte mellem F-Droid-appen og APK'en, så afinstaller den anden først.

Par appen med servere på version 9.7.0 eller nyere. En server på en ældre version kan være i samme gruppe, men den viser telefonen som en almindelig instans.

## BombVault på telefonen {#phone}

BombVault kører på selve telefonen og har ikke brug for en server til det. Det kræver en telefon med 64-bit ARM. restic og rclone følger med appen, og hver sikkerhedskopi er krypteret.

Så længe BombVault kører, ser du en notifikation, som sørger for, at Android ikke lukker det. Efter en genstart af telefonen starter det igen af sig selv. Android spørger én gang, om appen må sende notifikationer.

### Lagringssted {#storage}

Du vælger det under **Indstillinger, Lagringssted**:

- **På denne telefon:** en mappe i telefonens lager, på et SD-kort eller på et USB-stik.
- **På netværket:** SMB, SFTP eller WebDAV.
- **I skyen:** Google Drive, OneDrive, Dropbox og andre med login i browseren, tjenester som MEGA og Proton Drive med dit login, andre med en API-nøgle eller et token fra din konto og Nextcloud, ownCloud, OpenCloud, OxiCloud eller Seafile på din egen server. Bruger din konto totrinslogin, kan du også indtaste koden til MEGA, Proton Drive, iCloud Drive og Internxt.
- **Objektlager:** Amazon S3, Backblaze B2, Azure Blob Storage, OpenStack Swift og mange flere, med **Egen S3** til enhver anden tjeneste, der fungerer som S3.

BombVault prøver forbindelsen, før det gemmer noget, så en forkert adresse eller adgangskode opdages med det samme. Når pladsen bliver trang, siger oversigten til, og **Skab plads** viser de sikkerhedskopier, du kan slette. Beskyttede sikkerhedskopier og den nyeste bliver altid.

### Apps, mapper og planer {#plans}

Under **Sikkerhedskopi** vælger du apps og mapper, og hvad der ellers skal med fra telefonen: de gemte wi-fi-netværk, sms'er, opkaldslisten og kontakterne. Hovedplanen sikkerhedskopierer alt efter den tidsplan, du vælger. Hvis du vil, venter den på wi-fi, på opladeren eller på nok batteri. Du kan tilføje dine egne planer for apps, mapper eller telefonen og en plan, der sletter sikkerhedskopier af apps, du fjernede for længe siden. Feltet **Sikkerhedskopiér nu** i kvikmenuen starter en sikkerhedskopi, uden at du åbner appen.

Med root kommer hver apps tilladelser også med. Tryk på en app på listen, hvis dens tilladelser skal blive ude. Apps, der fulgte med telefonen, sikkerhedskopieres ikke. BombVault udelader også sig selv, dens indstillinger kommer helt af sig selv med i sikkerhedskopien.

Sms'er, opkaldslisten og kontakter kræver også root, fordi appen ikke beder Android om nogen af de tilladelser. Modtagne og sendte sms'er sikkerhedskopieres, men billeder og andre vedhæftninger gør ikke. Kontakter, der hører til en konto, for eksempel Google, kommer tilbage med dens synkronisering, så BombVault tager kun dem med, der alene ligger på telefonen. Kontaktgrupper kommer ikke med.

De sidste tre sikkerhedskopier af hver app og alle sikkerhedskopier af en mappe beholdes, indtil du vælger dit eget antal i planen. Under **Historik** kan du skrive en note på en sikkerhedskopi og beskytte den. En beskyttet sikkerhedskopi bliver, uanset hvad antallet siger.

Når en sikkerhedskopi mislykkes eller er overskredet, giver BombVault dig besked med en notifikation. Du kan slå hver slags notifikation fra i appens indstillinger under Udseende. Hvis dine sikkerhedskopier ligger på et USB-stik eller et kort, der ikke er sat i, venter en planlagt sikkerhedskopi og starter inden for et minut, når du sætter det i.

Med root stopper BombVault en app, mens den læser dens data, så intet ændrer sig undervejs. På Android 13 og nyere beholder appen sine alarmer og planlagte opgaver. På ældre versioner holder Android dem tilbage, indtil du åbner appen igen, så åbn din beskedapp og dit vækkeur én gang efter en sikkerhedskopi dér.

### Adgang {#access}

**Indstillinger, Adgang** viser, hvad BombVault må på telefonen:

- **Alle filer:** uden den kan BombVault ikke se dine mapper. Android åbner siden, hvor du giver adgangen.
- **Root:** Android lader ingen app læse en andens data, så uden root er det kun selve appsene, der sikkerhedskopieres. Med root kommer deres indstillinger, konti og gemte spil med, og det samme gør wi-fi-netværkene, sms'erne, opkaldslisten og kontakterne. Din root-manager spørger dig én gang, og du kan slå root fra igen på samme side. Nogle root-managere, for eksempel APatch og KernelSU, spørger ikke. Tillad først BombVault i deres appliste.
- **Shizuku:** installerer gendannede apps uden root og uden at spørge dig for hver enkelt. Du starter det selv efter hver genstart af telefonen. Appen viser de udgaver, du kan vælge imellem, og åbner den, du vælger. [Shizuku](https://shizuku.rikka.app/download/) selv fik sin seneste udgivelse i maj 2025. Forks, der stadig vedligeholdes, for eksempel [Shizuku-Next](https://github.com/rushiranpise/Shizuku-Next) og [den fra HSSkyBoy](https://github.com/HSSkyBoy/Shizuku), virker også og passer bedre til nyere Android-versioner.
- **Batterioptimering:** slå den fra for BombVault, ellers kan Android stoppe en sikkerhedskopi om natten.
- **Telefonens baggrundsregler:** telefoner fra Xiaomi, OnePlus, OPPO, vivo, Huawei, Samsung og Asus har deres egne regler for apps i baggrunden. Knappen fører dig derhen. Tillad BombVault, ellers starter en planlagt sikkerhedskopi måske ikke.

### Gendannelsesnøgle {#key}

Nøglen er tolv ord. Skriv dem på papir under **Indstillinger, Gendannelsesnøgle**, og gem sedlen et sikkert sted. Uden dem kan ingen åbne sikkerhedskopien, når telefonen er væk, heller ikke du. Før appen sætter flueben ved det, beder den dig om tre af ordene.

### Gendannelse {#restore}

Under **Gendan** vælger du en sikkerhedskopi og henter alt tilbage, alle apps, alle mapper eller enkelte ting. Du bestemmer, hvilke dele af en app der kommer tilbage, og om de skal til det oprindelige sted eller i en mappe, du vælger. Uden root spørger Android dig om hver app, det installerer, medmindre Shizuku kører.

En apps data kommer tilbage, præcis som de blev sikkerhedskopieret, og det, appen har gemt siden da, er væk. Filer i appens delte mapper, for eksempel billederne fra en beskedapp, bliver. Wi-fi-netværk kommer tilbage på Android 11 og nyere. Sms'er, opkald og kontakter føjes til det, der er på telefonen, og intet dukker op to gange.

Hvis en app ikke kan køre på denne telefon, siger BombVault det, før du går i gang. Når du geninstallerer en app, der stadig har data i en sikkerhedskopi, tilbyder en notifikation at hente dem tilbage. Det kræver root.

Med root kan du også overtage appsenes enheds-id. Telefonen genstarter så én gang til sidst.

### Flytning til en ny telefon {#move}

Installer appen på den nye telefon, og tryk på **Flyt fra en gammel telefon**. Sæt SD-kortet eller USB-stikket i, eller opret forbindelse til det sted, hvor sikkerhedskopien ligger. Indtast så de tolv ord fra den gamle telefon. BombVault viser, hvad det fandt, og du tager det hele eller et udvalg med over sammen med dine planer og indstillinger.

## Parring via QR-kode {#pairing}

1. Åbn **Indstillinger, Parring** på en vilkårlig server i din gruppe, og vælg **Vis sætning**. De tolv ord vises med en QR-kode ved siden af.
2. Åbn **Indstillinger, Instanser** i appen, og tryk på **Par instans**. Tryk på **Scan QR-kode**, og ret telefonen mod koden, eller indsæt eller skriv ordene. Første gang du åbner scanneren, spørger Android om kameraet.
3. Telefonen venter derefter i kortet **Venter på godkendelse** under **Indstillinger, Parring** på gruppens servere. Tryk på **Godkend** på en af dem. Ordene alene lukker ingen ny enhed ind, se [Parring af instanser](offsite-recovery.md#pairing).

Telefonen går med i gruppen som endnu en instans og får alle serverne i den. Den læser via gruppen, hvad der kører på hver server, uden login, direkte når du er hjemme og over relayet, når du er ude. Hvordan selve gruppen fungerer, er beskrevet under [Parring af instanser](offsite-recovery.md#pairing).

Appen går med i gruppen via gruppens relay, også hjemme. Står relayet i dine instanser på **Selvhostet**, så scan koden: Den indeholder relayets adresse, og det gør de tolv ord alene ikke. Med **Denne instans** følger telefonen dine instanser over på det relay og bruger **ParleyPort**, så længe det er nede.

**Fjern parring** ved siden af en instans tager den af telefonen. Fjerner du den sidste, forlader telefonen gruppen.

## Væk hjemmefra {#away}

Appen prøver først en server på dens egen adresse. Svarer den ikke, for eksempel på mobilnettet, åbner appen i stedet serverens grænseflade via gruppens relay. En server i gruppen, hvis adresse appen endnu ikke kender, åbnes på samme måde. Svarer hverken adressen eller relayet, viser fanen **Instanser** den som **Utilgængelig**.

Via relayet når siden det, som en parret telefon når derhjemme, som beskrevet nedenfor. Login med adgangskoden og lagring af filer virker kun på serverens egen adresse. Fremdriftslinjer opdateres hvert andet sekund i stedet for løbende. Grænsefladens filer bliver på telefonen efter det første besøg, så senere besøg indlæses hurtigere. En server ældre end 10.0.0 åbner kun på sin egen adresse.

Appen tager kun imod et svar, hvis serveren har signeret det med den nøgle, appen fastlåste, første gang den mødte serveren. Svarer serveren senere med en anden nøgle, viser appen dig den nye nøgles fingeraftryk, og siden åbner først, når du stoler på den.

## Skift af instans {#switch}

Fanen **Instanser** viser én instans ad gangen med dens job, de seneste kørsler, og om den er **Forbundet** eller **Utilgængelig**. Du kan starte et job der eller annullere et, der kører. Har du flere instanser, trykker du på navnet øverst for at skifte.

Tryk på **Åbn hele brugerfladen**, så åbner instansens egne sider i et vindue, direkte når du er hjemme og ellers over relayet. Pilen tilbage ved siden af instansens navn lukker det.

## Logget ind på en parret telefon {#sign-in}

En telefon, der er parret med din gruppe, åbner hver af gruppens servere allerede logget ind. Før den indlæser en side, beder den serveren om en session via gruppen, og en server udleverer kun en session til et medlem, der er en telefon.

En parret telefon får ikke alt, hvad en adgangskode giver. Dens session når en fast liste over det, appen viser: oversigten, kørslerne og aktivitetsloggen, sikkerhedskopierne til at se på, starte, kontrollere og gendanne, anomalierne, søgningen efter opdateringer og siden Instanser til at se på, uden medlemmernes modtagne repositories og hentekilder. På siderne for sikkerhedskopier og poster kan den også tage en post ind i tidsplanen eller ud af den, afvise den, give en sikkerhedskopi et tag, rydde efterladte snapshots op i et ZFS-træ og lede efter poster i sikkerhedskopilageret. At tilføje en post kræver fortsat webgrænsefladen, fordi den nye post vælges blandt serverens mapper. Destinationer, ZFS-servere og kommandoer kommer tilbage uden deres adresser, loginoplysninger og hemmeligheder.

En gendannelse, der erstatter originalen, tager først en sikkerhedskopi af den aktuelle tilstand: af en container, en VM, et mappesæt, en hel Compose-stack med dens projektmappe, et flash-plugin (så sikkerhedskopieres flashdrevet) og et databasedump, der importeres i den kørende database (så sikkerhedskopieres containeren). Mislykkes den sikkerhedskopi, erstattes intet. En gendannelse til en mappe og et databasedump, der gemmes i en mappe, havner i en ny mappe inde i den mappe til gendannelser, der er sat under **Indstillinger, Gendannelse**, og vinduet tilbyder ingen anden.

Under **Andre kilder** åbner **Fra en gammel sikkerhedskopimappe** en anden instans' repository med dens nøgle eller gendannelseskit. Et repository på netværket åbner med de loginoplysninger, du indtaster. De bruges kun til den session og sendes aldrig tilbage. En mappe på serveren åbner kun inde fra gendannelsesmappen, og hver post kommer tilbage som filer i en ny mappe der: en container eller en VM genskabes ikke fra telefonen. **Importér fra Appdata.Backup-pluginnet** og **Job fra Duplicati, Duplicacy eller Borg** kræver en login på selve serveren, fordi de læser mapper hvor som helst på serveren eller opretter destinationer og loginoplysninger.

En anomali, der er kvitteret eller markeret som forventet på telefonen, beholder de gamle sikkerhedskopier, den holder tilbage, indtil nogen logger ind med adgangskoden og vælger **Stop med at beholde gamle sikkerhedskopier** blandt de lukkede fund. Nøgler, gendannelseskittet, nøgledeponeringer, indstillinger og sletning af sikkerhedskopier kræver fortsat en login på selve serveren, og alt andet svarer, at det kræver denne login. Via relayet gælder den samme liste, også på en server uden adgangskode.

Hver telefon, gruppen har lukket ind, logger selv ind, og der er ingen kontakt til det. En nulstilling af adgangskoden logger alle telefoner ud, og telefonerne logger selv ind igen. Vil du holde én telefon ude, så fjern den på Instanser-siden.

## Certifikater {#certificates}

Et selvsigneret certifikat bliver stolet på én gang ud fra sit SHA-256-fingeraftryk. Appen spørger, første gang du åbner serverens fulde grænseflade. Viser serveren senere et andet, advarer appen dig og åbner den først, når du stoler på det nye certifikat.

## Telefonen på Instanser-siden {#instances}

Telefonen får sit eget kort på Instanser-siden på hver server i gruppen, markeret som Android-app og med det navn, telefonen har i Androids indstillinger. Den har intet scorekort, fordi telefonen holder sine egne sikkerhedskopier for sig selv. **Fjern** tager den af siden og afslutter straks dens session, ligesom når du slår **Forespørg denne instans** fra under **Overvågning** i dens detaljer. **Fjern** tilbagekalder også det login, telefonen fik til denne servers modtageserver. Dens sikkerhedskopier der bliver, og når du slår telefonen til igen, kan den logge ind på modtageserveren fra sin oversigt. Slår du en telefon fra, beholder den sit login. Telefonen kender stadig ordene, så den dukker op igen, når dens app åbner, men slået fra, og den får ingen session, før nogen slår den til. For en mistet telefon fjerner du dens kort på hver server, eller du lader hver instans forlade gruppen med **Forlad gruppen** og parrer dem igen med nye ord. Når gruppen forlades, tilbagekaldes også alle dens telefoners login til modtageserverne.

En telefon, der blev parret før 10.0.0, begynder at signere sine kald ved det første besøg efter opdateringen, og hver server beholder den første nøgle, den får til telefonen. Hvis en anden, der kender gruppens ord, kommer først, mens telefonen er offline, afviser den server telefonen fra da af, og appen kan ikke længere åbne den over relayet. Sådan løser du det: log ind på den server i en browser, vælg **Glem nøglen** på telefonens kort på Instanser-siden og derefter **Bekræft at glemme**, og åbn appen igen. Serveren tager telefonens egen nøgle ved næste kald. Bliver telefonen afvist igen, har en anden ordene: lad hver instans **Forlad gruppen** og par dem igen med nye ord, som ved en mistet telefon.

## Noder {#nodes}

[Noder](nodes.md) passes i webgrænsefladen. En parret telefons session når ikke frem til dem, så appen viser ingen nodekort på siden Instanser, intet **Noder**-kort i oversigten og ingen nodeområder under **Sikkerhedskopier**, og **Vis sætning** i vinduet **Tilføj** svarer, at det kræver et login på selve serveren. Åbn serveren i en browser, og log ind med adgangskoden for at tilføje en node, ændre, hvor dens sikkerhedskopier går hen, eller gendanne en af dens poster.

## Indstillinger {#settings}

Tandhjulet åbner appens indstillinger. Ud over lagersted, tidsplan, gendannelsesnøgle, adgang og instanser finder du der:

- **Udseende:** lyst eller mørkt, farver, hjørner, etiketter, animationer og mere. Udseendet gælder kun denne telefon og lader dine instanser være. Lukkede meddelelser får du også tilbage her.
- **Applås:** beder om din skærmlås, når du åbner appen, med fingeraftryk eller ansigt hvis du vil, og igen efter den tid, du vælger.
- **Feltet „Sikkerhedskopiér nu“:** lægger feltet i kvikmenuen.
- **Sikkerhedskopi af indstillinger:** gemmer dine instanser og appens indstillinger i en fil og henter dem tilbage. Med en adgangskode er hele filen krypteret og kan indeholde dine login. Før noget erstattes, viser appen, hvad filen indeholder. Kortet **Automatiske sikkerhedskopier** gemmer selv sådan en fil med nogle dages mellemrum og beholder så mange, som du vælger.
- **Info:** versionen, **Nyheder**, komponenterne og en **Fejlrapport** til at gemme som ZIP-fil, når noget går galt. Den indeholder ingen adgangskode, ingen nøgle og ingen sætning.

Appen taler din telefons sprog.

## Downloads og uploads {#files}

En parret telefons session gemmer én slags fil: et databasedump havner i telefonens mappe Downloads, når appen åbner serveren på dens egen adresse. Til alt andet skal du først logge ind med adgangskoden på serverens egen adresse. Med et sådant login havner eksporter, gendannelseskit og flash-ZIP'er i telefonens mappe Downloads, ligesom fra en browser, og en import af indstillinger åbner telefonens filvælger. Via relayet gemmes ingen fil.

## På en touchskærm {#touch}

Intet svæver under en finger, så en kontrol dæmpes, mens den holdes nede, og en knap med et brandlogo lyser i sin brandfarve, indtil fingeren slipper. Et langt tryk på en knap tæller som et langsomt tryk og åbner ingen linkmenu. Et tryk på en gråtonet knap viser, hvorfor den er gråtonet, indtil du trykker et andet sted.

## I en browser i stedet {#browser}

Chrome og Edge kan installere BombVaults webgrænseflade som en app i sit eget vindue, på en telefon som på en computer. Intet gemmes i cache, så en opdatering vises med det samme.

## Privatliv {#privacy}

Appen har ingen konti, ingen reklamer og ingen analyse. I baggrunden kører den kun for at sikkerhedskopiere telefonen, hvis du har bedt om det. Dens [privatlivspolitik](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) beskriver, hvad den gemmer, og hvad den sender hvorhen.
