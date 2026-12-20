package bombvault.halleluja.design.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.input.InputTransformation
import androidx.compose.foundation.text.input.OutputTransformation
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.text.input.maxLength
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusDirection
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.R
import bombvault.halleluja.design.model.PhraseFields
import bombvault.halleluja.design.model.phraseWords
import io.github.junkerderprovinz.glimstone.GlimGlyph
import io.github.junkerderprovinz.glimstone.GlimGlyphData
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimLabelMode
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimSelector
import io.github.junkerderprovinz.glimstone.GlimSelectorItem
import io.github.junkerderprovinz.glimstone.GlimSelectorScale
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextField
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.GlimType
import io.github.junkerderprovinz.glimstone.glimOutline
import io.github.junkerderprovinz.glimstone.glimSurface
import java.time.DayOfWeek
import java.time.format.TextStyle
import kotlinx.coroutines.flow.drop

/** One choice of a [Strip] or a [Dropdown]. */
class Choice<T>(val value: T, val label: String, val glyph: GlimGlyphData? = null)

/** A strip of a few choices. How much of each shows follows the look's choice for tabs. */
@Composable
fun <T> Strip(label: String, choices: List<Choice<T>>, value: T, onPick: (T) -> Unit, modifier: Modifier = Modifier) {
    if (LocalLook.current.tabs == GlimLabelMode.Glyph && choices.all { it.glyph != null }) {
        GlyphStrip(label, choices, value, onPick, modifier)
        return
    }
    val words = LocalLook.current.tabs == GlimLabelMode.Text
    Hued(modifier) {
        GlimSelector(
            choices.mapIndexed { i, o -> GlimSelectorItem(i.toString(), o.label, if (words) null else o.glyph) },
            choices.indexOfFirst { it.value == value }.toString(),
            { onPick(choices[it.toInt()].value) },
            label = label,
            scale = GlimSelectorScale.Small,
        )
    }
}

/** A strip that shows each choice by its glyph alone and reads its name out. */
@Composable
fun <T> GlyphStrip(label: String, choices: List<Choice<T>>, value: T, onPick: (T) -> Unit, modifier: Modifier = Modifier) = Segments(label, modifier) {
    choices.forEach { o ->
        val on = o.value == value
        Segment(on, { onPick(o.value) }, Modifier.weight(1f), Role.RadioButton) {
            GlimGlyph(o.glyph!!, Modifier.semantics { contentDescription = o.label }, size = 16.dp, color = if (on) GlimTheme.colors.accentContrast else GlimTheme.colors.stoneTextSub)
        }
    }
}

/** The days of the week, of which any can be on. */
@Composable
fun DayStrip(days: Set<DayOfWeek>, onToggle: (DayOfWeek) -> Unit) {
    val locale = appLocale()
    Segments(stringResource(R.string.ui_sched_days)) {
        DayOfWeek.entries.forEach { day ->
            val on = day in days
            Segment(on, { onToggle(day) }, Modifier.weight(1f), Role.Checkbox) {
                GlimText(day.getDisplayName(TextStyle.SHORT_STANDALONE, locale).trimEnd('.'), step = GlimTextStep.Meta, weight = GlimType.medium, color = if (on) GlimTheme.colors.accentContrast else GlimTheme.colors.stoneTextSub, maxLines = 1)
            }
        }
    }
}

@Composable
private fun Segments(label: String, modifier: Modifier = Modifier, content: @Composable RowScope.() -> Unit) = Hued(modifier) {
    val c = GlimTheme.colors
    Row(
        Modifier.fillMaxWidth().glimSurface(c.stoneSurface3, glimOutline(c.shape.pill)).padding(GlimMetrics.space2).semantics { contentDescription = label },
        horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space2),
        content = content,
    )
}

@Composable
private fun Segment(on: Boolean, onClick: () -> Unit, modifier: Modifier, role: Role, content: @Composable () -> Unit) {
    val c = GlimTheme.colors
    val pill = glimOutline(c.shape.pill)
    Box(
        modifier
            .heightIn(min = GlimMetrics.btnHKey)
            .then(if (on) Modifier.glimSurface(c.accent, pill, GlimTheme.lighting.accent, GlimTheme.lighting.sheen) else Modifier)
            .clickable(remember { MutableInteractionSource() }, indication = null, role = role, onClick = onClick)
            .semantics { selected = on },
        contentAlignment = Alignment.Center,
    ) { content() }
}

