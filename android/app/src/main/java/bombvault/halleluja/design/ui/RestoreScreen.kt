package bombvault.halleluja.design.ui

import androidx.compose.runtime.getValue
import android.text.format.DateUtils
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.EngineState
import bombvault.halleluja.design.R
import bombvault.halleluja.design.model.BackupRun
import bombvault.halleluja.design.model.Part
import bombvault.halleluja.design.model.Sheet
import bombvault.halleluja.design.model.sizeText
import io.github.junkerderprovinz.glimstone.GlimArt
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimSkeletonRow
import io.github.junkerderprovinz.glimstone.GlimProgressBar
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimPictures
import io.github.junkerderprovinz.glimstone.GlimSheet
import io.github.junkerderprovinz.glimstone.GlimSheetAction
import io.github.junkerderprovinz.glimstone.GlimSwitchRow
import bombvault.halleluja.design.model.FilesModel
import kotlinx.coroutines.launch

@Composable
private fun whenText(seconds: Long): String {
    val flags = DateUtils.FORMAT_SHOW_DATE or DateUtils.FORMAT_SHOW_TIME or DateUtils.FORMAT_SHOW_WEEKDAY or DateUtils.FORMAT_ABBREV_ALL
    return DateUtils.formatDateTime(LocalContext.current, seconds * 1000, flags)
}

@Composable
fun RestoreScreen(c: AppController) {
    val ui by c.restore.state.collectAsState()
    val host by c.host.state.collectAsState()
    val engine = host.access.engine
    LaunchedEffect(engine) { if (engine == EngineState.Running) c.restore.refresh() }
    val locale = LocalConfiguration.current.locales[0]
    val hint = stringResource(R.string.ui_tap_hold_hint)
    Box {
        Scrolling(bottom = if (ui.selected.isEmpty()) 16.dp else 168.dp) {
            when {
                !ui.loaded || engine != EngineState.Running -> repeat(2) {
                    NotchCard(null) { repeat(3) { GlimSkeletonRow(index = it) } }
                }
                ui.problem != null -> {
                    GlimNotice(
                        stringResource(R.string.ui_restore_fail) + " " + stringResource(R.string.ui_restore_fail_sub), tone = GlimNoticeTone.Fail,
                        action = {
                            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            QuietButton(stringResource(R.string.ui_try_again), { c.scope.launchRefresh(c) })
                            QuietButton(stringResource(R.string.ui_check_storage), { c.go("einstellungen/speicherort") }, accentText = true)
                            }
                        },
                    )
                    Empty(GlimPictures.emptyDrives, stringResource(R.string.ui_restore_nolink), stringResource(R.string.ui_restore_nolink_sub))
                }
                ui.runs.isEmpty() -> NotchCard(null) {
                    Empty(
                        GlimPictures.emptyBackups, stringResource(R.string.ui_restore_empty), stringResource(R.string.ui_restore_empty_sub),
                        stringResource(R.string.ui_restore_to_backup),
                    ) { c.go(AppController.BACKUP) }
                }
                else -> {
                    NotchCard(stringResource(R.string.ui_card_version)) {
                        ui.runs.take(MAX_RUNS).forEachIndexed { i, run ->
                            PickRow(
                                i == ui.chosen, whenText(run.at), { c.restore.choose(i) },
                                Modifier.padding(bottom = 6.dp),
                                sub = stringResource(R.string.ui_version_sub, run.packages.size, sizeText(run.bytes, locale)),
                                trailing = { if (run.protected) Badge(stringResource(R.string.ui_protected), Mood.Ok, GlimGlyphs.shieldOn) },
                            )
                        }
                        BigButton(stringResource(R.string.ui_restore_btn), { c.restore.open(true) }, Modifier.padding(top = 6.dp))
                        Text(stringResource(R.string.ui_restore_hint), Modifier.padding(top = 10.dp, start = 8.dp, end = 8.dp), style = Txt.sub)
                    }
                    ui.run?.let { run ->
                        NotchCard(stringResource(R.string.ui_card_apps_version)) {
                            run.packages.mapNotNull { ui.labels[it] }.forEach { app ->
                                ListRow(
                                    app.label,
                                    sub = stringResource(R.string.ui_app_version, app.versionName),
                                    leading = { AppTile(app) },
                                    selected = app.packageName in ui.selected,
                                    onClick = { if (ui.selected.isEmpty()) c.toasts.show(hint) else c.restore.toggle(app.packageName) },
                                    onLongClick = { c.restore.toggle(app.packageName) },
                                )
                            }
                        }
                        RestoreGroups(c, run.packages)
                    }
                }
            }
        }
        val count = ui.run?.packages?.size ?: 0
        if (ui.selected.isNotEmpty()) {
            SelectionBar(
                ui.selected.size, ui.selected.size == count, c.restore::clearSelection,
                { c.restore.selectAll(ui.selected.size != count) }, Modifier.align(Alignment.BottomCenter),
            ) { QuietButton(stringResource(R.string.ui_restore_btn), { c.restore.open(false) }, primary = true) }
        }
    }
    RestoreSheet(c, ui.sheet, ui.run, ui.selected.size, ui.root)
}

