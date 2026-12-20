package bombvault.halleluja.design.ui

import androidx.activity.compose.BackHandler
import androidx.compose.animation.Crossfade
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.EngineState
import bombvault.halleluja.design.R
import bombvault.halleluja.design.model.Hero
import bombvault.halleluja.design.model.MoveStep
import bombvault.halleluja.design.model.Theme
import io.github.junkerderprovinz.glimstone.GlimBottomNav
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimTab
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.GlimToastHost
import io.github.junkerderprovinz.glimstone.GlimTour
import io.github.junkerderprovinz.glimstone.GlimTourAction
import io.github.junkerderprovinz.glimstone.GlimTourState
import io.github.junkerderprovinz.glimstone.GlimTourStep
import io.github.junkerderprovinz.glimstone.rememberGlimTourState
import kotlinx.coroutines.delay

@Composable
fun AppRoot(c: AppController) {
    val host by c.host.state.collectAsState()
    val dark = when (c.theme) {
        Theme.Light -> false
        Theme.Dark -> true
        Theme.System -> isSystemInDarkTheme()
    }
    LookTheme(c.look, dark, host.oled) {
        Box(Modifier.fillMaxSize().background(GlimTheme.colors.stoneGround)) {
            if (c.route == AppController.WELCOME) WelcomeScreen(c) else Shell(c, host)
        }
    }
    FollowMove(c, host)
}

/** Brings the move back on screen when the app was closed in the middle of it. */
@Composable
private fun FollowMove(c: AppController, host: HostState) {
    val running = host.access.engine == EngineState.Running
    LaunchedEffect(running) { if (running && !c.moving) c.move.resume() }
    val move by c.move.state.collectAsState()
    LaunchedEffect(move.step) { if (move.step == MoveStep.Run) c.followMove() }
}

@Composable
private fun Shell(c: AppController, host: HostState) {
    val tabs = c.tabs(host.servers)
    val top = c.route.substringBefore('/')
    val route = if (top in tabs || top == AppController.SETTINGS || top == AppController.MOVE) c.route else AppController.OVERVIEW
    KeepFresh(c, host, route)
    BackHandler(route != AppController.OVERVIEW) { c.back() }
    BackHandler(c.marked.active) { c.marked.clear() }
    val tour = rememberGlimTourState()
    Column(Modifier.fillMaxSize()) {
        Box(Modifier.weight(1f)) {
            Crossfade(route, animationSpec = tween(GlimTheme.motion.pageDur), label = "page") { shown ->
                CompositionLocalProvider(LocalHueOrder provides remember { HueOrder() }) { Page(c, host, shown, tour) }
            }
            if (!c.marked.active) {
                when (route) {
                    AppController.BACKUP -> BackupFab(c)
                    AppController.RESTORE -> RestoreFab(c)
                }
            }
            GlimToastHost(c.toasts, Modifier.align(Alignment.BottomCenter).padding(bottom = 8.dp), dismissLabel = stringResource(R.string.ui_close))
        }
        if (c.marked.active) SelectionDock(c, route) else if (!c.moving) GlimBottomNav(tabs.map { tabOf(it) }, route, c::go)
    }
    Windows(c, host, route)
    GlimTour(
        tour,
        c.tour.map { tourStep(c, it) },
        open = route == AppController.SETTINGS && c.tour.isNotEmpty(),
        onClose = c::endTour,
        onStep = c::tourStep,
    )
}

/** Asks the engine and the servers again for as long as their pages are open. */
@Composable
private fun KeepFresh(c: AppController, host: HostState, route: String) {
    val phone = c.phoneMode && host.access.engine == EngineState.Running
    val backup by c.backup.state.collectAsState()
    LaunchedEffect(phone) {
        while (phone) {
            c.backup.refresh()
            delay(if (c.backup.state.value.hero == Hero.Running) 1500 else 10_000)
        }
    }
    LaunchedEffect(phone, host.access.files) {
        if (phone) {
            c.backup.loadFolders()
            c.loadPlans()
        }
    }
    LaunchedEffect(phone, c.storageChoice, backup.lastBackup) { if (phone) c.room.refresh() }
    val past = route in listOf(AppController.OVERVIEW, AppController.BACKUP, AppController.RESTORE, AppController.HISTORY)
    LaunchedEffect(phone, past, backup.lastBackup) { if (phone && past) c.restore.refresh() }
    val remote = route in listOf(AppController.OVERVIEW, AppController.HISTORY, AppController.SERVER, AppController.SERVERS, AppController.RECEIVER)
    LaunchedEffect(host.servers.map { it.id }, remote) {
        while (remote) {
            host.servers.forEach { c.loadServer(it) }
            delay(15_000)
        }
    }
}

@Composable
private fun tabOf(id: String): GlimTab = when (id) {
    AppController.OVERVIEW -> GlimTab(id, stringResource(R.string.ui_tab_overview), GlimGlyphs.dashboard)
    AppController.BACKUP -> GlimTab(id, stringResource(R.string.ui_tab_backup), GlimGlyphs.shieldOn)
    AppController.RESTORE -> GlimTab(id, stringResource(R.string.ui_tab_restore), GlimGlyphs.restore)
    AppController.HISTORY -> GlimTab(id, stringResource(R.string.ui_tab_history), GlimGlyphs.log)
    else -> GlimTab(id, stringResource(R.string.ui_tab_server), GlimGlyphs.server)
}

@Composable
private fun tourStep(c: AppController, key: String): GlimTourStep {
    val open = GlimTourAction(stringResource(R.string.ui_open), c::tourOpen)
    return when (key) {
        AppController.TOUR_STORAGE -> GlimTourStep(stringResource(R.string.ui_set_storage), stringResource(R.string.ui_tour_storage), key, open)
        AppController.TOUR_ACCESS -> GlimTourStep(stringResource(R.string.ui_tour_access_title), stringResource(R.string.ui_tour_access), key, open)
        AppController.TOUR_KEY -> GlimTourStep(stringResource(R.string.ui_tour_key_title), stringResource(R.string.ui_tour_key), key, open)
        else -> GlimTourStep(stringResource(R.string.ui_set_server), stringResource(R.string.ui_tour_server), key, open)
    }
}

@Composable
private fun Page(c: AppController, host: HostState, route: String, tour: GlimTourState) {
    when (route) {
        AppController.OVERVIEW -> OverviewScreen(c, host)
        AppController.BACKUP -> BackupScreen(c)
        AppController.RESTORE -> RestoreScreen(c, host)
        AppController.HISTORY -> HistoryScreen(c, host)
        AppController.SERVER -> ServerScreen(c, host.servers)
        AppController.MOVE -> MoveScreen(c)
        else -> SettingsPage(c, host, route, tour)
    }
}