// The field a list or a picker opens from.
@Composable
private fun Opener(label: String, value: String, glyph: GlimGlyphData, atEnd: Boolean, modifier: Modifier = Modifier, menu: @Composable (close: () -> Unit) -> Unit) {
    var open by remember { mutableStateOf(false) }
    val c = GlimTheme.colors
    Row(
        modifier
            .heightIn(min = GlimMetrics.btnHKey)
            .glimSurface(c.fieldRest, glimOutline(c.shape.control))
            .clickable(remember { MutableInteractionSource() }, indication = null, role = Role.DropdownList) { open = true }
            .semantics { contentDescription = "$label: $value" }
            .padding(horizontal = GlimMetrics.space6),
        horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space4),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (!atEnd) GlimGlyph(glyph, color = c.stoneTextSub)
        GlimText(value, Modifier.weight(1f, fill = atEnd), maxLines = 1)
        if (atEnd) GlimGlyph(glyph, color = c.stoneTextSub)
        if (open) Float({ open = false }, atStart = true) { menu { open = false } }
    }
}

@Composable
private fun Option(text: String, on: Boolean, modifier: Modifier = Modifier, onClick: () -> Unit) {
    val c = GlimTheme.colors
    Box(
        modifier
            .heightIn(min = 44.dp)
            .glimSurface(if (on) c.accentSoft else Color.Transparent, glimOutline(c.shape.control))
            .clickable(remember { MutableInteractionSource() }, indication = null, role = Role.RadioButton, onClick = onClick)
            .semantics { selected = on }
            .padding(horizontal = GlimMetrics.space6),
        contentAlignment = Alignment.CenterStart,
    ) { GlimText(text, weight = if (on) GlimType.strong else GlimType.regular, maxLines = 1) }
}

/** A field that opens a list of [choices], floating over the page. */
@Composable
fun <T> Dropdown(label: String, choices: List<Choice<T>>, value: T, onPick: (T) -> Unit, modifier: Modifier = Modifier.width(192.dp)) =
    Opener(label, choices.firstOrNull { it.value == value }?.label.orEmpty(), GlimGlyphs.expand, atEnd = true, modifier) { close ->
        Column(
            Modifier.width(IntrinsicSize.Max).widthIn(min = 160.dp, max = 320.dp).heightIn(max = 320.dp).verticalScroll(rememberScrollState()).padding(GlimMetrics.space2),
        ) {
            choices.forEach { o -> Option(o.label, o.value == value, Modifier.fillMaxWidth()) { onPick(o.value); close() } }
        }
    }

private const val MINUTE_STEP = 5

/** A field with a time of day that opens a list of hours beside one of minutes. */
@Composable
fun TimePicker(minutes: Int, onPick: (Int) -> Unit) {
    val label = stringResource(R.string.ui_time)
    Opener(label, clockText(minutes), GlimGlyphs.clock, atEnd = false) {
        Row(Modifier.padding(GlimMetrics.space2), horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space2), verticalAlignment = Alignment.CenterVertically) {
            TimeColumn(stringResource(R.string.ui_hour), 0..23, minutes / 60) { onPick(it * 60 + minutes % 60) }
            GlimText(":", weight = GlimType.strong, color = GlimTheme.colors.stoneTextMuted)
            TimeColumn(stringResource(R.string.ui_minute), 0..55 step MINUTE_STEP, minutes % 60 / MINUTE_STEP * MINUTE_STEP) { onPick(minutes / 60 * 60 + it) }
        }
    }
}

@Composable
private fun TimeColumn(label: String, values: IntProgression, value: Int, onPick: (Int) -> Unit) {
    val all = values.toList()
    val list = rememberLazyListState((all.indexOf(value) - 2).coerceAtLeast(0))
    LazyColumn(Modifier.width(64.dp).heightIn(max = 220.dp).semantics { contentDescription = label }, list) {
        items(all.size) { i -> Option("%02d".format(all[i]), all[i] == value, Modifier.fillMaxWidth()) { onPick(all[i]) } }
    }
}

/** A small field for a whole number from 1 to 999. */
@Composable
fun NumberField(label: String, value: Int, onChange: (Int) -> Unit) {
    val state = rememberTextFieldState(value.toString())
    val change by rememberUpdatedState(onChange)
    LaunchedEffect(state) { snapshotFlow { state.text.toString().toIntOrNull() }.drop(1).collect { n -> if (n != null && n > 0) change(n) } }
    GlimTextField(
        state, label, Modifier.width(72.dp),
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
        inputTransformation = InputTransformation.maxLength(3),
    )
}

