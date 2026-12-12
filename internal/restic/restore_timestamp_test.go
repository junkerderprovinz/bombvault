package restic

import "testing"

// Windows refuses the timestamp of a restored folder that carries the
// read-only attribute, as C:\Users does, while every file inside came back.
func TestAWindowsTimestampRefusalIsMetadataOnly(t *testing.T) {
	const stderr = `{"message_type":"error","error":{"message":"failed to restore timestamp of \"C:\\\\Users\\\\bv\\\\BombVault\\\\Restored\\\\bombvault-probe-1\\\\C\\\\Users\": Access is denied."},"during":"restore","item":"\\C\\Users"}
{"message_type":"exit_error","code":1,"message":"Fatal: There were 1 errors"}`
	if !isMetadataOnlyRestoreFailure(stderr) {
		t.Fatal("a refused timestamp on Windows must classify as metadata-only")
	}
}

func TestAFileWindowsCouldNotWriteIsNotMetadataOnly(t *testing.T) {
	const stderr = `{"message_type":"error","error":{"message":"open C:\\Restored\\a.txt: Access is denied."},"during":"restore","item":"\\a.txt"}
{"message_type":"exit_error","code":1,"message":"Fatal: There were 1 errors"}`
	if isMetadataOnlyRestoreFailure(stderr) {
		t.Fatal("a file that could not be written must not classify as metadata-only")
	}
}
