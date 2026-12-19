package bombvault.halleluja.design.ui

import androidx.compose.runtime.setValue
import androidx.compose.runtime.getValue
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.R
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.model.FolderPicker
import bombvault.halleluja.design.model.sizeText
import io.github.junkerderprovinz.glimstone.GlimArtData
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimBusyRing
import io.github.junkerderprovinz.glimstone.GlimBrandMark
import io.github.junkerderprovinz.glimstone.GlimChoice
import io.github.junkerderprovinz.glimstone.GlimGlyph
import io.github.junkerderprovinz.glimstone.GlimGlyphData
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimMark
import io.github.junkerderprovinz.glimstone.GlimPictures
import io.github.junkerderprovinz.glimstone.GlimStorageMarks
import io.github.junkerderprovinz.glimstone.GlimTextField
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.glimOutline
import kotlinx.coroutines.launch

private const val BASE = "einstellungen/speicherort"

private class Provider(val id: String, val name: String, val kind: Kind, val vendor: String = "")

private enum class Kind { OAuth, Login, Dav, S3 }

private val Clouds = listOf(
    Provider("googledrive", "Google Drive", Kind.OAuth), Provider("onedrive", "OneDrive", Kind.OAuth), Provider("dropbox", "Dropbox", Kind.OAuth),
    Provider("pcloud", "pCloud", Kind.OAuth), Provider("box", "Box", Kind.OAuth), Provider("icloud", "iCloud Drive", Kind.Login),
    Provider("mega", "MEGA", Kind.Login), Provider("jottacloud", "Jottacloud", Kind.Login), Provider("kdrive", "kDrive", Kind.Login),
    Provider("koofr", "Koofr", Kind.Login), Provider("protondrive", "Proton Drive", Kind.Login), Provider("internxt", "Internxt", Kind.Login),
    Provider("filen", "Filen", Kind.Login), Provider("ionos", "IONOS HiDrive", Kind.Login), Provider("nextcloud", "Nextcloud", Kind.Dav, "nextcloud"),
    Provider("owncloud", "ownCloud", Kind.Dav, "owncloud"), Provider("seafile", "Seafile", Kind.Dav, "other"),
)

private val Objects = listOf(
    Provider("aws", "Amazon S3", Kind.S3), Provider("backblaze", "Backblaze B2", Kind.S3), Provider("wasabi", "Wasabi", Kind.S3),
    Provider("cloudflare", "Cloudflare R2", Kind.S3), Provider("hetzner", "Hetzner", Kind.S3), Provider("digitalocean", "DigitalOcean", Kind.S3),
    Provider("scaleway", "Scaleway", Kind.S3), Provider("minio", "MinIO", Kind.S3),
)

@Composable
fun StorageScreen(c: AppController, rest: String) {
    val parts = rest.split('/')
    when {
        parts.size == 1 -> StorageHome(c)
        parts[1] == "handy" && parts.size == 2 -> VolumeList(c)
        parts[1] == "handy" -> FolderPage(c, parts[2])
        parts[1] == "netzwerk" && parts.size == 2 -> NetworkList(c)
        parts[1] == "netzwerk" -> when (parts[2]) {
            "smb" -> ConnectPage(c, "smb", "SMB", null, setOf("host", "share", "user", "pw"))
            "webdav" -> ConnectPage(c, "webdav", "WebDAV", null, setOf("url", "user", "pw"))
            "sftp" -> ConnectPage(c, "sftp", "SFTP", null, setOf("host", "port", "user", "pw"))
            else -> BombVaultPage(c)
        }
        parts[1] == "cloud" && parts.size == 2 -> BrandGrid(c, Clouds, "cloud")
        parts[1] == "cloud" -> Clouds.firstOrNull { it.id == parts[2] }?.let { p ->
            if (p.kind == Kind.Dav) ConnectPage(c, p.id, p.name, p, setOf("url", "user", "pw")) else Unsupported(p.name, p)
        }
        parts[1] == "objekt" && parts.size == 2 -> {
            BrandGrid(c, Objects, "objekt")
            QuietButton(stringResource(R.string.ui_obj_other), { c.go("$BASE/objekt/s3") }, Modifier.fillMaxWidth())
        }
        parts[1] == "objekt" -> {
            val p = Objects.firstOrNull { it.id == parts[2] }
            ConnectPage(c, "s3", p?.name ?: stringResource(R.string.ui_obj_s3), p, setOf("url", "share", "user", "pw"))
        }
    }
}

