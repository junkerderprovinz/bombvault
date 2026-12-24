# Aplicația Android

Aplicația Android face două lucruri și poți folosi unul sau pe amândouă. Face copii de siguranță ale telefonului însuși, cu aplicațiile și dosarele lui, și controlează instanțele BombVault din grupul tău. La prima deschidere te întreabă ce vrei: **Fă copie telefonului**, **Controlează o instanță** sau ambele. Pe celălalt îl poți adăuga mai târziu în setări.

Jos sunt filele **Prezentare**, **Copie**, **Restaurare**, **Istoric** și **Instanțe**. Prezentarea arată ultima copie și următoarea, cum stau instanțele tale și, la **Are nevoie de tine**, ce a mai rămas de făcut, de exemplu o cheie de recuperare pe care nu ai notat-o încă.

## Obținerea aplicației {#install}

- **Setări, Aplicații:** cardul aplicației Android oferă APK-ul pentru versiunea pe care o rulează serverul tău, cu un cod QR de scanat de pe telefon, și trimite la pagina F-Droid.
- **APK:** fiecare versiune are `bombvault-android.apk` pe pagina sa de release, iar [acest link](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) descarcă mereu cea mai nouă versiune. Are nevoie de Android 10 sau mai nou, iar Android întreabă o dată dacă aplicația cu care deschizi fișierul are voie să instaleze aplicații.
- **Google Play:** [BombVault pe Google Play](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). Este semnată cu aceeași cheie ca APK-ul, așa că una se instalează peste cealaltă.
- **F-Droid:** [BombVault pe F-Droid](https://f-droid.org/packages/bombvault.halleluja.design/). F-Droid construiește singur aplicația din codul sursă și o semnează cu propria cheie, așa că o versiune nouă ajunge acolo câteva zile mai târziu. Ca să treci între aplicația din F-Droid și APK, dezinstalează mai întâi cealaltă variantă.

Împerechează aplicația cu servere la versiunea 9.7.0 sau mai nouă. Un server cu o versiune mai veche poate fi în același grup, dar afișează telefonul ca pe o instanță obișnuită.

## BombVault pe telefon {#phone}

BombVault rulează chiar pe telefon și nu are nevoie de un server pentru asta. Este nevoie de un telefon ARM pe 64 de biți. restic și rclone vin odată cu aplicația, iar fiecare copie este criptată.

Cât timp BombVault rulează, vezi o notificare care are grijă ca Android să nu îl închidă. După o repornire a telefonului pornește singur din nou. Android întreabă o dată dacă aplicația poate trimite notificări.

### Loc de stocare {#storage}

Îl alegi în **Setări, Loc de stocare**:

- **Pe acest telefon:** un dosar din memoria telefonului, de pe un card SD sau de pe un stick USB.
- **În rețea:** SMB, SFTP sau WebDAV.
- **În cloud:** Google Drive, OneDrive, Dropbox și altele cu autentificare în browser, servicii precum MEGA și Proton Drive cu datele tale de conectare, altele cu o cheie API sau un token din contul tău, și Nextcloud, ownCloud, OpenCloud, OxiCloud sau Seafile pe serverul tău. Dacă folosești autentificarea în doi pași, la MEGA, Proton Drive, iCloud Drive și Internxt poți introduce și codul.
- **Stocare de obiecte:** Amazon S3, Backblaze B2, Azure Blob Storage, OpenStack Swift și multe altele, plus **S3 propriu** pentru orice alt serviciu care funcționează ca S3.

BombVault încearcă conexiunea înainte să salveze ceva, așa că o adresă sau o parolă greșită se vede imediat. Când locul se umple, prezentarea îți spune, iar **Fă loc** arată copiile pe care le poți șterge. Copiile protejate și cea mai nouă rămân mereu.

### Aplicații, dosare și planuri {#plans}

La **Copie** alegi aplicațiile și dosarele și ce altceva de pe telefon se mai copiază: rețelele Wi-Fi salvate, SMS-urile, jurnalul de apeluri și contactele. Planul principal copiază totul după programul pe care îl stabilești. Dacă vrei, așteaptă Wi-Fi, încărcătorul sau o baterie destul de încărcată. Poți adăuga planuri proprii pentru aplicații, dosare sau telefon și unul care șterge copiile aplicațiilor pe care le-ai scos de mult. Dala **Fă copie acum** din setările rapide pornește o copie fără să deschizi aplicația.

Cu root se copiază și permisiunile fiecărei aplicații. Atinge o aplicație din listă dacă vrei să le lași pe ale ei deoparte. Aplicațiile venite odată cu telefonul nu intră în copie. BombVault se lasă și pe sine deoparte, iar setările lui merg singure în copie.

SMS-urile, jurnalul de apeluri și contactele au nevoie și ele de root, pentru că aplicația nu cere de la Android niciuna dintre aceste permisiuni. Mesajele text primite și trimise se copiază, dar imaginile și celelalte atașamente nu. Contactele care țin de un cont, cum ar fi Google, revin odată cu sincronizarea lui, așa că BombVault le ia doar pe cele aflate numai pe telefon. Grupurile de contacte rămân deoparte.

Ultimele trei copii ale fiecărei aplicații și toate copiile unui dosar se păstrează până alegi în plan un număr al tău. În **Istoric** poți scrie o notiță la o copie și o poți proteja. O copie protejată rămâne, orice ar spune numărul.

Când o copie eșuează sau întârzie, BombVault te anunță printr-o notificare. Poți opri fiecare tip de notificare în setările aplicației, la Aspect. Dacă se copiază pe un stick sau pe un card care nu este introdus, copia programată așteaptă și pornește în cel mult un minut după ce îl introduci.

Cu root, BombVault oprește o aplicație cât timp îi citește datele, ca să nu se schimbe nimic pe parcurs. Pe Android 13 și mai nou, aplicația își păstrează alarmele și sarcinile programate. Pe versiunile mai vechi, Android le reține până deschizi din nou aplicația, așa că deschide acolo o dată aplicația de mesagerie și ceasul deșteptător după o copie.

### Acces {#access}

**Setări, Acces** arată ce are voie BombVault pe telefon:

- **Toate fișierele:** fără acest acces, BombVault nu îți vede dosarele. Android deschide pagina unde îl acorzi.
- **Root:** Android nu lasă nicio aplicație să citească datele alteia, așa că fără root se copiază doar aplicațiile în sine. Cu root vin și setările, conturile și jocurile salvate, la fel și rețelele Wi-Fi, SMS-urile, jurnalul de apeluri și contactele. Managerul tău de root te întreabă o dată, iar pe aceeași pagină poți opri rootul din nou. Unii manageri de root, cum ar fi APatch și KernelSU, nu întreabă. Permite mai întâi BombVault în lista lor de aplicații.
- **Shizuku:** instalează aplicațiile restaurate fără root și fără să te întrebe la fiecare. Îl pornești chiar tu după fiecare repornire a telefonului. Aplicația afișează edițiile dintre care poți alege și o deschide pe cea aleasă. Ultima versiune a lui [Shizuku](https://shizuku.rikka.app/download/) însuși a apărut în mai 2025. Fork-urile încă întreținute, precum [Shizuku-Next](https://github.com/rushiranpise/Shizuku-Next) și [cel al lui HSSkyBoy](https://github.com/HSSkyBoy/Shizuku), funcționează și ele și se potrivesc mai bine cu versiunile noi de Android.
- **Optimizarea bateriei:** oprește-o pentru BombVault, altfel Android poate opri o copie în timpul nopții.
- **Regulile de fundal ale telefonului:** telefoanele Xiaomi, OnePlus, OPPO, vivo, Huawei, Samsung și Asus au reguli proprii pentru aplicațiile din fundal. Butonul te duce acolo. Permite BombVault, altfel s-ar putea ca o copie programată să nu pornească.

### Cheia de recuperare {#key}

Cheia are douăsprezece cuvinte. Scrie-le pe hârtie la **Setări, Cheia de recuperare** și păstrează biletul într-un loc sigur. Fără ele nimeni nu poate deschide copia după ce telefonul s-a pierdut, nici măcar tu. Înainte să bifeze acest pas, aplicația îți cere trei dintre cuvinte.

### Restaurare {#restore}

La **Restaurare** alegi o copie și aduci înapoi totul, toate aplicațiile, toate dosarele sau elemente separate. Tu hotărăști ce părți ale unei aplicații revin și dacă merg în locul inițial sau într-un dosar ales de tine. Fără root, Android te întreabă la fiecare aplicație pe care o instalează, în afară de cazul în care rulează Shizuku.

Datele unei aplicații revin exact așa cum au fost copiate, iar ce a salvat aplicația de atunci se pierde. Fișierele din dosarele partajate ale unei aplicații, cum ar fi pozele dintr-o aplicație de mesagerie, rămân. Rețelele Wi-Fi revin pe Android 11 și mai nou. SMS-urile, apelurile și contactele se adaugă la ce este pe telefon și nimic nu apare de două ori.

Dacă o aplicație nu merge pe acest telefon, BombVault îți spune înainte să începi. Când reinstalezi o aplicație care mai are date într-o copie, o notificare îți propune să le aducă înapoi. Pentru asta e nevoie de root.

Cu root poți prelua și ID-ul de dispozitiv al aplicațiilor. Telefonul repornește atunci o dată la final.

### Mutarea pe un telefon nou {#move}

Instalează aplicația pe telefonul nou și atinge **Mută de pe un telefon vechi**. Introdu cardul SD sau stickul USB, ori conectează-te la locul unde se află copia. Scrie apoi cele douăsprezece cuvinte ale telefonului vechi. BombVault arată ce a găsit, iar tu aduci totul sau o selecție, împreună cu planurile și setările tale.

## Împerechere prin cod QR {#pairing}

1. Pe oricare server din grupul tău, deschide **Setări, Împerechere** și alege **Arată fraza**. Cele douăsprezece cuvinte apar cu un cod QR alături.
2. În aplicație, deschide **Setări, Instanțe** și atinge **Împerechează instanța**. Atinge **Scanează cod QR** și îndreaptă telefonul spre cod, sau lipește ori tastează cuvintele. Prima dată când deschizi scanerul, Android cere acces la cameră.
3. Telefonul așteaptă apoi în cardul **Așteaptă aprobarea** de la **Setări, Împerechere** pe serverele grupului. Apasă **Aprobă** pe unul dintre ele. Cuvintele singure nu lasă să intre niciun dispozitiv nou, vezi [Împerecherea instanțelor](offsite-recovery.md#pairing).

Telefonul intră în grup ca încă o instanță și primește toate serverele din el. Citește ce rulează pe fiecare server prin grup, fără autentificare, direct când ești acasă și prin releu când ești plecat. Felul în care funcționează grupul însuși este descris la [Împerecherea instanțelor](offsite-recovery.md#pairing).

Aplicația intră în grup prin releul acestuia, și acasă. Dacă releul instanțelor tale este pe **Auto-găzduit**, scanează codul: el conține adresa releului, iar cele douăsprezece cuvinte singure nu. Cu **Această instanță**, telefonul urmează instanțele tale pe acel releu și folosește **ParleyPort** cât timp releul nu funcționează.

**Anulează împerecherea**, lângă o instanță, o scoate de pe telefon. Când o scoți pe ultima, telefonul părăsește grupul.

## În afara casei {#away}

Aplicația încearcă mai întâi serverul la adresa lui proprie. Când aceasta nu răspunde, de exemplu în rețeaua mobilă, deschide în schimb interfața serverului prin releul grupului. Un server al grupului a cărui adresă aplicația încă nu o cunoaște se deschide la fel. Dacă nu răspunde nici adresa, nici releul, fila **Instanțe** îl arată ca **Inaccesibil**.

Prin releu, pagina ajunge la ce ajunge un telefon împerecheat acasă, așa cum este descris mai jos. Autentificarea cu parola și salvarea fișierelor funcționează doar la adresa proprie a serverului. Barele de progres se actualizează o dată la două secunde, nu continuu. Fișierele interfeței rămân pe telefon după prima vizită, deci vizitele următoare se încarcă mai repede. Un server mai vechi de 10.0.0 se deschide doar la adresa lui proprie.

Aplicația acceptă un răspuns doar dacă serverul l-a semnat cu cheia pe care aplicația a fixat-o la prima întâlnire cu acel server. Dacă serverul răspunde mai târziu cu altă cheie, aplicația îți arată amprenta noii chei, iar pagina se deschide doar după ce ai acceptat-o.

## Schimbarea instanței {#switch}

Fila **Instanțe** arată câte o instanță, cu sarcinile ei, ultimele rulări și starea ei, **Conectat** sau **Inaccesibil**. De acolo poți porni o sarcină sau anula una care rulează. Dacă ai mai multe instanțe, atinge numele de sus ca să schimbi.

Atinge **Deschide interfața completă** și paginile instanței se deschid într-o fereastră, acasă direct, iar în rest prin releu. Săgeata înapoi de lângă numele instanței o închide.

## Autentificat pe un telefon împerecheat {#sign-in}

Un telefon împerecheat cu grupul tău deschide fiecare dintre serverele lui deja autentificat. Înainte să încarce o pagină, cere acelui server o sesiune prin grup, iar un server acordă una doar unui membru care este telefon.

Un telefon împerecheat nu primește tot ce primește o parolă. Sesiunea lui ajunge la o listă fixă din ce arată aplicația: prezentarea, rulările și jurnalul de activitate, copiile de rezervă de privit, pornirea, verificarea și restaurarea, anomaliile, căutarea de actualizări și pagina Instanțe de privit, fără depozitele primite și sursele de preluare ale membrilor ei. Pe paginile copiilor de rezervă și ale elementelor poate și să pună un element în programare sau să-l scoată de acolo, să-l refuze, să eticheteze o copie de rezervă, să scoată instantaneele rămase ale unui arbore ZFS și să caute elemente în spațiul copiilor de rezervă. Adăugarea unui element rămâne la interfața web, pentru că elementul nou se alege dintre folderele serverului. Destinațiile, serverele ZFS și comenzile ajung la el fără adrese, fără date de autentificare și fără secrete.

O restaurare care înlocuiește originalul face mai întâi o copie de rezervă a stării curente: un container, o VM, un set de foldere, un stack Compose întreg cu folderul proiectului, un plugin de pe flash (se face copia flash-ului) și un dump de bază de date importat în baza de date în uz (se face copia containerului). Dacă acea copie nu reușește, nu se înlocuiește nimic. O restaurare într-un folder, la fel ca un dump de bază de date salvat într-un folder, ajunge într-un folder nou din folderul de restaurare setat la **Setări, Restaurare**, iar fereastra nu oferă altul.

La **Alte surse**, **Dintr-un folder vechi de copii** deschide depozitul altei instanțe cu cheia sau kitul ei de recuperare. Un depozit din rețea se deschide cu datele de autentificare pe care le introduci, folosite doar pentru acea sesiune și niciodată trimise înapoi. Un folder de pe server se deschide doar din interiorul folderului de restaurare, iar fiecare element revine ca fișiere într-un folder nou acolo: un container sau o VM nu se recreează de pe telefon. **Import din pluginul Appdata.Backup** și **Sarcini din Duplicati, Duplicacy sau Borg** au nevoie de o autentificare chiar pe server, pentru că citesc foldere de oriunde de pe server sau creează destinații și date de autentificare.

O anomalie confirmată sau marcată ca așteptată pe telefon păstrează copiile vechi pe care le reține până când cineva se autentifică cu parola și alege **Nu mai păstra copiile vechi** printre constatările închise. Cheile, kitul de recuperare, depunerile de chei, setările și ștergerea copiilor de rezervă rămân la o autentificare chiar pe server, iar orice altceva răspunde că are nevoie de acea autentificare. Prin releu se aplică aceeași listă, chiar și pe un server fără parolă.

Orice telefon pe care grupul l-a lăsat să intre se conectează singur, și nu există niciun comutator pentru asta. O resetare a parolei deconectează toate telefoanele, iar telefoanele se conectează apoi din nou singure. Ca să ții un telefon afară, elimină-l pe pagina Instanțe.

## Certificate {#certificates}

Un certificat autosemnat este acceptat o dată, după amprenta sa SHA-256. Aplicația te întreabă prima dată când deschizi interfața completă a serverului. Când serverul arată mai târziu un alt certificat, aplicația te avertizează și îl deschide doar după ce ai acceptat noul certificat.

## Telefonul pe pagina Instanțe {#instances}

Telefonul primește propriul card pe pagina Instanțe a fiecărui server din grup, marcat ca aplicație Android și cu numele pe care telefonul îl are în setările Android. Nu are fișă de evaluare, pentru că telefonul își ține copiile pentru el. **Elimină** îl scoate de pe pagină și îi încheie imediat sesiunea, la fel ca dezactivarea lui **Interoghează această instanță** la **Monitorizare** în detaliile lui. **Elimină** retrage și autentificarea pe care telefonul a primit-o pentru serverul receptor al acestui server. Copiile lui rămân acolo, iar după ce activezi din nou telefonul, acesta se poate conecta la serverul receptor din prezentarea lui. Dacă doar dezactivezi un telefon, el păstrează această autentificare. Telefonul cunoaște în continuare cuvintele, așa că reapare când i se deschide aplicația, dar dezactivat, și nu primește nicio sesiune până când cineva îl activează. Pentru un telefon pierdut elimină-i cardul pe fiecare server sau lasă fiecare instanță să aleagă **Părăsește grupul** și împerechează-le din nou cu cuvinte noi. Părăsirea grupului retrage și autentificările tuturor telefoanelor lui la serverele receptoare.

Un telefon împerecheat înainte de 10.0.0 începe să-și semneze apelurile la prima vizită după actualizare, iar fiecare server păstrează prima cheie pe care o primește pentru telefon. Dacă altcineva care cunoaște cuvintele grupului ajunge primul în timp ce telefonul este offline, serverul acela respinge telefonul din acel moment, iar aplicația nu-l mai poate deschide prin relay. Ca să rezolvi, autentifică-te pe serverul respectiv într-un browser, alege **Uită cheia** pe cardul telefonului din pagina Instanțe, apoi **Confirmă uitarea**, și deschide din nou aplicația. Serverul preia cheia proprie a telefonului la următorul apel. Dacă telefonul este respins din nou, altcineva are cuvintele: lasă fiecare instanță să aleagă **Părăsește grupul** și împerechează-le din nou cu cuvinte noi, ca în cazul unui telefon pierdut.

## Noduri {#nodes}

[Nodurile](nodes.md) se administrează din interfața web. Sesiunea unui telefon împerecheat nu ajunge la ele, așa că aplicația nu arată carduri de noduri pe pagina Instanțe, nici cardul **Noduri** în prezentare, nici secțiuni de noduri la **Copii de rezervă**, iar **Arată fraza** din fereastra **Adaugă** răspunde că are nevoie de o autentificare chiar pe server. Deschide serverul într-un browser și autentifică-te cu parola ca să adaugi un nod, să schimbi unde merg copiile lui sau să restaurezi unul dintre elementele lui.

## Setări {#settings}

Rotița deschide setările aplicației. Pe lângă locul de stocare, program, cheia de recuperare, acces și instanțe, găsești acolo:

- **Aspect:** luminos sau întunecat, culori, colțuri, etichete, animații și altele. Aspectul ține doar de acest telefon și lasă instanțele tale așa cum sunt. Tot aici readuci și anunțurile închise.
- **Blocare aplicație:** cere blocarea ecranului când deschizi aplicația, cu amprentă sau față dacă vrei, și din nou după timpul pe care îl alegi.
- **Dala „Fă copie acum”:** pune dala în setările rapide.
- **Copie de siguranță a setărilor:** salvează instanțele tale și setările aplicației într-un fișier și le aduce înapoi. Cu o parolă, tot fișierul este criptat și poate conține datele tale de conectare. Înainte să înlocuiască ceva, aplicația arată ce conține fișierul. Cardul **Copii automate** scrie singur un astfel de fișier la câteva zile și păstrează câte alegi tu.
- **Info:** versiunea, **Noutăți**, componentele și un **Raport de erori** de salvat ca fișier ZIP când ceva nu merge. Nu conține nicio parolă, nicio cheie și nicio frază.

Aplicația vorbește limba telefonului tău.

## Descărcări și încărcări {#files}

Sesiunea unui telefon împerecheat salvează un singur fel de fișier: un dump de bază de date se descarcă în dosarul Descărcări al telefonului când aplicația deschide serverul la adresa lui proprie. Pentru tot restul, autentifică-te mai întâi cu parola la adresa proprie a serverului. După o astfel de autentificare, exporturile, kiturile de recuperare și arhivele ZIP ale flash-ului ajung în dosarul Descărcări al telefonului, ca dintr-un browser, iar un import de setări deschide selectorul de fișiere al telefonului. Prin releu nu se salvează niciun fișier.

## Pe un ecran tactil {#touch}

Sub un deget nu există hover, așa că un control se estompează cât timp este ținut apăsat, iar un buton cu logoul unei mărci se aprinde în culoarea acelei mărci până când degetul se ridică. O apăsare lungă pe un buton contează ca o atingere lentă și nu deschide niciun meniu de link. O atingere pe un buton estompat arată de ce este estompat, până când atingi în altă parte.

## Sau într-un browser {#browser}

Chrome și Edge pot instala interfața web BombVault ca aplicație în propria fereastră, pe telefon la fel ca pe calculator. Nimic nu este păstrat în cache, așa că o actualizare apare imediat.

## Confidențialitate {#privacy}

Aplicația nu are conturi, publicitate sau statistici de utilizare. Rulează în fundal doar ca să facă o copie a telefonului, dacă ai cerut asta. [Politica de confidențialitate](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) a aplicației arată ce stochează și ce trimite și unde.
