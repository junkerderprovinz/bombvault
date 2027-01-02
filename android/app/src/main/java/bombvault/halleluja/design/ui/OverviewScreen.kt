package bombvault.halleluja.design.ui

import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.EngineState
import bombvault.halleluja.design.R
import bombvault.halleluja.design.Server
import bombvault.halleluja.design.engine.PlaceRoom
import bombvault.halleluja.design.model.BackupUi
import bombvault.halleluja.design.model.Hero
import bombvault.halleluja.design.model.OpenPoint
import bombvault.halleluja.design.model.PhoneRecord
import bombvault.halleluja.design.model.ScheduleModel
import bombvault.halleluja.design.model.ServerUi
import bombvault.halleluja.design.model.justBackedUp
import bombvault.halleluja.design.model.percent
import bombvault.halleluja.design.model.report
import bombvault.halleluja.design.model.soonest
import io.github.junkerderprovinz.glimstone.GlimBusyRing
import io.github.junkerderprovinz.glimstone.GlimCard
import io.github.junkerderprovinz.glimstone.GlimEmptyState
import io.github.junkerderprovinz.glimstone.GlimFieldRow
import io.github.junkerderprovinz.glimstone.GlimGlyph
import io.github.junkerderprovinz.glimstone.GlimGlyphData
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimPictures
import io.github.junkerderprovinz.glimstone.GlimProgressBar
import io.github.junkerderprovinz.glimstone.GlimRowTone
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.GlimType
import io.github.junkerderprovinz.glimstone.LocalGlimColors
import io.github.junkerderprovinz.glimstone.accentGlyph
import io.github.junkerderprovinz.glimstone.glimOutline
import io.github.junkerderprovinz.glimstone.glimSurface
import io.github.junkerderprovinz.glimstone.glimType
import io.github.junkerderprovinz.glimstone.statusFailBg
import io.github.junkerderprovinz.glimstone.statusOkBg
import io.github.junkerderprovinz.glimstone.statusWarnBg

@Composable
fun OverviewScreen(c: AppController, host: HostState) = TabPage(c, stringResource(R.string.ui_tab_overview)) {
    if (!c.phoneMode && host.servers.isEmpty()) {
        GlimEmptyState(stringResource(R.string.ui_setup_none), art = GlimPictures.emptyBackups, hint = stringResource(R.string.ui_setup_none_sub)) {
            Btn(stringResource(R.string.ui_pair_server), GlimGlyphs.link, { c.go(AppController.PAIR) }, Modifier.fillMaxWidth(), key = true)
            Btn(stringResource(R.string.ui_move), GlimGlyphs.phone, c::startMove, Modifier.fillMaxWidth(), key = true)
            Btn(stringResource(R.string.ui_welcome_phone), GlimGlyphs.phone, c::addPhone, Modifier.fillMaxWidth(), main = true, key = true)
        }
        return@TabPage
    }
    val backup by c.backup.state.collectAsState()
    if (c.phoneMode) HeroCard(c, host, backup)
    NeedsCard(c, host.servers)
    if (c.phoneMode) {
        if (host.access.engine == EngineState.Running && backup.hero == Hero.Running) RunCard(c, backup)
        Card(stringResource(R.string.ui_card_next)) {
            GlimFieldRow(stringResource(R.string.ui_plan_main), if (c.scheduleOn) nextRunText(c) else stringResource(R.string.ui_off))
            c.plans.forEach { p -> GlimFieldRow(p.name, if (p.nextRun > 0) nextText(p.nextRun) else p.timing?.let { timingText(it) }.orEmpty()) }
        }
        LastCard(c)
        StorageCard(c)
    }
    if (host.servers.isNotEmpty()) {
        Card(stringResource(R.string.ui_tab_server)) {
            Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space4)) { host.servers.forEachIndexed { i, server -> InstanceCard(c, server, i) } }
        }
    }
}

