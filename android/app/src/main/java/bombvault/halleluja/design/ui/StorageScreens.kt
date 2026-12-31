package bombvault.halleluja.design.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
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
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.engine.Question
import bombvault.halleluja.design.model.CloudField
import bombvault.halleluja.design.model.CloudService
import bombvault.halleluja.design.model.CloudStep
import bombvault.halleluja.design.model.Clouds
import bombvault.halleluja.design.model.FieldKind
import bombvault.halleluja.design.model.SignInFault
import bombvault.halleluja.design.model.SignInStep
import bombvault.halleluja.design.model.Storage
import bombvault.halleluja.design.model.askText
import io.github.junkerderprovinz.glimstone.GlimBrandMark
import io.github.junkerderprovinz.glimstone.GlimEmptyState
import io.github.junkerderprovinz.glimstone.GlimGlyphData
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimPictures
import io.github.junkerderprovinz.glimstone.GlimProgressBar
import io.github.junkerderprovinz.glimstone.GlimStorageMarks
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimUnitField
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch

const val NETWORK = "${AppController.STORAGE}/netzwerk"
const val CLOUD = "${AppController.STORAGE}/cloud"
const val OBJECTS = "${AppController.STORAGE}/objekt"
val PLACES = listOf(NETWORK, CLOUD, OBJECTS)
private const val FOLDER = "BombVault/Handy"

/** The place of the backups and everything under it. [path] is the part of the route after the page itself. */
@Composable
fun StoragePage(c: AppController, host: HostState, path: List<String>) {
    val id = path.getOrNull(1)
    when (path.firstOrNull()) {
        null -> StorageHome(c)
        "netzwerk" -> when (id) {
            "bombvault" -> ReceiverPage(c, host)
            else -> NetworkKinds.firstOrNull { it.kind == id }?.let { ConnectPage(c, it.kind, it.name, null, it.fields) } ?: StorageHome(c)
        }
        "anmelden" -> SignInAgainPage(c, host)
        "cloud" -> CloudProviders.firstOrNull { it.id == id }?.let { CloudConnectPage(c, it) } ?: StorageHome(c)
        else -> if (id == null) StorageHome(c) else ObjectsConnectPage(c, ObjectStores.firstOrNull { it.id == id })
    }
}

@Composable
private fun StorageHome(c: AppController) = SubPage(c, stringResource(R.string.ui_set_storage)) {
    val room by c.room.state.collectAsState()
    Card(stringResource(R.string.ui_stor_now)) {
        StorageConn(c, room)
        if (room.signedOut) {
            GlimNotice(stringResource(R.string.cloud_signed_out), tone = GlimNoticeTone.Warn) {
                Btn(stringResource(R.string.cloud_again), GlimGlyphs.unlock, { c.go(AppController.SIGN_IN_AGAIN) })
            }
        }
        if (room.cardMissing) GlimNotice(stringResource(R.string.ui_need_card), tone = GlimNoticeTone.Warn)
        if (room.full) Btn(stringResource(R.string.ui_clean), GlimGlyphs.prune, { c.window = Window.Cleanup }, Modifier.align(Alignment.End).padding(top = GlimMetrics.space4))
        if (c.phoneMode && c.storageChoice != null) CheckRows(c)
    }
    Card(stringResource(R.string.ui_stor_new)) {
        ListRow(stringResource(R.string.ui_stor_phone), glyph = GlimGlyphs.phone, onClick = { c.window = Window.PickFolder(FolderUse.Storage) })
        ListRow(stringResource(R.string.ui_stor_net), glyph = GlimGlyphs.network, onClick = { c.window = Window.PickPlace(NETWORK) })
        ListRow(stringResource(R.string.ui_stor_cloud), glyph = GlimGlyphs.cloud, onClick = { c.window = Window.PickPlace(CLOUD) })
        ListRow(stringResource(R.string.ui_stor_obj), glyph = GlimGlyphs.tabStorage, onClick = { c.window = Window.PickPlace(OBJECTS) })
    }
}

