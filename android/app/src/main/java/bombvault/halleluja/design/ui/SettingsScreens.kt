package bombvault.halleluja.design.ui

import androidx.compose.runtime.setValue
import androidx.compose.runtime.getValue
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.PhraseError
import bombvault.halleluja.design.R
import bombvault.halleluja.design.model.Repeat
import bombvault.halleluja.design.model.Theme
import bombvault.halleluja.design.model.keyGroups
import io.github.junkerderprovinz.glimstone.GlimArt
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimSkeletonRow
import io.github.junkerderprovinz.glimstone.GlimBusyRing
import io.github.junkerderprovinz.glimstone.GlimChoice
import io.github.junkerderprovinz.glimstone.GlimConfirmButton
import io.github.junkerderprovinz.glimstone.GlimConfirmVerb
import io.github.junkerderprovinz.glimstone.GlimGlyph
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimPictures
import io.github.junkerderprovinz.glimstone.GlimGlyphData
import io.github.junkerderprovinz.glimstone.GlimSelector
import io.github.junkerderprovinz.glimstone.GlimSelectorItem
import io.github.junkerderprovinz.glimstone.GlimSettingsBack
import io.github.junkerderprovinz.glimstone.GlimTone
import io.github.junkerderprovinz.glimstone.GlimSwitch
import io.github.junkerderprovinz.glimstone.GlimSwitchRow
import io.github.junkerderprovinz.glimstone.GlimTextField
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.GlimTourState
import io.github.junkerderprovinz.glimstone.glimTourTarget

private const val REPO = "https://github.com/junkerderprovinz/bombvault"
private const val SHIZUKU = "https://shizuku.rikka.app/download/"

@Composable
fun titleOf(route: String): String = stringResource(
    when (route.removePrefix("einstellungen").trimStart('/')) {
        "" -> R.string.ui_tab_settings
        "speicherort" -> R.string.ui_set_storage
        "speicherort/handy" -> R.string.ui_stor_phone
        "speicherort/netzwerk" -> R.string.ui_stor_net
        "speicherort/cloud" -> R.string.ui_stor_cloud
        "speicherort/objekt" -> R.string.ui_stor_obj
        "zeitplan" -> R.string.ui_set_schedule
        "schluessel" -> R.string.ui_set_key
        "zugriff" -> R.string.ui_set_access
        "server" -> R.string.ui_set_server
        "server/koppeln" -> R.string.ui_pair_server
        "aussehen" -> R.string.ui_set_look
        "sperre" -> R.string.ui_set_lock
        "info" -> R.string.ui_set_info
        "datei" -> R.string.ui_set_file
        else -> R.string.ui_tab_settings
    },
)

@Composable
fun SettingsScreen(c: AppController, route: String, tour: GlimTourState) {
    if (route == AppController.SETTINGS) {
        SettingsHome(c, tour)
        return
    }
    val rest = route.removePrefix("einstellungen/")
    Scrolling {
        GlimSettingsBack(titleOf(route.substringBeforeLast('/')), { c.back() })
        when {
            rest.startsWith("speicherort") -> StorageScreen(c, rest)
            rest == "zeitplan" -> SchedulePage(c)
            rest == "schluessel" -> KeyPage(c)
            rest == "zugriff" -> AccessPage(c)
            rest == "server" -> ServerSettingsPage(c)
            rest == "server/koppeln" -> PairPage(c)
            rest == "aussehen" -> LookPage(c)
            rest == "sperre" -> LockPage(c)
            rest == "info" -> InfoPage(c)
            rest == "datei" -> FilePage(c)
        }
    }
}

