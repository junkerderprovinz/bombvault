// Command bombvault-imager is the root helper for whole-disk images on
// Linux. The desktop app copies it to /usr/local/lib/bombvault through
// pkexec once; systemd then starts it on its socket.
//
//	bombvault-imager serve --uid UID   answer the user UID on the socket
//	bombvault-imager setup ...         install units and policy (root)
//	bombvault-imager remove            undo setup and delete itself (root)
//	bombvault-imager version
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/imager"
)

// Set by the build.
var version = "0.0.0"

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = serve(os.Args[2:])
	case "setup":
		err = setup(os.Args[2:])
	case "remove":
		err = asRoot(func() error { return imager.Remove("", nil) })
	case "version":
		fmt.Println(version)
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "bombvault-imager:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: bombvault-imager serve --uid UID | setup --uid UID --restic PATH [--rclone PATH] | remove | version")
	os.Exit(2)
}

func asRoot(f func() error) error {
	if os.Geteuid() != 0 {
		return errors.New("this needs root")
	}
	return f()
}

func setup(args []string) error {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	uid := fs.Int("uid", -1, "the user the helper answers")
	restic := fs.String("restic", "", "the restic program to copy")
	rclone := fs.String("rclone", "", "the rclone program to copy")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return asRoot(func() error {
		return imager.Setup(imager.SetupOptions{UID: *uid, Restic: *restic, Rclone: *rclone})
	})
}

func serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	uid := fs.Int("uid", -1, "the user the helper answers")
	socket := fs.String("socket", "", "listen here instead of on the socket systemd hands over")
	loops := fs.Bool("loops", false, "list loop devices as disks, for tests on image files")
	noPolkit := fs.Bool("no-polkit", false, "skip the polkit check, for tests without a session")
	partclone := fs.String("partclone", "", "the folder with partclone.<fs>")
	workDir := fs.String("work", "/var/lib/"+imager.Unit, "where boot partition copies go")
	stateDir := fs.String("state", imager.StateDir, "where records and snapshot mounts go")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if os.Geteuid() != 0 {
		return errors.New("serve needs root")
	}
	if *uid <= 0 {
		return errors.New("serve needs --uid")
	}
	for _, d := range []string{*workDir, *stateDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	ln, err := listener(*socket, *uid)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	srv := &imager.Server{
		UID: *uid, Version: version, Polkit: !*noPolkit, Loops: *loops,
		Run: imager.Exec, Root: os.DirFS("/"),
		Restic: imager.Restic, Rclone: imager.Rclone, PartcloneDir: *partclone,
		WorkDir: *workDir, StateDir: *stateDir,
	}
	if *socket == "" {
		srv.Idle = 10 * time.Minute
	}
	return srv.Serve(ctx, ln)
}

// listener takes the socket systemd passes, or listens on path for tests,
// open to uid only.
func listener(path string, uid int) (*net.UnixListener, error) {
	if path == "" {
		if os.Getenv("LISTEN_PID") != strconv.Itoa(os.Getpid()) || os.Getenv("LISTEN_FDS") != "1" {
			return nil, errors.New("no socket from systemd; start the bombvault-imager.socket unit")
		}
		l, err := net.FileListener(os.NewFile(3, "socket"))
		if err != nil {
			return nil, err
		}
		ul, ok := l.(*net.UnixListener)
		if !ok {
			return nil, errors.New("systemd passed something other than a unix socket")
		}
		return ul, nil
	}
	_ = os.Remove(path)
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err := os.Chown(path, uid, -1); err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return nil, err
	}
	return ln, nil
}
