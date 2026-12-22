package bombvault.halleluja.design.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import bombvault.halleluja.design.R
import bombvault.halleluja.design.model.MoveProblem
import bombvault.halleluja.design.model.MoveStep
import bombvault.halleluja.design.model.MoveUi
import bombvault.halleluja.design.model.PhraseFields
import bombvault.halleluja.design.model.RootStep
import bombvault.halleluja.design.model.isDesktopKey
import io.github.junkerderprovinz.glimstone.GlimBusyRing
import io.github.junkerderprovinz.glimstone.GlimBusyRingSize
import io.github.junkerderprovinz.glimstone.GlimEmptyState
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimPictures
import io.github.junkerderprovinz.glimstone.GlimProgressBar
import io.github.junkerderprovinz.glimstone.GlimRowTone
import io.github.junkerderprovinz.glimstone.GlimSwitch
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme

/** Brings the last backup of an old phone to this one, one step after the other. */
@Composable
fun MoveScreen(c: AppController) = SubPage(c, stringResource(R.string.ui_move_page)) {
    val ui by c.move.state.collectAsState()
    val number = listOf(MoveStep.Where, MoveStep.Key, MoveStep.Found).indexOf(ui.step) + 1
    if (number > 0 && !c.moveWaits) {
        GlimText(stringResource(R.string.ui_move_step, number), Modifier.padding(horizontal = GlimMetrics.space4), GlimTextStep.Meta, color = GlimTheme.colors.stoneTextSub)
    }
    if (ui.problem != null && ui.problem != MoveProblem.NotAKey) GlimNotice(problemText(ui), tone = GlimNoticeTone.Fail)
    when {
        c.moveWaits -> WaitCard(stringResource(R.string.ui_engine_wait), onCancel = { c.back() })
        ui.step == MoveStep.Where -> WhereCard(c)
        ui.step == MoveStep.Key -> KeyCard(c, ui)
        ui.step == MoveStep.Search -> GlimEmptyState(stringResource(R.string.ui_move_opening), hint = ui.place?.label) { GlimBusyRing(size = GlimBusyRingSize.Large) }
        ui.step == MoveStep.Found -> Found(c, ui)
        ui.step == MoveStep.Run -> RunningCard(ui)
        else -> DoneCard(c, ui)
    }
}

@Composable
private fun WhereCard(c: AppController) = Card(stringResource(R.string.ui_move_where)) {
    TipRow(stringResource(R.string.ui_move_card), stringResource(R.string.ui_move_card_tip), GlimGlyphs.flash, onClick = { c.window = Window.PickFolder(FolderUse.Move) })
    ListRow(stringResource(R.string.ui_stor_net), glyph = GlimGlyphs.network, onClick = { c.window = Window.PickPlace(NETWORK) })
    ListRow(stringResource(R.string.ui_stor_cloud), glyph = GlimGlyphs.cloud, onClick = { c.window = Window.PickPlace(CLOUD) })
    ListRow(stringResource(R.string.ui_stor_obj), glyph = GlimGlyphs.tabStorage, onClick = { c.window = Window.PickPlace(OBJECTS) })
}

@Composable
private fun KeyCard(c: AppController, ui: MoveUi) {
    var fields by remember { mutableStateOf(PhraseFields()) }
    Card(stringResource(R.string.ui_move_key)) {
        Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space6)) {
            PhraseGrid(
                stringResource(R.string.ui_move_words), fields, { fields = it }, stringResource(R.string.ui_move_key_tip),
                fields.tooMany?.let { stringResource(R.string.ui_pair_err_count, it) } ?: ui.refused?.let { phraseError(it) },
            )
            val paste = {
                val text = c.host.paste()
                if (isDesktopKey(text)) c.moveLook(text) else if (text.isNotBlank()) fields = fields.put(0, text)
            }
            Btn(stringResource(R.string.ui_pair_paste), GlimGlyphs.paste, paste, Modifier.fillMaxWidth(), key = true)
            val ready = fields.complete || isDesktopKey(fields.phrase)
            Btn(stringResource(R.string.ui_move_open), GlimGlyphs.unlock, if (ready) ({ c.moveLook(fields.phrase) }) else null, Modifier.fillMaxWidth(), main = true, key = true)
        }
    }
}