@Composable
private fun SettingsHome(c: AppController, tour: GlimTourState) {
    val phone = c.phoneMode
    val host by c.host.state.collectAsState()
    val open = stringResource(R.string.ui_open_badge)
    fun go(id: String) = { c.go("einstellungen/$id") }
    @Composable
    fun tile(id: String, label: Int, sub: String, glyph: GlimGlyphData, badge: Boolean = false, tourKey: String? = null): @Composable (Modifier) -> Unit = { m ->
        val target = if (tourKey != null) m.glimTourTarget(tour, tourKey, 12.dp) else m
        SettingsTile(stringResource(label), sub, glyph, go(id), target, if (badge) open else null)
    }
    Scrolling {
        if (!phone) {
            GlimChoice(
                stringResource(R.string.ui_welcome_phone), c::addPhone, Modifier.fillMaxWidth(),
                sub = stringResource(R.string.ui_welcome_phone_sub), art = GlimPictures.choiceAlone, stacked = true,
            )
        }
        if (phone) {
            val a = host.access
            val access = listOfNotNull(
                if (a.files) stringResource(R.string.ui_sub_access_files) else null,
                if (a.rootOn) stringResource(R.string.ui_sub_access_root) else null,
                if (a.shizuku == ShizukuLevel.On) stringResource(R.string.ui_sub_access_shizuku) else null,
            )
            NotchCard(stringResource(R.string.ui_sec_backup)) {
                TileGrid(
                    listOf(
                        tile("speicherort", R.string.ui_set_storage, c.storageChoice?.label ?: stringResource(R.string.ui_set_storage_none), GlimGlyphs.local, c.storageChoice == null, "storage"),
                        tile(
                            "zeitplan", R.string.ui_set_schedule,
                            if (c.scheduleOn) stringResource(R.string.ui_sub_schedule, repeatName(c.repeat), clockText(c.scheduleMinutes)) else stringResource(R.string.ui_off),
                            GlimGlyphs.schedules,
                        ),
                        tile(
                            "schluessel", R.string.ui_set_key, stringResource(if (c.keyWritten) R.string.ui_set_key_written else R.string.ui_sub_key_open),
                            GlimGlyphs.key, !c.keyWritten, "key",
                        ),
                        tile(
                            "zugriff", R.string.ui_set_access,
                            if (access.isEmpty()) stringResource(R.string.ui_sub_access_none) else access.joinToString(", "), GlimGlyphs.tabSecurity,
                            !a.anyAccess, "access",
                        ),
                    ),
                )
            }
        }
        NotchCard(stringResource(R.string.ui_sec_server)) {
            TileGrid(
                listOf(
                    tile(
                        "server", R.string.ui_set_server,
                        if (host.servers.isEmpty()) stringResource(R.string.ui_sub_paired_none) else stringResource(R.string.ui_sub_paired, host.servers.size),
                        GlimGlyphs.server, tourKey = "server",
                    ),
                ),
            )
        }
        NotchCard(stringResource(R.string.ui_sec_app)) {
            TileGrid(
                listOf(
                    tile(
                        "aussehen", R.string.ui_set_look,
                        stringResource(when (c.theme) { Theme.Light -> R.string.ui_look_light; Theme.Dark -> R.string.ui_look_dark; Theme.System -> R.string.ui_look_system }),
                        GlimGlyphs.sun,
                    ),
                    tile("sperre", R.string.ui_set_lock, stringResource(if (host.lockOn) R.string.ui_on else R.string.ui_off), GlimGlyphs.unlock),
                    tile("datei", R.string.ui_set_file, stringResource(R.string.ui_sub_file), GlimGlyphs.download),
                    tile("info", R.string.ui_set_info, stringResource(R.string.ui_sub_info), GlimGlyphs.info),
                ),
            )
        }
    }
}

