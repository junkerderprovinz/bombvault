package bombvault.halleluja.design

import android.Manifest
import android.app.KeyguardManager
import android.content.ClipData
import android.content.ClipboardManager
import android.content.ActivityNotFoundException
import android.content.Intent
import android.content.pm.PackageInfo
import android.content.pm.PackageManager
import android.content.pm.PermissionInfo
import android.content.res.Configuration
import android.graphics.Color
import android.hardware.biometrics.BiometricManager
import android.hardware.biometrics.BiometricPrompt
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.CancellationSignal
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.provider.Settings
import android.util.Base64
import android.view.Gravity
import android.view.View
import android.view.WindowManager
import android.widget.Button
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.ContextCompat
import androidx.core.content.edit
import androidx.core.graphics.ColorUtils
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.compose.ui.platform.ComposeView
import androidx.compose.ui.platform.ViewCompositionStrategy
import androidx.lifecycle.lifecycleScope
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.LoopbackTransport
import bombvault.halleluja.design.model.PhoneStore
import bombvault.halleluja.design.model.PrefsValues
import bombvault.halleluja.design.model.Theme
import bombvault.halleluja.design.model.Volume
import bombvault.halleluja.design.ui.Access
import bombvault.halleluja.design.ui.AppController
import bombvault.halleluja.design.ui.AppRoot
import bombvault.halleluja.design.ui.Group
import bombvault.halleluja.design.ui.Host
import bombvault.halleluja.design.ui.HostState
import bombvault.halleluja.design.ui.Joining
import bombvault.halleluja.design.ui.Permission
import bombvault.halleluja.design.ui.PhoneVolume
import bombvault.halleluja.design.ui.SettingsRestore
import bombvault.halleluja.design.ui.ShizukuLevel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import android.os.Environment
import android.os.storage.StorageManager
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.IOException
import java.io.InputStream

/**
 * Holds the app's screens, and everything they need an activity for:
 * permissions, the phone's own pages, the lock and the files people pick.
 */
class MainActivity : ComponentActivity(), Host {
    private lateinit var root: FrameLayout
    private lateinit var compose: ComposeView
    private lateinit var controller: AppController
    private val hostState = MutableStateFlow(HostState())
    private lateinit var servers: Servers
    private lateinit var pages: RelayPages

    private val routes = Routes()

    private lateinit var pairing: Pairing

    private val phoneStore by lazy { PhoneStore(PrefsValues(getSharedPreferences("phone", MODE_PRIVATE))) }

    /** Covers the screens while the phone's lock has not been given. */
    private lateinit var cover: LinearLayout
    private val coverTexts = mutableListOf<TextView>()

    /** Set while another screen is in front on the app's own errand, so leaving for it is no return trip. */
    private var handedOff = false

    private var afterConfirm: (() -> Unit)? = null

