# Android uygulaması

Android uygulaması iki iş yapar ve sen birini ya da ikisini birden kullanabilirsin. Telefonun kendisini uygulamaları ve klasörleriyle yedekler ve grubundaki BombVault kurulumlarını yönetir. İlk açtığında ne istediğini sorar: **Bu telefonu yedekle**, **Bir kurulumu yönet** ya da ikisi birden. Diğerini daha sonra ayarlardan ekleyebilirsin.

Altta **Genel bakış**, **Yedekle**, **Geri yükle**, **Geçmiş** ve **Kurulumlar** sekmeleri var. Genel bakış son ve sıradaki yedeği, kurulumlarının durumunu ve **Burada sana ihtiyaç var** altında geriye ne kaldığını gösterir, örneğin henüz yazmadığın bir kurtarma anahtarı.

## Uygulamayı edinmek {#install}

- **Ayarlar, Uygulamalar:** Android uygulaması kartı, sunucunun çalıştırdığı sürümün APK'sını, telefondan taranabilecek bir QR koduyla sunar ve F-Droid sayfasına bağlanır.
- **APK:** her sürümün sürüm sayfasında `bombvault-android.apk` bulunur ve [bu bağlantı](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) her zaman son sürümü indirir. Android 10 ya da üstü gerekir ve Android dosyayı açtığın uygulamanın uygulama kurup kuramayacağını bir kez sorar.
- **Google Play:** [Google Play'de BombVault](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). APK ile aynı anahtarla imzalandığı için biri diğerinin üzerine kurulabilir.
- **F-Droid:** [F-Droid'de BombVault](https://f-droid.org/packages/bombvault.halleluja.design/). F-Droid uygulamayı kaynaktan derler ve kendi anahtarıyla imzalar, bu yüzden yeni bir sürüm oraya birkaç gün sonra ulaşır. F-Droid uygulaması ile APK arasında geçmek için önce diğerini kaldır.

Uygulamayı 9.7.0 ve üstü sürümdeki sunucularla eşleştir. Daha eski bir sürümdeki sunucu aynı grupta olabilir, ama telefonu sıradan bir örnek olarak gösterir.

## Telefonda BombVault {#phone}

BombVault telefonun kendisinde çalışır ve bunun için sunucuya ihtiyaç duymaz. 64 bit ARM bir telefon gerekir. restic ve rclone uygulamayla gelir ve her yedek şifrelenir.

BombVault çalışırken bir bildirim görürsün, bu bildirim Android'in onu kapatmasını önler. Telefon yeniden başladıktan sonra kendiliğinden tekrar çalışır. Android, uygulamanın bildirim gönderip gönderemeyeceğini bir kez sorar.

### Depolama yeri {#storage}

Onu **Ayarlar, Depolama yeri** altında seçersin:

- **Bu telefonda:** telefonun depolama alanında, bir SD kartta ya da bir USB bellekte bir klasör.
- **Ağda:** SMB, SFTP ya da WebDAV.
- **Bulutta:** tarayıcıda oturum açılan Google Drive, OneDrive, Dropbox ve diğerleri, giriş bilgilerinle MEGA ve Proton Drive gibi hizmetler, hesabından alacağın bir API anahtarı ya da token ile bağlanan başka hizmetler, bir de kendi sunucundaki Nextcloud, ownCloud, OpenCloud, OxiCloud ya da Seafile. Hesabın iki adımlı doğrulama kullanıyorsa MEGA, Proton Drive, iCloud Drive ve Internxt için kodu da girebilirsin.
- **Nesne depolama:** Amazon S3, Backblaze B2, Azure Blob Storage, OpenStack Swift ve daha birçoğu, S3 gibi çalışan diğer her hizmet için de **Özel S3**.

BombVault bir şey kaydetmeden önce bağlantıyı dener, böylece yanlış bir adres ya da parola hemen belli olur. Yer azaldığında genel bakış bunu söyler ve **Yer aç** silebileceğin yedekleri listeler. Korunan yedekler ve en yenisi her zaman kalır.

### Uygulamalar, klasörler ve planlar {#plans}

**Yedekle** sekmesinde uygulamaları ve klasörleri, ayrıca telefondan başka nelerin dahil olacağını seçersin: kayıtlı Wi-Fi ağları, SMS'ler, arama kaydı ve kişiler. Ana plan her şeyi belirlediğin zamanlamaya göre yedekler. İstersen Wi-Fi'yi, şarj aletini ya da yeterli pili bekler. Uygulamalar, klasörler ya da telefon için kendi planlarını ve çoktan kaldırdığın uygulamaların yedeklerini silen bir plan ekleyebilirsin. Hızlı ayarlardaki **Şimdi yedekle** kutucuğu uygulamayı açmadan yedeklemeyi başlatır.

Root ile her uygulamanın izinleri de yedeklenir. İzinlerini dışarıda bırakmak istediğin uygulamaya listede dokun. Telefonla birlikte gelen uygulamalar yedeklenmez. BombVault kendini de dışarıda bırakır, ayarları ise yedekle birlikte kendiliğinden gelir.

SMS'ler, arama kaydı ve kişiler için de root gerekir, çünkü uygulama Android'den bu izinlerin hiçbirini istemez. Alınan ve gönderilen kısa mesajlar yedeklenir, ama resimler ve diğer ekler yedeklenmez. Google gibi bir hesaba ait kişiler o hesabın eşitlemesiyle geri gelir, bu yüzden BombVault yalnızca telefonda bulunanları alır. Kişi grupları dışarıda kalır.

Planda kendi sayını seçene kadar her uygulamanın son üç yedeği ve bir klasörün tüm yedekleri saklanır. **Geçmiş** sekmesinde bir yedeğe not yazabilir ve onu koruyabilirsin. Korunan bir yedek, sayı ne olursa olsun kalır.

Bir yedek başarısız olduğunda ya da geciktiğinde BombVault sana bir bildirimle haber verir. Her bildirim türünü uygulamanın ayarlarında, Görünüm altında kapatabilirsin. Yedeklerin takılı olmayan bir USB belleğe ya da karta gidiyorsa, zamanı gelen yedek bekler ve taktıktan sonra bir dakika içinde başlar.

Root ile BombVault, verilerini okurken uygulamayı durdurur, böylece işin ortasında hiçbir şey değişmez. Android 13 ve sonrasında uygulama alarmlarını ve zamanlanmış işlerini korur. Daha eski sürümlerde Android bunları uygulamayı yeniden açana kadar bekletir, bu yüzden orada bir yedekten sonra mesajlaşma uygulamanı ve çalar saatini bir kez aç.

### Erişim {#access}

**Ayarlar, Erişim**, BombVault'un telefonda neler yapabileceğini gösterir:

- **Tüm dosyalar:** bu izin olmadan BombVault klasörlerini göremez. Android, izni verdiğin sayfayı açar.
- **Root:** Android hiçbir uygulamanın bir başkasının verilerini okumasına izin vermez, bu yüzden root olmadan yalnızca uygulamaların kendisi yedeklenir. Root ile ayarları, hesapları ve oyun kayıtları da gelir, Wi-Fi ağları, SMS'ler, arama kaydı ve kişiler de öyle. Root yöneticin sana bir kez sorar ve aynı sayfada root'u yeniden kapatabilirsin. APatch ve KernelSU gibi bazı root yöneticileri sormaz. Önce onların uygulama listesinde BombVault'a izin ver.
- **Shizuku:** geri yüklenen uygulamaları root olmadan ve her birini tek tek sormadan kurar. Telefonun her yeniden başlatılışından sonra onu sen başlatırsın. Uygulama, aralarından seçebileceğin sürümleri listeler ve seçtiğini açar. [Shizuku](https://shizuku.rikka.app/download/) uygulamasının kendi son sürümü Mayıs 2025'te çıktı. [Shizuku-Next](https://github.com/rushiranpise/Shizuku-Next) ve [HSSkyBoy'un çatalı](https://github.com/HSSkyBoy/Shizuku) gibi bakımı süren çatallar da çalışır ve yeni Android sürümlerine daha uygundur.
- **Pil optimizasyonu:** BombVault için kapat, yoksa Android gece bir yedeklemeyi durdurabilir.
- **Telefonun arka plan kuralları:** Xiaomi, OnePlus, OPPO, vivo, Huawei, Samsung ve Asus telefonların arka plandaki uygulamalar için kendi kuralları vardır. Düğme seni oraya götürür. BombVault'a izin ver, yoksa planlanan bir yedek başlamayabilir.

### Kurtarma anahtarı {#key}

Anahtar on iki kelimedir. Onları **Ayarlar, Kurtarma anahtarı** altında kâğıda yaz ve notu güvenli bir yerde sakla. Telefon kaybolduğunda onlar olmadan yedeği kimse açamaz, sen bile. Uygulama bunu tamamlandı saymadan önce sana kelimelerden üçünü sorar.

### Geri yükleme {#restore}

**Geri yükle** sekmesinde bir yedek seçer ve her şeyi, tüm uygulamaları, tüm klasörleri ya da tek tek öğeleri geri getirirsin. Bir uygulamanın hangi bölümlerinin döneceğine ve bunların eski yerine mi yoksa seçtiğin bir klasöre mi gideceğine sen karar verirsin. Root yoksa Android kurduğu her uygulama için sana sorar, Shizuku çalışıyorsa sormaz.

Bir uygulamanın verileri tam yedeklendiği gibi geri gelir, uygulamanın o zamandan beri kaydettikleri ise kaybolur. Bir mesajlaşma uygulamasının resimleri gibi, uygulamanın paylaşılan klasörlerindeki dosyalar kalır. Wi-Fi ağları Android 11 ve sonrasında geri gelir. SMS'ler, aramalar ve kişiler telefondakilere eklenir ve hiçbir şey iki kez görünmez.

Bir uygulama bu telefonda çalışmıyorsa BombVault bunu sen başlamadan söyler. Bir yedekte hâlâ verisi olan bir uygulamayı yeniden yüklediğinde, bir bildirim onları geri getirmeyi önerir. Bunun için root gerekir.

Root ile uygulamaların cihaz kimliğini de devralabilirsin. O zaman telefon en sonda bir kez yeniden başlar.

### Yeni bir telefona geçiş {#move}

Uygulamayı yeni telefona kur ve **Eski telefondan taşı** düğmesine dokun. SD kartı ya da USB belleği tak veya yedeğin bulunduğu yere bağlan. Ardından eski telefonun on iki kelimesini gir. BombVault ne bulduğunu gösterir, sen de planların ve ayarlarınla birlikte hepsini ya da bir kısmını taşırsın.

## QR kodla eşleştirme {#pairing}

1. Grubundaki herhangi bir sunucuda **Ayarlar, Eşleştirme**'yi aç ve **İfadeyi göster**'i seç. On iki kelime, yanında bir QR kodla görünür.
2. Uygulamada **Ayarlar, Kurulumlar** sayfasını aç ve **Kurulumu eşleştir** düğmesine dokun. **QR kodu tara** düğmesine dokunup telefonu koda tut ya da kelimeleri yapıştır veya yaz. Tarayıcıyı ilk açtığında Android kamera için izin ister.
3. Telefon ardından grubun sunucularında **Ayarlar, Eşleştirme** altındaki **Onay bekliyor** kartında bekler. Bunlardan birinde **Onayla**'ya bas. Kelimeler tek başına hiçbir yeni cihazı içeri almaz, bkz. [Örnekleri eşleştirme](offsite-recovery.md#pairing).

Telefon gruba başka bir örnek gibi katılır ve gruptaki tüm sunucuları alır. Her sunucuda ne çalıştığını oturum açmadan grup üzerinden okur, evdeyken doğrudan, evden uzaktayken röle üzerinden. Grubun kendisinin nasıl çalıştığı [Örnekleri eşleştirme](offsite-recovery.md#pairing) altında anlatılır.

Uygulama gruba, evde de, grubun rölesi üzerinden katılır. Örneklerinin rölesi **Kendi sunucun** olarak ayarlıysa kodu tara: rölenin adresi kodda vardır, on iki kelimede tek başına yoktur. **Bu örnek** seçildiğinde telefon da örneklerinin ardından o röleye geçer ve röle çalışmadığı sürece **ParleyPort** kullanır.

Bir kurulumun yanındaki **Eşleşmeyi kaldır** onu telefondan kaldırır. Sonuncusunu da kaldırdığında telefon gruptan ayrılır.

## Evden uzakta {#away}

Uygulama önce bir sunucuyu kendi adresinden dener. Bu yanıt vermediğinde, mobil ağda olduğu gibi, sunucunun arayüzünü grubun rölesi üzerinden açar. Uygulamanın adresini henüz bilmediği bir grup sunucusu da aynı şekilde açılır. Ne adres ne röle yanıt veriyorsa **Kurulumlar** sekmesi onu **Erişilemez** olarak gösterir.

Röle üzerinden sayfa, aşağıda anlatıldığı gibi, eşleşmiş bir telefonun evde ulaştığı şeye ulaşır. Parolayla oturum açma ve dosya kaydetme yalnızca sunucunun kendi adresinde çalışır. İlerleme çubukları sürekli değil iki saniyede bir güncellenir. Arayüzün dosyaları ilk ziyaretten sonra telefonda kalır, bu yüzden sonraki ziyaretler daha hızlı yüklenir. 10.0.0'dan eski bir sunucu yalnızca kendi adresinde açılır.

Uygulama bir yanıtı yalnızca sunucu onu, uygulamanın o sunucuyla ilk tanıştığında sabitlediği anahtarla imzalamışsa kabul eder. Sunucu sonradan başka bir anahtarla yanıt verirse uygulama sana yeni anahtarın parmak izini gösterir ve sayfa yalnızca ona güvendikten sonra açılır.

## Kurulum değiştirmek {#switch}

**Kurulumlar** sekmesi her seferinde bir kurulumu işleri, son çalıştırmaları ve **Bağlandı** mı yoksa **Erişilemez** mi olduğuyla gösterir. Orada bir iş başlatabilir ya da çalışan bir işi iptal edebilirsin. Birden çok kurulumun varsa geçiş yapmak için üstteki ada dokun.

**Tam arayüzü aç** düğmesine dokun, kurulumun kendi sayfaları bir pencerede açılır, evde doğrudan, dışarıda röle üzerinden. Kurulum adının yanındaki geri oku pencereyi kapatır.

## Eşleşmiş bir telefonda oturum açma {#sign-in}

Grubunla eşleşmiş bir telefon, sunucularının her birini zaten oturum açmış olarak açar. Bir sayfayı yüklemeden önce o sunucudan grup üzerinden bir oturum ister ve sunucu bunu yalnızca telefon olan bir üyeye verir.

Eşleşmiş bir telefon parolanın verdiği her şeyi almaz. Oturumu, uygulamanın gösterdiği sabit bir listeye ulaşır: genel bakış, çalıştırmalar ve etkinlik günlüğü, bakılacak, başlatılacak, denetlenecek ve geri yüklenecek yedekler, anormallikler, güncelleme denetimi ve bakılacak Örnekler sayfası, üyelerinin alınan depoları ve çekme kaynakları olmadan. Yedekler ve öge sayfalarında bir ögeyi zamanlamaya alabilir ya da zamanlamadan çıkarabilir, reddedebilir, bir yedeği etiketleyebilir, bir ZFS ağacının kalan anlık görüntülerini kaldırabilir ve yedek depolamasında öge arayabilir. Öge eklemek web arayüzüne kalır, çünkü yeni öge sunucunun klasörlerinden seçilir. Hedefler, ZFS sunucuları ve komutlar adresleri, oturum açma bilgileri ve gizli bilgileri kaldırılmış olarak gelir.

Orijinali değiştiren bir geri yükleme önce mevcut durumu yedekler: bir konteyner, bir VM, bir klasör seti, proje klasörüyle birlikte bütün bir Compose stack'i, bir flash eklentisi (flash bellek yedeklenir) ve canlı veritabanına aktarılan bir veritabanı dökümü (konteyner yedeklenir). Bu yedekleme başarısız olursa hiçbir şey değiştirilmez. Bir klasöre geri yükleme ve bir klasöre kaydedilen veritabanı dökümü, **Ayarlar, Geri yükleme** altında ayarlanan geri yükleme klasörünün içinde yeni bir klasöre gider ve pencere başka bir klasör sunmaz.

**Diğer kaynaklar** altında **Eski bir yedek klasöründen**, başka bir örneğin deposunu anahtarıyla ya da kurtarma kitiyle açar. Ağdaki bir depo, yazdığın oturum açma bilgileriyle açılır. Bu bilgiler yalnızca o oturum için kullanılır ve asla geri gönderilmez. Sunucudaki bir klasör yalnızca geri yükleme klasörünün içinden açılır ve her öge orada yeni bir klasöre dosya olarak gelir: telefondan bir konteyner ya da VM yeniden oluşturulmaz. **Appdata.Backup eklentisinden içe aktar** ve **Duplicati, Duplicacy ya da Borg işleri** sunucunun kendisinde oturum açmayı gerektirir, çünkü sunucunun herhangi bir yerindeki klasörleri okur ya da hedefler ve oturum açma bilgileri oluştururlar.

Telefonda onaylanan ya da beklenen olarak işaretlenen bir anormallik, tuttuğu eski yedekleri biri parolayla giriş yapıp kapatılmış bulgular arasında **Eski yedekleri saklamayı durdur** seçeneğini seçene kadar saklar. Anahtarlar, kurtarma kiti, anahtar emanetleri, ayarlar ve yedekleri silme sunucunun kendisinde oturum açmaya bağlı kalır, geri kalan her şey o oturum açmaya ihtiyaç duyduğunu yanıtlar. Röle üzerinden aynı liste geçerlidir, parolasız bir sunucuda da.

Grubun içeri aldığı her telefon kendiliğinden oturum açar ve bunun için bir anahtar yoktur. Bir parola sıfırlama her telefonun oturumunu kapatır, telefonlar ardından kendiliğinden yeniden oturum açar. Bir telefonu dışarıda tutmak için onu Örnekler sayfasında kaldır.

## Sertifikalar {#certificates}

Kendi kendine imzalı bir sertifikaya SHA-256 parmak iziyle bir kez güvenilir. Uygulama bunu, sunucunun tam arayüzünü ilk açtığında sorar. Sunucu sonradan farklı bir tane gösterirse uygulama seni uyarır ve yalnızca yeni sertifikaya güvendikten sonra açar.

## Örnekler sayfasında telefon {#instances}

Telefon, gruptaki her sunucunun Örnekler sayfasında kendi kartını alır, Android uygulaması olarak işaretlenmiş ve telefonun Android ayarlarındaki adını taşır. Telefon kendi yedeklerini kendine sakladığı için puan tablosu yoktur. **Kaldır** onu sayfadan alır ve oturumunu hemen sonlandırır, ayrıntılarında **İzleme** altındaki **Bu örneği sorgula**'yı kapatmak da öyle. **Kaldır**, telefonun bu sunucunun alıcı sunucusu için aldığı oturum açma bilgisini de geri alır. Oradaki yedekleri kalır ve telefonu yeniden açtığında telefon, genel bakışından alıcı sunucuda oturum açabilir. Bir telefonu yalnızca kapatırsan bu bilgi onda kalır. Telefon kelimeleri hâlâ bilir, bu yüzden uygulaması yeniden açıldığında tekrar görünür, ama kapalı olarak, ve biri açana kadar oturum almaz. Kayıp bir telefon için kartını her sunucuda kaldır, ya da her örneğin **Gruptan ayrıl**'ını yapmasını sağla ve onları yeni kelimelerle yeniden eşleştir. Gruptan ayrılmak, gruptaki tüm telefonların alıcı sunucu oturum açma bilgilerini de geri alır.

10.0.0'dan önce eşleşmiş bir telefon, güncellemeden sonraki ilk ziyaretinde çağrılarını imzalamaya başlar ve her sunucu telefon için aldığı ilk anahtarı tutar. Grubun kelimelerini bilen başka biri, telefon çevrimdışıyken oraya önce ulaşırsa, o sunucu telefonu o andan sonra geri çevirir ve uygulama onu artık röle üzerinden açamaz. Bunu düzeltmek için o sunucuda bir tarayıcıda oturum aç, Örnekler sayfasındaki telefonun kartında **Anahtarı unut**'u, sonra **Unutmayı onayla**'yı seç ve uygulamayı yeniden aç. Sunucu bir sonraki çağrıda telefonun kendi anahtarını alır. Telefon yine geri çevrilirse kelimeleri başkası biliyor demektir: her örnek **Gruptan ayrıl** yapsın ve onları kayıp bir telefonda olduğu gibi yeni kelimelerle yeniden eşleştir.

## Düğümler {#nodes}

[Düğümler](nodes.md) web arayüzünden yönetilir. Eşleşmiş bir telefonun oturumu onlara ulaşmaz, bu yüzden uygulama Örnekler sayfasında düğüm kartlarını, genel bakışta **Düğümler** kartını ve **Yedekler** altında düğüm bölümlerini göstermez, **Ekle** penceresindeki **İfadeyi göster** de bunun için sunucunun kendisinde oturum açmak gerektiğini söyler. Bir düğüm eklemek, yedeklerinin nereye gideceğini değiştirmek ya da ögelerinden birini geri yüklemek için sunucuyu bir tarayıcıda aç ve parolayla oturum aç.

## Ayarlar {#settings}

Dişli, uygulamanın ayarlarını açar. Depolama yeri, zamanlama, kurtarma anahtarı, erişim ve kurulumların yanında orada şunları bulursun:

- **Görünüm:** açık ya da koyu, renkler, köşeler, etiketler, animasyonlar ve dahası. Görünüm yalnızca bu telefona aittir ve kurulumlarını olduğu gibi bırakır. Kapattığın bildirimleri de buradan geri getirirsin.
- **Uygulama kilidi:** uygulamayı açtığında ekran kilidini ister, istersen parmak izi ya da yüzle, ve seçtiğin süre sonunda yeniden.
- **“Şimdi yedekle” kutucuğu:** kutucuğu hızlı ayarlara ekler.
- **Ayar yedeği:** kurulumlarını ve uygulamanın ayarlarını bir dosyaya kaydeder ve geri getirir. Parola ile dosyanın tamamı şifrelenir ve giriş bilgilerini içerebilir. Bir şey değiştirilmeden önce uygulama dosyada ne olduğunu gösterir. **Otomatik yedekler** kartı böyle bir dosyayı birkaç günde bir kendiliğinden kaydeder ve belirlediğin kadarını saklar.
- **Bilgi:** sürüm, **Yenilikler**, bileşenler ve bir şey ters gittiğinde ZIP dosyası olarak kaydedebileceğin bir **Hata raporu**. Raporda parola, anahtar ya da ifade bulunmaz.

Uygulama telefonunun dilini konuşur.

## İndirmeler ve yüklemeler {#files}

Eşleşmiş bir telefonun oturumu tek bir dosya türünü kaydeder: uygulama sunucuyu kendi adresinde açtığında bir veritabanı dökümü telefonun İndirilenler klasörüne iner. Geri kalan her şey için önce sunucunun kendi adresinde parolayla oturum aç. Böyle oturum açtığında dışa aktarmalar, kurtarma kitleri ve flash ZIP'leri, bir tarayıcıdan olacağı gibi telefonun İndirilenler klasörüne düşer, bir ayar içe aktarması da telefonun dosya seçicisini açar. Röle üzerinden hiçbir dosya kaydedilmez.

## Dokunmatik ekranda {#touch}

Parmağın altında hiçbir şey üzerine gelinmez, bu yüzden bir kontrol basılı tutulurken soluklaşır ve marka logolu bir düğme, parmak kalkana kadar marka renginde parlar. Bir düğmeye uzun basmak yavaş bir dokunuş sayılır ve bağlantı menüsü açmaz. Gri bir düğmeye dokunmak, başka bir yere dokunana kadar neden gri olduğunu gösterir.

## Bunun yerine tarayıcıda {#browser}

Chrome ve Edge, BombVault'un web arayüzünü kendi penceresinde bir uygulama olarak kurabilir, bilgisayarda olduğu gibi telefonda da. Hiçbir şey önbelleğe alınmaz, bu yüzden bir güncelleme hemen görünür.

## Gizlilik {#privacy}

Uygulamada hesap, reklam ve analitik yoktur. Arka planda yalnızca telefonu yedeklemek için çalışır, o da sen istediysen. [Gizlilik politikası](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) neyi sakladığını ve neyi nereye gönderdiğini listeler.
