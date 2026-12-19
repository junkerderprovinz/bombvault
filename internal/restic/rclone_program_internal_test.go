package restic

import (
	"context"
	"slices"
	"testing"
)

func TestResticIsToldWhereRcloneIs(t *testing.T) {
	r := Restic{Bin: "/lib/librestic.so", Rclone: "/lib/librclone.so"}
	_, cmd, done := r.command(context.Background(), Mode{}, "-r", "rclone:box:bv", "snapshots")
	defer done()
	want := []string{"/lib/librestic.so", "--option=rclone.program=/lib/librclone.so", "-r", "rclone:box:bv", "snapshots"}
	if !slices.Equal(cmd.Args, want) {
		t.Fatalf("argv = %v, want %v", cmd.Args, want)
	}
}

func TestResticWithoutAnRclonePathKeepsItsArguments(t *testing.T) {
	_, cmd, done := Restic{}.command(context.Background(), Mode{}, "-r", "/repo", "snapshots")
	defer done()
	if want := []string{"-r", "/repo", "snapshots"}; !slices.Equal(cmd.Args[1:], want) {
		t.Fatalf("arguments = %v, want %v", cmd.Args[1:], want)
	}
}
