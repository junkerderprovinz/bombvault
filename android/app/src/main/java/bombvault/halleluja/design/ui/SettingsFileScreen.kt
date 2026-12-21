package bombvault.halleluja.design.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.DownloadsShelf
import bombvault.halleluja.design.PhraseError
import bombvault.halleluja.design.R
import bombvault.halleluja.design.SettingsFile
import bombvault.halleluja.design.model.CopiesModel
import bombvault.halleluja.design.model.CopiesView
import bombvault.halleluja.design.model.ImportModel
import bombvault.halleluja.design.model.ImportStep
import bombvault.halleluja.design.model.PhraseFields
import bombvault.halleluja.design.model.SettingsArea
import bombvault.halleluja.design.model.startExport
import io.github.junkerderprovinz.glimstone.GlimBadge
import io.github.junkerderprovinz.glimstone.GlimGlyph
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.GlimType
import io.github.junkerderprovinz.glimstone.accentInk
import io.github.junkerderprovinz.glimstone.glimOutline
import io.github.junkerderprovinz.glimstone.glimSurface
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch

@Composable
fun SettingsFilePage(c: AppController) = SubPage(c, stringResource(R.string.ui_set_file)) {
    val step by c.host.importing.state.collectAsState()
    val copies by c.host.copies.state.collectAsState()
    val scope = rememberCoroutineScope()
    // The folder and the Keystore are read off the main thread.
    val change: (CopiesModel.() -> Unit) -> Unit = { edit -> scope.launch(Dispatchers.IO) { c.host.copies.edit() } }
    LaunchedEffect(step) { if (step == ImportStep.Done) c.settingsRestored() }
    LaunchedEffect(Unit) { change { refresh() } }
    var asking by remember { mutableStateOf(false) }
    var exporting by remember { mutableStateOf(false) }
    Card(stringResource(R.string.ui_file_contents), stringResource(R.string.ui_file_contents_tip)) {
        val always = stringResource(R.string.ui_file_always)
        FormRow(stringResource(R.string.ui_file_servers), stringResource(R.string.ui_file_servers_tip)) { OkBadge(always) }
        FormRow(stringResource(R.string.ui_file_settings), stringResource(R.string.ui_file_settings_tip)) { OkBadge(always) }
        FormRow(stringResource(R.string.ui_file_secrets), stringResource(R.string.ui_file_secrets_tip)) {
            if (copies.locked && copies.plan.credentials) OkBadge(stringResource(R.string.ui_file_in)) else GlimBadge(stringResource(R.string.ui_file_out))
        }
        FormRow(stringResource(R.string.ui_file_backups), stringResource(R.string.ui_file_backups_tip)) { GlimBadge(stringResource(R.string.ui_file_never)) }
    }
    Card(stringResource(R.string.ui_copies), stringResource(R.string.ui_copies_tip)) {
        Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space6)) {
            CopiesBand(copies) { on -> change { setPlan(copies.plan.copy(on = on)) } }
            copies.failed?.let { GlimNotice(stringResource(R.string.ui_copies_failed, it), tone = GlimNoticeTone.Fail) }
            Reveal(copies.plan.on) {
                val plan = copies.plan
                FormRow(stringResource(R.string.ui_copies_every), stringResource(R.string.ui_copies_every_tip)) {
                    NumberField(stringResource(R.string.ui_copies_every), plan.everyDays) { n -> change { setPlan(state.value.plan.copy(everyDays = n)) } }
                }
                FormRow(stringResource(R.string.ui_copies_at), stringResource(R.string.ui_copies_at_tip)) {
                    Box { TimePicker(plan.minutes) { m -> change { setPlan(state.value.plan.copy(minutes = m)) } } }
                }
                FormRow(stringResource(R.string.ui_copies_keep), stringResource(R.string.ui_copies_keep_tip)) {
                    NumberField(stringResource(R.string.ui_copies_keep), plan.keep) { n -> change { setPlan(state.value.plan.copy(keep = n)) } }
                }
                FormRow(stringResource(R.string.ui_copies_folder), stringResource(R.string.ui_copies_folder_tip)) {
                    GlimText(copies.folder.ifEmpty { DownloadsShelf.FOLDER.trimEnd('/') }, color = GlimTheme.colors.stoneTextSub)
                }
                Row(Modifier.align(Alignment.End), horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space6)) {
                    if (copies.folder.isNotEmpty()) Btn(stringResource(R.string.ui_reset), GlimGlyphs.undo, { change { setFolder("", "") } })
                    Btn(stringResource(R.string.ui_copies_folder_pick), GlimGlyphs.folderOpen, c.host::pickCopyFolder)
                }
            }
            PasswordBand(copies.locked)
            Row(Modifier.align(Alignment.End), horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space6)) {
                if (copies.locked) Btn(stringResource(R.string.ui_file_password_remove), GlimGlyphs.trash, { change { setPassword(null) } })
                Btn(stringResource(if (copies.locked) R.string.ui_file_password_replace else R.string.ui_file_password_add), GlimGlyphs.key, { asking = true })
            }
            if (copies.locked) {
                SwitchRow(stringResource(R.string.ui_file_creds), copies.plan.credentials, { on -> change { setPlan(state.value.plan.copy(credentials = on)) } }, stringResource(R.string.ui_file_creds_tip))
            }
        }
    }
    Card(stringResource(R.string.ui_file_move)) {
        Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space8)) {
            (step as? ImportStep.Refused)?.let {
                GlimNotice(
                    stringResource(
                        when (it.why) {
                            SettingsFile.Why.Kind -> R.string.ui_file_refused_kind
                            SettingsFile.Why.Version -> R.string.ui_file_refused_version
                            SettingsFile.Why.Broken -> R.string.ui_file_refused
                        },
                    ),
                    tone = GlimNoticeTone.Fail, onDismiss = c.host.importing::cancel, dismissLabel = stringResource(R.string.ui_close),
                )
            }
            Row(Modifier.align(Alignment.End), horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space6)) {
                Btn(stringResource(R.string.ui_file_export), GlimGlyphs.exportGlyph, { startExport(copies.locked, { exporting = true }) { c.host.exportSettings("") } })
                Btn(stringResource(R.string.ui_file_import), GlimGlyphs.importGlyph, c.host::pickSettings)
            }
        }
    }
    if (asking) PasswordSheet({ asking = false }) { typed -> change { setPassword(typed) } }
    if (exporting) ExportSheet({ exporting = false }, c.host::exportSettings)
    when (val now = step) {
        is ImportStep.Password -> UnlockSheet(c, now.wrong)
        is ImportStep.Words -> WordsSheet(c, now.error)
        is ImportStep.Preview -> PreviewSheet(c.host.importing, now)
        else -> Unit
    }
}

