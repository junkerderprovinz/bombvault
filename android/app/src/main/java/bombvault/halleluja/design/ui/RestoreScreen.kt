package bombvault.halleluja.design.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.width
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.EngineState
import bombvault.halleluja.design.R
import bombvault.halleluja.design.ShizukuState
import bombvault.halleluja.design.model.Part
import bombvault.halleluja.design.model.PhoneRecord
import bombvault.halleluja.design.model.RestoreUi
import bombvault.halleluja.design.model.Scope
import bombvault.halleluja.design.model.Sheet
import io.github.junkerderprovinz.glimstone.GlimArt
import io.github.junkerderprovinz.glimstone.GlimArtData
import io.github.junkerderprovinz.glimstone.GlimCard
import io.github.junkerderprovinz.glimstone.GlimEmptyState
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimPictures
import io.github.junkerderprovinz.glimstone.GlimProgressBar
import io.github.junkerderprovinz.glimstone.GlimSkeletonRow
import io.github.junkerderprovinz.glimstone.GlimSwitch
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme
import kotlinx.coroutines.launch

private const val FIRST_APPS = 4

@Composable
fun RestoreScreen(c: AppController, host: HostState) = TabPage(c, stringResource(R.string.ui_tab_restore), FAB_ROOM) {
    val ui by c.restore.state.collectAsState()
    if (noBackups(c, host, ui)) return@TabPage
    val run = ui.run ?: return@TabPage
    Card(stringResource(R.string.ui_card_stand), stringResource(R.string.ui_restore_tip)) {
        ActRow(whenText(run.at), GlimGlyphs.clock, listOfNotNull(contentsOf(run), run.by?.note?.ifEmpty { null }).joinToString(" · "), { c.window = Window.OneBackup }) {
            if (run.protected) OkBadge(stringResource(R.string.ui_protected))
            Btn(stringResource(R.string.ui_change), GlimGlyphs.pencil, { c.go(AppController.HISTORY) }, Modifier.snug())
        }
    }
    if (run.packages.isNotEmpty()) {
        Card(stringResource(R.string.ui_card_quick)) {
            QuickRow(c, stringResource(R.string.ui_quick_back), GlimGlyphs.restore, Lot.Lost, ui.missing.size)
            QuickRow(c, stringResource(R.string.ui_quick_newer), GlimGlyphs.updateAvailable, Lot.Newer, ui.newer.size)
        }
        Card(stringResource(R.string.ui_restore_apps)) {
            ListMarks(c, run.packages) { marked, of -> pluralStringResource(R.plurals.ui_marks_apps, of, marked, of) }
            shownApps(ui).forEach { id ->
                val label = ui.labels[id]?.label ?: id
                MarkRow(c, id, label, stored(run.versionOf(id), backupsText(ui.backupsOf(id).size)), lead = { AppIcon(id, label) }) { c.window = Window.OneApp(id, fromList = false) }
            }
            if (run.packages.size > FIRST_APPS) CardActions { AllAppsButton(c, run.packages.size) }
        }
    }
    val hint = { c.say(R.string.ui_tap_hold_hint) }
    if (run.folders.isNotEmpty()) {
        Card(stringResource(R.string.ui_restore_folders)) {
            ListMarks(c, run.folders.map { it.setId }) { marked, of -> pluralStringResource(R.plurals.ui_marks_folders, of, marked, of) }
            run.folders.forEach { f -> MarkRow(c, f.setId, f.name, sizeOf(f.bytes), opens = false, lead = { Tile(GlimGlyphs.folder) }, onOpen = hint) }
        }
    }
    val networks = ui.wifi.lastBackup > 0
    if (networks || ui.records.isNotEmpty()) {
        Card(stringResource(R.string.ui_group_phone)) {
            ListMarks(c, listOfNotNull(RestoreUi.WIFI.takeIf { networks }) + ui.records.keys.map { it.engine }) { marked, of -> pluralStringResource(R.plurals.ui_marks_phone, of, marked, of) }
            if (networks) MarkRow(c, RestoreUi.WIFI, stringResource(R.string.ui_wifi_name), timeAgo(ui.wifi.lastBackup), opens = false, lead = { Tile(WifiGlyph) }, onOpen = hint)
            ui.records.forEach { (r, last) -> MarkRow(c, r.engine, stringResource(r.label), timeAgo(last.at), opens = false, lead = { Tile(recordGlyph(r)) }, onOpen = hint) }
        }
    }
}

/** The release of an app in a backup, where the backup knows it, and then [more]. */
@Composable
fun stored(version: String, more: String): String = if (version.isEmpty()) more else stringResource(R.string.ui_app_version, version) + " · " + more

private fun shownApps(ui: RestoreUi): List<String> = ui.run?.packages.orEmpty().sortedBy { (ui.labels[it]?.label ?: it).lowercase() }.take(FIRST_APPS)