@Composable
private fun RestoreGroups(c: AppController, packages: List<String>) {
    val restore = stringResource(R.string.ui_restore_btn)
    val folders by c.backup.state.collectAsState()
    LaunchedEffect(Unit) { c.backup.scanFiles() }
    NotchCard(stringResource(R.string.ui_group_media)) {
        ListRow(
            stringResource(R.string.ui_photos), glyph = GlimGlyphs.fileImage,
            trailing = { QuietButton(restore, { c.restoreSets(listOf(FilesModel.PHOTOS)) }) },
        )
        ListRow(
            stringResource(R.string.ui_videos), glyph = GlimGlyphs.fileVideo,
            trailing = { QuietButton(restore, { c.restoreSets(listOf(FilesModel.VIDEOS)) }) },
        )
    }
    NotchCard(stringResource(R.string.ui_group_files)) {
        if (folders.folders.isEmpty()) Text(stringResource(R.string.ui_files_none), Modifier.padding(8.dp), style = Txt.sub)
        folders.folders.forEach { f ->
            ListRow(
                f.name, glyph = GlimGlyphs.folder,
                trailing = { QuietButton(restore, { c.restoreSets(listOf(FilesModel.FOLDER_PREFIX + f.name)) }) },
            )
        }
    }
    NotchCard(stringResource(R.string.ui_group_phone)) {
        ListRow(
            stringResource(R.string.ui_wifi_name), sub = stringResource(R.string.ui_wifi_sub), glyph = GlimGlyphs.network,
            trailing = { QuietButton(restore, c::restoreWifi) },
        )
        ListRow(
            stringResource(R.string.ui_perms_name), sub = stringResource(R.string.ui_perms_sub), glyph = GlimGlyphs.tabSecurity,
            trailing = { QuietButton(restore, { c.restorePermissions(packages) }) },
        )
    }
}

private const val MAX_RUNS = 6

private fun kotlinx.coroutines.CoroutineScope.launchRefresh(c: AppController) {
    launch { c.restore.refresh() }
}