@Composable
private fun HeroCard(c: AppController, host: HostState, ui: BackupUi) {
    val engine = host.access.engine
    when {
        engine == EngineState.Failed -> StatusCard(GlimRowTone.Fail, stringResource(R.string.ui_engine_failed), host.access.detail)
        engine != EngineState.Running || !ui.loaded -> StatusCard(GlimRowTone.Idle, stringResource(R.string.ui_engine_wait), stringResource(R.string.ui_engine_wait_sub))
        else -> {
            if (ui.problem != null) GlimNotice(stringResource(R.string.ui_engine_problem), tone = GlimNoticeTone.Warn)
            when (ui.hero) {
                Hero.NoStorage -> StatusCard(GlimRowTone.Warn, stringResource(R.string.ui_hero_nostorage), stringResource(R.string.ui_hero_nostorage_sub)) {
                    CardActions(GlimMetrics.space5) { Btn(stringResource(R.string.ui_hero_nostorage_go), GlimGlyphs.tabStorage, { c.go(AppController.STORAGE) }, main = true, key = true) }
                }
                Hero.NoAccess -> StatusCard(GlimRowTone.Warn, stringResource(R.string.ui_hero_noaccess), stringResource(R.string.ui_hero_noaccess_sub)) {
                    CardActions(GlimMetrics.space5) { Btn(stringResource(R.string.ui_hero_noaccess_go), GlimGlyphs.tabSecurity, { c.go(AppController.ACCESS) }, main = true, key = true) }
                }
                Hero.Running -> StatusCard(
                    GlimRowTone.Active, stringResource(R.string.ui_hero_running),
                    ui.going?.let { stringResource(R.string.ui_started, timeAgoInText(it.startedAt)) }.orEmpty(), nextLine(c),
                )
                Hero.Failed -> StatusCard(GlimRowTone.Fail, stringResource(R.string.ui_hero_failed), (ui.run.failures.firstOrNull() ?: ui.last?.failure)?.let { reasonOf(it) } ?: stringResource(R.string.ui_hero_failed_sub), nextLine(c)) {
                    CardActions(GlimMetrics.space5) { Btn(stringResource(R.string.ui_try_again), GlimGlyphs.retry, c::backupNow, main = true, key = true) }
                }
                Hero.Empty -> GlimCard {
                    Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(GlimMetrics.space6)) {
                        PictureHead(GlimPictures.emptyBackups, stringResource(R.string.ui_hero_empty), sub = stringResource(R.string.ui_hero_empty_sub))
                        Btn(stringResource(R.string.ui_backup_now), GlimGlyphs.backupNow, c::backupNow, Modifier.padding(top = GlimMetrics.space2).wideOnPhone(), main = true, key = true)
                    }
                }
                Hero.Done -> {
                    val fresh = justBackedUp(ui.lastBackup, System.currentTimeMillis() / 1000)
                    StatusCard(
                        GlimRowTone.Ok, stringResource(if (fresh) R.string.ui_hero_fresh else R.string.ui_hero_done),
                        stringResource(R.string.ui_hero_done_sub, timeAgoInText(ui.lastBackup)), nextLine(c),
                    )
                }
            }
        }
    }
}

/** How something stands: its mark, and beside that one large line over the smaller [lines]. */
@Composable
fun StatusCard(tone: GlimRowTone, title: String, vararg lines: String, more: (@Composable () -> Unit)? = null) = GlimCard(Modifier.fillMaxWidth()) {
    Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space5)) {
        Row(horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space6), verticalAlignment = Alignment.CenterVertically) {
            StatusMark(tone)
            Column(Modifier.weight(1f).heightIn(min = 40.dp), verticalArrangement = Arrangement.spacedBy(GlimMetrics.space1, Alignment.CenterVertically)) {
                GlimText(title, step = GlimTextStep.Status, weight = GlimType.strong)
                lines.filter { it.isNotEmpty() }.forEach { GlimText(it, step = GlimTextStep.Subline, color = GlimTheme.colors.stoneTextSub) }
            }
        }
        more?.invoke()
    }
}