/** Reads part of the backups, when asked or once a month by itself, and says how that went. */
@Composable
private fun CheckRows(c: AppController) {
    val check by c.check.state.collectAsState()
    LaunchedEffect(Unit) { c.followCheck() }
    val job = check.job
    val last = check.last
    val state = when {
        job.running -> stringResource(R.string.ui_check_running)
        job.unfinished -> stringResource(R.string.ui_check_unfinished)
        last == null -> stringResource(R.string.ui_check_never)
        else -> stringResource(if (last.damaged) R.string.ui_check_bad else R.string.ui_check_ok) + " · " + whenText(last.at)
    }
    TipRow(
        stringResource(R.string.ui_check), stringResource(R.string.ui_check_tip), GlimGlyphs.search, Modifier.padding(top = GlimMetrics.space4),
        sub = listOfNotNull(state, job.failure?.takeIf { job.unfinished }?.let { reasonOf(it) }).joinToString(" · "),
    ) {
        if (!job.running) Btn(stringResource(R.string.ui_check_go), GlimGlyphs.search, { c.checkBackups() }, Modifier.snug())
    }
    if (job.running) GlimProgressBar(null, state)
    SwitchRow(stringResource(R.string.ui_check_auto), check.auto, { c.setAutoCheck(it) }, stringResource(R.string.ui_check_auto_tip))
    val percent = stringResource(R.string.ui_check_percent)
    FormRow(percent, stringResource(R.string.ui_check_percent_tip)) {
        GlimUnitField(check.percent, { c.setCheckPercent(it) }, "%", label = percent, min = 1, max = 100)
    }
}

/** Signs into the place of the backups again, with the page its kind is connected on. */
@Composable
private fun SignInAgainPage(c: AppController, host: HostState) {
    val place = c.storageChoice ?: return StorageHome(c)
    val cloud = (CloudProviders + ObjectStores).firstOrNull { it.id == place.kind && Clouds.of(it.id) != null }
    val again = stringResource(R.string.cloud_again)
    when {
        cloud != null -> CloudConnectPage(c, cloud, place)
        place.kind == "bombvault" -> ReceiverPage(c, host, place)
        // A new key to a bucket comes with a new name of its own.
        place.kind == "s3" -> ConnectPage(c, place.kind, again, null, listOf(Slot.User, Slot.Password), place)
        else -> ConnectPage(c, place.kind, again, null, listOf(Slot.Password), place)
    }
}

private enum class Slot { Host, Port, Url, Share, User, Password, Dir }

private class NetworkKind(val kind: String, val name: String, val glyph: GlimGlyphData, val fields: List<Slot>)

private val NetworkKinds = listOf(
    NetworkKind("smb", "SMB", GlimGlyphs.folder, listOf(Slot.Host, Slot.Share, Slot.User, Slot.Password)),
    NetworkKind("sftp", "SFTP", LockGlyph, listOf(Slot.Host, Slot.Port, Slot.User, Slot.Password, Slot.Dir)),
    NetworkKind("webdav", "WebDAV", GlimGlyphs.link, listOf(Slot.Url, Slot.User, Slot.Password)),
)

/** The kinds of place in one [area] of [PLACES], as tiles that lead on to signing in. */
@Composable
fun PlaceSheet(c: AppController, area: String, close: () -> Unit) {
    val title = when (area) {
        NETWORK -> R.string.ui_stor_net
        CLOUD -> R.string.ui_stor_cloud
        else -> R.string.ui_stor_obj
    }
    BottomSheet(stringResource(title), close, actions = { leave -> Btn(stringResource(R.string.ui_close), GlimGlyphs.close, leave) }) {
        when (area) {
            NETWORK -> TileGrid(NetworkKinds) { n, modifier -> ProviderTile(n.name, null, { c.go("$NETWORK/${n.kind}") }, modifier, n.glyph) }
            CLOUD -> {
                val locale = appLocale()
                ProviderGrid(c, CloudProviders.sortedBy { it.name.lowercase(locale) }, CLOUD)
            }
            else -> ProviderGrid(c, ObjectStores + Provider("s3", stringResource(R.string.ui_obj_other)), OBJECTS)
        }
    }
}

/** A provider's id in the app, its name and the mark GlimStone knows it by. */
internal class Provider(val id: String, val name: String, mark: String = id, val place: String = "") {
    val mark: GlimBrandMark? = GlimStorageMarks.byName[mark]
}

