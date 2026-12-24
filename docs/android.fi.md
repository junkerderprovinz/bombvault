# Android-sovellus

Android-sovellus tekee kahta asiaa, ja voit käyttää niistä toista tai molempia. Se varmuuskopioi itse puhelimen sovelluksineen ja kansioineen, ja sillä ohjaat ryhmäsi BombVault-instansseja. Kun avaat sen ensimmäisen kerran, se kysyy, mitä haluat: **Varmuuskopioi tämä puhelin**, **Ohjaa instanssia** vai molemmat. Toisen voit lisätä myöhemmin asetuksissa.

Alareunassa ovat välilehdet **Yleiskatsaus**, **Varmuuskopioi**, **Palauta**, **Historia** ja **Instanssit**. Yleiskatsaus näyttää viimeisimmän ja seuraavan varmuuskopion, instanssiesi tilan ja kohdassa **Tässä tarvitaan sinua** sen, mikä on vielä kesken, esimerkiksi palautusavaimen, jota et ole vielä kirjoittanut muistiin.

## Sovelluksen hankkiminen {#install}

- **Asetukset, Sovellukset:** Android-sovelluksen kortti tarjoaa APK:n palvelimesi ajamalle julkaisulle, ja mukana on QR-koodi, jonka voit skannata puhelimelta. Kortti linkittää myös F-Droid-listauksen.
- **APK:** jokaisen julkaisun sivulla on `bombvault-android.apk`, ja [tämä linkki](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) lataa aina uusimman version. Sovellus vaatii Android 10:n tai uudemman, ja Android kysyy kerran, saako sovellus, jolla avaat tiedoston, asentaa sovelluksia.
- **Google Play:** [BombVault Google Playssa](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). Se on allekirjoitettu samalla avaimella kuin APK, joten kumpi tahansa asentuu toisen päälle.
- **F-Droid:** [BombVault F-Droidissa](https://f-droid.org/packages/bombvault.halleluja.design/). F-Droid kääntää sovelluksen itse lähdekoodista ja allekirjoittaa sen omalla avaimellaan, joten uusi julkaisu tulee sinne muutaman päivän myöhemmin. Jos haluat vaihtaa F-Droidin sovelluksen ja APK:n välillä, poista toinen ensin.

Pariliitä sovellus palvelimiin, joiden versio on 9.7.0 tai uudempi. Vanhemman version palvelin voi olla samassa ryhmässä, mutta se näyttää puhelimen tavallisena instanssina.

## BombVault puhelimessa {#phone}

BombVault toimii itse puhelimessa eikä tarvitse siihen palvelinta. Puhelimessa on oltava 64-bittinen ARM-suoritin. restic ja rclone tulevat sovelluksen mukana, ja jokainen varmuuskopio on salattu.

Kun BombVault on käynnissä, näet ilmoituksen, joka estää Androidia sulkemasta sitä. Puhelimen uudelleenkäynnistyksen jälkeen se käynnistyy itsestään. Android kysyy kerran, saako sovellus lähettää ilmoituksia.

### Tallennuspaikka {#storage}

Valitset sen kohdassa **Asetukset, Tallennuspaikka**:

- **Tässä puhelimessa:** kansio puhelimen muistissa, SD-kortilla tai USB-tikulla.
- **Verkossa:** SMB, SFTP tai WebDAV.
- **Pilvessä:** Google Drive, OneDrive, Dropbox ja muut, joihin kirjaudutaan selaimessa, palvelut kuten MEGA ja Proton Drive omilla tunnuksillasi, toiset tilisi API-avaimella tai tunnisteella sekä Nextcloud, ownCloud, OpenCloud, OxiCloud tai Seafile omalla palvelimellasi. Jos tililläsi on kaksivaiheinen kirjautuminen, voit antaa myös koodin palveluille MEGA, Proton Drive, iCloud Drive ja Internxt.
- **Objektitallennus:** Amazon S3, Backblaze B2, Azure Blob Storage, OpenStack Swift ja monta muuta sekä **Oma S3** mille tahansa muulle palvelulle, joka toimii kuten S3.

BombVault kokeilee yhteyttä ennen kuin se tallentaa mitään, joten väärä osoite tai salasana huomataan heti. Kun tila käy vähiin, yleiskatsaus kertoo siitä ja **Tee tilaa** luettelee varmuuskopiot, jotka voit poistaa. Suojatut varmuuskopiot ja uusin säilyvät aina.

### Sovellukset, kansiot ja suunnitelmat {#plans}

Välilehdellä **Varmuuskopioi** valitset sovellukset ja kansiot sekä sen, mitä muuta puhelimesta otetaan mukaan: tallennetut Wi-Fi-verkot, tekstiviestit, puheluloki ja yhteystiedot. Pääsuunnitelma varmuuskopioi kaiken asettamasi aikataulun mukaan. Halutessasi se odottaa Wi-Fi-yhteyttä, laturia tai riittävää akun varausta. Voit lisätä omia suunnitelmia sovelluksille, kansioille tai puhelimelle sekä suunnitelman, joka poistaa kauan sitten poistamiesi sovellusten varmuuskopiot. Pika-asetusten ruutu **Varmuuskopioi nyt** aloittaa varmuuskopioinnin avaamatta sovellusta.

Rootin kanssa myös kunkin sovelluksen käyttöoikeudet varmuuskopioidaan. Napauta sovellusta luettelossa, jos haluat jättää sen käyttöoikeudet pois. Puhelimen mukana tulleita sovelluksia ei varmuuskopioida. BombVault jättää pois myös itsensä, sen asetukset tulevat varmuuskopioon mukaan itsestään.

Myös tekstiviestit, puheluloki ja yhteystiedot tarvitsevat rootin, koska sovellus ei pyydä Androidilta mitään näistä oikeuksista. Vastaanotetut ja lähetetyt tekstiviestit varmuuskopioidaan, mutta kuvia ja muita liitteitä ei. Tiliin kuuluvat yhteystiedot, kuten Googlen, palaavat tilin synkronoinnin mukana, joten BombVault ottaa vain ne, jotka ovat pelkästään puhelimessa. Yhteystietoryhmät jäävät pois.

Kunkin sovelluksen kolme viimeistä varmuuskopiota ja kansion kaikki varmuuskopiot säilyvät, kunnes valitset suunnitelmassa oman määrän. Kohdassa **Historia** voit kirjoittaa varmuuskopioon muistiinpanon ja suojata sen. Suojattu varmuuskopio säilyy määrästä riippumatta.

Kun varmuuskopio epäonnistuu tai on myöhässä, BombVault kertoo siitä ilmoituksella. Voit poistaa kunkin ilmoitustyypin käytöstä sovelluksen asetuksissa kohdassa Ulkoasu. Jos varmuuskopiosi menevät muistitikulle tai kortille, joka ei ole paikallaan, vuorossa oleva varmuuskopio odottaa ja alkaa minuutin sisällä siitä, kun kytket sen.

Rootin kanssa BombVault pysäyttää sovelluksen siksi aikaa, kun se lukee sen tietoja, jotta mikään ei muutu kesken kaiken. Android 13:ssa ja uudemmissa sovellus säilyttää herätyksensä ja ajoitetut tehtävänsä. Vanhemmissa versioissa Android pidättää ne, kunnes avaat sovelluksen uudelleen, joten avaa siellä viestisovelluksesi ja herätyskellosi kerran varmuuskopion jälkeen.

### Käyttöoikeus {#access}

**Asetukset, Käyttöoikeus** näyttää, mitä BombVault saa tehdä puhelimessa:

- **Kaikki tiedostot:** ilman tätä lupaa BombVault ei näe kansioitasi. Android avaa sivun, jolla annat sen.
- **Root:** Android ei anna minkään sovelluksen lukea toisen tietoja, joten ilman rootia varmuuskopioidaan vain itse sovellukset. Rootin kanssa mukaan tulevat niiden asetukset, tilit ja pelitallennukset, samoin Wi-Fi-verkot, tekstiviestit, puheluloki ja yhteystiedot. Root-hallinta kysyy sinulta kerran, ja samalla sivulla voit poistaa rootin taas käytöstä. Jotkin root-hallinnat, kuten APatch ja KernelSU, eivät kysy. Salli BombVault ensin niiden sovellusluettelossa.
- **Shizuku:** asentaa palautetut sovellukset ilman rootia ja kysymättä jokaisesta erikseen. Käynnistät sen itse puhelimen jokaisen uudelleenkäynnistyksen jälkeen. Sovellus luettelee versiot, joista voit valita, ja avaa valitsemasi. [Shizukun](https://shizuku.rikka.app/download/) oma viimeisin julkaisu on toukokuulta 2025. Yhä ylläpidetyt haarat, kuten [Shizuku-Next](https://github.com/rushiranpise/Shizuku-Next) ja [HSSkyBoyn versio](https://github.com/HSSkyBoy/Shizuku), toimivat myös ja sopivat paremmin uudempiin Android-versioihin.
- **Akun optimointi:** poista se käytöstä BombVaultilta, muuten Android voi keskeyttää varmuuskopioinnin yöllä.
- **Puhelimen taustasäännöt:** Xiaomin, OnePlusin, OPPOn, vivon, Huawein, Samsungin ja Asuksen puhelimilla on omat sääntönsä taustalla toimiville sovelluksille. Painike vie sinut sinne. Salli BombVault, muuten ajoitettu varmuuskopio ei ehkä käynnisty.

### Palautusavain {#key}

Avain on kaksitoista sanaa. Kirjoita ne paperille kohdassa **Asetukset, Palautusavain** ja säilytä lappu turvallisessa paikassa. Ilman niitä kukaan ei voi avata varmuuskopiota, kun puhelin on poissa, et edes sinä. Ennen kuin sovellus merkitsee tämän tehdyksi, se kysyy sinulta kolme sanoista.

### Palauttaminen {#restore}

Välilehdellä **Palauta** valitset varmuuskopion ja tuot takaisin kaiken, kaikki sovellukset, kaikki kansiot tai yksittäisiä kohteita. Päätät itse, mitkä sovelluksen osat palautetaan ja menevätkö ne alkuperäiselle paikalleen vai valitsemaasi kansioon. Ilman rootia Android kysyy sinulta jokaisesta asentamastaan sovelluksesta, ellei Shizuku ole käynnissä.

Sovelluksen tiedot palaavat täsmälleen sellaisina kuin ne varmuuskopioitiin, ja sovelluksen sen jälkeen tallentamat tiedot katoavat. Sovelluksen jaetuissa kansioissa olevat tiedostot, kuten viestisovelluksen kuvat, säilyvät. Wi-Fi-verkot palaavat Android 11:ssä ja uudemmissa. Tekstiviestit, puhelut ja yhteystiedot lisätään puhelimessa oleviin, eikä mikään näy kahdesti.

Jos sovellus ei toimi tässä puhelimessa, BombVault kertoo sen ennen kuin aloitat. Kun asennat uudelleen sovelluksen, jolla on vielä tietoja varmuuskopiossa, ilmoitus tarjoutuu palauttamaan ne. Tähän tarvitaan root.

Rootin kanssa voit ottaa mukaan myös sovellusten laitetunnuksen. Puhelin käynnistyy silloin lopuksi kerran uudelleen.

### Siirtyminen uuteen puhelimeen {#move}

Asenna sovellus uuteen puhelimeen ja napauta **Siirrä vanhasta puhelimesta**. Aseta SD-kortti tai USB-tikku paikalleen tai yhdistä paikkaan, jossa varmuuskopio on. Anna sitten vanhan puhelimen kaksitoista sanaa. BombVault näyttää, mitä se löysi, ja tuot mukanasi kaiken tai osan sekä suunnitelmasi ja asetuksesi.

## Pariliitos QR-koodilla {#pairing}

1. Avaa millä tahansa ryhmäsi palvelimella **Asetukset, Pariliitos** ja valitse **Näytä lause**. Kaksitoista sanaa tulevat näkyviin, ja niiden vieressä on QR-koodi.
2. Avaa sovelluksessa **Asetukset, Instanssit** ja napauta **Pariuta instanssi**. Napauta **Skannaa QR-koodi** ja osoita puhelimella koodia, tai liitä tai kirjoita sanat. Kun avaat skannerin ensimmäisen kerran, Android pyytää lupaa kameraan.
3. Puhelin odottaa sitten ryhmän palvelimilla kortissa **Odottaa hyväksyntää** kohdassa **Asetukset, Pariliitos**. Paina jollakin niistä **Hyväksy**. Pelkät sanat eivät päästä sisään uutta laitetta, katso [Instanssien pariliitos](offsite-recovery.md#pairing).

Puhelin liittyy ryhmään kuin mikä tahansa muu instanssi ja saa kaikki sen palvelimet. Se lukee ryhmän kautta ilman kirjautumista, mitä kullakin palvelimella on käynnissä: kotona suoraan ja kodin ulkopuolella releen kautta. Itse ryhmän toiminta kuvataan kohdassa [Instanssien pariliitos](offsite-recovery.md#pairing).

Sovellus liittyy ryhmään sen releen kautta, myös kotona. Jos instanssiesi releenä on **Itse ylläpidetty**, skannaa koodi: siinä on releen osoite, jota pelkissä kahdessatoista sanassa ei ole. Valinnalla **Tämä instanssi** puhelin seuraa instanssejasi kyseiseen releeseen ja käyttää **ParleyPort**-relettä silloin, kun se ei toimi.

Instanssin vieressä oleva **Pura pariliitos** poistaa sen puhelimesta. Kun poistat viimeisen, puhelin poistuu ryhmästä.

## Poissa kotoa {#away}

Sovellus kokeilee palvelinta ensin sen omassa osoitteessa. Jos osoite ei vastaa, esimerkiksi mobiiliverkossa, se avaa palvelimen käyttöliittymän ryhmän releen kautta. Ryhmän palvelin, jonka osoitetta sovellus ei vielä tunne, avautuu samalla tavalla. Jos ei osoite eikä rele vastaa, välilehti **Instanssit** näyttää palvelimen tilassa **Ei tavoitettavissa**.

Releen kautta sivu yltää siihen, mihin pariliitetty puhelin yltää kotona, kuten alla kuvataan. Salasanalla kirjautuminen ja tiedostojen tallennus toimivat vain palvelimen omassa osoitteessa. Edistymispalkit päivittyvät kahden sekunnin välein eivätkä jatkuvasti. Käyttöliittymän tiedostot jäävät puhelimeen ensimmäisen käynnin jälkeen, joten myöhemmät käynnit latautuvat nopeammin. Ennen versiota 10.0.0 oleva palvelin avautuu vain omassa osoitteessaan.

Sovellus hyväksyy vastauksen vain, jos palvelin on allekirjoittanut sen avaimella, jonka sovellus kiinnitti, kun se tapasi palvelimen ensimmäisen kerran. Jos palvelin vastaa myöhemmin toisella avaimella, sovellus näyttää sinulle uuden avaimen sormenjäljen, ja sivu avautuu vasta, kun luotat siihen.

## Instanssin vaihtaminen {#switch}

Välilehti **Instanssit** näyttää yhden instanssin kerrallaan: sen työt, viimeisimmät ajot ja sen, onko se **Yhdistetty** vai **Ei tavoitettavissa**. Voit aloittaa siellä työn tai peruuttaa käynnissä olevan. Jos instansseja on useita, vaihda napauttamalla nimeä yläreunassa.

Napauta **Avaa koko käyttöliittymä**, niin instanssin omat sivut avautuvat ikkunaan, kotona suoraan ja muuten releen kautta. Instanssin nimen vieressä oleva takaisin-nuoli sulkee sen.

## Kirjautuneena pariliitetyllä puhelimella {#sign-in}

Ryhmääsi pariliitetty puhelin avaa jokaisen ryhmän palvelimen valmiiksi kirjautuneena. Ennen sivun lataamista se pyytää ryhmän kautta palvelimelta istunnon, ja palvelin antaa sellaisen vain jäsenelle, joka on puhelin.

Pariliitetty puhelin ei saa kaikkea, minkä salasana antaa. Sen istunto yltää kiinteään luetteloon siitä, mitä sovellus näyttää: yleiskatsaus, ajot ja toimintaloki, katseltavat varmuuskopiot, käynnistys, tarkistus ja palautus, poikkeamat, päivitysten tarkistus ja katseltava Ilmentymät-sivu, ilman jäsenten vastaanotettuja repositoryja ja noutolähteitä. Varmuuskopio- ja merkintäsivuilla se voi myös ottaa merkinnän ajastukseen tai poistaa sen siitä, hylätä sen, lisätä varmuuskopiolle tunnisteen, poistaa ZFS-puun jääneet tilannevedokset ja etsiä merkintöjä varmuuskopioiden tallennustilasta. Merkinnän lisääminen jää verkkokäyttöliittymälle, koska uusi merkintä valitaan palvelimen kansioista. Kohteet, ZFS-palvelimet ja komennot tulevat sille ilman osoitteitaan, kirjautumistietojaan ja salaisuuksiaan.

Palautus, joka korvaa alkuperäisen, varmuuskopioi ensin nykytilan: kontin, virtuaalikoneen, kansiojoukon, koko Compose-stackin projektikansioineen, flash-liitännäisen (flash varmuuskopioidaan) ja käynnissä olevaan tietokantaan tuotavan tietokantavedoksen (kontti varmuuskopioidaan). Jos varmuuskopiointi epäonnistuu, mitään ei korvata. Palautus kansioon, samoin kuin kansioon tallennettava tietokantavedos, menee uuteen kansioon kohdassa **Asetukset, Palautus** asetetun palautuskansion sisälle, eikä ikkuna tarjoa muuta kansiota.

Kohdassa **Muut lähteet** valinta **Vanhasta varmuuskopiokansiosta** avaa toisen ilmentymän repositoryn sen avaimella tai palautuspaketilla. Verkossa oleva repository avautuu kirjoittamillasi kirjautumistiedoilla, joita käytetään vain siinä istunnossa eikä niitä koskaan lähetetä takaisin. Palvelimella oleva kansio avautuu vain palautuskansion sisältä, ja jokainen merkintä palaa tiedostoina uuteen kansioon sinne: konttia tai virtuaalikonetta ei luoda uudelleen puhelimesta. **Tuo Appdata.Backup-liitännäisestä** ja **Tehtävät Duplicatista, Duplicacysta tai Borgista** vaativat kirjautumisen itse palvelimella, koska ne lukevat kansioita mistä tahansa kohtaa palvelinta tai luovat kohteita ja kirjautumistietoja.

Puhelimessa kuitattu tai odotetuksi merkitty poikkeama pitää vanhat varmuuskopiot tallessa, kunnes joku kirjautuu salasanalla ja valitsee suljettujen löydösten joukosta **Lopeta vanhojen varmuuskopioiden säilytys**. Avaimet, palautuspaketti, avaintalletukset, asetukset ja varmuuskopioiden poistaminen vaativat kirjautumisen itse palvelimella, ja kaikki muu vastaa tarvitsevansa sen kirjautumisen. Releen kautta pätee sama luettelo, myös palvelimella, jolla ei ole salasanaa.

Jokainen puhelin, jonka ryhmä on päästänyt sisään, kirjautuu itse, eikä sille ole kytkintä. Salasanan nollaus kirjaa jokaisen puhelimen ulos, ja puhelimet kirjautuvat sen jälkeen itse uudelleen. Jos haluat pitää yhden puhelimen ulkona, poista se Ilmentymät-sivulla.

## Varmenteet {#certificates}

Itse allekirjoitettuun varmenteeseen luotetaan kerran sen SHA-256-sormenjäljen perusteella. Sovellus kysyy sitä, kun avaat palvelimen koko käyttöliittymän ensimmäisen kerran. Jos palvelin myöhemmin näyttää eri varmenteen, sovellus varoittaa sinua ja avaa sen vasta, kun luotat uuteen varmenteeseen.

## Puhelin Ilmentymät-sivulla {#instances}

Puhelin saa oman korttinsa ryhmän jokaisen palvelimen Ilmentymät-sivulle, merkittynä Android-sovellukseksi ja sillä nimellä, joka puhelimella on Androidin asetuksissa. Sillä ei ole tuloskorttia, koska puhelin pitää omat varmuuskopionsa itsellään. **Poista** poistaa sen sivulta ja päättää sen istunnon heti, samoin kuin **Kysele tätä instanssia** -kohdan kytkeminen pois sen tietojen kohdassa **Valvonta**. **Poista** peruu myös kirjautumisen, jonka puhelin sai tämän palvelimen vastaanottopalvelimelle. Sen varmuuskopiot säilyvät siellä, ja kun kytket puhelimen taas päälle, se voi kirjautua vastaanottopalvelimelle yleiskatsauksestaan. Jos kytket puhelimen vain pois, kirjautuminen säilyy. Puhelin tuntee yhä sanat, joten se ilmestyy takaisin, kun sen sovellus avataan, mutta pois kytkettynä, eikä se saa istuntoa ennen kuin joku kytkee sen päälle. Kadonneen puhelimen kohdalla poista sen kortti jokaiselta palvelimelta tai anna jokaisen ilmentymän valita **Poistu ryhmästä** ja pariuta ne uudelleen uusilla sanoilla. Ryhmästä poistuminen peruu myös kaikkien sen puhelinten kirjautumiset vastaanottopalvelimille.

Ennen versiota 10.0.0 pariutettu puhelin alkaa allekirjoittaa kutsunsa ensimmäisellä käynnillä päivityksen jälkeen, ja jokainen palvelin pitää ensimmäisen puhelimelle saamansa avaimen. Jos joku muu, joka tuntee ryhmän sanat, ehtii ensin puhelimen ollessa offline-tilassa, palvelin hylkää puhelimen siitä lähtien, eikä sovellus enää voi avata sitä releen kautta. Korjaa tämä kirjautumalla kyseiselle palvelimelle selaimella, valitsemalla puhelimen kortista Ilmentymät-sivulla **Unohda avain** ja sitten **Vahvista unohtaminen**, ja avaamalla sovellus uudelleen. Palvelin ottaa puhelimen oman avaimen seuraavassa kutsussa. Jos puhelin hylätään uudelleen, joku muu tuntee sanat: anna jokaisen ilmentymän valita **Poistu ryhmästä** ja pariuta ne uudelleen uusilla sanoilla, kuten kadonneen puhelimen kohdalla.

## Solmut {#nodes}

[Solmuja](nodes.md) hoidetaan verkkokäyttöliittymässä. Pariutetun puhelimen istunto ei ulotu niihin, joten sovellus ei näytä Ilmentymät-sivulla solmujen kortteja, yleiskatsauksessa **Solmut**-korttia eikä kohdassa **Varmuuskopiot** solmujen osioita, ja **Lisää**-ikkunan **Näytä lause** vastaa, että se vaatii kirjautumisen itse palvelimella. Avaa palvelin selaimessa ja kirjaudu salasanalla, kun haluat lisätä solmun, muuttaa sen varmuuskopioiden määränpäätä tai palauttaa jonkin sen merkinnöistä.

## Asetukset {#settings}

Hammasratas avaa sovelluksen asetukset. Tallennuspaikan, aikataulun, palautusavaimen, käyttöoikeuden ja instanssien lisäksi löydät sieltä:

- **Ulkoasu:** vaalea tai tumma, värit, kulmat, selitteet, animaatiot ja paljon muuta. Ulkoasu koskee vain tätä puhelinta ja jättää instanssisi ennalleen. Täältä saat takaisin myös sulkemasi ilmoitukset.
- **Sovelluslukko:** pyytää näytön lukituksen avausta, kun avaat sovelluksen, halutessasi sormenjäljellä tai kasvoilla, ja uudelleen valitsemasi ajan jälkeen.
- **Ruutu ”Varmuuskopioi nyt”:** lisää ruudun pika-asetuksiin.
- **Asetusten varmuuskopio:** tallentaa instanssisi ja sovelluksen asetukset tiedostoon ja tuo ne takaisin. Salasanalla koko tiedosto salataan, ja se voi sisältää kirjautumistietosi. Ennen kuin mitään korvataan, sovellus näyttää, mitä tiedosto sisältää. Kortti **Automaattiset varmuuskopiot** tallentaa tällaisen tiedoston itsestään muutaman päivän välein ja säilyttää niitä niin monta kuin asetat.
- **Tietoja:** versio, **Uutta**, komponentit ja **Virheraportti**, jonka voit tallentaa ZIP-tiedostona, kun jokin menee vikaan. Siinä ei ole salasanaa, avainta eikä lausetta.

Sovellus puhuu puhelimesi kieltä.

## Lataukset ja lähetykset {#files}

Pariliitetyn puhelimen istunto tallentaa yhdenlaisia tiedostoja: tietokantavedos latautuu puhelimen Lataukset-kansioon, kun sovellus avaa palvelimen sen omassa osoitteessa. Kaikkea muuta varten kirjaudu ensin salasanalla palvelimen omassa osoitteessa. Näin kirjautuneena viennit, palautuspaketit ja flashin ZIP-tiedostot tallentuvat puhelimen Lataukset-kansioon samaan tapaan kuin selaimesta, ja asetusten tuonti avaa puhelimen tiedostovalitsimen. Releen kautta ei tallenneta tiedostoja.

## Kosketusnäytöllä {#touch}

Sormen alla mikään ei saa hover-tilaa, joten säädin himmenee, kun sitä pidetään painettuna, ja brändilogollinen painike hehkuu brändin värissä, kunnes nostat sormen. Pitkä painallus painikkeeseen lasketaan hitaaksi napautukseksi eikä avaa linkkivalikkoa. Harmaana olevan painikkeen napautus näyttää, miksi se on harmaana, kunnes napautat jotain muuta kohtaa.

## Selaimessa sovelluksen sijaan {#browser}

Chrome ja Edge voivat asentaa BombVaultin verkkokäyttöliittymän sovellukseksi omaan ikkunaansa, puhelimessa samoin kuin tietokoneessa. Mitään ei tallenneta välimuistiin, joten päivitys näkyy heti.

## Tietosuoja {#privacy}

Sovelluksessa ei ole tilejä, mainoksia eikä analytiikkaa. Taustalla se toimii vain varmuuskopioidakseen puhelimen, jos olet pyytänyt sitä. Sen [tietosuojaseloste](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) kertoo, mitä se tallentaa ja mitä se lähettää minne.