@Composable
private fun StorageHome(c: AppController) {
    NotchCard(stringResource(R.string.ui_stor_now)) {
        ListRow(
            c.storageChoice?.label ?: stringResource(R.string.ui_set_storage_none),
            sub = stringResource(R.string.ui_stor_here), glyph = GlimGlyphs.local,
        )
    }
    NotchCard(stringResource(R.string.ui_stor_new)) {
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Tile(R.string.ui_stor_phone, R.string.ui_stor_phone_sub, GlimPictures.emptyDrives) { c.go("$BASE/handy") }
            Tile(R.string.ui_stor_net, R.string.ui_stor_net_sub, GlimPictures.emptyShares) { c.go("$BASE/netzwerk") }
            Tile(R.string.ui_stor_cloud, R.string.ui_stor_cloud_sub, GlimPictures.emptyCloud) { c.go("$BASE/cloud") }
            Tile(R.string.ui_stor_obj, R.string.ui_stor_obj_sub, GlimPictures.emptyStorage) { c.go("$BASE/objekt") }
        }
    }
}

@Composable
private fun Tile(title: Int, sub: Int, art: GlimArtData, onClick: () -> Unit) {
    GlimChoice(stringResource(title), onClick, Modifier.fillMaxWidth(), sub = stringResource(sub), art = art, stacked = true)
}

@Composable
private fun VolumeList(c: AppController) {
    val locale = LocalConfiguration.current.locales[0]
    val volumes = remember { c.host.volumes() }
    NotchCard(stringResource(R.string.ui_stor_where)) {
        volumes.forEach { v ->
            PickRow(
                false, v.label, { c.go("$BASE/handy/${v.volume.id}") }, Modifier.padding(bottom = 6.dp),
                sub = stringResource(R.string.ui_stor_free, sizeText(v.volume.freeBytes, locale)),
                leading = { GlyphTile(if (v.removable) GlimGlyphs.flash else GlimGlyphs.phone) },
                trailing = { GlimGlyph(GlimGlyphs.forward, size = 18.dp, color = GlimTheme.colors.stoneTextMuted) },
                role = Role.Button,
            )
        }
        if (volumes.none { it.removable }) Text(stringResource(R.string.ui_stor_usb_hint), Modifier.padding(8.dp), style = Txt.sub)
    }
}