internal val CloudProviders = listOf(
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

/** The object stores, where one with a [Provider.place] speaks S3 and the others have a form of their own in [Clouds]. */
internal val ObjectStores = listOf(
    Provider("netstorage", "Akamai NetStorage", "akamai"),
    Provider("aws", "Amazon S3", place = "s3.eu-central-1.amazonaws.com"),
    Provider("azureblob", "Azure Blob Storage", "azure"),
    Provider("azurefiles", "Azure Files", "azure"),
    Provider("b2", "Backblaze B2", "backblaze", "s3.eu-central-003.backblazeb2.com"),
    Provider("ceph", "Ceph", place = "ceph.example.org:7480"),
    Provider("r2", "Cloudflare R2", "cloudflare", "account.r2.cloudflarestorage.com"),
    Provider("spaces", "DigitalOcean Spaces", "digitalocean", "fra1.digitaloceanspaces.com"),
    Provider("garage", "Garage", place = "garage.example.org:3900"),
    Provider("gcs", "Google Cloud Storage", "googlecloud", "storage.googleapis.com"),
    Provider("hetznerobj", "Hetzner Object Storage", "hetzner", "fsn1.your-objectstorage.com"),
    Provider("huaweiobs", "Huawei Cloud OBS", "huawei", "obs.eu-west-101.myhuaweicloud.eu"),
    Provider("idrivee2", "IDrive e2", "idrive", "s3.eu-central-2.idrivee2.com"),
    Provider("ionosobj", "IONOS Object Storage", "ionos", "s3.eu-central-1.ionoscloud.com"),
    Provider("juicefs", "JuiceFS", place = "juicefs.example.org:9000"),
    Provider("linode", "Linode Object Storage", place = "de-fra-2.linodeobjects.com"),
    Provider("swift", "OpenStack Swift", "openstack"),
    // Oracle and QingStor answer S3 under an address of their own.
    Provider("oracle", "Oracle Object Storage", "oraclecloud", "namespace.compat.objectstorage.eu-frankfurt-1.oraclecloud.com"),
    Provider("ovh", "OVHcloud Object Storage", place = "s3.gra.io.cloud.ovh.net"),
    Provider("qingstor", "QingStor", "qingcloud", "s3.pek3a.qingstor.com"),
    Provider("rustfs", "RustFS", place = "rustfs.example.org:9000"),
    Provider("scaleway", "Scaleway Object Storage", place = "s3.fr-par.scw.cloud"),
    Provider("seaweedfs", "SeaweedFS", place = "seaweedfs.example.org:8333"),
    Provider("sia", "Sia"),
    Provider("silo", "Silo", place = "silo.example.org:9000"),
    Provider("storj", "Storj", place = "gateway.storjshare.io"),
    Provider("synologyc2", "Synology C2", place = "eu-002.s3.synologyc2.net"),
    Provider("versity", "Versity", place = "versity.example.org:7070"),
    Provider("wasabi", "Wasabi", place = "s3.eu-central-1.wasabisys.com"),
)

@Composable
private fun ProviderGrid(c: AppController, providers: List<Provider>, area: String) =
    TileGrid(providers) { p, modifier -> ProviderTile(p.name, p.mark, { c.go("$area/${p.id}") }, modifier) }

/** Tiles two to a row. */
@Composable
private fun <T> TileGrid(items: List<T>, tile: @Composable (T, Modifier) -> Unit) = Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space4)) {
    items.chunked(2).forEach { row ->
        Row(horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space4)) {
            row.forEach { tile(it, Modifier.weight(1f)) }
            if (row.size == 1) Spacer(Modifier.weight(1f))
        }
    }
}

@Composable
private fun CloudConnectPage(c: AppController, p: Provider, again: Storage? = null) {
    val service = Clouds.of(p.id)
    when {
        service == null -> SubPage(c, p.name) {
            if (p.mark != null) Card { ProviderHead(p.name, p.mark) }
            Clouds.reasonAgainst(p.id)?.let { GlimNotice(stringResource(it), tone = GlimNoticeTone.Warn) }
        }
        service.inBrowser -> SignInPage(c, p, again)
        else -> CloudFormPage(c, p, service, again)
    }
}