@Composable
private fun SchedulePage(c: AppController) {
    NotchCard(stringResource(R.string.ui_card_auto)) {
        GlimSwitchRow(stringResource(R.string.ui_sched_auto), c.scheduleOn, c::setScheduleOn)
        Text(stringResource(R.string.ui_sched_auto_sub), Modifier.padding(start = 8.dp, bottom = 8.dp), style = Txt.sub)
        Fold(c.scheduleOn) {
            Row(Modifier.fillMaxWidth().padding(top = 8.dp), horizontalArrangement = Arrangement.Center, verticalAlignment = Alignment.CenterVertically) {
                StepButton(GlimGlyphs.back, stringResource(R.string.ui_time_earlier)) { c.stepSchedule(-30) }
                Text(clockText(c.scheduleMinutes), Modifier.padding(horizontal = 24.dp), style = Txt.status)
                StepButton(GlimGlyphs.forward, stringResource(R.string.ui_time_later)) { c.stepSchedule(30) }
            }
            Text(stringResource(R.string.ui_time_hint), Modifier.fillMaxWidth().padding(bottom = 8.dp), style = Txt.meta, textAlign = androidx.compose.ui.text.style.TextAlign.Center)
            Text(stringResource(R.string.ui_repeat), Modifier.padding(8.dp), style = Txt.meta)
            GlimSelector(
                Repeat.entries.map { GlimSelectorItem(it.key, repeatName(it)) }, c.repeat.key,
                { key -> Repeat.entries.firstOrNull { it.key == key }?.let(c::setRepeat) },
                Modifier.padding(bottom = 8.dp), label = stringResource(R.string.ui_repeat),
            )
            GlimSwitchRow(stringResource(R.string.ui_only_wifi), c.onlyWifi, c::setOnlyWifi)
            GlimSwitchRow(stringResource(R.string.ui_only_charge), c.onlyCharging, c::setOnlyCharging)
        }
    }
}

@Composable
private fun StepButton(glyph: io.github.junkerderprovinz.glimstone.GlimGlyphData, label: String, onClick: () -> Unit) {
    Box(
        Modifier.size(48.dp).clickable(role = Role.Button, onClick = onClick).semantics { contentDescription = label },
        contentAlignment = Alignment.Center,
    ) { GlimGlyph(glyph, size = 22.dp, color = GlimTheme.colors.stoneText) }
}

@Composable
private fun KeyPage(c: AppController) {
    LaunchedEffect(Unit) { c.loadKey() }
    var shown by remember { mutableStateOf(false) }
    NotchCard(null) {
        Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
            GlimArt(GlimPictures.safe, Modifier.size(180.dp))
            Text(stringResource(R.string.ui_key_intro), Modifier.padding(8.dp), style = Txt.sub)
        }
    }
    if (!c.keyWritten) GlimNotice(stringResource(R.string.ui_key_notwritten), tone = GlimNoticeTone.Warn)
    if (c.keyFailed) GlimNotice(stringResource(R.string.ui_key_fail), tone = GlimNoticeTone.Fail)
    NotchCard(stringResource(R.string.ui_key_card)) {
        val key = c.keyText
        if (key == null) {
            repeat(2) { GlimSkeletonRow(index = it) }
        } else {
            Text(stringResource(R.string.ui_key_blocks), Modifier.padding(start = 8.dp, bottom = 4.dp), style = Txt.sub)
            keyGroups(key).chunked(2).forEachIndexed { row, groups ->
                Row(Modifier.fillMaxWidth().padding(vertical = 4.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    groups.forEachIndexed { i, g ->
                        Column(Modifier.weight(1f).padding(start = 8.dp)) {
                            Text("${row * 2 + i + 1}", style = Txt.meta)
                            Text(if (shown) g else "\u2022".repeat(8), style = Txt.name.copy(fontFamily = FontFamily.Monospace))
                        }
                    }
                }
            }
            Row(Modifier.fillMaxWidth().padding(top = 8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                QuietButton(
                    stringResource(if (shown) R.string.ui_key_hide else R.string.ui_key_show), { shown = !shown },
                    Modifier.weight(1f), glyph = if (shown) GlimGlyphs.eyeOff else GlimGlyphs.eye,
                )
                if (shown) QuietButton(stringResource(R.string.ui_key_copy), c::copyKey, Modifier.weight(1f), glyph = GlimGlyphs.copy)
            }
        }
    }
    if (c.keyWritten) {
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.Center) {
            Badge(stringResource(R.string.ui_set_key_written), Mood.Ok, GlimGlyphs.check)
        }
    } else {
        BigButton(stringResource(R.string.ui_key_written_btn), c::keyWrittenDown)
    }
}

