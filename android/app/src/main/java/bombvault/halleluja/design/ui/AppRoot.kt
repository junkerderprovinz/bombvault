package bombvault.halleluja.design.ui

import androidx.activity.compose.BackHandler
import androidx.compose.animation.Crossfade
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.EngineState
import bombvault.halleluja.design.PlanKeeper
import bombvault.halleluja.design.R
import bombvault.halleluja.design.model.Hero
import bombvault.halleluja.design.model.MoveStep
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
import kotlinx.coroutines.flow.drop

@Composable
fun AppRoot(c: AppController) {
    val host by c.host.state.collectAsState()
    LookTheme(c.look, c.theme.isDark(), host.oled) {
        CompositionLocalProvider(LocalLocked provides host.lock.locked) { Screens(c, host) }
    }
    FollowMove(c, host)
}

@Composable
private fun Screens(c: AppController, host: HostState) {
    val ground = GlimTheme.colors.stoneGround
    SideEffect { c.host.paintBars(ground.toArgb()) }
    Box(Modifier.fillMaxSize().background(GlimTheme.colors.stoneGround)) {
        if (c.route == AppController.WELCOME) {
            WelcomeScreen(c)
        } else {
            val backup by c.backup.state.collectAsState()
            CompositionLocalProvider(LocalInstalled provides backup.apps.map { it.packageName }.toSet()) { Shell(c, host) }
        }
    }
}

/** Brings the move back on screen when the app was closed before the person saw its end. */
@Composable
private fun FollowMove(c: AppController, host: HostState) {
    val running = host.access.engine == EngineState.Running
    LaunchedEffect(running) { if (running && !c.moving) c.move.resume() }
    val move by c.move.state.collectAsState()
    LaunchedEffect(move.step) { if (move.step == MoveStep.Run || move.step == MoveStep.Done) c.followMove() }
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
            val fab = hasFab(c, route)
            if (fab) if (route == AppController.BACKUP) BackupFab(c) else RestoreFab(c)
            GlimToastHost(
                c.toasts, Modifier.align(Alignment.BottomCenter).padding(bottom = 8.dp, end = if (fab) FAB_SIDE else 0.dp),
                dismissLabel = stringResource(R.string.ui_close),
            )
        }
        if (c.marked.active) SelectionDock(c, route) else if (!c.moving && !host.typing) GlimBottomNav(tabs.map { tabOf(it) }, route, c::go)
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

@Composable
private fun hasFab(c: AppController, route: String): Boolean {
    val restore by c.restore.state.collectAsState()
    return !c.marked.active && (route == AppController.BACKUP || route == AppController.RESTORE && restore.run != null && restore.problem == null)
}

/** Asks the engine and the servers again for as long as their pages are open. */
@Composable
private fun KeepFresh(c: AppController, host: HostState, route: String) {
    val phone = c.phoneMode && host.access.engine == EngineState.Running
    val backup by c.backup.state.collectAsState()
    LaunchedEffect(phone, host.access.files) {
        while (phone) {
            c.backup.refresh()
            delay(if (c.backup.state.value.hero == Hero.Running) 1500 else 10_000)
        }
    }
    LaunchedEffect(phone, host.access.files) {
        if (phone) c.backup.loadFolders()
    }
    LaunchedEffect(phone, host.access.files, backup.lastEnd, backup.folders.map { it.path }) {
        if (phone) c.backup.measureFolders()
    }
    LaunchedEffect(phone, c.storageChoice, backup.lastEnd) {
        if (phone) {
            c.loadPlans()
            c.room.refresh()
        }
    }
    LaunchedEffect(phone, c.storageChoice, backup.lastEnd, route == AppController.BACKUP) {
        if (phone && route == AppController.BACKUP) c.cleanup.count()
    }
    val past = route in listOf(AppController.OVERVIEW, AppController.BACKUP, AppController.RESTORE, AppController.HISTORY)
    // An app that was just removed can come back from a backup right away.
    LaunchedEffect(phone, past, backup.lastEnd, backup.apps.map { it.packageName to it.versionCode }) { if (phone && past) c.restore.refresh() }
    val remote = route in listOf(AppController.OVERVIEW, AppController.HISTORY, AppController.SERVER, AppController.SERVERS, AppController.RECEIVER)
    LaunchedEffect(phone) {
        if (phone) PlanKeeper.visits.drop(1).collect { c.planVisited() }
    }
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
        AppController.TOUR_ACCESS -> GlimTourStep(stringResource(R.string.ui_set_access), stringResource(R.string.ui_tour_access), key, open)
        AppController.TOUR_KEY -> GlimTourStep(stringResource(R.string.ui_set_key), stringResource(R.string.ui_tour_key), key, open)
        else -> GlimTourStep(stringResource(R.string.ui_set_server), stringResource(R.string.ui_tour_server), key, open)
    }
}

@Composable
private fun Page(c: AppController, host: HostState, route: String, tour: GlimTourState) {
    when (route) {
        AppController.OVERVIEW -> OverviewScreen(c, host)
        AppController.BACKUP -> BackupScreen(c, host)
        AppController.RESTORE -> RestoreScreen(c, host)
        AppController.HISTORY -> HistoryScreen(c, host)
        AppController.SERVER -> ServerScreen(c, host.servers)
        AppController.MOVE -> MoveScreen(c)
        else -> SettingsPage(c, host, route, tour)
    }
}
