package bombvault.halleluja.design.ui

import android.os.Build
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsFocusedAsState
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.R
import bombvault.halleluja.design.model.BatteryState
import bombvault.halleluja.design.model.LockAfter
import bombvault.halleluja.design.model.PhoneStore
import bombvault.halleluja.design.model.Rhythm
import bombvault.halleluja.design.model.RootStep
import bombvault.halleluja.design.model.Span
import bombvault.halleluja.design.model.keyGroups
import io.github.junkerderprovinz.glimstone.GlimBadge
import io.github.junkerderprovinz.glimstone.GlimCard
import io.github.junkerderprovinz.glimstone.GlimEmptyState
import io.github.junkerderprovinz.glimstone.GlimGlyph
import io.github.junkerderprovinz.glimstone.GlimGlyphData
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimLayout
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimPictures
import io.github.junkerderprovinz.glimstone.GlimSkeletonRow
import io.github.junkerderprovinz.glimstone.GlimSwitch
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.GlimTourState
import io.github.junkerderprovinz.glimstone.GlimType
import io.github.junkerderprovinz.glimstone.accentGlyph
import io.github.junkerderprovinz.glimstone.focusRing
import io.github.junkerderprovinz.glimstone.glimFocusRing
import io.github.junkerderprovinz.glimstone.glimOutline
import io.github.junkerderprovinz.glimstone.glimSurface
import io.github.junkerderprovinz.glimstone.glimTourTarget
import io.github.junkerderprovinz.glimstone.hover

/** How many dots stand for a hidden part of the key, which keeps its length to itself. */
private const val DOTS = 8
private const val SHIZUKU = "https://shizuku.rikka.app/download/"

@Composable
fun SettingsPage(c: AppController, host: HostState, route: String, tour: GlimTourState) {
    when (val page = route.removePrefix(AppController.SETTINGS).trimStart('/')) {
        "" -> SettingsHome(c, host, tour)
        "zeitplan" -> SchedulePage(c)
        AppController.TOUR_KEY -> KeyPage(c)
        AppController.TOUR_ACCESS -> AccessPage(c, host.access)
        AppController.TOUR_SERVER -> ServersPage(c, host)
        "server/koppeln" -> PairPage(c)
        "aussehen" -> LookPage(c, host)
        "sperre" -> LockPage(c, host)
        "sicherung" -> SettingsFilePage(c)
        "info" -> InfoPage(c, host)
        else -> StoragePage(c, host, page.split('/').drop(1))
    }
}

@Composable
private fun SettingsHome(c: AppController, host: HostState, tour: GlimTourState) = SubPage(c, stringResource(R.string.ui_tab_settings)) {
    @Composable
    fun tile(page: String, name: Int, glyph: GlimGlyphData, open: Boolean = false, end: @Composable RowScope.() -> Unit = { if (open) OpenBadge() }) =
        NavTile(stringResource(name), glyph, { c.go("${AppController.SETTINGS}/$page") }, Modifier.glimTourTarget(tour, page, 8.dp), end)
    if (!c.phoneMode) {
        Card(stringResource(R.string.ui_sec_phone)) {
            GlimEmptyState(stringResource(R.string.ui_welcome_phone), art = PhonePictures.alone, hint = stringResource(R.string.ui_welcome_phone_sub), nested = true) {
                Btn(stringResource(R.string.ui_welcome_phone), GlimGlyphs.phone, c::addPhone, main = true, key = true)
            }
        }
    }
    Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space4)) {
        if (c.phoneMode) {
            val root by c.root.state.collectAsState()
            val battery by c.battery.state.collectAsState()
            val access = host.access.files || root.on || host.access.shizuku == ShizukuLevel.On
            tile(AppController.TOUR_STORAGE, R.string.ui_set_storage, GlimGlyphs.local, c.storageChoice == null)
            tile("zeitplan", R.string.ui_set_schedule, GlimGlyphs.schedules)
            tile(AppController.TOUR_KEY, R.string.ui_set_key, GlimGlyphs.key, !c.keyWritten)
            tile(AppController.TOUR_ACCESS, R.string.ui_set_access, GlimGlyphs.tabSecurity, !access || battery == BatteryState.Optimised)
        }
        tile(AppController.TOUR_SERVER, R.string.ui_set_server, GlimGlyphs.server)
        tile("aussehen", R.string.ui_set_look, GlimGlyphs.tabLook)
        tile("sperre", R.string.ui_set_lock, LockGlyph)
        if (c.phoneMode) NavTile(stringResource(R.string.ui_tile), GlimGlyphs.backupNow, { c.window = Window.Tile })
        tile("sicherung", R.string.ui_set_file, GlimGlyphs.exportGlyph)
        tile("info", R.string.ui_set_info, GlimGlyphs.info) { NewsDot(c) }
    }
}