@Composable
private fun FolderPage(c: AppController, id: String) {
    val volume = remember(id) { c.host.volumes().firstOrNull { it.volume.id == id } } ?: return
    val picker = remember(id) { FolderPicker(volume.volume) }
    var version by remember { mutableIntStateOf(0) }
    var creating by remember { mutableStateOf(false) }
    val name = rememberTextFieldState()
    val kids = remember(version) { picker.children() }
    val failed = stringResource(R.string.ui_stor_fail)
    BackHandler(enabled = picker.path.isNotEmpty()) {
        picker.up()
        version++
    }
    NotchCard(stringResource(R.string.ui_card_folder)) {
        Row(Modifier.fillMaxWidth().padding(bottom = 4.dp), verticalAlignment = Alignment.CenterVertically) {
            (listOf(volume.label) + picker.path).forEachIndexed { i, crumb ->
                if (i > 0) GlimGlyph(GlimGlyphs.forward, size = 14.dp, color = GlimTheme.colors.stoneTextMuted)
                Text(
                    crumb, Modifier.clickable(role = Role.Button) { picker.goTo(i); version++ }.heightIn(min = 40.dp).padding(horizontal = 6.dp).wrapMiddle(),
                    style = Txt.name,
                )
            }
        }
        if (kids.isEmpty()) {
            Empty(GlimPictures.emptyDrives, stringResource(R.string.ui_folder_empty), stringResource(R.string.ui_folder_empty_sub))
        }
        kids.forEach { kid ->
            ListRow(
                kid, glyph = GlimGlyphs.folder,
                trailing = { GlimGlyph(GlimGlyphs.forward, size = 18.dp, color = GlimTheme.colors.stoneTextMuted) },
                onClick = { picker.enter(kid); version++ },
            )
        }
    }
    if (creating) {
        NotchCard(stringResource(R.string.ui_folder_new)) {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                GlimTextField(name, stringResource(R.string.ui_folder_name))
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    QuietButton(stringResource(R.string.ui_cancel), { creating = false })
                    QuietButton(
                        stringResource(R.string.ui_save),
                        {
                            if (name.text.isNotBlank() && picker.createFolder(name.text.toString())) {
                                creating = false
                                name.setTextAndPlaceCursorAtEnd("")
                                version++
                            }
                        },
                        primary = true,
                    )
                }
            }
        }
    } else {
        QuietButton(stringResource(R.string.ui_folder_new), { creating = true }, Modifier.fillMaxWidth(), glyph = GlimGlyphs.add)
    }
    BigButton(
        stringResource(R.string.ui_folder_choose),
        {
            val label = (listOf(volume.label) + picker.path).joinToString("/")
            c.scope.launch {
                try {
                    c.storage.chooseFolder(volume.volume, picker.path, label)
                    c.storageSaved()
                } catch (_: EngineRefused) {
                    c.toasts.show(failed)
                }
            }
        },
    )
}

private fun Modifier.wrapMiddle(): Modifier = this.then(Modifier.padding(vertical = 8.dp))

@Composable
private fun NetworkList(c: AppController) {
    NotchCard(stringResource(R.string.ui_net_how)) {
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Net("smb", "SMB", stringResource(R.string.ui_net_smb_sub), GlimGlyphs.folder, c)
            Net("sftp", "SFTP", stringResource(R.string.ui_net_sftp_sub), GlimGlyphs.unlock, c)
            Net("webdav", "WebDAV", stringResource(R.string.ui_net_webdav_sub), GlimGlyphs.link, c)
            Net("bombvault", stringResource(R.string.ui_net_bv), stringResource(R.string.ui_net_bv_sub), GlimGlyphs.server, c)
        }
    }
}

@Composable
private fun Net(id: String, title: String, sub: String, glyph: GlimGlyphData, c: AppController) {
    GlimChoice(title, { c.go("$BASE/netzwerk/$id") }, Modifier.fillMaxWidth(), sub = sub, glyph = glyph, stacked = true)
}

@Composable
private fun BombVaultPage(c: AppController) {
    val host by c.host.state.collectAsState()
    if (host.servers.isEmpty()) {
        NotchCard(null) {
            Empty(GlimPictures.emptyConnections, stringResource(R.string.ui_bv_none), stringResource(R.string.ui_bv_none_sub), stringResource(R.string.ui_pair_server)) { c.go("einstellungen/server/koppeln") }
        }
        return
    }
    var phase by remember { mutableStateOf<Conn>(Conn.Form) }
    val folder = rememberTextFieldState("BombVault/Handy")
    when (val now = phase) {
        Conn.Form -> NotchCard(stringResource(R.string.ui_card_paired_servers)) {
            host.servers.forEach { s ->
                PickRow(
                    false, s.name,
                    {
                        phase = Conn.Wait
                        c.scope.launch { phase = c.receiverLocation(s)?.let { Conn.Done(s.name, it) } ?: Conn.Fail }
                    },
                    Modifier.padding(bottom = 6.dp),
                    sub = stringResource(if (s.seen > 0) R.string.ui_server_online else R.string.ui_server_offline),
                    leading = { GlyphTile(GlimGlyphs.server) }, role = Role.Button,
                )
            }
        }
        Conn.Wait -> NotchCard(null) {
            Column(Modifier.fillMaxWidth().padding(20.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(8.dp)) {
                GlimBusyRing()
                Text(stringResource(R.string.ui_conn_waiting), style = Txt.title)
                Text(stringResource(R.string.ui_conn_waiting_sub), style = Txt.sub)
            }
        }
        Conn.Fail -> NotchCard(null) {
            Empty(GlimPictures.statusFail, stringResource(R.string.ui_failed_title), stringResource(R.string.ui_conn_fail_sub), stringResource(R.string.ui_try_again)) { phase = Conn.Form }
        }
        is Conn.Done -> NotchCard(null) {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Empty(GlimPictures.statusOk, stringResource(R.string.ui_connected), stringResource(R.string.ui_conn_done_sub, now.remote))
                GlimTextField(folder, stringResource(R.string.ui_card_folder), mono = true)
                BigButton(
                    stringResource(R.string.ui_save),
                    {
                        c.scope.launch {
                            try {
                                c.storage.saveFolder("bombvault", now.remote, now.location, folder.text.toString())
                                c.storageSaved()
                            } catch (_: EngineRefused) {
                                c.toasts.show(c.failedText())
                            }
                        }
                    },
                )
            }
        }
    }
}