/** The switch, the newest and the next copy, and a pill per copy kept. */
@Composable
private fun CopiesBand(copies: CopiesView, onSwitch: (Boolean) -> Unit) {
    val c = GlimTheme.colors
    Column(
        Modifier.fillMaxWidth().glimSurface(c.stoneSurface2, glimOutline(c.shape.control)).padding(GlimMetrics.space8),
        verticalArrangement = Arrangement.spacedBy(GlimMetrics.space6),
    ) {
        SwitchRow(stringResource(R.string.ui_copies_on), copies.plan.on, onSwitch)
        Row(verticalAlignment = Alignment.Bottom, horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space6)) {
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(GlimMetrics.space3)) {
                Moment(stringResource(R.string.ui_copies_latest), copies.made.firstOrNull()?.let { whenText(it.epochSecond) } ?: stringResource(R.string.ui_copies_none))
                copies.next?.let { Moment(stringResource(R.string.ui_copies_next), whenText(it.epochSecond)) }
            }
            val kept = minOf(copies.made.size, copies.plan.keep)
            Column(horizontalAlignment = Alignment.End, verticalArrangement = Arrangement.spacedBy(GlimMetrics.space3)) {
                Slots(kept, copies.plan.keep, copies.plan.on)
                GlimText(stringResource(R.string.ui_copies_kept, kept, copies.plan.keep), step = GlimTextStep.Subline, color = c.stoneTextSub)
            }
        }
    }
}

@Composable
private fun Moment(label: String, value: String) = Column {
    GlimText(label, step = GlimTextStep.Subline, color = GlimTheme.colors.stoneTextSub)
    GlimText(value, weight = GlimType.strong)
}

/** The kept copies in the accent, the next one framed while the switch is on, and the rest faint. */
@Composable
private fun Slots(stored: Int, keep: Int, on: Boolean) {
    val c = GlimTheme.colors
    val length = minOf(keep, MAX_SLOTS)
    val filled = if (keep > MAX_SLOTS) (stored * length + keep / 2) / keep else stored
    Row(Modifier.widthIn(max = 220.dp).clearAndSetSemantics {}, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
        repeat(length) { i ->
            val pill = Modifier.size(8.dp, 20.dp)
            val shape = RoundedCornerShape(3.dp)
            when {
                i < filled -> Box(pill.background(c.accent, shape))
                i == filled && on -> Box(pill.border(2.dp, c.accent, shape))
                else -> Box(pill.background(c.stoneText.copy(alpha = 0.14f), shape))
            }
        }
    }
}

// Past thirty the bar stays thirty long and fills in proportion, so it never wraps.
private const val MAX_SLOTS = 30

@Composable
private fun PasswordBand(locked: Boolean) {
    val c = GlimTheme.colors
    Row(
        Modifier.fillMaxWidth().glimSurface(c.accentSoft, glimOutline(c.shape.control)).padding(GlimMetrics.space8),
        horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space6), verticalAlignment = Alignment.CenterVertically,
    ) {
        GlimGlyph(if (locked) GlimGlyphs.shieldOn else GlimGlyphs.unlock, size = 22.dp, color = c.accentInk)
        GlimText(stringResource(if (locked) R.string.ui_file_locked else R.string.ui_file_open), Modifier.weight(1f, fill = false), weight = GlimType.strong)
        InfoBubble(stringResource(R.string.ui_file_band_tip))
    }
}

