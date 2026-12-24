# Düğümler

Düğüm, on iki kelimelik ifadeyle seninkine katılmış başka bir BombVault'tur, örneğin bir VPS'te, bir arkadaşının evindeki küçük bir sunucuda ya da [masaüstü uygulaması](desktop.md) kurulu bir bilgisayarda. Düğümün katıldığı BombVault'a bu sayfada **ana örnek** diyoruz. Ana örnek düğümün yedeklerini planlayabilir: neyi, ne zaman yedekleyeceğini ve yedeklerin nereye gideceğini. Düğümü ana örneğin web arayüzünden, kendi ögelerinin yanında yönetirsin.

![Örnekler sayfasında vps-falkenstein düğümünün kartı: Bağlı, sürümü, alıcı sunucudaki yedekleri ve her bölümün ne zaman yedeklendiği.](assets/screenshots/nodes/card-dark.png#only-dark)
![Örnekler sayfasında vps-falkenstein düğümünün kartı: Bağlı, sürümü, alıcı sunucudaki yedekleri ve her bölümün ne zaman yedeklendiği.](assets/screenshots/nodes/card-light.png#only-light)

## Nasıl çalışır {#how-it-works}

- **Düğüm kendi anahtarını üretir.** Ana örnek onu üstlendiğinde düğüm, bağlantısının ve yedeklerinin türetildiği anahtarı üretir ve bir kopyasını grup üzerinden, yalnızca ana örneğin açabileceği şekilde mühürleyerek ana örneğe verir. Ana örnek bu kopyayla düğüme ulaşır ve yedeklerini açar.
- **Düğümün açık bir porta ihtiyacı yoktur.** Ana örnek ve düğüm, kendilerine ait özel bir bağlantıyla röle üzerinden konuşur. Her çağrıyı ana örnek başlatır ve imzalar, düğüm ise ondan selamı dışında hiçbir şey istemez. Açık port gerektiren tek hedef [yedekleri düğümde tutmaktır](#keep-on-node).
- **Yedekler asla röleden geçmez.** Düğüm onları doğrudan seçtiğin yere gönderir: ana örneğin alıcı sunucusuna, ana örneğin hedeflerinden birine ya da düğümün kendi üzerindeki bir rest-server'a.
- **Düğümün yedeklerini ana örnek planlar.** Ana örnek bir düğümü planladığı sürece onun yedeklerini başlatır, nasıl gittiğini izler ve uyarıları gönderir. **Bu sunucu planlasın** kapalıyken düğüm grubun üyesi olarak kalır ve kendi planına göre yedekler.
- **Bir sunucu konteynerleri ve klasör kümelerini, bir bilgisayar klasörleri yedekler.** VM'ler, flash sürücü, ZFS veri kümeleri ve öz yedek tam kurulumlarda kalır.
- **Compose dosyasıyla eklenmiş düğümler çalışmaya devam eder.** Böyle bir düğüm `APP_KEY` ve `NODE_HOME` değerlerini korur ve bu sayfa onun için de geçerlidir. Yeni düğümler ifadeyle katılır.

Bağlantı, grubunda varsa ana örneğin kendi rölesini, yoksa projenin rölesini kullanır.

## Başlamadan önce {#before-you-start}

- **Ana örnekte bir giriş parolası.** On iki kelime ancak parolayla yeniden oturum açtıktan sonra görünür, bkz. [Giriş](configuration.md#login). Bir düğümü serbest bırakmak ve ögelerini açmak da oturum açmayı gerektirir.
- **Yeni örnekte BombVault.** Bir sunucuda onu [Başlarken](getting-started.md#generic-docker-host) sayfasında anlatıldığı gibi kur. Windows ya da Linux çalışan bir bilgisayarda [masaüstü uygulamasını](desktop.md#install) kur. Kendi düğümleri olan bir BombVault, kendisi düğüm olamaz.
- **Yedekler için bir yer**, [Yedekler nereye gider](#placement) altındaki üç seçenekten biri. En güvenli seçim alıcı sunucudur, çünkü düğüm orada hiçbir şey silemez.

## Düğüm eklemek {#add}

1. Ana örnekte **Örnekler** sayfasını aç ve sağ alttan **Ekle**'yi seç.
2. **Tür.** **BombVault çalıştıran sunucu** ya da **Bilgisayar** seçeneğini seç ve **İleri**'yi seç. **ZFS veri kümeleri** bölümü açıkken pencere ayrıca **ZFS sunucusu** seçeneğini de sunar. Bu sunucuda BombVault çalışmaz ve ona SSH üzerinden ulaşılır, bkz. [Bir ZFS sunucusuna gönderme](zfs-datasets.md#replica-push).
3. **İfade.** **İfadeyi göster**'i seç ve ana örnek isterse yeniden oturum aç. On iki kelime görünür, **Kopyala** da onları panoya alır. Ana örnek henüz hiçbir grupta değilse bunun yerine **İfade oluştur**'u seç. Ardından kelimeleri yeni örneğe gir:

    - **Bir sunucuda** oradaki BombVault web arayüzünü aç, **Ayarlar, Eşleştirme** altına git, **İfade gir**'i seç ve on iki kelimeyi gir.
    - **Bir bilgisayarda** masaüstü uygulamasının ilk açılışında **Sunucuma bağlan**'ı ya da daha sonra **Ayarlar, Eşleştirme** altında **İfade gir**'i seç, bkz. [Bir sunucuya katılma](desktop.md#join).

    Pencere **Sunucunun katılması bekleniyor…** yazısıyla bekler, sonra **vps-helsinki bu sunucuya katıldı.** yazar. **İleri**'yi seç.

4. **Planlama.** **Bu sunucu planlasın** açıktır. Yedeklerin nereye gideceğini seç ve o yerin istediklerini doldur. **Her gün yedekleme saati** iki bölümün de başladığı saattir. Ana örnek, ikisi aynı anda aynı disklere uzanmasın diye kendi konteyner yedeklerinden yarım saat sonrasını önerir. Daha sonra kartta her bölüme kendi planını verebilirsin.

    ![Planlama adımı: alıcı sunucu seçili, Düğümler için adres bir https adresiyle dolu ve Her gün yedekleme saati 03:00.](assets/screenshots/nodes/add-placement-dark.png#only-dark)
    ![Planlama adımı: alıcı sunucu seçili, Düğümler için adres bir https adresiyle dolu ve Her gün yedekleme saati 03:00.](assets/screenshots/nodes/add-placement-light.png#only-light)

5. **Tamam**'ı seç. Ana örnek planı kaydeder, düğüme yedeklerinin nereye gideceğini söyler, oraya ulaşıp ulaşmadığını denetler ve **Yedekler https://backup.tower.example.org hedefine gidiyor.** yazar.

**Bu sunucu planlasın** kapalıyken **Tamam**, düğümü grubun üyesi olarak bırakır ve düğüm kendi planıyla devam eder. Düğümün kartında, planlamayı sonradan açmak için aynı anahtar bulunur. Ana örnek düğümü planladığı sürece düğümün kendi zamanlaması konteynerlerini ve klasörlerini atlar, onları ana örnek başlatır.

Bir bilgisayar da aynı şekilde çalışır, iki farkla: yalnızca klasörleri yedekler, bu yüzden **Her gün yedekleme saati** onun klasörlerini başlatır, ve yedeklerini kendisi tutamaz. Alıcı sunucunun adresi yalnızca ev ağının içinde çalışıyorsa adım bunu söyler. Evden uzaktaki bir dizüstü bilgisayar o zaman yeniden evde olana ya da bir VPN üzerinden bağlanana kadar yedeklerini bekletir.

### Örnek: alıcı sunucuya yedekleyen bir VPS {#example-vps}

Ana örnek, [alıcı sunucuyu](offsite-recovery.md#receiving-server) çalıştıran `tower` adlı bir Unraid makinesidir. Bir ters proxy onu `https://backup.tower.example.org` olarak yayınlar. `vps-helsinki` VPS'i Nextcloud ve Caddy çalıştırır, verileri `/srv/appdata` altındadır.

1. VPS'te BombVault'u genel compose dosyasıyla başlat: Host Data birimi ve `HOST_SOURCE_ROOT` `/srv/appdata` olarak ayarlı, `APP_KEY` de kendine ait olsun, bkz. [Gerekli tek ayar](getting-started.md#the-one-required-setting). Port `127.0.0.1` adresine bağlıdır, böylece web arayüzü internete kapalı kalır:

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

2. `docker compose up -d`, ardından `ssh -L 3443:localhost:3443 vps-helsinki` ile bir tünel aç ve kendi bilgisayarında `https://localhost:3443` adresini aç.
3. `tower` üzerinde: **Örnekler**, **Ekle**, **BombVault çalıştıran sunucu**, **İleri**, **İfadeyi göster**. VPS'te: **Ayarlar, Eşleştirme**, **İfade gir**, ve on iki kelimeyi gir.
4. Birkaç saniye sonra `tower` üzerindeki pencerede **vps-helsinki bu sunucuya katıldı.** yazar. **İleri**'yi seç.
5. **Bu örneğin alıcı sunucusu**'nu seç ve **Düğümler için adres** alanına `https://backup.tower.example.org` yaz. Ana örneğin konteynerleri 02:30'da yedeklenir, bu yüzden pencere 03:00'ü önerir. Bunu bırak ve **Tamam**'ı seç.
6. Saat 03:00'te ana örnek düğümün yedeklerini başlatır. Ertesi sabah **Örnekler** sayfasındaki `vps-helsinki` kartı düğümün son yedeğini gösterir, **Yedekler** de konteynerlerini ayrı bir bölümde listeler.

Bir konteynerin verilerinin düz bir Docker ana makinesinde nasıl bulunduğu [Yedek kaynağı algılama](configuration.md#backup-source-detection) altında anlatılır.

## Yedekler nereye gider {#placement}

Her düğümün iki bölümü için tek bir hedefi vardır. Kartındaki **Hedefi değiştir**, düğüm çevrimiçiyken hedefi değiştirir. Yeni yer yeni depolar alır, eski yerdeki yedekler olduğu yerde kalır.

### Bu örneğin alıcı sunucusu {#to-receiver}

Düğüm, ana örneğin alıcı sunucusuna append-only kipte yazar: yedek ekleyebilir ama hiçbirini silemez. Orada düğümün adını taşıyan kendi girişini ve kendi klasöründe bölüm başına bir depo alır. Ana örnek her depoya kendi anahtarını ekler ve onları kendisi toparlar, çünkü düğüm bunu yapamaz.

Ana örnek henüz bir alıcı sunucu çalıştırmıyorsa adım bunu söyler ve **Alıcı sunucuyu kur** seçeneğini sunar. Ana örneğin bunun için bir gruba ihtiyacı yoktur. Bir paylaşımda bir klasör ve bir port seç, **Kur ve devam et**'i, pencere sunucuyu gösterince de **Tamam**'ı seç. Adım o sunucuyla devam eder. Ayrıntılar [Alıcı sunucu](offsite-recovery.md#receiving-server) bölümünde.

Düğüm sunucuya, planlama adımında ya da **Alıcı sunucu** penceresinde ayarladığın **Düğümler için adres** üzerinden ulaşır. Düğüm genellikle internetten gönderir, bu yüzden adres şunlardan biri olmalıdır:

- `https://`, örneğin bir ters proxy, Pangolin ya da bir tünel arkasında. Sunucu herkese açık bir sertifika yetkilisinin sertifikası yerine kendi sertifikasını gösteriyorsa, onu PEM biçiminde **Sertifika** alanına yapıştır.
- Özel bir IP adresiyle `http://`, örneğin bir WireGuard bağlantısında `10.0.0.5` ya da Tailscale'de `100.101.102.103`.

Herkese açık bir adrese düz `http://` reddedilir, çünkü düğüm yedeklerini internet üzerinden şifresiz gönderirdi. Adresi değiştirdiğinde ana örnek bunu alıcıdaki her düğüme bildirir, o sırada uzakta olan bir düğüm de döndüğünde öğrenir.

### Bir hedef {#to-location}

Düğüm, ana örneğin kendisinin de ulaşabildiği hedeflerinden birine yazar: `https://` üzerinden ya da özel bir adreste bir S3 hizmetine veya bir REST sunucusuna. Depoları orada `bombvault-node-<node id>-containers` ve `bombvault-node-<node id>-files` altında durur.

Düğüm, kendisi için oluşturulmuş [kayıtlı bir oturum açma bilgisiyle](offsite-recovery.md#sign-ins) oturum açar, ve bu bilgi ana örneğin hedefe yazarken kullandığından farklı olmalıdır. Pencere hiç olmadığını söylüyorsa önce bir tane ekle. Bu oturum açma bilgisiyle düğüm, alıcı sunucunun aksine, hedefteki şeyleri genellikle silebilir ve pencere bunu belirtir.

### Düğümde tut {#keep-on-node}

Düğüm yedeklerini, append-only kipte kendi rest-server'ının arkasında kendisi tutar, ana örnek de her bölümün bir kopyasını kendi deposuna çeker. Bu, ana örneğin yer sunamadığı bir sunucuya uyar. Açık port gerektiren tek hedef budur ve bir bilgisayar bu seçeneği sunmaz.

![Düğümde tut seçili planlama adımı, https://203.0.113.7:8443 adresi ve açık porta dair not.](assets/screenshots/nodes/add-keep-dark.png#only-dark)
![Düğümde tut seçili planlama adımı, https://203.0.113.7:8443 adresi ve açık porta dair not.](assets/screenshots/nodes/add-keep-light.png#only-light)

1. **Düğümün adresi** alanına ana örneğin düğüme nereden ulaşacağını yaz: düğümün herkese açık adresi ve boş bir port, örneğin `https://203.0.113.7:8443`, sonunda klasör olmadan. `http://` yalnızca özel bir adresle kullan, yukarıdaki gibi.
2. Düğüm bu portta `bombvault-node-rest-server` konteynerini başlatır, depoları Host Data altındaki `bombvault-node` klasöründe durur. `https://` ile o adres için bir sertifika üretir, ana örnek de onu sabitler.
3. Ana örnek ulaşabilsin diye portu düğümün güvenlik duvarından geçir. Düğümdeki başka bir konteynerin tuttuğu bir port, o konteynerin adıyla birlikte reddedilir.

Ana örnek bir bölümü, düğümdeki yedekleri biter bitmez çeker, yedek olarak da her saat başını çeyrek geçe, **Çekme** kapalıyken bile. Ana örneğin çektikleri, düğüm gittikten sonra bile her [çekilen kopya](offsite-recovery.md#receiver) gibi ana örnekte kalır. Rest-server'ı silme kabul etmediği için düğüm kendi depolarını ana örnek istediğinde kendisi toparlar, klasör kümeleri de `bombvault-node` klasörünü dışarıda bırakır, böylece kendi yedeklerini asla yedeklemez.

### Ana örneğinkilerle site dışı kopyalar {#copy-onward}

**Bu örneğin yedekleriyle birlikte dış konuma kopyala** seçeneğini planlama adımında ya da **Hedefi değiştir** altında aç, ana örnek de düğümün konteynerlerini ve klasör kümelerini, kendi Konteynerler ve Klasörler bölümlerinin kopyaladığı hedeflere aynı planla kopyalar. Düğümün bunun için kendine ait bir klasöre ve kopya planına ihtiyacı yoktur.

- Kopyalar, ana örneğin kopyalarıyla aynı depolarda, düğümün host'u altında durur. Ana örneğin hedefteki kuralları onlara dokunmaz, ana örnek de onları düğümün kuralına göre saklar, yani [düğümün yedeklerini toparlarken](#schedule) kullandığı kurala göre.
- Ana örnek düğümün depolarını kendi anahtarıyla okur ve hedef için kendi oturum açma bilgisiyle yazar. Düğüm yeni bir kimlik bilgisi almaz ve alıcı sunucu append-only kalır. Yedeklerini kendisi tutan bir düğüm için ana örnek, çektiğini kopyalar.
- Düğümün depoları kendi chunker ayarlarını kullanır, bu yüzden kopyaları hedefte ana örneğinkilerle çok az veri paylaşır.
- Append-only bir hedefte, ana örneğin kendi kopyalarında olduğu gibi hiçbir şey budanmaz. Bir [ortak depo](offsite-recovery.md#shared-repository) düğüm kopyası almaz, çünkü sahibi onu grubun sunucularının kurallarına göre budar.
- Kart **Kopyaların gittiği yer** ve hedefleri gösterir. Başarısız olan bir kopya kartta hata sayılır ve bir uyarı gönderir, bkz. [Düğümleri izlemek](#watch).
- Kapatılınca ana örnek artık hiçbir şey kopyalamaz. Zaten orada olan kopyalar kalır ve ana örneğin kuralları onlara yine dokunmaz.

#### Örnek: ana örneğin konteynerleriyle B2'ye kopyalanan bir VPS {#example-copy-onward}

`tower` **Ne kadar saklanır** altında her konteynerin 7 yedeğini tutar ve Konteynerler bölümünü her gece 04:00'te bir B2 bucket'ına kopyalar. Bucket son 14'ü tutar. `vps-helsinki` tower'ın alıcı sunucusuna yedekler, orada yedekleri aynı 7'ye göre budanır. Seçenek açıkken tower 04:00'te VPS'in konteynerlerini de bucket'a kopyalar. Bucket'ta artık tower'ın her konteyner için 14 yedeği ve VPS'in her konteyneri için 7 yedeği vardır.

## Düğümler ne zaman yedekler {#schedule}

Ana örneğin planladığı her düğümün zamanlaması ana örneğe aittir. Kart her bölüm için bir plan gösterir, örneğin **Konteynerler** *her gün 2:00'de* ve **Klasörler** *haftalık (Paz) 4:00'te*, bir bilgisayarın kartı ise yalnızca **Klasörler**'i gösterir. Tıklamak, [Zamanlamalar](schedules.md#plans) altındakiyle aynı düzenleyiciyi açar ve değişiklik hemen kaydedilir.

![Kartından açılan, bir düğümün konteyner planı: Kapalı, Günlük, Haftalık, Her N günde bir ve Cron.](assets/screenshots/nodes/schedule-dark.png#only-dark)
![Kartından açılan, bir düğümün konteyner planı: Kapalı, Günlük, Haftalık, Her N günde bir ve Cron.](assets/screenshots/nodes/schedule-light.png#only-light)

- **Uzakta olan bir düğüm** kaçırdığı yedekleri döner dönmez başlatır. Ana örnek beş dakikada bir bakar. Kapalı ya da uykuda olan bir bilgisayar da aynısını yapar.
- **Meşgul bir düğüme** beş dakika sonra yeniden sorulur.
- **Bir bilgisayar zamanı gelen bir yedeği bekletir**: pil gücüyle çalışırken, ölçülü bir ağdayken, başındaki biri onu duraklattığında ya da yedeklerinin gittiği yere ulaşamadığında. Kartı o zaman **Son yedek** yanında nedeniyle birlikte **Yedek bekliyor** gösterir, örneğin **Pil gücünde**.
- **Ana örnek bir düğümün eski yedeklerini toparlarken**, düğüm ana örnek işini bitirene kadar hiçbir şey başlatmaz. Alıcı sunucuda ve düğümün kendisinde bu pencere her pazar 03:00'te açılır ve en fazla altı saat sürer. Bir hedefte, ana örneğin o hedef için tuttuğu site dışı kopya planını izler. Ana örnek yedekleri, bölümün **Ne kadar saklanır** altındaki kendi kuralına ya da hedefin bir kuralı varsa onun kuralına göre saklar.
- **Düğümün çalışma listesinde**, ana örneğin başlattığı yedekler ve geri yüklemeler ana örnek tarafından başlatılmış olarak görünür.

## Düğümleri izlemek {#watch}

Genel bakıştaki **Düğümler** kartı düğümlerini özetler: kaçının bağlı olduğunu, hangilerinde hata ya da açık anormallik bulunduğunu ve hangilerinin etkin olmadığını gösterir. Bir düğümün olduğunda görünür. Bir tıklama **Örnekler** sayfasına götürür. Orada her düğümün, son yedeğini ve hatalarını gösteren kendi kartı vardır.

![Genel bakıştaki Düğümler kartı: üç düğümden biri bağlı, iki hata, bir anormallik ve etkin olmayan bir düğüm.](assets/screenshots/nodes/overview-card-dark.png#only-dark)
![Genel bakıştaki Düğümler kartı: üç düğümden biri bağlı, iki hata, bir anormallik ve etkin olmayan bir düğüm.](assets/screenshots/nodes/overview-card-light.png#only-light)

Ana örnek, [bildirim kanalları](notifications.md) üzerinden her olay için bir uyarı gönderir, bir sonrakini de ancak o olay bittikten sonra:

- **Bir yedek başarısız oldu**, örneğin *BombVault: vps-helsinki: backup failed*, öge ve nedeniyle. O ögenin sonraki başarılı bir yedeği olayı bitirir.
- **Düğüme ulaşılamıyor**, örneğin *BombVault: vps-helsinki is out of reach*. Ana örnek, düğümün depolarındaki en kısa ölü adam anahtarı kadar bekler, değiştirmezsen 26 saat, düğümün henüz hedefi yokken 6 saat.
- **Bir site dışı kopya başarısız oldu**, örneğin *BombVault: vps-helsinki: off-site copy failed*, ana örnek düğümün yedeklerini kendi hedeflerinden birine kopyalayamadığında. Başarılı olan bir sonraki kopya olayı bitirir.

Ana örneğin alıcı izlemesi, düğümün her deposuna da bir ölü adam anahtarı ve 04:00'te günlük bir `restic check` ile göz kulak olur, bkz. [Alıcı ve çeken](offsite-recovery.md#receiver).

## Bir düğümün ögeleri {#entries}

**Yedekler** altında Konteynerler ve Klasörler listeleri, kendi ögelerinin altında her düğüm için bir bölüm içerir, bir bilgisayarın ise yalnızca Klasörler listesinde bölümü olur. Düğümün kendi konteyneri listede yer almaz. Bir ögenin menüsündeki **Şimdi yedekle** onun yedeğini düğümde başlatır, **Aç** da sayfasını açar.

Klasörler listesinde bir düğümün bölümünde **Klasör seti ekle** düğüme bir klasör seti ekler, bir setin menüsündeki **Düzenle** de onu değiştirir. İkisi de kendi setlerin için açılan pencerenin aynısını açar. Penceredeki klasör seçici düğümün klasörlerine göz atar, ama orada yeni klasör oluşturmaz.

![Konteynerler listesinde vps-falkenstein düğümünün bölümü: nextcloud, nextcloud-db, caddy ve uptime-kuma.](assets/screenshots/nodes/backups-section-dark.png#only-dark)
![Konteynerler listesinde vps-falkenstein düğümünün bölümü: nextcloud, nextcloud-db, caddy ve uptime-kuma.](assets/screenshots/nodes/backups-section-light.png#only-light)

Bir düğüm ögesinin sayfası, örneğin **vps-falkenstein üzerinde** diyerek düğümü gösterir ve yedeklerini listeler. Bunlardan birinin yanındaki **Geri yükle**, ögeyi düğümde geri yükler ve şu an orada olanın yerine koyar. Bunun için konteyner, ana örnekte olduğu gibi durdurulur.

![vps-falkenstein üzerindeki nextcloud sayfası, yedekleri ve her birinin yanında bir Geri yükle düğmesi.](assets/screenshots/nodes/entry-dark.png#only-dark)
![vps-falkenstein üzerindeki nextcloud sayfası, yedekleri ve her birinin yanında bir Geri yükle düğmesi.](assets/screenshots/nodes/entry-light.png#only-light)

Ana örnek üzerinden düğümün kendi rotalarından oluşan sabit bir listeye ulaşırsın: konteynerleri, klasör kümeleri, çalışmaları ve anormallikleri ile bunları yedeklemek ve geri yüklemek. Düğümün ayarları, anahtarları ve deposu erişim dışında kalır, o listedeki hiçbir şey de silme yapmaz. Bkz. [API'de düğümler](api.md#nodes).

## Yeniden bağlamak ve serbest bırakmak {#replace-release}

Bir düğümün kartındaki **Yeniden bağlan**, parolayla oturum açtıktan sonra on iki kelimeyi yeniden gösterir. Düğüm aynı sunucuda ya da başka bir sunucuda yeniden kurulduğunda bunu kullan: oraya BombVault'u kur, kelimeleri **Ayarlar, Eşleştirme** altında gir ve eski sunucu hâlâ çalışıyorsa onu kapat. Düğüm anahtarını grubun bağlantısı üzerinden geri alır ve yedeklerini bulur. Ana örnek her düğümün klasör kümelerini, yeniden oluşturmak için gerekenlerle birlikte konteynerlerini ve çalışmalarını saklar ve bir sonraki yedekten önce bunların hepsini geri verir, böylece düğüm artık var olmayan bir konteyneri geri yükleyebilir. Yeni bir sunucuda, yedeklerini kendisi tutan bir düğüm boş depolarla başlar. Önceki yedekleri, ana örneğin çektiği kopyalarda kalır.

Düğümün yerini almadan önce kendi başına çalışan bir BombVault kendi planıyla devam eder ve kartı planlanmayı beklediğini gösterir. **Bu sunucu planlasın** anahtarını açtığın anda yedekleri eski düğümün yedeklerinin gittiği yere gider ve ana örnek sakladıklarını geri verir.

Compose dosyasıyla eklenmiş bir düğüm aynı dosyayla geri gelir: aynı `APP_KEY` ve `NODE_HOME` onu yeniden aynı düğüm yapar. Aynı `APP_KEY` ile çalışan iki sunucu tek düğüm sayılır, bu yüzden ikisini asla birlikte çalıştırma.

**Serbest bırak** bir düğümü bırakır. Düğüm ana örnekten komut almayı bırakır ve artık ana örnek için hiçbir şey yedeklemez. Yedekleri olduğu yerde kalır, ana örneğin çektiği her kopya da öyle. Alıcı sunucudaki girişi kaldırılır ve ana örnek depolarını izlemeyi bırakır. Serbest bıraktığında uzakta olan bir düğüm, bunu öğrenene kadar kartını **Serbest bırakılıyor** olarak korur. Ana örneğin onu yeniden planlamasını istiyorsan **Ekle** ile yeni bir düğüm olarak ekle.

## Güvenlik {#security}

Ana örnek ele geçirilirse saldırgan onun düğümlerini de yönetir, bir sunucu düğümü de kendi sunucusunun Docker'ını elinde tutar, yani orada root'tur. Ana örneği bir parolayla koru ve internetten uzak tut. Bir düğüm ele geçirilirse saldırgan ne başka bir düğümü ne de başka bir düğümün deposunu alır ve alıcı sunucuda geçmişi silemez. Ayrıntılar [Güvenlik modelinde düğümler](configuration.md#nodes) altındadır.

[Kurtarma kitinde](offsite-recovery.md#recovery-kit) her düğümün anahtarını, restic parolasını ve depolarını içeren bir **Düğümler** bölümü vardır, böylece bir düğümü geri getirebilir ya da yedeklerini düz restic ile geri yükleyebilirsin.