/** Connects a cloud with the fields its [service] asks for, or signs into the place [again]. Leaving the page gives it up. */
@Composable
private fun CloudFormPage(c: AppController, p: Provider, service: CloudService, again: Storage?) = SubPage(c, p.name) {
    val step by c.cloud.state.collectAsState()
    var work by remember { mutableStateOf<Job?>(null) }
    val typed = remember { (if (again == null) service.fields else service.renewing).associateWith { TextFieldState() } }
    fun values() = typed.entries.associate { (field, state) -> field.option to state.text.toString() }
    fun reset() {
        work?.cancel()
        c.cloud.reset()
    }
    DisposableEffect(Unit) { onDispose(::reset) }
    when (val now = step) {
        CloudStep.Form -> Card {
            Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space8)) {
                if (p.mark != null) ProviderHead(p.name, p.mark)
                service.note?.let { GlimNotice(stringResource(it, p.name)) }
                typed.forEach { (field, state) -> CloudInput(field, state, p.name) }
                service.keyPage?.let { page ->
                    Btn(stringResource(R.string.ui_cloud_open, p.name), GlimGlyphs.externalLink, { c.host.link(page) }, Modifier.fillMaxWidth(), key = true)
                }
                val connect = { work = c.scope.launch { if (again == null) c.cloud.connect(service, values()) else c.cloud.renew(again, values()) } }
                val ready = if (again == null) service.ready(values()) else service.readyToRenew(values())
                Btn(stringResource(if (again == null) R.string.ui_connect else R.string.cloud_again), GlimGlyphs.link, if (ready) connect else null, Modifier.fillMaxWidth(), main = true, key = true)
            }
        }
        CloudStep.Waiting -> WaitCard(stringResource(R.string.ui_conn_waiting), onCancel = ::reset)
        is CloudStep.Ask -> AskCard(now.question, stringResource(now.text, p.name), now.refused) { work = c.scope.launch { c.cloud.answer(it) } }
        CloudStep.Failed -> ConnFailed(stringResource(R.string.ui_conn_fail_sub), ::reset) { c.back() }
        CloudStep.OtherAccount -> ConnFailed(stringResource(R.string.cloud_other_account), ::reset) { c.back() }
        is CloudStep.Renewed -> Renewed(c)
        is CloudStep.Done -> CloudDone(c, p, now.location, now.account)
    }
}

@Composable
private fun CloudInput(field: CloudField, state: TextFieldState, service: String) {
    val label = stringResource(field.label)
    val tip = field.hint?.let { stringResource(it, service) }
    when (field.kind) {
        FieldKind.Password, FieldKind.Key -> SecretField(label, state, tip = tip)
        FieldKind.Address -> Field(label, state, "https://cloud.example.org", KeyboardType.Uri, tip = tip)
        FieldKind.Email -> Field(label, state, "anna@example.org", KeyboardType.Email, tip = tip)
        FieldKind.Number -> Field(label, state, keyboard = KeyboardType.Number, tip = tip)
        FieldKind.Text -> Field(label, state, tip = tip)
    }
}

/** What a service asks while it connects, as a list of its choices or as a field when it names none. */
@Composable
private fun AskCard(question: Question, text: String, refused: Boolean, onAnswer: (String) -> Unit) {
    val answer = rememberTextFieldState()
    Card(text.takeIf { question.choices.isNotEmpty() }) {
        if (refused) GlimNotice(stringResource(R.string.ui_ask_wrong), tone = GlimNoticeTone.Fail)
        question.choices.forEach { ListRow(it.label.ifEmpty { it.value }, onClick = { onAnswer(it.value) }) }
        if (question.choices.isEmpty()) {
            Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space8)) {
                GlimText(text)
                Field(stringResource(if (question.name == "drive_id") R.string.cloud_drive else R.string.cloud_code), answer)
                val send = { onAnswer(answer.text.toString()) }
                Btn(stringResource(R.string.ui_next), GlimGlyphs.forward, if (answer.text.isBlank()) null else send, Modifier.fillMaxWidth(), main = true, key = true)
            }
        }
    }
}

@Composable
private fun CloudDone(c: AppController, p: Provider, location: String, account: String) = ConnDone(
    if (account.isEmpty()) stringResource(R.string.ui_conn_done_sub, p.name) else stringResource(R.string.ui_signin_as, account),
    // The folder starts with the container, which Azure takes in lower case only.
    if (p.id == "azureblob") FOLDER.lowercase() else FOLDER,
) { folder -> c.chooseRemote(p.id, p.name, location, folder) }

/** A place that is signed into again. Its room is read afresh, which settles the open point. */
@Composable
private fun Renewed(c: AppController) {
    LaunchedEffect(Unit) { c.room.refresh() }
    GlimEmptyState(stringResource(R.string.ui_connected), art = GlimPictures.statusOk, hint = stringResource(R.string.cloud_renewed)) {
        Btn(stringResource(R.string.ui_back), GlimGlyphs.back, { c.back() }, Modifier.fillMaxWidth(), key = true)
    }
}

