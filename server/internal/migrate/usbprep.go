package migrate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

// USBPlan is the list of commands that turn a stick into a remote_services
// stick: one partition (MBR, boot flag), FAT32 (or EXT2), and an empty file
// named remote_services in the root. Planning never touches the disk.
type USBPlan struct {
	OS       string     `json:"os"`
	Target   string     `json:"target"` // drive letter (Windows) or block device (Linux)
	DiskDesc string     `json:"disk"`   // human readable description shown before confirmation
	FS       string     `json:"fs"`     // fat32 | ext2
	Steps    [][]string `json:"steps"`  // commands to run in order
	Script   string     `json:"script"` // diskpart script (Windows)
	Mount    string     `json:"mount"`  // where remote_services is created
}

var (
	winDrive   = regexp.MustCompile(`^[A-Za-z]:?$`)
	linuxBlock = regexp.MustCompile(`^/dev/(sd[a-z]+|mmcblk[0-9]+|vd[a-z]+)$`)
)

// PlanUSB validates the target and builds the plan.
func PlanUSB(ctx context.Context, target string, ext2 bool) (*USBPlan, error) {
	fs := "fat32"
	if ext2 {
		fs = "ext2"
	}

	switch runtime.GOOS {
	case "windows":
		if ext2 {
			return nil, errors.New("--ext2 is only supported on Linux (Windows cannot format EXT2)")
		}

		return planWindows(ctx, target)
	case "linux":
		return planLinux(target, fs)
	}

	return nil, fmt.Errorf("USB preparation is not supported on %s", runtime.GOOS)
}

func planWindows(ctx context.Context, target string) (*USBPlan, error) {
	if !winDrive.MatchString(target) {
		return nil, errors.New("give the drive letter of the stick, for example E")
	}

	letter := strings.ToUpper(target[:1])
	if letter == "C" {
		return nil, errors.New("refusing to touch drive C")
	}

	// Resolve the disk behind the letter and make sure it is a USB disk
	// that is neither the system nor the boot disk.
	ps := fmt.Sprintf(`$d = Get-Partition -DriveLetter %s | Get-Disk; "$($d.Number)|$($d.BusType)|$($d.IsSystem)|$($d.IsBoot)|$($d.FriendlyName)|$([math]::Round($d.Size/1GB,1))"`, letter)

	out, err := exec.CommandContext(ctx, "powershell", "-NoProfile", "-Command", ps).Output()
	if err != nil {
		return nil, fmt.Errorf("cannot resolve disk for %s: %w", letter, err)
	}

	return windowsPlanFromProbe(letter, strings.TrimSpace(string(out)))
}

// windowsPlanFromProbe is split out for tests.
func windowsPlanFromProbe(letter, probe string) (*USBPlan, error) {
	parts := strings.Split(probe, "|")
	if len(parts) != 6 {
		return nil, fmt.Errorf("unexpected disk probe output %q", probe)
	}

	num, err := strconv.Atoi(parts[0])
	if err != nil {
		return nil, fmt.Errorf("bad disk number %q", parts[0])
	}

	if !strings.EqualFold(parts[1], "USB") {
		return nil, fmt.Errorf("drive %s: is on a %s disk, not USB; refusing", letter, parts[1])
	}

	if strings.EqualFold(parts[2], "True") || strings.EqualFold(parts[3], "True") {
		return nil, fmt.Errorf("drive %s: is on the system or boot disk; refusing", letter)
	}

	script := fmt.Sprintf("select disk %d\nclean\ncreate partition primary\nactive\nformat fs=fat32 quick label=TOUCHHUB\nassign letter=%s\nexit\n", num, letter)

	return &USBPlan{
		OS: "windows", Target: letter + ":", FS: "fat32", Script: script, Mount: letter + `:\`,
		DiskDesc: fmt.Sprintf("disk %d: %s, %s GB (USB)", num, parts[4], parts[5]),
		Steps:    [][]string{{"diskpart", "/s", "<script>"}},
	}, nil
}

func planLinux(target, fs string) (*USBPlan, error) {
	if !linuxBlock.MatchString(target) {
		return nil, fmt.Errorf("give the whole block device, e.g. /dev/sdb")
	}

	name := filepath.Base(target)

	removable, _ := os.ReadFile("/sys/block/" + name + "/removable")
	if strings.TrimSpace(string(removable)) != "1" {
		return nil, fmt.Errorf("%s is not a removable device; refusing", target)
	}

	mounts, _ := os.ReadFile("/proc/mounts")
	if strings.Contains(string(mounts), target) {
		return nil, fmt.Errorf("%s (or a partition of it) is mounted; unmount it first", target)
	}

	model, _ := os.ReadFile("/sys/block/" + name + "/device/model")
	size, _ := os.ReadFile("/sys/block/" + name + "/size")
	sectors, _ := strconv.ParseInt(strings.TrimSpace(string(size)), 10, 64)

	return linuxPlan(target, fs, fmt.Sprintf("%s: %s, %.1f GB (removable)", target, strings.TrimSpace(string(model)), float64(sectors)*512/1e9)), nil
}

func linuxPlan(target, fs, desc string) *USBPlan {
	part := target + "1"
	if strings.Contains(target, "mmcblk") {
		part = target + "p1"
	}

	typ, mkfs := "c", []string{"mkfs.vfat", "-F", "32", "-n", "TOUCHHUB", part}
	if fs == "ext2" {
		typ, mkfs = "83", []string{"mkfs.ext2", "-F", "-L", "TOUCHHUB", part}
	}

	mnt := "/tmp/touchhub-usb"

	return &USBPlan{
		OS: "linux", Target: target, FS: fs, DiskDesc: desc, Mount: mnt,
		Script: "label: dos\n,,%s,*\n",
		Steps: [][]string{
			{"wipefs", "-a", target},
			{"sfdisk", target, "<script:" + typ + ">"},
			{"partprobe", target},
			mkfs,
			{"mkdir", "-p", mnt},
			{"mount", part, mnt},
			{"touch", mnt + "/remote_services"},
			{"sync"},
			{"umount", mnt},
		},
	}
}

// Execute runs the plan. Callers must have shown DiskDesc and obtained an
// explicit confirmation first.
func (p *USBPlan) Execute(ctx context.Context) error {
	switch p.OS {
	case "windows":
		f, err := os.CreateTemp("", "touchhub-diskpart-*.txt")
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())

		if _, err := f.WriteString(p.Script); err != nil {
			return err
		}

		_ = f.Close()

		if out, err := exec.CommandContext(ctx, "diskpart", "/s", f.Name()).CombinedOutput(); err != nil {
			return fmt.Errorf("diskpart: %w\n%s", err, out)
		}

		return os.WriteFile(filepath.Join(p.Mount, "remote_services"), nil, 0o644) //nolint:gosec // must be readable by the speaker

	case "linux":
		for _, step := range p.Steps {
			cmd := exec.CommandContext(ctx, step[0], step[1:]...) //nolint:gosec // fixed command list
			if len(step) == 3 && strings.HasPrefix(step[2], "<script:") {
				typ := strings.TrimSuffix(strings.TrimPrefix(step[2], "<script:"), ">")
				cmd = exec.CommandContext(ctx, step[0], step[1])
				cmd.Stdin = strings.NewReader(fmt.Sprintf(p.Script, typ))
			}

			if out, err := cmd.CombinedOutput(); err != nil {
				return fmt.Errorf("%s: %w\n%s", strings.Join(step, " "), err, out)
			}
		}

		return nil
	}

	return fmt.Errorf("unsupported OS %s", p.OS)
}
