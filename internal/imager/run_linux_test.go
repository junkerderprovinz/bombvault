package imager

import (
	"bytes"
	"context"
	"log"
	"os"
	"strings"
	"testing"
	"time"
)

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &buf
}

func TestExecReturnsOnceTheToolExitsWhileAChildHoldsThePipe(t *testing.T) {
	start := time.Now()
	out, err := Exec(context.Background(), "sh", "-c", "sleep 30 & echo done")
	if err != nil || strings.TrimSpace(string(out)) != "done" {
		t.Fatalf("out = %q, err = %v", out, err)
	}
	if d := time.Since(start); d > 15*time.Second {
		t.Fatalf("took %s, the background child held Exec up", d)
	}
}

func TestExecLogsTheCommandAndHowItEnded(t *testing.T) {
	buf := captureLog(t)
	if _, err := Exec(context.Background(), "sh", "-c", "exit 3"); err == nil {
		t.Fatal("want the failure")
	}
	got := buf.String()
	if !strings.Contains(got, "imager: run sh -c exit 3") || !strings.Contains(got, "imager: exit 3 sh") {
		t.Fatalf("log = %q", got)
	}
}

func TestRedactHidesCredentialsInARepositoryURL(t *testing.T) {
	got := redact([]string{"backup", "--repo=rest:https://user:s3cret@host:8000/repo", "--tag=x"})
	if strings.Contains(got, "s3cret") || !strings.Contains(got, "rest:https://***@host:8000/repo") {
		t.Fatalf("got %q", got)
	}
}
