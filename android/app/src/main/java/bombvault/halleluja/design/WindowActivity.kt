package bombvault.halleluja.design

import android.annotation.SuppressLint
import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.content.res.Configuration
import android.graphics.Bitmap
import android.net.Uri
import android.net.http.SslError
import android.os.Build
import android.os.Bundle
import android.os.SystemClock
import android.view.ViewGroup
import android.view.ViewGroup.LayoutParams.MATCH_PARENT
import android.view.WindowManager
import android.webkit.CookieManager
import android.webkit.RenderProcessGoneDetail
import android.webkit.SslErrorHandler
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebStorage
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.OnBackPressedCallback
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.systemBarsPadding
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.content.edit
import androidx.core.view.WindowCompat
import androidx.lifecycle.lifecycleScope
import androidx.webkit.JavaScriptReplyProxy
import androidx.webkit.WebViewCompat
import bombvault.halleluja.design.model.PhoneStore
import bombvault.halleluja.design.model.PrefsValues
import bombvault.halleluja.design.model.Theme
import bombvault.halleluja.design.ui.Doubt
import bombvault.halleluja.design.ui.DoubtPage
import bombvault.halleluja.design.ui.LookTheme
import bombvault.halleluja.design.ui.WindowBar
import bombvault.halleluja.design.ui.isDark
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimTheme
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.IOException
import java.util.Locale
import javax.net.ssl.SSLException

/** What the main activity owns and the window shares: one pairing, one relay, one server list per process. */
internal object AppParts {
    @Volatile var servers: Servers? = null
    @Volatile var pairing: Pairing? = null
    @Volatile var pages: RelayPages? = null
    @Volatile var routes: Routes? = null

    /** Outlives the activities, so recreating one in front does not lock again. */
    val lock = AppLock()
}

/**
 * Shows the interface of one server over the whole screen under a bar with its
 * name. The session ends with the activity: its cookie, storage and history go
 * with it.
 */
class WindowActivity : ComponentActivity() {
    private lateinit var web: WebView
    private lateinit var server: Server
    private var start: String? = null
    private var cookieName: String? = null
    private var member: String? = null
    private var unreachable by mutableStateOf(false)
    private var doubt by mutableStateOf<Doubt?>(null)
    private val store by lazy { PhoneStore(PrefsValues(getSharedPreferences("phone", MODE_PRIVATE))) }

    /** Set while the file picker is in front, so coming back from it is no return to the app. */
    private var picking = false
    private var chooser: ValueCallback<Array<Uri>>? = null

