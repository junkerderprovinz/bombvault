# Asetukset

**Asetukset** koostuvat viidestätoista ruudusta. Jokainen ruutu on sivu täynnä kortteja, ja jokainen muutos kirjoitetaan heti, kun teet sen, ja säädin välähtää lyhyesti tai tärähtää, kun palvelin hylkää muutoksen. Muutamassa ikkunassa on **Tallenna**-painike, koska niiden tallentaminen vain puoliksi valmiina olisi vaarallista, kuten kirjautuminen tai kirjautumissalasana. Selitykset ovat (i)-kuplissa jokaisen säätimen vieressä.

Paina `/` missä tahansa asetuksissa hakeaksesi kaikista, myös niillä nimillä, jotka sivuilla oli aiemmissa versioissa. Ctrl+K (Macilla Cmd+K) avaa pikahaun kaikista sivuista, asetuksista ja kohteista. Ruutujen järjestystä voi muuttaa kohdassa **Ulkoasu**. Kun sivun vieressä oleva ruutujen sarake puristaisi sivua, kuten noin 1200 pikselin levyisessä ikkunassa, ruuduista tulee sivun yläpuolella oleva kaista, jota voi vierittää sivuttain. Puhelimella ruudut ovat luettelona, ja jokainen avaa oman sivunsa.

