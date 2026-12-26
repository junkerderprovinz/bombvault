# Ustawienia

**Ustawienia** to piętnaście kafelków. Każdy kafelek to strona z kartami, a każda zmiana jest zapisywana na bieżąco, z krótkim błyskiem na kontrolce albo drżeniem, gdy serwer ją odrzuci. Kilka okien zachowuje przycisk **Zapisz**, bo zapisanie ich w połowie byłoby niebezpieczne, jak logowanie albo hasło logowania. Wyjaśnienia stoją w dymkach (i) obok każdej kontrolki.

Naciśnij `/` gdziekolwiek w ustawieniach, aby przeszukać je wszystkie, także po nazwach, jakie strony miały w dawniejszych wersjach. Ctrl+K (Cmd+K na Macu) otwiera szybkie wyszukiwanie we wszystkich stronach, ustawieniach i wpisach. Kolejność kafelków można zmienić w **Wygląd**. Gdy kolumna kafelków obok strony by ją ścisnęła, jak w oknie o szerokości około 1200 pikseli, kafelki zmieniają się w pasek nad stroną, który przewija się na boki. Na telefonie kafelki są listą, a każdy otwiera własną stronę.

![Ustawienia z otwartym kafelkiem Ogólne.](assets/screenshots/getting-started/settings-rail-dark.png#only-dark)
![Ustawienia z otwartym kafelkiem Ogólne.](assets/screenshots/getting-started/settings-rail-light.png#only-light)

Ta strona wymienia każdy kafelek i jego karty oraz odsyła do strony, która objaśnia każdą z nich dokładniej.

## Ogólne {#general}

- **Sekcje** włączają lub wyłączają każdą sekcję: **Containers**, **Maszyny wirtualne**, **Flash**, **Foldery**, **Zbiory danych ZFS** i **Autokopia**. Sekcja, która jest wyłączona, nie jest kopiowana według żadnego harmonogramu, także według własnego planu elementu, a jej elementy się nie liczą. **Utwórz kopię teraz** nadal działa. **Flash** widać tylko na Unraid.
    - **Automatyczne zrzuty baz danych** dotyczą każdego kontenera. Wszystko, co dotyczy jednego kontenera, jest na jego stronie. Zobacz [Zrzuty baz danych](backups.md#database-dumps).

## Wygląd {#look}

- **Wygląd**: **Język** (42 języki), **Pokazuj prędkości w** (**MB/s** lub **Mbit/s**), **Motyw** (**Ciemny**, **Jasny** lub **Systemowy**) z opcją **OLED** pod spodem, która daje ekranom OLED i AMOLED prawdziwą czerń, dopóki widać ciemny motyw, **Narożniki**, **Animacja** (**Wył.**, **Subtelny**, **Dziki** lub **Burzliwy**), **Ciche powiadomienia**, które ukrywają komunikaty o sukcesie, jak potwierdzenia zapisu, oraz **Kolejność stron ustawień**, gdzie przytrzymujesz kafelek i przeciągasz go na miejsce albo używasz Alt i klawiszy strzałek.
- **Etykiety**: ile z kontrolki jest pokazane, osobno dla **Przyciski**, **Panel boczny**, **Karty** i **Panel dolny**: **Tekst**, **Tekst i symbol**, **Symbol** albo **Reaktywny**, który pokazuje sam symbol i wsuwa słowa, gdy go wskażesz. **Panel boczny** dotyczy tylko układu na komputerze, a **Panel dolny** tylko układu w telefonie.
- **Kolory**: jeden **Kolor akcentu** albo **Tryb tęczowy**, w którym każdy wiersz listy dostaje własny kolor z palety ośmiu. Tryb tęczowy dodaje **Tryb disco**, w którym kolory powoli przechodzą do następnego, **Tryb reaktywny**, w którym kolor wiersza widać tylko, gdy go wskażesz, gdy działa albo jest zaznaczony, **Rotacja kolorów** i samą **Paletę kolorów**. Różdżka na początku kolorów akcentu, **Kolor systemu**, przejmuje własny kolor Twojego urządzenia: Material You w aplikacji na Androida od Androida 12 oraz kolor systemu w Firefoksie i Safari. Pojawia się tylko tam, gdzie urządzenie ma taki kolor.

BombVault trzyma wygląd na serwerze. Przeglądarka, która przychodzi pierwszy raz, przejmuje go. **OLED** i **Kolor systemu** to wyjątek: każde urządzenie zachowuje je dla siebie, bo zależą od jego ekranu. Gdy Twój system prosi o mniej ruchu, to zawsze wygrywa z **Animacja**.

## Powiadomienia {#notifications}

**Powiadomienia** z podsumowaniami, **Zgłaszaj opóźnione kopie zapasowe** i **Cotygodniowe podsumowanie** oraz **Kanały**, czyli lista kanałów typu Unraid, ntfy, Gotify, Discord, Slack, Matrix, e-mail, Apprise, webhook i Healthchecks, każdy z własnym przełącznikiem, **Powiadom** i **Wyślij test**. Zobacz [Powiadomienia](notifications.md).

## Harmonogram {#schedule}

**Tydzień**, **Pełna kopia**, **Harmonogramy według sekcji**, **Kopie poza siedzibą według sekcji**, **Zaplanowane elementy**, **Kolejność**, **Containers** i **Bezczynność przed kopią**. Zobacz [Harmonogramy](schedules.md).

## Miejsca docelowe {#storage-locations}

- Lista Twoich miejsc docelowych z **Dodaj miejsce docelowe**. Kliknięcie otwiera stronę miejsca, zobacz [Strona miejsca docelowego](offsite-recovery.md#location-page).
    - **Pokaż także na pasku bocznym** przypina stronę Miejsca docelowe do paska bocznego.
- **Dane logowania**: zapisane logowania z gwiazdką domyślną, zobacz [Dane logowania](offsite-recovery.md#sign-ins).
- **Miejsca docelowe według sekcji**: przepływ 3-2-1, gdzie każda linia jest przełącznikiem, zobacz [Ustawienia domyślne dla sekcji](offsite-recovery.md#placement-defaults).
- **Repozytoria**: repozytoria utworzone dla pojedynczych elementów, zobacz [Ustawienie dla elementu](offsite-recovery.md#placement).
- **Jak długo przechowywać** pokazuje **Co usunęłoby następne uruchomienie**, dla każdego repozytorium i elementu, zanim to nastąpi. Niczego nie zmienia i niczego nie blokuje, więc odpowiada nawet podczas kopii.
- **Kopie poza siedzibą**: jeden wiersz na sekcję z **Testuj połączenie**, **Replikuj teraz** i **Skonfiguruj** albo **Edytuj**, a także **Bez kopii poza siedzibą**, dopóki żadna sekcja nie kopiuje poza siedzibę, zobacz [Kopie poza siedzibą](offsite-recovery.md#off-site-copies).
- **Przepustowość poza siedzibą**: **Limit wysyłania** i **Limit pobierania** dla każdej kopii. 0 znaczy bez limitu.

Karta **Streaming**, która obniża limit wysyłania, gdy Plex, Jellyfin lub Emby streamują, leży na samej stronie Miejsca docelowe.

## Przywracanie {#restore}

- **Foldery przywracania**: **Domyślny folder przywracania** dla przywracania do folderu, z **Podfolder dla każdej sekcji** i **Wyjątek** dla każdej sekcji. Zobacz [Dokąd trafia przywracanie do folderu](restore.md#folders).
- **Rejestry kontenerów**: logowania do prywatnych rejestrów, jak obraz `ghcr.io` dla sponsorów. Przywracanie używa ich do pobrania brakującego obrazu, a aktualizacja po kopii do sprawdzenia nowszego. Obrazy publiczne są pobierane bez nich. **Dodaj rejestr** oferuje rejestry publiczne, własne, te u dostawcy chmury i **Inny rejestr** dla dowolnego adresu.
- **Na wypadek awarii**: **Pobierz zestaw odzyskiwania**, który wymaga hasła logowania. Zobacz [Zestaw odzyskiwania](offsite-recovery.md#recovery-kit).
    - Link do strony **Przywracanie**.

## Weryfikacja {#verify}

- **Sprawdź kopie zapasowe**: wynik ostatniego `restic check` dla każdej sekcji, z **Odblokuj** i **Przytnij** pod **Więcej** w każdym wierszu. **Odblokuj** czyści starą blokadę i zostawia taką, która jest nadal odświeżana, a **Przytnij** stosuje reguły przechowywania na żądanie.
- **Automatyczne kontrole**: zaplanowane sprawdzanie przywracania z **Próbka danych** i celami testów, **Test uruchomienia**, który przywraca też jeden kontener do odizolowanej kopii i ją uruchamia, **Zaplanowana próba DR poza siedzibą** i **Sprawdzaj ochronę przed usunięciem**, czyli zaplanowany test manipulacji. Zobacz [Próby DR](offsite-recovery.md#dr-drills) i [Test manipulacji](offsite-recovery.md#tamper-test).
- **Anomalie**: wykrywanie, czułość i to, które znaleziska wysyłają wiadomość. Zobacz [Anomalie](anomalies.md).

## Migawki {#snapshots}

- **Harmonogramy migawek** robią migawki zbioru danych ZFS, podwolumenu btrfs albo VM i zachowują najnowsze. Harmonogram usuwa tylko migawki, które sam zrobił, i nigdy takiej, którą przytrzymujesz albo której nazwa została zmieniona.
- Link do strony **Migawki**, która pokazuje wszystkie migawki ZFS, btrfs i VM na serwerze, także te z innych narzędzi. Tam je robisz, zmieniasz im nazwy, przytrzymujesz je i usuwasz. Migawka zostaje na tym samym dysku co dane i ginie razem z nim, więc nie zastępuje kopii zapasowej.
    - **Pokaż także na pasku bocznym** przypina stronę Migawki do paska bocznego.

## Instancje {#instances}

- **Wiele serwerów** włącza części grupy: **Instancje**, stronę z kartą dla każdego członka, **Odbiornik** i **Pobieranie**. Zobacz [Instancje i role](offsite-recovery.md#roles).
    - Link do strony Instancje, z częściami, które są włączone.
    - **Pokaż także na pasku bocznym** przypina stronę Instancje do paska bocznego.

## Bezpieczeństwo {#security}

Karta **Logowanie**:

- **Hasło**: hasło logowania dowolnej długości. Poniżej 12 znaków strona proponuje dłuższe. Zmiana lub wyczyszczenie prosi o obecne i, przy włączonym uwierzytelnianiu dwuskładnikowym, o kod.
- **Uwierzytelnianie dwuskładnikowe**: kod z aplikacji uwierzytelniającej dodatkowo do hasła, z ośmioma kodami odzyskiwania pokazanymi raz.
- **Klucze dostępu**: logowanie kluczem w telefonie, laptopie albo kluczu sprzętowym. Potrzebują prawdziwej nazwy domeny i certyfikatu, któremu ufa przeglądarka.
- Gdy hasło jest ustawione, **Wymagaj logowania** można wyłączyć, a wtedy każdy w twojej sieci otwiera BombVault bez hasła. To, co przechowuje, pozostaje zaszyfrowane.
- **Adres tej instancji**: pod którym otwierasz BombVault, np. `https://bombvault.example.com`. Klucze dostępu i usługi logowania się nim kierują.

Karta **Szyfrowanie**:

- Czy hasło szyfruje to, co BombVault sam przechowuje, oraz kody odzyskiwania, które otwierają to na innej maszynie. Zobacz [Jedno hasło do wszystkiego](configuration.md#one-password).
- **Szyfruj kopie zapasowe**, domyślnie włączone.
- **Otwieraj kopie zapasowe swoim hasłem**, domyślnie włączone: po całkowitej utracie samo hasło wystarczy, żeby dostać się do kopii. Karta mówi, które miejsca docelowe jeszcze na nie czekają. Zobacz [Otwieranie kopii zapasowych hasłem](configuration.md#password-opens-backups).
- **Zestaw odzyskiwania**: **Otwórz** prowadzi do **Ustawienia, Przywracanie**, gdzie go pobierzesz.

Kilka rzeczy wymaga hasła logowania, jak zestaw odzyskiwania i depozyty kluczy. Zobacz [Model bezpieczeństwa](configuration.md#security-model).

## Parowanie {#pairing}

**Parowanie** z kartami kroków i **Wygeneruj frazę** albo **Wpisz frazę**. Gdy BombVault ma już frazę, karta **Ta instancja** zawiera jej nazwę, **Pokaż frazę** i **Zmień**, a te same słowa wprowadzają twoje instancje, twoje telefony i pozostałe aplikacje z rodziny. **Opuść grupę** wyjmuje BombVault z grupy. Parowanie z innymi twoimi urządzeniami i aplikacjami się kończy. Pod nią są urządzenia czekające na **Zatwierdź**, członkowie jako karty ze strony Instancje, inne aplikacje grupy z przełącznikiem dla każdego uprawnienia między aplikacjami i **Oddawaj kopie zapasowe aplikacjom** oraz karta **Relay** z jej trzema formami i **Co widzi Relay**. Zobacz [Parowanie instancji](offsite-recovery.md#pairing) i [Inne aplikacje grupy](offsite-recovery.md#fortress).

## Integracje {#integrations}

- **Serwer MCP**: klucze dla asystentów AI, **Wybierz klienta** i dziennik każdego klucza. Zobacz [Serwer MCP](mcp.md).
- **Tokeny API**: nazwane tokeny dla skryptów i pulpitów. Zobacz [Tokeny](api.md#tokens).
- **Usługi**: **Home Assistant** przez MQTT, **Znajdź w sieci** (mDNS jako `bombvault.local`) i **Udostępnij /metrics** dla Prometheusa, z **Token scrapowania (opcjonalnie)**. Zobacz [Home Assistant](api.md#home-assistant) i [Znajdź BombVault w sieci](api.md#mdns).
- **Widżet pulpitu**: token tylko do odczytu i adres dla dowolnego pulpitu pokazującego iframe, jak Homepage czy Heimdall, z samym dziennikiem aktywności na żywo. Zobacz [Widżet pulpitu](api.md#dashboard-widget).
- **SSH hosta**: klucz publiczny BombVault i **Testuj połączenie**, dla kopii maszyn wirtualnych i zbiorów danych ZFS oraz powiadomień Unraid. Zobacz [przewodnik po kopiach maszyn wirtualnych](vm-backup-ssh-setup.md).

## Aplikacje {#apps}

- **Aplikacja na Androida**: APK dla wydania, na którym działa Twój serwer, z kodem QR i wpisem F-Droid. Zobacz [Aplikacja na Androida](android.md#install).
- **ParleyPort**: kontener relay z szablonem Unraid i poleceniem Docker, które go uruchamia.
- **TollRoll**: jeden kafelek na Pulpicie Unraid dla BombVault i pozostałych aplikacji Twojej grupy. Zainstaluj go z Community Applications i pozwól mu dołączyć do grupy. Odczytuje aplikacje przez grupę i nie potrzebuje tokenu. Zobacz [Inne aplikacje grupy](offsite-recovery.md#fortress).

## System {#system}

- **Automatyczne kopie**: BombVault zapisuje kopię własnych ustawień codziennie o 03:00 i zachowuje siedem ostatnich plików. Dni, godzinę, liczbę i folder zmienia się na karcie. **Eksportuj ustawienia** i **Importuj ustawienia** robią to samo ręcznie: cała Twoja konfiguracja jako przenośny plik JSON, z danymi logowania albo bez nich. Import najpierw pokazuje **Ten plik zawiera** i pomija linki do miejsc docelowych, których już nie ma. Gdy hasło logowania jest ustawione, plik jest nim zablokowany, a przełącznik **Dane logowania** decyduje, czy trafią do niego także one. Zobacz [Przenośne ustawienia](configuration.md#portable-settings-export-and-import).
- **Wydajność**: **Wątki procesora**, **Limit rozmiaru pamięci podręcznej** dla pamięci podręcznej restic w `/config` i **Limit pamięci na kopię zapasową**, miękki limit, który spowalnia dużą kopię zamiast zabijać ją za brak pamięci.

## Info {#info}

- **Wersja**: wersja BombVaulta i stan jego aktualizacji. **Szukaj aktualizacji** pyta GitHuba o najnowsze wydanie. **Nowości** liczą zmiany, których jeszcze nie widziałeś, i otwierają okno, które je wypisuje. Gdy czeka nowsze wydanie, pokazują zamiast tego jego notatki, a **Jak zaktualizować** otwiera [Aktualizację](getting-started.md#update).
- **Komponenty**: rclone, restic i GlimStone w wersjach, które przynosi to wydanie. Każdy numer otwiera najnowsze wydanie swojego projektu.
- **Pomoc**: **Podręcznik** otwiera tę dokumentację, a **Zgłoszenie błędu** pobiera ZIP z usuniętymi danymi wrażliwymi do zgłoszenia na GitHubie. Wymaga hasła logowania.
- **O aplikacji**: projekt, jego licencja i jak skontaktować się z autorem.
