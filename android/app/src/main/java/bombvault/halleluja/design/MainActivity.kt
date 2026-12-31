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
import android.provider.DocumentsContract
import android.provider.OpenableColumns
import android.provider.Settings
import android.util.Base64
import android.view.View
import android.view.WindowManager
import android.view.inspector.WindowInspector
import android.webkit.WebView
import android.widget.FrameLayout
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.ContextCompat
import androidx.core.content.edit
import androidx.core.graphics.ColorUtils
import androidx.core.view.ViewCompat
import androidx.core.view.ViewGroupCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsAnimationCompat
import androidx.core.view.WindowInsetsCompat
import androidx.compose.ui.platform.ComposeView
import androidx.compose.ui.platform.ViewCompositionStrategy
import androidx.lifecycle.lifecycleScope
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.LoopbackTransport
import bombvault.halleluja.design.model.MakerPage
import bombvault.halleluja.design.model.NoticeBlock
import bombvault.halleluja.design.model.NoticeKind
import bombvault.halleluja.design.model.PhoneRecord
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
import bombvault.halleluja.design.ui.LockLayer
import bombvault.halleluja.design.ui.Permission
import bombvault.halleluja.design.ui.PhoneVolume
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import android.os.Environment
import android.os.storage.StorageManager
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.IOException
import java.io.InputStream
import java.time.Instant
import java.time.LocalDate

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
    private lateinit var keeper: PlanKeeper

    private val phoneStore by lazy { PhoneStore(PrefsValues(getSharedPreferences("phone", MODE_PRIVATE))) }

    private val noticeSwitches by lazy { Notices(this).switches }

    /** The app's sheets and lists that wait for the lock to open. */
    private val hidden = mutableListOf<View>()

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

    private val reportPlace = registerForActivityResult(ActivityResultContracts.CreateDocument("application/zip")) { uri ->
        handedOff = false
        if (uri != null) writeReport(uri)
    }

    override val importing by lazy { importModel(this, ::putIn) }

    override val copies by lazy { SettingsCopies.of(this) }

    private val pickCopyFolder = registerForActivityResult(ActivityResultContracts.OpenDocumentTree()) { uri ->
        handedOff = false
        if (uri != null) {
            contentResolver.takePersistableUriPermission(uri, Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION)
            lifecycleScope.launch(Dispatchers.IO) { copies.setFolder(uri.toString(), TreeShelf.label(uri)) }
        }
    }

    /** Set once Android stops asking for the camera, so the next tap opens its settings page instead. */
    private var cameraBlocked = false

    /** Android's own pages for all-files access and battery optimisation, which return to the app when closed. */
    private val phoneSettings = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        handedOff = false
        publish()
        answer?.complete(Unit)
    }

    private val askNotifications = registerForActivityResult(ActivityResultContracts.RequestPermission()) {
        // The engine runs without its notification showing, so a refusal does not stop it.
        EngineService.start(this)
        publish()
    }

    /** Whether the person has refused notifications once, after which Android asks a last time. */
    private var noticesRefused = false

    private val noticeAnswer = registerForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        // Android refuses without asking after a second no, and then only its settings page helps.
        if (!granted && !noticesRefused && !shouldShowRequestPermissionRationale(Manifest.permission.POST_NOTIFICATIONS)) {
            openPhoneSettings(PhoneAccess.noticesIntent(this))
        }
        publish()
    }

    private val cameraAnswer = registerForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        // After a second refusal Android answers without asking.
        cameraBlocked = !granted && !shouldShowRequestPermissionRationale(Manifest.permission.CAMERA)
        publish()
    }

    /** Waits for the page or question of Android that is open. */
    private var answer: CompletableDeferred<Unit>? = null
    private val oneQuestion = Mutex()

    private suspend fun answered(ask: () -> Unit) = oneQuestion.withLock {
        val waiting = CompletableDeferred<Unit>()
        answer = waiting
        ask()
        waiting.await()
        publish()
    }

    private val recordAnswer = registerForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { answer?.complete(Unit) }

    private val smsAnswer = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        handedOff = false
        answer?.complete(Unit)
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
        SmsRole.tidy(this)
        servers = Servers(this)
        servers.letGoOfAddresses()
        pairing = Pairing(this, servers) { runOnUiThread(::publish) }
        keeper = PlanKeeper(applicationContext, servers)
        AppParts.servers = servers
        AppParts.pairing = pairing
        AppParts.routes = routes
        pages = RelayPages(pairing, servers, cacheDir, needsOlderStyles(WebView.getCurrentWebViewPackage()?.versionName))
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
        val screen = FrameLayout(this)
        screen.addView(root)
        screen.addView(LockLayer(this, controller, ::unlock) { moveTaskToBack(true) })
        // Up to Android 10 the insets that the root uses up would not reach the lock screen beside it.
        ViewGroupCompat.installCompatInsetsDispatch(screen)
        setContentView(screen)
        WindowCompat.setDecorFitsSystemWindows(window, false)
        // The bars take the screen's colour, with icons chosen to read on it, so
        // Android's own scrim over the button bar would only grey it.
        window.isNavigationBarContrastEnforced = false
        ViewCompat.setOnApplyWindowInsetsListener(root) { v, insets ->
            val bars = insets.getInsets(
                WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout() or WindowInsetsCompat.Type.ime(),
            )
            v.setPadding(bars.left, bars.top, bars.right, bars.bottom)
            hostState.update { it.copy(typing = insets.isVisible(WindowInsetsCompat.Type.ime())) }
            WindowInsetsCompat.CONSUMED
        }
        // The animation of the keyboard would hand Compose the insets that the padding already covers.
        ViewCompat.setWindowInsetsAnimationCallback(
            root,
            object : WindowInsetsAnimationCompat.Callback(DISPATCH_MODE_STOP) {
                override fun onProgress(insets: WindowInsetsCompat, running: List<WindowInsetsAnimationCompat>) = insets
            },
        )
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
        // Without the engine nothing else catches up on a copy missed while the phone was off.
        lifecycleScope.launch(Dispatchers.IO) { copies.runIfDue() }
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

    override fun onDestroy() {
        // Whatever waited for the messages goes with the screens.
        SmsRole.end(this)
        super.onDestroy()
    }

    /** Covers the screens when the lock calls for it, and asks for the phone's lock right away. */
    private fun checkLock() {
        val secure = deviceSecure
        val locked = AppParts.lock.entered(lockOn, secure, SystemClock.elapsedRealtime(), phoneStore.lockAfter.millis)
        hostState.update { it.copy(lock = AppParts.lock.state) }
        showScreens(!locked)
        // Recents snapshots the screen before the lock closes over it.
        if (lockOn && secure) window.addFlags(WindowManager.LayoutParams.FLAG_SECURE) else window.clearFlags(WindowManager.LayoutParams.FLAG_SECURE)
        if (locked && !handedOff && !windowOpen) askUnlock()
    }

    /**
     * Takes the screens away until the lock opens, before the lock screen has drawn itself. Sheets and lists are windows of their own, which would
     * stand over it.
     */
    private fun showScreens(shown: Boolean) {
        compose.visibility = if (shown) View.VISIBLE else View.INVISIBLE
        if (shown) {
            hidden.forEach { it.visibility = View.VISIBLE }
            hidden.clear()
        } else {
            hidden += WindowInspector.getGlobalWindowViews().filter { it !== window.decorView && it.visibility == View.VISIBLE }
            hidden.forEach { it.visibility = View.INVISIBLE }
        }
    }

    /** Asks again, or lets the person in when the phone has lost its screen lock in the meantime. */
    private fun unlock() = if (deviceSecure) askUnlock() else checkLock()

    private fun askUnlock() = confirm(R.string.lock_title) {
        AppParts.lock.unlocked()
        checkLock()
    }

    /** Asks for the phone's own lock, by fingerprint too unless the person turned that off, and runs [then] once it is given. */
    private fun confirm(title: Int, then: () -> Unit) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            val code = BiometricManager.Authenticators.DEVICE_CREDENTIAL
            BiometricPrompt.Builder(this)
                .setTitle(getString(title))
                .setDescription(getString(R.string.lock_hint))
                .setAllowedAuthenticators(if (phoneStore.lockBiometrics) code or BiometricManager.Authenticators.BIOMETRIC_WEAK else code)
                .build()
                .authenticate(CancellationSignal(), mainExecutor, object : BiometricPrompt.AuthenticationCallback() {
                    override fun onAuthenticationSucceeded(result: BiometricPrompt.AuthenticationResult) = then()

                    override fun onAuthenticationFailed() {
                        AppParts.lock.refused()
                        hostState.update { it.copy(lock = AppParts.lock.state) }
                    }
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
        keeper.agreed.forgetAll()
        phoneStore.dropAsked()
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
            val (text, name) = withContext(Dispatchers.IO) {
                val text = try {
                    contentResolver.openInputStream(uri)?.use { readCapped(it, SETTINGS_MAX) }?.let(::String)
                } catch (_: IOException) {
                    null
                }
                text to nameOf(uri)
            }
            importing.open(text, name)
        }
    }

    /** What the file picker calls the file at [uri], or nothing when its app does not say. */
    private fun nameOf(uri: Uri): String =
        contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)
            ?.use { if (it.moveToFirst()) it.getString(0) else null }.orEmpty()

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

    /** Puts a settings file in, with the [secrets] it was unlocked with. */
    private fun putIn(file: SettingsBackup, secrets: Map<String, String>) {
        backup.merge(file, secrets)
        file.phone["oled"]?.let { oled = it }
        file.phone["quiet"]?.let { quiet = it }
        if (file.phone["lock"] == true && deviceSecure) {
            lockOn = true
            checkLock()
        }
        phoneStore.restore(file.launcher)
        publish()
    }

    override fun askCamera() {
        if (cameraBlocked) {
            openAppDetails()
        } else {
            cameraAnswer.launch(Manifest.permission.CAMERA)
        }
    }

    private fun cameraAllowed() =
        ContextCompat.checkSelfPermission(this, Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED

    private fun allowedRecords(): Set<PhoneRecord> = PhoneRecord.entries.filter { missingFor(it).isEmpty() }.toSet()

    override suspend fun askRecords(records: Set<PhoneRecord>): Set<PhoneRecord> {
        // Android refuses without asking after a second no, and then only its settings page helps.
        val (blocked, open) = (records - allowedRecords()).partition { it in phoneStore.refused && it.permissions.none(::shouldShowRequestPermissionRationale) }
        if (open.isNotEmpty()) answered { recordAnswer.launch(open.flatMap { it.permissions }.toTypedArray()) }
        if (blocked.isNotEmpty()) answered { if (!openAppDetails()) answer?.complete(Unit) }
        return records intersect allowedRecords()
    }

    override suspend fun askForSms(): Boolean {
        if (ShizukuAccess.state(this) == ShizukuState.Ready) return askRecords(setOf(PhoneRecord.Messages)).isNotEmpty()
        val question = SmsRole.request(this) ?: return false
        askSms(question)
        if (!SmsRole.held(this)) SmsRole.end(this)
        return SmsRole.held(this)
    }

    override suspend fun leaveSms() {
        if (!SmsRole.held(this)) return
        SmsRole.handBack(this)?.let { askSms(it) }
        SmsRole.end(this)
        withTimeoutOrNull(SMS_LEAVE_MS) { while (SmsRole.held(this@MainActivity)) delay(200) }
        publish()
    }

    private suspend fun askSms(question: Intent) = answered {
        handedOff = true
        try {
            smsAnswer.launch(question)
        } catch (_: ActivityNotFoundException) {
            handedOff = false
            answer?.complete(Unit)
        }
    }

    // Android 13 and later show notifications only when the person allowed them.
    private fun noticesNeedAsking() = Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
        ContextCompat.checkSelfPermission(this, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED

    override fun switchPhone(on: Boolean) {
        if (!on) {
            EngineService.stop(this)
            return
        }
        if (noticesNeedAsking()) {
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
            shizuku = ShizukuAccess.state(this),
            shizukuApps = ShizukuAccess.apps(this),
            detail = if (Engine.state == EngineState.Failed) Engine.tail(this, 4) else "",
        )
        val standsIn = SmsRole.held(this)
        hostState.value = HostState(
            access = access,
            servers = servers.all(),
            planners = servers.all().filter { s -> s.member?.let(keeper.agreed::mayChange) == true }.associate { it.id to keeper.agreed.note(it.member!!) },
            group = Group(
                pairing.paired,
                pairing.connected,
                pairing.waiting,
                pairing.joining?.let { members -> Joining(members.map { it.name }, pairing.joiningConnected) },
            ),
            camera = cameraAllowed(),
            // An SMS app may read more than the person allowed, for as long as it is one.
            records = if (standsIn) hostState.value.records else allowedRecords(),
            smsApp = SmsRole.app(this)?.let(::nameOf).orEmpty(),
            standsIn = standsIn,
            lock = AppParts.lock.state,
            lockOn = lockOn,
            lockAvailable = deviceSecure,
            oled = oled,
            quiet = quiet,
            notices = NoticeKind.entries.filter(noticeSwitches::isOn).toSet(),
            typing = hostState.value.typing,
            version = version(),
            versionCode = packageInfo().longVersionCode,
        )
    }

    private fun nameOf(app: String): String = try {
        packageManager.getApplicationInfo(app, 0).loadLabel(packageManager).toString()
    } catch (_: PackageManager.NameNotFoundException) {
        ""
    }

    override val state: StateFlow<HostState> get() = hostState

    override fun exportSettings(password: String) {
        lifecycleScope.launch {
            try {
                withContext(Dispatchers.Default) {
                    val text = copies.export(password)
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

    override fun pickCopyFolder() {
        handedOff = true
        pickCopyFolder.launch(null)
    }

    override fun pickSettings() {
        handedOff = true
        pickSettings.launch(arrayOf("*/*"))
    }

    override fun copy(text: String) {
        getSystemService(ClipboardManager::class.java).setPrimaryClip(ClipData.newPlainText("", text))
    }

    override fun saveReport() {
        handedOff = true
        reportPlace.launch(BugReport.name(LocalDate.now()))
    }

    private fun writeReport(uri: Uri) {
        lifecycleScope.launch {
            try {
                withContext(Dispatchers.IO) {
                    val zip = BugReport.zip(reportFacts(), Instant.now())
                    (contentResolver.openOutputStream(uri, "wt") ?: throw IOException("the folder refused the file")).use { it.write(zip) }
                }
                controller.say(R.string.ui_report_saved)
            } catch (e: IOException) {
                // The picker made the file already, and an empty one would pass for the report.
                withContext(Dispatchers.IO) { runCatching { DocumentsContract.deleteDocument(contentResolver, uri) } }
                toast(getString(R.string.save_failed, e.message ?: e.javaClass.simpleName))
            }
        }
    }

    private fun reportFacts(): BugReport.Facts {
        val state = hostState.value
        val look = phoneStore.look
        return BugReport.Facts(
            version = state.version,
            versionCode = state.versionCode,
            android = Build.VERSION.RELEASE,
            sdk = Build.VERSION.SDK_INT,
            device = "${Build.MANUFACTURER} ${Build.MODEL}",
            abis = Build.SUPPORTED_ABIS.toList(),
            language = resources.configuration.locales[0].language,
            look = "theme=${phoneStore.theme.name.lowercase()} accent=${look.accent.ifEmpty { "system" }} rainbow=${if (look.rainbow) "on" else "off"}",
            state = mapOf(
                "engine" to state.access.engine.name,
                "engineSupported" to state.access.supported,
                "allFiles" to state.access.files,
                "shizuku" to state.access.shizuku.name,
                "battery" to PhoneAccess.battery(this),
                "camera" to state.camera,
                "paired" to state.group.paired,
                "connected" to state.group.connected,
                "waiting" to state.group.waiting,
                "lockOn" to state.lockOn,
                "lockAvailable" to state.lockAvailable,
            ),
            prefs = listOf("phone", "look", "engine", "tile", "copies", "servers").associateWith { getSharedPreferences(it, MODE_PRIVATE).all },
            log = BugReport.readLog(Engine.log(this)),
            previousLog = BugReport.readLog(Engine.previousLog(this)),
        )
    }

    override fun unpair(server: Server) {
        if (servers.all().size <= 1) {
            leaveGroup()
        } else {
            letPlan(server, false)
            servers.forget(server.id)
        }
        publish()
    }

    override suspend fun tell(server: Server, path: String, body: String): Answer =
        withContext(Dispatchers.IO) { pairing.post(server, path, body) } ?: Answer(0, "not reached")

    override suspend fun ask(server: Server, path: String): Answer =
        withContext(Dispatchers.IO) { pairing.ask(server, path) } ?: Answer(0, "not reached")

    override fun letPlan(server: Server, on: Boolean) {
        val member = server.member ?: return
        if (on) {
            keeper.agreed.agree(member)
        } else {
            keeper.agreed.withdraw(member)
            phoneStore.dropAsked()
        }
        publish()
        lifecycleScope.launch { visitPlan(server) }
    }

    override suspend fun visitPlan(server: Server) {
        withContext(Dispatchers.IO) { keeper.visit(server, pairing) }
        publish()
    }

    override fun useOled(on: Boolean) {
        oled = on
        publish()
    }

    override fun useQuiet(on: Boolean) {
        quiet = on
        publish()
    }

    override fun useNotice(kind: NoticeKind, on: Boolean) {
        when (noticeSwitches.switch(kind, on)) {
            NoticeBlock.App -> allowNotices()
            NoticeBlock.Channel -> openPhoneSettings(PhoneAccess.channelIntent(this, kind.channel))
            null -> {}
        }
        publish()
    }

    private fun allowNotices() {
        if (noticesNeedAsking()) {
            noticesRefused = shouldShowRequestPermissionRationale(Manifest.permission.POST_NOTIFICATIONS)
            noticeAnswer.launch(Manifest.permission.POST_NOTIFICATIONS)
        } else {
            openPhoneSettings(PhoneAccess.noticesIntent(this))
        }
    }

    override fun askShizuku() = ShizukuAccess.connect(this)

    override fun openShizuku(edition: ShizukuEdition) = ShizukuAccess.open(this, edition)

    override fun openFilesAccess() {
        if (!openPhoneSettings(PhoneAccess.allFilesIntent(this))) toast(getString(R.string.no_app))
    }

    // Some phones leave the question out and have only the list of apps.
    override fun openBattery() =
        openPhoneSettings(PhoneAccess.batteryIntent(this)) || openPhoneSettings(Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS))

    override fun openMakerPage(page: MakerPage) = openPhoneSettings(Intent().setClassName(page.app, page.activity))

    override fun openAppDetails() =
        openPhoneSettings(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", packageName, null)))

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
        } catch (_: SecurityException) {
            // Some makers keep their pages for their own apps.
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
        val light = ColorUtils.calculateLuminance(color) > 0.5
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

        /** How long Android may take to give the messages back to their app. */
        private const val SMS_LEAVE_MS = 15_000L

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
