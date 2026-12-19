package bombvault.halleluja.design

import android.annotation.SuppressLint
import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.net.Uri
import android.net.http.SslError
import android.os.Bundle
import android.webkit.CookieManager
import android.webkit.SslErrorHandler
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
import androidx.compose.foundation.background
import androidx.compose.foundation.isSystemInDarkTheme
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
import androidx.core.view.WindowCompat
import androidx.lifecycle.lifecycleScope
import androidx.webkit.WebViewCompat
import bombvault.halleluja.design.ui.WindowBar
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimStoneTheme
import io.github.junkerderprovinz.glimstone.GlimTheme
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.IOException
import javax.net.ssl.SSLException

/** What the main activity owns and the window shares: one pairing, one relay, one server list per process. */
internal object AppParts {
    @Volatile var servers: Servers? = null
    @Volatile var pairing: Pairing? = null
    @Volatile var pages: RelayPages? = null
    @Volatile var routes: Routes? = null
}

/**
 * Shows the interface of one server over the whole screen under a bar with its
 * name. The session ends with the activity: its cookie, storage and history go
 * with it.
 */
class WindowActivity : ComponentActivity() {
    private lateinit var web: WebView
    private lateinit var server: Server
    private lateinit var start: String
    private var cookieName: String? = null
    private var member: String? = null
    private var unreachable by mutableStateOf(false)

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
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.allowFileAccess = false
            settings.allowContentAccess = false
            webViewClient = Client(pages)
            setDownloadListener { url, _, disposition, mime, _ -> download(url, disposition, mime) }
            // A request body reaches the relay through the page's own script.
            WebViewCompat.addWebMessageListener(this, "bombvaultApp", setOf("*")) { _, message, origin, isMainFrame, _ ->
                if (isMainFrame) onMessage(JSONObject(message.data ?: "{}"), origin.toString().trimEnd('/'), pages)
            }
            WebViewCompat.addDocumentStartJavaScript(this, "window.bombvaultDevice = {};\n$pageScript", setOf("*"))
        }

        CookieManager.getInstance().setAcceptThirdPartyCookies(web, false)

        WindowCompat.setDecorFitsSystemWindows(window, false)
        setContent {
            val dark = isSystemInDarkTheme()
            GlimStoneTheme(dark = dark, oled = false) {
                WindowCompat.getInsetsController(window, window.decorView).apply {
                    isAppearanceLightStatusBars = !dark
                    isAppearanceLightNavigationBars = !dark
                }
                Column(Modifier.fillMaxSize().background(GlimTheme.colors.stoneGround).systemBarsPadding().imePadding()) {
                    WindowBar(server.name, ::finish)
                    if (unreachable) {
                        GlimNotice(stringResource(R.string.ui_server_unreach, server.name), tone = GlimNoticeTone.Fail, modifier = Modifier.padding(16.dp))
                    }
                    AndroidView({ web }, Modifier.weight(1f))
                }
            }
        }
        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() = finish()
        })

        lifecycleScope.launch { open(servers, pairing, pages, routes) }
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
            cookieName?.let { cookies.setCookie(start, "$it=; Path=/; Max-Age=0") }
            cookies.flush()
            WebStorage.getInstance().deleteOrigin(originOf(start))
            AppParts.pages?.let { if (it.shown == member) it.shown = null }
            web.stopLoading()
            web.clearHistory()
            web.clearCache(true)
            web.destroy()
        }
        super.onDestroy()
    }

    private fun onMessage(msg: JSONObject, origin: String, pages: RelayPages) {
        val own = originOf(start)
        if (origin != own && origin != relayOrigin(member ?: return)) return
        when (msg.optString("op")) {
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
        if (!windowStays(url, start)) return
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

    private fun toast(text: String) = Toast.makeText(this, text, Toast.LENGTH_LONG).show()

    private inner class Client(private val pages: RelayPages) : WebViewClient() {
        override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse? {
            val relayed = relayMember(request.url.host) ?: return null
            return pages.serve(relayed, request)
        }

        override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
            val uri = request.url
            if (windowStays(uri.toString(), start)) return false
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
            if (print != null && server.pin == print && windowStays(error.url, start)) handler.proceed() else handler.cancel()
        }

        override fun onReceivedError(view: WebView, request: WebResourceRequest, error: WebResourceError) {
            if (request.isForMainFrame) unreachable = true
        }

        override fun onRenderProcessGone(view: WebView, detail: android.webkit.RenderProcessGoneDetail): Boolean {
            toast(getString(R.string.page_crashed))
            finish()
            return true
        }
    }

    companion object {
        private const val SERVER = "server"

        /** The intent that opens the window of [server]; the address stays out of it. */
        fun intent(context: Context, server: Server) =
            Intent(context, WindowActivity::class.java).putExtra(SERVER, server.id)
    }
}
