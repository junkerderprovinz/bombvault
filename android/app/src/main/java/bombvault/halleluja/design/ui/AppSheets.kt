package bombvault.halleluja.design.ui

import android.content.pm.PackageManager
import android.util.LruCache
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.text.input.InputTransformation
import androidx.compose.foundation.text.input.maxLength
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.painter.BitmapPainter
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.core.graphics.drawable.toBitmap
import bombvault.halleluja.design.R
import bombvault.halleluja.design.engine.AppEntry
import bombvault.halleluja.design.model.Scope
import bombvault.halleluja.design.model.WordQuiz
import io.github.junkerderprovinz.glimstone.GlimAppTile
import io.github.junkerderprovinz.glimstone.GlimBadge
import io.github.junkerderprovinz.glimstone.GlimGlyph
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimPictures
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextField
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.GlimType
import io.github.junkerderprovinz.glimstone.glimOutline
import io.github.junkerderprovinz.glimstone.glimSurface
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

private const val ICON_PX = 144
private val icons = LruCache<String, ImageBitmap>(200)

private val LETTER_GROUNDS = listOf("#9CC2EB", "#2FDB94", "#FAA963", "#AC83E8", "#C98B00", "#00AFA7", "#F779BA", "#EE656E")
private const val LETTER_INK = "#161616"

/** The apps on the phone by package. */
val LocalInstalled = compositionLocalOf { emptySet<String>() }

/** The icon of [packageName], or the first letter of its [label] on a colour of its own while the phone has none. */
@Composable
fun AppIcon(packageName: String, label: String) {
    val packages = LocalContext.current.packageManager
    // produceState keeps its value when only its keys change, so another app or a fresh install needs a state of its own.
    val icon = key(packageName, packageName in LocalInstalled.current) {
        produceState(icons[packageName]) {
            if (value == null) {
                value = withContext(Dispatchers.IO) {
                    try {
                        packages.getApplicationIcon(packageName).toBitmap(ICON_PX, ICON_PX).asImageBitmap().also { icons.put(packageName, it) }
                    } catch (_: PackageManager.NameNotFoundException) {
                        null
                    }
                }
            }
        }
    }
    val shown = icon.value
    if (shown != null) {
        GlimAppTile(BitmapPainter(shown), size = 40.dp)
    } else {
        Box(
            Modifier.size(40.dp).glimSurface(colourOf(LETTER_GROUNDS[packageName.hashCode().mod(LETTER_GROUNDS.size)]), glimOutline(GlimTheme.colors.shape.control)),
            contentAlignment = Alignment.Center,
        ) { GlimText(label.take(1).uppercase(), step = GlimTextStep.Title, weight = GlimType.strong, color = colourOf(LETTER_INK)) }
    }
}

@Composable
fun backupSub(app: AppEntry, out: Boolean): String = when {
    out -> stringResource(R.string.ui_app_out)
    app.lastBackup == 0L -> stringResource(R.string.ui_app_sub_never, app.versionName)
    else -> stringResource(R.string.ui_app_sub_backup, app.versionName, timeAgoInText(app.lastBackup))
}

@Composable
fun backupsText(count: Int): String = pluralStringResource(R.plurals.ui_backups, count, count)

/** The window that is open over the page, if one is. */
@Composable
fun Windows(c: AppController, host: HostState, route: String) {
    val close = { c.window = null }
    val window = c.window
    key(window) {
        when (window) {
            Window.AllApps -> AllAppsSheet(c, route, close)
            is Window.OneApp -> AppSheet(c, route, window, close)
            Window.PickApps -> PickAppsSheet(c, close)
            is Window.Quick -> if (window.lot == Lot.Removed) CleanupSheet(c, window.lot, close) else QuickSheet(c, window.lot, close)
            is Window.Stand -> StandSheet(c, window.at, close)
            Window.NewPlan -> PlanSheet(c, null, close)
            is Window.OnePlan -> PlanSheet(c, window.plan, close)
            Window.OneBackup -> BackupSheet(c, close)
            is Window.PickFolder -> FolderSheet(c, window.use, close)
            is Window.PickPlace -> PlaceSheet(c, window.area, close)
            Window.Cleanup -> CleanupSheet(c, null, close)
            Window.Tile -> TileSheet(c, close)
            Window.News -> NewsSheet(c, close)
            Window.Scan -> ScanSheet(c, host, close)
            Window.KeyQuiz -> KeyQuizSheet(c, close)
            is Window.Donate -> GiveSheet(c, window.give, close)
            Window.Shizuku -> ShizukuSheet(c, host.access, close)
            null -> {
                val restore by c.restore.state.collectAsState()
                restore.sheet?.let { RestoreSheet(c, it) }
            }
        }
    }
}

