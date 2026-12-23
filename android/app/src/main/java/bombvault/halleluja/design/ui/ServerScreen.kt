package bombvault.halleluja.design.ui

import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import bombvault.halleluja.design.R
import bombvault.halleluja.design.Server
import bombvault.halleluja.design.model.InstanceKind
import bombvault.halleluja.design.model.ServerJob
import bombvault.halleluja.design.model.ServerReport
import bombvault.halleluja.design.model.ServerUi
import bombvault.halleluja.design.model.ServerView
import io.github.junkerderprovinz.glimstone.GlimEmptyState
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimPictures
import io.github.junkerderprovinz.glimstone.GlimRowTone
import io.github.junkerderprovinz.glimstone.GlimSkeletonRow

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
        is ServerUi.Unreachable -> {
            val gone = if (server.seen > 0) stringResource(R.string.ui_gone_since, whenInText(server.seen)) else stringResource(R.string.ui_unreachable)
            StatusCard(GlimRowTone.Warn, server.name, gone, buildText(ui.last))
            GlimNotice(stringResource(R.string.ui_server_unreach, server.name), tone = GlimNoticeTone.Warn)
            ui.last?.let {
                Jobs(c, server, it.view.jobs, away = true)
                Runs(it.view)
            }
        }
        is ServerUi.Ready -> {
            StatusCard(GlimRowTone.Ok, server.name, stringResource(R.string.ui_since, whenInText(ui.report.since)), buildText(ui.report))
            Jobs(c, server, ui.report.view.jobs)
            Runs(ui.report.view)
        }
    }
    Btn(stringResource(R.string.ui_open_window), GlimGlyphs.link, { c.host.openWindow(server) }, Modifier.fillMaxWidth(), main = true, key = true)
}

/** What an instance is and the system it runs on, or null while it has not said. */
@Composable
fun kindText(report: ServerReport?): String? {
    val kind = when (report?.kind) {
        InstanceKind.Container -> R.string.ui_kind_container
        InstanceKind.Server -> R.string.ui_kind_server
        InstanceKind.Desktop -> R.string.ui_kind_desktop
        null -> return null
    }
    return listOf(stringResource(kind), report.system).filter { it.isNotEmpty() }.joinToString(" · ")
}

@Composable
private fun buildText(report: ServerReport?): String =
    listOfNotNull(kindText(report), report?.version?.takeIf { it.isNotEmpty() }?.let { stringResource(R.string.ui_app_version, it) }).joinToString(" · ")

/** The jobs of [server], which stand there without a way to start them while it is [away]. */
@Composable
private fun Jobs(c: AppController, server: Server, jobs: List<ServerJob>, away: Boolean = false) = Card(stringResource(R.string.ui_card_jobs)) {
    if (jobs.isEmpty()) {
        GlimEmptyState(stringResource(R.string.ui_server_nojobs), art = GlimPictures.emptyServer, hint = stringResource(R.string.ui_server_nojobs_sub, server.name), nested = true)
    }
    jobs.forEach { job ->
        // A job that ran when the server went away has ended in some way since.
        val running = job.running && !away
        val state = when {
            running -> stringResource(R.string.ui_job_running)
            job.ok || job.running -> timeAgo(job.at)
            else -> stringResource(R.string.ui_job_failed, timeAgo(job.at))
        }
        val glyph = when {
            running -> GlimGlyphs.live
            job.running -> GlimGlyphs.clock
            job.ok -> GlimGlyphs.check
            else -> GlimGlyphs.warning
        }
        ActRow(job.name, glyph, state) {
            when {
                running -> if (job.key != null) Btn(stringResource(R.string.ui_cancel), GlimGlyphs.stop, { c.stopJob(server, job) }, Modifier.snug())
                job.start != null && server.member != null -> Btn(stringResource(R.string.ui_job_start), GlimGlyphs.play, if (away) null else ({ c.startJob(server, job) }), Modifier.snug())
            }
        }
    }
}

@Composable
private fun Runs(view: ServerView) = Card(stringResource(R.string.ui_card_runs)) {
    if (view.runs.isEmpty()) GlimEmptyState(stringResource(R.string.ui_noruns), art = GlimPictures.emptyProtocol, nested = true)
    view.runs.take(RUNS_SHOWN).forEach { run ->
        ActRow(run.name, if (run.ok) GlimGlyphs.check else GlimGlyphs.warning, stringResource(R.string.ui_run_sub, timeAgo(run.at), (run.seconds / 60).toInt())) {
            if (run.ok) OkBadge(stringResource(R.string.ui_run_ok)) else FailBadge(stringResource(R.string.ui_run_failed))
        }
    }
}