/** A settings page as a tile of its own: its glyph in the accent, its name, what waits there and the way on. */
@Composable
private fun NavTile(name: String, glyph: GlimGlyphData, onClick: () -> Unit, modifier: Modifier = Modifier, end: @Composable RowScope.() -> Unit = {}) = Hued {
    val colors = GlimTheme.colors
    val source = remember { MutableInteractionSource() }
    val focused by source.collectIsFocusedAsState()
    val pressed by source.collectIsPressedAsState()
    val flat = GlimTheme.engines.layout == GlimLayout.Flat
    val pill = glimOutline(colors.shape.pill)
    Row(
        modifier
            .fillMaxWidth()
            .heightIn(min = 48.dp)
            .glimFocusRing(focused, colors.shape.pill, colors.focusRing)
            .glimSurface(
                if (pressed) colors.hover else if (flat) Color.Transparent else colors.stoneSurface,
                pill,
                if (flat) emptyList() else GlimTheme.lighting.raised,
            )
            .clickable(source, indication = null, role = Role.Button, onClick = onClick)
            .padding(start = GlimMetrics.space8, end = GlimMetrics.space6),
        horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space7),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        GlimGlyph(glyph, size = 20.dp, color = colors.accentGlyph)
        GlimText(name, Modifier.weight(1f), weight = GlimType.medium, maxLines = 2)
        end()
        GlimGlyph(GlimGlyphs.forward, size = 12.dp, color = colors.stoneTextMuted)
    }
}

@Composable
private fun SchedulePage(c: AppController) = SubPage(c, stringResource(R.string.ui_set_schedule)) {
    Card {
        SwitchRow(stringResource(R.string.ui_sched_auto), c.scheduleOn, c::setScheduleOn)
        Reveal(c.scheduleOn) {
            TimingFields(c)
            SwitchRow(stringResource(R.string.ui_only_wifi), c.onlyWifi, c::setOnlyWifi)
            SwitchRow(stringResource(R.string.ui_only_charge), c.onlyCharging, c::setOnlyCharging)
            SwitchRow(stringResource(R.string.ui_only_battery), c.minBattery > 0, { c.setMinBattery(if (it) USUAL_BATTERY else 0) })
            Reveal(c.minBattery > 0) {
                val least = stringResource(R.string.ui_battery_least)
                FormRow(least) { NumberField(least, c.minBattery, max = 100) { c.setMinBattery(it) } }
            }
        }
    }
    Card {
        val keep = stringResource(R.string.ui_copies_keep)
        FormRow(keep, stringResource(R.string.ui_keep_tip)) { NumberField(keep, if (c.keep > 0) c.keep else PhoneStore.DEFAULT_KEEP, max = MOST_BACKUPS) { c.setKeep(it) } }
        if (c.keep == 0) GlimText(stringResource(R.string.ui_keep_folders), step = GlimTextStep.Subline, color = GlimTheme.colors.stoneTextSub)
    }
}

private const val USUAL_BATTERY = 30

/** The engine keeps no more than this. */
private const val MOST_BACKUPS = 365

@Composable
private fun ColumnScope.TimingFields(c: AppController) {
    val t = c.timing
    val whenLabel = stringResource(R.string.ui_sched_when)
    FormRow(whenLabel, wide = true) {
        Strip(
            whenLabel,
            listOf(
                Choice(Rhythm.Every, stringResource(R.string.ui_sched_every)),
                Choice(Rhythm.Daily, stringResource(R.string.ui_sched_daily)),
                Choice(Rhythm.Weekdays, stringResource(R.string.ui_sched_weekdays)),
            ),
            t.rhythm, { c.setTiming(t.copy(rhythm = it)) },
        )
    }
    Reveal(t.rhythm == Rhythm.Every) {
        FormRow(stringResource(R.string.ui_sched_often)) {
            Row(horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space4), verticalAlignment = Alignment.CenterVertically) {
                NumberField(stringResource(R.string.ui_number), t.count) { c.setTiming(c.timing.copy(count = it)) }
                Dropdown(
                    stringResource(R.string.ui_unit),
                    listOf(
                        Choice(Span.Hours, stringResource(R.string.ui_hours)),
                        Choice(Span.Days, stringResource(R.string.ui_days)),
                        Choice(Span.Weeks, stringResource(R.string.ui_weeks)),
                    ),
                    t.span, { c.setTiming(t.copy(span = it)) }, Modifier.width(132.dp),
                )
            }
        }
    }
    Reveal(t.rhythm == Rhythm.Weekdays) {
        FormRow(stringResource(R.string.ui_sched_days), wide = true) { DayStrip(t.days) { c.setTiming(t.toggle(it)) } }
    }
    Reveal(t.rhythm != Rhythm.Every) {
        FormRow(stringResource(R.string.ui_plan_at)) { TimePicker(t.minutes) { c.setTiming(t.copy(minutes = it)) } }
    }
}

