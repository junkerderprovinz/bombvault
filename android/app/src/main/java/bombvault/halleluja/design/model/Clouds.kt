package bombvault.halleluja.design.model

import androidx.annotation.StringRes
import bombvault.halleluja.design.R
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.engine.Question
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

/** What a field takes, for its keyboard and for whether it hides what is typed. A [Key] is pasted, so spaces around it go. */
enum class FieldKind { Text, Email, Address, Number, Password, Key }

/**
 * One field of the form a service is connected with. [option] is the setting
 * rclone has for it. [hint] says where a person gets the value, with the name
 * of the service as its argument.
 */
data class CloudField(
    val option: String,
    @StringRes val label: Int,
    val kind: FieldKind = FieldKind.Text,
    @StringRes val hint: Int? = null,
    val optional: Boolean = false,
) {
    val secret: Boolean get() = kind == FieldKind.Password || kind == FieldKind.Key
}

/**
 * How a service is connected. One without [fields] signs in on its own page in
 * the browser, which is [SignInModel]. [keyPage] is where the key, token or app
 * password of the form is made, and [note] what to know before, with the name
 * of the service as its argument.
 */
data class CloudService(
    val id: String,
    val fields: List<CloudField> = emptyList(),
    val keyPage: String? = null,
    @StringRes val note: Int? = null,
) {
    val inBrowser: Boolean get() = fields.isEmpty()

    /** The fields that sign into a place again, which keeps its address and account. */
    val renewing: List<CloudField> get() = fields.filter { it.secret || it.kind == FieldKind.Number }

    /** Whether [values], by their options, hold all the form needs. */
    fun ready(values: Map<String, String>): Boolean = fields.all { it.optional || !values[it.option].isNullOrBlank() }

    /** Whether [values] hold enough to sign in again, where a secret left out stays as it was. */
    fun readyToRenew(values: Map<String, String>): Boolean = fields.any { it.secret && !values[it.option].isNullOrBlank() }
}

object Clouds {
    private fun email(option: String) = CloudField(option, R.string.ui_f_email, FieldKind.Email)
    private fun password(option: String) = CloudField(option, R.string.ui_f_password, FieldKind.Password)
    private fun appPassword(option: String, @StringRes hint: Int = R.string.cloud_hint_app_password) =
        CloudField(option, R.string.ui_f_app_password, FieldKind.Password, hint)
    private fun user(option: String = "user") = CloudField(option, R.string.ui_f_user)
    private fun key(option: String = "api_key", @StringRes hint: Int = R.string.cloud_hint_copy) = CloudField(option, R.string.cloud_key, FieldKind.Key, hint)
    private fun token(option: String, @StringRes hint: Int = R.string.cloud_hint_copy) = CloudField(option, R.string.cloud_token, FieldKind.Key, hint)
    private fun address(option: String = "url") = CloudField(option, R.string.ui_f_url, FieldKind.Address)
    private val account = CloudField("account", R.string.cloud_account)
    private fun accessKey(option: String, @StringRes label: Int = R.string.ui_f_access) = CloudField(option, label, FieldKind.Key, R.string.cloud_hint_copy)
    private val code = CloudField("2fa", R.string.cloud_code, FieldKind.Number, R.string.cloud_hint_code, optional = true)

    private fun browser(id: String) = CloudService(id)
    private fun form(id: String, vararg fields: CloudField, keyPage: String? = null, @StringRes note: Int? = null) =
        CloudService(id, fields.toList(), keyPage, note)

    private fun ownCloud(id: String) = form(id, address(), user(), appPassword("pass", R.string.cloud_hint_make))

    val all: List<CloudService> = listOf(
        browser("gdrive"),
        browser("onedrive"),
        browser("dropbox"),
        browser("pcloud"),
        browser("box"),
        browser("yandex"),
        browser("zoho"),
        browser("hidrive"),
        browser("sharefile"),
        browser("putio"),
        browser("huaweidrive"),
        browser("kdrive"),
        browser("premiumize"),
        ownCloud("nextcloud"),
        ownCloud("owncloud"),
        ownCloud("opencloud"),
        ownCloud("oxicloud"),
        form("seafile", address(), user(), password("pass")),
        form("internxt", email("email"), password("pass")),
        form("mega", email("user"), password("pass"), code),
        form("protondrive", email("username"), password("password"), code),
        form("icloud", email("apple_id"), password("password"), note = R.string.cloud_note_icloud),
        form("koofr", email("user"), appPassword("password"), keyPage = "https://app.koofr.net/app/admin/preferences/password"),
        form("mailru", email("user"), appPassword("pass")),
        form("opendrive", user("username"), password("password")),
        form("pikpak", user(), password("pass")),
        form("sugarsync", email("username"), password("password")),
        form("jottacloud", token("token", R.string.cloud_hint_login_token), keyPage = "https://www.jottacloud.com/web/secure"),
        form("fichier", key(), keyPage = "https://1fichier.com/console/params.pl"),
        form(
            "dosya",
            key(),
            CloudField("workspace_id", R.string.cloud_workspace, hint = R.string.cloud_hint_workspace, optional = true),
            keyPage = "https://dosya.dev/",
        ),
        form("drime", token("access_token")),
        form("filefabric", address(), token("permanent_token")),
        form("filelu", key("key"), keyPage = "https://filelu.com/account/"),
        form(
            "filen",
            email("email"),
            password("password"),
            key(hint = R.string.cloud_hint_filen),
            keyPage = "https://github.com/FilenCloudDienste/filen-cli",
        ),
        form("filescom", CloudField("site", R.string.cloud_site, hint = R.string.cloud_hint_site), key()),
        form("gofile", token("access_token"), keyPage = "https://gofile.io/myProfile", note = R.string.cloud_note_paid),
        form("linkbox", email("email"), password("password"), token("token"), keyPage = "https://www.linkbox.to/admin/account"),
        form("pixeldrain", key(), keyPage = "https://pixeldrain.com/user/api_keys", note = R.string.cloud_note_paid),
        form("quatrix", address("host"), key()),
        form("shade", CloudField("drive_id", R.string.cloud_drive, hint = R.string.cloud_hint_copy), key(), keyPage = "https://app.shade.inc/"),
        form("ulozto", user("username"), password("password"), token("app_token", R.string.cloud_hint_ulozto)),
        form("azureblob", account, accessKey("key")),
        form("azurefiles", account, accessKey("key"), CloudField("share_name", R.string.ui_f_share)),
        form(
            "swift",
            CloudField("auth", R.string.cloud_auth, FieldKind.Address),
            user(),
            password("key"),
            CloudField("tenant", R.string.cloud_project, optional = true),
            CloudField("domain", R.string.cloud_domain, optional = true),
        ),
        form("sia", address("api_url"), CloudField("api_password", R.string.cloud_api_password, FieldKind.Password)),
        form("netstorage", CloudField("host", R.string.ui_f_host), CloudField("account", R.string.ui_f_user), accessKey("secret", R.string.ui_f_secret)),
    )

