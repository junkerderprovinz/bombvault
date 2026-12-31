package bombvault.halleluja.design.ui

import android.annotation.SuppressLint
import android.content.Context
import android.view.MotionEvent
import androidx.activity.compose.BackHandler
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.ui.platform.AbstractComposeView
import androidx.compose.ui.platform.ViewCompositionStrategy
import androidx.compose.ui.res.stringResource
import bombvault.halleluja.design.R
import io.github.junkerderprovinz.glimstone.GlimLockScreen
import io.github.junkerderprovinz.glimstone.GlimSignInMark

internal val LOGO_COLOURS = listOf("#242626", "#4e5051", "#7e8182", "#c6c6c6", "#e2a700")

/** The middle of the bomb in the logo. */
internal val LOGO_MIDDLE = 418f to 433f

private var mark: GlimSignInMark? = null

/** The logo as the lock screen draws it, read once because that takes a moment. */
fun logoMark(context: Context): GlimSignInMark =
    mark ?: GlimSignInMark(context.resources.openRawResource(R.raw.logo).bufferedReader().use { it.readText() }, LOGO_COLOURS, LOGO_MIDDLE).also { mark = it }

/** The lock screen over the whole window. [onUnlock] asks for the phone's lock again, and [onBack] leaves the app locked. */
@SuppressLint("ViewConstructor")
class LockLayer(context: Context, private val c: AppController, private val onUnlock: () -> Unit, private val onBack: () -> Unit) : AbstractComposeView(context) {
    init {
        setViewCompositionStrategy(ViewCompositionStrategy.DisposeOnViewTreeLifecycleDestroyed)
    }

    // The picture takes about a second to leave, and the app under it is there to be touched by then.
    override fun dispatchTouchEvent(event: MotionEvent): Boolean {
        if (event.actionMasked == MotionEvent.ACTION_DOWN && !c.host.state.value.lock.locked) return false
        return super.dispatchTouchEvent(event)
    }

    @Composable
    override fun Content() {
        val host by c.host.state.collectAsState()
        val lock = host.lock
        if (lock.closings == 0) return
        BackHandler(lock.locked, onBack)
        LookTheme(c.look, c.theme.isDark(), host.oled) {
            // A picture that is already leaving does not come back, so each closing gets one of its own.
            key(lock.closings) {
                GlimLockScreen(
                    lock.locked,
                    stringResource(R.string.app_name),
                    stringResource(R.string.lock_unlock),
                    onUnlock,
                    hint = stringResource(R.string.lock_title),
                    mark = logoMark(context),
                    scene = c.look.lockScene,
                    refusals = lock.refusals,
                )
            }
        }
    }
}