/** Connects a cloud whose sign-in is a page in the browser, or signs into the place [again]. Leaving the page gives the sign-in up. */
@Composable
private fun SignInPage(c: AppController, p: Provider, again: Storage?) = SubPage(c, p.name) {
    val step by c.signIn.state.collectAsState()
    var work by remember { mutableStateOf<Job?>(null) }
    fun cancel() {
        work?.cancel()
        c.cancelSignIn()
    }
    DisposableEffect(Unit) { onDispose(::cancel) }
    when (val now = step) {
        SignInStep.Idle -> Card {
            Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space8)) {
                ProviderHead(p.name, p.mark, stringResource(R.string.ui_signin_tip))
                Btn(
                    stringResource(R.string.ui_signin_go, p.name), GlimGlyphs.signIn,
                    { work = c.scope.launch { if (again == null) c.signIn.start(p.id) else c.signIn.renew(again) } },
                    Modifier.fillMaxWidth(), main = true, key = true,
                )
            }
        }
        SignInStep.Waiting -> WaitCard(stringResource(R.string.ui_signin_wait), stringResource(R.string.ui_signin_wait_sub), ::cancel)
        is SignInStep.Choose -> AskCard(now.question, stringResource(askText(p.id, now.question), p.name), refused = false) { work = c.scope.launch { c.signIn.answer(it) } }
        is SignInStep.Failed -> {
            val why = when (now.fault) {
                SignInFault.Cancelled -> R.string.ui_signin_off
                SignInFault.Unreachable -> R.string.ui_move_away
                SignInFault.NoBrowser -> R.string.ui_signin_none
                SignInFault.OtherAccount -> R.string.cloud_other_account
            }
            ConnFailed(stringResource(why), ::cancel) { c.back() }
        }
        is SignInStep.Renewed -> Renewed(c)
        is SignInStep.Done -> CloudDone(c, p, now.location, now.account)
    }
}

@Composable
private fun ObjectsConnectPage(c: AppController, p: Provider?) {
    if (p != null && p.place.isEmpty()) return CloudConnectPage(c, p)
    ConnectPage(c, "s3", p?.name ?: stringResource(R.string.ui_obj_s3), p, listOf(Slot.Url, Slot.Share, Slot.User, Slot.Password))
}

private sealed interface Conn {
    data object Form : Conn
    data object Wait : Conn
    class Fail(val why: Int = R.string.ui_conn_fail_sub) : Conn
    data object Renewed : Conn
    class Done(val remote: String, val location: String) : Conn
}