@Composable
private fun StatusMark(tone: GlimRowTone) {
    val c = GlimTheme.colors
    val ground = when (tone) {
        GlimRowTone.Ok -> c.statusOkBg
        GlimRowTone.Warn -> c.statusWarnBg
        GlimRowTone.Fail -> c.statusFailBg
        GlimRowTone.Active -> c.accentSoft
        GlimRowTone.Idle -> c.stoneSurface2
    }
    Box(Modifier.size(40.dp).background(ground, CircleShape), contentAlignment = Alignment.Center) {
        when (tone) {
            GlimRowTone.Ok -> GlimGlyph(GlimGlyphs.check, size = 20.dp, color = c.statusOkText)
            GlimRowTone.Warn -> GlimGlyph(GlimGlyphs.warning, size = 20.dp, color = c.statusWarnText)
            GlimRowTone.Fail -> GlimGlyph(GlimGlyphs.warning, size = 20.dp, color = c.statusFailText)
            GlimRowTone.Active -> GlimGlyph(GlimGlyphs.backupNow, size = 20.dp, color = c.accentGlyph)
            GlimRowTone.Idle -> GlimBusyRing(delayMillis = 0)
        }
    }
}

/** When the main plan runs next, or how often until the engine says when. */
@Composable
fun nextRunText(c: AppController): String = c.nextRun?.let { nextText(it) } ?: timingText(c.timing)

@Composable
fun nextRunInText(c: AppController): String = c.nextRun?.let { nextInText(it) } ?: timingInText(c.timing)

@Composable
private fun nextLine(c: AppController): String {
    val next = soonest(c.nextRun, c.plans)?.let { nextInText(it) } ?: if (c.scheduleOn) timingInText(c.timing) else null
    return if (next != null) stringResource(R.string.ui_next_line, next, conditionsText(c)) else stringResource(R.string.ui_sched_off)
}

/** The backup that runs now, how far it is and the way to stop it. */
@Composable
fun RunCard(c: AppController, ui: BackupUi) = Card(stringResource(R.string.ui_job_running)) {
    val name = when (val plan = ui.going?.plan) {
        null -> stringResource(R.string.ui_event_backup)
        "" -> stringResource(R.string.ui_by_hand)
        ScheduleModel.NAME -> stringResource(R.string.ui_plan_main)
        else -> plan
    }
    val now = if (ui.run.running) {
        ui.apps.firstOrNull { it.packageName == ui.run.current }?.label ?: ui.run.current
    } else {
        ui.folders.filter { it.set in ui.filesRunning }.joinToString(", ") { it.name }
    }
    val percent = if (ui.run.running) ui.run.percent() else null
    ListRow(name, glyph = GlimGlyphs.backupNow, sub = now.ifEmpty { null })
    GlimProgressBar(percent?.let { it / 100f }, stringResource(R.string.ui_hero_running), Modifier.padding(vertical = GlimMetrics.space3))
    Row(verticalAlignment = Alignment.CenterVertically) {
        GlimText(percent?.let { stringResource(R.string.ui_percent, it) }.orEmpty(), Modifier.weight(1f), GlimTextStep.Subline, color = GlimTheme.colors.stoneTextSub)
        Btn(stringResource(R.string.ui_cancel), GlimGlyphs.stop, { c.cancelBackup() })
    }
}

private class Need(val text: String, val urgent: Boolean, val verb: String, val glyph: GlimGlyphData, val act: () -> Unit)

