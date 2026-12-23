package bombvault.halleluja.design.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.LinkAnnotation
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextLinkStyles
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.withLink
import androidx.compose.ui.text.withStyle
import bombvault.halleluja.design.R
import bombvault.halleluja.design.model.NoteBlock
import bombvault.halleluja.design.model.NoteSpan
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimRowTone
import io.github.junkerderprovinz.glimstone.GlimStatusDot
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.GlimType
import io.github.junkerderprovinz.glimstone.accentInk
import io.github.junkerderprovinz.glimstone.glimType

/** What the releases since the last look brought, the newest first. */
@Composable
fun NewsSheet(c: AppController, close: () -> Unit) {
    val news = remember { c.newsShown.map { it to c.notesOf(it) } }
    BottomSheet(
        stringResource(R.string.ui_news), close,
        actions = { leave ->
            Btn(stringResource(R.string.ui_close), GlimGlyphs.close, leave)
            Btn(stringResource(R.string.ui_news_page), GlimGlyphs.github, { c.host.link("$REPO/releases/tag/v${news.first().first}") })
        },
        list = {
            news.forEach { (release, blocks) ->
                item { GlimText(stringResource(R.string.ui_app_version, release), Modifier.padding(top = GlimMetrics.space4).semantics { heading() }, GlimTextStep.Title) }
                items(blocks) { Note(it) { page -> c.host.link(page) } }
            }
        },
    ) {}
}

@Composable
private fun Note(block: NoteBlock, open: (String) -> Unit) {
    val colors = GlimTheme.colors
    val body = glimType(GlimMetrics.textSubline, GlimType.TRACKING_SUBLINE, color = colors.stoneTextSub)
    when (block) {
        is NoteBlock.Heading -> Text(
            written(block.spans, open),
            Modifier.padding(top = GlimMetrics.space4).semantics { heading() },
            style = if (block.large) glimType(GlimMetrics.textBody, 0f, GlimType.strong, colors.stoneText) else body.copy(color = colors.stoneText, fontWeight = GlimType.strong),
        )
        is NoteBlock.Point -> Row(horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space4)) {
            GlimStatusDot(GlimRowTone.Idle, Modifier.padding(top = GlimMetrics.space3))
            Text(written(block.spans, open), style = body)
        }
        is NoteBlock.Text -> Text(written(block.spans, open), style = body)
        NoteBlock.Rule -> Unit
    }
}

@Composable
private fun written(spans: List<NoteSpan>, open: (String) -> Unit): AnnotatedString {
    val link = TextLinkStyles(SpanStyle(color = GlimTheme.colors.accentInk))
    val ink = GlimTheme.colors.stoneText
    return buildAnnotatedString {
        spans.forEach { span ->
            val page = span.link
            val style = SpanStyle(
                color = if (page == null && (span.strong || span.code)) ink else Color.Unspecified,
                fontWeight = GlimType.strong.takeIf { span.strong },
                fontFamily = FontFamily.Monospace.takeIf { span.code },
            )
            withStyle(style) {
                if (page == null) append(span.text) else withLink(LinkAnnotation.Clickable(page, link) { open(page) }) { append(span.text) }
            }
        }
    }
}

/** Leads to the news of an update until the person has looked at them. */
@Composable
fun NewsDot(c: AppController, modifier: Modifier = Modifier) {
    if (c.newsWaits) GlimStatusDot(GlimRowTone.Ok, modifier)
}