/** Asks for the address and login of a storage and, once it answered, for the folder on it, which a place signed into [again] keeps. */
@Composable
private fun ConnectPage(c: AppController, kind: String, name: String, provider: Provider?, fields: List<Slot>, again: Storage? = null) = SubPage(c, name) {
    var phase by remember { mutableStateOf<Conn>(Conn.Form) }
    var work by remember { mutableStateOf<Job?>(null) }
    val scope = rememberCoroutineScope()
    val values = remember { fields.associateWith { TextFieldState() } }
    fun text(slot: Slot) = values[slot]?.text?.trim()?.toString().orEmpty()
    when (val now = phase) {
        Conn.Form -> Card {
            Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space8)) {
                if (provider?.mark != null) ProviderHead(name, provider.mark)
                if (again != null) GlimText(again.label)
                fields.forEach { SlotField(it, values.getValue(it), kind == "s3", provider) }
                val connect = {
                    phase = Conn.Wait
                    work = scope.launch {
                        val place = text(Slot.Host).ifEmpty { text(Slot.Url).substringAfter("://").substringBefore('/') }
                        val remote = "$kind-$place".replace(Regex("[^A-Za-z0-9_-]"), "-")
                        val login = fields.filter { it != Slot.Password && text(it).isNotEmpty() }.associate { it.name.lowercase() to text(it) }
                        phase = try {
                            val password = values.getValue(Slot.Password).text.toString()
                            if (again == null) {
                                Conn.Done(remote, c.storage.addRemote(kind, remote, login, password))
                            } else {
                                c.storage.renewRemote(again, login, password)
                                Conn.Renewed
                            }
                        } catch (e: EngineRefused) {
                            if (e.code == EngineApi.OTHER_ACCOUNT) Conn.Fail(R.string.cloud_other_account) else Conn.Fail()
                        }
                    }
                }
                val ready = fields.all { it == Slot.Port || it == Slot.Dir || text(it).isNotEmpty() }
                Btn(stringResource(if (again == null) R.string.ui_connect else R.string.cloud_again), GlimGlyphs.link, if (ready) connect else null, Modifier.fillMaxWidth(), main = true, key = true)
            }
        }
        Conn.Wait -> WaitCard(stringResource(R.string.ui_conn_waiting)) {
            work?.cancel()
            phase = Conn.Form
        }
        is Conn.Fail -> ConnFailed(stringResource(now.why), { phase = Conn.Form }) { c.back() }
        Conn.Renewed -> Renewed(c)
        is Conn.Done -> ConnDone(stringResource(R.string.ui_conn_done_sub, name)) { folder -> c.chooseRemote(kind, now.remote, now.location, folder) }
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
            Field(stringResource(R.string.ui_f_url), state, "https://nas.example.org/dav", KeyboardType.Uri)
        }
        Slot.Share -> if (bucket) Field(stringResource(R.string.ui_f_bucket), state, "my-bucket") else Field(stringResource(R.string.ui_f_share), state, "backup")
        Slot.Dir -> Field(stringResource(R.string.ui_card_folder), state, "/backup")
        Slot.User -> Field(stringResource(if (bucket) R.string.ui_f_access else R.string.ui_f_user), state)
        Slot.Password -> SecretField(stringResource(if (bucket) R.string.ui_f_secret else R.string.ui_f_password), state)
    }
}

@Composable
private fun ConnFailed(hint: String, onRetry: () -> Unit, onBack: () -> Unit) =
    GlimEmptyState(stringResource(R.string.ui_failed_title), art = GlimPictures.statusFail, hint = hint) {
        Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space4)) {
            Btn(stringResource(R.string.ui_try_again), GlimGlyphs.retry, onRetry, Modifier.fillMaxWidth(), main = true, key = true)
            Btn(stringResource(R.string.ui_back), GlimGlyphs.back, onBack, Modifier.fillMaxWidth(), key = true)
        }
    }

@Composable
private fun ConnDone(hint: String, start: String = FOLDER, onSave: (folder: String) -> Unit) {
    val folder = rememberTextFieldState(start)
    GlimEmptyState(stringResource(R.string.ui_connected), art = GlimPictures.statusOk, hint = hint) {
        Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space8)) {
            Field(stringResource(R.string.ui_card_folder), folder)
            Btn(stringResource(R.string.ui_save), GlimGlyphs.save, { onSave(folder.text.toString()) }, Modifier.fillMaxWidth(), main = true, key = true)
        }
    }
}

/** Keeps the backups on the receiver of a paired server, or signs the place [again] into it with the login the server hands out. */
@Composable
private fun ReceiverPage(c: AppController, host: HostState, again: Storage? = null) = SubPage(c, stringResource(R.string.ui_net_bv)) {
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
                if (again != null) GlimText(again.label)
                host.servers.forEach { server ->
                    ListRow(server.name, glyph = GlimGlyphs.server, onClick = {
                        phase = Conn.Wait
                        work = scope.launch {
                            val location = c.receiverLocation(server)
                            phase = when {
                                location == null -> Conn.Fail()
                                again == null -> Conn.Done(server.name, location)
                                else -> try {
                                    c.storage.renewReceiver(again, location)
                                    Conn.Renewed
                                } catch (e: EngineRefused) {
                                    if (e.code == EngineApi.OTHER_ACCOUNT) Conn.Fail(R.string.cloud_other_server) else Conn.Fail()
                                }
                            }
                        }
                    }) { ReachBadge(c.serverUi(server)) }
                }
            }
        }
        Conn.Wait -> WaitCard(stringResource(R.string.ui_conn_waiting)) {
            work?.cancel()
            phase = Conn.Form
        }
        is Conn.Fail -> ConnFailed(stringResource(now.why), { phase = Conn.Form }) { c.back() }
        Conn.Renewed -> Renewed(c)
        is Conn.Done -> ConnDone(stringResource(R.string.ui_conn_done_sub, now.remote)) { folder -> c.chooseRemote("bombvault", now.remote, now.location, folder) }
    }
}