/** Shows why there is no backup to choose from, and returns whether it did. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun noBackups(c: AppController, host: HostState, ui: RestoreUi, empty: Boolean = ui.runs.isEmpty()): Boolean {
    when {
        host.access.engine == EngineState.Running && ui.problem != null -> {
            GlimNotice(
                stringResource(R.string.ui_restore_fail) + " " + stringResource(R.string.ui_restore_fail_sub), tone = GlimNoticeTone.Fail,
            )
            GlimEmptyState(stringResource(R.string.ui_restore_nolink), art = GlimPictures.emptyDrives, hint = stringResource(R.string.ui_restore_nolink_sub)) {
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space4, Alignment.CenterHorizontally),
                    verticalArrangement = Arrangement.spacedBy(GlimMetrics.space4),
                ) {
                    Btn(stringResource(R.string.ui_check_storage), GlimGlyphs.tabStorage, { c.go(AppController.STORAGE) })
                    Btn(stringResource(R.string.ui_try_again), GlimGlyphs.retry, { c.scope.launch { c.restore.refresh() } }, main = true)
                }
            }
        }
        host.access.engine != EngineState.Running || !ui.loaded -> repeat(2) { GlimCard { Column { repeat(3) { GlimSkeletonRow(index = it) } } } }
        empty -> GlimEmptyState(stringResource(R.string.ui_restore_empty), art = GlimPictures.emptyBackups, hint = stringResource(R.string.ui_restore_empty_sub)) {
            Btn(stringResource(R.string.ui_restore_to_backup), GlimGlyphs.shieldOn, { c.go(AppController.BACKUP) }, main = true, key = true)
        }
        else -> return false
    }
    return true
}

@Composable
fun RestoreMarked(c: AppController) =
    Btn(stringResource(R.string.ui_restore_btn), GlimGlyphs.restore, { c.restore.open(Scope.Picked, c.marked.selected.toSet()) }, main = true)

@Composable
fun BoxScope.RestoreFab(c: AppController) {
    val ui by c.restore.state.collectAsState()
    val run = ui.run ?: return
    Fab(
        stringResource(R.string.ui_restore_all), GlimGlyphs.restore,
        listOfNotNull(
            FabEntry(stringResource(R.string.ui_restore_all_apps), GlimGlyphs.tabApps) { c.restore.open(Scope.Apps) }.takeIf { run.packages.isNotEmpty() },
            FabEntry(stringResource(R.string.ui_restore_all_folders), GlimGlyphs.files) { c.restore.open(Scope.Folders) }.takeIf { run.folders.isNotEmpty() },
            FabEntry(stringResource(R.string.ui_restore_all), GlimGlyphs.restore, main = true) { c.restore.open(Scope.All) },
        ),
    )
}

@Composable
private fun partName(part: Part) = stringResource(
    when (part) {
        Part.App -> R.string.ui_part_app
        Part.Data -> R.string.ui_part_data
        Part.Protected -> R.string.ui_part_prot
        Part.Shared -> R.string.ui_part_shared
        Part.Media -> R.string.ui_part_media
    },
)

@Composable
private fun partTip(part: Part) = stringResource(
    when (part) {
        Part.App -> R.string.ui_part_app_sub
        Part.Data -> R.string.ui_part_data_sub
        Part.Protected -> R.string.ui_part_prot_sub
        Part.Shared -> R.string.ui_part_shared_sub
        Part.Media -> R.string.ui_part_media_sub
    },
)

private fun partGlyph(part: Part) = when (part) {
    Part.App -> GlimGlyphs.install
    Part.Data -> GlimGlyphs.database
    Part.Protected -> GlimGlyphs.shieldOn
    Part.Shared -> GlimGlyphs.files
    Part.Media -> GlimGlyphs.fileVideo
}

/** Asks what comes back and where it goes, and then shows how the restore gets on. */
@Composable
fun RestoreSheet(c: AppController, sheet: Sheet) {
    val ui by c.restore.state.collectAsState()
    val at = ui.run?.let { whenInText(it.at) }.orEmpty()
    val what = when (sheet.scope) {
        Scope.All -> stringResource(R.string.ui_sheet_all, at)
        Scope.Apps -> stringResource(R.string.ui_sheet_apps, at)
        Scope.Folders -> stringResource(R.string.ui_sheet_folders, at)
        Scope.Picked -> pluralStringResource(R.plurals.ui_sheet_picked, sheet.count, sheet.count, at)
    }
    val go: () -> Unit = {
        c.marked.clear()
        c.restoreGo()
    }
    val close = c.restore::close
    val host by c.host.state.collectAsState()
    val root by c.root.state.collectAsState()
    when (sheet.phase) {
        Sheet.Phase.Choose -> BottomSheet(
            stringResource(R.string.ui_restore_btn), close, sub = what, picture = PhonePictures.alone,
            actions = { leave ->
                Btn(stringResource(R.string.ui_cancel), GlimGlyphs.close, leave)
                Btn(stringResource(R.string.ui_restore_btn), GlimGlyphs.restore, if (sheet.ready) go else null, main = true)
            },
        ) {
            // Shizuku lets the messages in without anyone standing in for the SMS app.
            if (sheet.records.any { it.part == PhoneRecord.Messages.engine } && !root.on && host.access.shizuku != ShizukuState.Ready) {
                GlimNotice(stringResource(R.string.ui_sms_note))
            }
            if (sheet.unfit.isNotEmpty() && sheet.target == null && Part.App in sheet.parts) Unfit(sheet.unfit.map { ui.labels[it]?.label ?: it })
            if (sheet.packages.isNotEmpty()) Parts(c, sheet, ui.root)
            if (sheet.packages.isNotEmpty() || sheet.folders.isNotEmpty()) Target(c, sheet)
            if (sheet.packages.isNotEmpty()) DeviceIds(c, sheet, ui.root)
        }
        Sheet.Phase.Running -> BottomSheet(stringResource(R.string.ui_restoring), close, sub = what) {
            GlimProgressBar(sheet.percent.takeIf { it > 0 }?.let { it / 100f }, stringResource(R.string.ui_restoring))
            GlimText(stringResource(R.string.ui_percent, sheet.percent), step = GlimTextStep.Subline, color = GlimTheme.colors.stoneTextSub)
        }
        Sheet.Phase.Error -> Outcome(
            GlimPictures.statusFail, stringResource(R.string.ui_restored_partly), sheet.problem ?: stringResource(R.string.ui_restore_failed_sub), close,
            actions = { leave ->
                Btn(stringResource(R.string.ui_close), GlimGlyphs.close, leave)
                if (sheet.ready) Btn(stringResource(R.string.ui_try_again), GlimGlyphs.retry, go, main = true)
            },
        )
        Sheet.Phase.Partly -> Outcome(
            GlimPictures.statusWarn, stringResource(R.string.ui_restored_almost), stringResource(R.string.ui_sms_missing), close, stringResource(R.string.ui_sms_missing_sub),
            actions = { leave ->
                Btn(stringResource(R.string.ui_close), GlimGlyphs.close, leave)
                Btn(stringResource(R.string.ui_try_again), GlimGlyphs.retry, go, main = true)
            },
        )
        Sheet.Phase.Done -> Outcome(
            GlimPictures.statusOk, stringResource(R.string.ui_restored),
            when {
                sheet.packages.isNotEmpty() && sheet.deviceIds && sheet.target == null -> stringResource(R.string.ui_restored_restart)
                sheet.smsBack && host.smsApp.isNotEmpty() -> stringResource(R.string.ui_sms_back, host.smsApp)
                else -> what
            },
            close,
            actions = { leave -> Btn(stringResource(R.string.ui_close), GlimGlyphs.close, leave, main = true) },
        )
    }
}