@Composable
private fun AccessPage(c: AppController) {
    val host by c.host.state.collectAsState()
    val a = host.access
    NotchCard(stringResource(R.string.ui_card_allowed)) {
        ListRow(
            stringResource(R.string.ui_acc_files), minHeight = 72.dp,
            sub = stringResource(if (a.files) R.string.ui_allowed else R.string.ui_acc_files_off),
            glyph = GlimGlyphs.files,
            trailing = { if (a.files) Badge(stringResource(R.string.ui_allowed), Mood.Ok, GlimGlyphs.check) else QuietButton(stringResource(R.string.ui_allow), c.host::openFilesAccess) },
        )
        ListRow(
            stringResource(R.string.ui_acc_root), minHeight = 72.dp,
            sub = stringResource(if (a.rootDenied) R.string.ui_acc_root_none else R.string.ui_acc_root_found),
            glyph = GlimGlyphs.key,
            trailing = { GlimSwitch(stringResource(R.string.ui_use_root), a.rootOn, c.host::switchRoot, hideLabel = true) },
        )
        ListRow(
            stringResource(R.string.ui_acc_shizuku), minHeight = 72.dp,
            sub = stringResource(
                when (a.shizuku) {
                    ShizukuLevel.None -> R.string.ui_acc_shizuku_none
                    ShizukuLevel.Off -> R.string.ui_acc_shizuku_off
                    ShizukuLevel.On -> R.string.ui_connected
                },
            ),
            glyph = GlimGlyphs.bolt,
            trailing = {
                when (a.shizuku) {
                    ShizukuLevel.None -> QuietButton(stringResource(R.string.ui_get_shizuku), { c.host.link(SHIZUKU) })
                    ShizukuLevel.Off -> QuietButton(stringResource(R.string.ui_connect), c.host::askShizuku)
                    ShizukuLevel.On -> Badge(stringResource(R.string.ui_connected), Mood.Ok, GlimGlyphs.check)
                }
            },
        )
        ListRow(
            stringResource(R.string.ui_acc_battery), minHeight = 72.dp,
            sub = stringResource(R.string.ui_acc_battery_sub),
            glyph = GlimGlyphs.power,
            trailing = { if (a.battery) Badge(stringResource(R.string.ui_allowed), Mood.Ok, GlimGlyphs.check) else QuietButton(stringResource(R.string.ui_allow), c.host::openBattery) },
        )
    }
}

@Composable
private fun ServerSettingsPage(c: AppController) {
    val host by c.host.state.collectAsState()
    if (host.servers.isEmpty()) {
        NotchCard(null) {
            Empty(GlimPictures.emptyConnections, stringResource(R.string.ui_bv_none), stringResource(R.string.ui_server_none_sub), stringResource(R.string.ui_pair_server)) { c.go("einstellungen/server/koppeln") }
        }
        return
    }
    NotchCard(stringResource(R.string.ui_card_paired)) {
        host.servers.forEach { s ->
            ListRow(
                s.name, minHeight = 64.dp,
                sub = if (s.seen > 0) stringResource(R.string.ui_seen, timeAgo(s.seen)) else null,
                glyph = GlimGlyphs.server,
            )
            GlimConfirmButton(
                stringResource(R.string.ui_unpair), { c.unpair(s) }, Modifier.padding(bottom = 8.dp), glyph = GlimGlyphs.unlink,
                verb = GlimConfirmVerb.Remove, question = stringResource(R.string.ui_unpair_ask),
            )
        }
    }
    BigButton(stringResource(R.string.ui_pair_server), { c.go("einstellungen/server/koppeln") }, glyph = GlimGlyphs.link)
}

