# Noduri

Un nod este un alt BombVault care s-a alăturat celui al tău cu fraza de douăsprezece cuvinte, de exemplu pe un VPS, pe un server mic la un prieten sau pe un computer cu [aplicația desktop](desktop.md). BombVault-ul căruia i s-a alăturat, numit pe această pagină **instanța-mamă**, îi poate planifica copiile: ce copiază, când și unde merg copiile. Îl administrezi din interfața web a instanței-mamă, lângă propriile elemente.

![Cardul nodului vps-falkenstein pe pagina Instanțe: Conectat, versiunea lui, copiile lui pe serverul receptor și când face copii fiecare secțiune.](assets/screenshots/nodes/card-dark.png#only-dark)
![Cardul nodului vps-falkenstein pe pagina Instanțe: Conectat, versiunea lui, copiile lui pe serverul receptor și când face copii fiecare secțiune.](assets/screenshots/nodes/card-light.png#only-light)

## Cum funcționează {#how-it-works}

- **Nodul își face singur cheia.** Când instanța-mamă îl preia, nodul creează cheia din care derivă legătura și copiile lui și îi dă instanței-mamă o copie prin grup, sigilată astfel încât numai ea o poate deschide. Cu această copie, instanța-mamă ajunge la nod și îi deschide copiile de rezervă.
- **Nodul nu are nevoie de niciun port deschis.** Instanța-mamă și nodul vorbesc prin relay, pe o legătură privată a lor. Instanța-mamă pornește fiecare apel și îl semnează, iar nodul nu cere nimic de la ea în afară de salutul lui. Singura destinație care are nevoie de un port deschis este [păstrarea copiilor pe nod](#keep-on-node).
- **Copiile de rezervă nu trec niciodată prin relay.** Nodul le trimite direct la locul ales: la serverul receptor al instanței-mamă, la una dintre destinațiile ei sau la un rest-server de pe nodul însuși.
- **Instanța-mamă planifică copiile nodului.** Cât timp instanța-mamă planifică un nod, îi pornește copiile, urmărește cum merg și trimite alertele. Cu **Lasă acest server să planifice** oprit, nodul rămâne membru al grupului și face copii după propriul plan.
- **Un server face copii ale containerelor și ale seturilor de foldere, un computer face copii ale folderelor.** VM-urile, unitatea flash, seturile de date ZFS și auto-backupul rămân la instalările complete.
- **Nodurile adăugate cu un fișier compose funcționează în continuare.** Un astfel de nod își păstrează `APP_KEY` și `NODE_HOME`, iar pagina aceasta i se aplică și lui. Nodurile noi se alătură cu fraza.

Legătura folosește relay-ul propriu al instanței-mamă când grupul ei are unul, iar altfel relay-ul proiectului.

## Înainte să începi {#before-you-start}

- **O parolă de conectare pe instanța-mamă.** Cele douăsprezece cuvinte apar numai după ce te autentifici din nou cu parola, vezi [Autentificare](configuration.md#login). Eliberarea unui nod și deschiderea elementelor lui cer și ele o autentificare.
- **BombVault pe noua instanță.** Pe un server, instalează-l cum descrie [Primii pași](getting-started.md#generic-docker-host). Pe un computer cu Windows sau Linux, instalează [aplicația desktop](desktop.md#install). Un BombVault care are propriile noduri nu poate deveni el însuși nod.
- **Un loc pentru copii**, unul dintre cele trei de la [Unde merg copiile](#placement). Serverul receptor este alegerea cea mai sigură, pentru că nodul nu poate șterge nimic acolo.

## Adăugarea unui nod {#add}

1. Pe instanța-mamă, deschide **Instanțe** și alege **Adaugă** jos în dreapta.
2. **Tip.** Alege **Server cu BombVault** sau **Computer** și alege **Înainte**. Cât timp secțiunea **Seturi de date ZFS** este pornită, fereastra oferă și **Server ZFS**, care nu rulează BombVault și este accesat prin SSH, vezi [Trimitere către un server ZFS](zfs-datasets.md#replica-push).
3. **Frază.** Alege **Arată fraza** și autentifică-te din nou dacă instanța-mamă îți cere. Apar cele douăsprezece cuvinte, iar **Copiază** le pune în clipboard. Dacă instanța-mamă nu este încă în niciun grup, alege în schimb **Generează frază**. Apoi introdu cuvintele pe noua instanță:

    - **Pe un server**, deschide acolo interfața web a BombVault, mergi la **Setări, Împerechere**, alege **Introdu frază** și introdu cele douăsprezece cuvinte.
    - **Pe un computer**, alege **Conectează la serverul meu** la prima pornire a aplicației desktop sau, mai târziu, **Introdu frază** la **Setări, Împerechere**, vezi [Alăturarea la un server](desktop.md#join).

    Fereastra așteaptă cu **Se așteaptă alăturarea serverului…** și apoi spune **vps-helsinki s-a alăturat acestui server.** Alege **Înainte**.

4. **Planificare.** **Lasă acest server să planifice** este pornit. Alege unde merg copiile și completează ce cere locul respectiv. **Face copii zilnic la** este ora la care pornesc ambele secțiuni. Instanța-mamă propune o jumătate de oră după copiile propriilor ei containere, ca să nu ajungă amândouă la aceleași discuri deodată. Mai târziu poți da fiecărei secțiuni propriul plan, pe card.

    ![Pasul Planificare: serverul receptor ales, Adresă pentru noduri completată cu o adresă https și Face copii zilnic la 03:00.](assets/screenshots/nodes/add-placement-dark.png#only-dark)
    ![Pasul Planificare: serverul receptor ales, Adresă pentru noduri completată cu o adresă https și Face copii zilnic la 03:00.](assets/screenshots/nodes/add-placement-light.png#only-light)

5. Alege **Gata**. Instanța-mamă salvează planul, îi spune nodului unde merg copiile lui, verifică dacă ajunge la ele și spune **Copiile de rezervă merg la https://backup.tower.example.org.**

Cu **Lasă acest server să planifice** oprit, după **Gata** nodul rămâne membru al grupului și continuă după propriul plan. Cardul nodului are același comutator, ca să pornești planificarea mai târziu. Cât timp instanța-mamă planifică nodul, programarea proprie a nodului sare peste containerele și folderele lui, iar instanța-mamă le pornește în schimb.

Un computer funcționează la fel, cu două diferențe: face copii doar ale folderelor, așa că **Face copii zilnic la** îi pornește folderele, și nu își poate păstra singur copiile. Dacă adresa serverului receptor funcționează doar în rețeaua ta de acasă, pasul îți spune asta. Un laptop plecat de acasă își amână atunci copiile până ajunge din nou acasă sau se conectează printr-un VPN.

### Exemplu: un VPS care face copii pe serverul receptor {#example-vps}

Instanța-mamă este o stație Unraid numită `tower`, care rulează [serverul receptor](offsite-recovery.md#receiving-server). Un reverse proxy îl publică drept `https://backup.tower.example.org`. VPS-ul `vps-helsinki` rulează Nextcloud și Caddy, cu datele lor în `/srv/appdata`.

1. Pe VPS, pornește BombVault cu fișierul compose generic, cu volumul Host Data și `HOST_SOURCE_ROOT` setate la `/srv/appdata` și cu un `APP_KEY` propriu, vezi [Singura setare obligatorie](getting-started.md#the-one-required-setting). Portul este legat la `127.0.0.1`, așa că interfața web rămâne departe de internet:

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

2. `docker compose up -d`, apoi deschide un tunel cu `ssh -L 3443:localhost:3443 vps-helsinki` și deschide `https://localhost:3443` pe computerul tău.
3. Pe `tower`: **Instanțe**, **Adaugă**, **Server cu BombVault**, **Înainte**, **Arată fraza**. Pe VPS: **Setări, Împerechere**, **Introdu frază** și introdu cele douăsprezece cuvinte.
4. Câteva secunde mai târziu, fereastra de pe `tower` spune **vps-helsinki s-a alăturat acestui server.** Alege **Înainte**.
5. Alege **Serverul receptor al acestei instanțe** și scrie `https://backup.tower.example.org` la **Adresă pentru noduri**. Containerele instanței-mamă fac copii la 02:30, așa că fereastra propune 03:00. Păstrează ora și alege **Gata**.
6. La 03:00 instanța-mamă pornește copiile nodului. A doua zi dimineață, cardul lui `vps-helsinki` din **Instanțe** îi arată ultima copie, iar **Copii de rezervă** îi listează containerele într-o secțiune proprie.

Cum sunt găsite datele unui container pe o gazdă Docker obișnuită este descris la [Detectarea surselor de backup](configuration.md#backup-source-detection).

## Unde merg copiile {#placement}

Fiecare nod are o singură destinație pentru ambele secțiuni. **Schimbă destinația** de pe cardul lui o schimbă după ce nodul e online. Locul nou primește depozite noi, iar copiile din locul vechi rămân unde sunt.

### Serverul receptor al acestei instanțe {#to-receiver}

Nodul scrie pe serverul receptor al instanței-mamă în mod append-only: poate adăuga copii, dar nu poate șterge niciuna. Primește acolo o autentificare proprie, numită după nod, și câte un depozit pe secțiune, în propriul folder. Instanța-mamă își adaugă cheia în fiecare depozit și face singură curățenie în ele, pentru că nodul nu poate.

Dacă instanța-mamă nu rulează încă un server receptor, pasul spune asta și oferă **Configurează serverul receptor**. Instanța-mamă nu are nevoie de niciun grup pentru asta. Alege un folder pe o partajare și un port, apasă **Configurează și continuă**, apoi **Gata** când fereastra arată serverul, iar pasul continuă cu el. Detaliile sunt la [Server receptor](offsite-recovery.md#receiving-server).

Nodul ajunge la server la **Adresă pentru noduri**, pe care o setezi la pasul Planificare sau în fereastra **Server receptor**. De obicei un nod trimite din internet, așa că adresa trebuie să fie una dintre acestea:

- `https://`, de exemplu în spatele unui reverse proxy, al lui Pangolin sau al unui tunel. Când serverul arată un certificat propriu în locul unuia de la o autoritate publică, lipește-l în format PEM la **Certificat**.
- `http://` cu o adresă IP privată, de exemplu `10.0.0.5` pe o legătură WireGuard sau `100.101.102.103` în Tailscale.

Un `http://` simplu spre o adresă publică este refuzat, pentru că nodul și-ar trimite copiile prin internet necriptate. Când schimbi adresa, instanța-mamă anunță fiecare nod de pe receptor, iar un nod care lipsește află când revine.

### O destinație {#to-location}

Nodul scrie într-una dintre destinațiile instanței-mamă la care ajunge el însuși: un serviciu S3 sau un server REST, prin `https://` sau la o adresă privată. Depozitele lui se află acolo în `bombvault-node-<node id>-containers` și `bombvault-node-<node id>-files`.

Nodul se conectează cu o [autentificare salvată](offsite-recovery.md#sign-ins) făcută pentru el, care trebuie să fie diferită de cea cu care scrie instanța-mamă în destinație. Adaug-o întâi dacă fereastra spune că nu există niciuna. Cu această autentificare, nodul poate de obicei să șteargă ce se află în destinație, spre deosebire de serverul receptor, iar fereastra îți spune asta.

### Păstrează-le pe nod {#keep-on-node}

Nodul își păstrează singur copiile, în spatele unui rest-server propriu în mod append-only, iar instanța-mamă preia o copie a fiecărei secțiuni în propria stocare. Se potrivește unui server căruia instanța-mamă nu îi poate oferi un loc. Este singura destinație care are nevoie de un port deschis, iar un computer nu o oferă.

![Pasul Planificare cu Păstrează-le pe nod ales, adresa https://203.0.113.7:8443 și nota despre portul deschis.](assets/screenshots/nodes/add-keep-dark.png#only-dark)
![Pasul Planificare cu Păstrează-le pe nod ales, adresa https://203.0.113.7:8443 și nota despre portul deschis.](assets/screenshots/nodes/add-keep-light.png#only-light)

1. La **Adresa nodului**, scrie unde ajunge instanța-mamă la nod: adresa lui publică și un port liber, de exemplu `https://203.0.113.7:8443`, fără niciun folder după el. Folosește `http://` doar cu o adresă privată, ca mai sus.
2. Nodul pornește containerul `bombvault-node-rest-server` pe acel port, cu depozitele în folderul `bombvault-node` din Host Data. Cu `https://`, face un certificat pentru acea adresă, iar instanța-mamă îl fixează.
3. Lasă portul să treacă prin firewall-ul nodului, ca instanța-mamă să ajungă la el. Un port ținut de alt container de pe nod este refuzat, cu numele acelui container.

Instanța-mamă preia o secțiune imediat după ce se termină copiile ei pe nod, iar ca rezervă în fiecare oră, la și un sfert, chiar și cu **Preluare** oprită. Ce a preluat rămâne la instanța-mamă ca orice [copie preluată](offsite-recovery.md#receiver), chiar și după ce nodul dispare. Nodul își curăță singur depozitele când i se cere, pentru că rest-server-ul lui nu acceptă ștergeri, iar seturile lui de foldere lasă deoparte folderul `bombvault-node`, ca să nu-și copieze niciodată propriile copii.

### Copii off-site împreună cu cele ale instanței-mamă {#copy-onward}

Pornește **Copiază în afara locației împreună cu copiile acestei instanțe** la pasul Planificare sau la **Schimbă destinația**, iar instanța-mamă copiază containerele și seturile de foldere ale nodului la destinațiile la care copiază propriile ei Containere și Foldere, după același plan. Nodul nu are nevoie pentru asta de un folder propriu sau de un plan de copiere propriu.

- Copiile stau în aceleași depozite ca și copiile instanței-mamă, sub gazda nodului. Regulile instanței-mamă de la destinație le lasă în pace, iar instanța-mamă le păstrează după regula nodului, aceeași după care [face curățenie în copiile nodului](#schedule).
- Instanța-mamă citește depozitele nodului cu propria ei cheie și scrie cu propriile ei credențiale pentru destinație. Nodul nu primește credențiale noi, iar serverul receptor rămâne append-only. La un nod care își păstrează singur copiile, instanța-mamă copiază ce a preluat.
- Depozitele nodului au setări de chunker proprii, așa că copiile lor împart puține date cu cele ale instanței-mamă la destinație.
- La o destinație append-only nu se face curățenie, ca la copiile proprii ale instanței-mamă. Un [depozit comun](offsite-recovery.md#shared-repository) nu primește copii ale unui nod, pentru că proprietarul lui face curățenie în el după regulile serverelor grupului.
- Cardul arată **Copiile merg la** și destinațiile. O copie care eșuează este o eroare pe card și trimite o alertă, vezi [Urmărirea nodurilor](#watch).
- Oprit, instanța-mamă nu mai copiază nimic. Copiile care există deja rămân, iar regulile instanței-mamă le lasă în continuare în pace.

#### Exemplu: un VPS copiat în B2 împreună cu containerele instanței-mamă {#example-copy-onward}

`tower` păstrează la **Cât timp se păstrează** 7 copii ale fiecărui container și își copiază Containerele într-un bucket B2 în fiecare noapte la 04:00. Bucket-ul păstrează ultimele 14. `vps-helsinki` face copii pe serverul receptor al lui `tower`, unde se face curățenie în copiile lui după aceleași 7. Cu comutatorul pornit, `tower` copiază la 04:00 și containerele VPS-ului în bucket. Bucket-ul ține atunci 14 copii ale fiecărui container de pe `tower` și 7 ale fiecărui container al VPS-ului.

## Când fac nodurile copii {#schedule}

Programarea fiecărui nod pe care îl planifică este a instanței-mamă. Cardul arată un plan pentru fiecare secțiune, de exemplu **Containere** *zilnic la 2:00* și **Foldere** *săptămânal (dum.) la 4:00*, iar cardul unui computer arată doar **Foldere**. Un clic deschide același editor ca la [Programări](schedules.md#plans), iar o schimbare se salvează imediat.

![Planul containerelor unui nod, deschis de pe cardul lui, cu Oprit, Zilnic, Săptămânal, La fiecare N zile și Cron.](assets/screenshots/nodes/schedule-dark.png#only-dark)
![Planul containerelor unui nod, deschis de pe cardul lui, cu Oprit, Zilnic, Săptămânal, La fiecare N zile și Cron.](assets/screenshots/nodes/schedule-light.png#only-light)

- **Un nod care a lipsit** pornește copiile ratate imediat ce revine. Instanța-mamă verifică la fiecare cinci minute. La fel face un computer care a fost oprit sau în repaus.
- **Un nod ocupat** este întrebat din nou cinci minute mai târziu.
- **Un computer amână o copie programată** cât timp merge pe baterie, este într-o rețea cu trafic contorizat, a fost pus pe pauză de cineva de la el sau nu ajunge la locul unde merg copiile lui. Cardul lui arată atunci **Copia de rezervă așteaptă** cu motivul, de exemplu **Pe baterie**, lângă **Ultima copie de rezervă**.
- **Cât timp instanța-mamă face curățenie** în copiile vechi ale unui nod, nodul nu pornește nimic până nu termină ea. Pe serverul receptor și pe nodul însuși, această fereastră se deschide în fiecare duminică la 03:00 și durează cel mult șase ore. La o destinație, urmează planul de copii off-site al instanței-mamă pentru acea destinație. Instanța-mamă păstrează copiile după propria regulă a secțiunii la **Cât timp se păstrează** sau după regula destinației, acolo unde are una.
- **În lista de rulări a nodului**, copiile și restaurările pornite de instanța-mamă apar ca pornite de instanța-mamă.

## Urmărirea nodurilor {#watch}

Cardul **Noduri** din prezentare îți rezumă nodurile: câte sunt conectate și care au erori sau anomalii deschise ori sunt inactive. Apare de îndată ce ai un nod. Un clic duce la **Instanțe**, unde fiecare nod are cardul lui cu ultima copie și erorile.

![Cardul Noduri din prezentare: unul din trei noduri conectat, două erori, o anomalie și un nod inactiv.](assets/screenshots/nodes/overview-card-dark.png#only-dark)
![Cardul Noduri din prezentare: unul din trei noduri conectat, două erori, o anomalie și un nod inactiv.](assets/screenshots/nodes/overview-card-light.png#only-light)

Instanța-mamă trimite o singură alertă pe episod prin [canalele ei de notificare](notifications.md), iar următoarea abia după ce acel episod s-a încheiat:

- **O copie a eșuat**, de exemplu *BombVault: vps-helsinki: backup failed*, cu elementul și motivul. O copie ulterioară reușită a acelui element încheie episodul.
- **Nodul nu poate fi contactat**, de exemplu *BombVault: vps-helsinki is out of reach*. Instanța-mamă așteaptă cât cel mai scurt comutator de om mort de pe depozitele nodului, 26 de ore dacă nu îl schimbi, sau 6 ore cât timp nodul nu are încă o destinație.
- **O copie off-site a eșuat**, de exemplu *BombVault: vps-helsinki: off-site copy failed*, când instanța-mamă nu a putut copia copiile nodului la una dintre destinațiile ei. Următoarea copie care reușește încheie episodul.

Supravegherea receptorului pe instanța-mamă se ocupă și de fiecare depozit al unui nod, cu un comutator de om mort și un `restic check` zilnic la 04:00, vezi [Receptor și preluator](offsite-recovery.md#receiver).

## Elementele unui nod {#entries}

La **Copii de rezervă**, listele Containere și Foldere au câte o secțiune pentru fiecare nod, sub propriile tale elemente, iar un computer are una doar în lista Foldere. Containerul propriu al nodului este lăsat deoparte. **Copiază acum** din meniul unui element îi pornește copia pe nod, iar **Deschide** îi deschide pagina.

În secțiunea unui nod din lista Foldere, **Adaugă set de foldere** adaugă un set de foldere pe nod, iar **Editează** din meniul unui set îl schimbă. Ambele deschid aceeași fereastră ca pentru propriile tale seturi. Selectorul de foldere din ea răsfoiește folderele nodului, dar nu creează foldere noi acolo.

![Secțiunea nodului vps-falkenstein din lista Containere: nextcloud, nextcloud-db, caddy și uptime-kuma.](assets/screenshots/nodes/backups-section-dark.png#only-dark)
![Secțiunea nodului vps-falkenstein din lista Containere: nextcloud, nextcloud-db, caddy și uptime-kuma.](assets/screenshots/nodes/backups-section-light.png#only-light)

Pagina unui element de pe nod arată **Pe** și numele nodului și îi listează copiile. **Restaurare** la una dintre ele restaurează elementul pe nod și înlocuiește ce se află acolo acum. Un container este oprit pentru asta, ca la instanța-mamă.

![Pagina lui nextcloud pe vps-falkenstein, cu copiile lui și un buton Restaurare lângă fiecare.](assets/screenshots/nodes/entry-dark.png#only-dark)
![Pagina lui nextcloud pe vps-falkenstein, cu copiile lui și un buton Restaurare lângă fiecare.](assets/screenshots/nodes/entry-light.png#only-light)

Prin instanța-mamă ajungi la o listă fixă de rute proprii ale nodului: containerele, seturile de foldere, rulările și anomaliile lui, plus copierea și restaurarea lor. Setările, cheile și stocarea nodului rămân în afara accesului, iar nimic de pe acea listă nu șterge. Vezi [Noduri în API](api.md#nodes).

## Reconectare și eliberare {#replace-release}

**Conectează din nou** pe cardul unui nod arată din nou cele douăsprezece cuvinte, după o autentificare cu parola. Folosește-l când nodul a fost instalat din nou, pe același server sau pe altul: instalează acolo BombVault, introdu cuvintele la **Setări, Împerechere** și oprește serverul vechi dacă mai rulează. Nodul își primește înapoi cheia prin legătura grupului și își găsește copiile. Instanța-mamă păstrează pentru fiecare nod seturile de foldere, containerele cu tot ce trebuie ca să fie refăcute și rulările și îi dă înapoi toate acestea înainte de următoarea copie, așa că nodul poate restaura un container care nu mai există. Pe un server nou, un nod care își păstrează singur copiile pornește cu depozite goale. Copiile lui de dinainte rămân în cele preluate de instanța-mamă.

Un BombVault care a rulat singur înainte să ia locul nodului continuă după propriul plan, iar cardul lui arată că așteaptă să fie planificat. Imediat ce pornești **Lasă acest server să planifice**, copiile lui merg acolo unde mergeau cele ale nodului vechi, iar instanța-mamă îi dă înapoi ce a păstrat.

Un nod adăugat cu un fișier compose revine cu același fișier: același `APP_KEY` și același `NODE_HOME` îl fac din nou același nod. Două servere cu același `APP_KEY` contează ca un singur nod, așa că nu le rula niciodată pe amândouă.

**Eliberează** lasă un nod să plece. Nu mai primește comenzi de la instanța-mamă și nu mai face nicio copie pentru ea. Copiile lui rămân unde sunt, la fel ca fiecare copie preluată de instanța-mamă. Autentificarea lui pe serverul receptor dispare, iar instanța-mamă nu-i mai urmărește depozitele. Un nod care lipsește când îl eliberezi își păstrează cardul ca **Se eliberează** până află. Ca instanța-mamă să-l planifice din nou, adaugă-l cu **Adaugă** ca nod nou.

## Securitate {#security}

Dacă instanța-mamă este preluată, atacatorul îi controlează și nodurile, iar un nod server ține Docker-ul serverului lui, adică root acolo. Protejează instanța-mamă cu o parolă și ține-o departe de internet. Dacă un nod este preluat, atacatorul nu obține alt nod sau depozitul altui nod și nu poate șterge istoricul de pe serverul receptor. Detaliile sunt la [Noduri în modelul de securitate](configuration.md#nodes).

[Kitul de recuperare](offsite-recovery.md#recovery-kit) are un capitol **Noduri** cu cheia fiecărui nod, parola lui restic și depozitele lui, ca să poți readuce un nod sau să-i restaurezi copiile cu restic simplu.
