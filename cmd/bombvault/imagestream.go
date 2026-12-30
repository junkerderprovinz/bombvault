package main

import (
	"bufio"
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/dockercli"
)

// imageStreamLimit ends a save the daemon never finishes.
const imageStreamLimit = 6 * time.Hour

var imageIDRe = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// imageStreamDeps is what the helper reaches outside itself for.
type imageStreamDeps struct {
	save    func(ctx context.Context, id string) (io.ReadCloser, error)
	exit    func(int)
	signals func(cancel context.CancelFunc) (stop func())
}

func defaultImageStreamDeps() imageStreamDeps {
	return imageStreamDeps{
		save: func(ctx context.Context, id string) (io.ReadCloser, error) {
			dc, err := dockercli.New()
			if err != nil {
				return nil, err
			}
			return dc.ImageSave(ctx, id)
		},
		exit:    os.Exit,
		signals: notifyHelperSignals,
	}
}

// runImageStream writes one image to stdout as docker save does. restic runs
// it as the command of a `backup --stdin-from-command`, and an exit code other
// than 0 keeps restic from making a snapshot of half an image.
func runImageStream(ctx context.Context, args []string, stdout, stderr io.Writer, deps imageStreamDeps) int {
	id, err := parseImageStreamFlags(args)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 2
	}
	ctx, cancel := context.WithTimeout(ctx, imageStreamLimit)
	defer cancel()
	stop := deps.signals(cancel)
	defer stop()

	watched := &stallWatch{w: stdout}
	done := make(chan struct{})
	defer close(done)
	go watchWrites(done, watched, dbdumpWriteStall, func() {
		_, _ = fmt.Fprintln(stderr, "nobody reads the image any more")
		deps.exit(1)
	})

	err = streamImage(ctx, id, watched, deps.save)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
	}
	// restic can drop what the command says on stderr once stdout has ended.
	if c, ok := stdout.(io.Closer); ok {
		_ = c.Close()
	}
	if err != nil {
		return 1
	}
	return 0
}

func parseImageStreamFlags(args []string) (string, error) {
	fs := flag.NewFlagSet("image-stream", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	id := fs.String("image", "", "id of the image")
	if err := fs.Parse(args); err != nil {
		return "", err
	}
	if fs.NArg() > 0 {
		return "", fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if !imageIDRe.MatchString(*id) {
		return "", fmt.Errorf("%q is not an image id", *id)
	}
	return *id, nil
}

// streamImage copies the archive of the image to w. An error while saving
// reaches the client as text at the end of the archive, under the status of a
// save that worked, so the end of the archive tells whether it is whole.
func streamImage(ctx context.Context, id string, w io.Writer, save func(context.Context, string) (io.ReadCloser, error)) error {
	archive, err := save(ctx, id)
	if err != nil {
		return err
	}
	defer func() { _ = archive.Close() }()
	out := bufio.NewWriterSize(w, dbdumpStdoutBuffer)
	end := &tarEnd{}
	if _, err := io.Copy(io.MultiWriter(out, end), archive); err != nil {
		return err
	}
	if err := out.Flush(); err != nil {
		return err
	}
	if !end.whole() {
		return fmt.Errorf("the image archive is not whole, it ends in %q", bytes.TrimLeft(end.last, "\x00"))
	}
	return nil
}

// tarEndSize is the two empty blocks every finished tar archive ends in.
const tarEndSize = 1024

// tarEnd remembers the end of the archive written to it.
type tarEnd struct{ last []byte }

func (t *tarEnd) Write(p []byte) (int, error) {
	if len(p) >= tarEndSize {
		t.last = append(t.last[:0], p[len(p)-tarEndSize:]...)
		return len(p), nil
	}
	t.last = append(t.last, p...)
	t.last = t.last[max(0, len(t.last)-tarEndSize):]
	return len(p), nil
}

func (t *tarEnd) whole() bool {
	return len(t.last) == tarEndSize && len(bytes.Trim(t.last, "\x00")) == 0
}
