package bombvault.halleluja.design.ui

import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.lerp
import io.github.junkerderprovinz.glimstone.GlimArt
import io.github.junkerderprovinz.glimstone.GlimArtData
import io.github.junkerderprovinz.glimstone.GlimColors
import io.github.junkerderprovinz.glimstone.GlimEmptyState
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.LocalGlimColors
import io.github.junkerderprovinz.glimstone.isLight

/** The stone a picture is drawn in, deeper on the light ramp, where the house stone barely stands off a tile. */
internal fun GlimColors.forPictures(): GlimColors = if (!isLight) this else copy(
    stoneSurface3 = lerp(stoneSurface3, stoneText, 0.28f),
    stoneGround = lerp(stoneGround, stoneText, 0.12f),
)

@Composable
fun Picture(art: GlimArtData, modifier: Modifier = Modifier, small: Boolean = false) {
    val colors = GlimTheme.colors
    CompositionLocalProvider(LocalGlimColors provides remember(colors) { colors.forPictures() }) { GlimArt(art, modifier, small) }
}

/** An empty state under a [Picture]; its [action] keeps the colours of the page. */
@Composable
fun EmptyState(title: String, art: GlimArtData, modifier: Modifier = Modifier, hint: String? = null, nested: Boolean = false, action: (@Composable () -> Unit)? = null) {
    val colors = GlimTheme.colors
    CompositionLocalProvider(LocalGlimColors provides remember(colors) { colors.forPictures() }) {
        GlimEmptyState(title, modifier, art = art, hint = hint, nested = nested, action = action?.let { { CompositionLocalProvider(LocalGlimColors provides colors, content = it) } })
    }
}
