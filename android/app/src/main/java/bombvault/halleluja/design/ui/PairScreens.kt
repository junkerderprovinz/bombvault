package bombvault.halleluja.design.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.res.stringResource
import bombvault.halleluja.design.R
import bombvault.halleluja.design.Server
import bombvault.halleluja.design.model.PhraseFields
import bombvault.halleluja.design.model.Refusal
import bombvault.halleluja.design.model.ServerUi
import bombvault.halleluja.design.model.report
import io.github.junkerderprovinz.glimstone.GlimBadge
import io.github.junkerderprovinz.glimstone.GlimBusyRing
import io.github.junkerderprovinz.glimstone.GlimBusyRingSize
import io.github.junkerderprovinz.glimstone.GlimButtonRow
import io.github.junkerderprovinz.glimstone.GlimCard
import io.github.junkerderprovinz.glimstone.GlimEmptyState
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimPictures
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme

@Composable
fun ServersPage(c: AppController, host: HostState) = SubPage(c, stringResource(R.string.ui_set_server)) {
    val servers = host.servers
    if (host.group.waiting) GlimNotice(stringResource(R.string.ui_pair_waiting))
    if (servers.isEmpty()) {
        GlimEmptyState(stringResource(R.string.ui_bv_none), art = GlimPictures.emptyConnections, hint = stringResource(R.string.ui_server_none_sub)) {
            Btn(stringResource(R.string.ui_pair_server), GlimGlyphs.link, { c.go(AppController.PAIR) }, main = true, key = true)
        }
        return@SubPage
    }
    Card {
        servers.forEach { server ->
            ActRow(server.name, GlimGlyphs.server, kindText(c.serverUi(server).report) ?: server.url.takeIf { it.isNotEmpty() }?.let { server.origin.substringAfter("://") }) { asking ->
                // The question reaches over the badge, whose room stays free so that the button keeps its place.
                Box(Modifier.alpha(if (asking) 0f else 1f)) { ReachBadge(c.serverUi(server)) }
                AskBtn(stringResource(R.string.ui_unpair), GlimGlyphs.unlink, stringResource(R.string.ui_unpair_ask), { c.unpair(server) }, lone = true)
            }
            PlanRow(c, host, server)
        }
    }
    GlimButtonRow { Btn(stringResource(R.string.ui_pair_server), GlimGlyphs.link, { c.go(AppController.PAIR) }, main = true, key = true) }
}

/** Lets [server] change the schedule and the selection of this phone, where it knows how to. */
@Composable
private fun PlanRow(c: AppController, host: HostState, server: Server) {
    val on = server.id in host.planners
    if (!c.phoneMode || !on && c.serverUi(server).report?.changesPhones != true) return
    SwitchRow(stringResource(R.string.ui_plan_switch), on, { c.letPlan(server, it) }, stringResource(R.string.ui_plan_switch_tip))
    val last = host.planners[server.id] ?: return
    val text = when (last.refused) {
        null -> R.string.ui_plan_taken
        Refusal.Changed -> R.string.ui_plan_changed
        else -> R.string.ui_plan_refused
    }
    GlimText(stringResource(text, whenInText(last.at)), step = GlimTextStep.Subline, color = GlimTheme.colors.stoneTextSub)
}

/** Whether a server answered, or nothing while it is still being asked. */
@Composable
fun ReachBadge(ui: ServerUi) {
    when (ui) {
        is ServerUi.Ready -> OkBadge(stringResource(R.string.ui_connected))
        is ServerUi.Unreachable -> GlimBadge(stringResource(R.string.ui_unreachable))
        ServerUi.Asking -> Unit
    }
}

@Composable
fun PairPage(c: AppController) = SubPage(c, stringResource(R.string.ui_pair_server)) {
    LaunchedEffect(Unit) { c.pairReset() }
    var fields by remember { mutableStateOf(PhraseFields()) }
    when (val ui = c.pair) {
        is PairUi.Done -> GlimEmptyState(stringResource(R.string.ui_pair_ok, ui.name), art = GlimPictures.statusOk, hint = stringResource(R.string.ui_pair_ok_sub)) {
            Btn(stringResource(R.string.ui_done), GlimGlyphs.check, { c.back() }, Modifier.fillMaxWidth(), main = true, key = true)
        }
        PairUi.Busy -> WaitCard(stringResource(R.string.ui_pair_busy))
        PairUi.Approval -> Card {
            GlimNotice(stringResource(R.string.ui_pair_waiting))
            Btn(stringResource(R.string.ui_done), GlimGlyphs.check, { c.back() }, Modifier.fillMaxWidth(), main = true, key = true)
        }
        PairUi.Failed -> GlimEmptyState(stringResource(R.string.ui_pair_fail), art = GlimPictures.statusFail, hint = stringResource(R.string.ui_pair_fail_sub)) {
            Btn(stringResource(R.string.ui_try_again), GlimGlyphs.retry, c::pairReset, Modifier.fillMaxWidth(), main = true, key = true)
        }
        is PairUi.Form -> Card {
            Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space6)) {
                PhraseGrid(
                    stringResource(R.string.ui_pair_phrase), fields,
                    {
                        fields = it
                        c.pairReset()
                    },
                    stringResource(R.string.ui_pair_intro),
                    fields.tooMany?.let { stringResource(R.string.ui_pair_err_count, it) } ?: ui.refused?.let { phraseError(it) },
                )
                CardActions(GlimMetrics.space6) {
                    PasteWords(c, fields) { fields = it }
                    Btn(stringResource(R.string.ui_scan), QrGlyph, { c.window = Window.Scan }, key = true)
                    Btn(stringResource(R.string.ui_pair_go), GlimGlyphs.link, if (fields.complete) ({ c.pairGo(fields.phrase) }) else null, main = true, key = true)
                }
            }
        }
    }
}

/** Fills the fields of a phrase from the clipboard. */
@Composable
fun PasteWords(c: AppController, fields: PhraseFields, onPaste: (PhraseFields) -> Unit) = Btn(
    stringResource(R.string.ui_pair_paste), GlimGlyphs.paste,
    {
        val text = c.host.paste()
        if (text.isNotBlank()) onPaste(fields.put(0, text))
    },
    key = true,
)

/** Stands in for a form while a server or a storage answers. */
@Composable
fun WaitCard(title: String, hint: String? = stringResource(R.string.ui_conn_waiting_sub), onCancel: (() -> Unit)? = null) = GlimCard {
    Column(
        Modifier.fillMaxWidth().padding(vertical = GlimMetrics.space8),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(GlimMetrics.space6),
    ) {
        GlimBusyRing(size = GlimBusyRingSize.Large)
        GlimText(title)
        if (hint != null) GlimText(hint, step = GlimTextStep.Subline, color = GlimTheme.colors.stoneTextSub)
        if (onCancel != null) Btn(stringResource(R.string.ui_cancel), GlimGlyphs.close, onCancel, Modifier.padding(top = GlimMetrics.space2).wideOnPhone())
    }
}