@Composable
private fun PairPage(c: AppController) {
    val state = rememberTextFieldState()
    LaunchedEffect(Unit) { c.pairReset() }
    when (val p = c.pair) {
        is PairUi.Done -> NotchCard(null) {
            Empty(GlimPictures.statusOk, stringResource(R.string.ui_pair_ok, p.name), stringResource(R.string.ui_pair_ok_sub), stringResource(R.string.ui_done)) { c.go(AppController.SERVER) }
        }
        PairUi.Busy -> NotchCard(null) {
            Column(Modifier.fillMaxWidth().padding(20.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(8.dp)) {
                GlimBusyRing()
                Text(stringResource(R.string.ui_pair_busy), style = Txt.title)
                Text(stringResource(R.string.ui_conn_waiting_sub), style = Txt.sub)
            }
        }
        PairUi.Failed -> NotchCard(null) {
            Empty(GlimPictures.statusFail, stringResource(R.string.ui_pair_fail), stringResource(R.string.ui_pair_fail_sub), stringResource(R.string.ui_try_again)) { c.pairReset() }
        }
        is PairUi.Form -> NotchCard(null) {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Text(stringResource(R.string.ui_pair_intro), style = Txt.sub)
                GlimTextField(
                    state, stringResource(R.string.ui_pair_phrase), placeholder = stringResource(R.string.ui_pair_hint),
                    error = p.refused?.let { pairError(it) }, area = true,
                )
                QuietButton(stringResource(R.string.ui_pair_paste), { state.setTextAndPlaceCursorAtEnd(c.host.paste()) }, Modifier.fillMaxWidth(), glyph = GlimGlyphs.paste)
                BigButton(stringResource(R.string.ui_pair_go), if (state.text.isNotBlank()) ({ c.pairGo(state.text.toString()) }) else null)
            }
        }
    }
}

@Composable
private fun pairError(e: PhraseError): String = when (e) {
    is PhraseError.WordCount -> stringResource(R.string.ui_pair_err_count, e.count)
    is PhraseError.UnknownWord -> stringResource(R.string.ui_pair_err_word, e.word, e.position)
    PhraseError.Checksum -> stringResource(R.string.ui_pair_err_sum)
}

@Composable
private fun LookPage(c: AppController) {
    val host by c.host.state.collectAsState()
    NotchCard(stringResource(R.string.ui_look_scheme)) {
        GlimSelector(
            listOf(
                GlimSelectorItem(Theme.Light.name, stringResource(R.string.ui_look_light), GlimGlyphs.sun),
                GlimSelectorItem(Theme.Dark.name, stringResource(R.string.ui_look_dark), GlimGlyphs.moon),
                GlimSelectorItem(Theme.System.name, stringResource(R.string.ui_look_system), GlimGlyphs.themeSystem),
            ),
            c.theme.name, { name -> c.setTheme(Theme.valueOf(name)) }, Modifier.padding(bottom = 8.dp), label = stringResource(R.string.ui_look_scheme),
        )
        GlimSwitchRow(stringResource(R.string.ui_look_oled), host.oled, c.host::useOled)
        Text(stringResource(R.string.ui_look_oled_sub), Modifier.padding(start = 8.dp), style = Txt.sub)
    }
}

@Composable
private fun LockPage(c: AppController) {
    val host by c.host.state.collectAsState()
    NotchCard(stringResource(R.string.ui_card_lock)) {
        GlimSwitchRow(stringResource(R.string.ui_set_lock), host.lockOn, if (host.lockAvailable || host.lockOn) c.host::setLock else null)
        Text(
            stringResource(if (host.lockAvailable) R.string.ui_lock_sub else R.string.ui_lock_unavailable),
            Modifier.padding(start = 8.dp), style = Txt.sub,
        )
    }
}

