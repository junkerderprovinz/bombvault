package bombvault.halleluja.design.ui

import android.annotation.SuppressLint
import android.content.Context
import android.os.Message
import android.view.ViewGroup
import android.view.ViewGroup.LayoutParams.MATCH_PARENT
import android.webkit.CookieManager
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import bombvault.halleluja.design.R
import io.github.junkerderprovinz.glimstone.GlimBusyRing
import io.github.junkerderprovinz.glimstone.GlimBusyRingSize
import io.github.junkerderprovinz.glimstone.GlimCoffeeMark
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimMark
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.glimOutline

/** A service that takes a donation on its own [page], which the app shows in a window. */
enum class Give(val title: String, val page: String, val ground: Color) {
    Coffee("Buy Me a Coffee", "https://buymeacoffee.com/widget/page/junkerderprovinz?description=&color=%23FFDD00", GlimCoffeeMark.tile),

    // PayPal's own buttons sign in through a popup, which it does not support inside an app.
    PayPal("PayPal", "https://www.paypal.com/donate/?hosted_button_id=76FVV52TKXTUS", Color.White),
}

private enum class Page { Loading, Shown, Failed }

/** The payment page of [give], so that somebody gives without leaving the app. */
@Composable
fun GiveSheet(c: AppController, give: Give, close: () -> Unit) {
    var page by remember { mutableStateOf(Page.Loading) }
    var web by remember { mutableStateOf<WebView?>(null) }
    BottomSheet(
        give.title, close,
        brand = BrandBand(give.ground) { GiveLogo(give) },
        onBack = { web?.takeIf { it.canGoBack() }?.apply { goBack() } != null },
        actions = { leave ->
            Btn(stringResource(R.string.ui_close), GlimGlyphs.close, leave)
            if (page == Page.Failed) {
                Btn(stringResource(R.string.ui_try_again), GlimGlyphs.retry, { page = Page.Loading }, main = true)
            }
        },
    ) {
        if (page == Page.Failed) {
            GlimNotice(stringResource(R.string.ui_give_fail), tone = GlimNoticeTone.Fail)
            return@BottomSheet
        }
        // Both pages are light whatever the app wears.
        Box(Modifier.fillMaxSize().clip(glimOutline(GlimTheme.colors.shape.control)).background(Color.White), contentAlignment = Alignment.Center) {
            AndroidView(
                {
                    payment(it, onShown = { if (page == Page.Loading) page = Page.Shown }, onFail = { page = Page.Failed }, onWindow = c.host::link)
                        .apply { loadUrl(give.page) }.also { made -> web = made }
                },
                Modifier.fillMaxSize(),
                onRelease = {
                    web = null
                    it.destroy()
                },
            )
            if (page == Page.Loading) GlimBusyRing(size = GlimBusyRingSize.Large, color = GlimCoffeeMark.ink)
        }
    }
}

@Composable
private fun GiveLogo(give: Give) = when (give) {
    Give.Coffee -> GlimMark(GlimCoffeeMark, Modifier.size(192.dp, 56.dp), lit = true)
    Give.PayPal -> Image(painterResource(R.drawable.paypal_logo), null, Modifier.height(36.dp))
}

@SuppressLint("SetJavaScriptEnabled")
private fun payment(context: Context, onShown: () -> Unit, onFail: () -> Unit, onWindow: (String) -> Unit) = WebView(context).apply {
    // Without it vh is 0 in the page, as in WindowActivity.
    layoutParams = ViewGroup.LayoutParams(MATCH_PARENT, MATCH_PARENT)
    settings.javaScriptEnabled = true
    settings.domStorageEnabled = true
    settings.allowFileAccess = false
    settings.allowContentAccess = false
    settings.setSupportMultipleWindows(true)
    // The card form is a frame of the payment provider, which keeps its session in a cookie.
    CookieManager.getInstance().setAcceptThirdPartyCookies(this, true)
    webViewClient = object : WebViewClient() {
        override fun onPageFinished(view: WebView, url: String) = onShown()

        override fun onReceivedError(view: WebView, request: WebResourceRequest, error: WebResourceError) {
            if (request.isForMainFrame) onFail()
        }
    }
    webChromeClient = object : WebChromeClient() {
        // Terms and privacy links open a window of their own, which belongs in the browser.
        override fun onCreateWindow(view: WebView, isDialog: Boolean, isUserGesture: Boolean, result: Message): Boolean {
            val opened = WebView(view.context)
            opened.webViewClient = object : WebViewClient() {
                override fun shouldOverrideUrlLoading(from: WebView, request: WebResourceRequest): Boolean {
                    if (request.url.scheme == "https") onWindow(request.url.toString())
                    from.post(from::destroy)
                    return true
                }
            }
            (result.obj as WebView.WebViewTransport).webView = opened
            result.sendToTarget()
            return true
        }
    }
}