@Composable
private fun KeyPage(c: AppController) = SubPage(c, stringResource(R.string.ui_set_key)) {
    LaunchedEffect(Unit) { c.recovery.refresh() }
    val key by c.recovery.state.collectAsState()
    var shown by remember { mutableStateOf(false) }
    GlimCard { PictureHead(GlimPictures.safe, stringResource(if (key.words.isEmpty()) R.string.ui_key_paper else R.string.ui_key_paper_words), sub = stringResource(R.string.ui_key_intro)) }
    if (!c.keyWritten) ClosableNotice(c, "key", stringResource(R.string.ui_key_notwritten))
    if (key.failed) GlimNotice(stringResource(R.string.ui_key_fail), tone = GlimNoticeTone.Fail)
    Card(stringResource(if (key.words.isEmpty()) R.string.ui_key_card else R.string.ui_move_words)) {
        if (key.hex.isEmpty()) {
            repeat(2) { GlimSkeletonRow(index = it) }
        } else {
            KeyParts(key.words.ifEmpty { keyGroups(key.hex) }, shown)
            CardActions {
                if (shown) Btn(stringResource(R.string.ui_key_copy), GlimGlyphs.copy, c::copyKey)
                Btn(stringResource(if (shown) R.string.ui_key_hide else R.string.ui_key_show), if (shown) GlimGlyphs.eyeOff else GlimGlyphs.eye, { shown = !shown })
            }
        }
    }
    if (c.keyWritten) {
        Row(Modifier.align(Alignment.CenterHorizontally)) { OkBadge(stringResource(R.string.ui_set_key_written)) }
    } else {
        val written = {
            // A key from a desktop has no words to ask for.
            if (key.words.isEmpty()) {
                c.keyWrittenDown()
            } else {
                shown = false
                c.window = Window.KeyQuiz
            }
        }
        Btn(stringResource(R.string.ui_key_written_btn), GlimGlyphs.check, if (key.hex.isEmpty()) null else written, Modifier.fillMaxWidth(), main = true, key = true)
    }
}

// The parts of a key stand in two columns, or in one where a part would lose its last digits.
@Composable
private fun KeyParts(parts: List<String>, shown: Boolean) {
    val c = GlimTheme.colors
    Layout({
        parts.forEachIndexed { i, part ->
            Row(
                Modifier.heightIn(min = 40.dp).glimSurface(c.stoneSurface2, glimOutline(c.shape.control)).padding(horizontal = GlimMetrics.space6),
                horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space4), verticalAlignment = Alignment.CenterVertically,
            ) {
                GlimText("${i + 1}", Modifier.widthIn(min = 18.dp), GlimTextStep.Meta, color = c.stoneTextMuted, textAlign = TextAlign.End)
                GlimText(if (shown) part else "\u2022".repeat(DOTS), weight = GlimType.medium)
            }
        }
    }, Modifier.fillMaxWidth()) { cells, constraints ->
        val gap = GlimMetrics.space4.roundToPx()
        val half = (constraints.maxWidth - gap) / 2
        val columns = if (cells.all { it.maxIntrinsicWidth(Constraints.Infinity) <= half }) 2 else 1
        val width = if (columns == 2) half else constraints.maxWidth
        val rows = cells.map { it.measure(Constraints.fixedWidth(width)) }.chunked(columns)
        layout(constraints.maxWidth, rows.sumOf { r -> r.maxOf { it.height } } + gap * (rows.size - 1)) {
            var y = 0
            rows.forEach { row ->
                row.forEachIndexed { i, cell -> cell.placeRelative(i * (width + gap), y) }
                y += row.maxOf { it.height } + gap
            }
        }
    }
}

