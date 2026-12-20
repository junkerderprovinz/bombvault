package bombvault.halleluja.design.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.text.input.clearText
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalWindowInfo
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.R
import bombvault.halleluja.design.model.FolderPicker
import bombvault.halleluja.design.model.NameFault
import io.github.junkerderprovinz.glimstone.GlimGlyph
import io.github.junkerderprovinz.glimstone.GlimGlyphData
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextField
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.GlimType
import io.github.junkerderprovinz.glimstone.accentInk
import io.github.junkerderprovinz.glimstone.glimOutline
import io.github.junkerderprovinz.glimstone.glimSurface

private fun anywhere(use: FolderUse) = use == FolderUse.Storage || use == FolderUse.Move

/** Chooses a folder of the phone. A backup and a restore stay on the phone's own storage, which is all the engine reaches there. */
@Composable
fun FolderSheet(c: AppController, use: FolderUse, close: () -> Unit) {
    val host by c.host.state.collectAsState()
    val volumes = remember { c.host.volumes().filter { anywhere(use) || !it.removable } }
    var volume by remember { mutableStateOf(if (use == FolderUse.Move) volumes.last() else volumes.first()) }
    val picker = remember(volume) { FolderPicker(volume.volume) }
    var moves by remember(picker) { mutableIntStateOf(0) }
    val search = rememberTextFieldState()
    val move: (() -> Unit) -> Unit = { by ->
        by()
        moves++
        search.clearText()
    }
    val path = remember(picker, moves) { picker.path }
    val choose: () -> Unit = {
        when (use) {
            FolderUse.Storage -> c.chooseStorage(volume, path)
            FolderUse.Backup -> c.addFolder(path)
            FolderUse.Restore -> c.restore.target(path.joinToString("/"))
            FolderUse.Move -> c.moveFolder(volume, path)
        }
        close()
    }
    BottomSheet(
        stringResource(
            when (use) {
                FolderUse.Storage -> R.string.ui_pick_storage
                FolderUse.Backup -> R.string.ui_folder_add
                FolderUse.Restore -> R.string.ui_pick_restore
                FolderUse.Move -> R.string.ui_move_where
            },
        ),
        close,
        actions = { leave ->
            Btn(stringResource(R.string.ui_cancel), GlimGlyphs.reject, leave)
            Btn(stringResource(R.string.ui_pick_use), GlimGlyphs.check, if (anywhere(use) || path.isNotEmpty()) choose else null, main = true)
        },
    ) {
        if (volumes.size > 1) {
            Strip(stringResource(R.string.ui_pick_volume), volumes.map { Choice(it, it.label, if (it.removable) GlimGlyphs.flash else GlimGlyphs.phone) }, volume, { volume = it })
        }
        if (!host.access.files) {
            GlimNotice(stringResource(R.string.ui_files_none), tone = GlimNoticeTone.Warn) {
                Btn(stringResource(R.string.ui_allow), GlimGlyphs.check, c.host::openFilesAccess)
            }
        }
        PathBand(listOf(volume.label) + path) { depth -> move { picker.goTo(depth) } }
        val find = stringResource(R.string.ui_pick_search)
        GlimTextField(search, find, Modifier.fillMaxWidth(), find)
        FolderList(picker, moves, search.text.toString(), move)
    }
}

