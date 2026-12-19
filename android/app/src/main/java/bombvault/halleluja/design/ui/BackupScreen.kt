package bombvault.halleluja.design.ui

import androidx.compose.runtime.getValue
import android.text.format.DateUtils
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.EngineState
import bombvault.halleluja.design.R
import bombvault.halleluja.design.engine.AppEntry
import bombvault.halleluja.design.model.Hero as HeroState
import bombvault.halleluja.design.model.Repeat
import bombvault.halleluja.design.model.sizeText
import io.github.junkerderprovinz.glimstone.GlimGlyph
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimSkeletonRow
import io.github.junkerderprovinz.glimstone.GlimBusyRing
import io.github.junkerderprovinz.glimstone.GlimProgressBar
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimPictures
import io.github.junkerderprovinz.glimstone.GlimArt
import io.github.junkerderprovinz.glimstone.GlimCard
import io.github.junkerderprovinz.glimstone.GlimSwitchRow
import io.github.junkerderprovinz.glimstone.GlimTheme
import kotlinx.coroutines.delay

private val Palette = listOf(0xFF9CC2EB, 0xFF2FDB94, 0xFFFAA963, 0xFFAC83E8, 0xFFC98B00, 0xFF00AFA7, 0xFFF779BA, 0xFFEE656E).map { Color(it) }

/** The coloured square with an app's first letter, which stands where its icon would. */
@Composable
fun AppTile(app: AppEntry) {
    RowTile(fill = Palette[(app.packageName.hashCode() and 0x7fffffff) % Palette.size]) {
        Text(app.label.take(1).uppercase(), style = Txt.title.copy(color = Color(0xFF161616)))
    }
}

@Composable
fun timeAgo(seconds: Long): String =
    DateUtils.getRelativeTimeSpanString(seconds * 1000, System.currentTimeMillis(), DateUtils.MINUTE_IN_MILLIS).toString()

fun clockText(minutes: Int): String = "%02d:%02d".format(minutes / 60, minutes % 60)

