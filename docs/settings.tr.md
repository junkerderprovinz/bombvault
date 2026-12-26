# Ayarlar

**Ayarlar** on beş kutucuktan oluşur. Her kutucuk bir kart sayfasıdır ve her değişiklik yapıldığı anda yazılır, kontrolde kısa bir parlama görünür, sunucu reddederse sallanma. Birkaç pencerede **Kaydet** düğmesi kalır, çünkü yarım kaydetmek güvenli olmazdı, örneğin bir oturum açma ya da giriş parolası. Açıklamalar her kontrolün yanındaki (i) balonlarındadır.

Ayarların herhangi bir yerinde `/` tuşuna basarak hepsinde arama yapabilirsin, sayfaların önceki sürümlerde taşıdığı adlarla da. Ctrl+K (Mac'te Cmd+K) tüm sayfalarda, ayarlarda ve girdilerde hızlı aramayı açar. Kutucukların sırası **Görünüm** altında değiştirilebilir. Sayfanın yanındaki bir kutucuk sütununun onu sıkıştıracağı yerde, örneğin yaklaşık 1200 piksel genişliğinde bir pencerede, kutucuklar sayfanın üstünde yana kayan bir şeride dönüşür. Telefonda kutucuklar bir listedir ve her biri kendi sayfasını açar.

![Genel kutucuğu açık Ayarlar.](assets/screenshots/getting-started/settings-rail-dark.png#only-dark)
![Genel kutucuğu açık Ayarlar.](assets/screenshots/getting-started/settings-rail-light.png#only-light)

Bu sayfa her kutucuğu ve kartlarını listeler, her birini derinlemesine anlatan sayfaya bağlanır.

## Genel {#general}

- **Bölümler**, her bölümü açar ya da kapatır: **Konteynerler**, **VM'ler**, **Flash**, **Klasörler**, **ZFS veri kümeleri** ve **Öz yedek**. Kapalı bir bölüm, bir ögenin kendi planı dahil hiçbir zamanlamayla yedeklenmez ve ögeleri sayılmaz. **Şimdi yedekle** yine de çalışır. **Flash** yalnızca Unraid'de görünür.
    - **Otomatik veritabanı dökümleri** tüm konteynerler için geçerlidir. Tek bir konteyneri etkileyen her şey onun sayfasındadır. Bkz. [Veritabanı dökümleri](backups.md#database-dumps).

## Görünüm {#look}

- **Görünüm**: **Dil** (42 dil), **Hız birimi** (**MB/s** veya **Mbit/s**), **Tema** (**Koyu**, **Açık** veya **Sistem**) ve altında, koyu tema göründüğü sürece OLED ve AMOLED ekranlara gerçek siyah veren **OLED**, **Köşeler**, **Animasyon** (**Kapalı**, **Hafif**, **Vahşi** veya **Fırtına**), kaydetme onayları gibi başarı bildirimlerini gizleyen **Sessiz bildirimler** ve bir kutucuğu tutup yerine sürüklediğin ya da Alt ve ok tuşlarını kullandığın **Ayar sayfalarının sırası**.
- **Etiketler**: bir kontrolün ne kadarının gösterileceği, **Düğmeler**, **Kenar çubuğu**, **Sekmeler** ve **Alt çubuk** için ayrı ayrı: **Metin**, **Metin ve simge**, **Simge** ya da yalnızca simgeyi gösterip üstüne gelince sözcükleri kaydıran **Tepkisel**. **Kenar çubuğu** yalnızca masaüstü düzenini, **Alt çubuk** yalnızca telefon düzenini etkiler.
- **Renkler**: tek bir **Vurgu rengi** ya da bir listenin her satırının sekiz renkli bir paletten kendi rengini aldığı **Gökkuşağı modu**. Gökkuşağı modu şunları ekler: renklerin yavaşça sonrakine kaydığı **Disko modu**, bir satırın renginin yalnızca üstüne geldiğinde, çalıştığında ya da seçildiğinde göründüğü **Reaktif mod**, **Renk döngüsü** ve **Renk paleti**'nin kendisi. Vurgu renklerinin başındaki sihirli değnek, **Sistem rengi**, cihazının kendi rengini alır: Android uygulamasında Android 12'den itibaren Material You, Firefox ve Safari'de ise sistem rengi. Yalnızca cihazın böyle bir rengi olduğu yerde görünür.

BombVault görünümü sunucuda tutar. İlk kez gelen bir tarayıcı onu devralır. **OLED** ve **Sistem rengi** bunun istisnasıdır: ekrana bağlı oldukları için her cihaz bunları kendine saklar. Sistemin daha az hareket istediğinde bu her zaman **Animasyon**'dan önce gelir.

## Bildirimler {#notifications}

Özetler, **Geciken yedekleri bildir** ve **Haftalık özet** içeren **Bildirimler**, bir de **Kanallar**: Unraid, ntfy, Gotify, Discord, Slack, Matrix, e-posta, Apprise, webhook ve Healthchecks kanallarından oluşan, her birinin kendi anahtarı, **Bildir** ayarı ve **Test gönder** düğmesi olan bir liste. Bkz. [Bildirimler](notifications.md).

## Zamanlama {#schedule}

**Hafta**, **Tam yedekleme**, **Bölüm başına zamanlamalar**, **Bölüm başına site dışı kopyalar**, **Zamanlanmış ögeler**, **Sıra**, **Konteynerler** ve **Yedek öncesi boşta kalma**. Bkz. [Zamanlamalar](schedules.md).

## Hedefler {#storage-locations}

- **Hedef ekle** ile hedeflerinin listesi. Tıklamak bir hedefin sayfasını açar, bkz. [Bir hedefin sayfası](offsite-recovery.md#location-page).
    - **Kenar çubuğunda da göster**, Hedefler sayfasını kenar çubuğuna sabitler.
- **Oturum açma bilgileri**: varsayılan yıldızı olan kayıtlı oturum açma bilgileri, bkz. [Oturum açma bilgileri](offsite-recovery.md#sign-ins).
- **Bölüme göre hedefler**: her satırın bir anahtar olduğu 3-2-1 akışı, bkz. [Bölüm başına varsayılanlar](offsite-recovery.md#placement-defaults).
- **Depolar**: tek tek ögeler için yapılmış depolar, bkz. [Öge başına yerleşim](offsite-recovery.md#placement).
- **Ne kadar saklanır**, olmadan önce depo başına ve öge başına **Sonraki çalışmanın kaldıracakları**'nı gösterir. Hiçbir şeyi değiştirmez ve kilitlemez, bu yüzden bir yedekleme çalışırken bile yanıt verir.
- **Site dışı kopyalar**: her bölüm için **Bağlantıyı test et**, **Şimdi çoğalt** ve **Kur** ya da **Düzenle** içeren bir satır, ayrıca hiçbir bölüm site dışına kopyalamadığı sürece **Site dışı kopya yok**, bkz. [Site dışı kopyalar](offsite-recovery.md#off-site-copies).
- **Site dışı bant genişliği**: her kopya için **Yükleme sınırı** ve **İndirme sınırı**. 0 sınırsız demektir.

Plex, Jellyfin ya da Emby yayın yaparken yükleme sınırını düşüren **Yayın** kartı, Hedefler sayfasının kendisinde durur.

## Geri yükleme {#restore}

- **Geri yükleme klasörleri**: bir klasöre geri yükleme için **Varsayılan geri yükleme klasörü**, **Her bölüm için alt klasör** ve bölüm başına bir **İstisna** ile. Bkz. [Bir klasöre geri yükleme nereye gider](restore.md#folders).
- **Container registry'leri**: özel registry'ler için oturum açma bilgileri, örneğin sponsorlara özel bir `ghcr.io` image'i. Geri yükleme bunları eksik bir image'i çekmek için, yedekleme sonrası güncelleme de daha yeni birini denetlemek için kullanır. Herkese açık image'ler bunlar olmadan çekilir. **Registry ekle** herkese açık registry'leri, kendi barındırdıklarını, bulut sağlayıcısındakileri ve herhangi bir adres için **Diğer registry**'yi sunar.
- **Acil durumlar için**: giriş parolası gerektiren **Kurtarma kitini indir**. Bkz. [Kurtarma kiti](offsite-recovery.md#recovery-kit).
    - **Geri yükleme** sayfasına bir bağlantı.

## Doğrulama {#verify}

- **Yedekleri denetle**: bölüm başına son `restic check` sonucu, her satırda **Diğer** altında **Kilidi aç** ve **Buda** ile. **Kilidi aç** eski bir kilidi temizler ve hâlâ yenilenen bir kilide dokunmaz, **Buda** saklama kurallarını istek üzerine uygular.
- **Otomatik denetimler**: **Veri örneği** ve test hedefleriyle zamanlanmış geri yükleme denetimi, bir konteyneri yalıtılmış bir kopyaya geri yükleyip başlatan **Başlatma testi**, **Zamanlanmış site dışı DR tatbikatı** ve zamanlanmış kurcalama testi olan **Silme korumasını denetle**. Bkz. [DR tatbikatları](offsite-recovery.md#dr-drills) ve [Kurcalama testi](offsite-recovery.md#tamper-test).
- **Anormallikler**: algılama, duyarlılık ve hangi bulguların mesaj göndereceği. Bkz. [Anormallikler](anomalies.md).

## Anlık görüntüler {#snapshots}

- **Anlık görüntü zamanlamaları**, bir ZFS veri kümesinin, bir btrfs alt biriminin ya da bir VM'nin anlık görüntülerini alır ve en yenilerini tutar. Bir zamanlama yalnızca kendi aldığı anlık görüntüleri siler, tuttuğun ya da yeniden adlandırdığın birini asla silmez.
- **Anlık görüntüler** sayfasına bir bağlantı. Bu sayfa, başka araçlarınkiler dahil sunucudaki tüm ZFS, btrfs ve VM anlık görüntülerini listeler. Onları orada alır, yeniden adlandırır, tutar ve silersin. Bir anlık görüntü verilerle aynı diskte durur ve o diskle birlikte kaybolur, bu yüzden bir yedeğin yerini tutmaz.
    - **Kenar çubuğunda da göster**, Anlık görüntüler sayfasını kenar çubuğuna sabitler.

## Örnekler {#instances}

- **Birden çok sunucu**, grubun parçalarını açar: **Örnekler**, her üye için bir kartı olan sayfa, **Alıcı** ve **Çekme**. Bkz. [Örnekler ve roller](offsite-recovery.md#roles).
    - Örnekler sayfasına, açık olan parçalarla birlikte bir bağlantı.
    - **Kenar çubuğunda da göster**, Örnekler sayfasını kenar çubuğuna sabitler.

## Güvenlik {#security}

**Giriş** kartı:

- **Parola**: giriş parolası, uzunluğu serbest. 12 karakterin altında sayfa daha uzun bir parola önerir. Değiştirmek ya da silmek mevcut parolayı ve, iki adımlı doğrulama açıksa, kodu ister.
- **İki adımlı doğrulama**: parolanın üstüne bir kimlik doğrulayıcı uygulamasından kod, bir kez gösterilen sekiz kurtarma koduyla.
- **Geçiş anahtarları**: telefonundaki, dizüstündeki ya da güvenlik anahtarındaki bir anahtarla oturum açma. Gerçek bir alan adı ve tarayıcının güvendiği bir sertifika gerektirirler.
- Bir parola ayarlıyken **Giriş yapılmasını iste** kapatılabilir, böylece ağındaki herkes BombVault'u parolasız açar. Sakladığı her şey şifreli kalır.
- **Bu örneğin adresi**: BombVault'u açtığın adres, örneğin `https://bombvault.example.com`. Geçiş anahtarları ve giriş hizmetleri buna göre çalışır.

**Şifreleme** kartı:

- Parolanın BombVault'un kendi tuttuklarını şifreleyip şifrelemediği ve bunları başka bir makinede açan kurtarma kodları. Bkz. [Her şey için tek parola](configuration.md#one-password).
- Varsayılan olarak açık **Yedekleri şifrele**.
- Varsayılan olarak açık **Yedekleri parolanla aç**: toplam bir kayıptan sonra yedeklere ulaşmak için parolan yeter. Kart hangi hedeflerin onu hâlâ beklediğini söyler. Bkz. [Yedekleri parolayla açmak](configuration.md#password-opens-backups).
- **Kurtarma kiti**: **Aç** seni **Ayarlar, Geri yükleme** sayfasına götürür, kiti oradan indirirsin.

Kurtarma kiti ve anahtar emanetleri gibi bazı şeyler bir giriş parolası gerektirir. Bkz. [Güvenlik modeli](configuration.md#security-model).

## Eşleştirme {#pairing}

Adım kartları ve **İfade oluştur** ya da **İfade gir** içeren **Eşleştirme**. BombVault bir ifadeye sahip olduğunda **Bu örnek** kartı örneğin adını, **İfadeyi göster** ve **Değiştir** düğmelerini barındırır, aynı kelimeler de örneklerini, telefonlarını ve ailenin diğer uygulamalarını içeri alır. **Gruptan ayrıl** BombVault'u gruptan çıkarır, diğer cihazların ve uygulamalarınla eşleşme de sona erer. Altında **Onayla** bekleyen cihazlar, Örnekler sayfasının kartları olarak üyeler, uygulamalar arasındaki her izin için bir anahtar ve **Yedekleri uygulamalara geri ver** anahtarıyla grubun diğer uygulamaları, son olarak da üç biçimi ve **Rölenin gördüğü** olan **Röle** kartı gelir. Bkz. [Örnekleri eşleştirme](offsite-recovery.md#pairing) ve [Gruptaki diğer uygulamalar](offsite-recovery.md#fortress).

## Entegrasyonlar {#integrations}

- **MCP sunucusu**: yapay zeka asistanları için anahtarlar, **İstemci seç** ve her anahtarın günlüğü. Bkz. [MCP sunucusu](mcp.md).
- **API belirteçleri**: betikler ve panolar için adlandırılmış belirteçler. Bkz. [Belirteçler](api.md#tokens).
- **Hizmetler**: MQTT üzerinden **Home Assistant**, **Ağda bul** (`bombvault.local` olarak mDNS) ve Prometheus için **Scrape belirteci (isteğe bağlı)** ile **/metrics'i yayınla**. Bkz. [Home Assistant](api.md#home-assistant) ve [BombVault'u ağda bulma](api.md#mdns).
- **Panel widget'ı**: iframe gösteren herhangi bir pano, örneğin Homepage ya da Heimdall, için salt okunur bir belirteç ve bir adres, yalnızca canlı etkinlik günlüğüyle. Bkz. [Panel widget'ı](api.md#dashboard-widget).
- **Ana makine SSH**: VM ve ZFS veri kümesi yedekleri ile Unraid bildirimleri için BombVault'un açık anahtarı ve **Bağlantıyı test et**. Bkz. [VM yedekleme kılavuzu](vm-backup-ssh-setup.md).

## Uygulamalar {#apps}

- **Android uygulaması**: sunucunun çalıştırdığı sürümün APK'sı, bir QR koduyla, ve F-Droid sayfası. Bkz. [Android uygulaması](android.md#install).
- **ParleyPort**: Unraid şablonu ve onu başlatan Docker komutuyla röle konteyneri.
- **TollRoll**: Unraid Panosunda BombVault ve grubundaki diğer uygulamalar için tek bir kutucuk. Onu Community Applications'tan kur ve gruba katılmasına izin ver. Uygulamaları grup üzerinden okur ve belirteç gerektirmez. Bkz. [Gruptaki diğer uygulamalar](offsite-recovery.md#fortress).

## Sistem {#system}

- **Otomatik yedekler**: BombVault kendi ayarlarını her gün 03:00'te yedekler ve son yedi dosyayı tutar. Günler, saat, sayı ve klasör kartta değiştirilir. **Ayarları dışa aktar** ve **Ayarları içe aktar** aynı işi elle yapar: tüm yapılandırman taşınabilir bir JSON dosyası olarak, kimlik bilgileriyle ya da onlarsız. İçe aktarma önce **Bu dosya şunları içerir**'i gösterir ve artık var olmayan hedeflere olan bağlantıları dışarıda bırakır. Bir giriş parolası ayarlıysa dosya onunla kilitlenir ve **Giriş bilgileri** anahtarı, bunların da dahil olup olmayacağını belirler. Bkz. [Taşınabilir ayarlar](configuration.md#portable-settings-export-and-import).
- **Performans**: **CPU iş parçacıkları**, `/config` altındaki restic önbelleği için **Önbellek boyutu sınırı** ve büyük bir yedeğin bellek yetersizliğinden öldürülmek yerine yavaşlamasını sağlayan yumuşak bir sınır olan **Yedek başına bellek sınırı**.

## Bilgi {#info}

- **Sürüm**: BombVault'un sürümü ve güncellemelerinin durumu. **Güncellemeleri ara** GitHub'a en yeni sürümü sorar. **Yenilikler** henüz görmediğin değişiklikleri sayar ve onları listeleyen bir pencere açar. Daha yeni bir sürüm beklerken onun yerine o sürümün notlarını gösterir, **Nasıl güncellenir** de [Güncelleme](getting-started.md#update) bölümünü açar.
- **Bileşenler**: bu sürümün getirdiği sürümleriyle rclone, restic ve GlimStone. Her numara kendi projesinin en yeni sürümünü açar.
- **Yardım**: **Kılavuz** bu belgeleri açar, **Hata bildirimi** bir GitHub issue'su için temizlenmiş bir ZIP indirir. Giriş parolası gerekir.
- **Hakkında**: proje, lisansı ve yazara nasıl ulaşılacağı.
