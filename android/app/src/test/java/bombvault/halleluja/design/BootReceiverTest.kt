package bombvault.halleluja.design

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class BootReceiverTest {
    @Test
    fun engineComesBackAfterARebootAndAnUpdate() {
        assertTrue(bringsEngineBack("android.intent.action.BOOT_COMPLETED"))
        assertTrue(bringsEngineBack("android.intent.action.MY_PACKAGE_REPLACED"))
        assertFalse(bringsEngineBack("android.intent.action.PACKAGE_REPLACED"))
        assertFalse(bringsEngineBack(null))
    }

    @Test
    fun manifestDeliversTheUpdateToTheReceiver() {
        val manifest = File("src/main/AndroidManifest.xml").readText()
        assertTrue("android:name=\"android.intent.action.MY_PACKAGE_REPLACED\"" in manifest)
    }

    @Test
    fun openingTheAppStartsAnEngineThePersonLeftOn() {
        assertTrue(needsStart(wanted = true, supported = true, state = EngineState.Off))
        assertTrue(needsStart(wanted = true, supported = true, state = EngineState.Failed))
        assertFalse(needsStart(wanted = true, supported = true, state = EngineState.Running))
        assertFalse(needsStart(wanted = true, supported = true, state = EngineState.Starting))
        assertFalse(needsStart(wanted = false, supported = true, state = EngineState.Off))
        assertFalse(needsStart(wanted = true, supported = false, state = EngineState.Off))
    }
}
