package bombvault.halleluja.design.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.R
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.GlimType

/** The top bar of the full-screen window: back, which ends it, and the server's name. */
@Composable
fun WindowBar(title: String, onBack: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().height(56.dp).background(GlimTheme.colors.stoneGround).padding(horizontal = GlimMetrics.space2),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        GlyphBtn(GlimGlyphs.back, stringResource(R.string.ui_back), onBack)
        GlimText(title, step = GlimTextStep.Title, weight = GlimType.strong, maxLines = 1)
    }
}