    private val pickFiles = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
        picking = false
        chooser?.onReceiveValue(WebChromeClient.FileChooserParams.parseResult(result.resultCode, result.data))
        chooser = null
    }

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val servers = AppParts.servers
        val pairing = AppParts.pairing
        val pages = AppParts.pages
        val routes = AppParts.routes
        val found = intent.getStringExtra(SERVER)?.let { servers?.get(it) }?.takeIf { it.opens }
        if (servers == null || pairing == null || pages == null || routes == null || found == null) {
            finish()
            return
        }
        server = found

        web = WebView(this).apply {
            // Without it a web view counts as tall as its content, and vh and dvh are 0 in the page.
            layoutParams = ViewGroup.LayoutParams(MATCH_PARENT, MATCH_PARENT)
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.allowFileAccess = false
            settings.allowContentAccess = false
            webViewClient = Client(pages, routes)
            webChromeClient = Chrome()
            setDownloadListener { url, _, disposition, mime, _ -> download(url, disposition, mime) }
            // A request body reaches the relay through the page's own script.
            WebViewCompat.addWebMessageListener(this, "bombvaultApp", setOf("*")) { _, message, origin, isMainFrame, reply ->
                if (isMainFrame) onMessage(JSONObject(message.data ?: "{}"), origin.toString().trimEnd('/'), pages, reply)
            }
            WebViewCompat.addDocumentStartJavaScript(this, "window.bombvaultDevice = ${device()};\n$pageScript", setOf("*"))
        }

        CookieManager.getInstance().setAcceptThirdPartyCookies(web, false)
        pages.onLost = { runOnUiThread { if (it.id == server.id) unreachable = true } }
        pages.onKeyChanged = { of, key -> runOnUiThread { if (of.id == server.id) doubt = Doubt.Key(key) } }
        // Recents would show the page to someone the lock keeps out.
        if (lockOn && deviceSecure) window.addFlags(WindowManager.LayoutParams.FLAG_SECURE)

        WindowCompat.setDecorFitsSystemWindows(window, false)
        setContent {
            val dark = store.theme.isDark()
            LookTheme(store.look, dark, lookPrefs.getBoolean("oled", false)) {
                WindowCompat.getInsetsController(window, window.decorView).apply {
                    isAppearanceLightStatusBars = !dark
                    isAppearanceLightNavigationBars = !dark
                }
                Column(Modifier.fillMaxSize().background(GlimTheme.colors.stoneGround).systemBarsPadding().imePadding()) {
                    WindowBar(server.name, ::finish)
                    if (unreachable && doubt == null) {
                        GlimNotice(stringResource(R.string.ui_server_unreach, server.name), tone = GlimNoticeTone.Fail, modifier = Modifier.padding(16.dp))
                    }
                    Box(Modifier.weight(1f)) {
                        AndroidView({ web }, Modifier.fillMaxSize())
                        doubt?.let { DoubtPage(server.name, it, onCancel = ::finish) { trust(servers, pairing, pages, it) } }
                    }
                }
            }
        }
        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() = finish()
        })

        lifecycleScope.launch { open(servers, pairing, pages, routes) }
    }

    override fun onStart() {
        super.onStart()
        AppParts.pairing?.start()
        if (AppParts.lock.entered(lockOn, deviceSecure, SystemClock.elapsedRealtime(), store.lockAfter.millis)) finish()
    }

    override fun onStop() {
        super.onStop()
        // The main activity is back in front by now, and goes on with both.
        if (isChangingConfigurations || isFinishing) return
        AppParts.pairing?.stop()
        if (!picking) AppParts.lock.left(SystemClock.elapsedRealtime())
    }

    private fun trust(servers: Servers, pairing: Pairing, pages: RelayPages, what: Doubt) {
        when (what) {
            is Doubt.Certificate -> {
                servers.trust(server.id, what.print)
                server = server.copy(pin = what.print)
                web.clearSslPreferences()
            }
            is Doubt.Key -> {
                val of = server.member ?: return
                pairing.trustKey(of, what.key)
                pages.forget(of)
            }
        }
        doubt = null
        start?.let(web::loadUrl)
    }

    private val pageScript by lazy { assets.open("page.js").bufferedReader().use { it.readText() } }

    private suspend fun open(servers: Servers, pairing: Pairing, pages: RelayPages, routes: Routes) {
        val way = windowWay(
            server,
            routes.direct(server.id),
            direct = { withContext(Dispatchers.IO) { answers(server) }.also { routes.heard(server.id, it) } },
            relay = { withContext(Dispatchers.IO) { pairing.reaches(server.member!!) } },
        )
        val address = windowStart(server, way)
        if (address == null) {
            unreachable = true
            return
        }
        start = address
        if (way == Way.Direct) {
            // A group server signs the phone in itself over the group.
            val cookie = if (server.member != null) withContext(Dispatchers.IO) { pairing.session(server) } else null
            if (cookie != null) {
                cookieName = cookie.substringBefore('=')
                CookieManager.getInstance().setCookie(address, cookie)
                CookieManager.getInstance().flush()
            }
        } else {
            member = server.member
            pages.shown = member
        }
        web.loadUrl(address)
    }

    override fun onDestroy() {
        if (::web.isInitialized) {
            val cookies = CookieManager.getInstance()
            start?.let { at ->
                cookieName?.let { cookies.setCookie(at, "$it=; Path=/; Max-Age=0") }
                WebStorage.getInstance().deleteOrigin(originOf(at))
            }
            cookies.flush()
            AppParts.pages?.let {
                if (it.shown == member) it.shown = null
                it.onLost = null
                it.onKeyChanged = null
            }
            web.stopLoading()
            web.clearHistory()
            web.clearCache(true)
            web.destroy()
        }
        super.onDestroy()
    }

    /**
     * What belongs to this phone's screen rather than to a server: OLED, quiet notifications, the theme and
     * language the app shows, and from Android 12 Material You's primary as Material 3 takes it for the light
     * and the dark theme.
     */
    private fun device(): JSONObject {
        val d = JSONObject().put("oled", lookPrefs.getBoolean("oled", false)).put("quiet", lookPrefs.getBoolean("quiet", false))
        val night = resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK == Configuration.UI_MODE_NIGHT_YES
        val dark = store.theme == Theme.Dark || store.theme == Theme.System && night
        d.put("theme", if (dark) "dark" else "light")
        d.put("lang", resources.configuration.locales[0].toLanguageTag().substringBefore('-'))
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            fun hex(id: Int) = String.format(Locale.ROOT, "#%06X", getColor(id) and 0xFFFFFF)
            d.put("accent", JSONObject().put("light", hex(android.R.color.system_accent1_600)).put("dark", hex(android.R.color.system_accent1_200)))
        }
        return d
    }

    private fun onMessage(msg: JSONObject, origin: String, pages: RelayPages, reply: JavaScriptReplyProxy) {
        val own = originOf(start ?: return)
        if (origin != own && origin != relayOrigin(member ?: return)) return
        when (msg.optString("op")) {
            "device" -> reply.postMessage(device().put("op", "device").toString())
            "oled", "quiet" -> lookPrefs.edit { putBoolean(msg.getString("op"), msg.optBoolean("on")) }
            "home" -> finish()
            "body" -> if (member != null) pages.body(msg.getString("ticket"), msg.getString("data"))
            "file" -> lifecycleScope.launch {
                try {
                    withContext(Dispatchers.IO) { Downloads.fromPage(this@WindowActivity, msg.getString("name"), msg.optString("type").ifEmpty { null }, msg.getString("data")) }
                    toast(getString(R.string.saved, msg.getString("name")))
                } catch (e: IOException) {
                    toast(getString(R.string.save_failed, e.message ?: e.javaClass.simpleName))
                }
            }
        }
    }

    private fun download(url: String, disposition: String?, mime: String?) {
        if (!stays(url)) return
        if (relayMember(Uri.parse(url).host) != null) {
            toast(getString(R.string.relay_no_download))
            return
        }
        lifecycleScope.launch {
            try {
                val name = withContext(Dispatchers.IO) { Downloads.fromUrl(this@WindowActivity, server, url, disposition, mime) }
                toast(getString(R.string.saved, name))
            } catch (_: SSLException) {
                toast(getString(R.string.save_untrusted))
            } catch (e: IOException) {
                toast(getString(R.string.save_failed, e.message ?: e.javaClass.simpleName))
            }
        }
    }

    private fun stays(url: String) = start?.let { windowStays(url, it) } == true

    private fun toast(text: String) = Toast.makeText(this, text, Toast.LENGTH_LONG).show()

    private inner class Client(private val pages: RelayPages, private val routes: Routes) : WebViewClient() {
        override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse? {
            val relayed = relayMember(request.url.host) ?: return null
            return pages.serve(relayed, request)
        }

        override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
            val uri = request.url
            if (stays(uri.toString())) return false
            if (uri.scheme == "http" || uri.scheme == "https" || uri.scheme == "mailto") {
                try {
                    startActivity(Intent(Intent.ACTION_VIEW, uri))
                } catch (_: ActivityNotFoundException) {
                    toast(getString(R.string.no_app))
                }
            }
            return true
        }

        override fun onPageStarted(view: WebView, url: String, favicon: Bitmap?) {
            unreachable = false
        }

        @SuppressLint("WebViewClientOnReceivedSslError")
        override fun onReceivedSslError(view: WebView, handler: SslErrorHandler, error: SslError) {
            val print = error.certificate.x509Certificate?.let(::fingerprint)
            if (print == null || !stays(error.url)) {
                handler.cancel()
            } else if (server.pin == print) {
                handler.proceed()
            } else {
                handler.cancel()
                doubt = Doubt.Certificate(print, first = server.pin == null)
            }
        }

        override fun onReceivedError(view: WebView, request: WebResourceRequest, error: WebResourceError) {
            if (!request.isForMainFrame) return
            unreachable = true
            if (member == null) routes.heard(server.id, false)
        }

        // Android also ends a renderer to free memory, which costs the page no more than a reload.
        override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
            if (detail.didCrash()) {
                toast(getString(R.string.page_crashed))
                finish()
            } else {
                recreate()
            }
            return true
        }
    }

    private inner class Chrome : WebChromeClient() {
        override fun onShowFileChooser(view: WebView, callback: ValueCallback<Array<Uri>>, params: FileChooserParams): Boolean {
            chooser?.onReceiveValue(null)
            chooser = callback
            return try {
                picking = true
                pickFiles.launch(params.createIntent())
                true
            } catch (_: ActivityNotFoundException) {
                picking = false
                chooser = null
                false
            }
        }
    }

    companion object {
        private const val SERVER = "server"

        /** The intent that opens the window of [server]; the address stays out of it. */
        fun intent(context: Context, server: Server) =
            Intent(context, WindowActivity::class.java).putExtra(SERVER, server.id)
    }
}
