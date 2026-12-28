package bombvault.halleluja.design.ui

import android.annotation.SuppressLint
import android.content.Context
import android.view.ViewGroup
import android.view.ViewGroup.LayoutParams.MATCH_PARENT
import android.webkit.PermissionRequest
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect
import androidx.webkit.WebViewAssetLoader
import androidx.webkit.WebViewCompat
import bombvault.halleluja.design.R
import io.github.junkerderprovinz.glimstone.GlimGlyphData
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.glimOutline
import org.json.JSONObject

private const val ORIGIN = "https://${WebViewAssetLoader.DEFAULT_DOMAIN}"

/** The corner squares of a QR code and a few of its dots. */
val QrGlyph = GlimGlyphData(
    "QrCode", "0 0 14 14",
    "E;M0 0h6v6h-6ZM1.5 1.5v3h3v-3ZM2.5 2.5h1v1h-1ZM8 0h6v6h-6ZM9.5 1.5v3h3v-3ZM10.5 2.5h1v1h-1ZM0 8h6v6h-6ZM1.5 9.5v3h3v-3ZM2.5 10.5h1v1h-1Z" +
        "M8 8h2v2h-2ZM12 8h2v2h-2ZM10 10h2v2h-2ZM8 12h2v2h-2ZM12 12h2v2h-2Z",
)

/** Reads the QR code a server shows for pairing. */
@Composable
fun ScanSheet(c: AppController, host: HostState, close: () -> Unit) {
    LaunchedEffect(Unit) { if (!host.camera) c.host.askCamera() }
    var failed by remember { mutableStateOf(false) }
    BottomSheet(
        stringResource(R.string.ui_scan), close,
        actions = { leave ->
            Btn(stringResource(R.string.ui_cancel), GlimGlyphs.close, leave)
            if (!host.camera) Btn(stringResource(R.string.ui_allow), GlimGlyphs.check, c.host::askCamera, main = true)
        },
    ) {
        when {
            !host.camera -> GlimText(stringResource(R.string.ui_scan_allow), color = GlimTheme.colors.stoneTextSub)
            failed -> GlimNotice(stringResource(R.string.ui_scan_none), tone = GlimNoticeTone.Fail)
            else -> {
                GlimText(stringResource(R.string.ui_scan_tip), step = GlimTextStep.Subline, color = GlimTheme.colors.stoneTextSub)
                // Android takes the camera away from an app that leaves the screen.
                LifecycleEventEffect(Lifecycle.Event.ON_STOP) { close() }
                val colors = GlimTheme.colors
                Box(Modifier.fillMaxWidth().aspectRatio(1f).clip(glimOutline(colors.shape.card)), contentAlignment = Alignment.Center) {
                    AndroidView({ scanner(it, c::scanned) { failed = true } }, Modifier.fillMaxSize(), onRelease = WebView::destroy)
                    Box(Modifier.fillMaxSize(0.7f).border(2.dp, colors.accent, glimOutline(colors.shape.card)))
                }
            }
        }
    }
}

/** The page that reads codes, the one page here that may use the camera. */
@SuppressLint("SetJavaScriptEnabled")
private fun scanner(context: Context, onCode: (String) -> Unit, onFail: () -> Unit) = WebView(context).apply {
    // Without it vh is 0 in the page, as in WindowActivity.
    layoutParams = ViewGroup.LayoutParams(MATCH_PARENT, MATCH_PARENT)
    val assets = WebViewAssetLoader.AssetsPathHandler(context)
    val loader = WebViewAssetLoader.Builder().addPathHandler("/") { assets.handle("scanner/$it") }.build()
    settings.javaScriptEnabled = true
    settings.allowFileAccess = false
    settings.allowContentAccess = false
    settings.mediaPlaybackRequiresUserGesture = false
    webViewClient = object : WebViewClient() {
        override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse? = loader.shouldInterceptRequest(request.url)
    }
    webChromeClient = object : WebChromeClient() {
        override fun onPermissionRequest(request: PermissionRequest) {
            val video = PermissionRequest.RESOURCE_VIDEO_CAPTURE
            if (request.origin.toString().trimEnd('/') == ORIGIN && video in request.resources) request.grant(arrayOf(video)) else request.deny()
        }
    }
    WebViewCompat.addWebMessageListener(this, "bombvaultScanner", setOf(ORIGIN)) { _, message, _, _, _ ->
        val told = JSONObject(message.data.orEmpty())
        if (told.has("code")) onCode(told.getString("code")) else onFail()
    }
    loadUrl("$ORIGIN/scanner.html")
}
