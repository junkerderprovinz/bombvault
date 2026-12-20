package bombvault.halleluja.design.ui

import android.os.Build
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.R
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.GlimType
import io.github.junkerderprovinz.glimstone.accentInk
import io.github.junkerderprovinz.glimstone.glimOutline
import io.github.junkerderprovinz.glimstone.glimSurface
import io.github.junkerderprovinz.glimstone.glimType
import kotlinx.coroutines.delay

private const val HOME = "https://github.com/junkerderprovinz"
const val REPO = "$HOME/bombvault"
private const val BITCOIN = "bc1q078lt57t4n5zq5md3knz3ythum0w78zmjw5eda"

// Goes up together with GLIMSTONE_REF in the Android workflow.
private const val GLIMSTONE = "5.2.3"

@Composable
fun InfoPage(c: AppController, host: HostState) = SubPage(c, stringResource(R.string.ui_set_info)) {
    LaunchedEffect(Unit) { c.loadVersions() }
    Card(stringResource(R.string.ui_card_version), stringResource(R.string.ui_version_tip)) {
        val page = "$REPO/releases/latest"
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            GlimText(stringResource(R.string.app_name), Modifier.weight(1f), weight = GlimType.strong)
            VersionLink(c, host.version, page)
        }
        Row(Modifier.align(Alignment.End), horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space4), verticalAlignment = Alignment.CenterVertically) {
            NewsDot(c)
            Btn(stringResource(R.string.ui_news), GlimGlyphs.whatsNew, c::openNews)
        }
    }
    Card(stringResource(R.string.ui_card_components), stringResource(R.string.ui_components_tip)) {
        Component(c, "BombVault Engine", stringResource(R.string.ui_component_engine), host.version, REPO)
        Component(c, "restic", stringResource(R.string.ui_component_restic), c.versions?.restic, "https://github.com/restic/restic")
        Component(c, "rclone", stringResource(R.string.ui_component_rclone), c.versions?.rclone, "https://github.com/rclone/rclone")
        Component(c, "GlimStone", stringResource(R.string.ui_component_glimstone), GLIMSTONE, "$HOME/glimstone")
    }
    Card(stringResource(R.string.ui_card_help), stringResource(R.string.ui_report_tip)) { Report(c, host) }
    Card(stringResource(R.string.ui_card_about)) { About(c) }
}

@Composable
private fun VersionLink(c: AppController, version: String, page: String) = GlimText(
    version,
    Modifier.clickable(remember { MutableInteractionSource() }, indication = null, role = Role.Button) { c.host.link(page) }.padding(vertical = GlimMetrics.space3),
    color = GlimTheme.colors.accentInk,
)

@Composable
private fun Component(c: AppController, name: String, tip: String, version: String?, repo: String) {
    Row(Modifier.fillMaxWidth().heightIn(min = 32.dp), verticalAlignment = Alignment.CenterVertically) {
        Named(name, tip, Modifier.weight(1f))
        if (version != null) VersionLink(c, version, "$repo/releases/latest")
    }
}

@Composable
private fun Report(c: AppController, host: HostState) {
    val colors = GlimTheme.colors
    val look = c.look
    val report = """
        app:      ${host.version} (versionCode ${host.versionCode})
        platform: android ${Build.VERSION.RELEASE}
        language: ${appLocale().language}
        look:     theme=${c.theme.name.lowercase()} accent=${look.accent.ifEmpty { "system" }} rainbow=${if (look.rainbow) "on" else "off"}
    """.trimIndent()
    SelectionContainer {
        Text(
            report,
            Modifier.fillMaxWidth().glimSurface(colors.stoneSurface2, glimOutline(colors.shape.control)).padding(GlimMetrics.space6),
            style = glimType(GlimMetrics.textMeta, 0f, color = colors.stoneTextSub).copy(fontFamily = FontFamily.Monospace),
        )
    }
    var copied by remember { mutableStateOf(false) }
    LaunchedEffect(copied) {
        if (copied) {
            delay(2000)
            copied = false
        }
    }
    Column(Modifier.fillMaxWidth().padding(top = GlimMetrics.space6), verticalArrangement = Arrangement.spacedBy(GlimMetrics.space6)) {
        Btn(
            stringResource(if (copied) R.string.ui_report_copied else R.string.ui_report_copy), GlimGlyphs.copy,
            {
                c.host.copy(report)
                copied = true
            },
            Modifier.align(Alignment.End), main = true, key = true,
        )
        LinkTile(stringResource(R.string.ui_help_guide), GlimGlyphs.book, colors.brandDocs, { c.host.link("$REPO/blob/main/docs/android.md") }, stringResource(R.string.ui_open))
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun About(c: AppController) {
    val colors = GlimTheme.colors
    val gap = Arrangement.spacedBy(GlimMetrics.space4)
    Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space8)) {
        GlimText(stringResource(R.string.ui_about_text), color = colors.stoneTextSub)
        GlimText(stringResource(R.string.ui_about_give), color = colors.stoneTextSub)
        FlowRow(horizontalArrangement = gap, verticalArrangement = gap) {
            LinkTile(stringResource(R.string.ui_give_coffee), GlimGlyphs.coffee, colors.brandCoffee, { c.host.link("https://buymeacoffee.com/junkerderprovinz") })
            LinkTile("PayPal", GlimGlyphs.payPal, colors.brandPaypal, { c.host.link("https://www.paypal.com/donate/?hosted_button_id=76FVV52TKXTUS") })
            LinkTile(stringResource(R.string.ui_give_crypto), GlimGlyphs.bitcoin, colors.brandBitcoin, {
                c.host.copy(BITCOIN)
                c.say(R.string.ui_crypto_copied)
            })
        }
        GlimText(stringResource(R.string.ui_about_talk), color = colors.stoneTextSub)
        FlowRow(horizontalArrangement = gap, verticalArrangement = gap) {
            LinkTile("GitHub", GlimGlyphs.github, colors.brandGithub, { c.host.link(REPO) })
            LinkTile("Discord", GlimGlyphs.discord, colors.brandDiscord, { c.host.link("https://discord.gg/RSdmzWtN25") })
        }
        GlimText(
            stringResource(R.string.ui_privacy),
            Modifier.clickable(remember { MutableInteractionSource() }, indication = null, role = Role.Button) { c.host.link("$REPO/blob/main/android/PRIVACY.md") }.padding(vertical = GlimMetrics.space3),
            GlimTextStep.Meta, color = colors.accentInk,
        )
    }
}