@Composable
fun Empty(art: io.github.junkerderprovinz.glimstone.GlimArtData, title: String, hint: String, action: String? = null, onAction: () -> Unit = {}) {
    Column(Modifier.fillMaxWidth().padding(8.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(6.dp)) {
        GlimArt(art, Modifier.size(180.dp))
        Text(title, style = Txt.title)
        Text(hint, style = Txt.sub, textAlign = androidx.compose.ui.text.style.TextAlign.Center)
        if (action != null) QuietButton(action, onAction, Modifier.padding(top = 8.dp), primary = true)
    }
}

@Composable
private fun RestoreSheet(c: AppController, sheet: Sheet?, run: BackupRun?, picked: Int, root: Boolean) {
    val shown = sheet != null
    val what = when {
        run == null -> ""
        sheet?.all == true -> stringResource(R.string.ui_sheet_all, whenText(run.at))
        else -> stringResource(R.string.ui_sheet_some, whenText(run.at))
    }
    val title = when (sheet?.phase) {
        Sheet.Phase.Running -> stringResource(R.string.ui_restoring)
        Sheet.Phase.Done -> stringResource(R.string.ui_restored)
        Sheet.Phase.Error -> stringResource(R.string.ui_failed_title)
        else -> stringResource(R.string.ui_sheet_title)
    }
    val actions = when (sheet?.phase) {
        Sheet.Phase.Choose -> listOf(GlimSheetAction(stringResource(R.string.ui_restore_btn), { c.scope.launchRestore(c); false }, primary = true))
        Sheet.Phase.Error -> listOf(GlimSheetAction(stringResource(R.string.ui_try_again), { c.scope.launchRestore(c); false }, primary = true))
        else -> emptyList()
    }
    GlimSheet(
        open = shown, title = title, onClose = c.restore::close, actions = actions,
        cancelLabel = stringResource(R.string.ui_cancel), closeLabel = stringResource(R.string.ui_close), dismissLabel = stringResource(R.string.ui_close),
    ) {
        if (sheet == null) return@GlimSheet
        Column(Modifier.padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Text(what, style = Txt.sub)
            when (sheet.phase) {
                Sheet.Phase.Choose -> {
                    Part.entries.forEach { part ->
                        val needsRoot = part == Part.Protected && !root
                        PickRow(
                            part in sheet.parts && !needsRoot, partName(part), if (needsRoot) null else ({ c.restore.togglePart(part) }),
                            sub = if (needsRoot) stringResource(R.string.ui_part_needs_root) else partHint(part), role = Role.Checkbox,
                        )
                    }
                    Text(stringResource(R.string.ui_advanced), Modifier.padding(top = 8.dp), style = Txt.meta)
                    GlimSwitchRow(stringResource(R.string.ui_devid), sheet.deviceIds && root, if (root) ({ c.restore.toggleDeviceIds() }) else null)
                    Text(if (root) stringResource(R.string.ui_devid_sub) else stringResource(R.string.ui_needs_root), style = Txt.sub)
                }
                Sheet.Phase.Running -> {
                    GlimProgressBar(sheet.percent / 100f, stringResource(R.string.ui_restoring))
                    Text(stringResource(R.string.ui_percent, sheet.percent), style = Txt.sub)
                }
                Sheet.Phase.Done -> Empty(GlimPictures.statusOk, stringResource(R.string.ui_restored), if (sheet.deviceIds) stringResource(R.string.ui_restored_restart) else what)
                Sheet.Phase.Error -> Empty(GlimPictures.statusFail, stringResource(R.string.ui_failed_title), stringResource(R.string.ui_restore_failed_sub))
            }
        }
    }
}

private fun kotlinx.coroutines.CoroutineScope.launchRestore(c: AppController) {
    launch { c.restore.restore() }
}

@Composable
private fun partName(p: Part) = stringResource(
    when (p) {
        Part.App -> R.string.ui_part_app
        Part.Data -> R.string.ui_part_data
        Part.Protected -> R.string.ui_part_prot
        Part.Shared -> R.string.ui_part_shared
        Part.Media -> R.string.ui_part_media
    },
)

@Composable
private fun partHint(p: Part) = stringResource(
    when (p) {
        Part.App -> R.string.ui_part_app_sub
        Part.Data -> R.string.ui_part_data_sub
        Part.Protected -> R.string.ui_part_prot_sub
        Part.Shared -> R.string.ui_part_shared_sub
        Part.Media -> R.string.ui_part_media_sub
    },
)
