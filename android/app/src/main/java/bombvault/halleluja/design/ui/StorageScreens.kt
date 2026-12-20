package bombvault.halleluja.design.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.KeyboardType
import bombvault.halleluja.design.R
import bombvault.halleluja.design.engine.EngineRefused
import io.github.junkerderprovinz.glimstone.GlimBrandMark
import io.github.junkerderprovinz.glimstone.GlimEmptyState
import io.github.junkerderprovinz.glimstone.GlimGlyphData
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimPictures
import io.github.junkerderprovinz.glimstone.GlimStorageMarks
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch

const val NETWORK = "${AppController.STORAGE}/netzwerk"
const val CLOUD = "${AppController.STORAGE}/cloud"
const val OBJECTS = "${AppController.STORAGE}/objekt"
private const val FOLDER = "BombVault/Handy"

/** The place of the backups and everything under it. [path] is the part of the route after the page itself. */
@Composable
fun StoragePage(c: AppController, host: HostState, path: List<String>) {
    val id = path.getOrNull(1)
    when (path.firstOrNull()) {
        null -> StorageHome(c)
        "netzwerk" -> when (id) {
            null -> NetworkPage(c)
            "bombvault" -> ReceiverPage(c, host)
            else -> NetworkKinds.first { it.kind == id }.let { ConnectPage(c, it.kind, it.name, null, it.fields) }
        }
        "cloud" -> if (id == null) CloudPage(c) else CloudConnectPage(c, Clouds.first { it.id == id })
        else -> if (id == null) ObjectsPage(c) else ObjectsConnectPage(c, ObjectStores.firstOrNull { it.id == id })
    }
}

@Composable
private fun StorageHome(c: AppController) = SubPage(c, stringResource(R.string.ui_set_storage)) {
    Card(stringResource(R.string.ui_stor_now)) {
        GlimText(c.storageChoice?.label ?: stringResource(R.string.ui_set_storage_none))
        val room by c.room.state.collectAsState()
        FillBar(room)
        roomText(room)?.let { GlimText(it, step = GlimTextStep.Subline, color = GlimTheme.colors.stoneTextSub) }
        if (room.full) Btn(stringResource(R.string.ui_clean), GlimGlyphs.prune, { c.window = Window.Cleanup }, Modifier.align(Alignment.End))
    }
    Card(stringResource(R.string.ui_stor_new)) {
        Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space4)) {
            PictureTile(stringResource(R.string.ui_stor_phone), stringResource(R.string.ui_stor_phone_sub), GlimPictures.emptyDrives, { c.window = Window.PickFolder(FolderUse.Storage) })
            PictureTile(stringResource(R.string.ui_stor_net), stringResource(R.string.ui_stor_net_sub), GlimPictures.emptyShares, { c.go(NETWORK) })
            PictureTile(stringResource(R.string.ui_stor_cloud), stringResource(R.string.ui_stor_cloud_sub), GlimPictures.emptyCloud, { c.go(CLOUD) })
            PictureTile(stringResource(R.string.ui_stor_obj), stringResource(R.string.ui_stor_obj_sub), GlimPictures.emptyStorage, { c.go(OBJECTS) })
        }
    }
}

private enum class Slot { Host, Port, Url, Share, User, Password }

private class NetworkKind(val kind: String, val name: String, val tip: Int, val glyph: GlimGlyphData, val fields: List<Slot>)

private val NetworkKinds = listOf(
    NetworkKind("smb", "SMB", R.string.ui_net_smb_sub, GlimGlyphs.folder, listOf(Slot.Host, Slot.Share, Slot.User, Slot.Password)),
    NetworkKind("sftp", "SFTP", R.string.ui_net_sftp_sub, GlimGlyphs.unlock, listOf(Slot.Host, Slot.Port, Slot.User, Slot.Password)),
    NetworkKind("webdav", "WebDAV", R.string.ui_net_webdav_sub, GlimGlyphs.link, listOf(Slot.Url, Slot.User, Slot.Password)),
)

