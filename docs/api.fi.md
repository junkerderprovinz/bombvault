# API ja integraatiot

BombVaultissa on pieni HTTP-API skripteille, kojelaudoille ja kotiautomaatiolle. Se lukee samoja asioita, joita yleiskatsaus näyttää, ja voi käynnistää varmuuskopion. Kaikki muu, kuten palautukset, kopioiden poistaminen, asetukset ja [solmut](#nodes), pysyy käyttöliittymässä.

## Tokenit {#tokens}

Jokainen pyyntö tarvitsee API-tokenin, vaikka kirjautumissalasanaa ei olisi asetettu. Luo token kohdassa **Asetukset, Integraatiot, API-tokenit**:

1. Kirjoita nimi, joka kertoo, missä tokenia käytetään, esimerkiksi "Home Assistant" tai "Uptime Kuma".
2. Kytke **Salli varmuuskopioiden käynnistys** päälle, jos tokenin pitää voida käynnistää kopioita. Muuten se voi vain lukea.
3. Napsauta **Luo token**. Token näytetään kerran. BombVault säilyttää siitä vain sormenjäljen, joten kopioi se nyt.

Lähetä token otsakkeessa, joko `Authorization: Bearer <token>` tai `X-API-Key: <token>`. Token alkaa `bvapi_`. Se avaa vain API:n: MCP-avain ei toimi tässä, eikä token toimi MCP:lle.

Jokaisella tokenilla on ruutu, jossa näkyvät nimi, saako se käynnistää kopioita, neljä viimeistä merkkiä, milloin ja mistä sitä viimeksi käytettiin sekä tämän päivän kutsut. Ruudussa voit nimetä sen uudelleen, muuttaa sen oikeuksia, vaihtaa sen tai mitätöidä sen. **Loki** näyttää sen käynnistämät kopiot ja viimeisimmät kutsut. Kun palautat BombVaultin määritykset varmuuskopiosta, kaikki tokenit mitätöidään, koska kopiossa voi olla tokeneita, jotka mitätöit myöhemmin.

Ilman kirjautumissalasanaa jokainen, joka voi avata käyttöliittymän, voi myös luoda tokenin.

## Päätepisteet {#endpoints}

| Reitti | Mitä se palauttaa tai tekee | Token |
|---|---|---|
| `GET /api/v1/health` | Versio, instanssin nimi, onko varmuuskopio käynnissä ja mitä tämä token saa tehdä | luku |
| `GET /api/v1/status` | Suojauksen tila osioittain: viimeisin onnistunut kopio, odotettu väli, tarkistukset, seuraavat ajastetut ajot | luku |
| `GET /api/v1/activity` | Mitä on käynnissä juuri nyt, vaiheen ja prosentin kanssa | luku |
| `GET /api/v1/items` | Jokainen suojattu merkintä aikatauluineen, mitä kopio pysäyttää ja viimeisin kopio. `?domain=` yhdelle osiolle | luku |
| `GET /api/v1/runs` | Ajohistoria, uusimmat ensin. Suodattimet `limit`, `domain`, `item`, `status`, `kind`, `since` | luku |
| `GET /api/v1/anomalies` | Poikkeamat ja yhteenveto avoimista. Suodattimet `state`, `severity`, `domain`, `limit` | luku |
| `GET /api/v1/anomalies/{id}` | Yksi poikkeama | luku |
| `GET /api/v1/storage/{domain}` | Koon historia, kasvu viikossa ja vapaa tila osion jokaisessa repositoryssä | luku |
| `POST /api/v1/backups` | Varmuuskopioi yhden merkinnän (`{"domain":"containers","item":"plex"}`) tai koko osion (`{"domain":"vms"}`) | käynnistys |
| `POST /api/v1/backups/everything` | Ajaa Täysvarmuuskopion | käynnistys |
| `POST /api/v1/runs/{id}/cancel` | Peruu käynnissä olevan kopion, jonka tämä token käynnisti | käynnistys |

Osiot ovat `containers`, `vms`, `files`, `zfs`, `flash` ja `config`. Ajat ovat Unix-sekunteja. Vastaukset ovat samat kuin samannimisillä [MCP-työkaluilla](mcp.md#tools), joten ne pysyvät samoina.

Täällä käynnistetty kopio on sama kopio, jonka käyttöliittymä käynnistää: käynnissä oleva kontti pysäytetään, kunnes sen kopio on valmis. Pyyntö palaa heti, ja `/api/v1/activity` ja `/api/v1/runs` näyttävät, miten se etenee.

## Esimerkit {#examples}

```sh
# Miten varmuuskopiot voivat?
curl -s -H "Authorization: Bearer $BOMBVAULT_TOKEN" https://tower:3443/api/v1/status

# Varmuuskopioi yksi kontti nyt.
curl -s -X POST -H "Authorization: Bearer $BOMBVAULT_TOKEN" \
  -H "Content-Type: application/json" -d '{"domain":"containers","item":"plex"}' \
  https://tower:3443/api/v1/backups
```

BombVaultin omalla itse allekirjoitetulla varmenteella lisää `--cacert bombvault-cert.pem` (tiedosto saadaan MCP-kortin **Lataa varmenne** -painikkeesta) tai luotetussa verkossa `-k`.

## Virheet ja rajat {#errors}

Virhe palaa muodossa `{"error": {"code": "...", "message": "..."}}` vastaavalla tilakoodilla:

| Tila | Koodit | Merkitys |
|---|---|---|
| 400 | `invalid_argument`, `ambiguous` | Argumentti puuttuu tai on väärä |
| 401 | `no_token`, `invalid_token` | Ei tokenia, tai se ei ole aktiivinen |
| 403 | `not_permitted`, `forbidden_origin` | Token saa vain lukea, tai se ei käynnistänyt ajoa, tai pyyntö tuli sivulta, jolla on eri alkuperä |
| 404 | `not_found` | Tällaista merkintää, ajoa tai poikkeamaa ei ole |
| 409 | `busy`, `domain_off`, `nothing_to_back_up`, `not_running` | Jotain muuta on käynnissä, osio on pois päältä tai tehtävää ei ole |
| 429 | `throttled`, `rate_limited`, `cooldown`, `retention_guard` | Raja pidättää pyynnön. `Retry-After` kertoo, milloin voi yrittää uudelleen |

Käynnistyksiin pätevät samat rajat kuin [MCP:n kautta tehtyihin](mcp.md#starting-backups): 12 tunnissa tokenia kohti, 15 minuuttia saman merkinnän kahden käynnistyksen välillä, enintään 4 saman merkinnän käynnistystä 24 tunnissa sekä säilytyssuoja. Kolme viimeistä laskevat MCP:n ja API:n kautta sekä Home Assistantista tehdyt käynnistykset yhteen. Token voi tehdä 120 pyyntöä minuutissa. Viisi epäonnistunutta yritystä samasta osoitteesta lukitsee sen minuutiksi.

## OpenAPI {#openapi}

BombVault tarjoaa näiden reittien kuvauksen osoitteessa `/api/v1/openapi.json` (OpenAPI 3.1). Se ei vaadi tokenia. Lataa se Swagger UI:hin, Postmaniin tai koodigeneraattoriin.

## Solmut {#nodes}

[Solmuja](nodes.md) hoitavat reitit kuuluvat verkkokäyttöliittymään eivätkä yllä olevaan token-API:in. Kun kirjautumissalasana on asetettu, ne vaativat selainistunnon, joka on saatu kirjautumalla tähän instanssiin. API-token tai MCP-avain ei avaa niistä yhtäkään, pariutetut puhelimet eivät ulotu niihin, eikä `/api/v1/openapi.json` kuvaa niitä. Instanssista tulee solmu, kun se on liittynyt ryhmään kahdellatoista sanalla, katso [Solmun lisääminen](nodes.md#add). Skripti, joka muuttaa jotakin, lähettää `Content-Type: application/json`, kuten kaikkialla verkkokäyttöliittymässä.

| Reitti | Mitä se tekee |
|---|---|
| `GET /api/nodes` | Jokainen solmu: onko se verkossa, sen versio, varmuuskopioiden määränpää, kunkin osion aikataulu, viimeisin varmuuskopio, virheet ja avoimet poikkeamat. `kind` on `server` tai `computer`, `paired` on `phrase` tai `compose`, ja `planned` kertoo, suunnitteleeko kotiinstanssi sen varmuuskopiot |
| `GET /api/nodes/candidates` | Ryhmän tavoitettavissa olevat instanssit ja se, voiko kotiinstanssi ottaa kunkin hoitoonsa: `state` on `open`, `taken` toisella kotiinstanssilla, `yours` jo valmiiksi tai `standalone` instanssilla, jolla on omia solmuja |
| `POST /api/nodes` | Ottaa ryhmän instanssin solmuksi, esimerkiksi `{"memberId":"<member id>"}`. `name` on valinnainen, ja oletuksena on instanssin nimi ryhmässä. Omillaan toimiva instanssi pitää oman aikataulunsa, ja `planned` on false |
| `PUT /api/nodes/{id}/planned` | `{"planned":true}` antaa kotiinstanssin suunnitella solmun, `false` palauttaa solmun sen omaan aikatauluun. Solmu kuulee asiasta ensin |
| `POST /api/nodes/{id}/replace` | Antaa ryhmän toisen instanssin ottaa kadonneen solmun paikan, esimerkiksi `{"memberId":"<member id>"}`, ja antaa sille solmun avaimen. Kielletään, kun solmu on verkossa |
| `POST /api/nodes/{id}/compose` | Palauttaa compose-tiedostolla lisätyn solmun arvot `MODE`, `APP_KEY`, `NODE_HOME` ja `NODE_NAME`. Lauseella liittyneellä solmulla niitä ei ole, ja se vastaa `409` koodilla `node-paired-by-phrase` |
| `POST /api/nodes/{id}/placement` | Lähettää solmun varmuuskopiot johonkin paikkaan ja kertoo osioittain, tavoittiko solmu repositorynsa, kohteen kohdalla `warning`-kentän kanssa |
| `PUT /api/nodes/{id}/schedule` | Asettaa aikataulut, esimerkiksi `{"containers":"daily 03:00","files":"off"}`. Pois jätetty osio pitää aikataulunsa |
| `PUT /api/nodes/{id}/copy-onward` | Kytkee asetuksen **Kopioi muualle tämän instanssin varmuuskopioiden mukana** päälle tai pois, esimerkiksi `{"on":true}` |
| `DELETE /api/nodes/{id}` | Vapauttaa solmun. `told` kertoo, kuuliko solmu sen heti vai kuuleeko se palattuaan |
| `GET /api/nodes/routes` | Lista solmun omista reiteistä, joille kotiinstanssi välittää pyyntöjä |
| `GET`, `POST`, `PATCH /api/nodes/{id}/api/{path}` | Välittää pyynnön solmun reitille `/api/{path}`, kun reitti on listalla, ja palauttaa solmun JSON-vastauksen |
| `PUT /api/receiver/node-address` | Asettaa vastaanottopalvelimen kohdan **Osoite solmuille**, esimerkiksi `{"url":"https://backup.tower.example.org","caPem":""}`. Tyhjä `url` ottaa palvelimen pois solmujen käytöstä |

Kolme määränpäätä:

```json
{"kind": "receiver"}
{"kind": "location", "location": "<storage location id>", "signIn": "<sign-in id made for the node>"}
{"kind": "node", "address": "https://203.0.113.7:8443"}
```

Pyyntö reitille `/api/nodes/{id}/api/...` voi olla enintään 32 KiB. Reitti, joka ei ole listalla, vastaa `403`, solmu, joka ei ole vielä vastannut tai jota vapautetaan, `409` koodilla `node-not-adopted`, ja poissa oleva solmu `502` koodilla `node-away`. Esimerkiksi `GET /api/nodes/{id}/api/runs?limit=20` palauttaa solmun 20 viimeisintä ajoa, ja `POST /api/nodes/{id}/api/containers/nextcloud/backup` varmuuskopioi sen kontin `nextcloud`.

Solmulla `GET /api/group` nimeää kentässä `plannedBy` kotiinstanssin, joka suunnittelee sen, ja jättää kentän pois, kun solmu suunnittelee itse. Sen, kuka solmua suunnittelee, voi vaihtaa vain kotiinstanssissa.

## Home Assistant {#home-assistant}

BombVault voi näkyä Home Assistantissa laitteena MQTT-löydön kautta. Home Assistant tarvitsee MQTT-integraationsa ja välittäjän, esimerkiksi Mosquitto-lisäosan. Omaa komponenttia ei tarvita.

1. Avaa BombVaultissa **Asetukset, Integraatiot** ja kytke **Home Assistant** päälle **Palvelut**-kortissa. Välittäjän kentät tulevat sen alle.
2. Anna välittäjän osoite ja portti sekä käyttäjänimi ja salasana, jos se niitä pyytää. Kytke **Käytä TLS:ää** päälle, jos välittäjä käyttää TLS:ää, yleensä portissa 8883. Sen varmenteen on oltava voimassa antamallesi osoitteelle. Jos muutat osoitetta, porttia tai käyttäjänimeä, anna salasana uudelleen: BombVault ei anna tallennettua salasanaa toiselle välittäjälle tai käyttäjälle.
3. Napsauta **Tallenna**. Rivi näyttää, kun yhteys on muodostettu.

Laitteen nimi on BombVault tai BombVault, jonka perässä on instanssin nimi suluissa, ja sillä on nämä entiteetit:

| Entiteetti | Mitä se näyttää |
|---|---|
| Status | `ok`, `warning`, `overdue`, `failed` tai `off`, päällä olevista osioista huonoin. Ensimmäistä varmuuskopiotaan odottava osio lasketaan mukaan vasta, kun se on ollut ajoitettu, ja vain ajan tasalla oleva osio tekee tilaksi `ok`. `overdue` tarkoittaa yleiskatsauksen tapaan, että osion viimeisin varmuuskopio on yli kaksi väliä vanha |
| Running job | Mikä on nyt käynnissä, tai `idle` |
| Open anomalies | Montako poikkeamaa on avoinna |
| Next scheduled backup | Milloin seuraava ajastettu kopio alkaa |
| *Osio* last backup | Milloin osion viimeisin onnistunut kopio ajettiin |
| *Osio* last result | Miten sen viimeisin kopio päättyi |
| *Osio* repository free space | Vapaa tila siellä, missä sen ensisijainen repository on, jos BombVault pystyy lukemaan sen |
| Back up *osio* | Painike, joka varmuuskopioi koko osion |

Entiteettien nimet ovat englanniksi, koska Home Assistant ottaa ne sellaisina kuin BombVault ne lähettää. Jokainen päällä oleva osio saa omat entiteettinsä, ja pois kytketty osio menettää ne. Painikkeet tulevat näkyviin, kun kytket **Painikkeet käynnistävät varmuuskopioita** päälle. Uudessa asennuksessa se on pois. Painikkeisiin pätevät samat rajat kuin [API:n kautta tehtyihin käynnistyksiin](#errors). Lisäksi BombVault ottaa kerrallaan vastaan yhden painalluksen osiota kohden ja enintään kuusi minuutissa, ja se ohittaa painalluksen, jonka välittäjä on säilyttänyt retained-viestinä. Kuka tahansa, joka voi julkaista välittäjään, voi painaa niitä, joten suojaa välittäjä salasanalla.

BombVault lukee tilansa 15 sekunnin välein ja julkaisee sen, kun jokin on muuttunut, JSON-muodossa aiheessa `<etuliite>/<solmu>/state`. Etuliite on `bombvault`, kunnes muutat sen, ja solmu on lyhyt tunniste, jonka BombVault valitsee kerran. Löytöviestit menevät Home Assistantin oletusetuliitteeseen `homeassistant`. Molemmat säilytetään (retained). Viimeinen viesti (last will) merkitsee laitteen saavuttamattomaksi, jos BombVault pysähtyy ilmoittamatta. Kun kytket yhteyden pois, BombVault poistaa laitteen ja sen entiteetit Home Assistantista.

### Esimerkki: kortti ja hälytys {#home-assistant-example}

Home Assistant muodostaa entiteettien tunnukset nimistä, joten BombVault-laite saa tunnuksia kuten `sensor.bombvault_status`. Jos suluissa on instanssin nimi, se on myös tunnuksissa, joten tarkista ne ensin kohdasta **Developer Tools, States**. Kortti kojelaudalle:

```yaml
type: entities
title: Backups
entities:
  - sensor.bombvault_status
  - sensor.bombvault_running_job
  - sensor.bombvault_open_anomalies
  - sensor.bombvault_next_scheduled_backup
```

Automaatio, joka ilmoittaa puhelimeesi, kun tila muuttuu arvoon `failed` tai `overdue`:

```yaml
alias: BombVault needs you
trigger:
  - platform: state
    entity_id: sensor.bombvault_status
    to:
      - failed
      - overdue
action:
  - service: notify.mobile_app_my_phone
    data:
      message: "BombVault status: {{ trigger.to_state.state }}. Open the overview."
```

## Prometheus {#metrics}

Kun kytket **Tarjoa /metrics** päälle **Palvelut**-kortissa kohdassa **Asetukset, Integraatiot**, BombVault tarjoaa varmuuskopioiden tilan, koot ja aikaleimat Prometheukselle, Grafanalle tai Uptime Kumalle osoitteessa `/metrics` verkkokäyttöliittymän portissa. Se on oletuksena pois päältä. **Scrape-tunniste (valinnainen)** saa kaapijan lähettämään bearer-tokenin. Nimiöissä ei ole salaisuuksia eikä polkuja.

## Kojelautawidget {#dashboard-widget}

**Dashboard-widget**-kortti kohdassa **Asetukset, Integraatiot** luo vain luku -tokenin ja antaa osoitteen mille tahansa kojelaudalle, joka näyttää iframen, kuten Homepage, Organizr tai Heimdall. Osoite avaa pienen sivun osoitteessa `/widget`, jossa on vain live-toimintaloki. Token antaa pääsyn siihen lokiin eikä muuhun, ja **Poista käytöstä** peruu sen heti. Upotettu sivu on vain englanniksi.

## Löydä BombVault verkosta {#mdns}

BombVault ilmoittaa käyttöliittymänsä lähiverkossa mDNS:llä, joka on Bonjourin ja Avahin taustalla oleva protokolla. Selain löytää sen silloin osoitteesta `https://bombvault.local:3443` tai `HTTP_ONLY`-tilassa osoitteesta `http://bombvault.local:3000`, ja palveluselaimet listaavat sen verkkopalveluna alatyypillä `_bombvault`. TXT-tietueissa ovat versio ja polku. Kytkin on **Löydä verkosta** **Palvelut**-kortissa kohdassa **Asetukset, Integraatiot**, ja se on oletuksena päällä. Jos toinen laite käyttää jo nimeä, BombVault ottaa nimen `bombvault-2.local` ja niin edelleen, ja kortti näyttää saadun osoitteen. Kun BombVault pysähtyy tai kytket ilmoituksen pois, se kertoo siitä verkolle, ja selaimet poistavat merkinnän heti.

Se, ulottuuko ilmoitus verkkoosi, riippuu siitä, miten kontti on kytketty:

- **bridge**, Unraid-mallin oletus: ilmoitus jää Dockerin verkon sisälle, eikä kukaan lähiverkossa näe sitä. Avaa BombVault isännän osoitteella kuten ennenkin.
- **br0** tai muu macvlan- tai ipvlan-verkko: kontilla on oma osoite lähiverkossa, ja ilmoitus ulottuu sinne.
- **host**: ilmoitus lähtee isännän verkkoliitäntöjen kautta Unraidin oman ilmoituksen rinnalla. Dockerin ja libvirtin sillat jätetään pois.

Vain IPv4-osoitteet ilmoitetaan.