@Composable
private fun AllAppsSheet(c: AppController, route: String, close: () -> Unit) {
    val backup by c.backup.state.collectAsState()
    val restore by c.restore.state.collectAsState()
    val saving = route == AppController.BACKUP
    val run = restore.run
    val apps = if (saving) backup.apps.map { it.packageName to it.label } else run?.packages.orEmpty().map { it to (restore.labels[it]?.label ?: it) }.sortedBy { it.second.lowercase() }
    val search = rememberTextFieldState()
    val found = apps.filter { it.second.contains(search.text.trim(), ignoreCase = true) }
    BottomSheet(
        stringResource(if (saving) R.string.ui_apps_of_backup else R.string.ui_apps_of_stand), close,
        sub = if (saving) null else run?.let { whenText(it.at) },
        actions = { leave -> Btn(stringResource(R.string.ui_close), GlimGlyphs.close, leave) },
        list = {
            if (found.isEmpty()) item { GlimText(stringResource(R.string.ui_app_search_none), step = GlimTextStep.Subline, color = GlimTheme.colors.stoneTextSub) }
            items(found, key = { it.first }) { (id, label) ->
                val app = backup.apps.firstOrNull { it.packageName == id }
                val out = saving && id in backup.excluded
                ListRow(
                    label,
                    lead = { AppIcon(id, label) },
                    sub = if (saving && app != null) backupSub(app, out) else stored(run?.versionOf(id).orEmpty(), backupsText(restore.backupsOf(id).size)),
                    dim = out,
                    onClick = { c.window = Window.OneApp(id, fromList = true) },
                )
            }
        },
    ) {
        SearchField(search, stringResource(R.string.ui_app_search))
    }
}

@Composable
private fun SearchField(state: TextFieldState, label: String) = Box(contentAlignment = Alignment.CenterEnd) {
    GlimTextField(state, label, Modifier.fillMaxWidth(), label)
    GlimGlyph(GlimGlyphs.search, Modifier.padding(end = GlimMetrics.space6), size = 16.dp, color = GlimTheme.colors.stoneTextMuted)
}