@Composable
private fun BrandGrid(c: AppController, list: List<Provider>, area: String) {
    NotchCard(stringResource(R.string.ui_brand_provider)) {
        list.chunked(3).forEach { row ->
            Row(Modifier.fillMaxWidth().padding(bottom = 8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                row.forEach { p -> Box(Modifier.weight(1f)) { Brand(p) { c.go("$BASE/$area/${p.id}") } } }
                repeat(3 - row.size) { Box(Modifier.weight(1f)) }
            }
        }
    }
}

@Composable
private fun Brand(p: Provider, onClick: () -> Unit) {
    val mark = GlimStorageMarks.byName[p.id]
    Column(
        Modifier.fillMaxWidth().heightIn(min = 84.dp).clip(glimOutline(GlimTheme.colors.shape.control)).background(mark?.tile ?: GlimTheme.colors.stoneSurface3)
            .clickable(role = Role.Button, onClick = onClick).padding(8.dp),
        horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.Center,
    ) {
        if (mark != null) GlimMark(mark, Modifier.size(36.dp, 28.dp))
        Text(p.name, Modifier.padding(top = 6.dp), style = Txt.meta.copy(color = mark?.ink ?: GlimTheme.colors.stoneText), textAlign = androidx.compose.ui.text.style.TextAlign.Center)
    }
}

@Composable
private fun ProviderHead(name: String, p: Provider?, sub: String?) {
    val mark: GlimBrandMark? = p?.let { GlimStorageMarks.byName[it.id] }
    Row(
        Modifier.fillMaxWidth().clip(glimOutline(GlimTheme.colors.shape.control)).background(mark?.tile ?: GlimTheme.colors.stoneSurface2).padding(12.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically,
    ) {
        if (mark != null) GlimMark(mark, Modifier.size(36.dp, 28.dp))
        Column {
            Text(name, style = Txt.title.copy(color = mark?.ink ?: GlimTheme.colors.stoneText))
            if (sub != null) Text(sub, style = Txt.sub.copy(color = mark?.ink ?: GlimTheme.colors.stoneTextSub))
        }
    }
}

@Composable
private fun Unsupported(name: String, p: Provider?) {
    NotchCard(null) {
        Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
            ProviderHead(name, p, null)
            GlimNotice(stringResource(R.string.ui_conn_unsupported), tone = GlimNoticeTone.Warn)
        }
    }
}

private sealed interface Conn {
    data object Form : Conn
    data object Wait : Conn
    data object Fail : Conn
    class Done(val remote: String, val location: String) : Conn
}

@Composable
private fun ConnectPage(c: AppController, kind: String, name: String, p: Provider?, fields: Set<String>) {
    var phase by remember { mutableStateOf<Conn>(Conn.Form) }
    val host = rememberTextFieldState()
    val port = rememberTextFieldState()
    val share = rememberTextFieldState()
    val url = rememberTextFieldState()
    val user = rememberTextFieldState()
    val pw = rememberTextFieldState()
    val folder = rememberTextFieldState("BombVault/Handy")
    val bucket = kind == "s3"
    val ready = fields.all { f ->
        when (f) {
            "host" -> host.text.isNotBlank()
            "port" -> true
            "share" -> share.text.isNotBlank()
            "url" -> url.text.isNotBlank()
            "user" -> user.text.isNotBlank()
            else -> pw.text.isNotBlank()
        }
    }
    NotchCard(null) {
        Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
            ProviderHead(name, p, stringResource(R.string.ui_conn_login_sub))
            when (val now = phase) {
                Conn.Wait -> Column(Modifier.fillMaxWidth().padding(20.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    GlimBusyRing()
                    Text(stringResource(R.string.ui_conn_waiting), style = Txt.title)
                    Text(stringResource(R.string.ui_conn_waiting_sub), style = Txt.sub)
                }
                Conn.Fail -> {
                    Empty(GlimPictures.statusFail, stringResource(R.string.ui_failed_title), stringResource(R.string.ui_conn_fail_sub), stringResource(R.string.ui_try_again)) { phase = Conn.Form }
                }
                is Conn.Done -> {
                    Empty(GlimPictures.statusOk, stringResource(R.string.ui_connected), stringResource(R.string.ui_conn_done_sub, name))
                    GlimTextField(folder, stringResource(R.string.ui_card_folder), mono = true)
                    BigButton(
                        stringResource(R.string.ui_save),
                        {
                            c.scope.launch {
                                try {
                                    c.storage.saveFolder(kind, now.remote, now.location, folder.text.toString())
                                    c.storageSaved()
                                } catch (_: EngineRefused) {
                                    c.toasts.show(c.failedText())
                                }
                            }
                        },
                    )
                }
                Conn.Form -> {
                    if ("host" in fields) GlimTextField(host, stringResource(R.string.ui_f_host), placeholder = "nas.example.org")
                    if ("port" in fields) GlimTextField(port, stringResource(R.string.ui_f_port), placeholder = "22", keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number))
                    if ("url" in fields) {
                        GlimTextField(
                            url, stringResource(if (bucket) R.string.ui_f_endpoint else R.string.ui_f_url),
                            placeholder = if (bucket) "https://s3.example.org" else "https://cloud.example.org", keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri),
                        )
                    }
                    if ("share" in fields) GlimTextField(share, stringResource(if (bucket) R.string.ui_f_bucket else R.string.ui_f_share), placeholder = "backup")
                    GlimTextField(user, stringResource(if (bucket) R.string.ui_f_access else R.string.ui_f_user))
                    GlimTextField(pw, stringResource(if (bucket) R.string.ui_f_secret else R.string.ui_f_password), keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password))
                    BigButton(
                        stringResource(R.string.ui_conn_connect),
                        if (ready) ({
                            phase = Conn.Wait
                            c.scope.launch {
                                val place = (if ("host" in fields) host.text.toString() else Uri(url.text.toString())).trim()
                                val remote = "$kind-$place".replace(Regex("[^A-Za-z0-9_-]"), "-")
                                val values = buildMap {
                                    if ("host" in fields) put("host", host.text.toString())
                                    if (port.text.isNotBlank()) put("port", port.text.toString())
                                    if ("share" in fields) put("share", share.text.toString())
                                    if ("url" in fields) put("url", url.text.toString())
                                    if (p?.vendor?.isNotEmpty() == true) put("vendor", p.vendor)
                                    put("user", user.text.toString())
                                }
                                phase = try {
                                    Conn.Done(remote, c.storage.addRemote(kind, remote, values, pw.text.toString()))
                                } catch (_: EngineRefused) {
                                    Conn.Fail
                                }
                            }
                        }) else null,
                    )
                }
            }
        }
    }
}

private fun Uri(url: String): String = url.substringAfter("://").substringBefore('/')
