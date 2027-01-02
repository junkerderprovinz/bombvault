package bombvault.halleluja.design.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.R
import io.github.junkerderprovinz.glimstone.GlimCoffeeMark
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimReadmeButton
import io.github.junkerderprovinz.glimstone.GlimReadmeButtons
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.GlimType
import io.github.junkerderprovinz.glimstone.accentInk

private const val HOME = "https://github.com/junkerderprovinz"
const val REPO = "$HOME/bombvault"
// The brands' own colours, the same on both themes.
private val GITHUB = Color(0xFF181717)
private val INK = Color(0xFF161616)
private const val BITCOIN = "bc1q078lt57t4n5zq5md3knz3ythum0w78zmjw5eda"

// Goes up together with the dependency in app/build.gradle.kts.
private const val GLIMSTONE = "5.5.0"

@Composable
fun InfoPage(c: AppController, host: HostState) = SubPage(c, stringResource(R.string.ui_set_info)) {
    LaunchedEffect(Unit) { c.loadVersions() }
    Card(stringResource(R.string.ui_card_version), stringResource(R.string.ui_version_tip)) {
        val page = "$REPO/releases/latest"
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            GlimText(stringResource(R.string.app_name), Modifier.weight(1f), weight = GlimType.strong)
            VersionLink(c, host.version, page)
        }
        CardActions {
            Box(propagateMinConstraints = true) {
                Btn(stringResource(R.string.ui_news), GlimGlyphs.whatsNew, c::openNews)
                NewsDot(c, Modifier.align(Alignment.TopEnd).padding(GlimMetrics.space4))
            }
        }
    }
    Card(stringResource(R.string.ui_card_components)) {
        Component(c, "BombVault Engine", stringResource(R.string.ui_component_engine), host.version, REPO)
        val linked = c.versions?.libraries.orEmpty()
        // Adiantum tags its versions and publishes no releases.
        Component(c, "Adiantum", stringResource(R.string.ui_component_adiantum), linked["Adiantum"], "https://github.com/lukechampine/adiantum", "tags")
        Component(c, "age", stringResource(R.string.ui_component_age), linked["age"], "https://github.com/FiloSottile/age")
        Component(c, "rclone", stringResource(R.string.ui_component_rclone), c.versions?.rclone, "https://github.com/rclone/rclone")
        Component(c, "restic", stringResource(R.string.ui_component_restic), c.versions?.restic, "https://github.com/restic/restic")
        Component(c, "Yggdrasil", stringResource(R.string.ui_component_yggdrasil), linked["Yggdrasil"], "https://github.com/yggdrasil-network/yggdrasil-go")
        Component(c, "ParleyPort", stringResource(R.string.ui_component_parleyport), linked["ParleyPort"], "$HOME/parleyport")
        Component(c, "GlimStone", stringResource(R.string.ui_component_glimstone), GLIMSTONE, "$HOME/glimstone")
    }
    Card(stringResource(R.string.ui_card_help), stringResource(R.string.ui_about_talk) + "\n\n" + stringResource(R.string.ui_report_tip)) { Help(c) }
    Card(stringResource(R.string.ui_card_about)) { About(c) }
}

@Composable
private fun VersionLink(c: AppController, version: String, page: String) = GlimText(
    version,
    Modifier.clickable(remember { MutableInteractionSource() }, indication = null, role = Role.Button) { c.host.link(page) }.padding(vertical = GlimMetrics.space3),
    color = GlimTheme.colors.accentInk,
)

@Composable
private fun Component(c: AppController, name: String, tip: String, version: String?, repo: String, page: String = "releases/latest") {
    Row(Modifier.fillMaxWidth().heightIn(min = 32.dp), verticalAlignment = Alignment.CenterVertically) {
        Named(name, tip, Modifier.weight(1f))
        if (version != null) VersionLink(c, version, "$repo/$page")
    }
}

@Composable
private fun Help(c: AppController) {
    val colors = GlimTheme.colors
    GlimReadmeButtons {
        GlimReadmeButton("GitHub", GlimGlyphs.github, colors.brandGithub, GITHUB, Color.White, { c.host.link(REPO) })
        GlimReadmeButton("Discord", GlimGlyphs.discord, colors.brandDiscord, Color(0xFF5865F2), Color.White, { c.host.link("https://discord.gg/RSdmzWtN25") })
        GlimReadmeButton(
            stringResource(R.string.ui_help_guide), GlimGlyphs.manual, colors.brandDocs, Color(0xFFFFDD00), INK,
            { c.host.link("$REPO/blob/main/docs/android.md") }, litGlyph = GlimGlyphs.manualOpen,
        )
        GlimReadmeButton(stringResource(R.string.ui_report), GlimGlyphs.diagnostics, colors.stoneText, GITHUB, Color.White, { c.host.saveReport() })
    }
}

@Composable
private fun About(c: AppController) {
    val colors = GlimTheme.colors
    Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space8)) {
        GlimText(stringResource(R.string.ui_about_text), color = colors.stoneTextSub)
        GlimText(stringResource(R.string.ui_about_give), color = colors.stoneTextSub)
        GlimReadmeButtons {
            GlimReadmeButton(stringResource(R.string.ui_give_coffee), GlimCoffeeMark, { c.window = Window.Donate(Give.Coffee) })
            GlimReadmeButton("PayPal", GlimGlyphs.payPal, colors.brandPaypal, Color(0xFF003087), Color.White, { c.window = Window.Donate(Give.PayPal) })
            GlimReadmeButton(stringResource(R.string.ui_give_crypto), GlimGlyphs.bitcoin, colors.brandBitcoin, Color(0xFFF7931A), INK, {
                c.host.copy(BITCOIN)
                c.say(R.string.ui_crypto_copied)
            })
        }
        GlimText(
            stringResource(R.string.ui_privacy),
            Modifier.clickable(remember { MutableInteractionSource() }, indication = null, role = Role.Button) { c.host.link("$REPO/blob/main/android/PRIVACY.md") }.padding(vertical = GlimMetrics.space3),
            GlimTextStep.Meta, color = colors.accentInk,
        )
    }
}
