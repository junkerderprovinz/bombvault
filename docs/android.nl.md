# Android-app

De Android-app zet elke BombVault-server van je groep op je telefoon. Hij start met een lijst van je servers met bovenaan het activiteitenlogboek van allemaal, dezelfde regels als in het overzicht, en opent de telefoonweergave van de server die je aantikt. De app maakt zelf geen back-ups.

![Het startscherm van de app: bovenaan het activiteitenlogboek van alle servers, daaronder de lijst met servers.](assets/screenshots/android/start-dark.png#only-dark)
![Het startscherm van de app: bovenaan het activiteitenlogboek van alle servers, daaronder de lijst met servers.](assets/screenshots/android/start-light.png#only-light)

## De app downloaden {#install}

- **Instellingen, Apps:** de kaart van de Android-app biedt de APK aan voor de release die je server draait, met een QR-code om vanaf de telefoon te scannen, en linkt naar de vermelding op F-Droid.
- **APK:** elke release heeft `bombvault-android.apk` op de releasepagina, en [deze link](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) downloadt altijd de nieuwste build. De app heeft Android 10 of nieuwer nodig, en Android vraagt één keer of de app waarmee je het bestand opent apps mag installeren.
- **Google Play:** [BombVault op Google Play](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). Hij is ondertekend met dezelfde sleutel als de APK, dus de een installeert over de ander heen.
- **F-Droid:** [BombVault op F-Droid](https://f-droid.org/packages/bombvault.halleluja.design/). F-Droid bouwt de app zelf uit de broncode en ondertekent hem met een eigen sleutel, dus een nieuwe release komt daar een paar dagen later aan. Wil je wisselen tussen de F-Droid-app en de APK, verwijder dan eerst de andere.

Koppel de app met servers op versie 9.7.0 of nieuwer. Een server op een oudere versie kan in dezelfde groep zitten, maar toont de telefoon als een gewone instantie, en de app leest de activiteit van die server pas na aanmelden.

## Koppelen via QR-code {#pairing}

1. Open op een willekeurige server van je groep **Instellingen, Koppeling** en kies **Frase tonen**. De twaalf woorden verschijnen met een QR-code ernaast.
2. Tik in de app op **QR-code scannen** en richt de telefoon op de code. Je kunt de woorden ook plakken of typen.
3. De app toont de servers van die groep voordat hij iets opslaat. **Alle toevoegen** voegt ze allemaal toe.
4. De telefoon wacht daarna in de kaart **Wacht op goedkeuring** onder **Instellingen, Koppeling** op de servers van de groep. Druk op een ervan op **Goedkeuren**, en de app toont de servers als **Verbonden**. De woorden alleen laten geen nieuw apparaat binnen, zie [Instanties koppelen](offsite-recovery.md#pairing).

De telefoon treedt daarna tot de groep toe als een extra instantie. Hij leest via de groep zonder aanmelden wat er op elke server draait, thuis rechtstreeks en onderweg via de relay. Hoe de groep zelf werkt, staat bij [Instanties koppelen](offsite-recovery.md#pairing).

De app treedt via de relay tot de groep toe, ook thuis. Staan je instanties op **Geen relay**, kies er dan een onder **Instellingen, Koppeling** voordat je de code scant.

## Onderweg {#away}

De app probeert een server eerst op zijn eigen adres. Antwoordt dat niet, bijvoorbeeld op het mobiele netwerk, dan opent hij de interface van de server via de relay van de groep. Een server van de groep waarvan de app het adres nog niet kent, opent op dezelfde manier. Antwoorden noch het adres noch de relay, dan meldt het startscherm dat op de kaart van de server.

Via de relay bereikt de pagina wat een gekoppelde telefoon thuis bereikt, zoals hieronder beschreven. Aanmelden met het wachtwoord en bestanden opslaan werken alleen op het eigen adres van de server. Voortgangsbalken worden elke twee seconden bijgewerkt in plaats van doorlopend. De bestanden van de interface blijven na het eerste bezoek op de telefoon, dus latere bezoeken laden sneller. Een server ouder dan 10.0.0 opent alleen op zijn eigen adres.

De app neemt een antwoord alleen aan als de server het heeft ondertekend met de sleutel die de app vastzette toen hij die server voor het eerst tegenkwam. Antwoordt de server later met een andere sleutel, dan toont het startscherm de vingerafdruk van de nieuwe sleutel en opent de pagina pas nadat je die vertrouwt.

## Van server wisselen {#switch}

Is een server open, dan staat bovenaan zijn overzicht zijn naam, met een pijl terug ervoor. De pijl leidt naar het overzicht van de app, het startscherm, dat elke server die de app kent met zijn status toont: **Verbonden**, **Niet verbonden**, **Aanmelden nodig** of **Certificaat controleren**. Een server van de groep die niet antwoordt, staat op **Inactief**, in grijs, met wanneer de groep hem voor het laatst zag, en een server waarvan de app nog niets heeft gehoord, toont **Controleren**. Bij elke verbinding leest de app de lijst van de groep bij een van de instanties, dus staat ook een instantie die de app nooit via de relay heeft gezien in de lijst, zoals een die uit stond toen de telefoon koppelde. Tik daar op een andere om hem te openen, thuis rechtstreeks en anders via de relay.

## Aangemeld op een gekoppelde telefoon {#sign-in}

Een telefoon die met je groep is gekoppeld, opent elke server van die groep al aangemeld. Voordat hij een pagina laadt, vraagt hij die server via de groep om een sessie, en een server geeft er alleen een aan een lid dat een telefoon is.

Een gekoppelde telefoon krijgt niet alles wat een wachtwoord geeft. Zijn sessie bereikt een vaste lijst van wat de app toont: het overzicht, de runs en het activiteitenlogboek, de back-ups om te bekijken, te starten, te controleren en te herstellen, de anomalieën, de controle op updates en de pagina Instanties om te bekijken, zonder de ontvangen repository's en ophaalbronnen van de leden. Op de pagina's van back-ups en items kan hij ook een item in het schema opnemen of eruit halen, het afwijzen, een back-up een tag geven, overgebleven snapshots van een ZFS-boom opruimen en in de back-upopslag naar items zoeken. Een item toevoegen blijft bij de webinterface, omdat het nieuwe item uit de mappen van de server wordt gekozen. Bestemmingen, ZFS-servers en commando's komen terug zonder hun adressen, inloggegevens en geheimen.

Een herstel dat het origineel vervangt, maakt eerst een back-up van de huidige staat: van een container, een VM, een mappenset, een hele Compose-stack met zijn projectmap, een flash-plug-in (dan wordt de flash geback-upt) en een databasedump die in de live database wordt geïmporteerd (dan wordt de container geback-upt). Mislukt die back-up, dan wordt er niets vervangen. Een herstel naar een map en een databasedump die in een map wordt opgeslagen, gaan naar een nieuwe map binnen de herstelmap die onder **Instellingen, Herstel** is ingesteld, en het venster biedt geen andere aan.

Onder **Andere bronnen** opent **Uit een oude back-upmap** de repository van een andere instantie met haar sleutel of herstelkit. Een repository op het netwerk opent met de inloggegevens die je invoert. Die gelden alleen voor die sessie en worden nooit teruggestuurd. Een map op de server opent alleen vanuit de herstelmap, en elk item komt daar terug als bestanden in een nieuwe map: een container of VM wordt niet vanaf de telefoon opnieuw aangemaakt. **Importeren uit de Appdata.Backup-plug-in** en **Taken uit Duplicati, Duplicacy of Borg** vragen een aanmelding op de server zelf, omdat ze mappen overal op de server lezen of bestemmingen en inloggegevens aanmaken.

Een anomalie die op de telefoon is bevestigd of als verwacht gemarkeerd, houdt de oude back-ups vast totdat iemand zich met het wachtwoord aanmeldt en bij de gesloten bevindingen **Oude back-ups niet langer bewaren** kiest. Sleutels, de herstelkit, bewaarkopieën van de sleutel, instellingen en het verwijderen van back-ups blijven bij een aanmelding op de server zelf, en al het andere antwoordt dat het die aanmelding nodig heeft. Via de relay geldt dezelfde lijst, ook op een server zonder wachtwoord.

Elke telefoon die de groep heeft binnengelaten, meldt zich zelf aan, en daar is geen schakelaar voor. Een wachtwoordreset meldt alle telefoons af, en de telefoons melden zich daarna zelf weer aan. Om één telefoon buiten te houden, verwijder je hem op de Instanties-pagina.

## Certificaten {#certificates}

Een zelfondertekend certificaat wordt één keer vertrouwd op basis van de SHA-256-vingerafdruk. Toont de server later een ander certificaat, dan waarschuwt de app je en opent hij de server pas nadat je het nieuwe certificaat vertrouwt.

## De telefoon op de Instanties-pagina {#instances}

De telefoon krijgt een eigen kaart op de Instanties-pagina van elke server in de groep, gemarkeerd als Android-app en met de naam die je de telefoon hebt gegeven. Hij heeft geen scorecard omdat hij geen back-ups maakt. **Verwijder voor een verloren telefoon zijn kaart op elke server, of laat elke instantie **Groep verlaten** en koppel ze opnieuw met nieuwe woorden.

Een telefoon die voor 10.0.0 is gekoppeld, gaat zijn aanroepen ondertekenen bij het eerste bezoek na de update, en elke server bewaart de eerste sleutel die hij voor de telefoon krijgt. Als iemand anders die de woorden van de groep kent er eerder bij is terwijl de telefoon offline is, wijst die server de telefoon vanaf dat moment af, en kan de app hem niet meer openen via de relay. Los dit op door in een browser in te loggen op die server, op de kaart van de telefoon op de Instanties-pagina **Sleutel vergeten** te kiezen en daarna **Vergeten bevestigen**, en de app opnieuw te openen. De server neemt bij de volgende aanroep de eigen sleutel van de telefoon over. Wordt de telefoon opnieuw afgewezen, dan heeft iemand anders de woorden. Laat dan elke instantie **Groep verlaten** en koppel ze opnieuw met nieuwe woorden, net als bij een verloren telefoon.

## Nodes {#nodes}

[Nodes](nodes.md) beheer je in de webinterface. De sessie van een gekoppelde telefoon reikt niet tot hen, dus de app toont geen nodekaarten op de pagina Instanties, geen kaart **Nodes** in het overzicht en geen node-onderdelen onder **Back-ups**, en **Frase tonen** in het venster **Toevoegen** antwoordt dat er een aanmelding op de server zelf nodig is. Open de server in een browser en meld je aan met het wachtwoord om een node toe te voegen, te wijzigen waar zijn back-ups heen gaan of een van zijn items te herstellen.

## Instellingen {#settings}

Het tandwiel naast het plusteken opent de instellingen van de app:

- de taal, en de naam die de telefoon op de Instanties-pagina toont (leeg betekent het model van de telefoon),
- het uiterlijk, dat de eerste server in de lijst volgt tot je zelf iets instelt, en de animaties, die een eigen instelling hebben,
- de kaart Versie, die de winkel noemt waar de updates vandaan komen (Google Play, F-Droid of GitHub Releases) en onder **Nieuw** de notities van deze versie opent, en de kaart Onderdelen,
- een rapport om te kopiëren als je een probleem meldt. Het bevat geen adres, naam of frase,
- de kaart Over deze app met het privacybeleid,
- **Alle servers verwijderen**, dat elke server uit de app verwijdert en de groep verlaat. Elke server die de telefoon nog bereikt, haalt hem van zijn Instanties-pagina.

## Downloads en uploads {#files}

De sessie van een gekoppelde telefoon slaat één soort bestand op: een databasedump komt in de map Downloads van de telefoon terecht als de app de server op zijn eigen adres opent. Meld je voor al het andere eerst aan met het wachtwoord op het eigen adres van de server. Na zo'n aanmelding komen exports, herstelkits en flash-ZIP's in de map Downloads van de telefoon terecht, net als vanuit een browser, en een import van instellingen opent de bestandskiezer van de telefoon. Via de relay wordt geen bestand opgeslagen.

## Op een touchscreen {#touch}

Onder een vinger zweeft niets, dus een bedieningselement wordt gedimd zolang je het vasthoudt, en een knop met een merklogo licht op in zijn merkkleur tot je je vinger optilt. Lang drukken op een knop telt als een trage tik en opent geen linkmenu. Een tik op een grijze knop toont waarom hij grijs is, tot je ergens anders tikt.

## In plaats daarvan in een browser {#browser}

Chrome en Edge kunnen de webinterface van BombVault installeren als app in een eigen venster, op een telefoon net als op een computer. Er wordt niets in de cache bewaard, dus een update is meteen zichtbaar.

## Privacy {#privacy}

De app heeft geen accounts, geen advertenties en geen analytics, en hij draait niets op de achtergrond. Het [privacybeleid](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) vermeldt wat de app opslaat en wat hij waarheen stuurt.