/** The way to the chosen folder, where every step leads back to itself. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun PathBand(steps: List<String>, onStep: (Int) -> Unit) {
    val c = GlimTheme.colors
    Row(
        Modifier.fillMaxWidth().glimSurface(c.accentSoft, glimOutline(c.shape.control)).padding(horizontal = GlimMetrics.space7, vertical = GlimMetrics.space3),
        horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space6), verticalAlignment = Alignment.CenterVertically,
    ) {
        GlimGlyph(GlimGlyphs.folder, size = 18.dp, color = c.accentInk)
        GlimText(stringResource(R.string.ui_pick_chosen), step = GlimTextStep.Subline, color = c.stoneTextSub)
        FlowRow(Modifier.weight(1f), itemVerticalAlignment = Alignment.CenterVertically) {
            steps.forEachIndexed { i, step ->
                if (i > 0) GlimText("/", Modifier.padding(horizontal = GlimMetrics.space2), color = c.stoneTextSub)
                if (i == steps.lastIndex) {
                    GlimText(step, Modifier.padding(vertical = GlimMetrics.space4), weight = GlimType.strong)
                } else {
                    GlimText(step, Modifier.clickable(remember { MutableInteractionSource() }, null, role = Role.Button) { onStep(i) }.padding(vertical = GlimMetrics.space4), color = c.accentInk)
                }
            }
        }
    }
}

@Composable
private fun FolderList(picker: FolderPicker, moves: Int, search: String, move: (() -> Unit) -> Unit) {
    val c = GlimTheme.colors
    val all = remember(picker, moves) { picker.children() }
    val shown = remember(all, search) { if (search.isBlank()) all else picker.matching(search) }
    var naming by remember(picker, moves) { mutableStateOf(false) }
    val height = (LocalWindowInfo.current.containerDpSize.height * 0.4f).coerceIn(160.dp, 352.dp)
    LazyColumn(Modifier.fillMaxWidth().height(height).glimSurface(c.stoneSurface2, glimOutline(c.shape.control)).padding(GlimMetrics.space3)) {
        if (picker.path.isNotEmpty()) {
            item { FolderRow(GlimGlyphs.back, "..", stringResource(R.string.ui_pick_up)) { move(picker::up) } }
        }
        if (shown.isEmpty()) {
            item {
                GlimText(
                    stringResource(if (all.isEmpty()) R.string.ui_pick_empty else R.string.ui_pick_none), Modifier.padding(GlimMetrics.space6),
                    GlimTextStep.Subline, color = c.stoneTextMuted,
                )
            }
        }
        items(shown, key = { it }) { name -> FolderRow(GlimGlyphs.folder, name, name, opens = true) { move { picker.enter(name) } } }
        item {
            if (naming) NewFolder(picker, { naming = false }, { move {} }) else FolderRow(GlimGlyphs.add, stringResource(R.string.ui_folder_new), stringResource(R.string.ui_folder_new)) { naming = true }
        }
    }
}

@Composable
private fun FolderRow(glyph: GlimGlyphData, name: String, spoken: String, opens: Boolean = false, onClick: () -> Unit) {
    val c = GlimTheme.colors
    Row(
        Modifier
            .fillMaxWidth()
            .heightIn(min = 44.dp)
            .clickable(remember { MutableInteractionSource() }, null, role = Role.Button, onClick = onClick)
            .semantics { contentDescription = spoken }
            .padding(horizontal = GlimMetrics.space6),
        horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space6), verticalAlignment = Alignment.CenterVertically,
    ) {
        GlimGlyph(glyph, size = 18.dp, color = if (opens) c.accentInk else c.stoneTextSub)
        GlimText(name, Modifier.weight(1f), weight = if (opens) GlimType.medium else GlimType.regular, color = if (opens) c.stoneText else c.stoneTextSub)
        if (opens) GlimGlyph(GlimGlyphs.forward, size = 18.dp, color = c.stoneTextMuted)
    }
}

/** Asks the name of a new folder in the list itself. */
@Composable
private fun NewFolder(picker: FolderPicker, onCancel: () -> Unit, onDone: () -> Unit) {
    val name = rememberTextFieldState()
    var fault by remember { mutableStateOf<NameFault?>(null) }
    val label = stringResource(R.string.ui_pick_name)
    Column(Modifier.padding(GlimMetrics.space3), verticalArrangement = Arrangement.spacedBy(GlimMetrics.space4)) {
        GlimTextField(
            name, label, Modifier.fillMaxWidth(), label,
            error = fault?.let { stringResource(if (it == NameFault.Taken) R.string.ui_folder_taken else R.string.ui_pick_bad_name) },
        )
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space4, Alignment.End)) {
            Btn(stringResource(R.string.ui_cancel), GlimGlyphs.reject, onCancel)
            val create = {
                fault = picker.create(name.text.toString())
                if (fault == null) onDone()
            }
            Btn(stringResource(R.string.ui_create), GlimGlyphs.add, if (name.text.isNotBlank()) create else null, main = true)
        }
    }
}