@Composable
fun BackupScreen(c: AppController) {
    val ui by c.backup.state.collectAsState()
    val host by c.host.state.collectAsState()
    val engine = host.access.engine
    LaunchedEffect(Unit) { c.backup.scanFiles() }
    LaunchedEffect(engine) {
        while (engine == EngineState.Running) {
            c.backup.refresh()
            delay(if (c.backup.state.value.run.running) 1500 else 10_000)
        }
    }
    val locale = LocalConfiguration.current.locales[0]
    val hint = stringResource(R.string.ui_tap_hold_hint)
    Box {
        Scrolling(bottom = if (ui.selected.isEmpty()) 16.dp else 168.dp) {
            HeroCard(c, engine, host.access.detail)
            if (ui.problem != null && engine == EngineState.Running) {
                GlimNotice(stringResource(R.string.ui_engine_problem), tone = GlimNoticeTone.Warn)
            }
            val appsOn = c.group("apps")
            NotchCard(stringResource(R.string.ui_group_apps)) {
                GlimSwitchRow(stringResource(R.string.ui_group_in_backup), appsOn, { c.setGroup("apps", it) })
                Text(
                    if (appsOn) stringResource(R.string.ui_group_apps_sum, ui.apps.size, sizeText(ui.apps.sumOf { it.bytes }, locale)) else stringResource(R.string.ui_off),
                    Modifier.padding(start = 8.dp, bottom = 4.dp), style = Txt.sub,
                )
                Fold(appsOn) {
                    Text(stringResource(R.string.ui_hint_longpress), Modifier.padding(8.dp), style = Txt.sub)
                    if (!ui.loaded) repeat(3) { GlimSkeletonRow(index = it) }
                    ui.apps.forEach { app ->
                        val out = app.packageName in ui.excluded
                        ListRow(
                            app.label,
                            sub = when {
                                out -> stringResource(R.string.ui_app_out)
                                app.lastBackup > 0 -> stringResource(R.string.ui_app_sub_backup, app.versionName, timeAgo(app.lastBackup))
                                else -> stringResource(R.string.ui_app_sub_never, app.versionName)
                            },
                            leading = { AppTile(app) },
                            selected = app.packageName in ui.selected,
                            dim = out,
                            onClick = {
                                if (ui.selected.isEmpty()) c.toasts.show(hint) else c.backup.toggle(app.packageName)
                            },
                            onLongClick = { c.backup.toggle(app.packageName) },
                        )
                    }
                }
            }
            val mediaOn = c.group("media")
            NotchCard(stringResource(R.string.ui_group_media)) {
                GlimSwitchRow(stringResource(R.string.ui_group_in_backup), mediaOn, { c.setGroup("media", it) })
                Text(
                    if (mediaOn) sizeText(ui.media.bytes, locale) else stringResource(R.string.ui_off),
                    Modifier.padding(start = 8.dp, bottom = 4.dp), style = Txt.sub,
                )
                Fold(mediaOn) {
                    ListRow(
                        stringResource(R.string.ui_photos), sub = stringResource(R.string.ui_photos_sub, ui.media.photos, sizeText(ui.media.photoBytes, locale)),
                        glyph = GlimGlyphs.fileImage,
                    )
                    ListRow(
                        stringResource(R.string.ui_videos), sub = stringResource(R.string.ui_videos_sub, ui.media.videos, sizeText(ui.media.videoBytes, locale)),
                        glyph = GlimGlyphs.fileVideo,
                    )
                }
            }
            val filesOn = c.group("files")
            NotchCard(stringResource(R.string.ui_group_files)) {
                GlimSwitchRow(stringResource(R.string.ui_group_in_backup), filesOn, { c.setGroup("files", it) })
                Text(
                    if (filesOn) stringResource(R.string.ui_folders_sum, ui.folders.size, sizeText(ui.folders.sumOf { it.bytes }, locale)) else stringResource(R.string.ui_off),
                    Modifier.padding(start = 8.dp, bottom = 4.dp), style = Txt.sub,
                )
                Fold(filesOn) {
                    if (ui.folders.isEmpty()) Text(stringResource(R.string.ui_files_none), Modifier.padding(8.dp), style = Txt.sub)
                    ui.folders.forEach { f ->
                        ListRow(f.name, sub = sizeText(f.bytes, locale), glyph = GlimGlyphs.folder)
                    }
                }
            }
            val handyOn = c.group("handy")
            NotchCard(stringResource(R.string.ui_group_phone)) {
                GlimSwitchRow(stringResource(R.string.ui_group_in_backup), handyOn, { c.setGroup("handy", it) })
                Text(
                    if (handyOn) stringResource(R.string.ui_group_phone_sum) else stringResource(R.string.ui_off),
                    Modifier.padding(start = 8.dp, bottom = 4.dp), style = Txt.sub,
                )
                Fold(handyOn) {
                    ListRow(
                        stringResource(R.string.ui_wifi_name),
                        sub = stringResource(R.string.ui_wifi_count, ui.wifiSaved),
                        glyph = GlimGlyphs.network,
                    )
                    ListRow(
                        stringResource(R.string.ui_perms_name),
                        sub = stringResource(R.string.ui_perms_sub),
                        glyph = GlimGlyphs.tabSecurity,
                    )
                }
            }
        }
        if (ui.selected.isNotEmpty()) {
            SelectionBar(
                count = ui.selected.size,
                allSelected = ui.selected.size == ui.apps.size,
                onClear = c.backup::clearSelection,
                onAll = { c.backup.selectAll(ui.selected.size != ui.apps.size) },
                modifier = Modifier.align(Alignment.BottomCenter),
            ) {
                val allOut = ui.selected.all { it in ui.excluded }
                QuietButton(stringResource(R.string.ui_backup_now), c::backupSelected, primary = true)
                QuietButton(stringResource(if (allOut) R.string.ui_sel_include else R.string.ui_sel_exclude), c::excludeSelected)
            }
        }
    }
}

@Composable
fun SelectionBar(count: Int, allSelected: Boolean, onClear: () -> Unit, onAll: () -> Unit, modifier: Modifier = Modifier, actions: @Composable () -> Unit) {
    GlimCard(modifier.fillMaxWidth().padding(12.dp), padding = androidx.compose.foundation.layout.PaddingValues(12.dp)) {
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                val end = stringResource(R.string.ui_sel_end)
                Box(Modifier.size(48.dp).clickable(role = Role.Button, onClick = onClear).semantics { contentDescription = end }, contentAlignment = Alignment.Center) {
                    GlimGlyph(GlimGlyphs.close, size = 20.dp, color = GlimTheme.colors.stoneText)
                }
                Text(stringResource(R.string.ui_selected, count), Modifier.weight(1f))
                QuietButton(stringResource(if (allSelected) R.string.ui_sel_none else R.string.ui_sel_all), onAll, accentText = true)
            }
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) { actions() }
        }
    }
}