/** Names the apps this phone cannot run and where to get them instead. */
@Composable
fun Unfit(names: List<String>) = GlimNotice(stringResource(R.string.ui_unfit, names.sorted().joinToString(", ")), tone = GlimNoticeTone.Warn)

@Composable
private fun Outcome(art: GlimArtData, title: String, text: String, close: () -> Unit, hint: String? = null, actions: @Composable (() -> Unit) -> Unit) =
    BottomSheet(title, close, actions = actions) {
        Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(GlimMetrics.space5)) {
            GlimArt(art, Modifier.width(96.dp))
            if (hint != null) GlimText(text)
            GlimText(hint ?: text, step = GlimTextStep.Subline, color = GlimTheme.colors.stoneTextSub)
        }
    }

@Composable
private fun Parts(c: AppController, sheet: Sheet, root: Boolean) {
    GroupHead(stringResource(R.string.ui_restore_what))
    Part.entries.forEach { part ->
        val allowed = root || part == Part.App
        val enabled = allowed && part in sheet.held
        TipRow(
            partName(part), partTip(part), partGlyph(part),
            sub = if (!allowed) stringResource(R.string.ui_needs_root) else if (!enabled) stringResource(R.string.ui_part_not_held) else null,
            picked = part in sheet.parts, enabled = enabled, onClick = { c.restore.togglePart(part) },
        )
    }
}

@Composable
private fun Target(c: AppController, sheet: Sheet) {
    GroupHead(stringResource(R.string.ui_where))
    val target = sheet.target
    TipRow(target ?: stringResource(R.string.ui_where_origin), if (target == null) stringResource(R.string.ui_where_origin_tip) else null, GlimGlyphs.folder) {
        if (target != null) GlyphBtn(GlimGlyphs.undo, stringResource(R.string.ui_reset), { c.restore.target(null) })
        Btn(stringResource(R.string.ui_change), GlimGlyphs.pencil, { c.window = Window.PickFolder(FolderUse.Restore) })
    }
}

@Composable
private fun DeviceIds(c: AppController, sheet: Sheet, root: Boolean) {
    // Files in a folder leave the installed apps as they are.
    val enabled = root && sheet.target == null
    GroupHead(stringResource(R.string.ui_advanced))
    val name = stringResource(R.string.ui_devid)
    TipRow(name, stringResource(R.string.ui_devid_tip), GlimGlyphs.hash, sub = if (root) null else stringResource(R.string.ui_needs_root), enabled = enabled) {
        Box { GlimSwitch(name, sheet.deviceIds && enabled, if (enabled) ({ c.restore.toggleDeviceIds() }) else null, hideLabel = true) }
    }
}