/** What waits for the person, one row each. The card is there only while something does. */
@Composable
private fun NeedsCard(c: AppController, servers: List<Server>) {
    val points by c.openPoints.points.collectAsState(c.openPoints.current())
    val open = stringResource(R.string.ui_open)
    fun toServer(id: String) {
        c.serverAt = servers.indexOfFirst { it.id == id }.coerceAtLeast(0)
        c.go(AppController.SERVER)
    }
    val needs = points.map { point ->
        when (point) {
            is OpenPoint.SignedOut -> Need(stringResource(R.string.cloud_signed_out), true, stringResource(R.string.cloud_again), GlimGlyphs.unlock) { c.go(AppController.SIGN_IN_AGAIN) }
            OpenPoint.CardMissing -> Need(stringResource(R.string.ui_need_card), true, open, GlimGlyphs.forward) { c.go(AppController.STORAGE) }
            OpenPoint.KeyNotWritten -> Need(stringResource(R.string.ui_need_key), false, open, GlimGlyphs.forward) { c.go(AppController.KEY) }
            OpenPoint.BatteryOptimised -> Need(stringResource(R.string.ui_need_battery), false, open, GlimGlyphs.forward) { c.go(AppController.ACCESS) }
            is OpenPoint.StorageFull -> Need(stringResource(R.string.ui_need_storage), false, stringResource(R.string.ui_clean), GlimGlyphs.prune) { c.window = Window.Cleanup }
            is OpenPoint.NotAllowed -> {
                val names = PhoneRecord.entries.filter { it in point.records }.map { stringResource(it.label) } + listOfNotNull(if (point.files) stringResource(R.string.ui_card_folders) else null)
                Need(stringResource(R.string.ui_need_allow, names.joinToString(", ")), false, stringResource(R.string.ui_allow), GlimGlyphs.check, c::allowAsked)
            }
            is OpenPoint.ServerJobFailed -> Need(stringResource(R.string.ui_need_job, point.server), true, open, GlimGlyphs.forward) {
                if (c.phoneMode) c.go(AppController.HISTORY) else toServer(point.serverId)
            }
        }
    } + servers.filter { c.serverUi(it) is ServerUi.Unreachable }.map { server ->
        Need(stringResource(R.string.ui_need_server, server.name), false, open, GlimGlyphs.forward) { toServer(server.id) }
    }
    if (needs.isEmpty()) return
    Card(stringResource(R.string.ui_card_needs)) {
        needs.forEach { n ->
            Row(Modifier.fillMaxWidth().heightIn(min = 56.dp), horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space6), verticalAlignment = Alignment.CenterVertically) {
                Count(n.urgent)
                NameAndEnd({ GlimText(n.text) }, { Btn(n.verb, n.glyph, n.act, Modifier.snug()) }, Modifier.weight(1f))
            }
        }
    }
}

@Composable
private fun Count(urgent: Boolean) {
    val c = GlimTheme.colors
    Box(Modifier.size(28.dp).glimSurface(if (urgent) c.statusFailBg else c.statusWarnBg, glimOutline(c.shape.pill)), contentAlignment = Alignment.Center) {
        GlimText("1", step = GlimTextStep.Subline, weight = GlimType.strong, color = if (urgent) c.statusFailText else c.statusWarnText)
    }
}

@Composable
private fun LastCard(c: AppController) {
    val ui by c.restore.state.collectAsState()
    val run = ui.runs.firstOrNull() ?: return
    Card(stringResource(R.string.ui_card_last)) {
        val by = run.by?.takeIf { !it.running }
        GlimFieldRow(stringResource(R.string.ui_last_start), whenText(by?.startedAt ?: run.at))
        if (by != null) GlimFieldRow(stringResource(R.string.ui_last_took), durationText(by.seconds))
        GlimFieldRow(stringResource(R.string.ui_last_saved), savedBy(run))
        // A storage that counts no files leaves all three at zero.
        if (by != null && by.filesNew + by.filesChanged + by.filesRemoved > 0) {
            GlimText(stringResource(R.string.ui_last_changes), Modifier.padding(top = GlimMetrics.space4), GlimTextStep.Meta, color = GlimTheme.colors.stoneTextMuted)
            GlimFieldRow(stringResource(R.string.ui_last_new), filesText(by.filesNew))
            GlimFieldRow(stringResource(R.string.ui_last_changed), filesText(by.filesChanged))
            GlimFieldRow(stringResource(R.string.ui_last_removed), filesText(by.filesRemoved))
        }
    }
}

@Composable
private fun StorageCard(c: AppController) = Card(stringResource(R.string.ui_set_storage)) {
    val room by c.room.state.collectAsState()
    StorageConn(c, room) {
        if (room.full) IconBtn(stringResource(R.string.ui_clean), GlimGlyphs.prune, { c.window = Window.Cleanup })
        IconBtn(stringResource(R.string.ui_open), GlimGlyphs.eye, { c.go(AppController.STORAGE) })
    }
}

