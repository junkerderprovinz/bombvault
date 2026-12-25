# Pierwsze kroki

Ta strona przeprowadzi Cię od świeżej maszyny Unraid do Twojej pierwszej kopii zapasowej.

## Wymagania {#requirements}

| Wymaganie | Uwagi |
|---|---|
| **Unraid 6.12+** | Wcześniejsze wersje nie są testowane. Unraid jest główną platformą, ale BombVault działa też na zwykłym hoście Dockera i na TrueNAS Scale (zobacz [Zwykły host Dockera](#generic-docker-host) i [TrueNAS SCALE](#truenas)). |
| **Lokalizacja repozytorium restic** | Ścieżka lokalna (zalecane: Twoja macierz lub cache), SMB, NFS lub dowolny backend rclone. |
| **Gniazdo Docker** | Montowane automatycznie przez szablon (`/var/run/docker.sock`). |
| **Flash Unraid** (`/boot`) | Montowany w całości automatycznie przez szablon (`/boot` do `/host/boot`). Zasila kopię flash i pozwala przywróconemu kontenerowi pojawić się ponownie jako normalna, edytowalna aplikacja Unraid. |
| **Maszyny wirtualne KVM** (opcjonalnie) | Kopia VM komunikuje się z libvirt przez SSH, bez montowania libvirt. Skonfiguruj to w **Ustawienia, Integracje, SSH hosta** (zobacz [Konfiguracja](configuration.md)). |
| **Zbiory danych ZFS** (opcjonalnie) | To samo połączenie SSH co przy kopiach VM, `zfs` na hoście oraz Host Data zmapowane jako `/mnt` z trybem dostępu Read/Write - Slave, domyślnym w szablonie. Zobacz [Zbiory danych ZFS](zfs-datasets.md). |
| **Aplikacja na Androida** (opcjonalnie) | Android 10 lub nowszy. Do kopii telefonu potrzebny jest 64-bitowy procesor ARM, a do parowania serwery w wersji 9.7.0 lub nowszej. Zobacz [Aplikacja na Androida](android.md). |

## Instalacja na Unraid {#install-on-unraid}

Najprostsza droga to **Community Applications**.

1. Otwórz zakładkę **Apps** w Unraid.
2. Wyszukaj **BombVault**.
3. Kliknij **Install**, ustaw wymagane zmienne (poniżej) i zastosuj.

!!! tip "Ręczna instalacja szablonu"
    Jeśli wolisz dodać szablon ręcznie:

    1. Przejdź do **Docker, Add Container, Template repositories** i dodaj:
       ```
       https://github.com/junkerderprovinz/unraid-apps
       ```
    2. Wyszukaj **BombVault** w Templates.
    3. Ustaw wymagane zmienne i kliknij **Apply**.

## Zwykły host Dockera {#generic-docker-host}

Nie Unraid? BombVault działa też jako zwykły kontener na dowolnym hoście Dockera. TrueNAS SCALE ma własne kroki w [TrueNAS SCALE](#truenas).

1. Pobierz z repozytorium gotowy do edycji plik [`deploy/docker-compose.generic.yml`](https://github.com/junkerderprovinz/bombvault/blob/main/deploy/docker-compose.generic.yml).
2. Skieruj wolumen Host Data na swój prawdziwy katalog danych. Komentarze w pliku to wyjaśniają.
3. `docker compose up -d`, a następnie otwórz `https://<ip-hosta>:3443/`.

Czym różni się to od Unraida:

- **Brak sekcji Flash.** Nie ma pendrive'a rozruchowego do zabezpieczenia ani odtworzenia, więc sekcja Flash nie ma tu nic do roboty. Zamiast tego, gdy Host Data sięga do `/etc` hosta, **Dodaj** na stronie Kopie zapasowe proponuje **Konfiguracja systemu** jako podpowiedź folderu: początkowy zestaw folderów z `/etc`, który przeglądasz i poprawiasz przed zapisaniem.
- **Brak natywnych powiadomień Unraida.** Własne kanały powiadomień BombVaulta (webhook, alerty o nieudanej replikacji poza siedzibę i tak dalej) działają normalnie. Pomijane jest tylko wysłanie do systemu powiadomień Unraida, bo takiego systemu tutaj nie ma.
- **Kopia maszyn wirtualnych jest opcjonalna i wymaga osobnego hosta libvirtd dostępnego przez SSH.** Zobacz zakomentowany blok w pliku compose. Zwykły host Dockera sam w sobie nie ma menedżera maszyn wirtualnych.
- **Brak kafelka na pulpicie.** TollRoll to wtyczka Unraida, więc ten krok również jest pomijany.
- **Odnajdywanie danych kontenera.** Bez konwencji `appdata` z Unraida folder danych kontenera jest odnajdywany na podstawie segmentów w `DATA_ROOT_SEGMENTS`, nazwanych woluminów Dockera, katalogu roboczego projektu Compose i etykiety `bombvault.data` (zobacz [Wykrywanie źródeł kopii zapasowej](configuration.md#backup-source-detection)). Nazwany wolumin spoza montowania Host Data jest odczytywany przez krótkotrwały kontener pomocniczy. Zestaw predefiniowany `/etc` sięga tylko do ścieżek wewnątrz montowania, więc potrzebuje Host Data obejmującego `/etc`.
- **`PLATFORM`.** Ustaw ją na `generic` albo `truenas`. Gdy nie jest ustawiona, BombVault rozpoznaje Unraid po jego własnym znaczniku na montowaniu flash, a wszystko inne traktuje jako zwykły host, i kroki tylko dla Unraida są pomijane, zamiast być próbowane i kończyć się błędem.

### TrueNAS SCALE {#truenas}

BombVault jest w katalogu aplikacji TrueNAS: otwórz **Apps, Discover Apps**, wyszukaj BombVault i zainstaluj go. Aplikacja z katalogu nie ma kopii zbiorów danych ZFS, bo katalog nie pozwala ustawić dla Host Data propagacji `rslave`, której te kopie potrzebują. Jeśli ich potrzebujesz, zainstaluj zamiast tego BombVault jako własną aplikację: **Apps, Discover Apps**, a potem **Install via YAML** w menu obok **Custom App**. Poniższy YAML opiera się na wpisie katalogu w folderze `truenas-apps` repozytorium, a do tego ustawia `rslave`. Zastąp `tank` swoją pulą.

```yaml
services:
  bombvault:
    image: junkerderprovinz/bombvault:latest
    hostname: bombvault
    restart: unless-stopped
    cap_drop: [ALL]
    cap_add: [CHOWN, DAC_OVERRIDE, FOWNER, SETGID, SETPCAP, SETUID, SYS_CHROOT]
    environment:
      PLATFORM: truenas
      HOST_SOURCE_ROOT: /mnt/tank
      HOST_MOUNT_ROOT: /mnt/tank
      # Dla kopii VM:
      # LIBVIRT_URI: qemu+ssh://root@<truenas-ip>/system?socket=/run/truenas_libvirt/libvirt-sock
    volumes:
      - /mnt/tank/apps/bombvault:/config
      - /var/run/docker.sock:/var/run/docker.sock
      - type: bind
        source: /mnt/tank
        target: /mnt/tank
        bind:
          propagation: rslave
    ports:
      - "30624:3443"
```

Następnie otwórz `https://<truenas-ip>:30624/`. To, co wymieniono w [Czym różni się to od Unraida](#generic-docker-host), dotyczy także tego przypadku, a na TrueNAS:

- **Uprawnienia (capabilities).** BombVault potrzebuje siedmiu powyższych. Bez `SETPCAP` kopie VM kończą się błędem, a bez `SYS_CHROOT` każdy kontener jest zatrzymywany na całą swoją kopię, zamiast być czytany z migawki.
- **Host Data** to ścieżka hosta na zbiorze danych, tutaj `/mnt/tank`, zamontowana pod tą samą ścieżką wewnątrz aplikacji. Dlatego `HOST_SOURCE_ROOT` i `HOST_MOUNT_ROOT` podają ją obie. `rslave` przekazuje montowania, które host wykonuje później, a tego potrzebują kopie zbiorów danych ZFS.
- **Dane w ixVolume nie są kopiowane.** Aplikacja, której pamięcią jest ixVolume, trzyma dane pod `/mnt/.ix-apps`, poza Host Data. BombVault zapisuje tylko definicję aplikacji, a przebieg podaje foldery, które pominął. Dla każdej aplikacji, której dane chcesz kopiować, wybierz pamięć **Host Path** na zbiorze danych pod Host Data.
- **Kopie VM i zbiorów danych ZFS** łączą się z TrueNAS przez SSH jako root. Włącz usługę SSH w **System, Services** i dodaj klucz publiczny z **Ustawienia, Integracje, SSH hosta** do użytkownika root w **Credentials, Users**. Kopie VM potrzebują też `LIBVIRT_URI` jak wyżej, bo libvirtd na TrueNAS nasłuchuje na własnym gnieździe. Gdy nie ustawiono ani `LIBVIRT_URI`, ani `LIBVIRT_HOST`, BombVault używa domyślnej bramy aplikacji jako hosta, bo `host.docker.internal` nie rozwiązuje się w aplikacji TrueNAS. [Poradnik kopii VM](vm-backup-ssh-setup.md#truenas-scale) opisuje szczegóły, także dla VM na zvolach.
- **Replika ZFS używa innego klucza.** Replika na drugim serwerze ZFS loguje się kluczem, który pokazuje okno repliki, a nie kluczem SSH hosta. Dodaj ten klucz na serwerze odbierającym.
- **Usunięta aplikacja wraca w dwóch krokach.** Najpierw zainstaluj ją ponownie w TrueNAS pod tą samą nazwą, co tworzy na nowo jej sieć, a potem przywróć jej dane w BombVault. Do tego czasu kontrola przed przywracaniem zgłasza brakującą sieć, a przywracanie odmawia, zanim cokolwiek zmieni.
- **Obok oryginału** tworzy zwykły kontener Dockera. Działa, ale ekran Apps w TrueNAS go nie wymienia.
- **Zrzuty baz danych** działają na montowaniach zbiorów danych. Import do folderu danych, który jest osobnym zbiorem danych, przenosi starą zawartość do folderu obok, więc nadrzędny zbiór danych potrzebuje na nią miejsca.

### ZimaOS, CasaOS i inne hosty {#other-hosts}

- **ZimaOS i CasaOS:** dodaj [sklep społeczności](https://github.com/junkerderprovinz/zimaos-apps#install) i zainstaluj z niego BombVault. Działa tam jako `PLATFORM=generic` z Host Data na `/DATA`. ZimaOS trzyma dane aplikacji w `/DATA/AppData/<app>`, co BombVault znajduje sam, bo `DATA_ROOT_SEGMENTS` pasuje do `appdata` w dowolnej wielkości liter.
- **MOS:** zainstaluj BombVault z [MOS Hub](https://mos-official.net/apps.html?search=BombVault). Działa tam jako `PLATFORM=generic` z Host Data na `/mnt/cache`.
- **Synology:** w Container Manager utwórz projekt z pliku compose (DSM 7.2 lub nowszy).
- **Proxmox:** uruchom go w maszynie wirtualnej albo kontenerze LXC z Dockerem.

Bez komentarzy ogólny plik compose jest krótki. Zastąp `./data` folderem hosta, który zawiera dane Twoich kontenerów i ustaw `HOST_SOURCE_ROOT` na tę samą ścieżkę:

```yaml
services:
  bombvault:
    image: junkerderprovinz/bombvault:latest
    restart: unless-stopped
    hostname: bombvault
    container_name: bombvault
    volumes:
      - ./config:/config
      - /var/run/docker.sock:/var/run/docker.sock
      - ./data:/host/user
    environment:
      PLATFORM: generic
      HOST_SOURCE_ROOT: /host/user
    ports:
      - "3443:3443"
```

Nazwane woluminy Dockera spoza tego montowania są kopiowane przez krótkotrwały kontener pomocniczy, więc tutaj niczego nie potrzebują. Kontener pomocniczy potrzebuje uprawnienia `SYS_CHROOT`, które Docker przyznaje, chyba że host je odbiera. Na takim hoście zamontuj folder, który zawiera zarówno Twoje dane, jak i katalog główny danych Dockera (`docker info -f '{{.DockerRootDir}}'`, zwykle `/var/lib/docker`), i ustaw na niego `HOST_SOURCE_ROOT`. Na większości hostów tym folderem jest `/`.

## Aktualizacja {#update}

Kontener nie podmienia sam siebie, więc BombVaulta aktualizujesz tam, gdzie go zainstalowałeś. **Ustawienia, Info** pokazują, kiedy wyszło nowsze wydanie, a **Nowości** pokazują jego notatki. Twoje ustawienia w `/config` i kopie zapasowe zostają bez zmian. Aktualizuj, gdy nie trwa żadna kopia zapasowa ani przywracanie.

- **Unraid:** na karcie **Docker** wybierz **Check for Updates**, a potem **apply update** obok BombVaulta.
- **Docker Compose:** w folderze z plikiem compose uruchom `docker compose pull`, a potem `docker compose up -d`.
- **TrueNAS SCALE, ZimaOS, CasaOS i MOS:** zaktualizuj aplikację na stronie aplikacji hosta, która pobierze nowszy obraz.

## Klucz {#the-one-required-setting}

BombVault nie wymaga żadnego ustawienia na start. Przy pierwszym uruchomieniu tworzy 32-bajtowy sekret, czyli `APP_KEY`, i trzyma go w `/config/app.key`, więc wolumen `/config` musi zostać. Wyprowadza się z niego hasło repozytorium restic. Ustawiony przez Ciebie `APP_KEY` nadal działa: przy pierwszym uruchomieniu BombVault przejmuje go do `/config/app.key`, a potem zmienną można usunąć. Gdy ustawisz hasło logowania, plik otwiera się tylko na tym serwerze, zobacz [Jedno hasło do wszystkiego](configuration.md#one-password). Jeśli zmienna i plik zawierają różne klucze, BombVault odmawia startu i wymienia oba, więc nic nie zostaje nadpisane.

!!! danger "Nie zgub klucza"
    Utrata klucza sprawia, że zaszyfrowane kopie zapasowe stają się nieodzyskiwalne. Gdy BombVault już działa, ustaw hasło logowania i pobierz **zestaw odzyskiwania** w **Ustawienia, Przywracanie** (zobacz [Kopie poza siedzibą i odzyskiwanie](offsite-recovery.md#recovery-kit)). Zawiera klucz, każde miejsce docelowe i polecenia restic. **Ustawienia, Bezpieczeństwo** mogą też pokazać sam klucz.

Szablon montuje też za Ciebie gniazdo Docker, flash (`/boot`) oraz katalog główny **Host Data** (`/mnt`). Zarówno *źródła*, jak i *miejsca docelowe* kopii zapasowych znajdują się pod Host Data. Pełny opis zmiennych oraz konfigurację poza siedzibą znajdziesz w [Konfiguracja](configuration.md).

## Pierwsze uruchomienie {#first-run}

![Strona powitalna nowej instalacji, z tym, co BombVault znalazł na serwerze.](assets/screenshots/getting-started/welcome-dark.png#only-dark)
![Strona powitalna nowej instalacji, z tym, co BombVault znalazł na serwerze.](assets/screenshots/getting-started/welcome-light.png#only-light)

1. Otwórz interfejs webowy pod adresem `https://<your-unraid-ip>:3443` (certyfikat samopodpisany od razu po instalacji). Nowa instalacja otwiera się na ekranie **Witamy w BombVault**, który wymienia to, co BombVault znalazł na serwerze.
2. Wybierz **Zaczynamy**. Przegląd pokaże wtedy kartę **Pierwsze kroki** z trzema krokami:
    1. **Wybierz sekcje**: włącz to, co BombVault ma kopiować (Containers, Maszyny wirtualne, Flash, Foldery, Zbiory danych ZFS, Autokopia). **Wybierz** otwiera listę elementów sekcji, na której **Wstrzymaj harmonogram** pomija jedną z nich. Sekcje włączone tutaj działają co noc, co zmienisz w **Ustawienia, Harmonogram**.
    2. **Dodaj miejsce docelowe**: drugie miejsce na kopie. Każda sekcja ma już folder na tym serwerze, `/mnt/user/bombvault/{container,vms,flash,config,files,zfs}`, tworzony przy pierwszej kopii. Najbezpieczniej mieć drugie miejsce docelowe poza domem, na przykład Storage Box albo Backblaze B2.
    3. **Pierwsza kopia zapasowa**: potem działa sama co noc. Karta zostaje, dopóki pierwsza kopia się nie zakończy.
3. Otwórz **Kopie zapasowe**, aby zobaczyć każdy element na jednej liście. **Utwórz kopię wszystkiego teraz** uruchamia przebieg po wszystkich włączonych sekcjach, a **Utwórz kopię teraz** na stronie elementu kopiuje tylko tę jedną.

![Karta Pierwsze kroki z trzema krokami, drugi jest otwarty.](assets/screenshots/getting-started/first-steps-dark.png#only-dark)
![Karta Pierwsze kroki z trzema krokami, drugi jest otwarty.](assets/screenshots/getting-started/first-steps-light.png#only-light)

Używasz już BombVault? **Mam już kopie zapasowe** na stronie powitalnej otwiera **Kreator awaryjny**, który przywraca ustawienia, kontenery, maszyny wirtualne i foldery utraconego serwera. Zobacz [Kopie poza siedzibą i odzyskiwanie](offsite-recovery.md#emergency).

!!! tip "Opcjonalnie: wybierz kolejność kopii zapasowych"
    Jeśli niektóre kontenery powinny być zawsze kopiowane przed innymi (na przykład baza danych przed aplikacją, która z niej korzysta), otwórz kartę **Kolejność** w **Ustawienia, Harmonogram** i przeciągnij je w wybraną sekwencję. Uruchomienia zaplanowane i pełna kopia będą jej przestrzegać. Wszystko, co pozostawisz bez kolejności, jest kopiowane od najbardziej spóźnionego.

## Przykład: Twoja pierwsza kopia kontenera od początku do końca {#example-first-backup}

Ten przykład prowadzi przez świeży serwer Unraid z kilkoma kontenerami, wśród nich `plex`, aż pierwsza kopia będzie gotowa i będziesz wiedzieć, gdzie ją znaleźć. Zajmuje około dziesięciu minut plus czas pierwszej kopii.

1. **Zainstaluj.** W zakładce **Apps** w Unraid wyszukaj **BombVault** i naciśnij **Install**.
2. **Otwórz.** Wejdź na `https://<your-unraid-ip>:3443` i zaakceptuj certyfikat samopodpisany. **Witamy w BombVault** wymienia to, co znalazł, na przykład 12 kontenerów, 2 maszyny wirtualne i dysk flash.
3. **Zaczynamy.** Przegląd otwiera się z kartą **Pierwsze kroki**.
4. **Wybierz sekcje.** **Containers** są włączone od początku. Włącz, co jeszcze chcesz, na przykład **Flash**. **Wybierz** otwiera listę znalezionych kontenerów, na której **Wstrzymaj harmonogram** pomija jeden z nich, na przykład testowy kontener, na którym Ci nie zależy. Włączone sekcje działają co noc w pełnej kopii.
5. **Dodaj miejsce docelowe.** Każda sekcja ma już własny folder na tym serwerze, pod `/mnt/user/bombvault`, więc pierwsza kopia ma dokąd trafić. Ten krok dodaje drugie miejsce, a najbezpieczniejsze jest to poza domem. Możesz to zrobić teraz według [przykładu z S3](offsite-recovery.md#example-s3) albo wrócić do tego po pierwszej kopii. Karta zostaje do tego czasu.
6. **Pierwsza kopia.** Otwórz **Kopie zapasowe** i naciśnij **Utwórz kopię wszystkiego teraz** albo poczekaj do nocy. Pierścień w nagłówku stanu zmienia się w pierścień postępu i liczy elementy, na przykład **Trwa tworzenie kopii: 3 z 12**. Każdy kontener jest zatrzymywany na czas czytania jego danych i zaraz potem startuje z powrotem. Kontener, którego dane leżą na ZFS, jest wyłączony tylko na kilka sekund migawki. Pierwsza kopia czyta wszystko, więc trwa najdłużej. Kolejne zapisują tylko to, co się zmieniło.
7. **Sprawdź.** Gdy pierścień mówi **Wszystko skopiowane**, otwórz **Historia** w przeglądzie: każdy kontener ma zieloną linię w **Przebiegi**. Otwórz **Kopie zapasowe**, kliknij `plex` i spójrz na jego kartę **Kopie zapasowe**: jest tam pierwsza migawka, a miejscem, które ją przechowuje, jest **Lokalne**. Kilka minut później jego karta **Weryfikacja** pokazuje sprawdzenie przywracania, które przywróciło próbkę kopii i odczytało ją z powrotem.
8. **Ochroń klucz.** Otwórz **Ustawienia, Bezpieczeństwo** i ustaw hasło logowania. Potem otwórz **Ustawienia, Przywracanie** i naciśnij **Pobierz zestaw odzyskiwania** w **Na wypadek awarii**. Zapisz plik poza serwerem. Przypomnienie **Zapisz swój zestaw odzyskiwania** w przeglądzie znika, gdy naciśniesz **Bezpiecznie zapisałem**.

Od teraz kontenery są kopiowane co noc. Dobre następne kroki, w tej kolejności: [miejsce docelowe poza siedzibą](offsite-recovery.md#example-s3), żeby martwy serwer nie zabrał ze sobą kopii, potem [powiadomienia](notifications.md), żeby błąd do Ciebie dotarł, a potem rzut oka na [Harmonogramy](schedules.md), jeśli 03:00 Ci nie odpowiada.

![Nagłówek stanu podczas pierwszej kopii, z pierścieniem postępu i jego stacjami.](assets/screenshots/getting-started/status-ring-dark.png#only-dark)
![Nagłówek stanu podczas pierwszej kopii, z pierścieniem postępu i jego stacjami.](assets/screenshots/getting-started/status-ring-light.png#only-light)

!!! note "Sprawdzenie integracji z hostem"
    Karta **Integracja z hostem** w przeglądzie sonduje każdy montaż i każde CLI (gniazdo Docker, libvirt, restic, qemu-img, rclone) i zgłasza wszelkie brakujące elementy, więc możesz potwierdzić, że kontener jest poprawnie połączony, zanim na nim polegasz. Czeka w **Dostosuj**, aż ją dodasz.

## Kopia VPS-a jako węzła {#node}

VPS albo inny mały serwer może dołączyć do tej instancji jako węzeł, a ta instancja planuje wtedy jego kopie:

1. Ustaw hasło logowania w **Ustawienia, Bezpieczeństwo**, jeśli jeszcze go nie masz.
2. Zainstaluj BombVault na serwerze tak jak w części [Zwykły host Dockera](#generic-docker-host).
3. Tutaj otwórz **Instancje**, wybierz **Dodaj**, wskaż **Serwer z BombVault** i wybierz **Dalej**. **Pokaż frazę** pokazuje dwanaście słów, gdy zalogujesz się ponownie.
4. Na serwerze otwórz **Ustawienia, Parowanie**, wybierz **Wpisz frazę** i wpisz dwanaście słów. Okno tutaj pokaże, że serwer dołączył. Wybierz **Dalej**.
5. Wybierz, dokąd trafiają jego kopie, na przykład na serwer odbiorczy tej instancji, i kiedy je robi, a potem wybierz **Gotowe**.

Gdy węzeł odpowie, jego karta pokazuje **Połączono**, a jego kontenery pojawiają się w **Kopie zapasowe**. Komputer z Windows albo Linuksem dołącza tak samo przez [aplikację desktopową](desktop.md#join). Strona [Węzły](nodes.md) prowadzi przez to na przykładzie.

## Poruszanie się po aplikacji {#navigation}

![Ustawienia jako kafelki, obok nich karty wybranego kafelka. Każda zmiana jest zapisywana, gdy ją wprowadzasz.](assets/screenshots/getting-started/settings-rail-dark.png#only-dark)
![Ustawienia jako kafelki, obok nich karty wybranego kafelka. Każda zmiana jest zapisywana, gdy ją wprowadzasz.](assets/screenshots/getting-started/settings-rail-light.png#only-light)

Pasek boczny zawiera **Przegląd**, **Anomalie** (gdy wykrywanie anomalii jest włączone), **Kopie zapasowe**, **Przywracanie**, **Miejsca docelowe** i, pod **Wyloguj się**, **Ustawienia**. **Instancje** dołączają do nich, gdy **Wiele serwerów** włącza którąś część grupy, a **Migawki**, gdy włączona jest sekcja Maszyny wirtualne albo Zbiory danych ZFS. Główna akcja strony unosi się w prawym dolnym rogu, a **Więcej** zawiera te rzadkie. Na telefonie pasek ma Przegląd, Kopie zapasowe, Przywracanie i Miejsca docelowe. Koło zębate w prawym górnym rogu otwiera ustawienia, gdzie są też **Anomalie** i **Wyloguj się**.

Strony i ustawienia zajmują całą szerokość okna. Okno trzyma swoje przyciski w stopce, a ten, który prowadzi dalej, jest po prawej. Na telefonie stopka z więcej niż trzema przyciskami zostawia drogę wyjścia i główną akcję, a resztę chowa pod **Więcej**.

![Ustawienia na telefonie, z paskiem na dole.](assets/screenshots/getting-started/phone-more-dark.png#only-dark)
![Ustawienia na telefonie, z paskiem na dole.](assets/screenshots/getting-started/phone-more-light.png#only-light)

- **Przegląd** pokazuje, czy wszystko jest skopiowane i co wymaga uwagi. Zobacz [Przegląd](overview.md).
- **Kopie zapasowe** wymieniają każdy kontener, maszynę wirtualną, zestaw folderów, nośnik flash, każdy zbiór danych ZFS i autokopię jako elementy. Kafelki nad listą wybierają rodzaj, a **Filtry**, **Sortuj** i **Szukaj** zawężają listę. Każdy element ma własną stronę z trzema kartami: **Kopie zapasowe**, **Ustawienia** i **Weryfikacja**. Przycisk wstecz po lewej stronie ikony elementu prowadzi do listy. Zobacz [Kopie zapasowe i elementy](backups.md).
- **Przywracanie** to jedna strona dla wszystkiego: wybierz sekcję, wyszukaj element i wybierz kopię zapasową. Kreator awaryjny i inne źródła zaczynają się tutaj też. Zobacz [Przywracanie](restore.md).
- **Ustawienia** to piętnaście kafelków: Ogólne, Wygląd, Powiadomienia, Harmonogram, Miejsca docelowe, Przywracanie, Weryfikacja, Migawki, Instancje, Bezpieczeństwo, Parowanie, Integracje, Aplikacje, System i Info. Zobacz [Ustawienia](settings.md). Naciśnij `/`, aby przeszukać je wszystkie, także po nazwach, które strony miały we wcześniejszych wersjach. Ctrl+K (Cmd+K na Macu) otwiera szybkie wyszukiwanie we wszystkich stronach, ustawieniach i wpisach. Przeciągnij kafelki w swoją kolejność w **Wygląd**. Tam, gdzie kolumna kafelków obok strony ścisnęłaby ją, jak w oknie o szerokości około 1200 pikseli, kafelki stają się paskiem nad stroną, który przewija się na boki. Na telefonie kafelki są listą, a każdy otwiera własną stronę.
- **Miejsca docelowe**, **Instancje** i **Migawki** to kafelki ustawień z własnymi stronami. **Pokaż także na pasku bocznym** na ich kafelku decyduje, czy widać je także na pasku bocznym.

Nic nie ma przycisku Zapisz i nic się nie rozwija: rzadkie rzeczy mają własną kartę albo okno, a wyjaśnienia są w dymkach (i). Po aktualizacji samo otwiera się okno z kartą dla każdego wydania od twojej ostatniej wersji, a zielone kropki oznaczają, co się zmieniło. Kliknięcie ukrywa kropkę. **Nowości** na karcie Wersja w **Ustawienia, Info** liczy to, czego jeszcze nie widziałeś, i otwiera to okno ponownie, z notatkami do każdego wydania i jego zmianami z **Przejdź tam**.

## Budowanie ze źródeł {#build-from-source}

BombVault to pojedyncza statyczna binarka Go, która serwuje JSON API i osadzony interfejs React. Najpierw zbuduj interfejs, potem uruchom binarkę:

```bash
npm --prefix web ci
npm --prefix web run build     # writes web/dist, which the binary embeds
export APP_KEY=$(openssl rand -hex 32)
go test ./...                  # unit and integration tests, with a real restic round trip
golangci-lint run ./...
go run ./cmd/bombvault         # serves https://localhost:3443 with a self-signed certificate
```

Zbudowanie interfejsu jest potrzebne także dla `go run`. Repozytorium śledzi pod `web/dist` tylko pusty znacznik, więc bez `npm --prefix web run build` binarka niczego nie osadza i odpowiada `500 SPA index not found`, czego należy się spodziewać. Dockera, libvirt i Unraida nie da się przetestować w CI, więc przed otwarciem pull requesta sprawdź montowania, restic i połączenie SSH do VM na prawdziwym hoście za pomocą karty **Integracja z hostem** w przeglądzie (lub `GET /api/spike`).

## Kolejne kroki {#next-steps}

- Dodaj jedno lub więcej miejsc docelowych poza domem (każda sekcja może kopiować do kilku naraz) i zapisz swój zestaw odzyskiwania, jak opisano w **[Kopie poza siedzibą i odzyskiwanie](offsite-recovery.md)**. [Przykład z S3](offsite-recovery.md#example-s3) przeprowadza przez jedno z nich.
- Zadbaj, żeby błąd do Ciebie dotarł, dzięki **[Powiadomieniom](notifications.md)**.
- Sprawdź, kiedy co działa, w **[Harmonogramach](schedules.md)**.
- Zrób kopię telefonu i dbaj z niego o serwery swojej grupy dzięki **[aplikacji na Androida](android.md)**.
- Rób stąd kopie VPS-a jako **[węzła](nodes.md)**.
- **[Przykłady krok po kroku](guides.md)** prowadzą przez typowe zadania, a **[Funkcje](features.md)** wymieniają wszystko, co robi BombVault.
- Klonujesz konfigurację lub przenosisz się na nową maszynę? Przenieś całą swoją konfigurację za pomocą karty **Automatyczne kopie**. Zobacz [Konfiguracja](configuration.md#portable-settings-export-and-import).
- Napotkałeś problem? Zobacz **[Rozwiązywanie problemów](troubleshooting.md)**.
