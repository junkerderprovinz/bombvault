package bombvault.halleluja.design.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.R
import bombvault.halleluja.design.model.PhraseFields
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
fun SettingsFilePage(c: AppController, restore: SettingsRestore) = SubPage(c, stringResource(R.string.ui_set_file)) {
    LaunchedEffect(restore) { if (restore == SettingsRestore.Done) c.settingsRestored() }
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
            if (restore is SettingsRestore.Refused) {
                GlimNotice(
                    stringResource(
                        when (restore.why) {
                            "kind" -> R.string.ui_file_refused_kind
                            "version" -> R.string.ui_file_refused_version
                            else -> R.string.ui_file_refused
                        },
                    ),
                    tone = GlimNoticeTone.Fail, onDismiss = c.host::restoreCancel, dismissLabel = stringResource(R.string.ui_close),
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
    when (restore) {
        is SettingsRestore.Password -> UnlockSheet(c, restore.wrong)
        is SettingsRestore.Words -> WordsSheet(c, restore)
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
        stringResource(R.string.ui_file_import), c.host::restoreCancel, stringResource(R.string.ui_file_ask_password),
        actions = { leave ->
            Btn(stringResource(R.string.ui_cancel), GlimGlyphs.reject, leave)
            Btn(stringResource(R.string.ui_next), GlimGlyphs.forward, if (password.text.isNotEmpty()) ({ c.host.restorePassword(password.text.toString()) }) else null, main = true)
        },
    ) { SecretField(stringResource(R.string.ui_f_password), password, if (wrong) stringResource(R.string.ui_file_wrong) else null) }
}

@Composable
private fun WordsSheet(c: AppController, step: SettingsRestore.Words) {
    var fields by remember { mutableStateOf(PhraseFields()) }
    BottomSheet(
        stringResource(R.string.ui_file_import), c.host::restoreCancel,
        actions = { leave ->
            Btn(stringResource(R.string.ui_cancel), GlimGlyphs.reject, leave)
            Btn(stringResource(R.string.ui_next), GlimGlyphs.forward, if (fields.complete) ({ c.host.restoreWords(fields.phrase) }) else null, main = true)
        },
    ) {
        PhraseGrid(
            stringResource(R.string.ui_file_words), fields, { fields = it }, stringResource(R.string.ui_file_ask_words),
            fields.tooMany?.let { stringResource(R.string.ui_pair_err_count, it) } ?: step.error?.let { phraseError(it) },
        )
        PasteWords(c, fields) { fields = it }
    }
}