@Composable
private fun AppSheet(c: AppController, route: String, window: Window.OneApp, close: () -> Unit) {
    val backup by c.backup.state.collectAsState()
    val restore by c.restore.state.collectAsState()
    val id = window.packageName
    val saving = route == AppController.BACKUP
    val app = backup.apps.firstOrNull { it.packageName == id } ?: restore.labels[id]
    val label = app?.label ?: id
    val stands = restore.backupsOf(id)
    var at by remember { mutableIntStateOf(restore.chosen) }
    val stand = stands.lastOrNull { it <= at } ?: stands.firstOrNull()
    val bytes = if (saving) app?.bytes ?: 0 else stand?.let { restore.runs[it].bytesOf(id) } ?: 0
    BottomSheet(
        label, close,
        actions = { leave ->
            if (window.fromList) Btn(stringResource(R.string.ui_app_to_list), GlimGlyphs.back, { c.window = Window.AllApps }) else Btn(stringResource(R.string.ui_close), GlimGlyphs.close, leave)
            if (!saving && stand != null) {
                Btn(
                    stringResource(R.string.ui_restore_btn), GlimGlyphs.restore,
                    {
                        c.restore.choose(stand)
                        c.restore.open(Scope.Picked, setOf(id))
                        c.window = null
                    },
                    main = true,
                )
            }
        },
    ) {
        Row(horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space6), verticalAlignment = Alignment.CenterVertically) {
            AppIcon(id, label)
            val version = (if (saving) app?.versionName else stand?.let { restore.runs[it].versionOf(id) }).orEmpty()
            GlimText(if (bytes > 0) stored(version, sizeOf(bytes)) else stringResource(R.string.ui_app_version, version), step = GlimTextStep.Subline, color = GlimTheme.colors.stoneTextSub)
        }
        when {
            stands.isEmpty() -> ListRow(stringResource(R.string.ui_app_no_backup), glyph = GlimGlyphs.log)
            saving -> ListRow(backupsText(stands.size), glyph = GlimGlyphs.log, sub = stringResource(R.string.ui_app_newest, whenInText(restore.runs[stands.first()].at)))
            else -> {
                val name = stringResource(R.string.ui_app_pick_backup, stands.size)
                FormRow(name, wide = true) {
                    Dropdown(name, stands.map { Choice(it, whenText(restore.runs[it].at)) }, stand!!, { at = it }, Modifier.fillMaxWidth())
                }
            }
        }
        GroupHead(stringResource(R.string.ui_app_perms), if (saving) null else stringResource(R.string.ui_app_perms_tip))
        val permissions = remember(id) { c.host.permissions(id) }
        val kept = !saving || id !in backup.withoutPermissions
        if (permissions.isEmpty()) GlimText(stringResource(R.string.ui_app_perms_none), step = GlimTextStep.Subline, color = GlimTheme.colors.stoneTextSub)
        permissions.forEach { p ->
            FormRow(p.name, dim = !kept) { if (p.granted) OkBadge(stringResource(R.string.ui_allowed)) else GlimBadge(stringResource(R.string.ui_perm_no)) }
        }
        if (saving && backup.root) {
            SwitchRow(stringResource(R.string.ui_app_perms_save), kept, { c.savePermissions(id, it) }, stringResource(R.string.ui_app_perms_save_tip))
        }
    }
}

@Composable
private fun PickAppsSheet(c: AppController, close: () -> Unit) {
    val ui by c.backup.state.collectAsState()
    var picked by remember { mutableStateOf(ui.picked.map { it.packageName }.toSet()) }
    BottomSheet(
        stringResource(R.string.ui_apps_pick), close,
        actions = { leave ->
            Btn(stringResource(R.string.ui_cancel), GlimGlyphs.close, leave)
            Btn(stringResource(R.string.ui_done), GlimGlyphs.check, { c.exclude(ui.apps.map { it.packageName }.toSet() - picked); leave() }, main = true)
        },
        list = {
            items(ui.apps, key = { it.packageName }) { app ->
                val id = app.packageName
                TipRow(
                    app.label, null,
                    lead = { AppIcon(id, app.label) },
                    sub = stringResource(R.string.ui_app_version, app.versionName),
                    picked = id in picked,
                    onClick = { picked = if (id in picked) picked - id else picked + id },
                )
            }
        },
    ) {}
}

