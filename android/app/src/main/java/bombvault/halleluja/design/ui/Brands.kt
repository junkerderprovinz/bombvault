package bombvault.halleluja.design.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.text.BasicText
import androidx.compose.foundation.text.TextAutoSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.junkerderprovinz.glimstone.GlimBrandMark
import io.github.junkerderprovinz.glimstone.GlimGlyph
import io.github.junkerderprovinz.glimstone.GlimGlyphData
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimMark
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.GlimType
import io.github.junkerderprovinz.glimstone.accentInk
import io.github.junkerderprovinz.glimstone.glimContrastOn
import io.github.junkerderprovinz.glimstone.glimOutline
import io.github.junkerderprovinz.glimstone.glimSurface
import io.github.junkerderprovinz.glimstone.glimType

/** A tile with a brand's mark and name that fills with the brand's [colour] under a finger. */
@Composable
private fun BrandTile(name: String, sub: String?, colour: Color, ink: Color, onClick: () -> Unit, modifier: Modifier, mark: @Composable (lit: Boolean) -> Unit) {
    val c = GlimTheme.colors
    val interaction = remember { MutableInteractionSource() }
    val lit by interaction.collectIsPressedAsState()
    Row(
        modifier
            .heightIn(min = 48.dp)
            .glimSurface(if (lit) colour else c.stoneSurface2, glimOutline(c.shape.control))
            .clickable(interaction, indication = null, role = Role.Button, onClick = onClick)
            .padding(horizontal = GlimMetrics.space7, vertical = GlimMetrics.space3),
        horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space4),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.size(32.dp, 25.dp), contentAlignment = Alignment.Center) { mark(lit) }
        Column {
            BasicText(
                name, maxLines = 1,
                autoSize = TextAutoSize.StepBased(9.sp, GlimMetrics.textBody, 0.5.sp),
                style = glimType(GlimMetrics.textBody, 0f, GlimType.strong, if (lit) ink else c.stoneText),
            )
            if (sub != null) GlimText(sub, step = GlimTextStep.Meta, color = if (lit) ink else c.stoneTextSub)
        }
    }
}

/** A storage provider, or a kind of storage, which shows [glyph] where it has no mark of its own. */
@Composable
fun ProviderTile(name: String, mark: GlimBrandMark?, onClick: () -> Unit, modifier: Modifier = Modifier, glyph: GlimGlyphData = GlimGlyphs.database) {
    val c = GlimTheme.colors
    BrandTile(name, null, mark?.tile ?: c.accent, mark?.ink ?: c.accentContrast, onClick, modifier) { lit ->
        if (mark != null) GlimMark(mark, Modifier.size(32.dp, 25.dp), lit) else GlimGlyph(glyph, size = 25.dp, color = if (lit) c.accentContrast else c.accentInk)
    }
}

/** A place on the web the app leads to, in the colour it is known by. */
@Composable
fun LinkTile(name: String, glyph: GlimGlyphData, colour: Color, onClick: () -> Unit, sub: String? = null) {
    val ink = glimContrastOn(colour)
    BrandTile(name, sub, colour, ink, onClick, Modifier) { lit -> GlimGlyph(glyph, size = 24.dp, color = if (lit) ink else colour) }
}

/** The provider a page is about: its mark on its own ground beside its name. */
@Composable
fun ProviderHead(name: String, mark: GlimBrandMark) = Row(
    Modifier.fillMaxWidth(),
    horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space6),
    verticalAlignment = Alignment.CenterVertically,
) {
    Box(Modifier.size(56.dp).glimSurface(mark.tile, glimOutline(GlimTheme.colors.shape.control)), contentAlignment = Alignment.Center) {
        GlimMark(mark, Modifier.size(36.dp), lit = true)
    }
    GlimText(name, step = GlimTextStep.Title, weight = GlimType.strong)
}
