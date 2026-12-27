package bombvault.halleluja.design.ui

import androidx.compose.foundation.lazy.items
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import bombvault.halleluja.design.R
import bombvault.halleluja.design.model.CleanupOffer
import bombvault.halleluja.design.model.CleanupProblem
import bombvault.halleluja.design.model.CleanupUi
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimProgressBar
import io.github.junkerderprovinz.glimstone.GlimSkeletonRow
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme

/** Deletes old backups: the runs the person picks, or with [lot] the older backups of apps that left the phone. */
@Composable
fun CleanupSheet(c: AppController, lot: Lot?, close: () -> Unit) {
    val ui by c.cleanup.state.collectAsState()
    val room by c.room.state.collectAsState()
    LaunchedEffect(Unit) { c.listCleanUp(lot) }
    val empty = ui.offers.isEmpty() && ui.removed.isEmpty()
    val choosing = ui.phase == CleanupUi.Phase.Choose && !empty
    BottomSheet(
        stringResource(if (lot == null) R.string.ui_clean else R.string.ui_quick_gone), close,
        sub = if (lot == null) roomText(room) else stringResource(R.string.ui_quick_gone_tip).takeIf { choosing },
        picture = PhonePictures.thrownAway,
        actions = { leave ->
            Btn(stringResource(if (choosing) R.string.ui_cancel else R.string.ui_close), GlimGlyphs.close, leave)
            if (choosing) {
                val delete = stringResource(R.string.ui_delete)
                if (ui.ids.isEmpty()) Btn(delete, GlimGlyphs.trash, null) else AskBtn(delete, GlimGlyphs.trash, stringResource(R.string.ui_delete_ask), { c.cleanUp(lot) })
            }
        },
        list = {
            if (ui.phase != CleanupUi.Phase.Choose) return@BottomSheet
            items(ui.offers, key = { it.at }) { offer ->
                TipRow(whenText(offer.at), null, GlimGlyphs.backupNow, sub = offerText(offer), picked = offer.at in ui.chosen, onClick = { c.cleanup.toggle(offer.at) })
            }
            items(ui.removed, key = { it.packageName }) { app ->
                val label = app.label.ifEmpty { app.packageName }
                ListRow(label, lead = { AppIcon(app.packageName, label) }, sub = "${backupsText(app.ids.size)} · ${sizeOf(app.frees)}")
            }
        },
    ) {
        when (ui.phase) {
            CleanupUi.Phase.Loading, CleanupUi.Phase.Done -> repeat(3) { GlimSkeletonRow(index = it) }
            CleanupUi.Phase.Choose -> {
                if (!empty && lot == null) Quiet(stringResource(R.string.ui_clean_tip))
                Quiet(
                    when {
                        empty -> stringResource(R.string.ui_clean_empty)
                        ui.ids.isEmpty() -> stringResource(R.string.ui_clean_none)
                        else -> stringResource(R.string.ui_clean_frees, sizeOf(ui.frees))
                    },
                )
            }
            CleanupUi.Phase.Running -> {
                GlimProgressBar(ui.job.percent.takeIf { it > 0 }?.let { it / 100f }, stringResource(R.string.ui_job_running))
                Quiet(stringResource(R.string.ui_percent, ui.job.percent))
            }
            CleanupUi.Phase.Failed -> GlimNotice(problemText(ui), tone = GlimNoticeTone.Fail)
        }
    }
}

@Composable
private fun Quiet(text: String) = GlimText(text, step = GlimTextStep.Subline, color = GlimTheme.colors.stoneTextSub)

@Composable
private fun offerText(offer: CleanupOffer): String {
    val what = if (offer.apps > 0 || offer.sets.isEmpty()) appsText(offer.apps) else pluralStringResource(R.plurals.ui_folders, offer.sets.size, offer.sets.size)
    return "${sizeOf(offer.frees)} · $what"
}

@Composable
private fun problemText(ui: CleanupUi): String = when (ui.problem) {
    CleanupProblem.HasToStay -> stringResource(R.string.ui_clean_stay)
    CleanupProblem.ListIsOld -> stringResource(R.string.ui_clean_old)
    CleanupProblem.AppendOnly -> stringResource(R.string.ui_clean_locked)
    CleanupProblem.Busy -> stringResource(R.string.ui_busy)
    else -> ui.detail
}