/** Lists the apps a quick action would take before it goes on. */
@Composable
private fun QuickSheet(c: AppController, lot: Lot, close: () -> Unit) {
    val backup by c.backup.state.collectAsState()
    val restore by c.restore.state.collectAsState()
    val coming = lot == Lot.Lost || lot == Lot.Newer
    val apps = when (lot) {
        Lot.Lost, Lot.Newer -> (if (lot == Lot.Lost) restore.missing else restore.newer).map { Listed(it, restore.labels[it]?.label ?: it, restore.run?.versionOf(it).orEmpty()) }
        else -> (if (lot == Lot.Missing) backup.missing else backup.updated).map { Listed(it.packageName, it.label, it.versionName) }
    }
    val (name, tip) = when (lot) {
        Lot.Lost -> R.string.ui_quick_back to R.string.ui_quick_back_tip
        Lot.Newer -> R.string.ui_quick_newer to R.string.ui_quick_newer_tip
        Lot.Missing -> R.string.ui_quick_missing to R.string.ui_quick_missing_tip
        else -> R.string.ui_quick_updated to R.string.ui_quick_updated_tip
    }
    val title = stringResource(name)
    if (apps.isEmpty()) {
        BottomSheet(title, close, sub = stringResource(R.string.ui_quick_none), actions = { leave -> Btn(stringResource(R.string.ui_close), GlimGlyphs.close, leave) }) {}
        return
    }
    BottomSheet(
        title, close, sub = stringResource(tip), picture = if (coming) PhonePictures.alone else GlimPictures.emptyBackups,
        actions = { leave ->
            Btn(stringResource(R.string.ui_cancel), GlimGlyphs.close, leave)
            if (coming) {
                Btn(
                    stringResource(R.string.ui_next), GlimGlyphs.forward,
                    {
                        c.restore.open(Scope.Picked, apps.map { it.id }.toSet())
                        close()
                    },
                    main = true,
                )
            } else {
                Btn(stringResource(R.string.ui_start), GlimGlyphs.play, { c.backup(apps.map { it.id }) }, main = true)
            }
        },
        list = {
            items(apps, key = { it.id }) { app ->
                ListRow(app.label, lead = { AppIcon(app.id, app.label) }, sub = app.version.takeIf { it.isNotEmpty() }?.let { stringResource(R.string.ui_app_version, it) })
            }
        },
    ) {}
}

private class Listed(val id: String, val label: String, val version: String)

/** Protects the chosen backup and holds what the person wrote about it. */
@Composable
private fun BackupSheet(c: AppController, close: () -> Unit) {
    val ui by c.restore.state.collectAsState()
    val run = ui.run ?: return
    var protected by remember { mutableStateOf(run.protected) }
    val note = rememberTextFieldState(run.by?.note.orEmpty())
    BottomSheet(
        whenText(run.at), close, sub = contentsOf(run),
        actions = { leave ->
            Btn(stringResource(R.string.ui_cancel), GlimGlyphs.close, leave)
            Btn(stringResource(R.string.ui_save), GlimGlyphs.check, { c.changeBackup(note.text.toString(), protected); leave() }, main = true)
        },
    ) {
        SwitchRow(stringResource(R.string.ui_backup_protect), protected, { protected = it }, stringResource(R.string.ui_backup_protect_tip))
        // A backup from before the engine noted its runs has nowhere to keep a note.
        if (run.by != null) {
            val name = stringResource(R.string.ui_backup_note)
            FormRow(name, wide = true) { GlimTextField(note, name, Modifier.fillMaxWidth(), stringResource(R.string.ui_backup_note_hint), inputTransformation = InputTransformation.maxLength(NOTE_MAX)) }
        }
    }
}

private const val NOTE_MAX = 500

/** Asks for three words from the note before the key counts as written down. */
@Composable
private fun KeyQuizSheet(c: AppController, close: () -> Unit) {
    var quiz by remember { mutableStateOf(WordQuiz.of(c.recovery.state.value.words)) }
    var wrong by remember { mutableStateOf(false) }
    BottomSheet(
        stringResource(R.string.ui_quiz), close, sub = stringResource(R.string.ui_quiz_sub),
        actions = { leave ->
            Btn(stringResource(R.string.ui_skip), GlimGlyphs.forward, leave)
            val check = {
                if (quiz.right) {
                    c.keyWrittenDown()
                    leave()
                } else {
                    wrong = true
                }
            }
            Btn(stringResource(R.string.ui_check_go), GlimGlyphs.check, if (quiz.complete) check else null, main = true)
        },
    ) {
        quiz.asked.forEach { place ->
            WordField(place, remember(place) { TextFieldState(quiz.typed[place].orEmpty()) }, Modifier.fillMaxWidth(), last = place == quiz.asked.last()) {
                quiz = quiz.type(place, it)
                wrong = false
            }
        }
        if (wrong) GlimNotice(stringResource(R.string.ui_quiz_wrong), tone = GlimNoticeTone.Fail)
    }
}
