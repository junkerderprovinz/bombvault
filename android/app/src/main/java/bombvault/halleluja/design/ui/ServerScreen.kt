package bombvault.halleluja.design.ui

import androidx.compose.runtime.getValue
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import bombvault.halleluja.design.Server
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.R
import bombvault.halleluja.design.model.ServerView
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimSkeletonRow
import io.github.junkerderprovinz.glimstone.GlimPictures
import io.github.junkerderprovinz.glimstone.GlimSelector
import io.github.junkerderprovinz.glimstone.GlimSelectorItem
import kotlinx.coroutines.delay

@Composable
fun ServerScreen(c: AppController) {
    val host by c.host.state.collectAsState()
    val servers = host.servers
    if (servers.isEmpty()) return
    val server = servers[c.serverAt.coerceIn(servers.indices)]
    LaunchedEffect(server.id) {
        while (true) {
            c.loadServer(server)
            delay(15_000)
        }
    }
    val ui = c.serverUi
    Scrolling {
        if (servers.size > 1) {
            GlimSelector(
                servers.map { GlimSelectorItem(it.id, it.name) }, server.id, { id -> c.serverAt = servers.indexOfFirst { it.id == id } },
                label = stringResource(R.string.ui_choose_server),
            )
        }
        val online = ui is ServerUi.Ready
        Hero {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                StatusDot(if (online) Mood.Ok else if (ui is ServerUi.Asking) Mood.Neutral else Mood.Fail, live = online)
                Text(server.name, style = Txt.status)
            }
            Text(
                stringResource(if (online) R.string.ui_server_online else if (ui is ServerUi.Asking) R.string.ui_server_checking else R.string.ui_server_offline),
                Modifier.padding(top = 6.dp), style = Txt.sub,
            )
        }
        when (ui) {
            ServerUi.Asking -> NotchCard(stringResource(R.string.ui_card_jobs)) { repeat(3) { GlimSkeletonRow(index = it) } }
            ServerUi.Unreachable -> GlimNotice(stringResource(R.string.ui_server_unreach, server.name), tone = GlimNoticeTone.Fail)
            is ServerUi.Ready -> Ready(c, server, ui.view)
        }
        BigButton(stringResource(R.string.ui_open_window), { c.host.openWindow(server) }, glyph = GlimGlyphs.externalLink)
    }
}

@Composable
private fun Ready(c: AppController, server: Server, view: ServerView) {
    val warning = view.warning
    if (warning != null && c.warningClosed != warning.name + warning.at) {
        GlimNotice(
            stringResource(R.string.ui_server_warn, warning.name), tone = GlimNoticeTone.Warn,
            onDismiss = { c.warningClosed = warning.name + warning.at }, dismissLabel = stringResource(R.string.ui_dismiss_notice),
        )
    }
    NotchCard(stringResource(R.string.ui_card_jobs)) {
        if (view.jobs.isEmpty()) {
            Empty(GlimPictures.emptyServer, stringResource(R.string.ui_server_nojobs), stringResource(R.string.ui_server_nojobs_sub))
        }
        view.jobs.forEach { job ->
            ListRow(
                job.name,
                sub = when {
                    job.running -> stringResource(R.string.ui_job_running)
                    job.ok -> timeAgo(job.at)
                    else -> stringResource(R.string.ui_job_failed, timeAgo(job.at))
                },
                minHeight = 64.dp,
                trailing = {
                    StatusDot(if (job.running) Mood.Ok else if (job.ok) Mood.Ok else Mood.Fail, live = job.running)
                    when {
                        job.running && job.key != null -> QuietButton(stringResource(R.string.ui_cancel), { c.stopJob(server, job) })
                        !job.running && job.start != null && server.member != null -> QuietButton(stringResource(R.string.ui_job_start), { c.startJob(server, job) })
                    }
                },
            )
        }
    }
    NotchCard(stringResource(R.string.ui_card_runs)) {
        if (view.runs.isEmpty()) Empty(GlimPictures.emptyProtocol, stringResource(R.string.ui_noruns), "")
        view.runs.take(10).forEach { run ->
            ListRow(
                run.name,
                sub = stringResource(R.string.ui_run_sub, timeAgo(run.at), (run.seconds / 60).toInt()),
                trailing = { Badge(stringResource(if (run.ok) R.string.ui_run_ok else R.string.ui_run_failed), if (run.ok) Mood.Ok else Mood.Fail) },
            )
        }
    }
}