@Composable
private fun NetworkPage(c: AppController) = SubPage(c, stringResource(R.string.ui_stor_net)) {
    Card {
        NetworkKinds.forEach { n -> TipRow(n.name, stringResource(n.tip), n.glyph, onClick = { c.go("$NETWORK/${n.kind}") }) }
        TipRow(stringResource(R.string.ui_net_bv), stringResource(R.string.ui_net_bv_sub), GlimGlyphs.server, onClick = { c.go(AppController.RECEIVER) })
    }
}

/** A provider's id in the app, its name and the mark GlimStone knows it by. */
private class Provider(val id: String, val name: String, mark: String = id, val place: String = "") {
    val mark: GlimBrandMark? = GlimStorageMarks.byName[mark]
}

// The ones that speak WebDAV the app can set up, with rclone's name for the dialect each speaks.
private val DavVendors = mapOf("nextcloud" to "nextcloud", "owncloud" to "owncloud", "opencloud" to "other", "oxicloud" to "other", "seafile" to "other")

private val Clouds = listOf(
    Provider("gdrive", "Google Drive", "googledrive"),
    Provider("onedrive", "OneDrive"),
    Provider("dropbox", "Dropbox"),
    Provider("pcloud", "pCloud"),
    Provider("fichier", "1Fichier"),
    Provider("box", "Box"),
    Provider("dosya", "dosya.dev"),
    Provider("drime", "Drime"),
    Provider("filefabric", "Enterprise File Fabric"),
    Provider("filelu", "FileLu"),
    Provider("filen", "Filen"),
    Provider("filescom", "Files.com"),
    Provider("gofile", "Gofile"),
    Provider("googlephotos", "Google Photos"),
    Provider("huaweidrive", "Huawei Drive", "huawei"),
    Provider("icloud", "iCloud Drive"),
    Provider("internxt", "Internxt"),
    Provider("hidrive", "IONOS HiDrive", "ionos"),
    Provider("jottacloud", "Jottacloud"),
    Provider("kdrive", "kDrive"),
    Provider("koofr", "Koofr"),
    Provider("mailru", "Mail.ru Cloud"),
    Provider("mega", "MEGA"),
    Provider("nextcloud", "Nextcloud"),
    Provider("opencloud", "OpenCloud"),
    Provider("opendrive", "OpenDrive"),
    Provider("owncloud", "ownCloud"),
    Provider("oxicloud", "OxiCloud"),
    Provider("pikpak", "PikPak"),
    Provider("pixeldrain", "Pixeldrain"),
    Provider("premiumize", "premiumize.me"),
    Provider("protondrive", "Proton Drive"),
    Provider("putio", "put.io"),
    Provider("quatrix", "Quatrix"),
    Provider("seafile", "Seafile"),
    Provider("shade", "Shade"),
    Provider("sharefile", "ShareFile", "citrix"),
    Provider("sugarsync", "SugarSync"),
    Provider("linkbox", "TeleBox"),
    Provider("ulozto", "Ulož.to"),
    Provider("yandex", "Yandex Disk", "yandexcloud"),
    Provider("zoho", "Zoho WorkDrive"),
)

private val ObjectStores = listOf(
    Provider("aws", "Amazon S3", place = "s3.eu-central-1.amazonaws.com"),
    Provider("backblaze", "Backblaze B2", place = "s3.eu-central-003.backblazeb2.com"),
    Provider("wasabi", "Wasabi", place = "s3.eu-central-1.wasabisys.com"),
    Provider("cloudflare", "Cloudflare R2", place = "account.r2.cloudflarestorage.com"),
    Provider("hetzner", "Hetzner", place = "fsn1.your-objectstorage.com"),
    Provider("digitalocean", "DigitalOcean", place = "fra1.digitaloceanspaces.com"),
    Provider("scaleway", "Scaleway", place = "s3.fr-par.scw.cloud"),
    Provider("minio", "MinIO", place = "minio.example.org:9000"),
)

