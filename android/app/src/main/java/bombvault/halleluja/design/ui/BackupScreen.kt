package bombvault.halleluja.design.ui

import androidx.annotation.StringRes
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import bombvault.halleluja.design.R
import bombvault.halleluja.design.model.BackupUi
import bombvault.halleluja.design.model.Hero
import bombvault.halleluja.design.model.PhoneRecord
import bombvault.halleluja.design.model.Plan
import bombvault.halleluja.design.model.PlanPart
import bombvault.halleluja.design.model.Span
import bombvault.halleluja.design.model.Timing
import bombvault.halleluja.design.model.rhythmsFor
import io.github.junkerderprovinz.glimstone.GlimBadge
import io.github.junkerderprovinz.glimstone.GlimEmptyState
import io.github.junkerderprovinz.glimstone.GlimGlyphData
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimPictures
import io.github.junkerderprovinz.glimstone.GlimSkeletonRow
import io.github.junkerderprovinz.glimstone.GlimSwitch
import io.github.junkerderprovinz.glimstone.GlimTimePicker

private const val FIRST_APPS = 4

@Composable
fun BackupScreen(c: AppController, host: HostState) = TabPage(c, stringResource(R.string.ui_tab_backup), FAB_ROOM) {
    val ui by c.backup.state.collectAsState()
    val gone by c.cleanup.gone.collectAsState()
    val root by c.root.state.collectAsState()
    if (ui.hero == Hero.Running) RunCard(c, ui)
    PlansCard(c)
    Card(stringResource(R.string.ui_card_quick)) {
        QuickRow(c, stringResource(R.string.ui_quick_missing), GlimGlyphs.backupNow, Lot.Missing, if (ui.loaded) ui.missing.size else null)
        QuickRow(c, stringResource(R.string.ui_quick_updated), GlimGlyphs.update, Lot.Updated, if (ui.loaded) ui.updated.size else null)
        QuickRow(c, stringResource(R.string.ui_quick_gone), GlimGlyphs.prune, Lot.Removed, gone)
    }
    AppsCard(c, ui)
    Card(stringResource(R.string.ui_card_folders)) {
        if (ui.folders.isEmpty()) {
            GlimEmptyState(stringResource(R.string.ui_folders_none), art = GlimPictures.empty, nested = true) {
                Btn(stringResource(R.string.ui_folder_add), GlimGlyphs.folderAdd, { c.window = Window.PickFolder(FolderUse.Backup) }, main = true, key = true)
            }
        }
        ui.folders.forEach { f ->
            ListRow(f.name, glyph = GlimGlyphs.folder, sub = listOfNotNull(f.path, f.bytes?.let { sizeOf(it) }).joinToString(" · ")) {
                AskBtn(stringResource(R.string.ui_remove), GlimGlyphs.trash, stringResource(R.string.ui_remove_ask), { c.removeFolder(f) }, lone = true)
            }
        }
    }
    Card(stringResource(R.string.ui_group_phone)) {
        ListRow(
            stringResource(R.string.ui_wifi_name), glyph = WifiGlyph,
            sub = if (ui.root) pluralStringResource(R.plurals.ui_networks, ui.wifiSaved, ui.wifiSaved) else stringResource(R.string.ui_needs_root),
        ) { GlimSwitch(stringResource(R.string.ui_wifi_switch), ui.root && c.wifi, if (ui.root) c::setWifi else null, hideLabel = true) }
        PhoneRecord.entries.forEach { r ->
            val name = stringResource(r.label)
            val switch = c.recordSwitch(r, root.on, host.records)
            ListRow(name, glyph = recordGlyph(r), sub = if (switch.refused) stringResource(R.string.ui_not_allowed) else recordHint(r)) {
                GlimSwitch(name, switch.on, { c.setRecord(r, it) }, hideLabel = true)
            }
            if (r.inAccounts && switch.on) {
                val also = stringResource(R.string.ui_accounts)
                ListRow(also, glyph = GlimGlyphs.cloud, sub = stringResource(R.string.ui_accounts_sub)) {
                    GlimSwitch("$name, $also", r in c.accounts, { c.setAccounts(r, it) }, hideLabel = true)
                }
            }
        }
    }
}

@get:StringRes
val PhoneRecord.label: Int
    get() = when (this) {
        PhoneRecord.Messages -> R.string.ui_sms
        PhoneRecord.Calls -> R.string.ui_calls
        PhoneRecord.Contacts -> R.string.ui_contacts
        PhoneRecord.Calendar -> R.string.ui_calendar
    }

@Composable
private fun recordHint(record: PhoneRecord) = stringResource(
    when (record) {
        PhoneRecord.Messages -> R.string.ui_sms_sub
        PhoneRecord.Calls -> R.string.ui_calls_sub
        PhoneRecord.Contacts -> R.string.ui_contacts_sub
        PhoneRecord.Calendar -> R.string.ui_calendar_sub
    },
)

