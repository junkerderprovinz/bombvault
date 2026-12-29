package bombvault.halleluja.design.ui

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import bombvault.halleluja.design.R
import bombvault.halleluja.design.engine.AppEntry
import bombvault.halleluja.design.engine.PhoneRun
import bombvault.halleluja.design.model.BackupRun
import bombvault.halleluja.design.model.Happened
import bombvault.halleluja.design.model.ServerUi
import bombvault.halleluja.design.model.history
import io.github.junkerderprovinz.glimstone.GlimFieldRow
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme
import java.time.ZoneId

@Composable
fun HistoryScreen(c: AppController, host: HostState) = TabPage(c, stringResource(R.string.ui_tab_history)) {
    val ui by c.restore.state.collectAsState()
    val servers = host.servers.mapNotNull { s -> (c.serverUi(s) as? ServerUi.Ready)?.let { s.name to it.report.view } }.toMap()
    val days = remember(ui.runs, ui.events, ui.phoneRuns, servers) { history(ui.runs, ui.events, servers, ZoneId.systemDefault(), ui.phoneRuns) }
    if (noBackups(c, host, ui, days.isEmpty())) return@TabPage
    days.forEach { (day, events) ->
        Column(Modifier.padding(horizontal = GlimMetrics.space4)) {
            GlimText(dayText(day), Modifier.semantics { heading() }, GlimTextStep.Meta, color = GlimTheme.colors.stoneTextMuted)
            events.forEach { EventRow(c, it, ui.labels) }
        }
    }
}

/** Who started a backup, or null for one without a note of that. */
@Composable
private fun originOf(run: PhoneRun?): String? = run?.let { stringResource(if (it.plan.isEmpty()) R.string.ui_by_hand else R.string.ui_set_schedule) }

/** What the backup that ended [at] did, with the way to choose from it. */
@Composable
fun StandSheet(c: AppController, at: Long, close: () -> Unit) {
    val ui by c.restore.state.collectAsState()
    val run = ui.runAt(at)
    if (run == null) {
        LaunchedEffect(Unit) { close() }
        return
    }
    BottomSheet(
        stringResource(R.string.ui_stand_title, whenInText(at)), close,
        actions = { leave ->
            Btn(stringResource(R.string.ui_close), GlimGlyphs.close, leave)
            Btn(
                stringResource(R.string.ui_stand_open), GlimGlyphs.restore,
                {
                    c.restore.chooseAt(at)
                    c.go(AppController.RESTORE)
                },
                main = true,
            )
        },
    ) {
        GlimFieldRow(stringResource(R.string.ui_last_start), whenText(run.by?.startedAt ?: at))
        GlimFieldRow(stringResource(R.string.ui_last_saved), savedBy(run))
        originOf(run.by)?.let { GlimFieldRow(stringResource(R.string.ui_stand_by), it) }
        FormRow(stringResource(R.string.ui_protected), stringResource(R.string.ui_protected_tip)) {
            if (run.protected) OkBadge(stringResource(R.string.ui_yes)) else GlimText(stringResource(R.string.ui_no), step = GlimTextStep.Subline)
        }
        run.by?.note?.ifEmpty { null }?.let { GlimFieldRow(stringResource(R.string.ui_backup_note), it) }
        run.by?.failure?.let { GlimNotice(reasonOf(it), tone = if (run.by.hasFailures) GlimNoticeTone.Fail else GlimNoticeTone.Warn) }
    }
}

@Composable
private fun EventRow(c: AppController, event: Happened, labels: Map<String, AppEntry>) {
    val time = clockOf(event.at)
    @Composable
    fun named(target: String) = labels[target]?.label ?: subjectText(target)
    when (event) {
        is Happened.Backup -> ListRow(
            stringResource(R.string.ui_event_backup), glyph = GlimGlyphs.backupNow,
            sub = listOfNotNull(time, savedBy(event.run).ifEmpty { null }, originOf(event.run.by), event.run.by?.note?.ifEmpty { null }, event.run.by?.failure?.let { reasonOf(it) }).joinToString(" · "),
            onClick = { c.window = Window.Stand(event.at) },
        ) {
            if (event.run.by?.hasFailures == true) FailBadge(stringResource(R.string.ui_run_failed))
            if (event.run.protected) OkBadge(stringResource(R.string.ui_protected))
        }
        is Happened.BackupFailed -> ListRow(
            stringResource(R.string.ui_event_backup), glyph = GlimGlyphs.backupNow,
            sub = listOfNotNull(time, named(event.target).ifEmpty { null }, event.failure?.let { reasonOf(it) }).joinToString(" · "),
        ) { FailBadge(stringResource(R.string.ui_run_failed)) }
        is Happened.BackupEmpty -> ListRow(
            stringResource(R.string.ui_event_backup), glyph = GlimGlyphs.backupNow,
            sub = listOfNotNull(time, named(event.run.subject).ifEmpty { null }, originOf(event.run)).joinToString(" · "),
        ) { OkBadge(stringResource(R.string.ui_run_ok)) }
        is Happened.Restore -> ListRow(
            stringResource(R.string.ui_event_restore), glyph = GlimGlyphs.restore,
            sub = listOfNotNull(time, if (event.target.isEmpty() && event.apps > 0) appsText(event.apps) else named(event.target), event.bytes.takeIf { it > 0 }?.let { sizeOf(it) }).joinToString(" · "),
        ) { if (event.ok) OkBadge(stringResource(R.string.ui_run_ok)) else FailBadge(stringResource(R.string.ui_run_failed)) }
        is Happened.ServerFailed -> ListRow(
            stringResource(R.string.ui_event_server, event.server), glyph = GlimGlyphs.server, sub = time + " · " + event.server + ", " + event.job,
        ) { FailBadge(stringResource(R.string.ui_run_failed)) }
    }
}
