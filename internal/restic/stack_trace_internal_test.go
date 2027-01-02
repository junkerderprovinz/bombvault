package restic

import "testing"

// restic prints an error it did not expect with the stack it came from.
func TestTheReasonIsTheErrorAheadOfItsStack(t *testing.T) {
	const full = "write /disk/r/data/0d/0d8c-tmp-1308245900: no space left on device"
	const stack = `
github.com/restic/restic/internal/backend/local.(*Local).Save
	github.com/restic/restic/internal/backend/local/local.go:162
github.com/cenkalti/backoff/v4.doRetryNotify[...]
	github.com/cenkalti/backoff/v4@v4.3.0/retry.go:88
runtime.goexit
	runtime/asm_amd64.s:1264
`
	const escaped = `\ngithub.com/restic/restic/internal/backend/local.(*Local).Save\n\tgithub.com/restic/restic/internal/backend/local/local.go:162\nruntime.goexit\n\truntime/asm_amd64.s:1264`
	want := lastReason(full)
	for name, stderr := range map[string]string{
		"plain": "Save(<data/0d8c4fc43a>) failed: " + full + "\n" + full + stack,
		"json":  `{"message_type":"exit_error","code":1,"message":"` + full + escaped + `"}`,
	} {
		if got := lastReason(stderr); got != want {
			t.Errorf("%s: lastReason = %q, want %q", name, got, want)
		}
	}
}
