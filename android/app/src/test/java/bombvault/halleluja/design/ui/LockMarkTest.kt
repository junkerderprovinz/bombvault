package bombvault.halleluja.design.ui

import org.junit.Assert.assertEquals
import org.junit.Test
import java.io.File

/** The phone's lock screen shows the picture of the web's sign-in page, which has its own copy of these values. */
class LockMarkTest {
    private val web = File("../../web/src/lib/signInScene.ts").readText()
    private val logo = File("src/main/res/raw/logo.svg").readText()
    private val sheet = Regex(""" data-sheet="(\d)"""")

    private fun list(name: String) = Regex("""$name[:=] ?\[([^]]*)]""").find(web)!!.groupValues[1].split(", ").map { it.trim('"') }

    @Test
    fun theLogoIsTheWebsWithItsSheets() {
        assertEquals(File("../../web/public/logo.svg").readText(), logo.replace(sheet, ""))
        assertEquals(list("SHEETS "), sheet.findAll(logo).map { it.groupValues[1] }.toList())
    }

    @Test
    fun theColoursAndTheMiddleAreTheWebs() {
        assertEquals(list("colours"), LOGO_COLOURS)
        assertEquals(list("middle").map(String::toFloat), LOGO_MIDDLE.toList())
    }
}
