package bombvault.halleluja.design.ui

import androidx.compose.runtime.setValue
import androidx.compose.runtime.getValue
import androidx.activity.compose.BackHandler
import androidx.compose.animation.Crossfade
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.R
import bombvault.halleluja.design.model.Theme
import io.github.junkerderprovinz.glimstone.GlimBottomNav
import io.github.junkerderprovinz.glimstone.GlimChoice
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimPictures
import io.github.junkerderprovinz.glimstone.GlimStoneTheme
import io.github.junkerderprovinz.glimstone.GlimTab
import io.github.junkerderprovinz.glimstone.GlimToastHost
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.GlimTour
import io.github.junkerderprovinz.glimstone.GlimTourStep
import io.github.junkerderprovinz.glimstone.rememberGlimTourState

@Composable
fun AppRoot(c: AppController) {
    val host by c.host.state.collectAsState()
    val dark = when (c.theme) {
        Theme.Light -> false
        Theme.Dark -> true
        Theme.System -> isSystemInDarkTheme()
    }
    GlimStoneTheme(dark = dark, oled = host.oled) {
        val colors = GlimTheme.colors
        val tabs = c.tabs(host.servers)
        val top = c.route.substringBefore('/')
        val route = when {
            c.route == "" -> tabs.first()
            top == AppController.WELCOME -> c.route
            top !in tabs -> tabs.first()
            else -> c.route
        }
        val tour = rememberGlimTourState()
        Box(Modifier.fillMaxSize().background(colors.stoneGround)) {
            if (route == AppController.WELCOME) {
                WelcomeScreen(c)
            } else {
                BackHandler(enabled = route.contains('/')) { c.back() }
                Column(Modifier.fillMaxSize()) {
                    Box(Modifier.weight(1f)) {
                        Crossfade(route, animationSpec = tween(GlimTheme.motion.pageDur), label = "page") { r -> Page(c, r, tour) }
                        GlimToastHost(c.toasts, Modifier.align(Alignment.BottomCenter).padding(bottom = 8.dp), dismissLabel = stringResource(R.string.ui_close))
                    }
                    GlimBottomNav(
                        tabs.map { tabOf(it) },
                        route.substringBefore('/'),
                        { c.go(it) },
                    )
                }
                val steps = c.tour.map { tourStep(it) }
                GlimTour(tour, steps, open = steps.isNotEmpty() && route == AppController.SETTINGS, onClose = c::endTour)
            }
        }
    }
}

@Composable
private fun tabOf(id: String): GlimTab = when (id) {
    AppController.BACKUP -> GlimTab(id, stringResource(R.string.ui_tab_backup), GlimGlyphs.shieldOn)
    AppController.RESTORE -> GlimTab(id, stringResource(R.string.ui_tab_restore), GlimGlyphs.restore)
    AppController.SERVER -> GlimTab(id, stringResource(R.string.ui_tab_server), GlimGlyphs.server)
    else -> GlimTab(id, stringResource(R.string.ui_tab_settings), GlimGlyphs.gear)
}

@Composable
private fun tourStep(key: String): GlimTourStep = when (key) {
    "storage" -> GlimTourStep(stringResource(R.string.ui_tour_storage_title), stringResource(R.string.ui_tour_storage), key)
    "access" -> GlimTourStep(stringResource(R.string.ui_tour_access_title), stringResource(R.string.ui_tour_access), key)
    "key" -> GlimTourStep(stringResource(R.string.ui_tour_key_title), stringResource(R.string.ui_tour_key), key)
    else -> GlimTourStep(stringResource(R.string.ui_tour_server_title), stringResource(R.string.ui_tour_server), key)
}

@Composable
private fun Page(c: AppController, route: String, tour: io.github.junkerderprovinz.glimstone.GlimTourState) {
    when (route.substringBefore('/')) {
        AppController.BACKUP -> BackupScreen(c)
        AppController.RESTORE -> RestoreScreen(c)
        AppController.SERVER -> ServerScreen(c)
        else -> SettingsScreen(c, route, tour)
    }
}

/** A page that scrolls, with the room the screens keep round their cards. */
@Composable
fun Scrolling(modifier: Modifier = Modifier, bottom: androidx.compose.ui.unit.Dp = 16.dp, content: @Composable () -> Unit) {
    Column(
        modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(start = 16.dp, end = 16.dp, top = 16.dp, bottom = bottom),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) { content() }
}

@Composable
private fun WelcomeScreen(c: AppController) {
    var phone by remember { mutableStateOf(false) }
    var server by remember { mutableStateOf(false) }
    Column(Modifier.fillMaxSize().padding(20.dp)) {
        Column(Modifier.weight(1f).verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(16.dp)) {
            Text(stringResource(R.string.app_name), style = Txt.title)
            Text(stringResource(R.string.ui_welcome_title), style = Txt.status)
            Text(stringResource(R.string.ui_welcome_sub), style = Txt.sub)
            GlimChoice(
                stringResource(R.string.ui_welcome_phone), { phone = !phone }, Modifier.fillMaxWidth(),
                sub = stringResource(R.string.ui_welcome_phone_sub), art = GlimPictures.choiceAlone, stacked = true, selected = phone,
            )
            GlimChoice(
                stringResource(R.string.ui_welcome_server), { server = !server }, Modifier.fillMaxWidth(),
                sub = stringResource(R.string.ui_welcome_server_sub), art = GlimPictures.choiceServer, stacked = true, selected = server,
            )
        }
        Column(Modifier.fillMaxWidth().padding(top = 12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            BigButton(stringResource(R.string.ui_next), if (phone || server) ({ c.welcomeDone(phone, server) }) else null)
            QuietButton(stringResource(R.string.ui_skip), c::skipWelcome, Modifier.fillMaxWidth(), accentText = true)
        }
    }
}