fun recordGlyph(record: PhoneRecord) = when (record) {
    PhoneRecord.Messages -> GlimGlyphs.mail
    PhoneRecord.Calls -> GlimGlyphs.phone
    PhoneRecord.Contacts -> GlimGlyphs.accounts
    PhoneRecord.Calendar -> GlimGlyphs.calendar
}

@Composable
private fun PlansCard(c: AppController) = Card(stringResource(R.string.ui_card_plans), stringResource(R.string.ui_plans_tip)) {
    val timing = if (c.scheduleOn) timingText(c.timing) + ", " + conditionsText(c) else stringResource(R.string.ui_sched_off)
    ListRow(
        stringResource(R.string.ui_plan_main), glyph = GlimGlyphs.schedules,
        sub = stringResource(R.string.ui_tab_backup) + " · " + timing,
        onClick = { c.go(AppController.SCHEDULE) },
    )
    c.plans.forEach { p ->
        // Without the arrow the delete button keeps its place at the edge.
        ListRow(p.name, glyph = if (p.cleanup) GlimGlyphs.prune else GlimGlyphs.schedules, sub = planText(p), opens = false, onClick = { c.window = Window.OnePlan(p) }) {
            AskBtn(stringResource(R.string.ui_delete), GlimGlyphs.trash, stringResource(R.string.ui_delete_ask), { c.deletePlan(p) }, lone = true)
        }
    }
}

@Composable
private fun planText(p: Plan): String {
    val task = stringResource(if (p.cleanup) R.string.ui_plan_clean else R.string.ui_tab_backup)
    val what = if (p.cleanup) {
        olderText(p.olderThanDays).replaceFirstChar { it.lowercase(appLocale()) }
    } else {
        p.parts.map { partName(it) }.joinToString(", ")
    }
    return "$task · " + listOfNotNull(p.timing?.let { timingText(it) }, what).joinToString(", ")
}

@Composable
private fun partName(part: PlanPart) = stringResource(
    when (part) {
        PlanPart.Apps -> R.string.ui_group_apps
        PlanPart.Folders -> R.string.ui_card_folders
        PlanPart.Phone -> R.string.ui_group_phone
    },
)

private fun partGlyph(part: PlanPart) = when (part) {
    PlanPart.Apps -> GlimGlyphs.tabApps
    PlanPart.Folders -> GlimGlyphs.folder
    PlanPart.Phone -> GlimGlyphs.phone
}

@Composable
private fun olderText(days: Int) = if (days == 0) stringResource(R.string.ui_plan_all) else stringResource(R.string.ui_plan_old, days)

@Composable
private fun AppsCard(c: AppController, ui: BackupUi) {
    val none = ui.loaded && ui.apps.isNotEmpty() && ui.picked.isEmpty()
    Card(stringResource(R.string.ui_group_apps), if (none) null else stringResource(R.string.ui_apps_tip)) {
        if (!ui.loaded) repeat(FIRST_APPS) { GlimSkeletonRow(index = it) }
        if (none) {
            GlimEmptyState(stringResource(R.string.ui_apps_none), art = GlimPictures.empty, nested = true) {
                Btn(stringResource(R.string.ui_apps_pick), GlimGlyphs.add, { c.window = Window.PickApps }, main = true, key = true)
            }
            return@Card
        }
        ListMarks(c, ui.apps.map { it.packageName }) { marked, of -> pluralStringResource(R.plurals.ui_marks_apps, of, marked, of) }
        ui.apps.take(FIRST_APPS).forEach { app ->
            val id = app.packageName
            val out = id in ui.excluded
            MarkRow(c, id, app.label, backupSub(app, out), dim = out, lead = { AppIcon(id, app.label) }) { c.window = Window.OneApp(id, fromList = false) }
        }
        if (ui.apps.size > FIRST_APPS) CardActions { AllAppsButton(c, ui.apps.size) }
    }
}

@Composable
fun AllAppsButton(c: AppController, count: Int) =
    Btn(stringResource(R.string.ui_apps_all, count), GlimGlyphs.search, { c.window = Window.AllApps })

/** A row a long press marks. While rows are marked a tap marks too, and otherwise it does [onOpen]. */
@Composable
fun MarkRow(
    c: AppController,
    key: String,
    name: String,
    sub: String?,
    dim: Boolean = false,
    opens: Boolean = true,
    lead: @Composable () -> Unit,
    onOpen: () -> Unit,
) = ListRow(
    name, lead = lead, opens = opens, sub = sub, selected = key in c.marked, dim = dim,
    onClick = { if (c.marked.active) c.marked.toggle(key) else onOpen() },
    onLongClick = { c.marked.toggle(key) },
    longClickLabel = stringResource(R.string.ui_sel_mark),
)

/** A quick action with how many apps it would take, or that it has none left. [count] is null until that is known. */
@Composable
fun QuickRow(c: AppController, name: String, glyph: GlimGlyphData, lot: Lot, count: Int?) =
    TipRow(name, null, glyph, onClick = { c.window = Window.Quick(lot) }) {
        if (count == 0) OkBadge(stringResource(R.string.ui_quick_done)) else if (count != null) GlimBadge(count.toString())
    }

