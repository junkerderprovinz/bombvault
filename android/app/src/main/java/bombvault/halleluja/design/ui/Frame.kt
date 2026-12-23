package bombvault.halleluja.design.ui

import androidx.compose.foundation.Image
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import bombvault.halleluja.design.R
import io.github.junkerderprovinz.glimstone.GlimGlyph
import io.github.junkerderprovinz.glimstone.GlimGlyphData
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimListSelectionBar
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.GlimType
import io.github.junkerderprovinz.glimstone.glimSurface
import io.github.junkerderprovinz.glimstone.glimType

private val CARD_GAP = 22.dp

/** Room under the last card for the floating button. */
val FAB_ROOM = 88.dp

/** Room beside the floating button, for what shows up at the lower edge next to it. */
val FAB_SIDE = 72.dp

@Composable
fun Logo(size: Dp) = Image(painterResource(R.drawable.logo), null, Modifier.size(size))

/** A button that is its glyph alone and reads its [label] out. */
@Composable
fun GlyphBtn(glyph: GlimGlyphData, label: String, onClick: () -> Unit, modifier: Modifier = Modifier) {
    Box(
        modifier
            .size(48.dp)
            .clickable(remember { MutableInteractionSource() }, indication = null, role = Role.Button, onClick = onClick)
            .semantics { contentDescription = label },
        contentAlignment = Alignment.Center,
    ) { GlimGlyph(glyph, size = 24.dp) }
}

/** A tab's page: the logo, its name and the gear over the cards. */
@Composable
fun TabPage(c: AppController, title: String, bottom: Dp = GlimMetrics.space8, content: @Composable ColumnScope.() -> Unit) = Framed(
    bottom,
    content,
) {
    Box(Modifier.padding(start = 12.dp, end = 10.dp)) { Logo(36.dp) }
    GlimText(title, Modifier.weight(1f).semantics { heading() }, GlimTextStep.Status, GlimType.strong, maxLines = 1)
    Box {
        GlyphBtn(GlimGlyphs.gear, stringResource(R.string.ui_tab_settings), { c.go(AppController.SETTINGS) })
        NewsDot(c, Modifier.align(Alignment.TopEnd).padding(10.dp))
    }
}

/** A page one level down, with the way back and its name over the cards. */
@Composable
fun SubPage(c: AppController, title: String, tip: String? = null, content: @Composable ColumnScope.() -> Unit) = Framed(GlimMetrics.space8, content) {
    GlyphBtn(GlimGlyphs.back, stringResource(R.string.ui_back), { c.back() })
    Named(title, tip, Modifier.weight(1f).semantics { heading() }, GlimTextStep.Title)
}

@Composable
private fun Framed(bottom: Dp, content: @Composable ColumnScope.() -> Unit, head: @Composable RowScope.() -> Unit) {
    Column(Modifier.fillMaxSize()) {
        Row(Modifier.fillMaxWidth().heightIn(min = 56.dp).padding(horizontal = GlimMetrics.space2), verticalAlignment = Alignment.CenterVertically, content = head)
        Column(
            Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(start = 12.dp, end = 12.dp, top = 20.dp, bottom = bottom),
            verticalArrangement = Arrangement.spacedBy(CARD_GAP),
            content = content,
        )
    }
}

/** Stands in for the tabs while rows are marked: how many are and what can be done to them, in one line. */
@Composable
fun SelectionDock(c: AppController, route: String) {
    val selected = stringResource(R.string.ui_selected)
    Box(Modifier.fillMaxWidth().glimSurface(GlimTheme.colors.stoneSurface, RectangleShape, GlimTheme.lighting.raised).padding(GlimMetrics.space4)) {
        GlimListSelectionBar(c.marked, { selected.format(it) }, stringResource(R.string.ui_sel_end)) {
            if (route == AppController.BACKUP) BackupMarked(c) else RestoreMarked(c)
        }
    }
}

@Composable
fun WelcomeScreen(c: AppController) {
    var phone by remember { mutableStateOf(false) }
    var server by remember { mutableStateOf(false) }
    Column(Modifier.fillMaxSize().padding(GlimMetrics.space8)) {
        Column(Modifier.weight(1f).verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(GlimMetrics.space8)) {
            Row(horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space6), verticalAlignment = Alignment.CenterVertically) {
                Logo(48.dp)
                Text(stringResource(R.string.app_name), style = glimType(24.sp, GlimType.TRACKING_STATUS, GlimType.strong, GlimTheme.colors.stoneText))
            }
            Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space2)) {
                GlimText(stringResource(R.string.ui_welcome_title), step = GlimTextStep.Status, weight = GlimType.strong)
                GlimText(stringResource(R.string.ui_welcome_sub), step = GlimTextStep.Subline, color = GlimTheme.colors.stoneTextSub)
            }
            TilePair {
                PictureTile(stringResource(R.string.ui_welcome_phone), stringResource(R.string.ui_welcome_phone_sub), PhonePictures.alone, phone) { phone = !phone }
                PictureTile(stringResource(R.string.ui_welcome_server), stringResource(R.string.ui_welcome_server_sub), PhonePictures.server, server) { server = !server }
            }
            Card { TipRow(stringResource(R.string.ui_move), stringResource(R.string.ui_move_tip), GlimGlyphs.phone, onClick = c::startMove) }
        }
        Column(Modifier.padding(top = GlimMetrics.space6), verticalArrangement = Arrangement.spacedBy(GlimMetrics.space4)) {
            Btn(stringResource(R.string.ui_next), GlimGlyphs.forward, if (phone || server) ({ c.welcomeDone(phone, server) }) else null, Modifier.fillMaxWidth(), main = true, key = true)
            Btn(stringResource(R.string.ui_skip), GlimGlyphs.signOut, c::skipWelcome, Modifier.fillMaxWidth())
        }
    }
}