/** The place of the backups as a connected place: where it is, whether it answers and how full it is. */
@Composable
fun StorageConn(c: AppController, room: PlaceRoom, acts: (@Composable RowScope.() -> Unit)? = null) {
    val storage = c.storageChoice
    val colors = GlimTheme.colors
    val name = storage?.label?.substringBefore('/') ?: stringResource(R.string.ui_set_storage_none)
    Conn(
        name, colors.accent,
        mark = { GlimGlyph(if (storage == null || storage.kind == "local") GlimGlyphs.local else GlimGlyphs.cloud, size = 30.dp, color = colors.accentContrast) },
        end = { if (storage == null) OpenBadge() else if (room.percent != null) OkBadge(stringResource(R.string.ui_stor_reachable)) },
        acts = acts,
    ) {
        if (storage == null) {
            GlimText(stringResource(R.string.ui_hero_nostorage_sub), step = GlimTextStep.Subline, color = colors.stoneTextSub)
        } else {
            Mono(storage.label.substringAfter('/', storage.label))
            FillBar(room)
            roomText(room)?.let { GlimText(it, step = GlimTextStep.Subline, color = colors.stoneTextSub) }
        }
    }
}

/** A path or an address, in the monospaced face. */
@Composable
fun Mono(text: String) = Text(
    text,
    maxLines = 2,
    style = glimType(GlimMetrics.textSubline, 0f, color = GlimTheme.colors.stoneTextSub).copy(fontFamily = FontFamily.Monospace),
)

/** How much room the place of the backups has left, or null while it cannot say. */
@Composable
fun roomText(room: PlaceRoom): String? {
    val free = sizeOf(room.free ?: return null)
    return if (room.full) stringResource(R.string.ui_stor_full, room.percent!!, free) else stringResource(R.string.ui_stor_free, free)
}

/** How full the place of the backups is, in the colour of a failure once it is nearly full. */
@Composable
fun FillBar(room: PlaceRoom) {
    val percent = room.percent ?: return
    val colors = GlimTheme.colors
    CompositionLocalProvider(LocalGlimColors provides if (room.full) colors.copy(accent = colors.statusFailSolid) else colors) {
        GlimProgressBar(percent / 100f, roomText(room).orEmpty(), Modifier.padding(bottom = GlimMetrics.space3))
    }
}

/** A paired instance as GlimStone draws one: the logo on its strip, name and state, what and where it is, how much of it is protected, and the foot with its last backup and the way in. */
@Composable
private fun InstanceCard(c: AppController, server: Server, index: Int) = Hued {
    val ui = c.serverUi(server)
    val colors = GlimTheme.colors
    val sub = colors.stoneTextSub
    Conn(
        server.name, colors.accent,
        mark = { Image(painterResource(R.drawable.logo_mono), null, Modifier.height(40.dp), colorFilter = ColorFilter.tint(colors.accentContrast)) },
        end = { ReachBadge(ui) },
        acts = {
            val note = when (ui) {
                is ServerUi.Ready -> ui.report.view.runs.firstOrNull()?.let { stringResource(R.string.ui_move_last, whenInText(it.at)) }
                is ServerUi.Unreachable -> server.seen.takeIf { it > 0 }?.let { stringResource(R.string.ui_inst_seen, whenInText(it)) }
                ServerUi.Asking -> stringResource(R.string.ui_server_checking)
            }
            GlimText(note.orEmpty(), Modifier.weight(1f), GlimTextStep.Subline, color = sub)
            IconBtn(stringResource(R.string.ui_open), GlimGlyphs.eye, {
                c.serverAt = index
                c.go(AppController.SERVER)
            })
        },
    ) {
        val report = ui.report
        kindText(report)?.let { GlimText(it, step = GlimTextStep.Meta, weight = GlimType.strong, color = sub) }
        val facts = listOfNotNull(report?.version, server.url.takeIf { it.isNotEmpty() }?.let { server.origin.substringAfter("://") }).filter { it.isNotEmpty() }
        if (facts.isNotEmpty()) GlimText(facts.joinToString(" · "), step = GlimTextStep.Subline, color = sub)
        report?.shielded?.let {
            Column {
                GlimText("${it.count} / ${it.of}", weight = GlimType.strong)
                GlimText(stringResource(R.string.ui_protected), step = GlimTextStep.Meta, color = sub)
            }
        }
    }
}
