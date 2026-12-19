package bombvault.halleluja.design.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.R
import io.github.junkerderprovinz.glimstone.GlimGlyph
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimTheme

/** The top bar of the full-screen window: back, which ends it, and the server's name. */
@Composable
fun WindowBar(title: String, onBack: () -> Unit) {
    val back = stringResource(R.string.ui_close)
    Row(
        Modifier.fillMaxWidth().height(56.dp).background(GlimTheme.colors.stoneGround).padding(horizontal = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier.size(48.dp).clickable(role = Role.Button, onClick = onBack).semantics { contentDescription = back },
            contentAlignment = Alignment.Center,
        ) {
            GlimGlyph(GlimGlyphs.back, size = 22.dp, color = GlimTheme.colors.stoneText)
        }
        Text(title, Modifier.padding(start = 4.dp), style = Txt.page, maxLines = 1)
    }
}
