package bombvault.halleluja.design.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.R
import bombvault.halleluja.design.Server
import bombvault.halleluja.design.model.ServerJob
import bombvault.halleluja.design.model.ServerView
import io.github.junkerderprovinz.glimstone.GlimEmptyState
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimPictures
import io.github.junkerderprovinz.glimstone.GlimRowTone
import io.github.junkerderprovinz.glimstone.GlimSkeletonRow
import io.github.junkerderprovinz.glimstone.GlimStatusDot
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.GlimType

private const val RUNS_SHOWN = 10

@Composable
fun ServerScreen(c: AppController, servers: List<Server>) = TabPage(c, stringResource(R.string.ui_tab_server)) {
    val at = c.serverAt.coerceIn(servers.indices)
    val server = servers[at]
    if (servers.size > 1) Strip(stringResource(R.string.ui_choose_server), servers.mapIndexed { i, s -> Choice(i, s.name) }, at, { c.serverAt = it })
    when (val ui = c.serverUi(server)) {
        ServerUi.Asking -> {
            StatusCard(GlimRowTone.Idle, server.name, stringResource(R.string.ui_server_checking))
            Card(stringResource(R.string.ui_card_jobs)) { repeat(3) { GlimSkeletonRow(index = it) } }
        }
        ServerUi.Unreachable -> {
            StatusCard(GlimRowTone.Fail, server.name, stringResource(R.string.ui_server_offline))
            GlimNotice(stringResource(R.string.ui_server_unreach, server.name), tone = GlimNoticeTone.Fail)
        }
        is ServerUi.Ready -> {
            StatusCard(GlimRowTone.Ok, server.name, stringResource(R.string.ui_server_online))
            Jobs(c, server, ui.view.jobs)
            Runs(ui.view)
        }
    }
    Btn(stringResource(R.string.ui_open_window), GlimGlyphs.externalLink, { c.host.openWindow(server) }, Modifier.fillMaxWidth(), main = true, key = true)
}

@Composable
private fun Jobs(c: AppController, server: Server, jobs: List<ServerJob>) = Card(stringResource(R.string.ui_card_jobs)) {
    if (jobs.isEmpty()) {
        GlimEmptyState(stringResource(R.string.ui_server_nojobs), art = GlimPictures.emptyServer, hint = stringResource(R.string.ui_server_nojobs_sub), nested = true)
    }
    jobs.forEach { job ->
        Row(
            Modifier.fillMaxWidth().heightIn(min = 64.dp),
            horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space6),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(Modifier.weight(1f)) {
                GlimText(job.name, weight = GlimType.medium)
                Row(horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space3), verticalAlignment = Alignment.CenterVertically) {
                    GlimStatusDot(if (job.running) GlimRowTone.Active else if (job.ok) GlimRowTone.Ok else GlimRowTone.Fail)
                    val state = when {
                        job.running -> stringResource(R.string.ui_job_running)
                        job.ok -> timeAgo(job.at)
                        else -> stringResource(R.string.ui_job_failed, timeAgo(job.at))
                    }
                    GlimText(state, step = GlimTextStep.Subline, color = GlimTheme.colors.stoneTextSub)
                }
            }
            when {
                job.running -> if (job.key != null) Btn(stringResource(R.string.ui_cancel), GlimGlyphs.reject, { c.stopJob(server, job) })
                job.start != null && server.member != null -> Btn(stringResource(R.string.ui_job_start), GlimGlyphs.play, { c.startJob(server, job) })
            }
        }
    }
}

@Composable
private fun Runs(view: ServerView) = Card(stringResource(R.string.ui_card_runs)) {
    if (view.runs.isEmpty()) GlimEmptyState(stringResource(R.string.ui_noruns), art = GlimPictures.emptyProtocol, nested = true)
    view.runs.take(RUNS_SHOWN).forEach { run ->
        ListRow(run.name, sub = stringResource(R.string.ui_run_sub, timeAgo(run.at), (run.seconds / 60).toInt())) {
            if (run.ok) OkBadge(stringResource(R.string.ui_run_ok)) else FailBadge(stringResource(R.string.ui_run_failed))
        }
    }
}