    private val confirmLock = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
        handedOff = false
        if (result.resultCode == RESULT_OK) afterConfirm?.invoke()
        afterConfirm = null
    }

    /** Set while a server's window is in front, which keeps the pairing open and the lock's time itself. */
    private var windowOpen = false

    private val serverWindow = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        windowOpen = false
        checkLock()
    }

    private val pickSettings = registerForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        handedOff = false
        if (uri != null) readSettings(uri)
    }

    /** The settings file picked and waiting for its password or the twelve words. */
    private var restoring: SettingsFile.Parsed? = null

    private var restoreStep: SettingsRestore = SettingsRestore.None

    /** Set once Android stops asking for the camera, so the next tap opens its settings page instead. */
    private var cameraBlocked = false

    /** Android's own pages for all-files access and battery optimisation, which return to the app when closed. */
    private val phoneSettings = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        handedOff = false
        publish()
    }

    private val askNotifications = registerForActivityResult(ActivityResultContracts.RequestPermission()) {
        // The engine runs without its notification showing, so a refusal does not stop it.
        EngineService.start(this)
        publish()
    }

    private val cameraAnswer = registerForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        // After a second refusal Android answers without asking.
        cameraBlocked = !granted && !shouldShowRequestPermissionRationale(Manifest.permission.CAMERA)
        publish()
    }

    private val engineChanged: () -> Unit = { runOnUiThread(::publish) }

    private val shizukuChanged: () -> Unit = { runOnUiThread(::publish) }

    /** True black for the dark theme, a matter of this phone's screen rather than of a server. */
    private var oled: Boolean
        get() = lookPrefs.getBoolean("oled", false)
        set(on) = lookPrefs.edit { putBoolean("oled", on) }

    /** Quiet notifications, which leave out the notices of what went well. */
    private var quiet: Boolean
        get() = lookPrefs.getBoolean("quiet", false)
        set(on) = lookPrefs.edit { putBoolean("quiet", on) }

    private val backup by lazy { Backup(servers, pairing, lookPrefs) }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        servers = Servers(this)
        servers.letGoOfAddresses()
        pairing = Pairing(this, servers) { runOnUiThread(::publish) }
        AppParts.servers = servers
        AppParts.pairing = pairing
        AppParts.routes = routes
        pages = RelayPages(pairing, servers, cacheDir)
        AppParts.pages = pages

        publish()
        compose = ComposeView(this).apply {
            setViewCompositionStrategy(ViewCompositionStrategy.DisposeOnViewTreeLifecycleDestroyed)
            controller = AppController(
                this@MainActivity,
                this@MainActivity,
                phoneStore,
                EngineApi(LoopbackTransport()),
                lifecycleScope,
            )
            setContent { AppRoot(controller) }
        }
        root = FrameLayout(this)
        root.addView(compose, FrameLayout.LayoutParams(FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT))
        cover = newCover()
        root.addView(cover, FrameLayout.LayoutParams(FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT))
        setContentView(root)
        WindowCompat.setDecorFitsSystemWindows(window, false)
        // The bars take the screen's colour, with icons chosen to read on it, so
        // Android's own scrim over the button bar would only grey it.
        window.isNavigationBarContrastEnforced = false
        ViewCompat.setOnApplyWindowInsetsListener(root) { v, insets ->
            val bars = insets.getInsets(
                WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout() or WindowInsetsCompat.Type.ime(),
            )
            v.setPadding(bars.left, bars.top, bars.right, bars.bottom)
            WindowInsetsCompat.CONSUMED
        }
        paintBars(ground())
    }

    private val main = Handler(Looper.getMainLooper())

    // The installer shows its confirmation over the app, so the request that a
    // restore leaves is picked up only while the app is in front.
    private val installs: Runnable = object : Runnable {
        override fun run() {
            Thread { ApkInstaller.installPending(applicationContext) }.start()
            main.postDelayed(this, INSTALL_POLL_MS)
        }
    }

    override fun onStart() {
        super.onStart()
        Engine.listen(engineChanged)
        ShizukuAccess.listen(shizukuChanged)
        if (needsStart(Engine.wanted(this), Engine.supported(this), Engine.state)) EngineService.start(this)
        pairing.start()
        checkLock()
    }

    override fun onStop() {
        super.onStop()
        Engine.unlisten(engineChanged)
        ShizukuAccess.unlisten(shizukuChanged)
        if (windowOpen) return
        pairing.stop()
        if (!isChangingConfigurations && !handedOff) AppParts.lock.left(SystemClock.elapsedRealtime())
        // The phone may be on another network when it comes back.
        routes.forget()
    }

    override fun onResume() {
        super.onResume()
        // The camera may have been allowed on the settings page in between.
        publish()
        controller.resumed()
        ApkInstaller.resetPrompt()
        main.post(installs)
    }

    override fun onPause() {
        super.onPause()
        main.removeCallbacks(installs)
    }

    private fun newCover() = LinearLayout(this).apply {
        orientation = LinearLayout.VERTICAL
        gravity = Gravity.CENTER
        isClickable = true
        visibility = View.GONE
        val pad = (24 * resources.displayMetrics.density).toInt()
        setPadding(pad, pad, pad, pad)
        addView(TextView(context).apply {
            text = getString(R.string.lock_title)
            textSize = 22f
            gravity = Gravity.CENTER
            coverTexts += this
        })
        addView(TextView(context).apply {
            text = getString(R.string.lock_hint)
            gravity = Gravity.CENTER
            coverTexts += this
            setPadding(0, pad / 2, 0, pad)
        })
        addView(Button(context).apply {
            text = getString(R.string.lock_unlock)
            isAllCaps = false
            setOnClickListener { askUnlock() }
        })
    }

    /** Covers the screens when the lock calls for it, and asks for the phone's lock right away. */
    private fun checkLock() {
        val secure = deviceSecure
        val locked = AppParts.lock.entered(lockOn, secure, SystemClock.elapsedRealtime(), phoneStore.lockAfter.millis)
        cover.visibility = if (locked) View.VISIBLE else View.GONE
        compose.importantForAccessibility =
            if (locked) View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS else View.IMPORTANT_FOR_ACCESSIBILITY_AUTO
        // Recents snapshots the screen before the lock closes over it.
        if (lockOn && secure) window.addFlags(WindowManager.LayoutParams.FLAG_SECURE) else window.clearFlags(WindowManager.LayoutParams.FLAG_SECURE)
        if (locked && !handedOff && !windowOpen) askUnlock()
    }

    private fun askUnlock() = confirm(R.string.lock_title) {
        AppParts.lock.unlocked()
        checkLock()
    }

    /** Asks for the phone's own lock, by fingerprint too unless the person turned that off, and runs [then] once it is given. */
    private fun confirm(title: Int, then: () -> Unit) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R && !phoneStore.lockBiometrics) {
            BiometricPrompt.Builder(this)
                .setTitle(getString(title))
                .setDescription(getString(R.string.lock_hint))
                .setAllowedAuthenticators(BiometricManager.Authenticators.DEVICE_CREDENTIAL)
                .build()
                .authenticate(CancellationSignal(), mainExecutor, object : BiometricPrompt.AuthenticationCallback() {
                    override fun onAuthenticationSucceeded(result: BiometricPrompt.AuthenticationResult) = then()
                })
            return
        }
        val intent = getSystemService(KeyguardManager::class.java)
            ?.createConfirmDeviceCredentialIntent(getString(title), getString(R.string.lock_hint)) ?: return
        handedOff = true
        afterConfirm = then
        confirmLock.launch(intent)
    }

    override fun setLock(on: Boolean) {
        when {
            !on -> {
                lockOn = false
                checkLock()
            }
            deviceSecure -> confirm(R.string.lock_enable) {
                lockOn = true
                checkLock()
            }
        }
        publish()
    }

    // The bundles came from members whose keys the phone forgets with the group.
    private fun leaveGroup() {
        pairing.leave()
        pages.forgetAll()
    }

    /**
     * Asks [server] over the group for [path] and at its own address with
     * [direct], both at once: at home the own address answers first, away
     * only the group does.
     */
    private suspend fun askBoth(server: Server, path: String, direct: suspend () -> Answer): Answer {
        val relayed = lifecycleScope.async(Dispatchers.IO) { pairing.ask(server, path) }
        val own = lifecycleScope.async(Dispatchers.IO) {
            if (server.url.isEmpty()) null else direct().also { routes.heard(server.id, it.status != 0) }
        }
        return firstAnswer(listOf(relayed, own)) ?: Answer(0, "not reached")
    }

    private fun readSettings(uri: Uri) {
        lifecycleScope.launch {
            val text = withContext(Dispatchers.IO) {
                try {
                    contentResolver.openInputStream(uri)?.use { readCapped(it, SETTINGS_MAX) }?.let(::String)
                } catch (_: IOException) {
                    null
                }
            }
            val parsed = try {
                SettingsFile.parse(text ?: throw SettingsFile.Refused(SettingsFile.Why.Broken))
            } catch (e: SettingsFile.Refused) {
                finishRestore(SettingsRestore.Refused(e.why.name.lowercase()))
                return@launch
            }
            restoring = parsed
            when {
                parsed.locked -> askRestore(SettingsRestore.Password(wrong = false))
                parsed.needsWords -> askRestore(SettingsRestore.Words(null))
                else -> finishRestore(applied(parsed, emptyMap()))
            }
        }
    }

    /** All of [input], or null when it is longer than [max] bytes. */
    private fun readCapped(input: InputStream, max: Int): ByteArray? {
        val out = ByteArrayOutputStream()
        val chunk = ByteArray(8192)
        while (true) {
            val n = input.read(chunk)
            if (n < 0) return out.toByteArray()
            if (out.size() + n > max) return null
            out.write(chunk, 0, n)
        }
    }

    private fun askRestore(step: SettingsRestore) {
        restoreStep = step
        publish()
    }

    /** Shows how a restore ended, and lets go of the file. */
    private fun finishRestore(step: SettingsRestore) {
        restoring = null
        restoreStep = step
        publish()
        restoreStep = SettingsRestore.None
    }

    private fun unlockSettings(password: String) {
        val parsed = restoring ?: return
        lifecycleScope.launch {
            val secrets = try {
                withContext(Dispatchers.Default) { parsed.unlock(password.toCharArray()) }
            } catch (_: SettingsFile.WrongPassword) {
                askRestore(SettingsRestore.Password(wrong = true))
                return@launch
            } catch (_: SettingsFile.Refused) {
                finishRestore(SettingsRestore.Refused("broken"))
                return@launch
            } catch (_: OutOfMemoryError) {
                finishRestore(SettingsRestore.Refused("broken"))
                return@launch
            }
            if (parsed.needsWords) askRestore(SettingsRestore.Words(null)) else finishRestore(applied(parsed, secrets))
        }
    }

    private fun restoreFromWords(words: String) {
        val parsed = restoring ?: return
        val secret = Phrase(this).decode(words).getOrElse {
            askRestore(SettingsRestore.Words((it as Phrase.Refused).reason))
            return
        }
        finishRestore(applied(parsed, mapOf("secret" to Base64.encodeToString(secret, Base64.NO_WRAP))))
    }

    /** Puts a settings file in, with the [secrets] it was unlocked with. */
    private fun applied(parsed: SettingsFile.Parsed, secrets: Map<String, String>): SettingsRestore {
        backup.merge(parsed.backup, secrets)
        parsed.backup.phone["oled"]?.let { oled = it }
        parsed.backup.phone["quiet"]?.let { quiet = it }
        if (parsed.backup.phone["lock"] == true && deviceSecure) {
            lockOn = true
            checkLock()
        }
        phoneStore.restore(parsed.backup.launcher)
        return SettingsRestore.Done
    }

    override fun askCamera() {
        if (cameraBlocked) {
            openPhoneSettings(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", packageName, null)))
        } else {
            cameraAnswer.launch(Manifest.permission.CAMERA)
        }
    }

    private fun cameraAllowed() =
        ContextCompat.checkSelfPermission(this, Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED

    override fun switchPhone(on: Boolean) {
        if (!on) {
            EngineService.stop(this)
            return
        }
        // Android 13 and later show the service's notification only when allowed.
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            ContextCompat.checkSelfPermission(this, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            askNotifications.launch(Manifest.permission.POST_NOTIFICATIONS)
            return
        }
        EngineService.start(this)
        publish()
    }

    private fun publish() {
        val access = Access(
            supported = Engine.supported(this),
            engine = Engine.state,
            files = PhoneAccess.allFiles(),
            shizuku = when (ShizukuAccess.state(this)) {
                ShizukuState.Missing -> ShizukuLevel.None
                ShizukuState.Ready -> ShizukuLevel.On
                else -> ShizukuLevel.Off
            },
            detail = if (Engine.state == EngineState.Failed) Engine.tail(this, 4) else "",
        )
        hostState.value = HostState(
            access = access,
            servers = servers.all(),
            group = Group(
                pairing.paired,
                pairing.connected,
                pairing.waiting,
                pairing.joining?.let { members -> Joining(members.map { it.name }, pairing.joiningConnected) },
            ),
            camera = cameraAllowed(),
            lockOn = lockOn,
            lockAvailable = deviceSecure,
            oled = oled,
            quiet = quiet,
            version = version(),
            versionCode = packageInfo().longVersionCode,
            restore = restoreStep,
        )
    }

    override val state: StateFlow<HostState> get() = hostState

    override fun exportSettings(password: String?, withCredentials: Boolean) {
        val chars = password?.toCharArray()?.takeIf { it.isNotEmpty() }
        lifecycleScope.launch {
            try {
                withContext(Dispatchers.Default) {
                    val text = backup.export(phoneStore.snapshot(), chars, withCredentials, version())
                    Downloads.fromPage(this@MainActivity, SETTINGS_FILE, "application/json", Base64.encodeToString(text.toByteArray(), Base64.NO_WRAP))
                }
                toast(getString(R.string.saved, SETTINGS_FILE))
            } catch (e: IOException) {
                toast(getString(R.string.save_failed, e.message ?: e.javaClass.simpleName))
            } catch (_: OutOfMemoryError) {
                toast(getString(R.string.save_failed, "out of memory"))
            }
        }
    }

    override fun pickSettings() {
        handedOff = true
        pickSettings.launch(arrayOf("*/*"))
    }

    override fun restorePassword(password: String) = unlockSettings(password)

    override fun restoreWords(words: String) = restoreFromWords(words)

    override fun restoreCancel() {
        restoring = null
        restoreStep = SettingsRestore.None
        publish()
    }

    override fun copy(text: String) {
        getSystemService(ClipboardManager::class.java).setPrimaryClip(ClipData.newPlainText("", text))
    }

    override fun unpair(server: Server) {
        if (servers.all().size <= 1) {
            leaveGroup()
        } else {
            servers.forget(server.id)
        }
        publish()
    }

    override suspend fun tell(server: Server, path: String, body: String): Answer =
        withContext(Dispatchers.IO) { pairing.post(server, path, body) } ?: Answer(0, "not reached")

    override fun useOled(on: Boolean) {
        oled = on
        publish()
    }

    override fun useQuiet(on: Boolean) {
        quiet = on
        publish()
    }

    override fun askShizuku() = ShizukuAccess.requestPermission()

    override fun openFilesAccess() {
        if (!openPhoneSettings(PhoneAccess.allFilesIntent(this))) toast(getString(R.string.no_app))
    }

    // Some phones leave the question out and have only the list of apps.
    override fun openBattery() =
        openPhoneSettings(PhoneAccess.batteryIntent(this)) || openPhoneSettings(Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS))

    override fun lookAt(phrase: String): PhraseError? = pairing.join(phrase).also { publish() }

    override fun adopt() = pairing.adopt()

    override fun cancelJoin() {
        pairing.cancelJoin()
        publish()
    }

    override fun leave() {
        leaveGroup()
        publish()
    }

    override fun paste(): String {
        val clip = getSystemService(ClipboardManager::class.java).primaryClip
        return clip?.takeIf { it.itemCount > 0 }?.getItemAt(0)?.coerceToText(this)?.toString() ?: ""
    }

    override fun volumes(): List<PhoneVolume> {
        val manager = getSystemService(StorageManager::class.java)
        val own = Environment.getExternalStorageDirectory()
        val found = mutableListOf(PhoneVolume(Volume("handy", own), getString(R.string.ui_stor_phone_name), false))
        // Cards and sticks show up as the app's own folder on them, whose parent chain ends at the volume's root.
        getExternalFilesDirs(null).drop(1).filterNotNull().forEachIndexed { i, dir ->
            val root = File(dir.path.substringBefore("/Android/"))
            val label = manager.getStorageVolume(dir)?.getDescription(this) ?: root.name
            found += PhoneVolume(Volume("extern$i", root), label, true)
        }
        return found
    }

    override fun permissions(packageName: String): List<Permission> {
        val app = try {
            packageManager.getPackageInfo(packageName, PackageManager.GET_PERMISSIONS)
        } catch (_: PackageManager.NameNotFoundException) {
            return emptyList()
        }
        val flags = app.requestedPermissionsFlags ?: return emptyList()
        return app.requestedPermissions.orEmpty().mapIndexedNotNull { i, name ->
            val asked = try {
                packageManager.getPermissionInfo(name, 0)
            } catch (_: PackageManager.NameNotFoundException) {
                null
            }
            if (asked?.protection != PermissionInfo.PROTECTION_DANGEROUS) return@mapIndexedNotNull null
            Permission(asked.loadLabel(packageManager).toString(), flags[i] and PackageInfo.REQUESTED_PERMISSION_GRANTED != 0)
        }.distinctBy { it.name }.sortedBy { it.name.lowercase() }
    }

    override fun openWindow(server: Server) {
        windowOpen = true
        serverWindow.launch(WindowActivity.intent(this, server))
    }

    override suspend fun activity(server: Server): Answer = askBoth(server, ACTIVITY) { activityOverHttp(server) }

    override fun link(url: String) = openElsewhere(Uri.parse(url))

    private fun openPhoneSettings(intent: Intent): Boolean {
        handedOff = true
        return try {
            phoneSettings.launch(intent)
            true
        } catch (_: ActivityNotFoundException) {
            handedOff = false
            false
        }
    }

    private fun packageInfo() = packageManager.getPackageInfo(packageName, 0)

    private fun version(): String = packageInfo().versionName ?: ""

    private fun toast(text: String) = Toast.makeText(this, text, Toast.LENGTH_LONG).show()

    private fun openElsewhere(uri: Uri) {
        try {
            startActivity(Intent(Intent.ACTION_VIEW, uri))
        } catch (_: ActivityNotFoundException) {
            toast(getString(R.string.no_app))
        }
    }

    override fun paintBars(color: Int) {
        root.setBackgroundColor(color)
        cover.setBackgroundColor(color)
        val light = ColorUtils.calculateLuminance(color) > 0.5
        coverTexts.forEach { it.setTextColor(if (light) Color.BLACK else Color.WHITE) }
        WindowCompat.getInsetsController(window, root).apply {
            isAppearanceLightStatusBars = light
            isAppearanceLightNavigationBars = light
        }
    }

    private fun night() = when (phoneStore.theme) {
        Theme.Light -> false
        Theme.Dark -> true
        Theme.System -> resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK == Configuration.UI_MODE_NIGHT_YES
    }

    /** The ground until the first screen is drawn and names its own. */
    private fun ground() = when {
        !night() -> LIGHT
        oled -> OLED
        else -> DARK
    }

    companion object {
        private const val INSTALL_POLL_MS = 3000L

        /** What runs on a member, asked over the group. */
        private const val ACTIVITY = "/api/group/peer/activity"

        private const val SETTINGS_FILE = "bombvault-settings.json"

        // A settings file is a few kilobytes; a bigger one is not ours.
        private const val SETTINGS_MAX = 1 shl 20

        // The ground of BombVault's dark, light and OLED themes.
        private val DARK = Color.parseColor("#161616")
        private val LIGHT = Color.parseColor("#f4f4f4")
        private val OLED = Color.parseColor("#000000")
    }
}
