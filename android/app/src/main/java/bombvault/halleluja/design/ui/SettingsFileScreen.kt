package bombvault.halleluja.design.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.PhraseError
import bombvault.halleluja.design.R
import bombvault.halleluja.design.SettingsFile
import bombvault.halleluja.design.model.ImportModel
import bombvault.halleluja.design.model.ImportStep
import bombvault.halleluja.design.model.PhraseFields
import bombvault.halleluja.design.model.SettingsArea
import io.github.junkerderprovinz.glimstone.GlimBadge
import io.github.junkerderprovinz.glimstone.GlimGlyph
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.GlimType
import io.github.junkerderprovinz.glimstone.accentInk
import io.github.junkerderprovinz.glimstone.glimOutline
import io.github.junkerderprovinz.glimstone.glimSurface

@Composable
fun SettingsFilePage(c: AppController) = SubPage(c, stringResource(R.string.ui_set_file)) {
    val step by c.host.importing.state.collectAsState()
    LaunchedEffect(step) { if (step == ImportStep.Done) c.settingsRestored() }
    var password by remember { mutableStateOf<String?>(null) }
    var credentials by remember { mutableStateOf(true) }
    var asking by remember { mutableStateOf(false) }
    Card(stringResource(R.string.ui_file_contents), stringResource(R.string.ui_file_contents_tip)) {
        val always = stringResource(R.string.ui_file_always)
        FormRow(stringResource(R.string.ui_file_servers), stringResource(R.string.ui_file_servers_tip)) { OkBadge(always) }
        FormRow(stringResource(R.string.ui_file_settings), stringResource(R.string.ui_file_settings_tip)) { OkBadge(always) }
        FormRow(stringResource(R.string.ui_file_secrets), stringResource(R.string.ui_file_secrets_tip)) {
            if (password != null && credentials) OkBadge(stringResource(R.string.ui_file_in)) else GlimBadge(stringResource(R.string.ui_file_out))
        }
        FormRow(stringResource(R.string.ui_file_backups), stringResource(R.string.ui_file_backups_tip)) { GlimBadge(stringResource(R.string.ui_file_never)) }
    }
    Card(stringResource(R.string.ui_file_move)) {
        Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space8)) {
            PasswordBand(password != null)
            Row(Modifier.align(Alignment.End)) {
                if (password == null) {
                    Btn(stringResource(R.string.ui_file_password_add), GlimGlyphs.unlock, { asking = true })
                } else {
                    Btn(stringResource(R.string.ui_file_password_remove), GlimGlyphs.trash, { password = null })
                }
            }
            if (password != null) SwitchRow(stringResource(R.string.ui_file_creds), credentials, { credentials = it }, stringResource(R.string.ui_file_creds_tip))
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
                Btn(stringResource(R.string.ui_file_export), GlimGlyphs.exportGlyph, { c.host.exportSettings(password, credentials) })
                Btn(stringResource(R.string.ui_file_import), GlimGlyphs.importGlyph, c.host::pickSettings)
            }
        }
    }
    if (asking) {
        PasswordSheet({ asking = false }) {
            password = it
            credentials = true
        }
    }
    when (val now = step) {
        is ImportStep.Password -> UnlockSheet(c, now.wrong)
        is ImportStep.Words -> WordsSheet(c, now.error)
        is ImportStep.Preview -> PreviewSheet(c.host.importing, now)
        else -> Unit
    }
}

@Composable
private fun PasswordBand(locked: Boolean) {
    val c = GlimTheme.colors
    Row(
        Modifier.fillMaxWidth().glimSurface(c.accentSoft, glimOutline(c.shape.control)).padding(GlimMetrics.space8),
        horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space6), verticalAlignment = Alignment.CenterVertically,
    ) {
        GlimGlyph(GlimGlyphs.unlock, size = 22.dp, color = c.accentInk)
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
