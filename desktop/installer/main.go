// Command installer installs BombVault's desktop app. build.mjs --installer
// copies BombVault.exe and the logo into build/ and builds this around them
// for Windows; Linux gets the AppImage, and the choices marked for Linux
// apply where PommelPorter installs it there.
package main

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/junkerderprovinz/pommelporter"

	"github.com/junkerderprovinz/bombvault/internal/config"
)

var (
	//go:embed build/payload
	payload embed.FS
	//go:embed build/logo.svg
	logo []byte
)

// Set by the build.
var version = "0.0.0"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	files, err := fs.Sub(payload, "build/payload")
	if err != nil {
		return err
	}
	paths, err := config.DefaultNativePaths()
	if err != nil {
		return err
	}
	release, err := holdServices()
	if err != nil {
		return err
	}
	err = pommelporter.Run(pommelporter.App{
		Name:       "BombVault",
		ID:         "com.junkerderprovinz.bombvault.desktop",
		Executable: "BombVault.exe",
		Version:    version,
		Publisher:  "junkerderprovinz",
		Homepage:   "https://github.com/junkerderprovinz/bombvault",
		Accent:     "#FCC419",
		Logo:       logo,
		Payload:    files,
		// The lock of the copy on the usual data folder, so an update or an
		// uninstall asks it to quit and lets a running backup stop cleanly.
		InstanceID: config.AppID(paths.DataDir),
		Choices: []pommelporter.Choice{{
			ID: "autostart",
			Label: map[string]string{
				"en": "Start BombVault in the tray when I sign in",
				"de": "BombVault beim Anmelden im Infobereich starten",
				"ar": "تشغيل BombVault في منطقة الإعلام عند تسجيل الدخول",
				"bg": "Стартиране на BombVault в областта за уведомяване при влизане",
				"ca": "Inicia BombVault a l'àrea de notificació en iniciar la sessió",
				"cs": "Spouštět BombVault v oznamovací oblasti po přihlášení",
				"da": "Start BombVault i meddelelsesområdet, når jeg logger på",
				"el": "Εκκίνηση του BombVault στην περιοχή ειδοποιήσεων κατά τη σύνδεση",
				"es": "Iniciar BombVault en el área de notificación al iniciar sesión",
				"et": "Käivita BombVault sisselogimisel teavitusalal",
				"eu": "Abiarazi BombVault jakinarazpen-eremuan saioa hastean",
				"fa": "اجرای BombVault در ناحیهٔ اعلان هنگام ورود به سیستم",
				"fi": "Käynnistä BombVault ilmaisinalueelle, kun kirjaudun sisään",
				"fr": "Démarrer BombVault dans la zone de notification à l'ouverture de session",
				"gl": "Iniciar BombVault na área de notificación ao iniciar sesión",
				"he": "הפעלת BombVault באזור ההודעות בעת הכניסה",
				"hi": "साइन इन करने पर BombVault को सूचना क्षेत्र में शुरू करें",
				"hr": "Pokreni BombVault u području obavijesti pri prijavi",
				"hu": "A BombVault indítása az értesítési területen bejelentkezéskor",
				"id": "Jalankan BombVault di area pemberitahuan saat masuk",
				"is": "Ræsa BombVault á tilkynningasvæðinu við innskráningu",
				"it": "Avvia BombVault nell'area di notifica all'accesso",
				"ja": "サインイン時に BombVault を通知領域で起動する",
				"ko": "로그인할 때 알림 영역에서 BombVault 시작",
				"lt": "Paleisti BombVault pranešimų srityje prisijungus",
				"lv": "Palaist BombVault paziņojumu apgabalā, kad pierakstos",
				"ms": "Mulakan BombVault di kawasan pemberitahuan semasa log masuk",
				"nl": "BombVault bij aanmelden in het systeemvak starten",
				"no": "Start BombVault i systemstatusfeltet når jeg logger på",
				"pl": "Uruchamiaj BombVault w obszarze powiadomień po zalogowaniu",
				"pt": "Iniciar o BombVault na área de notificação ao iniciar sessão",
				"ro": "Pornește BombVault în zona de notificare la conectare",
				"ru": "Запускать BombVault в области уведомлений при входе в систему",
				"sk": "Spúšťať BombVault v oblasti oznámení po prihlásení",
				"sl": "Ob prijavi zaženi BombVault v območju za obvestila",
				"sr": "Покрени BombVault у области за обавештења при пријављивању",
				"sv": "Starta BombVault i meddelandefältet när jag loggar in",
				"th": "เริ่ม BombVault ในพื้นที่แจ้งเตือนเมื่อลงชื่อเข้าใช้",
				"tr": "Oturum açıldığında BombVault'u bildirim alanında başlat",
				"uk": "Запускати BombVault в області сповіщень під час входу",
				"vi": "Khởi động BombVault trong vùng thông báo khi đăng nhập",
				"zh": "登录时在通知区域启动 BombVault",
			},
			Default: true,
			Do:      []string{"install-unit"},
			Undo:    []string{"uninstall-unit"},
		}, {
			// The helper that reads whole disks runs as root, so it is only
			// set up when the person asks for it and gives the password.
			ID: "imager",
			Label: map[string]string{
				"en": "Allow whole-disk backups (asks once for the administrator password)",
				"de": "Ganze Platten sichern erlauben (fragt einmal nach dem Administrator-Passwort)",
			},
			Platforms: []string{"linux"},
			Do:        []string{"install-imager"},
			Undo:      []string{"uninstall-imager"},
		}, {
			// Other programs may use WinFsp, so an uninstall leaves it. Its
			// driver needs an administrator, and the hint carries the notice
			// its licence asks for.
			ID: "winfsp",
			Label: map[string]string{
				"en": "Install as administrator (important)",
				"de": "Als Administrator installieren (wichtig)",
			},
			Hint: map[string]string{
				"en": "Installs WinFsp if it is missing, so BombVault can open disk images as drives. WinFsp has to be installed as administrator so everything works: it brings a file system driver, and Windows only installs drivers with administrator rights. The installer already runs as administrator, so it sets up WinFsp along with BombVault. WinFsp - Windows File System Proxy, Copyright (C) Bill Zissimopoulos, github.com/winfsp/winfsp",
				"de": "Installiert WinFsp, falls es fehlt. Damit öffnet BombVault Datenträger-Abbilder als Laufwerke. WinFsp muss als Administrator installiert werden, damit alles funktioniert: Es bringt einen Dateisystemtreiber mit, und Windows installiert Treiber nur mit Administratorrechten. Der Installer läuft schon als Administrator und richtet WinFsp deshalb gleich mit ein. WinFsp - Windows File System Proxy, Copyright (C) Bill Zissimopoulos, github.com/winfsp/winfsp",
			},
			Failed: map[string]string{
				"en": "WinFsp could not be installed. BombVault runs, but it only opens disk images as drives once WinFsp is installed. You can get it from winfsp.dev.",
				"de": "WinFsp ließ sich nicht installieren. BombVault läuft, öffnet Datenträger-Abbilder aber erst als Laufwerke, wenn WinFsp installiert ist. Du bekommst es unter winfsp.dev.",
			},
			Platforms: []string{"windows"},
			Default:   true,
			Admin:     true,
			Do:        []string{"install-winfsp"},
		}},
		// The data folder and the storage locations are outside the install
		// folder and stay.
		Stays: map[string]pommelporter.Stay{
			"en": {Item: "Your backups, folders and settings", Note: "Your backups, folders and settings are still there."},
			"de": {Item: "Deine Sicherungen, Ordner und Einstellungen", Note: "Deine Sicherungen, Ordner und Einstellungen sind noch da."},
			"ar": {Item: "نسخك الاحتياطية ومجلداتك وإعداداتك", Note: "نسخك الاحتياطية ومجلداتك وإعداداتك ما زالت موجودة."},
			"bg": {Item: "Вашите архиви, папки и настройки", Note: "Архивите, папките и настройките ви са все още там."},
			"ca": {Item: "Les teves còpies, carpetes i configuració", Note: "Les teves còpies, carpetes i configuració encara hi són."},
			"cs": {Item: "Vaše zálohy, složky a nastavení", Note: "Vaše zálohy, složky a nastavení jsou stále na místě."},
			"da": {Item: "Dine sikkerhedskopier, mapper og indstillinger", Note: "Dine sikkerhedskopier, mapper og indstillinger er der stadig."},
			"el": {Item: "Τα αντίγραφα, οι φάκελοι και οι ρυθμίσεις σας", Note: "Τα αντίγραφα, οι φάκελοι και οι ρυθμίσεις σας είναι ακόμα εκεί."},
			"es": {Item: "Tus copias, carpetas y configuración", Note: "Tus copias, carpetas y configuración siguen ahí."},
			"et": {Item: "Sinu varundused, kaustad ja seaded", Note: "Sinu varundused, kaustad ja seaded on alles."},
			"eu": {Item: "Zure babeskopiak, karpetak eta ezarpenak", Note: "Zure babeskopiak, karpetak eta ezarpenak hor daude oraindik."},
			"fa": {Item: "پشتیبان‌ها، پوشه‌ها و تنظیمات شما", Note: "پشتیبان‌ها، پوشه‌ها و تنظیمات شما هنوز سر جایشان هستند."},
			"fi": {Item: "Varmuuskopiosi, kansiosi ja asetuksesi", Note: "Varmuuskopiosi, kansiosi ja asetuksesi ovat yhä tallessa."},
			"fr": {Item: "Vos sauvegardes, vos dossiers et vos réglages", Note: "Vos sauvegardes, vos dossiers et vos réglages sont toujours là."},
			"gl": {Item: "As túas copias, cartafoles e configuración", Note: "As túas copias, cartafoles e configuración seguen aí."},
			"he": {Item: "הגיבויים, התיקיות וההגדרות שלך", Note: "הגיבויים, התיקיות וההגדרות שלך עדיין שם."},
			"hi": {Item: "आपके बैकअप, फ़ोल्डर और सेटिंग्स", Note: "आपके बैकअप, फ़ोल्डर और सेटिंग्स अब भी मौजूद हैं।"},
			"hr": {Item: "Vaše sigurnosne kopije, mape i postavke", Note: "Vaše sigurnosne kopije, mape i postavke i dalje su tu."},
			"hu": {Item: "A mentései, mappái és beállításai", Note: "A mentései, mappái és beállításai megmaradtak."},
			"id": {Item: "Cadangan, folder, dan pengaturan Anda", Note: "Cadangan, folder, dan pengaturan Anda masih ada."},
			"is": {Item: "Afritin þín, möppur og stillingar", Note: "Afritin þín, möppur og stillingar eru enn til staðar."},
			"it": {Item: "I tuoi backup, le tue cartelle e le tue impostazioni", Note: "I tuoi backup, le tue cartelle e le tue impostazioni sono ancora lì."},
			"ja": {Item: "バックアップ、フォルダー、設定", Note: "バックアップ、フォルダー、設定はそのまま残っています。"},
			"ko": {Item: "백업, 폴더, 설정", Note: "백업, 폴더, 설정은 그대로 남아 있습니다."},
			"lt": {Item: "Jūsų atsarginės kopijos, aplankai ir nustatymai", Note: "Jūsų atsarginės kopijos, aplankai ir nustatymai liko vietoje."},
			"lv": {Item: "Jūsu rezerves kopijas, mapes un iestatījumi", Note: "Jūsu rezerves kopijas, mapes un iestatījumi joprojām ir vietā."},
			"ms": {Item: "Sandaran, folder dan tetapan anda", Note: "Sandaran, folder dan tetapan anda masih ada."},
			"nl": {Item: "Je back-ups, mappen en instellingen", Note: "Je back-ups, mappen en instellingen zijn er nog."},
			"no": {Item: "Sikkerhetskopiene, mappene og innstillingene dine", Note: "Sikkerhetskopiene, mappene og innstillingene dine er der fortsatt."},
			"pl": {Item: "Twoje kopie zapasowe, foldery i ustawienia", Note: "Twoje kopie zapasowe, foldery i ustawienia nadal tam są."},
			"pt": {Item: "Os seus backups, pastas e definições", Note: "Os seus backups, pastas e definições continuam lá."},
			"ro": {Item: "Copiile de rezervă, folderele și setările tale", Note: "Copiile de rezervă, folderele și setările tale sunt încă acolo."},
			"ru": {Item: "Ваши резервные копии, папки и настройки", Note: "Ваши резервные копии, папки и настройки на месте."},
			"sk": {Item: "Vaše zálohy, priečinky a nastavenia", Note: "Vaše zálohy, priečinky a nastavenia tu zostali."},
			"sl": {Item: "Vaše varnostne kopije, mape in nastavitve", Note: "Vaše varnostne kopije, mape in nastavitve so še vedno tam."},
			"sr": {Item: "Ваше резервне копије, фасцикле и подешавања", Note: "Ваше резервне копије, фасцикле и подешавања су и даље ту."},
			"sv": {Item: "Dina säkerhetskopior, mappar och inställningar", Note: "Dina säkerhetskopior, mappar och inställningar finns kvar."},
			"th": {Item: "ข้อมูลสำรอง โฟลเดอร์ และการตั้งค่าของคุณ", Note: "ข้อมูลสำรอง โฟลเดอร์ และการตั้งค่าของคุณยังอยู่ครบ"},
			"tr": {Item: "Yedekleriniz, klasörleriniz ve ayarlarınız", Note: "Yedekleriniz, klasörleriniz ve ayarlarınız hâlâ yerinde."},
			"uk": {Item: "Ваші резервні копії, теки й налаштування", Note: "Ваші резервні копії, теки й налаштування на місці."},
			"vi": {Item: "Các bản sao lưu, thư mục và cài đặt của bạn", Note: "Các bản sao lưu, thư mục và cài đặt của bạn vẫn còn đó."},
			"zh": {Item: "你的备份、文件夹和设置", Note: "你的备份、文件夹和设置都还在。"},
		},
	})
	return errors.Join(err, release(), settle())
}