    private val byId = all.associateBy { it.id }

    fun of(id: String): CloudService? = byId[id]

    /** Why a service without a description cannot hold backups, or null where nothing speaks against it. */
    @StringRes
    fun reasonAgainst(id: String): Int? = if (id == "googlephotos") R.string.cloud_no_photos else null
}

/** The words for a [question] a service asks. One without choices is answered by typing. */
@StringRes
fun askText(service: String, question: Question): Int = when {
    question.name == "config_2fa_phone" -> R.string.cloud_ask_number
    question.choices.isNotEmpty() -> R.string.ui_signin_pick
    question.name == "drive_id" -> R.string.cloud_ask_drive
    service == "icloud" && question.name == "config_2fa" -> R.string.cloud_ask_icloud
    else -> R.string.cloud_ask_code
}

sealed interface CloudStep {
    data object Form : CloudStep
    data object Waiting : CloudStep

    /** [text] takes the name of the service as its argument. [refused] is set when the last answer was turned down. */
    data class Ask(val question: Question, @StringRes val text: Int, val refused: Boolean = false) : CloudStep

    /** [location] is what [StorageModel.saveFolder] takes. [account] is empty where the service does not name it. */
    data class Done(val location: String, val account: String) : CloudStep

    /** The place is signed into again, and its backups go on where they were. */
    data class Renewed(val account: String) : CloudStep

    /** The login works and does not open the backups of the place, which kept its old one. */
    data object OtherAccount : CloudStep
    data object Failed : CloudStep
}

/** Connects a service of [Clouds] that has a form. */
class CloudModel(private val api: EngineApi) {
    private val step = MutableStateFlow<CloudStep>(CloudStep.Form)
    val state: StateFlow<CloudStep> = step
    private var provider = ""
    private var service = ""
    private var login = emptyMap<String, String>()
    private var renewed = ""

    /** Connects [service] with what was typed, by the options of its fields. */
    suspend fun connect(service: CloudService, values: Map<String, String>) = begin(service, values, "")

    /** Signs into a [place] again with what was typed in the form of its service, and ends in [CloudStep.Renewed]. */
    suspend fun renew(place: Storage, values: Map<String, String>) {
        Clouds.of(place.kind)?.let { begin(it, values, place.repo) }
    }

    private suspend fun begin(service: CloudService, values: Map<String, String>, renewed: String) {
        this.renewed = renewed
        this.service = service.id
        provider = if (service.id == "oxicloud") "webdav" else service.id
        login = service.fields.filter { !values[it.option].isNullOrBlank() }.associate {
            val typed = values.getValue(it.option)
            it.option to if (it.kind == FieldKind.Password) typed else typed.trim()
        }
        send(emptyMap()) { CloudStep.Failed }
    }

    /** Answers [CloudStep.Ask] with what was typed or the value of the choice. */
    suspend fun answer(value: String) {
        val asked = step.value as? CloudStep.Ask ?: return
        send(mapOf(asked.question.name to value.trim())) { asked.copy(refused = true) }
    }

    fun reset() {
        step.value = CloudStep.Form
        login = emptyMap()
    }

    private suspend fun send(answer: Map<String, String>, refused: () -> CloudStep) {
        step.value = CloudStep.Waiting
        step.value = try {
            val got = api.connect(provider, login + answer, renew = renewed)
            val asked = got.question
            when {
                asked != null -> CloudStep.Ask(asked, askText(service, asked))
                renewed.isEmpty() -> CloudStep.Done(got.location, got.account)
                else -> CloudStep.Renewed(got.account)
            }
        } catch (e: EngineRefused) {
            if (e.code == EngineApi.OTHER_ACCOUNT) CloudStep.OtherAccount else refused()
        }
    }
}
