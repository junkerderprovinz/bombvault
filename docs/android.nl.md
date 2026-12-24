# Android-app

De Android-app doet twee dingen, en je kunt er één van gebruiken of allebei. Hij maakt een back-up van de telefoon zelf, met de apps en mappen, en hij bedient de BombVault-instanties van je groep. Als je hem voor het eerst opent, vraagt hij of je **Deze telefoon back-uppen**, **Een instantie bedienen** of allebei wilt. Het andere kun je later in de instellingen toevoegen.

Onderaan staan de tabbladen **Overzicht**, **Back-up**, **Herstellen**, **Geschiedenis** en **Instanties**. Het overzicht toont de laatste en de volgende back-up, hoe het met je instanties gaat en onder **Hier ben jij nodig** wat er nog open staat, zoals een herstelsleutel die je nog niet hebt opgeschreven.

## De app downloaden {#install}

- **Instellingen, Apps:** de kaart van de Android-app biedt de APK aan voor de release die je server draait, met een QR-code om vanaf de telefoon te scannen, en linkt naar de vermelding op F-Droid.
- **APK:** elke release heeft `bombvault-android.apk` op de releasepagina, en [deze link](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) downloadt altijd de nieuwste build. De app heeft Android 10 of nieuwer nodig, en Android vraagt één keer of de app waarmee je het bestand opent apps mag installeren.
- **Google Play:** [BombVault op Google Play](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). Hij is ondertekend met dezelfde sleutel als de APK, dus de een installeert over de ander heen.
- **F-Droid:** [BombVault op F-Droid](https://f-droid.org/packages/bombvault.halleluja.design/). F-Droid bouwt de app zelf uit de broncode en ondertekent hem met een eigen sleutel, dus een nieuwe release komt daar een paar dagen later aan. Wil je wisselen tussen de F-Droid-app en de APK, verwijder dan eerst de andere.

Koppel de app met servers op versie 9.7.0 of nieuwer. Een server op een oudere versie kan in dezelfde groep zitten, maar toont de telefoon als een gewone instantie.

## BombVault op de telefoon {#phone}

BombVault draait op de telefoon zelf en heeft daar geen server voor nodig. Je hebt een telefoon met 64-bits ARM nodig. restic en rclone zitten in de app, en elke back-up is versleuteld.

Zolang BombVault draait, zie je een melding die ervoor zorgt dat Android het niet afsluit. Na een herstart van de telefoon start het vanzelf weer. Android vraagt één keer of de app meldingen mag sturen.

### Opslaglocatie {#storage}

Je kiest hem onder **Instellingen, Opslaglocatie**:

- **Op deze telefoon:** een map in de opslag van de telefoon, op een SD-kaart of op een USB-stick.
- **In het netwerk:** SMB, SFTP of WebDAV.
- **In de cloud:** Google Drive, OneDrive, Dropbox en andere met aanmelden in de browser, diensten zoals MEGA en Proton Drive met je inloggegevens, andere met een API-sleutel of token uit je account, en Nextcloud, ownCloud, OpenCloud, OxiCloud of Seafile op je eigen server. Gebruikt je account tweestapsverificatie, dan kun je bij MEGA, Proton Drive, iCloud Drive en Internxt ook de code invoeren.
- **Objectopslag:** Amazon S3, Backblaze B2, Azure Blob Storage, OpenStack Swift en nog veel meer, met **Eigen S3** voor elke andere dienst die werkt zoals S3.

BombVault probeert de verbinding voordat het iets opslaat, dus een verkeerd adres of wachtwoord valt meteen op. Raakt de ruimte vol, dan zegt het overzicht dat, en **Ruimte maken** laat zien welke back-ups je kunt verwijderen. Beveiligde back-ups en de nieuwste blijven altijd staan.

### Apps, mappen en plannen {#plans}

Onder **Back-up** kies je de apps en mappen, en wat er verder van de telefoon meegaat: de opgeslagen wifi-netwerken, sms'jes, het oproeplogboek en de contacten. Het hoofdplan maakt van alles een back-up volgens het schema dat je instelt. Als je wilt, wacht het op wifi, op de oplader of op genoeg batterij. Je kunt eigen plannen toevoegen voor apps, mappen of de telefoon, en een plan dat back-ups wist van apps die je allang hebt verwijderd. De tegel **Nu back-uppen** in de snelle instellingen start een back-up zonder dat je de app opent.

Met root gaan ook de machtigingen van elke app mee. Tik op een app in de lijst als je de machtigingen ervan wilt weglaten. Apps die al op de telefoon stonden, gaan niet mee. BombVault slaat ook zichzelf over, de instellingen ervan gaan vanzelf mee in de back-up.

Voor sms'jes, het oproeplogboek en contacten is ook root nodig, omdat de app Android om geen van deze machtigingen vraagt. Van ontvangen en verzonden sms'jes wordt een back-up gemaakt, van afbeeldingen en andere bijlagen niet. Contacten die bij een account horen, zoals Google, komen terug met de synchronisatie daarvan, dus BombVault neemt alleen de contacten mee die uitsluitend op de telefoon staan. Contactgroepen gaan niet mee.

De laatste drie back-ups van elke app en alle back-ups van een map blijven bewaard tot je in het plan een eigen aantal kiest. Onder **Geschiedenis** kun je een notitie bij een back-up schrijven en hem beveiligen. Een beveiligde back-up blijft, wat het aantal ook zegt.

Als een back-up mislukt of te laat is, laat BombVault je dat weten met een melding. Elke soort melding kun je uitzetten in de instellingen van de app, onder Uiterlijk. Gaan je back-ups naar een stick of kaart die er niet in zit, dan wacht een geplande back-up en start hij binnen een minuut nadat je hem insteekt.

Met root stopt BombVault een app terwijl het de gegevens ervan leest, zodat er halverwege niets verandert. Op Android 13 en nieuwer houdt de app zijn wekkers en geplande taken. Op oudere versies houdt Android ze tegen tot je de app weer opent, dus open daar na een back-up één keer je berichtenapp en je wekker.

### Toegang {#access}

**Instellingen, Toegang** laat zien wat BombVault op de telefoon mag:

- **Alle bestanden:** zonder deze toegang ziet BombVault je mappen niet. Android opent de pagina waar je die geeft.
- **Root:** Android laat geen enkele app de gegevens van een andere lezen, dus zonder root gaan alleen de apps zelf mee in de back-up. Met root komen hun instellingen, accounts en opgeslagen spellen erbij, en ook de wifi-netwerken, sms'jes, het oproeplogboek en de contacten. Je rootmanager vraagt het je één keer, en op dezelfde pagina zet je root weer uit. Sommige rootmanagers, zoals APatch en KernelSU, vragen niets. Sta BombVault dan eerst toe in hun applijst.
- **Shizuku:** installeert teruggezette apps zonder root en zonder het je per app te vragen. Na elke herstart van de telefoon start je het zelf. De app toont de edities waaruit je kunt kiezen en opent de editie die je kiest. [Shizuku](https://shizuku.rikka.app/download/) zelf kreeg zijn laatste release in mei 2025. Forks die nog worden onderhouden, zoals [Shizuku-Next](https://github.com/rushiranpise/Shizuku-Next) en [die van HSSkyBoy](https://github.com/HSSkyBoy/Shizuku), werken ook en passen beter bij nieuwere Android-versies.
- **Accu-optimalisatie:** zet dit uit voor BombVault, anders stopt Android 's nachts misschien een back-up.
- **Achtergrondregels van de telefoon:** telefoons van Xiaomi, OnePlus, OPPO, vivo, Huawei, Samsung en Asus hebben eigen regels voor apps op de achtergrond. De knop brengt je erheen. Sta BombVault toe, anders start een geplande back-up misschien niet.

### Herstelsleutel {#key}

De sleutel bestaat uit twaalf woorden. Schrijf ze onder **Instellingen, Herstelsleutel** op papier en bewaar het briefje goed. Zonder die woorden kan niemand de back-up openen als de telefoon weg is, ook jij niet. Voordat de app dit afvinkt, vraagt hij je om drie van de woorden.

### Terugzetten {#restore}

Onder **Herstellen** kies je een back-up en haal je alles terug, alle apps, alle mappen of losse onderdelen. Jij bepaalt welke delen van een app terugkomen en of ze naar de oorspronkelijke plek gaan of naar een map die je kiest. Zonder root vraagt Android het je bij elke app die het installeert, tenzij Shizuku draait.

De gegevens van een app komen precies zo terug als ze in de back-up staan, en wat de app sindsdien heeft opgeslagen is weg. Bestanden in de gedeelde mappen van een app, zoals de afbeeldingen van een berichtenapp, blijven. Wifi-netwerken komen terug op Android 11 en nieuwer. Sms'jes, oproepen en contacten worden toegevoegd aan wat er op de telefoon staat, en niets verschijnt dubbel.

Als een app niet op deze telefoon werkt, zegt BombVault dat voordat je begint. Installeer je een app opnieuw waarvan nog gegevens in een back-up zitten, dan biedt een melding aan ze terug te halen. Hiervoor is root nodig.

Met root kun je ook de apparaat-ID van de apps overnemen. De telefoon start dan aan het eind één keer opnieuw.

### Overstappen op een nieuwe telefoon {#move}

Installeer de app op de nieuwe telefoon en tik op **Overzetten van een oude telefoon**. Plaats de SD-kaart of USB-stick, of maak verbinding met de plek waar de back-up staat. Voer daarna de twaalf woorden van de oude telefoon in. BombVault laat zien wat het heeft gevonden, en je neemt alles of een selectie over, samen met je plannen en instellingen.

## Koppelen via QR-code {#pairing}

1. Open op een willekeurige server van je groep **Instellingen, Koppeling** en kies **Frase tonen**. De twaalf woorden verschijnen met een QR-code ernaast.
2. Open in de app **Instellingen, Instanties** en tik op **Instantie koppelen**. Tik op **QR-code scannen** en richt de telefoon op de code, of plak of typ de woorden. De eerste keer dat je de scanner opent, vraagt Android om de camera.
3. De telefoon wacht daarna in de kaart **Wacht op goedkeuring** onder **Instellingen, Koppeling** op de servers van de groep. Druk op een ervan op **Goedkeuren**. De woorden alleen laten geen nieuw apparaat binnen, zie [Instanties koppelen](offsite-recovery.md#pairing).

De telefoon treedt tot de groep toe als een extra instantie en krijgt alle servers die erin zitten. Hij leest via de groep zonder aanmelden wat er op elke server draait, thuis rechtstreeks en onderweg via de relay. Hoe de groep zelf werkt, staat bij [Instanties koppelen](offsite-recovery.md#pairing).

De app treedt via de relay van de groep toe, ook thuis. Staat de relay van je instanties op **Zelf gehost**, scan dan de code: daar zit het adres van de relay in, in de twaalf woorden alleen niet. Met **Deze instantie** volgt de telefoon je instanties naar die relay en gebruikt hij **ParleyPort** zolang die relay niet werkt.

**Ontkoppelen** naast een instantie haalt die van de telefoon. Haal je de laatste weg, dan verlaat de telefoon de groep.

## Onderweg {#away}

De app probeert een server eerst op zijn eigen adres. Antwoordt dat niet, bijvoorbeeld op het mobiele netwerk, dan opent hij de interface van de server via de relay van de groep. Een server van de groep waarvan de app het adres nog niet kent, opent op dezelfde manier. Antwoorden noch het adres noch de relay, dan staat de server op het tabblad **Instanties** als **Onbereikbaar**.

Via de relay bereikt de pagina wat een gekoppelde telefoon thuis bereikt, zoals hieronder beschreven. Aanmelden met het wachtwoord en bestanden opslaan werken alleen op het eigen adres van de server. Voortgangsbalken worden elke twee seconden bijgewerkt in plaats van doorlopend. De bestanden van de interface blijven na het eerste bezoek op de telefoon, dus latere bezoeken laden sneller. Een server ouder dan 10.0.0 opent alleen op zijn eigen adres.

De app neemt een antwoord alleen aan als de server het heeft ondertekend met de sleutel die de app vastzette toen hij die server voor het eerst tegenkwam. Antwoordt de server later met een andere sleutel, dan toont de app je de vingerafdruk van de nieuwe sleutel en opent de pagina pas nadat je die vertrouwt.

## Van instantie wisselen {#switch}

Het tabblad **Instanties** toont één instantie tegelijk, met de taken, de laatste runs en of ze **Verbonden** of **Onbereikbaar** is. Je kunt er een taak starten of een lopende annuleren. Heb je meer instanties, tik dan bovenaan op de naam om te wisselen.

Tik op **Volledige interface openen** en de pagina's van de instantie openen in een venster, thuis rechtstreeks en anders via de relay. De pijl terug naast de naam van de instantie sluit het.

## Aangemeld op een gekoppelde telefoon {#sign-in}

Een telefoon die met je groep is gekoppeld, opent elke server van die groep al aangemeld. Voordat hij een pagina laadt, vraagt hij die server via de groep om een sessie, en een server geeft er alleen een aan een lid dat een telefoon is.

Een gekoppelde telefoon krijgt niet alles wat een wachtwoord geeft. Zijn sessie bereikt een vaste lijst van wat de app toont: het overzicht, de runs en het activiteitenlogboek, de back-ups om te bekijken, te starten, te controleren en te herstellen, de anomalieën, de controle op updates en de pagina Instanties om te bekijken, zonder de ontvangen repository's en ophaalbronnen van de leden. Op de pagina's van back-ups en items kan hij ook een item in het schema opnemen of eruit halen, het afwijzen, een back-up een tag geven, overgebleven snapshots van een ZFS-boom opruimen en in de back-upopslag naar items zoeken. Een item toevoegen blijft bij de webinterface, omdat het nieuwe item uit de mappen van de server wordt gekozen. Bestemmingen, ZFS-servers en commando's komen terug zonder hun adressen, inloggegevens en geheimen.

Een herstel dat het origineel vervangt, maakt eerst een back-up van de huidige staat: van een container, een VM, een mappenset, een hele Compose-stack met zijn projectmap, een flash-plug-in (dan wordt de flash geback-upt) en een databasedump die in de live database wordt geïmporteerd (dan wordt de container geback-upt). Mislukt die back-up, dan wordt er niets vervangen. Een herstel naar een map en een databasedump die in een map wordt opgeslagen, gaan naar een nieuwe map binnen de herstelmap die onder **Instellingen, Herstel** is ingesteld, en het venster biedt geen andere aan.

Onder **Andere bronnen** opent **Uit een oude back-upmap** de repository van een andere instantie met haar sleutel of herstelkit. Een repository op het netwerk opent met de inloggegevens die je invoert. Die gelden alleen voor die sessie en worden nooit teruggestuurd. Een map op de server opent alleen vanuit de herstelmap, en elk item komt daar terug als bestanden in een nieuwe map: een container of VM wordt niet vanaf de telefoon opnieuw aangemaakt. **Importeren uit de Appdata.Backup-plug-in** en **Taken uit Duplicati, Duplicacy of Borg** vragen een aanmelding op de server zelf, omdat ze mappen overal op de server lezen of bestemmingen en inloggegevens aanmaken.

Een anomalie die op de telefoon is bevestigd of als verwacht gemarkeerd, houdt de oude back-ups vast totdat iemand zich met het wachtwoord aanmeldt en bij de gesloten bevindingen **Oude back-ups niet langer bewaren** kiest. Sleutels, de herstelkit, bewaarkopieën van de sleutel, instellingen en het verwijderen van back-ups blijven bij een aanmelding op de server zelf, en al het andere antwoordt dat het die aanmelding nodig heeft. Via de relay geldt dezelfde lijst, ook op een server zonder wachtwoord.

Elke telefoon die de groep heeft binnengelaten, meldt zich zelf aan, en daar is geen schakelaar voor. Een wachtwoordreset meldt alle telefoons af, en de telefoons melden zich daarna zelf weer aan. Om één telefoon buiten te houden, verwijder je hem op de Instanties-pagina.

## Certificaten {#certificates}

Een zelfondertekend certificaat wordt één keer vertrouwd op basis van de SHA-256-vingerafdruk. De app vraagt erom als je de volledige interface van de server voor het eerst opent. Toont de server later een ander certificaat, dan waarschuwt de app je en opent hij de server pas nadat je het nieuwe certificaat vertrouwt.

## De telefoon op de Instanties-pagina {#instances}

De telefoon krijgt een eigen kaart op de Instanties-pagina van elke server in de groep, gemarkeerd als Android-app en met de naam die de telefoon in de instellingen van Android heeft. Hij heeft geen scorecard, omdat de telefoon zijn eigen back-ups voor zichzelf houdt. **Verwijderen** haalt hem van de pagina en beëindigt meteen zijn sessie, net als het uitzetten van **Deze instantie bevragen** onder **Bewaking** in de details. **Verwijderen** trekt ook de aanmelding in die de telefoon voor de ontvangserver van deze server heeft gekregen. Zijn back-ups daar blijven staan, en zodra je de telefoon weer inschakelt, kan hij zich vanuit zijn overzicht bij de ontvangserver aanmelden. Schakel je een telefoon alleen uit, dan houdt hij die aanmelding. De telefoon kent de woorden nog, dus hij duikt weer op als zijn app opent, maar uitgeschakeld, en hij krijgt geen sessie tot iemand hem inschakelt. Verwijder voor een verloren telefoon zijn kaart op elke server, of laat elke instantie **Groep verlaten** en koppel ze opnieuw met nieuwe woorden. Het verlaten van de groep trekt ook de aanmeldingen van al haar telefoons bij de ontvangservers in.

Een telefoon die voor 10.0.0 is gekoppeld, gaat zijn aanroepen ondertekenen bij het eerste bezoek na de update, en elke server bewaart de eerste sleutel die hij voor de telefoon krijgt. Als iemand anders die de woorden van de groep kent er eerder bij is terwijl de telefoon offline is, wijst die server de telefoon vanaf dat moment af, en kan de app hem niet meer openen via de relay. Los dit op door in een browser in te loggen op die server, op de kaart van de telefoon op de Instanties-pagina **Sleutel vergeten** te kiezen en daarna **Vergeten bevestigen**, en de app opnieuw te openen. De server neemt bij de volgende aanroep de eigen sleutel van de telefoon over. Wordt de telefoon opnieuw afgewezen, dan heeft iemand anders de woorden. Laat dan elke instantie **Groep verlaten** en koppel ze opnieuw met nieuwe woorden, net als bij een verloren telefoon.

## Nodes {#nodes}

[Nodes](nodes.md) beheer je in de webinterface. De sessie van een gekoppelde telefoon reikt niet tot hen, dus de app toont geen nodekaarten op de pagina Instanties, geen kaart **Nodes** in het overzicht en geen node-onderdelen onder **Back-ups**, en **Frase tonen** in het venster **Toevoegen** antwoordt dat er een aanmelding op de server zelf nodig is. Open de server in een browser en meld je aan met het wachtwoord om een node toe te voegen, te wijzigen waar zijn back-ups heen gaan of een van zijn items te herstellen.

## Instellingen {#settings}

Het tandwiel opent de instellingen van de app. Naast opslagplek, schema, herstelsleutel, toegang en instanties vind je daar:

- **Uiterlijk:** licht of donker, kleuren, hoeken, labels, animaties en meer. Het uiterlijk hoort bij deze telefoon en laat je instanties zoals ze zijn. Gesloten meldingen haal je hier ook terug.
- **Appvergrendeling:** vraagt om je schermvergrendeling als je de app opent, met vingerafdruk of gezicht als je wilt, en opnieuw na de tijd die je kiest.
- **Tegel ‘Nu back-uppen’:** zet de tegel in de snelle instellingen.
- **Back-up van instellingen:** bewaart je instanties en de instellingen van de app in een bestand en haalt ze terug. Met een wachtwoord is het hele bestand versleuteld en kan het je inloggegevens bevatten. Voordat er iets wordt vervangen, laat de app zien wat er in het bestand zit. De kaart **Automatische back-ups** schrijft zo'n bestand om de paar dagen vanzelf en bewaart er zoveel als je instelt.
- **Info:** de versie, **Nieuw**, de componenten en een **Foutrapport** om als ZIP-bestand op te slaan als er iets misgaat. Er staat geen wachtwoord, sleutel of frase in.

De app spreekt de taal van je telefoon.

## Downloads en uploads {#files}

De sessie van een gekoppelde telefoon slaat één soort bestand op: een databasedump komt in de map Downloads van de telefoon terecht als de app de server op zijn eigen adres opent. Meld je voor al het andere eerst aan met het wachtwoord op het eigen adres van de server. Na zo'n aanmelding komen exports, herstelkits en flash-ZIP's in de map Downloads van de telefoon terecht, net als vanuit een browser, en een import van instellingen opent de bestandskiezer van de telefoon. Via de relay wordt geen bestand opgeslagen.

## Op een touchscreen {#touch}

Onder een vinger zweeft niets, dus een bedieningselement wordt gedimd zolang je het vasthoudt, en een knop met een merklogo licht op in zijn merkkleur tot je je vinger optilt. Lang drukken op een knop telt als een trage tik en opent geen linkmenu. Een tik op een grijze knop toont waarom hij grijs is, tot je ergens anders tikt.

## In plaats daarvan in een browser {#browser}

Chrome en Edge kunnen de webinterface van BombVault installeren als app in een eigen venster, op een telefoon net als op een computer. Er wordt niets in de cache bewaard, dus een update is meteen zichtbaar.

## Privacy {#privacy}

De app heeft geen accounts, geen advertenties en geen analytics. Op de achtergrond draait hij alleen om een back-up van de telefoon te maken, als je daarom hebt gevraagd. Het [privacybeleid](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) vermeldt wat de app opslaat en wat hij waarheen stuurt.
