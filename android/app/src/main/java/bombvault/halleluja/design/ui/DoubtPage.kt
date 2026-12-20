package bombvault.halleluja.design.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.BasicText
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import bombvault.halleluja.design.Proof
import bombvault.halleluja.design.R
import io.github.junkerderprovinz.glimstone.GlimCard
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.glimType

/** What a server showed that the person has to trust before its page opens. */
sealed interface Doubt {
    val print: String

    /** A certificate Android cannot verify, [first] when no other one was trusted before. */
    data class Certificate(override val print: String, val first: Boolean) : Doubt

    /** Another key over the relay than the one the app knows. */
    class Key(val key: ByteArray) : Doubt {
        override val print = Proof.fingerprint(key)
    }
}

/** Stands over the page of the server [name] until the person trusts what it showed. */
@Composable
fun DoubtPage(name: String, doubt: Doubt, onCancel: () -> Unit, onTrust: () -> Unit) {
    val colors = GlimTheme.colors
    val (title, body, trust) = when {
        doubt is Doubt.Key -> Triple(R.string.ui_skey_title, R.string.ui_skey_body, R.string.ui_skey_trust)
        (doubt as Doubt.Certificate).first -> Triple(R.string.ui_trust_title, R.string.ui_trust_body, R.string.ui_trust)
        else -> Triple(R.string.ui_cert_title, R.string.ui_cert_body, R.string.ui_cert_trust)
    }
    Column(Modifier.fillMaxSize().background(colors.stoneGround).verticalScroll(rememberScrollState()).padding(GlimMetrics.space6)) {
        GlimCard(title = stringResource(title)) {
            Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space6)) {
                GlimText(stringResource(body, name))
                Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space2)) {
                    GlimText(stringResource(R.string.ui_fingerprint), step = GlimTextStep.Subline, color = colors.stoneTextSub)
                    SelectionContainer {
                        BasicText(doubt.print, style = glimType(GlimMetrics.textMeta, 0f, color = colors.stoneText).copy(fontFamily = FontFamily.Monospace))
                    }
                }
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space3, Alignment.End)) {
                    Btn(stringResource(R.string.ui_cancel), GlimGlyphs.reject, onCancel)
                    Btn(stringResource(trust), GlimGlyphs.shieldOn, onTrust, main = true)
                }
            }
        }
    }
}
