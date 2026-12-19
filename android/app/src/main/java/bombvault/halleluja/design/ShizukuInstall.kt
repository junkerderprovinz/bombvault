package bombvault.halleluja.design

import java.io.File

private const val PM = "/system/bin/pm"
private val SESSION = Regex("""\[(\d+)]""")

/**
 * Installs the APKs of a request as one session, so split APKs belong
 * together. The shell user cannot read this app's folder, so each file goes in
 * through the command's input.
 */
internal fun installThroughShell(shell: Shell, request: InstallRequest): Boolean {
    val created = shell.run(listOf(PM, "install-create", "-r", "-d"), null)
    val session = SESSION.find(created.output)?.groupValues?.get(1)
    if (created.code != 0 || session == null) return false
    for (apk in request.files) {
        val wrote = shell.run(listOf(PM, "install-write", "-S", apk.length().toString(), session, apk.name, "-"), apk)
        if (wrote.code != 0) {
            shell.run(listOf(PM, "install-abandon", session), null)
            return false
        }
    }
    val done = shell.run(listOf(PM, "install-commit", session), null)
    return done.code == 0 && done.output.startsWith("Success")
}

/** Grants each permission the app declares and returns how many the system accepted. */
internal fun grantThroughShell(shell: Shell, packageName: String, grants: List<String>): Int =
    grants.count { shell.run(listOf(PM, "grant", packageName, it), null).let { r -> r.code == 0 && r.output.isEmpty() } }