@Composable
private fun CloudPage(c: AppController) = SubPage(c, stringResource(R.string.ui_stor_cloud), stringResource(R.string.ui_cloud_tip)) { ProviderCard(c, Clouds, CLOUD) }

@Composable
private fun ObjectsPage(c: AppController) = SubPage(c, stringResource(R.string.ui_stor_obj)) {
    ProviderCard(c, ObjectStores, OBJECTS)
    Btn(stringResource(R.string.ui_obj_other), GlimGlyphs.tabStorage, { c.go("$OBJECTS/s3") }, Modifier.fillMaxWidth(), key = true)
}

@Composable
private fun ProviderCard(c: AppController, providers: List<Provider>, area: String) = Card {
    Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space4)) {
        providers.chunked(2).forEach { row ->
            Row(horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space4)) {
                row.forEach { p -> ProviderTile(p.name, p.mark, { c.go("$area/${p.id}") }, Modifier.weight(1f)) }
                if (row.size == 1) Spacer(Modifier.weight(1f))
            }
        }
    }
}

@Composable
private fun CloudConnectPage(c: AppController, p: Provider) {
    val vendor = DavVendors[p.id]
    if (vendor != null) {
        ConnectPage(c, p.id, p.name, p, listOf(Slot.Url, Slot.User, Slot.Password), vendor)
        return
    }
    SubPage(c, p.name) {
        if (p.mark != null) Card { ProviderHead(p.name, p.mark) }
        GlimNotice(stringResource(R.string.ui_conn_unsupported), tone = GlimNoticeTone.Warn)
    }
}

@Composable
private fun ObjectsConnectPage(c: AppController, p: Provider?) =
    ConnectPage(c, "s3", p?.name ?: stringResource(R.string.ui_obj_s3), p, listOf(Slot.Url, Slot.Share, Slot.User, Slot.Password))

private sealed interface Conn {
    data object Form : Conn
    data object Wait : Conn
    data object Fail : Conn
    class Done(val remote: String, val location: String) : Conn
}

/** Asks for the address and login of a storage and, once it answered, for the folder on it. */
@Composable
private fun ConnectPage(c: AppController, kind: String, name: String, provider: Provider?, fields: List<Slot>, vendor: String? = null) = SubPage(c, name) {
    var phase by remember { mutableStateOf<Conn>(Conn.Form) }
    var work by remember { mutableStateOf<Job?>(null) }
    val scope = rememberCoroutineScope()
    val values = remember { fields.associateWith { TextFieldState() } }
    fun text(slot: Slot) = values[slot]?.text?.trim()?.toString().orEmpty()
    when (val now = phase) {
        Conn.Form -> Card {
            Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space8)) {
                if (provider?.mark != null) ProviderHead(name, provider.mark)
                fields.forEach { SlotField(it, values.getValue(it), kind == "s3", provider) }
                val connect = {
                    phase = Conn.Wait
                    work = scope.launch {
                        val place = text(Slot.Host).ifEmpty { text(Slot.Url).substringAfter("://").substringBefore('/') }
                        val remote = "$kind-$place".replace(Regex("[^A-Za-z0-9_-]"), "-")
                        val login = fields.filter { it != Slot.Password && text(it).isNotEmpty() }.associate { it.name.lowercase() to text(it) }
                        phase = try {
                            Conn.Done(remote, c.storage.addRemote(kind, remote, if (vendor != null) login + ("vendor" to vendor) else login, values.getValue(Slot.Password).text.toString()))
                        } catch (_: EngineRefused) {
                            Conn.Fail
                        }
                    }
                }
                val ready = fields.all { it == Slot.Port || text(it).isNotEmpty() }
                Btn(stringResource(R.string.ui_connect), GlimGlyphs.link, if (ready) connect else null, Modifier.fillMaxWidth(), main = true, key = true)
            }
        }
        Conn.Wait -> WaitCard(stringResource(R.string.ui_conn_waiting)) {
            work?.cancel()
            phase = Conn.Form
        }
        Conn.Fail -> ConnFailed({ phase = Conn.Form }) { c.back() }
        is Conn.Done -> ConnDone(name) { folder -> c.chooseRemote(kind, now.remote, now.location, folder) }
    }
}

