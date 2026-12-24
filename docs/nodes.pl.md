# Węzły

Węzeł to inny BombVault, który dołączył do Twojego za pomocą frazy z dwunastu słów, na przykład na VPS-ie, na małym serwerze u znajomego albo na komputerze z [aplikacją desktopową](desktop.md). BombVault, do którego dołączył, na tej stronie nazywany **instancją domową**, może planować jego kopie zapasowe: co kopiuje, kiedy i dokąd trafiają kopie. Węzłem zarządzasz z interfejsu WWW instancji domowej, obok własnych elementów.

![Karta węzła vps-falkenstein na stronie Instancje: Połączono, jego wersja, jego kopie na serwerze odbiorczym i to, kiedy każda sekcja robi kopie.](assets/screenshots/nodes/card-dark.png#only-dark)
![Karta węzła vps-falkenstein na stronie Instancje: Połączono, jego wersja, jego kopie na serwerze odbiorczym i to, kiedy każda sekcja robi kopie.](assets/screenshots/nodes/card-light.png#only-light)

## Jak to działa {#how-it-works}

- **Węzeł sam tworzy swój klucz.** Gdy instancja domowa go przyjmuje, węzeł tworzy klucz, z którego wywodzą się jego łącze i jego kopie, i przekazuje instancji domowej kopię przez grupę, zapieczętowaną tak, że otworzy ją tylko ona. Dzięki tej kopii instancja domowa dociera do węzła i otwiera jego kopie zapasowe.
- **Węzeł nie potrzebuje otwartego portu.** Instancja domowa i węzeł rozmawiają przez relay własnym, prywatnym łączem. Instancja domowa zaczyna każde wywołanie i je podpisuje, a węzeł nie prosi instancji domowej o nic poza swoim powitaniem. Jedyne miejsce docelowe, które wymaga otwartego portu, to [trzymanie kopii na węźle](#keep-on-node).
- **Kopie zapasowe nigdy nie idą przez relay.** Węzeł wysyła je prosto tam, gdzie wybierzesz: na serwer odbiorczy instancji domowej, do jednego z miejsc docelowych instancji domowej albo na rest-server na samym węźle.
- **Instancja domowa planuje kopie węzła.** Dopóki instancja domowa planuje węzeł, uruchamia jego kopie, pilnuje, jak idą, i wysyła alerty. Gdy **Pozwól temu serwerowi planować** jest wyłączone, węzeł pozostaje członkiem grupy i robi kopie według własnego planu.
- **Serwer kopiuje kontenery i zestawy folderów, komputer kopiuje foldery.** Maszyny wirtualne, dysk flash, zbiory danych ZFS i autokopia zostają przy pełnych instalacjach.
- **Węzły dodane plikiem compose działają dalej.** Taki węzeł zachowuje swój `APP_KEY` i `NODE_HOME`, a ta strona dotyczy także jego. Nowe węzły dołączają za pomocą frazy.

Łącze używa własnego relay instancji domowej, gdy jej grupa go ma, a w przeciwnym razie relay projektu.

## Zanim zaczniesz {#before-you-start}

- **Hasło logowania na instancji domowej.** Dwanaście słów pojawia się dopiero po ponownym zalogowaniu hasłem, zobacz [Logowanie](configuration.md#login). Zwolnienie węzła i otwieranie jego elementów też wymagają zalogowania.
- **BombVault na nowej instancji.** Na serwerze zainstaluj go tak, jak opisują [Pierwsze kroki](getting-started.md#generic-docker-host). Na komputerze z Windows albo Linuksem zainstaluj [aplikację desktopową](desktop.md#install). BombVault, który ma własne węzły, nie może sam zostać węzłem.
- **Miejsce na kopie zapasowe**, jedno z trzech opisanych w [Dokąd trafiają kopie](#placement). Najbezpieczniejszy jest serwer odbiorczy, bo węzeł nie może tam niczego usunąć.

## Dodawanie węzła {#add}

1. Na instancji domowej otwórz **Instancje** i wybierz **Dodaj** w prawym dolnym rogu.
2. **Rodzaj.** Wybierz **Serwer z BombVault** albo **Komputer** i wybierz **Dalej**. Gdy sekcja **Zbiory danych ZFS** jest włączona, okno proponuje też **Serwer ZFS**, na którym nie działa BombVault i z którym łączy się przez SSH, zobacz [Wysyłanie na serwer ZFS](zfs-datasets.md#replica-push).
3. **Fraza.** Wybierz **Pokaż frazę** i zaloguj się ponownie, jeśli instancja domowa o to poprosi. Pojawia się dwanaście słów, a **Kopiuj** kopiuje je do schowka. Jeśli instancja domowa nie należy jeszcze do żadnej grupy, wybierz zamiast tego **Wygeneruj frazę**. Potem wpisz słowa na nowej instancji:

    - **Na serwerze** otwórz tam interfejs WWW BombVault, przejdź do **Ustawienia, Parowanie**, wybierz **Wpisz frazę** i wpisz dwanaście słów.
    - **Na komputerze** wybierz **Połącz z moim serwerem** przy pierwszym uruchomieniu aplikacji desktopowej albo później **Wpisz frazę** w **Ustawienia, Parowanie**, zobacz [Dołączanie do serwera](desktop.md#join).

    Okno czeka z komunikatem **Oczekiwanie na dołączenie serwera…**, a potem pokazuje **vps-helsinki dołączył do tego serwera.** Wybierz **Dalej**.

4. **Planowanie.** **Pozwól temu serwerowi planować** jest włączone. Wybierz, dokąd trafiają kopie, i uzupełnij to, o co pyta dane miejsce. **Robi kopie codziennie o** to godzina startu obu sekcji. Instancja domowa proponuje pół godziny po własnych kopiach kontenerów, żeby oba zadania nie sięgały naraz po te same dyski. Później na karcie możesz dać każdej sekcji własny plan.

    ![Krok Planowanie: wybrany serwer odbiorczy, Adres dla węzłów wypełniony adresem https i Robi kopie codziennie o 03:00.](assets/screenshots/nodes/add-placement-dark.png#only-dark)
    ![Krok Planowanie: wybrany serwer odbiorczy, Adres dla węzłów wypełniony adresem https i Robi kopie codziennie o 03:00.](assets/screenshots/nodes/add-placement-light.png#only-light)

5. Wybierz **Gotowe**. Instancja domowa zapisuje plan, mówi węzłowi, dokąd trafiają jego kopie, sprawdza, czy węzeł tam dociera, i pokazuje **Kopie zapasowe trafiają do miejsca https://backup.tower.example.org.**

Gdy **Pozwól temu serwerowi planować** jest wyłączone, po **Gotowe** węzeł zostaje członkiem grupy i dalej działa według własnego planu. Karta węzła ma ten sam przełącznik, żeby włączyć planowanie później. Dopóki instancja domowa planuje węzeł, własny harmonogram węzła pomija jego kontenery i foldery, a uruchamia je instancja domowa.

Komputer działa tak samo, z dwiema różnicami: kopiuje tylko foldery, więc **Robi kopie codziennie o** uruchamia jego foldery, i nie może sam trzymać swoich kopii. Jeśli adres serwera odbiorczego działa tylko w Twojej sieci domowej, krok o tym mówi. Laptop poza domem wstrzymuje wtedy kopie, dopóki nie wróci do domu albo nie połączy się przez VPN.

### Przykład: VPS, który robi kopie na serwer odbiorczy {#example-vps}

Instancja domowa to maszyna Unraid o nazwie `tower`, na której działa [serwer odbiorczy](offsite-recovery.md#receiving-server). Reverse proxy publikuje go jako `https://backup.tower.example.org`. Na VPS-ie `vps-helsinki` działają Nextcloud i Caddy, a ich dane leżą w `/srv/appdata`.

1. Na VPS-ie uruchom BombVault ze zwykłym plikiem compose, z wolumenem Host Data i `HOST_SOURCE_ROOT` ustawionymi na `/srv/appdata` i z własnym `APP_KEY`, zobacz [Jedno wymagane ustawienie](getting-started.md#the-one-required-setting). Port jest przypięty do `127.0.0.1`, więc interfejs WWW nie jest dostępny z internetu:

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

2. `docker compose up -d`, potem otwórz tunel poleceniem `ssh -L 3443:localhost:3443 vps-helsinki` i otwórz `https://localhost:3443` na swoim komputerze.
3. Na `tower`: **Instancje**, **Dodaj**, **Serwer z BombVault**, **Dalej**, **Pokaż frazę**. Na VPS-ie: **Ustawienia, Parowanie**, **Wpisz frazę** i wpisz dwanaście słów.
4. Kilka sekund później okno na `tower` pokazuje **vps-helsinki dołączył do tego serwera.** Wybierz **Dalej**.
5. Wybierz **Serwer odbiorczy tej instancji** i wpisz `https://backup.tower.example.org` w **Adres dla węzłów**. Kontenery instancji domowej robią kopie o 02:30, więc okno proponuje 03:00. Zostaw to i wybierz **Gotowe**.
6. O 03:00 instancja domowa uruchamia kopie węzła. Następnego ranka karta `vps-helsinki` na stronie **Instancje** pokazuje jego ostatnią kopię, a **Kopie zapasowe** wymieniają jego kontenery w osobnej sekcji.

Jak BombVault znajduje dane kontenera na zwykłym hoście Docker, opisuje [Wykrywanie źródeł kopii zapasowej](configuration.md#backup-source-detection).

## Dokąd trafiają kopie {#placement}

Każdy węzeł ma jedno miejsce docelowe dla obu swoich sekcji. **Zmień miejsce docelowe** na jego karcie zmienia je, gdy węzeł jest online. Nowe miejsce dostaje nowe repozytoria, a kopie w starym miejscu zostają tam, gdzie są.

### Serwer odbiorczy tej instancji {#to-receiver}

Węzeł zapisuje na serwer odbiorczy instancji domowej w trybie append-only: może dodawać kopie, ale żadnej nie usunie. Dostaje tam własny login, nazwany od węzła, i po jednym repozytorium na sekcję we własnym folderze. Instancja domowa dodaje do każdego repozytorium własny klucz i sama je porządkuje, bo węzeł tego nie potrafi.

Jeśli instancja domowa nie ma jeszcze serwera odbiorczego, krok to mówi i proponuje **Skonfiguruj serwer odbiorczy**. Instancja domowa nie potrzebuje do tego grupy. Wybierz folder na udziale i port, kliknij **Skonfiguruj i dalej**, a potem **Gotowe**, gdy okno pokaże serwer, i krok idzie dalej z nim. Szczegóły są w sekcji [Serwer odbiorczy](offsite-recovery.md#receiving-server).

Węzeł dociera do serwera pod **Adres dla węzłów**, który ustawiasz w kroku Planowanie albo w oknie **Serwer odbiorczy**. Węzeł zwykle wysyła z internetu, więc adres musi być jednym z tych:

- `https://`, na przykład za reverse proxy, Pangolinem albo tunelem. Gdy serwer pokazuje własny certyfikat zamiast certyfikatu publicznego urzędu, wklej go w formacie PEM w **Certyfikat**.
- `http://` z prywatnym adresem IP, na przykład `10.0.0.5` na łączu WireGuard albo `100.101.102.103` w Tailscale.

Zwykłe `http://` na publiczny adres jest odrzucane, bo węzeł wysyłałby kopie przez internet bez szyfrowania. Gdy zmienisz adres, instancja domowa powiadamia każdy węzeł korzystający z odbiornika, a węzeł, którego akurat nie ma, dowie się o tym po powrocie.

### Miejsce docelowe {#to-location}

Węzeł zapisuje do jednego z miejsc docelowych instancji domowej, do którego sam dociera: do usługi S3 albo serwera REST, przez `https://` albo pod prywatnym adresem. Jego repozytoria leżą tam w `bombvault-node-<node id>-containers` i `bombvault-node-<node id>-files`.

Węzeł loguje się [zapisanymi danymi logowania](offsite-recovery.md#sign-ins) utworzonymi dla niego, które muszą być inne niż te, którymi instancja domowa zapisuje w tym miejscu. Najpierw je dodaj, jeśli okno mówi, że ich nie ma. Z tymi danymi logowania węzeł zwykle może usuwać to, co leży w miejscu docelowym, inaczej niż na serwerze odbiorczym, i okno to mówi.

### Trzymaj je na węźle {#keep-on-node}

Węzeł sam trzyma swoje kopie za własnym rest-serverem w trybie append-only, a instancja domowa pobiera kopię każdej sekcji do własnej pamięci. To pasuje do serwera, któremu instancja domowa nie może zaoferować miejsca. To jedyne miejsce docelowe, które wymaga otwartego portu, a komputer go nie oferuje.

![Krok Planowanie z wybranym Trzymaj je na węźle, adresem https://203.0.113.7:8443 i uwagą o otwartym porcie.](assets/screenshots/nodes/add-keep-dark.png#only-dark)
![Krok Planowanie z wybranym Trzymaj je na węźle, adresem https://203.0.113.7:8443 i uwagą o otwartym porcie.](assets/screenshots/nodes/add-keep-light.png#only-light)

1. W **Adres węzła** wpisz, gdzie instancja domowa dociera do węzła: jego publiczny adres i wolny port, na przykład `https://203.0.113.7:8443`, bez folderu na końcu. `http://` używaj tylko z prywatnym adresem, jak wyżej.
2. Węzeł uruchamia na tym porcie kontener `bombvault-node-rest-server`, z repozytoriami w folderze `bombvault-node` pod Host Data. Przy `https://` tworzy certyfikat dla tego adresu, a instancja domowa go przypina.
3. Przepuść port przez zaporę węzła, żeby instancja domowa mogła do niego dotrzeć. Port zajęty przez inny kontener na węźle jest odrzucany z nazwą tego kontenera.

Instancja domowa pobiera sekcję zaraz po zakończeniu jej kopii na węźle, a awaryjnie co godzinę, kwadrans po pełnej, także przy wyłączonym **Pobieranie**. To, co instancja domowa pobrała, zostaje na instancji domowej jak każda [pobrana kopia](offsite-recovery.md#receiver), nawet gdy węzła już nie ma. Węzeł sam porządkuje swoje repozytoria, gdy instancja domowa o to poprosi, bo jego rest-server nie przyjmuje usunięć, a jego zestawy folderów pomijają folder `bombvault-node`, więc nigdy nie kopiuje własnych kopii.

### Kopie poza siedzibą razem z kopiami instancji domowej {#copy-onward}

Włącz **Kopiuj poza siedzibę razem z kopiami tej instancji** w kroku Planowanie albo w **Zmień miejsce docelowe**, a instancja domowa kopiuje kontenery i zestawy folderów węzła do tych miejsc docelowych, do których kopiują jej własne sekcje Containers i Foldery, według tego samego planu. Węzeł nie potrzebuje do tego własnego folderu ani własnego planu kopii.

- Kopie leżą w tych samych repozytoriach co kopie instancji domowej, pod hostem węzła. Reguły instancji domowej w tym miejscu ich nie ruszają, a instancja domowa przechowuje je według reguły węzła, tej samej, według której [porządkuje kopie węzła](#schedule).
- Instancja domowa czyta repozytoria węzła własnym kluczem i zapisuje z własnymi danymi logowania do tego miejsca. Węzeł nie dostaje nowych danych logowania, a serwer odbiorczy zostaje w trybie append-only. Przy węźle, który sam trzyma swoje kopie, instancja domowa kopiuje to, co pobrała.
- Repozytoria węzła mają własne ustawienia chunkera, więc ich kopie dzielą w tym miejscu niewiele danych z kopiami instancji domowej.
- W miejscu append-only nic się nie starzeje, tak jak przy własnych kopiach instancji domowej. [Wspólne repozytorium](offsite-recovery.md#shared-repository) nie dostaje kopii węzła, bo jego właściciel porządkuje je według reguł serwerów grupy.
- Karta pokazuje **Kopie trafiają do** i miejsca docelowe. Nieudana kopia jest błędem na karcie i wysyła alert, zobacz [Pilnowanie węzłów](#watch).
- Po wyłączeniu instancja domowa nic już nie kopiuje. Kopie, które już są, zostają, a reguły instancji domowej nadal ich nie ruszają.

#### Przykład: VPS kopiowany do B2 razem z kontenerami instancji domowej {#example-copy-onward}

`tower` trzyma w **Jak długo przechowywać** 7 kopii każdego kontenera i co noc o 04:00 kopiuje swoją sekcję Containers do bucketu B2. Bucket trzyma ostatnie 14. `vps-helsinki` robi kopie na serwer odbiorczy `tower`, gdzie jego kopie starzeją się według tych samych 7. Z włączonym przełącznikiem `tower` o 04:00 kopiuje do bucketu także kontenery VPS. Bucket ma wtedy 14 kopii każdego kontenera `tower` i 7 każdego kontenera VPS.

## Kiedy węzły robią kopie {#schedule}

Harmonogramem każdego węzła, który planuje, zarządza instancja domowa. Karta pokazuje plan dla każdej sekcji, na przykład **Containers** *codziennie o 2:00* i **Foldery** *co tydzień (nd) o 4:00*, a karta komputera pokazuje tylko **Foldery**. Kliknięcie otwiera ten sam edytor co w [Harmonogramy](schedules.md#plans), a zmiana zapisuje się od razu.

![Plan kontenerów węzła otwarty z jego karty, z Wył., Codziennie, Co tydzień, Co N dni i Cron.](assets/screenshots/nodes/schedule-dark.png#only-dark)
![Plan kontenerów węzła otwarty z jego karty, z Wył., Codziennie, Co tydzień, Co N dni i Cron.](assets/screenshots/nodes/schedule-light.png#only-light)

- **Węzeł, którego nie było**, uruchamia pominięte kopie, gdy tylko wróci. Instancja domowa sprawdza co pięć minut. Tak samo robi komputer, który był wyłączony albo uśpiony.
- **Zajęty węzeł** dostaje ponowne zapytanie pięć minut później.
- **Komputer wstrzymuje należną kopię**, gdy działa na baterii, jest w sieci z limitem danych, ktoś przy nim włączył pauzę albo nie może dotrzeć do miejsca, do którego trafiają jego kopie. Jego karta pokazuje wtedy **Kopia czeka** z powodem, na przykład **Na baterii**, obok **Ostatnia kopia zapasowa**.
- **Gdy instancja domowa porządkuje** stare kopie węzła, węzeł niczego nie uruchamia, dopóki instancja domowa nie skończy. Na serwerze odbiorczym i na samym węźle to okno otwiera się w każdą niedzielę o 03:00 i trwa do sześciu godzin. W miejscu docelowym idzie za planem kopii poza siedzibą, jaki instancja domowa ma dla tego miejsca. Instancja domowa przechowuje kopie według własnej reguły sekcji w **Jak długo przechowywać** albo według reguły miejsca, jeśli ją ma.
- **Na liście przebiegów węzła** kopie i przywracania uruchomione przez instancję domową są oznaczone jako uruchomione przez instancję domową.

## Pilnowanie węzłów {#watch}

Karta **Węzły** w przeglądzie podsumowuje twoje węzły: ile jest połączonych, a które mają błędy lub otwarte anomalie albo są nieaktywne. Pojawia się, gdy masz jakiś węzeł. Kliknięcie prowadzi na stronę **Instancje**, gdzie każdy węzeł ma własną kartę z ostatnią kopią i błędami.

![Karta Węzły w przeglądzie: jeden z trzech węzłów połączony, dwa błędy, jedna anomalia i jeden nieaktywny węzeł.](assets/screenshots/nodes/overview-card-dark.png#only-dark)
![Karta Węzły w przeglądzie: jeden z trzech węzłów połączony, dwa błędy, jedna anomalia i jeden nieaktywny węzeł.](assets/screenshots/nodes/overview-card-light.png#only-light)

Instancja domowa wysyła jeden alert na epizod przez swoje [kanały powiadomień](notifications.md), a następny dopiero wtedy, gdy ten epizod się skończy:

- **Kopia się nie udała**, na przykład *BombVault: vps-helsinki: backup failed*, z elementem i przyczyną. Epizod kończy późniejsza udana kopia tego elementu.
- **Węzeł jest poza zasięgiem**, na przykład *BombVault: vps-helsinki is out of reach*. Instancja domowa czeka tyle, ile wynosi najkrótszy wyłącznik martwego człowieka na repozytoriach węzła, czyli 26 godzin, jeśli tego nie zmienisz, albo 6 godzin, dopóki węzeł nie ma jeszcze miejsca docelowego.
- **Kopia poza siedzibą się nie udała**, na przykład *BombVault: vps-helsinki: off-site copy failed*, gdy instancja domowa nie mogła skopiować kopii węzła do jednego ze swoich miejsc docelowych. Epizod kończy następna kopia, która się uda.

Nadzór odbiornika na instancji domowej obejmuje też każde repozytorium węzła, z wyłącznikiem martwego człowieka i codziennym `restic check` o 04:00, zobacz [Odbiornik i pobierający](offsite-recovery.md#receiver).

## Elementy węzła {#entries}

W **Kopie zapasowe** listy Containers i Foldery mają pod Twoimi elementami sekcję dla każdego węzła, a komputer ma ją tylko na liście Foldery. Własny kontener węzła jest pominięty. **Utwórz kopię teraz** w menu elementu uruchamia jego kopię na węźle, a **Otwórz** otwiera jego stronę.

W sekcji węzła na liście Foldery **Dodaj zestaw folderów** dodaje zestaw folderów na węźle, a **Edytuj** w menu zestawu go zmienia. Oba otwierają to samo okno co dla Twoich własnych zestawów. Wybór folderów w tym oknie przegląda foldery węzła, ale nie tworzy tam nowych.

![Sekcja węzła vps-falkenstein na liście Containers: nextcloud, nextcloud-db, caddy i uptime-kuma.](assets/screenshots/nodes/backups-section-dark.png#only-dark)
![Sekcja węzła vps-falkenstein na liście Containers: nextcloud, nextcloud-db, caddy i uptime-kuma.](assets/screenshots/nodes/backups-section-light.png#only-light)

Strona elementu węzła pokazuje **Na węźle** i nazwę węzła oraz wymienia jego kopie. **Przywróć** przy jednej z nich przywraca element na węźle i zastępuje to, co jest tam teraz. Kontener zostaje na ten czas zatrzymany, tak jak na instancji domowej.

![Strona nextcloud na vps-falkenstein z jego kopiami i przyciskiem Przywróć przy każdej.](assets/screenshots/nodes/entry-dark.png#only-dark)
![Strona nextcloud na vps-falkenstein z jego kopiami i przyciskiem Przywróć przy każdej.](assets/screenshots/nodes/entry-light.png#only-light)

Przez instancję domową docierasz do stałej listy własnych tras węzła: jego kontenerów, zestawów folderów, przebiegów i anomalii oraz do robienia ich kopii i przywracania. Ustawienia, klucze i pamięć węzła pozostają poza zasięgiem, a nic na tej liście niczego nie usuwa. Zobacz [Węzły w API](api.md#nodes).

## Ponowne łączenie i zwalnianie {#replace-release}

**Połącz ponownie** na karcie węzła znów pokazuje dwanaście słów, po zalogowaniu hasłem. Użyj tego, gdy węzeł został postawiony od nowa, na tym samym serwerze albo na innym: zainstaluj tam BombVault, wpisz słowa w **Ustawienia, Parowanie** i wyłącz stary serwer, jeśli jeszcze działa. Węzeł odzyskuje swój klucz przez łącze grupy i odnajduje swoje kopie. Instancja domowa przechowuje dla każdego węzła jego zestawy folderów, kontenery z tym, czego trzeba, żeby je odtworzyć, i przebiegi, a przed następną kopią oddaje mu to wszystko, więc węzeł może przywrócić kontener, którego już nie ma. Na nowym serwerze węzeł, który sam trzyma swoje kopie, zaczyna z pustymi repozytoriami. Jego wcześniejsze kopie zostają w tych, które pobrała instancja domowa.

BombVault, który działał sam, zanim zajął miejsce węzła, dalej trzyma się własnego planu, a jego karta pokazuje, że czeka na zaplanowanie. Gdy tylko włączysz **Pozwól temu serwerowi planować**, jego kopie trafiają tam, gdzie trafiały kopie starego węzła, a instancja domowa oddaje mu to, co przechowała.

Węzeł dodany plikiem compose wraca z tym samym plikiem: ten sam `APP_KEY` i `NODE_HOME` sprawiają, że to znów ten sam węzeł. Dwa serwery z tym samym `APP_KEY` liczą się jako jeden węzeł, więc nigdy nie uruchamiaj obu.

**Zwolnij** puszcza węzeł wolno. Przestaje przyjmować polecenia od instancji domowej i nie robi już dla niej żadnych kopii. Jego kopie zostają tam, gdzie są, podobnie jak każda kopia, którą pobrała instancja domowa. Jego login na serwerze odbiorczym znika, a instancja domowa przestaje pilnować jego repozytoriów. Węzeł, którego nie ma, gdy go zwalniasz, zachowuje kartę ze stanem **Trwa zwalnianie**, dopóki się o tym nie dowie. Żeby instancja domowa znów go planowała, dodaj go przez **Dodaj** jako nowy węzeł.

## Bezpieczeństwo {#security}

Jeśli instancja domowa zostanie przejęta, atakujący kontroluje też jej węzły, a węzeł serwerowy ma w ręku Dockera swojego serwera, czyli tam roota. Chroń instancję domową hasłem i trzymaj ją z dala od internetu. Jeśli przejęty zostanie węzeł, atakujący nie dostaje innego węzła ani repozytorium innego węzła i nie może usunąć historii na serwerze odbiorczym. Szczegóły są w [Węzły w modelu bezpieczeństwa](configuration.md#nodes).

[Zestaw odzyskiwania](offsite-recovery.md#recovery-kit) ma rozdział **Węzły** z kluczem każdego węzła, jego hasłem restic i jego repozytoriami, więc możesz przywrócić węzeł albo jego kopie zwykłym resticiem.
