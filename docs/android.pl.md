# Aplikacja na Androida

Aplikacja na Androida robi dwie rzeczy i możesz korzystać z jednej albo z obu. Tworzy kopię samego telefonu z jego aplikacjami i folderami oraz steruje instancjami BombVault twojej grupy. Przy pierwszym otwarciu pyta, czego chcesz: **Kopia zapasowa tego telefonu**, **Steruj instancją** czy obu naraz. Drugą rzecz możesz dodać później w ustawieniach.

Na dole są karty **Przegląd**, **Kopia**, **Przywracanie**, **Historia** i **Instancje**. Przegląd pokazuje ostatnią i następną kopię, stan twoich instancji, a w części **To czeka na ciebie** to, co zostało jeszcze do zrobienia, na przykład klucz odzyskiwania, którego nie masz jeszcze zapisanego.

## Instalacja aplikacji {#install}

- **Ustawienia, Aplikacje:** karta aplikacji na Androida oferuje plik APK dla wydania, które uruchamia Twój serwer, wraz z kodem QR do zeskanowania z telefonu, i odsyła do strony w F-Droid.
- **APK:** każde wydanie ma na swojej stronie plik `bombvault-android.apk`, a [ten link](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) zawsze pobiera najnowszą kompilację. Aplikacja wymaga Androida 10 lub nowszego, a Android raz zapyta, czy aplikacja, w której otwierasz plik, może instalować aplikacje.
- **Google Play:** [BombVault w Google Play](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). Jest podpisana tym samym kluczem co APK, więc jedną można zainstalować na drugiej.
- **F-Droid:** [BombVault w F-Droid](https://f-droid.org/packages/bombvault.halleluja.design/). F-Droid sam buduje aplikację z kodu źródłowego i podpisuje ją własnym kluczem, dlatego nowe wydanie trafia tam kilka dni później. Jeśli chcesz przejść między aplikacją z F-Droid a APK, najpierw odinstaluj tę drugą.

Paruj aplikację z serwerami w wersji 9.7.0 lub nowszej. Serwer w starszej wersji może być w tej samej grupie, ale pokazuje telefon jako zwykłą instancję.

## BombVault na telefonie {#phone}

BombVault działa na samym telefonie i nie potrzebuje do tego serwera. Wymagany jest telefon z 64-bitowym procesorem ARM. restic i rclone są częścią aplikacji, a każda kopia jest zaszyfrowana.

Dopóki BombVault działa, widzisz powiadomienie, dzięki któremu Android go nie zamknie. Po ponownym uruchomieniu telefonu włącza się sam. Android raz pyta, czy aplikacja może wysyłać powiadomienia.

### Miejsce zapisu {#storage}

Wybierasz je w **Ustawienia, Miejsce zapisu**:

- **Na tym telefonie:** folder w pamięci telefonu, na karcie SD albo na pendrivie.
- **W sieci:** SMB, SFTP albo WebDAV.
- **W chmurze:** Google Drive, OneDrive, Dropbox i inne z logowaniem w przeglądarce, usługi takie jak MEGA i Proton Drive z twoimi danymi logowania, inne z kluczem API lub tokenem z twojego konta oraz Nextcloud, ownCloud, OpenCloud, OxiCloud albo Seafile na twoim własnym serwerze. Jeśli twoje konto używa logowania dwuetapowego, w MEGA, Proton Drive, iCloud Drive i Internxt możesz wpisać też kod.
- **Magazyn obiektowy:** Amazon S3, Backblaze B2, Azure Blob Storage, OpenStack Swift i wiele innych, a do każdej innej usługi, która działa jak S3, służy **Własne S3**.

BombVault sprawdza połączenie, zanim cokolwiek zapisze, więc zły adres albo hasło widać od razu. Gdy kończy się miejsce, przegląd o tym mówi, a **Zrób miejsce** pokazuje kopie, które możesz usunąć. Chronione kopie i najnowsza zawsze zostają.

### Aplikacje, foldery i plany {#plans}

W karcie **Kopia** wybierasz aplikacje i foldery oraz to, co jeszcze z telefonu trafi do kopii: zapisane sieci Wi-Fi, SMS-y, rejestr połączeń i kontakty. Główny plan kopiuje wszystko według ustawionego przez ciebie harmonogramu. Jeśli chcesz, czeka na Wi-Fi, na ładowarkę albo na wystarczająco naładowaną baterię. Możesz dodać własne plany dla aplikacji, folderów lub telefonu oraz plan, który usuwa kopie aplikacji dawno odinstalowanych. Kafelek **Zrób kopię teraz** w szybkich ustawieniach uruchamia kopię bez otwierania aplikacji.

Z rootem kopiowane są też uprawnienia każdej aplikacji. Stuknij aplikację na liście, jeśli jej uprawnienia mają zostać pominięte. Aplikacje, które były w telefonie od początku, nie trafiają do kopii. BombVault pomija też siebie, a jego ustawienia same trafiają do kopii.

SMS-y, rejestr połączeń i kontakty też wymagają roota, bo aplikacja nie prosi Androida o żadne z tych uprawnień. Odebrane i wysłane wiadomości tekstowe trafiają do kopii, ale obrazy i inne załączniki nie. Kontakty należące do konta, na przykład Google, wracają z jego synchronizacją, więc BombVault zabiera tylko te, które są wyłącznie w telefonie. Grupy kontaktów są pomijane.

Ostatnie trzy kopie każdej aplikacji i wszystkie kopie folderu są zachowywane, dopóki nie wybierzesz w planie własnej liczby. W zakładce **Historia** możesz dopisać do kopii notatkę i ją chronić. Chroniona kopia zostaje niezależnie od tej liczby.

Gdy kopia się nie uda albo się spóźnia, BombVault powiadamia cię o tym. Każdy rodzaj powiadomień możesz wyłączyć w ustawieniach aplikacji, w części Wygląd. Jeśli kopie trafiają na pendrive lub kartę, która nie jest włożona, zaplanowana kopia czeka i rusza w ciągu minuty od jej włożenia.

Z rootem BombVault zatrzymuje aplikację na czas odczytu jej danych, więc nic nie zmienia się w połowie. Na Androidzie 13 i nowszym aplikacja zachowuje swoje alarmy i zaplanowane zadania. Na starszych wersjach Android wstrzymuje je, aż znowu otworzysz aplikację, więc po kopii otwórz tam raz komunikator i budzik.

### Dostęp {#access}

**Ustawienia, Dostęp** pokazuje, co BombVault może robić na telefonie:

- **Wszystkie pliki:** bez tego BombVault nie widzi twoich folderów. Android otwiera stronę, na której na to pozwalasz.
- **Root:** Android nie pozwala żadnej aplikacji czytać danych innej, więc bez roota kopiowane są tylko same aplikacje. Z rootem dochodzą ich ustawienia, konta i zapisane gry, a także sieci Wi-Fi, SMS-y, rejestr połączeń i kontakty. Menedżer roota zapyta cię raz, a na tej samej stronie możesz roota znowu wyłączyć. Niektóre menedżery roota, na przykład APatch i KernelSU, nie pytają. Najpierw zezwól BombVault na ich liście aplikacji.
- **Shizuku:** instaluje przywrócone aplikacje bez roota i bez pytania o każdą z nich. Włączasz go samodzielnie po każdym restarcie telefonu. Aplikacja pokazuje odmiany, z których możesz wybierać, i otwiera wybraną. Ostatnie wydanie samego [Shizuku](https://shizuku.rikka.app/download/) ukazało się w maju 2025. Forki, które nadal są rozwijane, na przykład [Shizuku-Next](https://github.com/rushiranpise/Shizuku-Next) i [ten od HSSkyBoy](https://github.com/HSSkyBoy/Shizuku), też działają i lepiej pasują do nowszych wersji Androida.
- **Optymalizacja baterii:** wyłącz ją dla BombVault, bo inaczej Android może w nocy przerwać kopię.
- **Reguły telefonu dla aplikacji w tle:** telefony Xiaomi, OnePlus, OPPO, vivo, Huawei, Samsung i Asus mają własne reguły dla aplikacji w tle. Przycisk cię tam zaprowadzi. Zezwól BombVault na działanie, inaczej zaplanowana kopia może nie ruszyć.

### Klucz odzyskiwania {#key}

Klucz to dwanaście słów. Zapisz je na papierze w **Ustawienia, Klucz odzyskiwania** i trzymaj kartkę w bezpiecznym miejscu. Bez nich nikt nie otworzy kopii po utracie telefonu, nawet ty. Zanim aplikacja to odhaczy, poprosi cię o trzy z tych słów.

### Przywracanie {#restore}

W karcie **Przywracanie** wybierasz kopię i odzyskujesz wszystko, wszystkie aplikacje, wszystkie foldery albo pojedyncze pozycje. Decydujesz, które części aplikacji wracają i czy trafią na pierwotne miejsce, czy do wybranego folderu. Bez roota Android pyta o każdą instalowaną aplikację, chyba że działa Shizuku.

Dane aplikacji wracają dokładnie takie, jakie trafiły do kopii, a to, co aplikacja zapisała od tego czasu, znika. Pliki we współdzielonych folderach aplikacji, na przykład zdjęcia z komunikatora, zostają. Sieci Wi-Fi wracają na Androidzie 11 i nowszym. SMS-y, połączenia i kontakty są dodawane do tego, co jest w telefonie, i nic nie pojawia się dwa razy.

Jeśli jakaś aplikacja nie działa na tym telefonie, BombVault mówi o tym, zanim zaczniesz. Gdy ponownie zainstalujesz aplikację, która ma jeszcze dane w kopii, powiadomienie zaproponuje ich przywrócenie. Wymaga to roota.

Z rootem możesz też przejąć identyfikator urządzenia aplikacji. Telefon uruchamia się wtedy na końcu raz od nowa.

### Przejście na nowy telefon {#move}

Zainstaluj aplikację na nowym telefonie i stuknij **Przenieś ze starego telefonu**. Włóż kartę SD albo pendrive, lub połącz się z miejscem, w którym leży kopia. Potem wpisz dwanaście słów starego telefonu. BombVault pokaże, co znalazł, a ty przeniesiesz wszystko albo wybrane rzeczy razem z planami i ustawieniami.

## Parowanie kodem QR {#pairing}

1. Na dowolnym serwerze swojej grupy otwórz **Ustawienia, Parowanie** i wybierz **Pokaż frazę**. Pojawi się dwanaście słów, a obok nich kod QR.
2. W aplikacji otwórz **Ustawienia, Instancje** i stuknij **Sparuj instancję**. Stuknij **Zeskanuj kod QR** i skieruj telefon na kod albo wklej lub wpisz słowa. Przy pierwszym otwarciu skanera Android prosi o dostęp do aparatu.
3. Telefon czeka potem w karcie **Czeka na zatwierdzenie** w **Ustawienia, Parowanie** na serwerach grupy. Naciśnij **Zatwierdź** na jednym z nich. Same słowa nie wpuszczają żadnego nowego urządzenia, zobacz [Parowanie instancji](offsite-recovery.md#pairing).

Telefon dołącza do grupy jak kolejna instancja i dostaje wszystkie jej serwery. To, co działa na każdym serwerze, odczytuje przez grupę bez logowania, w domu bezpośrednio, a poza domem przez przekaźnik. Jak działa sama grupa, opisuje [Parowanie instancji](offsite-recovery.md#pairing).

Aplikacja dołącza do grupy przez jej przekaźnik, także w domu. Jeśli przekaźnik twoich instancji jest ustawiony na **Własny**, zeskanuj kod: zawiera adres przekaźnika, którego w samych dwunastu słowach nie ma. Przy opcji **Ta instancja** telefon przechodzi razem z twoimi instancjami na ten przekaźnik, a gdy ten nie działa, korzysta z **ParleyPort**.

**Rozłącz** obok instancji usuwa ją z telefonu. Gdy usuniesz ostatnią, telefon opuści grupę.

## Poza domem {#away}

Aplikacja najpierw próbuje połączyć się z serwerem pod jego własnym adresem. Gdy ten nie odpowiada, na przykład w sieci komórkowej, otwiera interfejs serwera przez przekaźnik grupy. Serwer grupy, którego adresu aplikacja jeszcze nie zna, otwiera się tak samo. Jeśli nie odpowiada ani adres, ani przekaźnik, karta **Instancje** pokazuje go jako **Nieosiągalne**.

Przez przekaźnik strona sięga tego, czego sparowany telefon sięga w domu, jak opisano niżej. Logowanie hasłem i zapisywanie plików działają tylko pod własnym adresem serwera. Paski postępu odświeżają się co dwie sekundy, a nie na bieżąco. Pliki interfejsu zostają w telefonie po pierwszej wizycie, więc kolejne wizyty ładują się szybciej. Serwer starszy niż 10.0.0 otwiera się tylko pod własnym adresem.

Aplikacja przyjmuje odpowiedź tylko wtedy, gdy serwer podpisał ją kluczem, który aplikacja przypięła przy pierwszym kontakcie z tym serwerem. Jeśli serwer później odpowie innym kluczem, aplikacja pokaże ci odcisk nowego klucza, a strona otworzy się dopiero wtedy, gdy mu zaufasz.

## Przełączanie instancji {#switch}

Karta **Instancje** pokazuje jedną instancję naraz, z jej zadaniami, ostatnimi przebiegami i stanem **Połączono** albo **Nieosiągalne**. Możesz tam uruchomić zadanie albo przerwać trwające. Jeśli masz więcej instancji, stuknij nazwę u góry, żeby przełączyć.

Stuknij **Otwórz pełny interfejs**, a strony instancji otworzą się w oknie, w domu bezpośrednio, a poza nim przez przekaźnik. Zamyka je strzałka wstecz obok nazwy instancji.

## Logowanie na sparowanym telefonie {#sign-in}

Telefon sparowany z Twoją grupą otwiera każdy z jej serwerów od razu zalogowany. Zanim załaduje stronę, prosi ten serwer przez grupę o sesję, a serwer wydaje ją tylko członkowi, który jest telefonem.

Sparowany telefon nie dostaje wszystkiego, co daje hasło. Jego sesja sięga do stałej listy tego, co pokazuje aplikacja: przeglądu, uruchomień i dziennika aktywności, kopii zapasowych do podejrzenia, uruchomienia, sprawdzenia i przywrócenia, anomalii, sprawdzania aktualizacji oraz strony Instancje do podejrzenia, bez odbieranych repozytoriów i źródeł pobierania jej członków. Na stronach kopii zapasowych i elementów może też włączyć element do harmonogramu albo go z niego wyjąć, odrzucić go, oznaczyć kopię tagiem, usunąć pozostawione migawki drzewa ZFS i poszukać elementów w magazynie kopii. Dodawanie elementu zostaje przy interfejsie webowym, bo nowy element wybiera się z folderów serwera. Miejsca docelowe, serwery ZFS i polecenia wracają bez adresów, danych logowania i sekretów.

Przywrócenie, które zastępuje oryginał, najpierw tworzy kopię zapasową bieżącego stanu: kontenera, maszyny wirtualnej, zestawu folderów, całego stacka Compose z folderem projektu, wtyczki flasha (kopię dostaje flash) i zrzutu bazy danych importowanego do działającej bazy (kopię dostaje kontener). Jeśli ta kopia się nie uda, nic nie zostanie zastąpione. Przywrócenie do folderu, a także zrzut bazy danych zapisywany do folderu, trafia do nowego folderu wewnątrz folderu przywracania ustawionego w **Ustawienia, Przywracanie**, a okno nie oferuje innego.

W **Inne źródła** pozycja **Ze starego folderu z kopiami** otwiera repozytorium innej instancji jej kluczem lub zestawem odzyskiwania. Repozytorium w sieci otwiera się danymi logowania, które wpisujesz: służą tylko tej sesji i nigdy nie są odsyłane. Folder na serwerze otwiera się tylko z wnętrza folderu przywracania, a każdy element wraca jako pliki w nowym folderze właśnie tam: kontenera ani maszyny wirtualnej nie odtworzysz z telefonu. **Import z wtyczki Appdata.Backup** i **Zadania z Duplicati, Duplicacy lub Borg** wymagają logowania na samym serwerze, bo czytają foldery w dowolnym miejscu serwera albo tworzą miejsca docelowe i dane logowania.

Anomalia potwierdzona lub oznaczona jako oczekiwana na telefonie zachowuje stare kopie, które trzyma, dopóki ktoś nie zaloguje się hasłem i nie wybierze **Przestań zachowywać stare kopie** wśród zamkniętych znalezisk. Klucze, zestaw odzyskiwania, depozyty kluczy, ustawienia i usuwanie kopii zapasowych zostają przy logowaniu na samym serwerze, a wszystko inne odpowiada, że potrzebuje tego logowania. Przez przekaźnik obowiązuje ta sama lista, także na serwerze bez hasła.

Każdy telefon, który grupa wpuściła, loguje się sam i nie ma do tego żadnego przełącznika. Reset hasła wylogowuje wszystkie telefony, a telefony potem same logują się ponownie. Aby nie wpuszczać jednego telefonu, usuń go na stronie Instancje.

## Certyfikaty {#certificates}

Certyfikatowi samopodpisanemu ufa się raz, na podstawie jego odcisku SHA-256. Aplikacja pyta o to, gdy pierwszy raz otwierasz pełny interfejs serwera. Gdy serwer później pokaże inny, aplikacja Cię ostrzeże i otworzy go dopiero wtedy, gdy zaufasz nowemu certyfikatowi.

## Telefon na stronie Instancje {#instances}

Telefon dostaje własną kartę na stronie Instancje każdego serwera w grupie, oznaczoną jako aplikacja na Androida i z nazwą, którą telefon ma w ustawieniach Androida. Nie ma karty wyników, bo telefon zachowuje swoje kopie dla siebie. **Usuń** zdejmuje go ze strony i od razu kończy jego sesję, podobnie jak wyłączenie **Odpytuj tę instancję** w sekcji **Monitorowanie** w jego szczegółach. **Usuń** cofa też logowanie, które telefon dostał do serwera odbiorczego na tym serwerze. Jego kopie tam zostają, a gdy znowu włączysz telefon, może zalogować się do serwera odbiorczego ze swojego przeglądu. Samo wyłączenie telefonu zachowuje to logowanie. Telefon nadal zna słowa, więc pojawia się znowu, gdy otworzy się jego aplikacja, ale wyłączony, i nie dostaje sesji, dopóki ktoś go nie włączy. W razie zgubienia telefonu usuń jego kartę na każdym serwerze albo na każdej instancji wybierz **Opuść grupę** i sparuj je ponownie z nowymi słowami. Opuszczenie grupy cofa też logowania wszystkich jej telefonów do serwerów odbiorczych.

Telefon sparowany przed wersją 10.0.0 zaczyna podpisywać swoje wywołania przy pierwszej wizycie po aktualizacji, a każdy serwer zachowuje pierwszy klucz, jaki dostanie dla telefonu. Jeśli ktoś inny, kto zna słowa grupy, zdąży pierwszy, gdy telefon jest offline, ten serwer od tej pory odrzuca telefon, a aplikacja nie może go już otworzyć przez relay. Aby to naprawić, zaloguj się na ten serwer w przeglądarce, wybierz **Zapomnij klucz** na karcie telefonu na stronie Instancje, potem **Potwierdź zapomnienie** i otwórz aplikację ponownie. Serwer przejmie własny klucz telefonu przy następnym wywołaniu. Jeśli telefon zostanie odrzucony ponownie, słowa ma ktoś inny: na każdej instancji wybierz **Opuść grupę** i sparuj je ponownie z nowymi słowami, tak jak w przypadku zgubionego telefonu.

## Węzły {#nodes}

[Węzłami](nodes.md) zarządza się w interfejsie WWW. Sesja sparowanego telefonu do nich nie sięga, więc aplikacja nie pokazuje kart węzłów na stronie Instancje, karty **Węzły** w przeglądzie ani sekcji węzłów w **Kopie zapasowe**, a **Pokaż frazę** w oknie **Dodaj** odpowiada, że wymaga zalogowania na samym serwerze. Otwórz serwer w przeglądarce i zaloguj się hasłem, żeby dodać węzeł, zmienić, dokąd trafiają jego kopie, albo przywrócić jeden z jego elementów.

## Ustawienia {#settings}

Koło zębate otwiera ustawienia aplikacji. Oprócz miejsca zapisu, harmonogramu, klucza odzyskiwania, dostępu i instancji znajdziesz tam:

- **Wygląd:** jasny lub ciemny, kolory, rogi, etykiety, animacje i inne. Wygląd dotyczy tylko tego telefonu, a twoje instancje zostają takie, jakie są. Tu też przywrócisz zamknięte powiadomienia.
- **Blokada aplikacji:** prosi o blokadę ekranu przy otwarciu aplikacji, jeśli chcesz, odciskiem palca lub twarzą, i ponownie po wybranym czasie.
- **Kafelek „Zrób kopię teraz”:** dodaje kafelek do szybkich ustawień.
- **Kopia zapasowa ustawień:** zapisuje twoje instancje i ustawienia aplikacji do pliku i je przywraca. Z hasłem cały plik jest zaszyfrowany i może zawierać dane logowania. Zanim coś zostanie zastąpione, aplikacja pokazuje, co jest w pliku. Karta **Automatyczne kopie** sama zapisuje taki plik co kilka dni i zachowuje ich tyle, ile ustawisz.
- **Informacje:** wersja, **Nowości**, komponenty i **Raport o błędzie** do zapisania jako plik ZIP, gdy coś pójdzie nie tak. Nie zawiera hasła, klucza ani frazy.

Aplikacja mówi językiem twojego telefonu.

## Pobieranie i wysyłanie plików {#files}

Sesja sparowanego telefonu zapisuje jeden rodzaj plików: zrzut bazy danych pobiera się do folderu Pobrane na telefonie, gdy aplikacja otwiera serwer pod jego własnym adresem. Do wszystkiego innego najpierw zaloguj się hasłem pod własnym adresem serwera. Po takim zalogowaniu eksporty, zestawy odzyskiwania i pliki ZIP z flasha trafiają do folderu Pobrane na telefonie, tak jak z przeglądarki, a import ustawień otwiera okno wyboru plików telefonu. Przez przekaźnik żaden plik nie jest zapisywany.

## Na ekranie dotykowym {#touch}

Pod palcem nic nie reaguje na najechanie, więc kontrolka przygasa, dopóki jest przytrzymana, a przycisk z logo marki świeci w kolorze marki, dopóki nie podniesiesz palca. Długie przytrzymanie przycisku liczy się jako powolne stuknięcie i nie otwiera menu linku. Stuknięcie wyszarzonego przycisku pokazuje, dlaczego jest wyszarzony, dopóki nie stukniesz w inne miejsce.

## W przeglądarce zamiast aplikacji {#browser}

Chrome i Edge mogą zainstalować interfejs WWW BombVault jako aplikację we własnym oknie, na telefonie tak samo jak na komputerze. Nic nie jest buforowane, więc aktualizacja jest widoczna od razu.

## Prywatność {#privacy}

Aplikacja nie ma kont, reklam ani analityki. W tle działa tylko po to, żeby zrobić kopię telefonu, jeśli o to prosisz. Jej [polityka prywatności](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) wymienia, co przechowuje i co dokąd wysyła.