@Composable
private fun InfoPage(c: AppController) {
    val host by c.host.state.collectAsState()
    NotchCard(stringResource(R.string.ui_card_version)) {
        Column(Modifier.padding(8.dp)) {
            Text(stringResource(R.string.app_name), style = Txt.title)
            Text(stringResource(R.string.ui_info_version, host.version), style = Txt.sub)
        }
    }
    NotchCard(stringResource(R.string.ui_card_components)) {
        listOf("BombVault Engine" to "AGPL-3.0", "restic" to "BSD-2-Clause", "rclone" to "MIT", "GlimStone" to "AGPL-3.0").forEach { (name, license) ->
            ListRow(name, trailing = { Badge(license) })
        }
    }
    NotchCard(stringResource(R.string.ui_card_help)) {
        ListRow(
            stringResource(R.string.ui_help_guide), sub = stringResource(R.string.ui_help_guide_sub), glyph = GlimGlyphs.info,
            trailing = { GlimGlyph(GlimGlyphs.forward, size = 18.dp, color = GlimTheme.colors.stoneTextMuted) }, onClick = { c.host.link(REPO) },
        )
        ListRow(
            stringResource(R.string.ui_help_bug), sub = stringResource(R.string.ui_help_bug_sub), glyph = GlimGlyphs.warning,
            trailing = { GlimGlyph(GlimGlyphs.forward, size = 18.dp, color = GlimTheme.colors.stoneTextMuted) }, onClick = { c.host.link("$REPO/issues") },
        )
    }
    NotchCard(stringResource(R.string.ui_card_about)) { Text(stringResource(R.string.ui_about_text), Modifier.padding(8.dp), style = Txt.sub) }
}

@Composable
private fun FilePage(c: AppController) {
    val host by c.host.state.collectAsState()
    val password = rememberTextFieldState()
    val ask = rememberTextFieldState()
    val words = rememberTextFieldState()
    val restore = host.restore
    LaunchedEffect(restore) { if (restore == SettingsRestore.Done) c.settingsRestored() }
    NotchCard(stringResource(R.string.ui_card_file_save)) {
        Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
            GlimTextField(password, stringResource(R.string.ui_file_password), keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password))
            Text(stringResource(R.string.ui_file_password_sub), style = Txt.sub)
            BigButton(stringResource(R.string.ui_file_save), { c.host.exportSettings(password.text.toString()) }, glyph = GlimGlyphs.download)
        }
    }
    NotchCard(stringResource(R.string.ui_card_file_load)) {
        Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
            when (restore) {
                is SettingsRestore.Password -> {
                    Text(stringResource(R.string.ui_file_ask_password), style = Txt.sub)
                    GlimTextField(
                        ask, stringResource(R.string.ui_file_password), keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                        error = if (restore.wrong) stringResource(R.string.ui_file_wrong) else null,
                    )
                    BigButton(stringResource(R.string.ui_file_unlock), if (ask.text.isNotEmpty()) ({ c.host.restorePassword(ask.text.toString()) }) else null)
                    QuietButton(stringResource(R.string.ui_cancel), c.host::restoreCancel, Modifier.fillMaxWidth())
                }
                is SettingsRestore.Words -> {
                    Text(stringResource(R.string.ui_file_ask_words), style = Txt.sub)
                    GlimTextField(words, stringResource(R.string.ui_file_words), error = restore.error?.let { pairError(it) }, area = true)
                    BigButton(stringResource(R.string.ui_file_unlock), if (words.text.isNotBlank()) ({ c.host.restoreWords(words.text.toString()) }) else null)
                    QuietButton(stringResource(R.string.ui_cancel), c.host::restoreCancel, Modifier.fillMaxWidth())
                }
                is SettingsRestore.Refused -> {
                    GlimNotice(
                        stringResource(
                            when (restore.why) {
                                "kind" -> R.string.ui_file_refused_kind
                                "version" -> R.string.ui_file_refused_version
                                else -> R.string.ui_file_refused
                            },
                        ),
                        tone = GlimNoticeTone.Fail,
                    )
                    QuietButton(stringResource(R.string.ui_try_again), c.host::restoreCancel, Modifier.fillMaxWidth())
                }
                else -> {
                    Text(stringResource(R.string.ui_file_load_sub), style = Txt.sub)
                    BigButton(stringResource(R.string.ui_file_load), c.host::pickSettings, tone = GlimTone.Neutral, glyph = GlimGlyphs.upload)
                }
            }
        }
    }
}