@Composable
fun BackupMarked(c: AppController) {
    val ui by c.backup.state.collectAsState()
    val allOut = c.marked.selected.all { it in ui.excluded }
    IconBtn(stringResource(if (allOut) R.string.ui_sel_include else R.string.ui_sel_exclude), if (allOut) GlimGlyphs.shieldOn else GlimGlyphs.shieldOff, c::moveMarked)
    Btn(stringResource(R.string.ui_backup_now), GlimGlyphs.backupNow, { c.backup(c.marked.selected.toList()) }, main = true)
}

@Composable
fun BoxScope.BackupFab(c: AppController) = Fab(
    stringResource(R.string.ui_fab_backup), GlimGlyphs.add,
    listOf(
        FabEntry(stringResource(R.string.ui_plan_new), GlimGlyphs.schedules) { c.window = Window.NewPlan },
        FabEntry(stringResource(R.string.ui_folder_add), GlimGlyphs.folderAdd) { c.window = Window.PickFolder(FolderUse.Backup) },
        FabEntry(stringResource(R.string.ui_backup_now), GlimGlyphs.backupNow, main = true, onClick = c::backupNow),
    ),
)

private const val PLAN_MINUTES = 180

private val OLDER = listOf(0, 30, 90, 180)

/** The window for a new plan, or for changing [plan]. */
@Composable
fun PlanSheet(c: AppController, plan: Plan?, close: () -> Unit) {
    val backUp = stringResource(R.string.ui_plan_new)
    val cleanUp = stringResource(R.string.ui_plan_clean)
    var cleanup by remember { mutableStateOf(plan?.cleanup ?: false) }
    val start = plan?.name ?: if (cleanup) cleanUp else backUp
    val name = rememberTextFieldState(start)
    var parts by remember { mutableStateOf(plan?.parts?.ifEmpty { null } ?: setOf(PlanPart.Apps)) }
    var older by remember { mutableIntStateOf(plan?.olderThanDays ?: 0) }
    val ages = remember { (OLDER + older).distinct().sorted() }
    val rhythms = remember { rhythmsFor(plan?.timing) }
    // A cadence this app cannot read stays until the person picks another.
    var rhythm by remember { mutableStateOf(if (plan == null) Timing() else plan.timing?.copy(minutes = Timing().minutes)) }
    var minutes by remember { mutableIntStateOf(plan?.timing?.minutes ?: PLAN_MINUTES) }
    BottomSheet(
        plan?.name ?: backUp, close,
        actions = { leave ->
            Btn(stringResource(R.string.ui_cancel), GlimGlyphs.close, leave)
            Btn(
                stringResource(if (plan == null) R.string.ui_create else R.string.ui_save), if (plan == null) GlimGlyphs.add else GlimGlyphs.save,
                if (cleanup || parts.isNotEmpty()) {
                    {
                        val called = name.text.toString().trim().ifEmpty { start }
                        val timing = rhythm?.copy(minutes = minutes)
                        val chosen = if (cleanup) emptySet() else parts
                        if (plan != null) c.changePlan(plan, called, timing, chosen, older) else if (timing != null) c.addPlan(called, timing, chosen, older)
                        leave()
                    }
                } else {
                    null
                },
                main = true,
            )
        },
    ) {
        val task = stringResource(R.string.ui_plan_task)
        FormRow(task) {
            Strip(
                task, listOf(Choice(false, stringResource(R.string.ui_tab_backup), GlimGlyphs.shieldOn), Choice(true, cleanUp, GlimGlyphs.prune)), cleanup,
                {
                    cleanup = it
                    if (name.text.trim() in listOf(backUp, cleanUp)) name.setTextAndPlaceCursorAtEnd(if (it) cleanUp else backUp)
                },
            )
        }
        Field(stringResource(R.string.ui_plan_name), name)
        if (cleanup) {
            val which = stringResource(R.string.ui_plan_which)
            FormRow(which) { Dropdown(which, ages.map { Choice(it, olderText(it)) }, older, { older = it }) }
        } else {
            GroupHead(stringResource(R.string.ui_plan_parts))
            PlanPart.entries.forEach { part ->
                TipRow(partName(part), null, partGlyph(part), picked = part in parts, onClick = { parts = if (part in parts) parts - part else parts + part })
            }
        }
        val repeat = stringResource(R.string.ui_repeat)
        FormRow(repeat) {
            val usual = listOf(R.string.ui_rep_daily, R.string.ui_rep_two, R.string.ui_rep_week).map { stringResource(it) }
            Dropdown(repeat, rhythms.mapIndexed { i, r -> Choice<Timing?>(r, usual.getOrNull(i) ?: timingText(r.copy(minutes = minutes))) }, rhythm, { rhythm = it })
        }
        if (rhythm != null && rhythm?.span != Span.Hours) {
            FormRow(stringResource(R.string.ui_plan_at)) { GlimTimePicker(minutes, { minutes = it }, label = stringResource(R.string.ui_copies_at)) }
        }
    }
}
