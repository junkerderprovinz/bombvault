package bombvault.halleluja.design

import android.Manifest
import android.annotation.SuppressLint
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
import android.net.http.SslError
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
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.PermissionRequest
import android.webkit.RenderProcessGoneDetail
import android.webkit.SslErrorHandler
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Button
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.OnBackPressedCallback
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.ContextCompat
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
import bombvault.halleluja.design.ui.RootLevel
import bombvault.halleluja.design.ui.SettingsRestore
import bombvault.halleluja.design.ui.ShizukuLevel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import androidx.webkit.JavaScriptReplyProxy
import androidx.webkit.ScriptHandler
import androidx.webkit.WebViewAssetLoader
import androidx.webkit.WebViewCompat
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject
import android.os.Environment
import android.os.storage.StorageManager
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.IOException
import java.io.InputStream
import java.util.Locale
import javax.net.ssl.SSLException

/**
 * The app's one screen. The Compose screens are the app; the WebView behind
 * them shows a server's own interface in the remote window, and the launcher
 * page for the few cases the Compose screens do not cover yet.
 */
class MainActivity : ComponentActivity(), Host {
    private lateinit var root: FrameLayout
    private lateinit var compose: ComposeView
    private val hostState = MutableStateFlow(HostState())
    private lateinit var web: WebView
    private lateinit var servers: Servers
    private lateinit var loader: WebViewAssetLoader
    private lateinit var pages: RelayPages

    private val screen = Screen()
    private val routes = Routes()

    /** The server on screen or on its way, null while the launcher is. */
    private val current: Server? get() = screen.current

    /** Why the last server did not open, shown once by the launcher. */
    private var problem: JSONObject? = null

    private var launcher: JavaScriptReplyProxy? = null
    private var forgetHistory = false
    private var chooser: ValueCallback<Array<Uri>>? = null

    private lateinit var pairing: Pairing

    private val phoneStore by lazy { PhoneStore(PrefsValues(getSharedPreferences("phone", MODE_PRIVATE))) }

    /** The key a member answered with in place of the one pinned for it, until the person decides. */
    private var changedKey: ByteArray? = null

    /** Why the last pairing code was refused, shown once by the launcher. */
    private var pairError: JSONObject? = null

    /** Covers the page while the phone's lock has not been given. */
    private lateinit var cover: LinearLayout

    /** Set while another screen is in front on the app's own errand, so leaving for it is no return trip. */
    private var handedOff = false

    private var afterConfirm: (() -> Unit)? = null

    /** Set while the root manager may be asking the person. */
    private var askingRoot = false

