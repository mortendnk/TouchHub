package migrate

import (
	"strings"
	"testing"
)

func TestWindowsPlanFromProbe(t *testing.T) {
	p, err := windowsPlanFromProbe("E", "2|USB|False|False|SanDisk Cruzer|14.9")
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"select disk 2", "clean", "active", "format fs=fat32 quick", "assign letter=E"} {
		if !strings.Contains(p.Script, want) {
			t.Errorf("script lacks %q:\n%s", want, p.Script)
		}
	}

	if !strings.Contains(p.DiskDesc, "SanDisk") {
		t.Errorf("desc = %q", p.DiskDesc)
	}

	for _, probe := range []string{
		"0|NVMe|True|True|Samsung SSD|931.5",
		"1|SATA|False|False|Data disk|1863",
		"3|USB|False|True|Boot stick|7.5",
		"garbage",
	} {
		if _, err := windowsPlanFromProbe("E", probe); err == nil {
			t.Errorf("probe %q must be refused", probe)
		}
	}
}

func TestLinuxPlan(t *testing.T) {
	p := linuxPlan("/dev/sdb", "fat32", "desc")
	if p.Steps[3][0] != "mkfs.vfat" || p.Steps[3][len(p.Steps[3])-1] != "/dev/sdb1" {
		t.Errorf("steps = %v", p.Steps)
	}

	e := linuxPlan("/dev/mmcblk0", "ext2", "desc")
	if e.Steps[3][0] != "mkfs.ext2" || e.Steps[3][len(e.Steps[3])-1] != "/dev/mmcblk0p1" || e.Steps[1][2] != "<script:83>" {
		t.Errorf("ext2 steps = %v", e.Steps)
	}

	if _, err := planLinux("/dev/sda1", "fat32"); err == nil {
		t.Error("partition instead of disk must be refused")
	}
}