/** A field with its name above it. */
@Composable
fun Field(label: String, state: TextFieldState, placeholder: String = "", keyboard: KeyboardType = KeyboardType.Text, error: String? = null, tip: String? = null) {
    Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space3)) {
        Named(label, tip)
        GlimTextField(state, label, Modifier.fillMaxWidth(), placeholder, error, keyboardOptions = plain(keyboard))
    }
}

// What is typed here is an address, a name or a password, so the keyboard neither corrects nor learns it.
private fun plain(type: KeyboardType) = KeyboardOptions(capitalization = KeyboardCapitalization.None, autoCorrectEnabled = false, keyboardType = type)

private val Dots = OutputTransformation { replace(0, length, "\u2022".repeat(length)) }

/** A password field with the eye that shows what is typed. */
@Composable
fun SecretField(label: String, state: TextFieldState, error: String? = null, tip: String? = null) {
    var shown by remember { mutableStateOf(false) }
    val c = GlimTheme.colors
    Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space3)) {
        Named(label, tip)
        Box {
            GlimTextField(state, label, Modifier.fillMaxWidth(), error = error, keyboardOptions = plain(KeyboardType.Password), outputTransformation = if (shown) null else Dots)
            val name = stringResource(if (shown) R.string.ui_key_hide else R.string.ui_key_show)
            Box(
                Modifier
                    .align(Alignment.TopEnd)
                    .size(GlimMetrics.btnHKey, GlimMetrics.btnH)
                    .clickable(remember { MutableInteractionSource() }, indication = null, role = Role.Button) { shown = !shown }
                    .semantics { contentDescription = name },
                contentAlignment = Alignment.Center,
            ) { GlimGlyph(if (shown) GlimGlyphs.eyeOff else GlimGlyphs.eye, color = c.stoneTextSub) }
        }
    }
}

/** The twelve words of a phrase in two columns. Words pasted into one field spread over the ones after it. */
@Composable
fun PhraseGrid(label: String, fields: PhraseFields, onChange: (PhraseFields) -> Unit, tip: String? = null, error: String? = null) {
    val c = GlimTheme.colors
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Named(label, tip, Modifier.weight(1f))
        GlimText(
            stringResource(R.string.ui_phrase_count, fields.filled),
            step = GlimTextStep.Meta,
            color = if (fields.complete) c.statusOkText else c.stoneTextMuted,
        )
    }
    val current by rememberUpdatedState(fields)
    val change by rememberUpdatedState(onChange)
    Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space4)) {
        fields.words.indices.chunked(2).forEach { row ->
            Row(horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space4)) {
                row.forEach { i -> WordField(i, fields.words[i], Modifier.weight(1f)) { change(current.put(i, it)) } }
            }
        }
    }
    if (error != null) GlimText(error, step = GlimTextStep.Subline, color = c.statusFailText)
}

@Composable
private fun WordField(index: Int, word: String, modifier: Modifier, onType: (String) -> Unit) {
    val state = rememberTextFieldState(word)
    val type by rememberUpdatedState(onType)
    val shown by rememberUpdatedState(word)
    val focus = LocalFocusManager.current
    LaunchedEffect(word) { if (phraseWords(state.text.toString()).singleOrNull().orEmpty() != word) state.setTextAndPlaceCursorAtEnd(word) }
    LaunchedEffect(state) {
        snapshotFlow { state.text.toString() }.drop(1).collect { text ->
            val typed = phraseWords(text)
            if (typed.size > 1 || typed.singleOrNull().orEmpty() != shown) type(text)
            if (typed.size > 1 && typed.first() == shown) state.setTextAndPlaceCursorAtEnd(shown)
            if (typed.size == 1 && text.last().isWhitespace()) {
                state.setTextAndPlaceCursorAtEnd(typed.single())
                focus.moveFocus(FocusDirection.Next)
            }
        }
    }
    val c = GlimTheme.colors
    Row(
        modifier.glimSurface(c.fieldRest, glimOutline(c.shape.control)).padding(start = GlimMetrics.space4),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        GlimText("${index + 1}", Modifier.width(18.dp), GlimTextStep.Meta, color = c.stoneTextMuted)
        GlimTextField(
            state, stringResource(R.string.ui_phrase_word, index + 1), Modifier.weight(1f),
            keyboardOptions = plain(KeyboardType.Text).copy(imeAction = if (index < 11) ImeAction.Next else ImeAction.Done),
        )
    }
}