    private val confirmLock = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
        handedOff = false
        if (result.resultCode == RESULT_OK) afterConfirm?.invoke()
        afterConfirm = null
    }

    private val pickFiles = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
        handedOff = false
        chooser?.onReceiveValue(WebChromeClient.FileChooserParams.parseResult(result.resultCode, result.data))
        chooser = null
    }

    private val pickSettings = registerForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        handedOff = false
        if (uri != null) readSettings(uri)
    }

    /** The settings file picked and waiting for its password or the twelve words. */
    private var restoring: SettingsFile.Parsed? = null

    /** The step of a restore the launcher shows: password, words, or what came of it. */
    private var restoreStep: JSONObject? = null

    /** Set once Android stops asking for the camera, so the next tap opens its settings page instead. */
    private var cameraBlocked = false

    /** Android's own pages for all-files access and battery optimisation, which return to the app when closed. */
    private val phoneSettings = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        handedOff = false
        pushState()
    }

    private val askNotifications = registerForActivityResult(ActivityResultContracts.RequestPermission()) {
        // The engine runs without its notification showing, so a refusal does not stop it.
        EngineService.start(this)
        pushState()
    }

    /** Tells the launcher the engine changed, and takes the phone's own page off the screen when the engine goes. */
    private val engineChanged: () -> Unit = {
        runOnUiThread {
            if (Engine.state != EngineState.Running && current?.id == Servers.PHONE) showLauncher() else pushState()
        }
    }

    private val shizukuChanged: () -> Unit = { runOnUiThread { pushState() } }

    private val askCamera = registerForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        // After a second refusal Android answers without asking.
        cameraBlocked = !granted && !shouldShowRequestPermissionRationale(Manifest.permission.CAMERA)
        pushState()
    }

    private val pageScript by lazy { assets.open("page.js").bufferedReader().use { it.readText() } }

    /** page.js as the WebView runs it before every page, with the screen's look in front. */
    private var startScript: ScriptHandler? = null

    /** The look the pages were last given, to tell a change from none. */
    private var told: String? = null

    /** The server page on screen that asked to hear of the screen's look. */
    private var serverPage: JavaScriptReplyProxy? = null

    private val look by lazy { getSharedPreferences("look", MODE_PRIVATE) }

    /** True black for the dark theme, a matter of this phone's screen rather than of a server. */
    private var oled: Boolean
        get() = look.getBoolean("oled", false)
        set(on) = look.edit().putBoolean("oled", on).apply()

    /** Quiet notifications, which hide success notices on every server alike. */
    private var quiet: Boolean
        get() = look.getBoolean("quiet", false)
        set(on) = look.edit().putBoolean("quiet", on).apply()

    /** The lock in the app's settings, off until the person asks for it. */
    private var lockOn: Boolean
        get() = look.getBoolean("lock", false)
        set(on) = look.edit().putBoolean("lock", on).apply()

    private val backup by lazy { Backup(servers, pairing, look) }

    private fun deviceSecure() = getSystemService(KeyguardManager::class.java)?.isDeviceSecure ?: false

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        servers = Servers(this)
        servers.letGoOfAddresses()
        pairing = Pairing(this, servers) { runOnUiThread(::pushState) }
        AppParts.servers = servers
        AppParts.pairing = pairing
        AppParts.routes = routes
        pages = RelayPages(
            pairing,
            servers,
            cacheDir,
            onLost = { server -> runOnUiThread { if (current?.id == server.id) fail(server, "unreachable", relay = true) } },
            onKeyChanged = { server, key ->
                runOnUiThread {
                    if (current?.id == server.id) {
                        changedKey = key
                        fail(server, "keyChanged", fingerprint = Proof.fingerprint(key))
                    }
                }
            },
        )
        AppParts.pages = pages
        loader = WebViewAssetLoader.Builder()
            .addPathHandler("/", LauncherAssets(WebViewAssetLoader.AssetsPathHandler(this)))
            .build()

        web = newWebView()
        root = FrameLayout(this)
        root.addView(
            LinearLayout(this).apply {
                orientation = LinearLayout.VERTICAL
                addView(web, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 0, 1f))
            },
        )
        compose = ComposeView(this).apply {
            setViewCompositionStrategy(ViewCompositionStrategy.DisposeOnViewTreeLifecycleDestroyed)
            val controller = AppController(
                this@MainActivity,
                this@MainActivity,
                phoneStore,
                EngineApi(LoopbackTransport()),
                lifecycleScope,
            )
            setContent { AppRoot(controller) }
        }
        root.addView(compose, FrameLayout.LayoutParams(FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT))
        cover = newCover()
        root.addView(cover, FrameLayout.LayoutParams(FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT))
        setContentView(root)
        WindowCompat.setDecorFitsSystemWindows(window, false)
        // The bars take the page's colour, with icons chosen to read on it, so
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

        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                when {
                    // Back while another server is on its way stays with the page on screen.
                    screen.cancel() -> Unit
                    web.canGoBack() -> web.goBack()
                    current != null -> showLauncher()
                    else -> finish()
                }
            }
        })

        val restored = savedInstanceState?.let { web.restoreState(it) } != null
        if (restored) {
            pages.shown = web.url?.let { relayMember(Uri.parse(it).host) }
            screen.shows(web.url?.let { servers.forOrigin(originOf(it)) })
        } else {
            showLauncher()
        }
    }

    @SuppressLint("SetJavaScriptEnabled")
    private fun newWebView() = WebView(this).apply {
        settings.javaScriptEnabled = true
        settings.domStorageEnabled = true
        settings.allowFileAccess = false
        settings.allowContentAccess = false
        // The scanner's camera picture plays without a tap.
        settings.mediaPlaybackRequiresUserGesture = false
        webViewClient = Client()
        webChromeClient = Chrome()
        setDownloadListener { url, _, disposition, mime, _ -> download(url, disposition, mime) }
        // On the launcher a long press is a slow tap; a server's own page keeps
        // the browser's menu for its links and text.
        setOnLongClickListener { current == null }

        // Registered for every origin because the list of servers changes while
        // a page is open; onMessage decides who may ask for what.
        WebViewCompat.addWebMessageListener(this, "bombvaultApp", setOf("*")) { _, message, origin, isMainFrame, reply ->
            if (isMainFrame) onMessage(JSONObject(message.data ?: "{}"), origin.toString().trimEnd('/'), reply)
        }
        startScript = runAtStart(this)
    }

    /**
     * Registers page.js on [view] behind window.bombvaultDevice, so every page,
     * the launcher and each server's alike, paints the screen's look in its
     * first frame. It reaches the next page that loads.
     */
    private fun runAtStart(view: WebView): ScriptHandler {
        told = device().toString()
        return WebViewCompat.addDocumentStartJavaScript(view, "window.bombvaultDevice = $told;\n$pageScript", setOf("*"))
    }

    /**
     * What belongs to this phone's screen rather than to a server: OLED, quiet
     * notifications, and from Android 12 Material You's primary as Material 3 takes it for the
     * light and the dark theme. Below 12 there is no palette to read, and the
     * pages offer no colour of the system's.
     */
    private fun device(): JSONObject {
        val d = JSONObject().put("oled", oled).put("quiet", quiet)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            d.put(
                "accent",
                JSONObject()
                    .put("light", hex(getColor(android.R.color.system_accent1_600)))
                    .put("dark", hex(getColor(android.R.color.system_accent1_200))),
            )
        }
        return d
    }

    private fun deviceMessage() = device().put("op", "device").toString()

    /** Hands a changed look to the pages still to load, and to the launcher and the server page on screen. */
    private fun tellDevice() {
        if (device().toString() == told) return
        startScript?.remove()
        startScript = runAtStart(web)
        launcher?.postMessage(deviceMessage())
        serverPage?.postMessage(deviceMessage())
    }

    /** Puts a fresh WebView in the place of [gone], whose renderer is gone and which cannot be used again. */
    private fun replaceWeb(gone: WebView) {
        val column = gone.parent as ViewGroup
        val at = column.indexOfChild(gone)
        column.removeView(gone)
        gone.destroy()
        web = newWebView()
        column.addView(web, at, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 0, 1f))
        launcher = null
        serverPage = null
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

    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        web.saveState(outState)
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
        pairing.stop()
        if (!isChangingConfigurations && !handedOff) lock.left(SystemClock.elapsedRealtime())
        // The phone may be on another network when it comes back.
        routes.forget()
    }

    // A new wallpaper brings a new palette, which can arrive while the app is
    // in front.
    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        tellDevice()
    }

    override fun onResume() {
        super.onResume()
        // The camera may have been allowed on the settings page in between,
        // and the palette changed with the wallpaper.
        pushState()
        tellDevice()
        ApkInstaller.resetPrompt()
        main.post(installs)
    }

    override fun onPause() {
        super.onPause()
        main.removeCallbacks(installs)
        CookieManager.getInstance().flush()
    }

    private fun newCover() = LinearLayout(this).apply {
        orientation = LinearLayout.VERTICAL
        gravity = Gravity.CENTER
        setBackgroundColor(ground())
        isClickable = true
        visibility = View.GONE
        val ink = if (night()) Color.WHITE else Color.BLACK
        val pad = (24 * resources.displayMetrics.density).toInt()
        setPadding(pad, pad, pad, pad)
        addView(TextView(context).apply {
            text = getString(R.string.lock_title)
            textSize = 22f
            gravity = Gravity.CENTER
            setTextColor(ink)
        })
        addView(TextView(context).apply {
            text = getString(R.string.lock_hint)
            gravity = Gravity.CENTER
            setTextColor(ink)
            setPadding(0, pad / 2, 0, pad)
        })
        addView(Button(context).apply {
            text = getString(R.string.lock_unlock)
            isAllCaps = false
            setOnClickListener { askUnlock() }
        })
    }

    /** Covers the page when the lock calls for it, and asks for the phone's lock right away. */
    private fun checkLock() {
        val secure = deviceSecure()
        val locked = lock.entered(lockOn, secure, SystemClock.elapsedRealtime(), phoneStore.lockAfter.millis)
        cover.visibility = if (locked) View.VISIBLE else View.GONE
        web.importantForAccessibility =
            if (locked) View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS else View.IMPORTANT_FOR_ACCESSIBILITY_AUTO
        // Recents snapshots the page before the lock closes over it.
        if (lockOn && secure) window.addFlags(WindowManager.LayoutParams.FLAG_SECURE) else window.clearFlags(WindowManager.LayoutParams.FLAG_SECURE)
        if (locked && !handedOff) askUnlock()
    }

    private fun askUnlock() = confirm(R.string.lock_title) {
        lock.unlocked()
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
            deviceSecure() -> confirm(R.string.lock_enable) {
                lockOn = true
                checkLock()
            }
        }
        pushState()
    }

    /** Looks at the group of a scanned or typed code, or tells the launcher why not. */
    private fun join(code: String) {
        pairError = when (val refused = pairing.join(code)) {
            null -> null
            is PhraseError.WordCount -> JSONObject().put("reason", "count").put("count", refused.count)
            is PhraseError.UnknownWord -> JSONObject().put("reason", "word").put("word", refused.word).put("position", refused.position)
            PhraseError.Checksum -> JSONObject().put("reason", "checksum")
        }
        pushState()
        pairError = null
    }

    // The bundles came from members whose keys the phone forgets with the group.
    private fun leaveGroup() {
        pairing.leave()
        pages.forgetAll()
    }

    private fun showLauncher() {
        screen.launcher()
        syncCompose()
        forgetHistory = true
        web.loadUrl(LAUNCHER_URL)
    }

    /**
     * Opens [server] at its own address when it answers there, and a server
     * of the group through the relay when it does not. At home the own
     * address wins: it is faster and reaches the sign-in and the downloads.
     */
    private fun open(server: Server) {
        screen.open(server)
        syncCompose()
        problem = null
        lifecycleScope.launch {
            val member = server.member
            val known = routes.direct(server.id)
            val tryDirect = server.url.isNotEmpty() && known != false
            // A server from the group signs the phone in itself, so its page
            // opens without the password. The session comes over the group,
            // and is asked for while the way in is still being looked for.
            val session = if (member != null && tryDirect) async(Dispatchers.IO) { pairing.session(server) } else null
            val way = if (member == null) {
                Way.Direct
            } else {
                val direct = if (tryDirect) async(Dispatchers.IO) { answers(server).also { routes.heard(server.id, it) } } else null
                val relay = async(Dispatchers.IO) { pairing.reaches(member) }
                pickWay(direct, relay, if (known == true) Long.MAX_VALUE else HEAD_START_MS).also { relay.cancel() }
            }
            if (way == Way.Direct) {
                val cookie = session?.await()
                if (cookie != null) {
                    CookieManager.getInstance().setCookie(server.url, cookie)
                    CookieManager.getInstance().flush()
                }
                if (screen.opens(server)) web.loadUrl(server.url)
                return@launch
            }
            session?.cancel()
            if (!screen.opens(server)) return@launch
            if (way == Way.None) {
                fail(server, "unreachable", relay = true)
                return@launch
            }
            pages.shown = member
            web.loadUrl(relayOrigin(member!!) + "/")
        }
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

    private fun onMessage(msg: JSONObject, origin: String, reply: JavaScriptReplyProxy) {
        if (origin == LAUNCHER_ORIGIN) {
            launcher = reply
            fromLauncher(msg)
            return
        }
        val server = servers.forOrigin(origin) ?: return
        when (msg.optString("op")) {
            "body" -> if (relayMember(Uri.parse(origin).host) != null) pages.body(msg.getString("ticket"), msg.getString("data"))
            "file" -> saveFile(msg.getString("name"), msg.optString("type").ifEmpty { null }, msg.getString("data"))
            "bars" -> parseColor(msg.optString("color"))?.let { if (server.id == current?.id) paintBars(it) }
            "device" -> if (server.id == current?.id) {
                serverPage = reply
                reply.postMessage(deviceMessage())
            }
            "oled" -> if (server.id == current?.id) applyOled(msg.optBoolean("on"))
            "quiet" -> if (server.id == current?.id) applyQuiet(msg.optBoolean("on"))
            // Leaves the way Back from a server's first page does, so its history goes with it.
            "home" -> if (server.id == current?.id) showLauncher()
        }
    }

    private fun fromLauncher(msg: JSONObject) {
        when (msg.optString("op")) {
            "state" -> pushState()
            // The launcher's look can differ from the phone's dark or light.
            "bars" -> parseColor(msg.optString("color"))?.let { if (current == null) paintBars(it) }
            "device" -> launcher?.postMessage(deviceMessage())
            "oled" -> applyOled(msg.optBoolean("on"))
            "quiet" -> applyQuiet(msg.optBoolean("on"))
            "open" -> servers.get(msg.getString("id"))?.takeIf { it.opens }?.let(::open)
            "phone" -> switchPhone(msg.optBoolean("on"))
            "phoneRoot" -> switchRoot(msg.optBoolean("on"))
            "phoneShizuku" -> ShizukuAccess.requestPermission()
            "phoneFiles" -> openPhoneSettings(PhoneAccess.allFilesIntent(this))
            "phoneBattery" -> openPhoneSettings(
                if (PhoneAccess.battery(this)) Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS)
                else PhoneAccess.batteryIntent(this),
            )
            "trust" -> {
                servers.trust(msg.getString("id"), msg.getString("fingerprint"))
                // The WebView remembers the refusal for the host otherwise.
                web.clearSslPreferences()
                servers.get(msg.getString("id"))?.let(::open)
            }
            "trustKey" -> {
                val server = servers.get(msg.getString("id")) ?: return
                val key = changedKey ?: return
                if (server.member != null && Proof.fingerprint(key) == msg.getString("fingerprint")) {
                    pairing.trustKey(server.member, key)
                    pages.forget(server.member)
                    changedKey = null
                    open(server)
                }
            }
            "dismiss" -> {
                problem = null
                changedKey = null
                pushState()
            }
            "dismissAddressGone" -> {
                servers.dismissAddressGone()
                pushState()
            }
            "activity", "look" -> {
                val op = msg.getString("op")
                val server = servers.get(msg.getString("id")) ?: return
                val ticket = msg.getInt("ticket")
                lifecycleScope.launch {
                    val answer = if (op == "activity") {
                        askBoth(server, ACTIVITY) { activityOverHttp(server) }
                    } else {
                        askBoth(server, "/api/group/peer/display-prefs") { get(server, "/api/display-prefs") }
                    }
                    launcher?.postMessage(
                        JSONObject().put("op", op).put("ticket", ticket).put("status", answer.status).put("body", answer.body).toString(),
                    )
                }
            }
            "exportSettings" -> writeSettings(msg.optString("password"), true, msg.optJSONObject("launcher"))
            "restoreSettings" -> {
                handedOff = true
                pickSettings.launch(arrayOf("*/*"))
            }
            "restorePassword" -> unlockSettings(msg.optString("password"))
            "restoreWords" -> restoreFromWords(msg.optString("words"))
            "restoreCancel" -> {
                restoring = null
                restoreStep = null
                pushState()
            }
            "lock" -> setLock(msg.optBoolean("on"))
            "deviceName" -> {
                pairing.rename(msg.getString("name").trim())
                pushState()
            }
            "removeAll" -> {
                if (pairing.paired) leaveGroup()
                servers.removeAll()
                pushState()
            }
            "join" -> join(msg.getString("code"))
            "adopt" -> {
                servers.dismissAddressGone()
                pairing.adopt()
            }
            "cancelJoin" -> {
                pairing.cancelJoin()
                pushState()
            }
            "leave" -> leaveGroup()
            "camera" -> when {
                cameraAllowed() -> pushState()
                cameraBlocked -> startActivity(
                    Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", packageName, null)),
                )
                else -> askCamera.launch(Manifest.permission.CAMERA)
            }
            "paste" -> {
                val clip = getSystemService(ClipboardManager::class.java).primaryClip
                val text = clip?.takeIf { it.itemCount > 0 }?.getItemAt(0)?.coerceToText(this)?.toString() ?: ""
                launcher?.postMessage(JSONObject().put("op", "pasted").put("ticket", msg.getInt("ticket")).put("text", text).toString())
            }
        }
    }

    /** Writes the settings file to Downloads. An empty [password] leaves the pairing secrets out, whatever [withCredentials] says. */
    private fun writeSettings(password: String, withCredentials: Boolean, launcher: JSONObject?) {
        val chars = password.toCharArray().takeIf { it.isNotEmpty() }
        val values = launcher?.let { o -> o.keys().asSequence().associateWith { o.getString(it) } } ?: emptyMap()
        lifecycleScope.launch {
            try {
                withContext(Dispatchers.Default) {
                    val text = backup.export(values, chars, withCredentials, version())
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
                finishRestore(JSONObject().put("stage", "refused").put("why", e.why.name.lowercase()))
                return@launch
            }
            restoring = parsed
            when {
                parsed.locked -> askRestore(JSONObject().put("stage", "password"))
                parsed.needsWords -> askRestore(JSONObject().put("stage", "words"))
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

    private fun askRestore(step: JSONObject) {
        restoreStep = step
        pushState()
    }

    /** Tells the launcher how a restore ended, and lets go of the file. */
    private fun finishRestore(step: JSONObject) {
        restoring = null
        restoreStep = step
        pushState()
        restoreStep = null
    }

    private fun unlockSettings(password: String) {
        val parsed = restoring ?: return
        lifecycleScope.launch {
            val secrets = try {
                withContext(Dispatchers.Default) { parsed.unlock(password.toCharArray()) }
            } catch (_: SettingsFile.WrongPassword) {
                askRestore(JSONObject().put("stage", "password").put("wrong", true))
                return@launch
            } catch (_: SettingsFile.Refused) {
                finishRestore(JSONObject().put("stage", "refused").put("why", "broken"))
                return@launch
            } catch (_: OutOfMemoryError) {
                finishRestore(JSONObject().put("stage", "refused").put("why", "broken"))
                return@launch
            }
            if (parsed.needsWords) askRestore(JSONObject().put("stage", "words")) else finishRestore(applied(parsed, secrets))
        }
    }

    private fun restoreFromWords(words: String) {
        val parsed = restoring ?: return
        val secret = Phrase(this).decode(words).getOrElse {
            val reason = when (val why = (it as Phrase.Refused).reason) {
                is PhraseError.WordCount -> JSONObject().put("reason", "count").put("count", why.count)
                is PhraseError.UnknownWord -> JSONObject().put("reason", "word").put("word", why.word).put("position", why.position)
                PhraseError.Checksum -> JSONObject().put("reason", "checksum")
            }
            askRestore(JSONObject().put("stage", "words").put("error", reason))
            return
        }
        finishRestore(applied(parsed, mapOf("secret" to Base64.encodeToString(secret, Base64.NO_WRAP))))
    }

    /** Puts a settings file in, and returns the step that carries the launcher's own preferences back to it. */
    private fun applied(parsed: SettingsFile.Parsed, secrets: Map<String, String>): JSONObject {
        backup.merge(parsed.backup, secrets)
        parsed.backup.phone["oled"]?.let(::applyOled)
        parsed.backup.phone["quiet"]?.let(::applyQuiet)
        if (parsed.backup.phone["lock"] == true && deviceSecure()) {
            lockOn = true
            checkLock()
        }
        phoneStore.restore(parsed.backup.launcher)
        return JSONObject().put("stage", "done")
    }

    private fun applyOled(on: Boolean) {
        oled = on
        tellDevice()
    }

    private fun applyQuiet(on: Boolean) {
        quiet = on
        tellDevice()
    }

    private fun cameraAllowed() =
        ContextCompat.checkSelfPermission(this, Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED

    private fun pushState() {
        publish()
        val state = JSONObject()
            .put("op", "state")
            .put("servers", JSONArray(servers.all().map { it.toJson() }))
            .put("addressGone", JSONArray(servers.addressGone()))
            .put("group", group())
            .put("camera", cameraAllowed())
            .put("lock", JSONObject().put("on", lockOn).put("available", deviceSecure()))
            .put("app", appInfo())
            .put("backup", JSONObject().apply { restoreStep?.let { put("restore", it) } })
            .put("phone", phoneState())
        problem?.let { state.put("problem", it) }
        pairError?.let { state.put("pairError", it) }
        launcher?.postMessage(state.toString())
    }

    /** How the engine on this phone stands, for the card at the top of the launcher. */
    private fun phoneState(): JSONObject {
        val state = JSONObject()
            .put("supported", Engine.supported(this))
            .put("wanted", Engine.wanted(this))
            .put("state", Engine.state.name.lowercase())
            .put("files", PhoneAccess.allFiles())
            .put("battery", PhoneAccess.battery(this))
            .put(
                "root",
                JSONObject()
                    // KernelSU and APatch hide su until the person adds the app in their manager,
                    // so no file shows whether root exists and the switch is always there.
                    .put("offered", true)
                    .put("on", Root.enabled(this))
                    .put("denied", Root.known(this).let { it == RootState.Denied || it == RootState.Absent }),
            )
            .put("shizuku", ShizukuAccess.state(this).name.lowercase())
        if (Engine.state == EngineState.Failed) state.put("detail", Engine.tail(this, 4))
        return state
    }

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
        pushState()
    }

    /** su may wait for the person at the root manager's prompt, so it runs off the main thread. */
    override fun switchRoot(on: Boolean) {
        lifecycleScope.launch {
            askingRoot = on
            publish()
            withContext(Dispatchers.IO) { Root.use(this@MainActivity, on) }
            askingRoot = false
            // The engine reads its environment once, so a running one starts over.
            if (Engine.wanted(this@MainActivity)) EngineService.restart(this@MainActivity)
            pushState()
        }
    }

    /** The Compose screens are in front unless a server's page is, or the launcher has a problem to tell. */
    private fun syncCompose() {
        compose.visibility = if (current == null && problem == null) View.VISIBLE else View.GONE
    }

    private fun publish() {
        val phone = phoneState()
        val access = Access(
            supported = phone.getBoolean("supported"),
            engine = Engine.state,
            files = phone.getBoolean("files"),
            battery = phone.getBoolean("battery"),
            root = if (askingRoot) RootLevel.Asking else when (Root.known(this)) {
                null -> RootLevel.Unasked
                RootState.Granted -> if (Root.enabled(this)) RootLevel.On else RootLevel.Off
                RootState.Denied -> RootLevel.Denied
                RootState.Absent -> RootLevel.Absent
            },
            shizuku = when (ShizukuAccess.state(this)) {
                ShizukuState.Missing -> ShizukuLevel.None
                ShizukuState.Ready -> ShizukuLevel.On
                else -> ShizukuLevel.Off
            },
            detail = phone.optString("detail"),
        )
        hostState.value = HostState(
            access = access,
            servers = servers.all(),
            group = Group(
                pairing.paired,
                pairing.connected,
                pairing.joining?.let { members -> Joining(members.map { it.name }, pairing.joiningConnected) },
            ),
            lockOn = lockOn,
            lockAvailable = deviceSecure(),
            oled = oled,
            quiet = quiet,
            version = version(),
            versionCode = packageInfo().longVersionCode,
            restore = restoreState(),
        )
        syncCompose()
    }

    override val state: StateFlow<HostState> get() = hostState

    private fun restoreState(): SettingsRestore {
        val step = restoreStep ?: return SettingsRestore.None
        return when (step.optString("stage")) {
            "password" -> SettingsRestore.Password(step.optBoolean("wrong"))
            "words" -> SettingsRestore.Words(
                step.optJSONObject("error")?.let {
                    when (it.optString("reason")) {
                        "count" -> PhraseError.WordCount(it.optInt("count"))
                        "word" -> PhraseError.UnknownWord(it.optString("word"), it.optInt("position"))
                        else -> PhraseError.Checksum
                    }
                },
            )
            "done" -> SettingsRestore.Done
            else -> SettingsRestore.Refused(step.optString("why"))
        }
    }

    override fun exportSettings(password: String?, withCredentials: Boolean) =
        writeSettings(password.orEmpty(), withCredentials, JSONObject(phoneStore.snapshot()))

    override fun pickSettings() {
        handedOff = true
        pickSettings.launch(arrayOf("*/*"))
    }

    override fun restorePassword(password: String) = unlockSettings(password)

    override fun restoreWords(words: String) = restoreFromWords(words)

    override fun restoreCancel() {
        restoring = null
        restoreStep = null
        pushState()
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
        pushState()
    }

    override suspend fun tell(server: Server, path: String, body: String): Answer =
        withContext(Dispatchers.IO) { pairing.post(server, path, body) } ?: Answer(0, "not reached")

    override fun useOled(on: Boolean) {
        applyOled(on)
        pushState()
    }

    override fun useQuiet(on: Boolean) {
        applyQuiet(on)
        pushState()
    }

    override fun askShizuku() = ShizukuAccess.requestPermission()

    override fun openFilesAccess() = openPhoneSettings(PhoneAccess.allFilesIntent(this))

    override fun openBattery() = openPhoneSettings(
        if (PhoneAccess.battery(this)) Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS) else PhoneAccess.batteryIntent(this),
    )

    override fun lookAt(phrase: String): PhraseError? = pairing.join(phrase).also { pushState() }

    override fun adopt() {
        servers.dismissAddressGone()
        pairing.adopt()
    }

    override fun cancelJoin() {
        pairing.cancelJoin()
        pushState()
    }

    override fun leave() {
        leaveGroup()
        pushState()
    }

    override fun paste(): String {
        val clip = getSystemService(ClipboardManager::class.java).primaryClip
        return clip?.takeIf { it.itemCount > 0 }?.getItemAt(0)?.coerceToText(this)?.toString() ?: ""
    }

    override fun volumes(): List<PhoneVolume> {
        val manager = getSystemService(StorageManager::class.java)
        val own = Environment.getExternalStorageDirectory()
        val found = mutableListOf(PhoneVolume(Volume("handy", own, own.usableSpace, own.totalSpace), getString(R.string.ui_stor_phone_name), false))
        // Cards and sticks show up as the app's own folder on them, whose parent chain ends at the volume's root.
        getExternalFilesDirs(null).drop(1).filterNotNull().forEachIndexed { i, dir ->
            val root = File(dir.path.substringBefore("/Android/"))
            val label = manager.getStorageVolume(dir)?.getDescription(this) ?: root.name
            found += PhoneVolume(Volume("extern$i", root, root.usableSpace, root.totalSpace), label, true)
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

    override fun openWindow(server: Server) = startActivity(WindowActivity.intent(this, server))

    override suspend fun activity(server: Server): Answer = askBoth(server, ACTIVITY) { activityOverHttp(server) }

    override fun link(url: String) = openElsewhere(Uri.parse(url))

    private fun openPhoneSettings(intent: Intent) {
        handedOff = true
        try {
            phoneSettings.launch(intent)
        } catch (_: ActivityNotFoundException) {
            handedOff = false
            toast(getString(R.string.no_app))
        }
    }

    private fun packageInfo() = packageManager.getPackageInfo(packageName, 0)

    private fun version(): String = packageInfo().versionName ?: ""

    private fun appInfo(): JSONObject {
        val info = packageInfo()
        return JSONObject()
            .put("version", info.versionName ?: "")
            .put("versionCode", info.longVersionCode)
            .put("android", Build.VERSION.SDK_INT.toString())
            .put("model", pairing.phoneName)
            .put("deviceName", pairing.deviceName)
            .put("installer", installer())
    }

    /** The package of the store that installed the app, such as com.android.vending, or "" for an APK installed by hand. */
    private fun installer(): String = try {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            packageManager.getInstallSourceInfo(packageName).installingPackageName
        } else {
            @Suppress("DEPRECATION")
            packageManager.getInstallerPackageName(packageName)
        }
    } catch (e: PackageManager.NameNotFoundException) {
        null
    } ?: ""

    /** Goes back to the launcher, which tells the person why [server] did not open. */
    private fun fail(server: Server, kind: String, fingerprint: String? = null, detail: String? = null, relay: Boolean = false) {
        problem = JSONObject().put("id", server.id).put("kind", kind).apply {
            fingerprint?.let { put("fingerprint", it) }
            detail?.let { put("detail", it) }
            if (relay) put("relay", true)
        }
        showLauncher()
    }

    private fun download(url: String, disposition: String?, mime: String?) {
        // blob: links never reach here alive; page.js saves those.
        if (relayMember(Uri.parse(url).host) != null) {
            toast(getString(R.string.relay_no_download))
            return
        }
        val server = servers.forOrigin(originOf(url)) ?: return
        lifecycleScope.launch {
            try {
                val name = withContext(Dispatchers.IO) { Downloads.fromUrl(this@MainActivity, server, url, disposition, mime) }
                toast(getString(R.string.saved, name))
            } catch (_: SSLException) {
                toast(getString(R.string.save_untrusted))
            } catch (e: IOException) {
                toast(getString(R.string.save_failed, e.message ?: e.javaClass.simpleName))
            }
        }
    }

    private fun saveFile(name: String, mime: String?, base64: String) {
        lifecycleScope.launch {
            try {
                withContext(Dispatchers.IO) { Downloads.fromPage(this@MainActivity, name, mime, base64) }
                toast(getString(R.string.saved, name))
            } catch (e: IOException) {
                toast(getString(R.string.save_failed, e.message ?: e.javaClass.simpleName))
            }
        }
    }

    private fun toast(text: String) = Toast.makeText(this, text, Toast.LENGTH_LONG).show()

    private fun openElsewhere(uri: Uri) {
        try {
            startActivity(Intent(Intent.ACTION_VIEW, uri))
        } catch (_: ActivityNotFoundException) {
            toast(getString(R.string.no_app))
        }
    }

    /** The system bars sit on [color], with icons that read on it. */
    private fun paintBars(color: Int) {
        root.setBackgroundColor(color)
        val light = ColorUtils.calculateLuminance(color) > 0.5
        WindowCompat.getInsetsController(window, root).apply {
            isAppearanceLightStatusBars = light
            isAppearanceLightNavigationBars = light
        }
    }

    private fun night() =
        resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK == Configuration.UI_MODE_NIGHT_YES

    /** The page's ground before the page says it, for the phone's own dark or light. */
    private fun ground() = when {
        !night() -> LIGHT
        oled -> OLED
        else -> DARK
    }

    private inner class Client : WebViewClient() {
        override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse? {
            val member = relayMember(request.url.host) ?: return loader.shouldInterceptRequest(request.url)
            return pages.serve(member, request)
        }

        override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
            val uri = request.url
            if (uri.scheme != "http" && uri.scheme != "https") {
                openElsewhere(uri)
                return true
            }
            val origin = originOf(uri.toString())
            if (origin == LAUNCHER_ORIGIN) return false
            // A link to another saved server stays in the app, anything else
            // (GitHub, donations, documentation) opens in the browser.
            if (servers.forOrigin(origin) != null) return false
            openElsewhere(uri)
            return true
        }

        // Every navigation passes here, Back included, so this is where the app
        // learns which page is on screen.
        override fun doUpdateVisitedHistory(view: WebView, url: String, isReload: Boolean) {
            if (url.startsWith(LAUNCHER_ORIGIN)) {
                pages.shown = null
                serverPage = null
                if (current != null) screen.launcher()
            } else if (screen.shows(servers.forOrigin(originOf(url)))) {
                pages.shown = relayMember(Uri.parse(url).host)
            }
        }

        override fun onPageFinished(view: WebView, url: String) {
            if (forgetHistory && url.startsWith(LAUNCHER_ORIGIN)) {
                forgetHistory = false
                // The launcher is the bottom of the stack: Back from it leaves.
                web.clearHistory()
            }
        }

        @SuppressLint("WebViewClientOnReceivedSslError")
        override fun onReceivedSslError(view: WebView, handler: SslErrorHandler, error: SslError) {
            val server = servers.forOrigin(originOf(error.url))
            val cert = error.certificate.x509Certificate
            val print = cert?.let(::fingerprint)
            if (server != null && print != null && server.pin == print) {
                handler.proceed()
                return
            }
            handler.cancel()
            if (server != null && print != null && server.id == current?.id) {
                fail(server, if (server.pin == null) "untrusted" else "changed", fingerprint = print)
            }
        }

        // Without this, a renderer that crashes, or that Android ends to free
        // memory, takes the whole app down with it.
        override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
            val server = current
            replaceWeb(view)
            when (afterRendererGone(detail.didCrash(), server != null)) {
                AfterRenderer.Reopen -> server?.let(::open)
                AfterRenderer.Notice -> {
                    toast(getString(R.string.page_crashed))
                    showLauncher()
                }
                AfterRenderer.Launcher -> showLauncher()
            }
            return true
        }

        override fun onReceivedError(view: WebView, request: WebResourceRequest, error: WebResourceError) {
            val server = current ?: return
            if (request.isForMainFrame && originOf(request.url.toString()) == server.origin) {
                routes.heard(server.id, false)
                fail(server, "unreachable", detail = error.description.toString())
            }
        }
    }

    private fun group(): JSONObject {
        val g = JSONObject().put("paired", pairing.paired).put("connected", pairing.connected).put("waiting", pairing.waiting)
        pairing.joining?.let { members ->
            val list = JSONArray(members.map { JSONObject().put("id", it.id).put("name", it.name).put("version", "") })
            g.put("joining", JSONObject().put("members", list).put("connected", pairing.joiningConnected))
        }
        return g
    }

    private inner class Chrome : WebChromeClient() {
        // The scanner on the launcher reads the camera, and nothing else may.
        override fun onPermissionRequest(request: PermissionRequest) {
            val video = PermissionRequest.RESOURCE_VIDEO_CAPTURE
            val fromLauncher = request.origin.toString().trimEnd('/') == LAUNCHER_ORIGIN
            if (fromLauncher && video in request.resources && cameraAllowed()) request.grant(arrayOf(video)) else request.deny()
        }

        override fun onShowFileChooser(
            webView: WebView,
            callback: ValueCallback<Array<Uri>>,
            params: FileChooserParams,
        ): Boolean {
            chooser?.onReceiveValue(null)
            chooser = callback
            try {
                handedOff = true
                pickFiles.launch(params.createIntent())
            } catch (_: ActivityNotFoundException) {
                handedOff = false
                chooser = null
                return false
            }
            return true
        }
    }

    /** Serves the launcher bundle as the root of its origin. */
    private class LauncherAssets(private val assets: WebViewAssetLoader.AssetsPathHandler) : WebViewAssetLoader.PathHandler {
        override fun handle(path: String): WebResourceResponse? = assets.handle("launcher/$path")
    }

    companion object {
        private const val INSTALL_POLL_MS = 3000L
        // Shared by every instance so that recreating the activity in front does not lock again.
        private val lock = AppLock()

        private const val LAUNCHER_ORIGIN = "https://${WebViewAssetLoader.DEFAULT_DOMAIN}"
        private const val LAUNCHER_URL = "$LAUNCHER_ORIGIN/launcher.html"

        /** What runs on a member, asked over the group. */
        private const val ACTIVITY = "/api/group/peer/activity"

        private const val SETTINGS_FILE = "bombvault-settings.json"

        // A settings file is a few kilobytes; a bigger one is not ours.
        private const val SETTINGS_MAX = 1 shl 20

        // A server at home answers its own address well within this.
        private const val HEAD_START_MS = 1000L

        // The ground of BombVault's dark, light and OLED themes, the same values
        // its theme-color meta carries.
        private val DARK = Color.parseColor("#161616")
        private val LIGHT = Color.parseColor("#f4f4f4")
        private val OLED = Color.parseColor("#000000")

        // The muted text of either theme, for the relay line on its ground.

        private fun parseColor(s: String): Int? = runCatching { Color.parseColor(s) }.getOrNull()

        private fun hex(color: Int) = String.format(Locale.ROOT, "#%06X", color and 0xFFFFFF)
    }
}

/** What the app shows once the renderer of its page is gone. */
internal enum class AfterRenderer { Reopen, Notice, Launcher }

/**
 * A crash is worth telling, and its page goes back to the server list rather
 * than being loaded into the next crash. A renderer Android ended to free
 * memory only costs the server that was open a reload.
 */
internal fun afterRendererGone(crashed: Boolean, onServer: Boolean) = when {
    crashed -> AfterRenderer.Notice
    onServer -> AfterRenderer.Reopen
    else -> AfterRenderer.Launcher
}
