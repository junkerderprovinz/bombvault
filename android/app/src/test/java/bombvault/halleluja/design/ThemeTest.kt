package bombvault.halleluja.design

import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class ThemeTest {
    // Up to Android 14 the system's own theme paints both bars in an opaque colour over the app.
    @Test
    fun theGroundShowsThroughBothBars() {
        for (folder in listOf("values", "values-night")) {
            val theme = File("src/main/res/$folder/themes.xml").readText()
            for (bar in listOf("statusBarColor", "navigationBarColor")) {
                assertTrue("$folder $bar", "<item name=\"android:$bar\">@android:color/transparent</item>" in theme)
            }
        }
    }
}