@Composable
private fun HeroCard(c: AppController, engine: EngineState, detail: String) {
    val ui by c.backup.state.collectAsState()
    Hero {
        when {
            engine == EngineState.Failed -> {
                Status(Mood.Fail, stringResource(R.string.ui_engine_failed), detail.ifEmpty { null })
            }
            engine != EngineState.Running -> {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    GlimBusyRing()
                    Column {
                        Text(stringResource(R.string.ui_engine_wait), style = Txt.status)
                        Text(stringResource(R.string.ui_engine_wait_sub), style = Txt.sub)
                    }
                }
            }
            ui.hero == HeroState.NoStorage -> {
                Status(Mood.Warn, stringResource(R.string.ui_hero_nostorage), stringResource(R.string.ui_hero_nostorage_sub))
                BigButton(stringResource(R.string.ui_hero_nostorage_go), { c.go("einstellungen/speicherort") }, Modifier.padding(top = 16.dp))
            }
            ui.hero == HeroState.NoAccess -> {
                Status(Mood.Warn, stringResource(R.string.ui_hero_noaccess), stringResource(R.string.ui_hero_noaccess_sub))
                BigButton(stringResource(R.string.ui_hero_noaccess_go), { c.go("einstellungen/zugriff") }, Modifier.padding(top = 16.dp))
            }
            ui.hero == HeroState.Running -> {
                val files = !ui.run.running
                Status(Mood.Ok, stringResource(R.string.ui_hero_running), if (files) stringResource(R.string.ui_group_media) else ui.run.current.ifEmpty { null }, live = true)
                if (files) {
                    GlimBusyRing(Modifier.padding(top = 14.dp))
                } else {
                    val pct = if (ui.run.total <= 0) 0 else ui.run.done * 100 / ui.run.total
                    GlimProgressBar(pct / 100f, stringResource(R.string.ui_hero_running), Modifier.padding(top = 14.dp, bottom = 10.dp))
                    Text(stringResource(R.string.ui_percent, pct), style = Txt.sub)
                }
                QuietButton(stringResource(R.string.ui_cancel), c::cancelBackup, Modifier.fillMaxWidth().padding(top = 12.dp))
            }
            ui.hero == HeroState.Failed -> {
                Status(Mood.Fail, stringResource(R.string.ui_hero_failed), stringResource(R.string.ui_hero_failed_sub))
                NextRun(c)
                BigButton(stringResource(R.string.ui_try_again), c::backupNow, Modifier.padding(top = 16.dp))
            }
            ui.hero == HeroState.Empty -> {
                Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
                    GlimArt(GlimPictures.emptyBackups, Modifier.size(180.dp))
                    Text(stringResource(R.string.ui_hero_empty), style = Txt.status)
                    Text(stringResource(R.string.ui_hero_empty_sub), Modifier.padding(top = 6.dp), style = Txt.sub)
                }
                BigButton(stringResource(R.string.ui_backup_now), c::backupNow, Modifier.padding(top = 12.dp))
            }
            else -> {
                Status(Mood.Ok, stringResource(R.string.ui_hero_done), stringResource(R.string.ui_hero_done_sub, timeAgo(ui.lastBackup)))
                NextRun(c)
                BigButton(stringResource(R.string.ui_backup_now), c::backupNow, Modifier.padding(top = 16.dp))
            }
        }
    }
}

@Composable
private fun Status(mood: Mood, title: String, sub: String?, live: Boolean = false) {
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        StatusDot(mood, live)
        Text(title, style = Txt.status)
    }
    if (sub != null) Text(sub, Modifier.padding(top = 6.dp), style = Txt.sub)
}

@Composable
private fun NextRun(c: AppController) {
    val text = if (!c.scheduleOn) {
        stringResource(R.string.ui_sched_off)
    } else {
        val cond = stringResource(
            when {
                c.onlyWifi && c.onlyCharging -> R.string.ui_cond_wifi_charge
                c.onlyWifi -> R.string.ui_cond_wifi
                c.onlyCharging -> R.string.ui_cond_charge
                else -> R.string.ui_cond_any
            },
        )
        stringResource(R.string.ui_next_run, clockText(c.scheduleMinutes), cond)
    }
    Row(Modifier.padding(top = 4.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        GlimGlyph(GlimGlyphs.clock, Modifier.padding(top = 2.dp), size = 16.dp, color = GlimTheme.colors.stoneTextSub)
        Text(text, style = Txt.sub)
    }
}

@Composable
fun repeatName(r: Repeat): String = stringResource(
    when (r) {
        Repeat.Daily -> R.string.ui_rep_daily
        Repeat.EveryTwoDays -> R.string.ui_rep_two
        Repeat.Weekly -> R.string.ui_rep_week
    },
)
