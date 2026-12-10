# Aplicația Android

Aplicația Android pune pe telefon toate serverele BombVault din grupul tău. Pornește cu o listă a serverelor tale, cu jurnalul de activitate al tuturor deasupra, aceleași rânduri pe care le arată prezentarea, și deschide vizualizarea pentru telefon a serverului pe care îl atingi. Aplicația nu face ea însăși niciun backup.

![Ecranul de start al aplicației: jurnalul de activitate al tuturor serverelor deasupra, apoi lista serverelor.](assets/screenshots/android/start-dark.png#only-dark)
![Ecranul de start al aplicației: jurnalul de activitate al tuturor serverelor deasupra, apoi lista serverelor.](assets/screenshots/android/start-light.png#only-light)

## Obținerea aplicației {#install}

- **Setări, Aplicații:** cardul aplicației Android oferă APK-ul pentru versiunea pe care o rulează serverul tău, cu un cod QR de scanat de pe telefon, și trimite la pagina F-Droid.
- **APK:** fiecare versiune are `bombvault-android.apk` pe pagina sa de release, iar [acest link](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) descarcă mereu cea mai nouă versiune. Are nevoie de Android 10 sau mai nou, iar Android întreabă o dată dacă aplicația cu care deschizi fișierul are voie să instaleze aplicații.
- **Google Play:** [BombVault pe Google Play](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). Este semnată cu aceeași cheie ca APK-ul, așa că una se instalează peste cealaltă.
- **F-Droid:** [BombVault pe F-Droid](https://f-droid.org/packages/bombvault.halleluja.design/). F-Droid construiește singur aplicația din codul sursă și o semnează cu propria cheie, așa că o versiune nouă ajunge acolo câteva zile mai târziu. Ca să treci între aplicația din F-Droid și APK, dezinstalează mai întâi cealaltă variantă.

Împerechează aplicația cu servere la versiunea 9.7.0 sau mai nouă. Un server cu o versiune mai veche poate fi în același grup, dar afișează telefonul ca pe o instanță obișnuită, iar aplicația citește activitatea acelui server doar după o autentificare.

## Împerechere prin cod QR {#pairing}

1. Pe oricare server din grupul tău, deschide **Setări, Împerechere** și alege **Arată fraza**. Cele douăsprezece cuvinte apar cu un cod QR alături.
2. În aplicație, atinge **Scanează cod QR** și îndreaptă telefonul spre cod. Poți și să lipești sau să tastezi cuvintele.
3. Aplicația listează serverele din acel grup înainte să salveze ceva. **Adaugă toate cele N** le adaugă pe toate.
4. Telefonul așteaptă apoi în cardul **Așteaptă aprobarea** de la **Setări, Împerechere** pe serverele grupului. Apasă **Aprobă** pe unul dintre ele, iar aplicația arată serverele ca **Conectată**. Cuvintele singure nu lasă să intre niciun dispozitiv nou, vezi [Împerecherea instanțelor](offsite-recovery.md#pairing).

Telefonul intră apoi în grup ca încă o instanță. Citește ce rulează pe fiecare server prin grup, fără autentificare, direct când ești acasă și prin releu când ești plecat. Felul în care funcționează grupul însuși este descris la [Împerecherea instanțelor](offsite-recovery.md#pairing).

Aplicația intră în grup prin releu, și acasă. Dacă instanța ta este pe **Fără relay**, alege unul în **Setări, Împerechere** înainte să scanezi codul.

## În afara casei {#away}

Aplicația încearcă mai întâi serverul la adresa lui proprie pentru asta. Când aceasta nu răspunde, de exemplu în rețeaua mobilă, deschide în schimb interfața serverului prin releul grupului. Un server al grupului a cărui adresă aplicația încă nu o cunoaște se deschide la fel. Dacă nu răspunde nici adresa, nici releul, ecranul de pornire arată asta pe cardul serverului.

Prin releu, pagina ajunge la ce ajunge un telefon împerecheat acasă, așa cum este descris mai jos. Autentificarea cu parola și salvarea fișierelor funcționează doar la adresa proprie a serverului. Barele de progres se actualizează o dată la două secunde, nu continuu. Fișierele interfeței rămân pe telefon după prima vizită, deci vizitele următoare se încarcă mai repede. Un server mai vechi de 10.0.0 se deschide doar la adresa lui proprie.

Aplicația acceptă un răspuns doar dacă serverul l-a semnat cu cheia pe care aplicația a fixat-o la prima întâlnire cu acel server. Dacă serverul răspunde mai târziu cu altă cheie, ecranul de pornire arată amprenta noii chei, iar pagina se deschide doar după ce ai acceptat-o.

## Schimbarea serverului {#switch}

Cu un server deschis, partea de sus a prezentării lui arată numele serverului, cu o săgeată înapoi în fața lui. Săgeata duce la prezentarea generală a aplicației, ecranul de pornire, care listează fiecare server pe care îl cunoaște aplicația, cu starea lui: **Conectată**, **Neconectată**, **Este nevoie de autentificare** sau **Verifică certificatul**. Un server al grupului care nu răspunde apare ca **Inactivă**, în gri, cu momentul în care grupul l-a văzut ultima dată, iar unul de la care aplicația nu a primit încă nimic arată **Se verifică**. La fiecare conectare, aplicația citește lista grupului de la una dintre instanțele lui, așa că apare și o instanță pe care nu a întâlnit-o niciodată prin releu, de exemplu una care era oprită când telefonul a intrat în grup. Atinge acolo altul ca să-l deschizi, direct acasă și altfel prin releu.

## Autentificat pe un telefon împerecheat {#sign-in}

Un telefon împerecheat cu grupul tău deschide fiecare dintre serverele lui deja autentificat. Înainte să încarce o pagină, cere acelui server o sesiune prin grup, iar un server acordă una doar unui membru care este telefon.

Un telefon împerecheat nu primește tot ce primește o parolă. Sesiunea lui ajunge la o listă fixă din ce arată aplicația: prezentarea, rulările și jurnalul de activitate, copiile de rezervă de privit, pornirea, verificarea și restaurarea, anomaliile, căutarea de actualizări și pagina Instanțe de privit, fără depozitele primite și sursele de preluare ale membrilor ei. Pe paginile copiilor de rezervă și ale elementelor poate și să pună un element în programare sau să-l scoată de acolo, să-l refuze, să eticheteze o copie de rezervă, să scoată instantaneele rămase ale unui arbore ZFS și să caute elemente în spațiul copiilor de rezervă. Adăugarea unui element rămâne la interfața web, pentru că elementul nou se alege dintre folderele serverului. Destinațiile, serverele ZFS și comenzile ajung la el fără adrese, fără date de autentificare și fără secrete.

O restaurare care înlocuiește originalul face mai întâi o copie de rezervă a stării curente: un container, o VM, un set de foldere, un stack Compose întreg cu folderul proiectului, un plugin de pe flash (se face copia flash-ului) și un dump de bază de date importat în baza de date în uz (se face copia containerului). Dacă acea copie nu reușește, nu se înlocuiește nimic. O restaurare într-un folder, la fel ca un dump de bază de date salvat într-un folder, ajunge într-un folder nou din folderul de restaurare setat la **Setări, Restaurare**, iar fereastra nu oferă altul.

La **Alte surse**, **Dintr-un folder vechi de copii** deschide depozitul altei instanțe cu cheia sau kitul ei de recuperare. Un depozit din rețea se deschide cu datele de autentificare pe care le introduci, folosite doar pentru acea sesiune și niciodată trimise înapoi. Un folder de pe server se deschide doar din interiorul folderului de restaurare, iar fiecare element revine ca fișiere într-un folder nou acolo: un container sau o VM nu se recreează de pe telefon. **Import din pluginul Appdata.Backup** și **Sarcini din Duplicati, Duplicacy sau Borg** au nevoie de o autentificare chiar pe server, pentru că citesc foldere de oriunde de pe server sau creează destinații și date de autentificare.

O anomalie confirmată sau marcată ca așteptată pe telefon păstrează copiile vechi pe care le reține până când cineva se autentifică cu parola și alege **Nu mai păstra copiile vechi** printre constatările închise. Cheile, kitul de recuperare, depunerile de chei, setările și ștergerea copiilor de rezervă rămân la o autentificare chiar pe server, iar orice altceva răspunde că are nevoie de acea autentificare. Prin releu se aplică aceeași listă, chiar și pe un server fără parolă.

Orice telefon pe care grupul l-a lăsat să intre se conectează singur, și nu există niciun comutator pentru asta. O resetare a parolei deconectează toate telefoanele, iar telefoanele se conectează apoi din nou singure. Ca să ții un telefon afară, elimină-l pe pagina Instanțe.

## Certificate {#certificates}

Un certificat autosemnat este acceptat o dată, după amprenta sa SHA-256. Când serverul arată mai târziu un alt certificat, aplicația te avertizează și îl deschide doar după ce ai acceptat noul certificat.

## Telefonul pe pagina Instanțe {#instances}

Telefonul primește propriul card pe pagina Instanțe a fiecărui server din grup, marcat ca aplicație Android și numit după numele pe care l-ai dat telefonului. Nu are fișă de evaluare, pentru că nu face backup la nimic. **Elimină** îl scoate de pe pagină și îi încheie imediat sesiunea, la fel ca dezactivarea lui **Interoghează această instanță** la **Monitorizare** în detaliile lui. Telefonul cunoaște în continuare cuvintele, așa că reapare când i se deschide aplicația, dar dezactivat, și nu primește nicio sesiune până când cineva îl activează. Pentru un telefon pierdut elimină-i cardul pe fiecare server sau lasă fiecare instanță să aleagă **Părăsește grupul** și împerechează-le din nou cu cuvinte noi.

Un telefon împerecheat înainte de 10.0.0 începe să-și semneze apelurile la prima vizită după actualizare, iar fiecare server păstrează prima cheie pe care o primește pentru telefon. Dacă altcineva care cunoaște cuvintele grupului ajunge primul în timp ce telefonul este offline, serverul acela respinge telefonul din acel moment, iar aplicația nu-l mai poate deschide prin relay. Ca să rezolvi, autentifică-te pe serverul respectiv într-un browser, alege **Uită cheia** pe cardul telefonului din pagina Instanțe, apoi **Confirmă uitarea**, și deschide din nou aplicația. Serverul preia cheia proprie a telefonului la următorul apel. Dacă telefonul este respins din nou, altcineva are cuvintele: lasă fiecare instanță să aleagă **Părăsește grupul** și împerechează-le din nou cu cuvinte noi, ca în cazul unui telefon pierdut.

## Noduri {#nodes}

[Nodurile](nodes.md) se administrează din interfața web. Sesiunea unui telefon împerecheat nu ajunge la ele, așa că aplicația nu arată carduri de noduri pe pagina Instanțe, nici cardul **Noduri** în prezentare, nici secțiuni de noduri la **Copii de rezervă**, iar **Arată fraza** din fereastra **Adaugă** răspunde că are nevoie de o autentificare chiar pe server. Deschide serverul într-un browser și autentifică-te cu parola ca să adaugi un nod, să schimbi unde merg copiile lui sau să restaurezi unul dintre elementele lui.

## Setări {#settings}

Rotița de lângă butonul + deschide setările aplicației:

- limba și numele pe care telefonul îl arată pe pagina Instanțe (gol înseamnă modelul telefonului),
- aspectul, care urmează primul server din listă până când îl setezi pe al tău, și animațiile, care au o setare proprie,
- cardul Versiune, care numește magazinul din care vin actualizările (Google Play, F-Droid sau GitHub Releases) și deschide notele acestei versiuni la **Noutăți**, și cardul Componente,
- un raport de copiat când raportezi o problemă. Nu conține nicio adresă, niciun nume și nicio frază,
- cardul **Despre** cu politica de confidențialitate,
- **Elimină toate serverele**, care scoate toate serverele din aplicație și părăsește grupul. Fiecare server la care telefonul mai ajunge îl scoate de pe pagina sa Instanțe.

## Descărcări și încărcări {#files}

Sesiunea unui telefon împerecheat salvează un singur fel de fișier: un dump de bază de date se descarcă în dosarul Descărcări al telefonului când aplicația deschide serverul la adresa lui proprie. Pentru tot restul, autentifică-te mai întâi cu parola la adresa proprie a serverului. După o astfel de autentificare, exporturile, kiturile de recuperare și arhivele ZIP ale flash-ului ajung în dosarul Descărcări al telefonului, ca dintr-un browser, iar un import de setări deschide selectorul de fișiere al telefonului. Prin releu nu se salvează niciun fișier.

## Pe un ecran tactil {#touch}

Sub un deget nu există hover, așa că un control se estompează cât timp este ținut apăsat, iar un buton cu logoul unei mărci se aprinde în culoarea acelei mărci până când degetul se ridică. O apăsare lungă pe un buton contează ca o atingere lentă și nu deschide niciun meniu de link. O atingere pe un buton estompat arată de ce este estompat, până când atingi în altă parte.

## Sau într-un browser {#browser}

Chrome și Edge pot instala interfața web BombVault ca aplicație în propria fereastră, pe telefon la fel ca pe calculator. Nimic nu este păstrat în cache, așa că o actualizare apare imediat.

## Confidențialitate {#privacy}

Aplicația nu are conturi, publicitate sau statistici de utilizare și nu rulează nimic în fundal. [Politica de confidențialitate](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) a aplicației arată ce stochează și ce trimite și unde.
