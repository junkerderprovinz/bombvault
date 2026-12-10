# Aplikacja na Androida

Aplikacja na Androida przenosi na telefon wszystkie serwery BombVault z Twojej grupy. Startuje od listy Twoich serwerów, nad którą widać dziennik aktywności ich wszystkich, te same wiersze, które pokazuje przegląd, i otwiera widok telefoniczny serwera, który stukniesz. Sama aplikacja nie tworzy żadnych kopii zapasowych.

![Ekran startowy aplikacji: dziennik aktywności wszystkich serwerów na górze, potem lista serwerów.](assets/screenshots/android/start-dark.png#only-dark)
![Ekran startowy aplikacji: dziennik aktywności wszystkich serwerów na górze, potem lista serwerów.](assets/screenshots/android/start-light.png#only-light)

## Instalacja aplikacji {#install}

- **Ustawienia, Aplikacje:** karta aplikacji na Androida oferuje plik APK dla wydania, które uruchamia Twój serwer, wraz z kodem QR do zeskanowania z telefonu.
- **APK:** każde wydanie ma na swojej stronie plik `bombvault-android.apk`, a [ten link](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) zawsze pobiera najnowszą kompilację. Aplikacja wymaga Androida 10 lub nowszego, a Android raz zapyta, czy aplikacja, w której otwierasz plik, może instalować aplikacje.
- **Google Play:** [BombVault w Google Play](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). Jest podpisana tym samym kluczem co APK, więc jedną można zainstalować na drugiej.
- **F-Droid:** [BombVault w F-Droid](https://f-droid.org/packages/bombvault.halleluja.design/). F-Droid sam buduje aplikację z kodu źródłowego i podpisuje ją własnym kluczem, dlatego nowe wydanie trafia tam kilka dni później. Jeśli chcesz przejść między aplikacją z F-Droid a APK, najpierw odinstaluj tę drugą.

Paruj aplikację z serwerami w wersji 9.7.0 lub nowszej. Serwer w starszej wersji może być w tej samej grupie, ale pokazuje telefon jako zwykłą instancję, a aplikacja odczytuje aktywność tego serwera dopiero po zalogowaniu.

## Parowanie kodem QR {#pairing}

1. Na dowolnym serwerze swojej grupy otwórz **Ustawienia, Parowanie** i wybierz **Pokaż frazę**. Pojawi się dwanaście słów, a obok nich kod QR.
2. W aplikacji stuknij **Zeskanuj kod QR** i skieruj telefon na kod. Możesz też wkleić albo wpisać słowa.
3. Zanim aplikacja cokolwiek zapisze, wyświetla listę serwerów tej grupy. **Dodaj wszystkie** dodaje każdy z nich.
4. Telefon czeka potem w karcie **Czeka na zatwierdzenie** w **Ustawienia, Parowanie** na serwerach grupy. Naciśnij **Zatwierdź** na jednym z nich, a aplikacja pokaże serwery jako **Połączono**. Same słowa nie wpuszczają żadnego nowego urządzenia, zobacz [Parowanie instancji](offsite-recovery.md#pairing).

Telefon dołącza wtedy do grupy jak kolejna instancja. To, co działa na każdym serwerze, odczytuje przez grupę bez logowania, w domu bezpośrednio, a poza domem przez przekaźnik. Jak działa sama grupa, opisuje [Parowanie instancji](offsite-recovery.md#pairing).

Aplikacja dołącza do grupy przez przekaźnik, także w domu. Jeśli twoja instancja ma ustawione **Brak relay**, otwórz **Ustawienia, Parowanie** i wybierz przekaźnik, zanim zeskanujesz kod.

## Poza domem {#away}

Aplikacja najpierw próbuje połączyć się z serwerem pod jego własnym adresem. Gdy ten nie odpowiada, na przykład w sieci komórkowej, otwiera interfejs serwera przez przekaźnik grupy. Serwer grupy, którego adresu aplikacja jeszcze nie zna, otwiera się tak samo. Jeśli nie odpowiada ani adres, ani przekaźnik, informuje o tym ekran startowy na karcie serwera.

Przez przekaźnik strona sięga tego, czego sparowany telefon sięga w domu, jak opisano niżej. Logowanie hasłem i zapisywanie plików działają tylko pod własnym adresem serwera. Paski postępu odświeżają się co dwie sekundy, a nie na bieżąco. Pliki interfejsu zostają w telefonie po pierwszej wizycie, więc kolejne wizyty ładują się szybciej. Serwer starszy niż 10.0.0 otwiera się tylko pod własnym adresem.

Aplikacja przyjmuje odpowiedź tylko wtedy, gdy serwer podpisał ją kluczem, który aplikacja przypięła przy pierwszym kontakcie z tym serwerem. Jeśli serwer później odpowie innym kluczem, ekran startowy pokaże odcisk nowego klucza, a strona otworzy się dopiero wtedy, gdy mu zaufasz.

## Przełączanie serwerów {#switch}

Gdy serwer jest otwarty, u góry jego przeglądu widnieje nazwa serwera, a przed nią strzałka powrotu. Strzałka prowadzi do przeglądu aplikacji, czyli ekranu startowego, który wyświetla wszystkie serwery znane aplikacji wraz z ich stanem: **Połączono**, **Brak połączenia**, **Wymagane logowanie** lub **Sprawdź certyfikat**. Serwer z grupy, który nie odpowiada, ma stan **Nieaktywne**, jest szary i pokazuje, kiedy grupa widziała go ostatnio, a serwer, od którego aplikacja jeszcze nic nie usłyszała, pokazuje **Sprawdzanie**. Przy każdym połączeniu aplikacja odczytuje listę grupy z jednej z jej instancji, więc na liście jest też instancja, której nigdy nie spotkała przez przekaźnik, na przykład taka, która była wyłączona, gdy telefon dołączał do grupy. Dotknij tam innego, aby go otworzyć, w domu bezpośrednio, a poza domem przez przekaźnik.

## Logowanie na sparowanym telefonie {#sign-in}

Telefon sparowany z Twoją grupą otwiera każdy z jej serwerów od razu zalogowany. Zanim załaduje stronę, prosi ten serwer przez grupę o sesję, a serwer wydaje ją tylko członkowi, który jest telefonem.
Sparowany telefon nie dostaje wszystkiego, co daje hasło. Jego sesja sięga do stałej listy tego, co pokazuje aplikacja: przeglądu, uruchomień i dziennika aktywności, kopii zapasowych do podejrzenia, uruchomienia, sprawdzenia i przywrócenia, anomalii, sprawdzania aktualizacji oraz strony Instancje do podejrzenia, bez odbieranych repozytoriów i źródeł pobierania jej członków. Na stronach kopii zapasowych i elementów może też włączyć element do harmonogramu albo go z niego wyjąć, odrzucić go, oznaczyć kopię tagiem, usunąć pozostawione migawki drzewa ZFS i poszukać elementów w magazynie kopii. Dodawanie elementu zostaje przy interfejsie webowym, bo nowy element wybiera się z folderów serwera. Miejsca docelowe, serwery ZFS i polecenia wracają bez adresów, danych logowania i sekretów.

Przywrócenie, które zastępuje oryginał, najpierw tworzy kopię zapasową bieżącego stanu: kontenera, maszyny wirtualnej, zestawu folderów, całego stacka Compose z folderem projektu, wtyczki flasha (kopię dostaje flash) i zrzutu bazy danych importowanego do działającej bazy (kopię dostaje kontener). Jeśli ta kopia się nie uda, nic nie zostanie zastąpione. Przywrócenie do folderu, a także zrzut bazy danych zapisywany do folderu, trafia do nowego folderu wewnątrz folderu przywracania ustawionego w **Ustawienia, Przywracanie**, a okno nie oferuje innego.

W **Inne źródła** pozycja **Ze starego folderu z kopiami** otwiera repozytorium innej instancji jej kluczem lub zestawem odzyskiwania. Repozytorium w sieci otwiera się danymi logowania, które wpisujesz: służą tylko tej sesji i nigdy nie są odsyłane. Folder na serwerze otwiera się tylko z wnętrza folderu przywracania, a każdy element wraca jako pliki w nowym folderze właśnie tam: kontenera ani maszyny wirtualnej nie odtworzysz z telefonu. **Import z wtyczki Appdata.Backup** i **Zadania z Duplicati, Duplicacy lub Borg** wymagają logowania na samym serwerze, bo czytają foldery w dowolnym miejscu serwera albo tworzą miejsca docelowe i dane logowania.

Anomalia potwierdzona lub oznaczona jako oczekiwana na telefonie zachowuje stare kopie, które trzyma, dopóki ktoś nie zaloguje się hasłem i nie wybierze **Przestań zachowywać stare kopie** wśród zamkniętych znalezisk. Klucze, zestaw odzyskiwania, depozyty kluczy, ustawienia i usuwanie kopii zapasowych zostają przy logowaniu na samym serwerze, a wszystko inne odpowiada, że potrzebuje tego logowania. Przez przekaźnik obowiązuje ta sama lista, także na serwerze bez hasła.

Każdy telefon, który grupa wpuściła, loguje się sam i nie ma do tego żadnego przełącznika. Reset hasła wylogowuje wszystkie telefony, a telefony potem same logują się ponownie. Aby nie wpuszczać jednego telefonu, usuń go na stronie Instancje.

## Certyfikaty {#certificates}

Certyfikatowi samopodpisanemu ufa się raz, na podstawie jego odcisku SHA-256. Gdy serwer później pokaże inny, aplikacja Cię ostrzeże i otworzy go dopiero wtedy, gdy zaufasz nowemu certyfikatowi.

## Telefon na stronie Instancje {#instances}

Telefon dostaje własną kartę na stronie Instancje każdego serwera w grupie, oznaczoną jako aplikacja na Androida i z nazwą nadaną telefonowi. Nie ma karty wyników, bo niczego nie kopiuje. **Usuń** zdejmuje go ze strony i od razu kończy jego sesję, podobnie jak wyłączenie **Odpytuj tę instancję** w sekcji **Monitorowanie** w jego szczegółach. Telefon nadal zna słowa, więc pojawia się znowu, gdy otworzy się jego aplikacja, ale wyłączony, i nie dostaje sesji, dopóki ktoś go nie włączy. W razie zgubienia telefonu usuń jego kartę na każdym serwerze albo na każdej instancji wybierz **Opuść grupę** i sparuj je ponownie z nowymi słowami.

Telefon sparowany przed wersją 10.0.0 zaczyna podpisywać swoje wywołania przy pierwszej wizycie po aktualizacji, a każdy serwer zachowuje pierwszy klucz, jaki dostanie dla telefonu. Jeśli ktoś inny, kto zna słowa grupy, zdąży pierwszy, gdy telefon jest offline, ten serwer od tej pory odrzuca telefon, a aplikacja nie może go już otworzyć przez relay. Aby to naprawić, zaloguj się na ten serwer w przeglądarce, wybierz **Zapomnij klucz** na karcie telefonu na stronie Instancje, potem **Potwierdź zapomnienie** i otwórz aplikację ponownie. Serwer przejmie własny klucz telefonu przy następnym wywołaniu. Jeśli telefon zostanie odrzucony ponownie, słowa ma ktoś inny: na każdej instancji wybierz **Opuść grupę** i sparuj je ponownie z nowymi słowami, tak jak w przypadku zgubionego telefonu.

## Węzły {#nodes}

[Węzłami](nodes.md) zarządza się w interfejsie WWW. Sesja sparowanego telefonu do nich nie sięga, więc aplikacja nie pokazuje kart węzłów na stronie Instancje, karty **Węzły** w przeglądzie ani sekcji węzłów w **Kopie zapasowe**, a **Pokaż frazę** w oknie **Dodaj** odpowiada, że wymaga zalogowania na samym serwerze. Otwórz serwer w przeglądarce i zaloguj się hasłem, żeby dodać węzeł, zmienić, dokąd trafiają jego kopie, albo przywrócić jeden z jego elementów.

## Ustawienia {#settings}

Zębatka obok plusa otwiera ustawienia aplikacji:

- język oraz nazwa, pod którą telefon widnieje na stronie Instancje (puste pole oznacza model telefonu),
- wygląd, który podąża za pierwszym serwerem na liście, dopóki nie ustawisz własnego, oraz animacje, które mają osobne ustawienie,
- kartę Wersja, która podaje sklep, z którego przychodzą aktualizacje (Google Play, F-Droid albo GitHub Releases), i pod **Nowości** otwiera notatki tej wersji, oraz kartę Komponenty,
- raport do skopiowania, gdy zgłaszasz problem; nie zawiera adresu, nazwy ani frazy,
- karta O aplikacji z polityką prywatności,
- **Usuń wszystkie serwery**, które usuwa z aplikacji wszystkie serwery i opuszcza grupę. Każdy serwer, do którego telefon jeszcze dociera, usuwa go ze swojej strony Instancje.

## Pobieranie i wysyłanie plików {#files}

Sesja sparowanego telefonu zapisuje jeden rodzaj plików: zrzut bazy danych pobiera się do folderu Pobrane na telefonie, gdy aplikacja otwiera serwer pod jego własnym adresem. Do wszystkiego innego najpierw zaloguj się hasłem pod własnym adresem serwera. Po takim zalogowaniu eksporty, zestawy odzyskiwania i pliki ZIP z flasha trafiają do folderu Pobrane na telefonie, tak jak z przeglądarki, a import ustawień otwiera okno wyboru plików telefonu. Przez przekaźnik żaden plik nie jest zapisywany.

## Na ekranie dotykowym {#touch}

Pod palcem nic nie reaguje na najechanie, więc kontrolka przygasa, dopóki jest przytrzymana, a przycisk z logo marki świeci w kolorze marki, dopóki nie podniesiesz palca. Długie przytrzymanie przycisku liczy się jako powolne stuknięcie i nie otwiera menu linku. Stuknięcie wyszarzonego przycisku pokazuje, dlaczego jest wyszarzony, dopóki nie stukniesz w inne miejsce.

## W przeglądarce zamiast aplikacji {#browser}

Chrome i Edge mogą zainstalować interfejs WWW BombVault jako aplikację we własnym oknie, na telefonie tak samo jak na komputerze. Nic nie jest buforowane, więc aktualizacja jest widoczna od razu.

## Prywatność {#privacy}

Aplikacja nie ma kont, reklam ani analityki i nie uruchamia niczego w tle. Jej [polityka prywatności](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) wymienia, co przechowuje i co dokąd wysyła.