@Composable
private fun SlotField(slot: Slot, state: TextFieldState, bucket: Boolean, provider: Provider?) {
    when (slot) {
        Slot.Host -> Field(stringResource(R.string.ui_f_host), state, "nas.example.org")
        Slot.Port -> Field(stringResource(R.string.ui_f_port), state, "22", KeyboardType.Number)
        Slot.Url -> if (bucket) {
            Field(stringResource(R.string.ui_f_endpoint), state, provider?.place ?: "s3.example.org", KeyboardType.Uri)
        } else {
            Field(stringResource(R.string.ui_f_url), state, if (provider != null) "https://cloud.example.org" else "https://nas.example.org/dav", KeyboardType.Uri)
        }
        Slot.Share -> if (bucket) Field(stringResource(R.string.ui_f_bucket), state, "my-bucket") else Field(stringResource(R.string.ui_f_share), state, "backup")
        Slot.User -> Field(stringResource(if (bucket) R.string.ui_f_access else R.string.ui_f_user), state)
        Slot.Password -> SecretField(stringResource(if (bucket) R.string.ui_f_secret else if (provider != null) R.string.ui_f_app_password else R.string.ui_f_password), state)
    }
}

@Composable
private fun ConnFailed(onRetry: () -> Unit, onBack: () -> Unit) =
    GlimEmptyState(stringResource(R.string.ui_failed_title), art = GlimPictures.statusFail, hint = stringResource(R.string.ui_conn_fail_sub)) {
        Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space4)) {
            Btn(stringResource(R.string.ui_try_again), GlimGlyphs.retry, onRetry, Modifier.fillMaxWidth(), main = true, key = true)
            Btn(stringResource(R.string.ui_back), GlimGlyphs.back, onBack, Modifier.fillMaxWidth(), key = true)
        }
    }

@Composable
private fun ConnDone(name: String, onSave: (folder: String) -> Unit) {
    val folder = rememberTextFieldState(FOLDER)
    GlimEmptyState(stringResource(R.string.ui_connected), art = GlimPictures.statusOk, hint = stringResource(R.string.ui_conn_done_sub, name)) {
        Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space8)) {
            Field(stringResource(R.string.ui_card_folder), folder)
            Btn(stringResource(R.string.ui_save), GlimGlyphs.save, { onSave(folder.text.toString()) }, Modifier.fillMaxWidth(), main = true, key = true)
        }
    }
}

/** Keeps the backups on the receiver of a paired server. */
@Composable
private fun ReceiverPage(c: AppController, host: HostState) = SubPage(c, stringResource(R.string.ui_net_bv)) {
    var phase by remember { mutableStateOf<Conn>(Conn.Form) }
    var work by remember { mutableStateOf<Job?>(null) }
    val scope = rememberCoroutineScope()
    when (val now = phase) {
        Conn.Form -> if (host.servers.isEmpty()) {
            GlimEmptyState(stringResource(R.string.ui_bv_none), art = GlimPictures.emptyConnections) {
                Btn(stringResource(R.string.ui_pair_server), GlimGlyphs.link, { c.go(AppController.PAIR) }, main = true, key = true)
            }
        } else {
            Card {
                host.servers.forEach { server ->
                    ListRow(server.name, glyph = GlimGlyphs.server, onClick = {
                        phase = Conn.Wait
                        work = scope.launch { phase = c.receiverLocation(server)?.let { Conn.Done(server.name, it) } ?: Conn.Fail }
                    }) { ReachBadge(c.serverUi(server)) }
                }
            }
        }
        Conn.Wait -> WaitCard(stringResource(R.string.ui_conn_waiting)) {
            work?.cancel()
            phase = Conn.Form
        }
        Conn.Fail -> ConnFailed({ phase = Conn.Form }) { c.back() }
        is Conn.Done -> ConnDone(now.remote) { folder -> c.chooseRemote("bombvault", now.remote, now.location, folder) }
    }
}