@Composable
private fun AccessPage(c: AppController, a: Access) = SubPage(c, stringResource(R.string.ui_set_access)) {
    val root by c.root.state.collectAsState()
    val battery by c.battery.state.collectAsState()
    Card {
        val allow = stringResource(R.string.ui_allow)
        TipRow(stringResource(R.string.ui_acc_files), stringResource(R.string.ui_acc_files_off), GlimGlyphs.files) {
            if (a.files) OkBadge(stringResource(R.string.ui_allowed)) else Btn(allow, GlimGlyphs.check, c.host::openFilesAccess)
        }
        TipRow(
            stringResource(R.string.ui_acc_root),
            stringResource(
                when (root.step) {
                    RootStep.NotAsked -> R.string.ui_acc_root_unasked
                    RootStep.Waiting -> R.string.ui_acc_root_asking
                    RootStep.Allowed -> if (root.on) R.string.ui_acc_root_found else R.string.ui_acc_root_off
                    RootStep.Refused -> R.string.ui_acc_root_denied
                    RootStep.NotFound -> R.string.ui_acc_root_none
                },
            ),
            GlimGlyphs.key,
        ) {
            when (root.step) {
                RootStep.NotAsked -> GlimBadge(stringResource(R.string.ui_root_unasked))
                RootStep.Waiting -> GlimBadge(stringResource(R.string.ui_root_asking))
                RootStep.Allowed -> if (root.on) OkBadge(stringResource(R.string.ui_allowed))
                RootStep.Refused -> FailBadge(stringResource(R.string.ui_root_denied))
                RootStep.NotFound -> GlimBadge(stringResource(R.string.ui_root_none))
            }
            GlimSwitch(stringResource(R.string.ui_use_root), root.on, if (root.askable) c::useRoot else null, hideLabel = true)
        }
        TipRow(
            stringResource(R.string.ui_acc_shizuku),
            stringResource(
                when (a.shizuku) {
                    ShizukuLevel.None -> R.string.ui_acc_shizuku_none
                    ShizukuLevel.Off -> R.string.ui_acc_shizuku_off
                    ShizukuLevel.On -> R.string.ui_acc_shizuku_on
                },
            ),
            GlimGlyphs.bolt,
        ) {
            when (a.shizuku) {
                ShizukuLevel.None -> Btn(stringResource(R.string.ui_get_shizuku), GlimGlyphs.download, { c.host.link(SHIZUKU) })
                ShizukuLevel.Off -> Btn(stringResource(R.string.ui_connect), GlimGlyphs.link, c.host::askShizuku)
                ShizukuLevel.On -> OkBadge(stringResource(R.string.ui_connected))
            }
        }
        val exempt = battery == BatteryState.Exempt
        TipRow(stringResource(R.string.ui_acc_battery), stringResource(if (exempt) R.string.ui_acc_battery_off else R.string.ui_acc_battery_on), GlimGlyphs.power) {
            if (exempt) OkBadge(stringResource(R.string.ui_off)) else Btn(stringResource(R.string.ui_turn_off), GlimGlyphs.power, c::askBattery)
        }
        if (c.makerRules.shown) {
            TipRow(stringResource(R.string.ui_acc_maker), stringResource(R.string.ui_acc_maker_tip), GlimGlyphs.phone) {
                Btn(stringResource(R.string.ui_open), GlimGlyphs.forward, c::openMakerRules)
            }
        }
    }
}

@Composable
private fun LockPage(c: AppController, host: HostState) = SubPage(c, stringResource(R.string.ui_set_lock)) {
    if (!host.lockAvailable) ClosableNotice(c, "lock", stringResource(R.string.ui_lock_unavailable))
    Card {
        SwitchRow(stringResource(R.string.ui_set_lock), host.lockOn, if (host.lockAvailable || host.lockOn) c.host::setLock else null, stringResource(R.string.ui_lock_sub))
        Reveal(host.lockOn) {
            // Before Android 11 the system asks for a fingerprint by itself and an app cannot rule it out.
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) SwitchRow(stringResource(R.string.ui_lock_bio), c.lockBiometrics, c::setLockBiometrics)
            val after = c.lockAfter
            val label = stringResource(R.string.ui_lock_after)
            FormRow(label) {
                Dropdown(label, LockAfter.CHOICES.map { Choice(it, lockAfterName(it)) }, after.choice, { c.setLockAfter(after.copy(choice = it)) })
            }
            Reveal(after.choice == LockAfter.CUSTOM) {
                FormRow(stringResource(R.string.ui_lock_own)) {
                    Row(horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space4)) {
                        NumberField(stringResource(R.string.ui_number), after.count) { c.setLockAfter(c.lockAfter.copy(count = it)) }
                        Dropdown(
                            stringResource(R.string.ui_unit),
                            listOf(Choice(false, stringResource(R.string.ui_minutes)), Choice(true, stringResource(R.string.ui_hours))),
                            after.hours, { c.setLockAfter(after.copy(hours = it)) }, Modifier.width(132.dp),
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun lockAfterName(choice: String): String = stringResource(
    when (choice) {
        "0" -> R.string.ui_lock_now
        "1" -> R.string.ui_lock_minute
        "5" -> R.string.ui_lock_five
        "15" -> R.string.ui_lock_fifteen
        else -> R.string.ui_lock_own
    },
)
