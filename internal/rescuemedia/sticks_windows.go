package rescuemedia

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"

	"github.com/junkerderprovinz/bombvault/internal/nowindow"
)

// listScript lists the USB disks Windows does not start from, with the drive
// letters of their partitions.
const listScript = `$d = @(Get-Disk | Where-Object { $_.BusType -eq 'USB' -and -not $_.IsBoot -and -not $_.IsSystem } | ForEach-Object {
  $l = @(Get-Partition -DiskNumber $_.Number -ErrorAction SilentlyContinue | Where-Object DriveLetter | ForEach-Object { "$($_.DriveLetter):" })
  [pscustomobject]@{ Number = $_.Number; Model = $_.FriendlyName; Size = $_.Size; Serial = "$($_.SerialNumber)".Trim(); Letters = $l }
})
ConvertTo-Json -InputObject $d -Compress -Depth 3`

type usbDisk struct {
	Number  int
	Model   string
	Size    int64
	Serial  string
	Letters []string
}

func usbDisks(ctx context.Context) ([]usbDisk, error) {
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", listScript) //nolint:gosec // G702: the script is a constant
	nowindow.Hide(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("list the USB sticks: %w", err)
	}
	var disks []usbDisk
	if err := json.Unmarshal(out, &disks); err != nil {
		return nil, fmt.Errorf("list the USB sticks: %w", err)
	}
	return disks, nil
}

// versionFile names the rescue version in the root of the stick's boot
// partition, the only one Windows gives a drive letter.
const versionFile = "bombvault-rescue-version.txt"

// Sticks lists the USB sticks plugged in.
func Sticks(ctx context.Context) ([]Stick, error) {
	disks, err := usbDisks(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Stick, 0, len(disks))
	for _, d := range disks {
		s := Stick{ID: stickID(d), Model: d.Model, Bytes: d.Size, Where: strings.Join(d.Letters, " ")}
		for _, l := range d.Letters {
			if raw, err := os.ReadFile(l + `\` + versionFile); err == nil { //nolint:gosec // G304: the root of a USB stick
				s.Version = strings.TrimSpace(string(raw))
			}
		}
		out = append(out, s)
	}
	return out, nil
}

func stickID(d usbDisk) string { return strconv.Itoa(d.Number) + ":" + d.Serial }

// WriteCommand is the command of the app that writes a stick. It runs
// elevated, since only an administrator may write a whole disk.
const WriteCommand = "write-stick"

// Elevated puts iso onto s through a copy of the program started as
// administrator, which Windows asks the person to allow first. exe is the
// program and dir a folder for the copy to report through.
func Elevated(exe, dir string) func(context.Context, string, Stick, Settings, func(string, float64)) error {
	return func(ctx context.Context, iso string, s Stick, settings Settings, report func(string, float64)) error {
		status := filepath.Join(dir, "write-stick.json")
		_ = os.Remove(status)
		args := syscall.EscapeArg(WriteCommand) + " " + strings.Join([]string{
			"-iso", syscall.EscapeArg(iso), "-stick", syscall.EscapeArg(s.ID), "-status", syscall.EscapeArg(status),
			"-keyboard", syscall.EscapeArg(settings.Keyboard),
		}, " ")
		verb, _ := windows.UTF16PtrFromString("runas")
		file, _ := windows.UTF16PtrFromString(exe)
		params, _ := windows.UTF16PtrFromString(args)
		if err := windows.ShellExecute(0, verb, file, params, nil, windows.SW_HIDE); err != nil {
			if errors.Is(err, windows.ERROR_CANCELLED) {
				return errors.New("writing the stick needs your permission, and Windows did not get it")
			}
			return err
		}
		started := time.Now()
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(500 * time.Millisecond):
			}
			raw, err := os.ReadFile(status) //nolint:gosec // G304: the app's own folder
			if err != nil {
				if time.Since(started) > time.Minute {
					return errors.New("the writing did not start")
				}
				continue
			}
			var j Job
			if json.Unmarshal(raw, &j) != nil {
				continue
			}
			switch j.Phase {
			case "done":
				return nil
			case "failed":
				return errors.New(j.Error)
			}
			report(j.Phase, j.Done)
		}
	}
}

// Windows' control codes for taking a volume away from the system and for
// reading a disk's partition table again.
const (
	fsctlLockVolume           = 0x00090018
	fsctlDismountVolume       = 0x00090020
	ioctlDiskUpdateProperties = 0x00070140
)

// RunWriteCommand writes the stick args name, reporting through the status
// file they name, and returns the exit code.
func RunWriteCommand(args []string) int {
	fs := flag.NewFlagSet(WriteCommand, flag.ContinueOnError)
	iso := fs.String("iso", "", "")
	id := fs.String("stick", "", "")
	status := fs.String("status", "", "")
	keyboard := fs.String("keyboard", "", "")
	if fs.Parse(args) != nil || *iso == "" || *id == "" || *status == "" {
		return 2
	}
	tell := func(j Job) {
		raw, _ := json.Marshal(j)
		tmp := *status + ".tmp"
		if os.WriteFile(tmp, raw, 0o600) == nil {
			_ = os.Rename(tmp, *status)
		}
	}
	err := writeStick(*iso, *id, Settings{Keyboard: *keyboard}, func(phase string, done float64) { tell(Job{Phase: phase, Done: done}) })
	if err != nil {
		tell(Job{Phase: "failed", Error: err.Error()})
		return 1
	}
	tell(Job{Phase: "done", Done: 1})
	return 0
}

func writeStick(iso, id string, settings Settings, report func(string, float64)) error {
	disks, err := usbDisks(context.Background())
	if err != nil {
		return err
	}
	var disk *usbDisk
	for i := range disks {
		if stickID(disks[i]) == id {
			disk = &disks[i]
		}
	}
	if disk == nil {
		return ErrNoStick
	}
	// Windows refuses a write into a volume it still has mounted. The locks
	// hold until the handles close after the write.
	for _, l := range disk.Letters {
		h, err := openDevice(`\\.\` + l)
		if err != nil {
			return err
		}
		defer windows.CloseHandle(h) //nolint:errcheck // closing lets go of the lock
		var n uint32
		if err := windows.DeviceIoControl(h, fsctlLockVolume, nil, 0, nil, 0, &n, nil); err != nil {
			return fmt.Errorf("%s is in use, so close what has it open: %w", l, err)
		}
		if err := windows.DeviceIoControl(h, fsctlDismountVolume, nil, 0, nil, 0, &n, nil); err != nil {
			return fmt.Errorf("take %s away from Windows: %w", l, err)
		}
	}
	h, err := openDevice(`\\.\PhysicalDrive` + strconv.Itoa(disk.Number))
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(h), `\\.\PhysicalDrive`+strconv.Itoa(disk.Number))
	defer f.Close() //nolint:errcheck // the write is flushed by Copy
	if err := Copy(context.Background(), iso, f, settings.Block(), report); err != nil {
		return err
	}
	var n uint32
	_ = windows.DeviceIoControl(h, ioctlDiskUpdateProperties, nil, 0, nil, 0, &n, nil)
	return nil
}

func openDevice(path string) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	return windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
}
