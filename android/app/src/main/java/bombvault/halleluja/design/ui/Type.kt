package bombvault.halleluja.design.ui

import androidx.compose.runtime.Composable
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.em
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.GlimType
import io.github.junkerderprovinz.glimstone.glimType

/** The sizes of the house type as the screens use them. */
object Txt {
    val status: TextStyle
        @Composable get() = glimType(GlimMetrics.textStatus, GlimType.TRACKING_STATUS, GlimType.strong, GlimTheme.colors.stoneText).copy(lineHeight = 1.2.em)
    val page: TextStyle
        @Composable get() = glimType(18.sp, GlimType.TRACKING_TITLE, GlimType.strong, GlimTheme.colors.stoneText)
    val title: TextStyle
        @Composable get() = glimType(GlimMetrics.textTitle, GlimType.TRACKING_TITLE, GlimType.strong, GlimTheme.colors.stoneText).copy(lineHeight = 1.375.em)
    val name: TextStyle
        @Composable get() = glimType(GlimMetrics.textBody, GlimType.TRACKING_BODY, GlimType.medium, GlimTheme.colors.stoneText).copy(lineHeight = 1.4.em)
    val body: TextStyle
        @Composable get() = glimType(GlimMetrics.textBody, GlimType.TRACKING_BODY, FontWeight.Normal, GlimTheme.colors.stoneText).copy(lineHeight = 1.4.em)
    val sub: TextStyle
        @Composable get() = glimType(GlimMetrics.textSubline, GlimType.TRACKING_SUBLINE, FontWeight.Normal, GlimTheme.colors.stoneTextSub).copy(lineHeight = 1.375.em)
    val meta: TextStyle
        @Composable get() = glimType(GlimMetrics.textMeta, GlimType.TRACKING_META, GlimType.medium, GlimTheme.colors.stoneTextMuted)
}

private val Int.sp get() = androidx.compose.ui.unit.TextUnit(this.toFloat(), androidx.compose.ui.unit.TextUnitType.Sp)