![Asetukset, Yleiset-ruutu auki.](assets/screenshots/getting-started/settings-rail-dark.png#only-dark)
![Asetukset, Yleiset-ruutu auki.](assets/screenshots/getting-started/settings-rail-light.png#only-light)

Tällä sivulla listataan jokainen ruutu ja sen kortit sekä linkit sivulle, joka selittää kunkin tarkemmin.

## Yleiset {#general}

- **Osiot** kytkee jokaisen osion päälle tai pois: **Kontit**, **VMs**, **Flash**, **Kansiot**, **ZFS-tietojoukot** ja **Itsevarmuuskopio**. Pois päältä olevaa osiota ei varmuuskopioida millään aikataululla, ei myöskään merkinnän omalla aikataululla, eivätkä sen merkinnät lasketa mukaan. **Varmuuskopioi nyt** toimii silti. **Flash** näkyy vain Unraidissa.
    - **Automaattiset tietokantavedokset** koskee jokaista konttia. Kaikki, mikä vaikuttaa yhteen konttiin, on sen omalla sivulla. Katso [Tietokantavedokset](backups.md#database-dumps).

## Ulkoasu {#look}

- **Ulkoasu**: **Kieli** (42 kieltä), **Näytä nopeudet yksikössä** (**Mt/s** tai **Mbit/s**), **Teema** (**Tumma**, **Vaalea** tai **Järjestelmä**) ja sen alla **OLED**, joka antaa OLED- ja AMOLED-näytöille aidon mustan, kun tumma teema on näkyvissä, **Kulmat**, **Animaatio** (**Pois**, **Hillitty**, **Villi** tai **Myrskyisä**), **Hiljaiset ilmoitukset**, joka piilottaa onnistumisilmoitukset, kuten tallennusvahvistukset, ja **Asetussivujen järjestys**, jossa pidät ruutua pohjassa ja vedät sen paikalleen tai käytät Alt-näppäintä ja nuolinäppäimiä.
- **Nimikkeet**: kuinka paljon säätimestä näytetään, erikseen kohdille **Painikkeet**, **Sivupalkki**, **Välilehdet** ja **Alapalkki**: **Teksti**, **Teksti ja symboli**, **Symboli** tai **Reagoiva**, joka näyttää pelkän symbolin ja liu'uttaa sanat esiin, kun osoitat sitä. **Sivupalkki** vaikuttaa vain työpöytäasetteluun ja **Alapalkki** vain puhelinasetteluun.
- **Värit**: yksi **Korostusväri** tai **Sateenkaaritila**, jossa jokainen listan rivi saa oman värinsä kahdeksan värin paletista. Sateenkaaritila lisää **Disko-tilan**, jossa värit liukuvat hitaasti seuraavaan, **Reaktiivisen tilan**, jossa rivin väri näkyy vain, kun osoitat sitä, se on käynnissä tai valittuna, **Värikierron** ja itse **Väripaletin**. Korostusvärien alussa oleva taikasauva, **Järjestelmän väri**, ottaa käyttöön laitteesi oman värin: Material You Android-sovelluksessa Android 12:sta alkaen sekä järjestelmän värin Firefoxissa ja Safarissa. Se näkyy vain, jos laitteella on tällainen väri.

BombVault pitää ulkoasun palvelimella. Selain, joka tulee ensimmäistä kertaa, ottaa sen käyttöön. **OLED** ja **Järjestelmän väri** ovat poikkeus: jokainen laite pitää ne itsellään, koska ne riippuvat sen näytöstä. Kun järjestelmäsi pyytää vähemmän liikettä, se voittaa aina **Animaation**.

## Ilmoitukset {#notifications}

**Ilmoitukset**, jossa ovat yhteenvedot, **Ilmoita myöhässä olevista varmuuskopioista** ja **Viikkokooste**, sekä **Kanavat**, luettelo Unraid-, ntfy-, Gotify-, Discord-, Slack-, Matrix-, sähköposti-, Apprise-, webhook- ja Healthchecks-kanavista, joilla kullakin on oma kytkin, **Ilmoita** ja **Lähetä testi**. Katso [Ilmoitukset](notifications.md).

## Aikataulut {#schedule}

**Viikko**, **Täysvarmuuskopio**, **Aikataulut osioittain**, **Etäkopiot osioittain**, **Aikataulutetut merkinnät**, **Järjestys**, **Kontit** ja **Joutilaisuus ennen varmuuskopiota**. Katso [Aikataulut](schedules.md).

## Kohteet {#storage-locations}

- Lista kohteistasi kohdan **Lisää kohde** kanssa. Napsautus avaa kohteen sivun, katso [Kohteen sivu](offsite-recovery.md#location-page).
    - **Näytä myös sivupalkissa** kiinnittää Kohteet-sivun sivupalkkiin.
- **Tunnukset**: tallennetut tunnukset oletustähtineen, katso [Tunnukset](offsite-recovery.md#sign-ins).
- **Kohteet osioittain**: 3-2-1-kulku, jossa jokainen rivi on kytkin, katso [Osioiden oletukset](offsite-recovery.md#placement-defaults).
- **Arkistot**: yksittäisille merkinnöille tehdyt repot, katso [Sijoittelu merkinnän mukaan](offsite-recovery.md#placement).
- **Kuinka kauan säilytetään** näyttää **Mitä seuraava ajo poistaisi**, repoa ja merkintää kohti, ennen kuin se tapahtuu. Se ei muuta eikä lukitse mitään, joten se vastaa myös varmuuskopion ollessa käynnissä.
- **Etäkopiot**: yksi rivi osiota kohti, kohdilla **Testaa yhteys**, **Replikoi nyt** ja **Määritä** tai **Muokkaa**, sekä **Ei etäkopioita**, kun mikään osio ei kopioi etäsijaintiin, katso [Etäkopiot](offsite-recovery.md#off-site-copies).
- **Etäkaistanleveys**: **Lähetysraja** ja **Latausraja** kaikille kopioille. 0 tarkoittaa rajatonta.

**Suoratoisto**-kortti, joka laskee lähetysrajaa, kun Plex, Jellyfin tai Emby striimaa, on Kohteet-sivulla itsellään.

## Palautus {#restore}

- **Palautuskansiot**: **Palautuksen oletuskansio** kansioon palautusta varten, kohdilla **Alikansio osiota kohti** ja **Poikkeus** osiota kohti. Katso [Minne kansioon palautus menee](restore.md#folders).
- **Container-rekisterit**: tunnukset yksityisille rekistereille, kuten sponsorimuurin takana olevalle `ghcr.io`-imagelle. Palautus käyttää niitä puuttuvan imagen hakemiseen ja varmuuskopion jälkeinen päivitys uudemman tarkistamiseen. Julkiset imaget haetaan ilman. **Lisää rekisteri** tarjoaa julkisia rekistereitä, itse ylläpidettyjä, pilvipalveluntarjoajan rekistereitä ja **Muu rekisteri** mille tahansa osoitteelle.
- **Hätätilanteiden varalle**: **Lataa palautuspaketti**, joka vaatii kirjautumissalasanan. Katso [Palautuspaketti](offsite-recovery.md#recovery-kit).
    - Linkki **Palautus**-sivulle.

## Tarkista {#verify}

- **Tarkista varmuuskopiot**: viimeisen `restic check` -ajon tulos osiota kohti, ja jokaisella rivillä **Avaa lukitus** ja **Karsi** kohdassa **Lisää**. **Avaa lukitus** poistaa vanhentuneen lukon mutta jättää yhä päivitettävän lukon paikalleen, ja **Karsi** soveltaa säilytyssääntöjä pyydettäessä.
- **Automaattiset tarkistukset**: ajastettu palautustarkistus kohtineen **Datanäyte** ja testikohteet, **Käynnistystesti**, joka palauttaa myös yhden kontin eristettyyn kopioon ja käynnistää sen, **Ajastettu etä-DR-harjoitus** ja **Tarkista poistosuoja**, ajastettu peukalointitesti. Katso [DR-harjoitukset](offsite-recovery.md#dr-drills) ja [Peukalointitesti](offsite-recovery.md#tamper-test).
- **Poikkeamat**: tunnistus, herkkyys ja se, mitkä havainnot lähettävät viestin. Katso [Poikkeamat](anomalies.md).

## Tilannevedokset {#snapshots}

- **Tilannevedosten aikataulut** ottavat tilannevedoksia ZFS-tietojoukosta, btrfs-alitaltiosta tai VM:stä ja säilyttävät uusimmat. Aikataulu poistaa vain itse ottamiaan tilannevedoksia, eikä koskaan sellaista, jota pidät tai jonka olet nimennyt uudelleen.
- Linkki **Tilannevedokset**-sivulle, joka luettelee palvelimen kaikki ZFS-, btrfs- ja VM-tilannevedokset, myös muiden työkalujen ottamat. Siellä otat, nimeät uudelleen, pidät ja poistat niitä. Tilannevedos pysyy samalla levyllä kuin data ja katoaa sen mukana, joten se ei korvaa varmuuskopiota.
    - **Näytä myös sivupalkissa** kiinnittää Tilannevedokset-sivun sivupalkkiin.

## Ilmentymät {#instances}

- **Useita palvelimia** kytkee päälle ryhmän osat: **Ilmentymät**, sivu, jolla on kortti jokaiselle jäsenelle, **Vastaanotin** ja **Nouto**. Katso [Ilmentymät ja roolit](offsite-recovery.md#roles).
    - Linkki Ilmentymät-sivulle, mukana päällä olevat osat.
    - **Näytä myös sivupalkissa** kiinnittää Ilmentymät-sivun sivupalkkiin.

## Turvallisuus {#security}

**Kirjautuminen**-kortti:

- **Salasana**: kirjautumissalasana, minkä pituinen tahansa. Alle 12 merkin salasanalle sivu ehdottaa pidempää. Sen vaihtaminen tai tyhjentäminen kysyy nykyistä ja kaksivaiheisen tunnistautumisen ollessa päällä koodin.
- **Kaksivaiheinen tunnistautuminen**: tunnistussovelluksen koodi salasanan lisäksi, kahdeksan palautuskoodia näytetään kerran.
- **Pääsyavaimet**: kirjaudu avaimella puhelimessa, kannettavassa tai turvatikulla. Ne tarvitsevat oikean verkkotunnuksen ja varmenteen, johon selain luottaa.
- Kun salasana on asetettu, **Vaadi kirjautuminen** voidaan kytkeä pois, jolloin kaikki verkossasi avaavat BombVaultin ilman sitä. Sen säilyttämät tiedot pysyvät salattuina.
- **Tämän instanssin osoite**: osoite, josta avaat BombVaultin, esimerkiksi `https://bombvault.example.com`. Pääsyavaimet ja kirjautumispalvelut käyttävät sitä.

**Salaus**-kortti:

- Salaako salasana sen, mitä BombVault itse säilyttää, sekä palautuskoodit, jotka avaavat sen toisella koneella. Katso [Yksi salasana kaikkeen](configuration.md#one-password).
- **Salaa varmuuskopiot**, oletuksena päällä.
- **Avaa varmuuskopiot salasanallasi**, oletuksena päällä: täydellisen menetyksen jälkeen pääset varmuuskopioihin pelkällä salasanallasi. Kortti kertoo, mitkä kohteet vielä odottavat sitä. Katso [Varmuuskopioiden avaaminen salasanalla](configuration.md#password-opens-backups).
- **Palautuspaketti**: **Avaa** vie kohtaan **Asetukset, Palautus**, josta lataat sen.

Useat asiat vaativat kirjautumissalasanan, kuten palautuspaketti ja avainten tallennus. Katso [Tietoturvamalli](configuration.md#security-model).

## Pariliitos {#pairing}

**Pariliitos** vaihekortteineen sekä **Luo lause** tai **Syötä lause**. Kun BombVaultilla on lause, **Tämä instanssi** -kortissa ovat sen nimi, **Näytä lause** ja **Vaihda**, ja samat sanat tuovat mukaan instanssisi, puhelimesi ja perheen muut sovellukset. **Poistu ryhmästä** ottaa BombVault pois ryhmästä. Pariutus muiden laitteidesi ja sovellustesi kanssa päättyy. Sen alla ovat laitteet, jotka odottavat **Hyväksy**-painallusta, jäsenet Ilmentymät-sivun kortteina, ryhmän muut sovellukset, joissa on kytkin jokaiselle sovellusten väliselle luvalle ja **Palauta varmuuskopiot sovelluksille**, sekä **Rele**-kortti kolmine muotoineen ja **Mitä rele näkee**. Katso [Ilmentymien pariliitos](offsite-recovery.md#pairing) ja [Ryhmän muut sovellukset](offsite-recovery.md#fortress).

## Integraatiot {#integrations}

- **MCP-palvelin**: avaimet tekoälyavustajille, **Valitse asiakasohjelma** ja jokaisen avaimen loki. Katso [MCP-palvelin](mcp.md).
- **API-tokenit**: nimetyt tokenit skripteille ja kojelaudoille. Katso [Tokenit](api.md#tokens).
- **Palvelut**: **Home Assistant** MQTT:n yli, **Löydä verkosta** (mDNS nimellä `bombvault.local`) ja **Tarjoa /metrics** Prometheukselle, kohdalla **Scrape-tunniste (valinnainen)**. Katso [Home Assistant](api.md#home-assistant) ja [BombVaultin löytäminen verkosta](api.md#mdns).
- **Dashboard-widget**: vain luku -tunniste ja osoite mille tahansa kojelaudalle, joka näyttää iframen, kuten Homepage tai Heimdall, pelkällä live-toimintalokilla. Katso [Dashboard-widget](api.md#dashboard-widget).
- **Palvelimen SSH**: BombVaultin julkinen avain ja **Testaa yhteys** virtuaalikoneiden ja ZFS-tietojoukkojen varmuuskopioille sekä Unraid-ilmoituksille. Katso [VM-varmuuskopiointiopas](vm-backup-ssh-setup.md).

## Sovellukset {#apps}

- **Android-sovellus**: palvelimesi ajaman version APK QR-koodilla ja F-Droid-listaus. Katso [Android-sovellus](android.md#install).
- **ParleyPort**: relekontti Unraid-malleineen ja Docker-komento, joka sen käynnistää.
- **TollRoll**: yksi ruutu Unraidin kojelaudalla BombVaultille ja ryhmäsi muille sovelluksille. Asenna se Community Applicationsista ja anna sen liittyä ryhmään. Se lukee sovelluksia ryhmän kautta eikä tarvitse tokenia. Katso [Ryhmän muut sovellukset](offsite-recovery.md#fortress).

## Järjestelmä {#system}

- **Automaattiset varmuuskopiot**: BombVault varmuuskopioi omat asetuksensa joka päivä klo 03:00 ja säilyttää seitsemän viimeisintä tiedostoa. Päivät, kellonaika, määrä ja kansio asetetaan kortissa. **Vie asetukset** ja **Tuo asetukset** tekevät saman käsin: koko kokoonpanosi siirrettävänä JSON-tiedostona, tunnuksineen tai ilman. Tuonti näyttää ensin **Tämä tiedosto sisältää** ja jättää pois linkit kohteisiin, joita ei enää ole. Kun kirjautumissalasana on asetettu, tiedosto lukitaan sillä, ja kytkin **Kirjautumistiedot** ratkaisee, tulevatko ne mukaan. Katso [Siirrettävät asetukset](configuration.md#portable-settings-export-and-import).
- **Suorituskyky**: **Suorittimen säikeet**, **Välimuistin kokoraja** resticin välimuistille polussa `/config` ja **Muistiraja yhtä varmuuskopiota kohden**, pehmeä raja, joka saa ison varmuuskopion hidastumaan sen sijaan, että se tapettaisiin muistin loppumisen vuoksi.

## Tietoja {#info}

- **Versio**: BombVaultin versio ja päivitysten tilanne. **Hae päivityksiä** kysyy GitHubilta uusinta julkaisua. **Uutta** laskee muutokset, joita et ole vielä nähnyt, ja avaa ikkunan, jossa ne luetellaan. Kun uudempi julkaisu odottaa, se näyttää sen sijaan julkaisun tiedot, ja **Näin päivität** avaa kohdan [Päivitys](getting-started.md#update).
- **Komponentit**: rclone, restic ja GlimStone niinä versioina, jotka tämä julkaisu tuo mukanaan. Jokainen numero avaa projektinsa uusimman julkaisun.
- **Ohje**: **Käyttöopas** avaa tämän dokumentaation, ja **Virheraportti** lataa sensuroidun ZIP-tiedoston GitHub-issuea varten. Se vaatii kirjautumissalasanan.
- **Tietoja**: projekti, sen lisenssi ja miten tavoitat tekijän.