@Composable
private fun Found(c: AppController, ui: MoveUi) {
    val phone = ui.phone ?: return
    val root by c.root.state.collectAsState()
    Card(stringResource(R.string.ui_move_found)) {
        val size = sizeOf(phone.apps.sumOf { it.bytes } + phone.sets.sumOf { it.bytes })
        ListRow(phone.device.ifEmpty { stringResource(R.string.ui_move_old) }, glyph = GlimGlyphs.phone, sub = stringResource(R.string.ui_move_last, whenInText(phone.at)) + " · $size")
    }
    if (ui.unfit.isNotEmpty()) Unfit(ui.unfit.map { it.label.ifEmpty { it.packageName } })
    Card(stringResource(R.string.ui_move_takes)) {
        Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space3)) {
            if (phone.apps.isNotEmpty()) {
                val any = ui.movable.isNotEmpty()
                TipRow(
                    stringResource(R.string.ui_group_apps), stringResource(if (ui.root) R.string.ui_move_apps_root else R.string.ui_move_apps_ask), GlimGlyphs.tabApps,
                    sub = if (any) appsText(ui.movable.size) else stringResource(R.string.ui_needs_root),
                    picked = ui.apps.isNotEmpty(), enabled = any, onClick = { c.move.allApps(ui.apps.isEmpty()) },
                )
            }
            if (ui.movableSets.isNotEmpty()) {
                val count = ui.movableSets.size
                TipRow(
                    stringResource(R.string.ui_card_folders), null, GlimGlyphs.folder,
                    sub = pluralStringResource(R.plurals.ui_folders, count, count) + " · " + sizeOf(ui.movableSets.sumOf { it.bytes }),
                    picked = ui.sets.isNotEmpty(), onClick = { c.move.allSets(ui.sets.isEmpty()) },
                )
            }
            if (phone.settings != null) {
                TipRow(stringResource(R.string.ui_move_plans), stringResource(R.string.ui_move_plans_tip), GlimGlyphs.schedules, picked = ui.settings, onClick = { c.move.setSettings(!ui.settings) })
            }
            if (ui.root && phone.wifi) {
                TipRow(stringResource(R.string.ui_wifi_name), null, GlimGlyphs.network, picked = ui.wifi, onClick = { c.move.setWifi(!ui.wifi) })
            }
            ui.movableRecords.forEach { r -> TipRow(recordName(r), null, recordGlyph(r), picked = r in ui.records, onClick = { c.move.toggleRecord(r) }) }
        }
        val tip = when (root.step) {
            RootStep.Waiting -> R.string.ui_acc_root_asking
            RootStep.NotFound -> R.string.ui_acc_root_none
            else -> R.string.ui_move_apps_root
        }
        TipRow(stringResource(R.string.ui_use_root), stringResource(tip), GlimGlyphs.key) {
            GlimSwitch(stringResource(R.string.ui_use_root), root.on, if (root.askable) ({ c.moveRoot(it) }) else null, hideLabel = true)
        }
    }
    val all = ui.apps.size == ui.movable.size && ui.sets.size == ui.movableSets.size && (ui.settings || phone.settings == null) &&
        (ui.wifi || !ui.root || !phone.wifi) && ui.records == ui.movableRecords
    val some = ui.apps.isNotEmpty() || ui.sets.isNotEmpty() || ui.settings || ui.wifi || ui.records.isNotEmpty()
    Btn(stringResource(if (all) R.string.ui_move_all else R.string.ui_move_some), GlimGlyphs.restore, if (some) c::moveGo else null, Modifier.fillMaxWidth(), main = true, key = true)
}

@Composable
private fun RunningCard(ui: MoveUi) {
    val title = stringResource(R.string.ui_move_running)
    val labels = ui.phone?.apps.orEmpty().associate { it.packageName to it.label }
    StatusCard(GlimRowTone.Active, title, labels[ui.job.current] ?: ui.job.current) {
        val percent = if (ui.job.total > 0) ui.job.done * 100 / ui.job.total else null
        GlimProgressBar(percent?.let { it / 100f }, title)
        if (percent != null) GlimText(stringResource(R.string.ui_percent, percent), step = GlimTextStep.Subline, color = GlimTheme.colors.stoneTextSub)
    }
}

@Composable
private fun DoneCard(c: AppController, ui: MoveUi) {
    if (ui.job.errors.isNotEmpty()) GlimNotice(stringResource(R.string.ui_move_left, ui.job.errors.joinToString("\n")), tone = GlimNoticeTone.Warn)
    val next = if (c.scheduleOn) stringResource(R.string.ui_move_next, nextRunInText(c)) else stringResource(R.string.ui_move_no_plan)
    GlimEmptyState(stringResource(R.string.ui_move_done), art = GlimPictures.statusOk, hint = next) {
        Btn(stringResource(R.string.ui_move_home), GlimGlyphs.dashboard, c::moveDone, Modifier.fillMaxWidth(), main = true, key = true)
    }
}

@Composable
private fun problemText(ui: MoveUi): String = when (ui.problem) {
    MoveProblem.WrongKey -> stringResource(R.string.ui_move_wrong)
    MoveProblem.NothingFound -> stringResource(R.string.ui_move_nothing)
    MoveProblem.Unreachable -> stringResource(R.string.ui_move_away)
    MoveProblem.OwnBackups -> stringResource(R.string.ui_move_own)
    MoveProblem.Busy -> stringResource(R.string.ui_busy)
    else -> ui.detail
}