@Composable
private fun PasswordSheet(close: () -> Unit, onPick: (String) -> Unit) {
    val password = rememberTextFieldState()
    val again = rememberTextFieldState()
    val same = password.text.contentEquals(again.text)
    BottomSheet(
        stringResource(R.string.ui_file_password_add), close, stringResource(R.string.ui_file_password_tip),
        actions = { leave ->
            Btn(stringResource(R.string.ui_cancel), GlimGlyphs.reject, leave)
            val take = {
                onPick(password.text.toString())
                leave()
            }
            Btn(stringResource(R.string.ui_apply), GlimGlyphs.check, if (same && password.text.isNotEmpty()) take else null, main = true)
        },
    ) {
        SecretField(stringResource(R.string.ui_f_password), password)
        SecretField(stringResource(R.string.ui_file_password_again), again, if (again.text.isNotEmpty() && !same) stringResource(R.string.ui_file_password_differs) else null)
    }
}

/** A password for this one export, which may stay empty for an open file. */
@Composable
private fun ExportSheet(close: () -> Unit, onExport: (String) -> Unit) {
    val password = rememberTextFieldState()
    val again = rememberTextFieldState()
    val same = password.text.contentEquals(again.text)
    BottomSheet(
        stringResource(R.string.ui_file_export), close, stringResource(R.string.ui_file_secrets_tip),
        actions = { leave ->
            Btn(stringResource(R.string.ui_cancel), GlimGlyphs.reject, leave)
            val export = {
                onExport(password.text.toString())
                leave()
            }
            Btn(stringResource(R.string.ui_file_export), GlimGlyphs.exportGlyph, if (same) export else null, main = true)
        },
    ) {
        SecretField(stringResource(R.string.ui_f_password), password, tip = stringResource(R.string.ui_file_password_tip))
        SecretField(stringResource(R.string.ui_file_password_again), again, if (again.text.isNotEmpty() && !same) stringResource(R.string.ui_file_password_differs) else null)
    }
}

@Composable
private fun UnlockSheet(c: AppController, wrong: Boolean) {
    val password = rememberTextFieldState()
    BottomSheet(
        stringResource(R.string.ui_file_import), c.host.importing::cancel, stringResource(R.string.ui_file_ask_password),
        actions = { leave ->
            Btn(stringResource(R.string.ui_cancel), GlimGlyphs.reject, leave)
            Btn(stringResource(R.string.ui_next), GlimGlyphs.forward, if (password.text.isNotEmpty()) ({ c.unlockSettings(password.text.toString()) }) else null, main = true)
        },
    ) { SecretField(stringResource(R.string.ui_f_password), password, if (wrong) stringResource(R.string.ui_file_wrong) else null) }
}

@Composable
private fun WordsSheet(c: AppController, error: PhraseError?) {
    var fields by remember { mutableStateOf(PhraseFields()) }
    BottomSheet(
        stringResource(R.string.ui_file_import), c.host.importing::cancel,
        actions = { leave ->
            Btn(stringResource(R.string.ui_cancel), GlimGlyphs.reject, leave)
            Btn(stringResource(R.string.ui_next), GlimGlyphs.forward, if (fields.complete) ({ c.host.importing.words(fields.phrase) }) else null, main = true)
        },
    ) {
        PhraseGrid(
            stringResource(R.string.ui_file_words), fields, { fields = it }, stringResource(R.string.ui_file_ask_words),
            fields.tooMany?.let { stringResource(R.string.ui_pair_err_count, it) } ?: error?.let { phraseError(it) },
        )
        PasteWords(c, fields) { fields = it }
    }
}

/** What the picked file holds, before it takes the place of the settings here. */
@Composable
private fun PreviewSheet(importing: ImportModel, file: ImportStep.Preview) {
    BottomSheet(
        stringResource(R.string.ui_file_import), importing::cancel, sub = file.name.ifEmpty { null },
        actions = { leave ->
            Btn(stringResource(R.string.ui_cancel), GlimGlyphs.reject, leave)
            Btn(stringResource(R.string.ui_file_replace), GlimGlyphs.importGlyph, importing::confirm, main = true)
        },
    ) {
        GlimText(stringResource(R.string.ui_file_holds), weight = GlimType.strong)
        if (file.exportedAt > 0) Held(R.string.ui_file_exported, whenText(file.exportedAt))
        if (file.app.isNotEmpty()) Held(R.string.ui_file_version, file.app)
        Held(R.string.ui_set_server, file.servers.toString())
        Held(R.string.ui_file_logins, stringResource(if (file.withCredentials) R.string.ui_file_in else R.string.ui_file_out))
        val areas = file.areas.map {
            stringResource(
                when (it) {
                    SettingsArea.Servers -> R.string.ui_set_server
                    SettingsArea.Look -> R.string.ui_set_look
                    SettingsArea.Phone -> R.string.ui_group_phone
                },
            )
        }
        Held(R.string.ui_file_areas, areas.joinToString())
        GlimNotice(stringResource(R.string.ui_file_replaces), tone = GlimNoticeTone.Warn)
    }
}

@Composable
private fun Held(label: Int, value: String) = FormRow(stringResource(label)) { GlimText(value) }
