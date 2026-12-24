# Solmut

Solmu on toinen BombVault, joka on liittynyt omaasi kahdentoista sanan lauseella, esimerkiksi VPS:llä, pienellä palvelimella ystävän luona tai tietokoneella, jossa on [työpöytäsovellus](desktop.md). BombVault, johon se liittyi, tällä sivulla **kotiinstanssi**, voi suunnitella sen varmuuskopiot: mitä se varmuuskopioi, milloin ja minne varmuuskopiot menevät. Hoidat solmua kotiinstanssin verkkokäyttöliittymästä omien merkintöjesi rinnalla.

![Solmun vps-falkenstein kortti Instanssit-sivulla: Yhdistetty, sen versio, sen varmuuskopiot vastaanottopalvelimella ja milloin kukin osio varmuuskopioidaan.](assets/screenshots/nodes/card-dark.png#only-dark)
![Solmun vps-falkenstein kortti Instanssit-sivulla: Yhdistetty, sen versio, sen varmuuskopiot vastaanottopalvelimella ja milloin kukin osio varmuuskopioidaan.](assets/screenshots/nodes/card-light.png#only-light)

## Näin se toimii {#how-it-works}

- **Solmu luo oman avaimensa.** Kun kotiinstanssi ottaa sen hoitoonsa, solmu luo avaimen, josta sen yhteys ja varmuuskopiot johdetaan, ja antaa kotiinstanssille ryhmän kautta kopion, joka on sinetöity vain kotiinstanssille. Tämän kopion avulla kotiinstanssi tavoittaa solmun ja avaa sen varmuuskopiot.
- **Solmu ei tarvitse avointa porttia.** Kotiinstanssi ja solmu keskustelevat releen kautta omaa yksityistä yhteyttään pitkin. Kotiinstanssi aloittaa jokaisen kutsun ja allekirjoittaa sen, eikä solmu pyydä kotiinstanssilta mitään muuta kuin tervehdyksensä. Ainoa määränpää, joka tarvitsee avoimen portin, on [varmuuskopioiden säilyttäminen solmulla](#keep-on-node).
- **Varmuuskopiot eivät koskaan kulje releen kautta.** Solmu lähettää ne suoraan valitsemaasi paikkaan: kotiinstanssin vastaanottopalvelimelle, johonkin kotiinstanssin kohteista tai solmun omaan rest-serveriin.
- **Kotiinstanssi suunnittelee solmun varmuuskopiot.** Niin kauan kuin kotiinstanssi suunnittelee solmua, se käynnistää sen varmuuskopiot, seuraa niiden kulkua ja lähettää hälytykset. Kun **Anna tämän palvelimen suunnitella** on pois päältä, solmu pysyy ryhmän jäsenenä ja varmuuskopioi oman aikataulunsa mukaan.
- **Palvelin varmuuskopioi kontteja ja kansiojoukkoja, tietokone kansioita.** Virtuaalikoneet, flash-asema, ZFS-tietojoukot ja itsevarmuuskopio jäävät täysille asennuksille.
- **Compose-tiedostolla lisätyt solmut toimivat edelleen.** Tällainen solmu pitää `APP_KEY`- ja `NODE_HOME`-arvonsa, ja tämä sivu koskee myös sitä. Uudet solmut liittyvät lauseella.

Yhteys käyttää kotiinstanssin omaa relettä, kun sen ryhmällä on sellainen, ja muuten projektin relettä.

## Ennen kuin aloitat {#before-you-start}

- **Kirjautumissalasana kotiinstanssissa.** Kaksitoista sanaa näkyvät vasta, kun olet kirjautunut uudelleen salasanalla, katso [Kirjautuminen](configuration.md#login). Myös solmun vapauttaminen ja sen merkintöjen avaaminen vaativat kirjautumisen.
- **BombVault uudessa instanssissa.** Asenna se palvelimelle niin kuin [Aloitus](getting-started.md#generic-docker-host) kuvaa. Windows- tai Linux-tietokoneelle asenna [työpöytäsovellus](desktop.md#install). BombVault, jolla on omia solmuja, ei voi itse tulla solmuksi.
- **Paikka varmuuskopioille**, yksi kolmesta kohdassa [Minne varmuuskopiot menevät](#placement). Vastaanottopalvelin on turvallisin valinta, koska solmu ei voi poistaa sieltä mitään.

## Solmun lisääminen {#add}

1. Avaa kotiinstanssissa **Instanssit** ja valitse oikeasta alakulmasta **Lisää**.
2. **Tyyppi.** Valitse **Palvelin, jossa on BombVault** tai **Tietokone** ja valitse **Seuraava**. Kun **ZFS-tietojoukot**-osio on päällä, ikkuna tarjoaa myös vaihtoehdon **ZFS-palvelin**, jossa ei ole BombVaultia ja johon yhdistetään SSH:lla, katso [Lähetys ZFS-palvelimelle](zfs-datasets.md#replica-push).
3. **Lause.** Valitse **Näytä lause** ja kirjaudu uudelleen, jos kotiinstanssi pyytää. Kaksitoista sanaa tulevat näkyviin, ja **Kopioi** vie ne leikepöydälle. Jos kotiinstanssi ei vielä kuulu ryhmään, valitse sen sijaan **Luo lause**. Syötä sitten sanat uudessa instanssissa:

    - **Palvelimella** avaa siellä BombVaultin verkkokäyttöliittymä, siirry kohtaan **Asetukset, Pariliitos**, valitse **Syötä lause** ja syötä kaksitoista sanaa.
    - **Tietokoneella** valitse työpöytäsovelluksen ensimmäisellä käynnistyskerralla **Yhdistä palvelimeeni** tai myöhemmin **Syötä lause** kohdassa **Asetukset, Pariliitos**, katso [Palvelimeen liittyminen](desktop.md#join).

    Ikkuna odottaa tekstillä **Odotetaan, että palvelin liittyy…** ja kertoo sitten **vps-helsinki on liittynyt tähän palvelimeen.** Valitse **Seuraava**.

4. **Suunnittelu.** **Anna tämän palvelimen suunnitella** on päällä. Valitse, minne varmuuskopiot menevät, ja täytä, mitä kyseinen paikka kysyy. **Varmuuskopioi päivittäin klo** on aika, jolloin molemmat osiot alkavat. Kotiinstanssi ehdottaa puolta tuntia omien konttivarmuuskopioidensa jälkeen, jotta ne eivät käytä samoja levyjä yhtä aikaa. Voit myöhemmin antaa kortilla kullekin osiolle oman aikataulun.

    ![Suunnitteluvaihe: vastaanottopalvelin valittuna, Osoite solmuille täytettynä https-osoitteella ja Varmuuskopioi päivittäin klo 03:00.](assets/screenshots/nodes/add-placement-dark.png#only-dark)
    ![Suunnitteluvaihe: vastaanottopalvelin valittuna, Osoite solmuille täytettynä https-osoitteella ja Varmuuskopioi päivittäin klo 03:00.](assets/screenshots/nodes/add-placement-light.png#only-light)

5. Valitse **Valmis**. Kotiinstanssi tallentaa suunnitelman, kertoo solmulle, minne sen varmuuskopiot menevät, tarkistaa, että se tavoittaa ne, ja ilmoittaa **Varmuuskopioiden määränpää on https://backup.tower.example.org.**

Kun **Anna tämän palvelimen suunnitella** on pois päältä, **Valmis** jättää solmun ryhmän jäseneksi, joka jatkaa oman aikataulunsa mukaan. Sen kortilla on sama kytkin, jolla suunnittelun voi ottaa käyttöön myöhemmin. Niin kauan kuin kotiinstanssi suunnittelee solmua, solmun oma aikataulu ohittaa sen kontit ja kansiot, ja kotiinstanssi käynnistää ne itse.

Tietokone toimii samalla tavalla kahta eroa lukuun ottamatta: se varmuuskopioi vain kansioita, joten **Varmuuskopioi päivittäin klo** käynnistää sen kansiot, eikä se voi säilyttää varmuuskopioitaan itse. Jos vastaanottopalvelimen osoite toimii vain kotiverkossasi, vaihe kertoo sen. Kotoa poissa oleva kannettava pidättää silloin varmuuskopionsa, kunnes se on taas kotona tai yhteydessä VPN:n kautta.

### Esimerkki: VPS, joka varmuuskopioi vastaanottopalvelimelle {#example-vps}

Kotiinstanssi on Unraid-kone nimeltä `tower`, joka ajaa [vastaanottopalvelinta](offsite-recovery.md#receiving-server). Käänteinen välityspalvelin julkaisee sen osoitteessa `https://backup.tower.example.org`. VPS `vps-helsinki` ajaa Nextcloudia ja Caddya, joiden data on hakemistossa `/srv/appdata`.

1. Käynnistä VPS:llä BombVault yleisellä compose-tiedostolla niin, että sen Host Data -taltio ja `HOST_SOURCE_ROOT` osoittavat hakemistoon `/srv/appdata` ja sillä on oma `APP_KEY`, katso [Yksi pakollinen asetus](getting-started.md#the-one-required-setting). Portti on sidottu osoitteeseen `127.0.0.1`, joten verkkokäyttöliittymä ei näy internetiin:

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

2. `docker compose up -d`, avaa sitten tunneli komennolla `ssh -L 3443:localhost:3443 vps-helsinki` ja avaa tietokoneellasi `https://localhost:3443`.
3. Koneella `tower`: **Instanssit**, **Lisää**, **Palvelin, jossa on BombVault**, **Seuraava**, **Näytä lause**. VPS:llä: **Asetukset, Pariliitos**, **Syötä lause** ja syötä kaksitoista sanaa.
4. Muutamaa sekuntia myöhemmin koneen `tower` ikkunassa lukee **vps-helsinki on liittynyt tähän palvelimeen.** Valitse **Seuraava**.
5. Valitse **Tämän instanssin vastaanottopalvelin** ja kirjoita `https://backup.tower.example.org` kohtaan **Osoite solmuille**. Kotiinstanssin kontit varmuuskopioidaan kello 02.30, joten ikkuna tarjoaa aikaa 03:00. Pidä se ja valitse **Valmis**.
6. Kello 03.00 kotiinstanssi käynnistää solmun varmuuskopiot. Seuraavana aamuna solmun `vps-helsinki` kortti kohdassa **Instanssit** näyttää sen viimeisen varmuuskopion, ja **Varmuuskopiot** listaa sen kontit omassa osiossaan.

Miten kontin data löytyy tavalliselta Docker-isännältä, kerrotaan kohdassa [Varmuuskopiolähteen tunnistus](configuration.md#backup-source-detection).

## Minne varmuuskopiot menevät {#placement}

Jokaisella solmulla on yksi määränpää molemmille osioilleen. Kortin **Vaihda määränpää** muuttaa sen, kun solmu on verkossa. Uusi paikka saa uudet repositoryt, ja vanhan paikan varmuuskopiot jäävät sinne, missä ne ovat.

### Tämän instanssin vastaanottopalvelin {#to-receiver}

Solmu kirjoittaa kotiinstanssin vastaanottopalvelimelle append-only-tilassa: se voi lisätä varmuuskopioita mutta ei poistaa niitä. Se saa sinne oman tunnuksen solmun nimellä ja yhden repositoryn osiota kohti omassa kansiossaan. Kotiinstanssi lisää oman avaimensa jokaiseen repositoryyn ja siivoaa ne itse, koska solmu ei voi.

Jos kotiinstanssilla ei vielä ole vastaanottopalvelinta, vaihe kertoo sen ja tarjoaa **Ota vastaanottopalvelin käyttöön**. Kotiinstanssi ei tarvitse siihen ryhmää. Valitse kansio jaolta ja portti, valitse **Ota käyttöön ja jatka** ja sitten **Valmis**, kun ikkuna näyttää palvelimen, niin vaihe jatkaa sen kanssa. Yksityiskohdat ovat kohdassa [Vastaanottopalvelin](offsite-recovery.md#receiving-server).

Solmu tavoittaa palvelimen osoitteessa **Osoite solmuille**, jonka asetat suunnitteluvaiheessa tai **Vastaanottopalvelin**-ikkunassa. Solmu lähettää yleensä internetistä, joten osoitteen on oltava jokin näistä:

- `https://`, esimerkiksi käänteisen välityspalvelimen, Pangolinin tai tunnelin takana. Kun palvelin näyttää oman varmenteensa julkisen varmentajan varmenteen sijaan, liitä se PEM-muodossa kohtaan **Varmenne**.
- `http://` yksityisellä IP-osoitteella, kuten `10.0.0.5` WireGuard-yhteydellä tai `100.101.102.103` Tailscalessa.

Pelkkä `http://` julkiseen osoitteeseen hylätään, koska solmu lähettäisi varmuuskopionsa internetin yli salaamattomina. Kun muutat osoitetta, kotiinstanssi kertoo sen jokaiselle vastaanottimen solmulle, ja poissa oleva solmu kuulee sen palattuaan.

### Kohde {#to-location}

Solmu kirjoittaa johonkin kotiinstanssin kohteista, jonka se itse tavoittaa: S3-palveluun tai REST-palvelimeen, `https://`-osoitteella tai yksityisessä osoitteessa. Sen repositoryt ovat siellä polulla `bombvault-node-<node id>-containers` ja `bombvault-node-<node id>-files`.

Solmu kirjautuu sitä varten tehdyillä [tallennetuilla tunnuksilla](offsite-recovery.md#sign-ins), joiden on oltava eri kuin ne, joilla kotiinstanssi kirjoittaa kohteeseen. Lisää ensin tunnukset, jos ikkuna kertoo, ettei niitä ole. Näillä tunnuksilla solmu voi yleensä poistaa kohteessa olevaa, toisin kuin vastaanottopalvelimella, ja ikkuna kertoo sen.

### Säilytä ne solmulla {#keep-on-node}

Solmu säilyttää varmuuskopionsa itse oman rest-serverinsä takana append-only-tilassa, ja kotiinstanssi hakee kustakin osiosta kopion omaan tallennustilaansa. Tämä sopii palvelimelle, jolle kotiinstanssi ei voi tarjota paikkaa. Se on ainoa määränpää, joka tarvitsee avoimen portin, eikä tietokone tarjoa sitä.

![Suunnitteluvaihe, jossa Säilytä ne solmulla on valittuna, osoite https://203.0.113.7:8443 ja huomautus avoimesta portista.](assets/screenshots/nodes/add-keep-dark.png#only-dark)
![Suunnitteluvaihe, jossa Säilytä ne solmulla on valittuna, osoite https://203.0.113.7:8443 ja huomautus avoimesta portista.](assets/screenshots/nodes/add-keep-light.png#only-light)

1. Kirjoita kohtaan **Solmun osoite**, mistä kotiinstanssi tavoittaa solmun: sen julkinen osoite ja vapaa portti, kuten `https://203.0.113.7:8443`, ilman kansiota perässä. Käytä `http://`-osoitetta vain yksityisellä osoitteella, kuten yllä.
2. Solmu käynnistää kontin `bombvault-node-rest-server` tähän porttiin, ja sen repositoryt ovat Host Datan kansiossa `bombvault-node`. `https://`-osoitteella se tekee varmenteen tälle osoitteelle, ja kotiinstanssi kiinnittää sen.
3. Päästä portti solmun palomuurin läpi, jotta kotiinstanssi tavoittaa sen. Jos portti on jo jonkin toisen solmun kontin käytössä, se hylätään ja kontin nimi kerrotaan.

Kotiinstanssi hakee osion heti, kun solmun sen osion varmuuskopiot päättyvät, ja varalta joka tunti vartin yli, myös kun **Nouto** on pois päältä. Mitä kotiinstanssi on hakenut, jää kotiinstanssiin kuten mikä tahansa [noudettu kopio](offsite-recovery.md#receiver), myös solmun poistuttua. Solmu siivoaa omat repositorynsa, kun kotiinstanssi pyytää, koska sen rest-server ei ota vastaan poistoja, ja sen kansiojoukot jättävät kansion `bombvault-node` pois, joten se ei koskaan varmuuskopioi omia varmuuskopioitaan.

### Etäkopiot kotiinstanssin kopioiden mukana {#copy-onward}

Kytke **Kopioi muualle tämän instanssin varmuuskopioiden mukana** päälle suunnitteluvaiheessa tai kohdassa **Vaihda määränpää**, niin kotiinstanssi kopioi solmun kontit ja kansiojoukot niihin kohteisiin, joihin sen omat Kontit ja Kansiot kopioivat, samalla aikataululla. Solmu ei tarvitse tähän omaa kansiota eikä omaa kopioaikataulua.

- Kopiot ovat samoissa repositoryissa kuin kotiinstanssin kopiot, solmun isännän alla. Kotiinstanssin säännöt kohteessa jättävät ne rauhaan, ja kotiinstanssi säilyttää ne solmun säännön mukaan, saman, jonka mukaan se [siivoaa solmun varmuuskopiot](#schedule).
- Kotiinstanssi lukee solmun repositoryt omalla avaimellaan ja kirjoittaa kohteeseen omalla tunnuksellaan. Solmu ei saa uusia tunnuksia, ja vastaanottopalvelin pysyy append-only-tilassa. Solmulle, joka säilyttää varmuuskopionsa itse, kotiinstanssi kopioi sen, mitä se on hakenut.
- Solmun repositoryilla on omat chunker-asetuksensa, joten niiden kopiot jakavat kohteessa vain vähän dataa kotiinstanssin kopioiden kanssa.
- Append-only-kohteessa mitään ei siivota, kuten kotiinstanssin omissa kopioissakaan. [Jaettu arkisto](offsite-recovery.md#shared-repository) ei saa solmun kopioita, koska sen omistaja siivoaa sen ryhmän palvelinten sääntöjen mukaan.
- Kortilla näkyy **Kopioiden kohde** ja kohteet. Epäonnistunut kopio näkyy kortilla virheenä ja lähettää hälytyksen, katso [Solmujen seuraaminen](#watch).
- Pois päältä kotiinstanssi ei kopioi enää mitään. Jo olemassa olevat kopiot jäävät, ja kotiinstanssin säännöt jättävät ne edelleen rauhaan.

#### Esimerkki: VPS kopioituna B2:een kotiinstanssin konttien kanssa {#example-copy-onward}

`tower` säilyttää kohdassa **Kuinka kauan säilytetään** 7 varmuuskopiota kustakin kontista ja kopioi Konttinsa B2-bucketiin joka yö kello 04.00. Bucket säilyttää viimeiset 14. `vps-helsinki` varmuuskopioi `tower`:n vastaanottopalvelimelle, jossa sen varmuuskopiot siivotaan samojen 7:n mukaan. Kun kytkin on päällä, `tower` kopioi kello 04.00 myös VPS:n kontit bucketiin. Bucketissa on silloin 14 `tower`:n varmuuskopiota kustakin kontista ja 7 kustakin VPS:n kontista.

## Milloin solmut varmuuskopioivat {#schedule}

Kotiinstanssi omistaa jokaisen suunnittelemansa solmun aikataulun. Kortti näyttää aikataulun osiota kohti, esimerkiksi **Kontit** *päivittäin kello 2.00* ja **Kansiot** *viikoittain (su) kello 4.00*, ja tietokoneen kortti näyttää vain **Kansiot**. Napsautus avaa saman muokkaimen kuin kohdassa [Aikataulut](schedules.md#plans), ja muutos tallentuu heti.

![Solmun konttien aikataulu avattuna sen kortilta: Pois, Päivittäin, Viikoittain, Joka N. päivä ja Cron.](assets/screenshots/nodes/schedule-dark.png#only-dark)
![Solmun konttien aikataulu avattuna sen kortilta: Pois, Päivittäin, Viikoittain, Joka N. päivä ja Cron.](assets/screenshots/nodes/schedule-light.png#only-light)

- **Poissa ollut solmu** käynnistää väliin jääneet varmuuskopiot heti, kun se palaa. Kotiinstanssi katsoo tilanteen viiden minuutin välein. Sammuksissa tai lepotilassa ollut tietokone toimii samoin.
- **Kiireiseltä solmulta** kysytään uudelleen viiden minuutin kuluttua.
- **Tietokone pidättää erääntyneen varmuuskopion**, kun se toimii akkuvirralla, on käytön mukaan laskutetussa verkossa, sen ääressä istuva on keskeyttänyt sen tai se ei tavoita varmuuskopioidensa määränpäätä. Sen kortti näyttää silloin kohdan **Viimeisin varmuuskopio** vieressä **Varmuuskopio odottaa** ja syyn, esimerkiksi **Akkuvirralla**.
- **Kun kotiinstanssi siivoaa** solmun vanhoja varmuuskopioita, solmu ei käynnistä mitään ennen kuin kotiinstanssi on valmis. Vastaanottopalvelimella ja itse solmulla tämä ikkuna aukeaa joka sunnuntai kello 03.00 ja kestää enintään kuusi tuntia. Kohteessa se seuraa kotiinstanssin etäkopioaikataulua kyseiselle kohteelle. Kotiinstanssi säilyttää varmuuskopiot osion oman sääntönsä mukaan kohdassa **Kuinka kauan säilytetään** tai kohteen säännön mukaan, jos kohteella on sellainen.
- **Solmun ajolistassa** kotiinstanssin käynnistämät varmuuskopiot ja palautukset näkyvät kotiinstanssin käynnistäminä.

## Solmujen seuraaminen {#watch}

Yleiskatsauksen **Solmut**-kortti kokoaa solmusi yhteen: kuinka moni on yhdistetty ja missä on virheitä tai avoimia poikkeamia tai mikä ei ole aktiivinen. Kortti ilmestyy, kun sinulla on solmu. Napsautus vie kohtaan **Instanssit**, jossa jokaisella solmulla on oma kortti viimeisestä varmuuskopiosta ja virheistä.

![Yleiskatsauksen Solmut-kortti: yksi kolmesta solmusta yhdistetty, kaksi virhettä, yksi poikkeama ja yksi solmu, joka ei ole aktiivinen.](assets/screenshots/nodes/overview-card-dark.png#only-dark)
![Yleiskatsauksen Solmut-kortti: yksi kolmesta solmusta yhdistetty, kaksi virhettä, yksi poikkeama ja yksi solmu, joka ei ole aktiivinen.](assets/screenshots/nodes/overview-card-light.png#only-light)

Kotiinstanssi lähettää yhden hälytyksen jaksoa kohti [ilmoituskanaviensa](notifications.md) kautta ja seuraavan vasta, kun jakso on ohi:

- **Varmuuskopio epäonnistui**, esimerkiksi *BombVault: vps-helsinki: backup failed*, merkinnän ja syyn kanssa. Saman merkinnän myöhempi onnistunut varmuuskopio päättää jakson.
- **Solmu ei ole tavoitettavissa**, esimerkiksi *BombVault: vps-helsinki is out of reach*. Kotiinstanssi odottaa solmun repositoryjen lyhimmän kuolleen miehen kytkimen ajan, 26 tuntia, ellet muuta sitä, tai 6 tuntia, kun solmulla ei vielä ole määränpäätä.
- **Etäkopio epäonnistui**, esimerkiksi *BombVault: vps-helsinki: off-site copy failed*, kun kotiinstanssi ei voinut kopioida solmun varmuuskopioita johonkin kohteistaan. Seuraava onnistunut kopio päättää jakson.

Kotiinstanssin vastaanotinvalvonta seuraa myös jokaista solmun repositorya kuolleen miehen kytkimellä ja päivittäisellä `restic check` -ajolla kello 04.00, katso [Vastaanotin ja noutaja](offsite-recovery.md#receiver).

## Solmun merkinnät {#entries}

Kohdassa **Varmuuskopiot** Kontit- ja Kansiot-listoissa on osio jokaiselle solmulle omien merkintöjesi alapuolella, ja tietokoneella on osio vain Kansiot-listassa. Solmun omaa konttia ei listata. Merkinnän valikon **Varmuuskopioi nyt** käynnistää sen varmuuskopion solmulla, ja **Avaa** avaa sen sivun.

Solmun osiossa Kansiot-listassa **Lisää kansiojoukko** lisää solmulle kansiojoukon, ja joukon valikon **Muokkaa** muuttaa sitä. Molemmat avaavat saman ikkunan kuin omille joukoillesi. Ikkunan kansionvalitsin selaa solmun kansioita, mutta ei luo sinne uusia.

![Solmun vps-falkenstein osio Kontit-listassa: nextcloud, nextcloud-db, caddy ja uptime-kuma.](assets/screenshots/nodes/backups-section-dark.png#only-dark)
![Solmun vps-falkenstein osio Kontit-listassa: nextcloud, nextcloud-db, caddy ja uptime-kuma.](assets/screenshots/nodes/backups-section-light.png#only-light)

Solmun merkinnän sivulla lukee **Solmulla** ja solmun nimi, ja sivu listaa merkinnän varmuuskopiot. **Palauta** jonkin niistä kohdalla palauttaa merkinnän solmulle ja korvaa sen, mitä siellä nyt on. Kontti pysäytetään sitä varten, aivan kuten kotiinstanssissakin.

![Merkinnän nextcloud sivu solmulla vps-falkenstein, varmuuskopiot ja jokaisen vieressä Palauta-painike.](assets/screenshots/nodes/entry-dark.png#only-dark)
![Merkinnän nextcloud sivu solmulla vps-falkenstein, varmuuskopiot ja jokaisen vieressä Palauta-painike.](assets/screenshots/nodes/entry-light.png#only-light)

Kotiinstanssin kautta tavoitat kiinteän listan solmun omia reittejä: sen kontit, kansiojoukot, ajot ja poikkeamat sekä niiden varmuuskopioinnin ja palauttamisen. Solmun asetukset, avaimet ja tallennustila jäävät ulottumattomiin, eikä mikään listan reitti poista mitään. Katso [Solmut API:ssa](api.md#nodes).

## Uudelleenyhdistäminen ja vapauttaminen {#replace-release}

**Yhdistä uudelleen** solmun kortilla näyttää kaksitoista sanaa uudelleen, kun olet kirjautunut salasanalla. Käytä sitä, kun solmu on asennettu uudelleen samalle tai toiselle palvelimelle: asenna BombVault sinne, syötä sanat kohdassa **Asetukset, Pariliitos** ja sammuta vanha palvelin, jos se on yhä käynnissä. Solmu saa avaimensa takaisin ryhmän yhteyden kautta ja löytää varmuuskopionsa. Kotiinstanssi säilyttää jokaisen solmun kansiojoukot, kontit ja kaiken, mitä niiden uudelleen luomiseen tarvitaan, sekä ajot, ja antaa kaiken tämän takaisin ennen seuraavaa varmuuskopiota, joten solmu voi palauttaa kontin, jota ei enää ole. Uudella palvelimella solmu, joka säilyttää varmuuskopionsa itse, aloittaa tyhjillä repositoryillä. Sen aiemmat varmuuskopiot jäävät kopioihin, jotka kotiinstanssi on hakenut.

BombVault, joka toimi omillaan ennen kuin se otti solmun paikan, jatkaa oman aikataulunsa mukaan, ja sen kortti kertoo, että se odottaa suunnittelua. Kun otat **Anna tämän palvelimen suunnitella** käyttöön, sen varmuuskopiot menevät sinne, minne vanhan solmun varmuuskopiot menivät, ja kotiinstanssi antaa takaisin sen, mitä se säilytti.

Compose-tiedostolla lisätty solmu palaa samalla tiedostolla: sama `APP_KEY` ja `NODE_HOME` tekevät siitä taas saman solmun. Kaksi palvelinta, joilla on sama `APP_KEY`, lasketaan yhdeksi solmuksi, joten älä koskaan aja molempia.

**Vapauta** päästää solmun menemään. Se lakkaa ottamasta ohjeita kotiinstanssilta eikä varmuuskopioi enää mitään kotiinstanssille. Sen varmuuskopiot jäävät paikoilleen, samoin jokainen kopio, jonka kotiinstanssi on hakenut. Sen tunnus vastaanottopalvelimella poistuu, ja kotiinstanssi lopettaa sen repositoryjen valvonnan. Jos solmu on poissa, kun vapautat sen, sen kortti näyttää tilaa **Vapautetaan**, kunnes solmu kuulee asiasta. Jos haluat kotiinstanssin suunnittelevan sitä taas, lisää se uutena solmuna kohdasta **Lisää**.

## Turvallisuus {#security}

Jos kotiinstanssi kaapataan, hyökkääjä hallitsee myös sen solmuja, ja palvelinsolmulla on palvelimensa Docker käytössään, mikä vastaa siellä root-oikeuksia. Suojaa kotiinstanssi salasanalla ja pidä se poissa internetistä. Jos solmu kaapataan, hyökkääjä ei saa muita solmuja eikä muiden solmujen repositoryja, eikä voi poistaa historiaa vastaanottopalvelimelta. Yksityiskohdat ovat kohdassa [Solmut tietoturvamallissa](configuration.md#nodes).

[Palautuspaketissa](offsite-recovery.md#recovery-kit) on luku **Solmut**, jossa on jokaisen solmun avain, sen restic-salasana ja sen repositoryt, joten voit palauttaa solmun tai sen varmuuskopiot pelkällä resticillä.
