package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestParseTCC(t *testing.T) {
	out := "kTCCServiceCamera\x1fus.zoom.xos\x1f0\x1f2\x1f1700000000\n" +
		"kTCCServiceScreenCapture\x1f/Applications/Foo.app/Contents/MacOS/foo\x1f1\x1f2\x1f1700000001\n" +
		"kTCCServiceMicrophone\x1fcom.bad.app\x1f0\x1f0\x1f1700000002\n"
	ps := parseTCC(out)
	if len(ps) != 3 {
		t.Fatalf("want 3 got %d", len(ps))
	}
	if ps[0].Service != "Camera" || ps[0].Status != "allowed" || !ps[0].Risky {
		t.Errorf("camera wrong: %+v", ps[0])
	}
	if ps[1].App != "foo" || ps[1].Service != "Screen Recording" {
		t.Errorf("path client wrong: %+v", ps[1])
	}
	if ps[2].Status != "denied" {
		t.Errorf("denied wrong: %+v", ps[2])
	}
}

// Exercises the real sqlite3 path against a database built with TCC's schema.
func TestTCCRealSQLite(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 not installed")
	}
	db := filepath.Join(t.TempDir(), "TCC.db")
	sql := `create table access (service TEXT, client TEXT, client_type INTEGER, auth_value INTEGER, auth_reason INTEGER, last_modified INTEGER);
insert into access values ('kTCCServiceCamera','us.zoom.xos',0,2,2,1700000000);
insert into access values ('kTCCServiceSystemPolicyAllFiles','com.example.backup',0,2,2,1700000100);`
	if err := exec.Command("sqlite3", db, sql).Run(); err != nil {
		t.Fatal(err)
	}
	out, err := run(5e9, "sqlite3", "-readonly", "-separator", "\x1f", db,
		"select service, client, client_type, auth_value, last_modified from access order by client")
	if err != nil {
		t.Fatal(err)
	}
	ps := parseTCC(out)
	if len(ps) != 2 || ps[1].Service != "Camera" && ps[0].Service != "Camera" {
		t.Fatalf("unexpected: %+v", ps)
	}
	_ = os.Remove(db)
}

const regFixture = `
HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\microphone
    Value    REG_SZ    Allow

HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\microphone\NonPackaged

HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\microphone\NonPackaged\C:#Program Files#Zoom#bin#Zoom.exe
    Value    REG_SZ    Allow
    LastUsedTimeStart    REG_QWORD    0x1d9c0a2b3c4d5e6f
    LastUsedTimeStop    REG_QWORD    0x1d9c0a2b4c4d5e6f

HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\webcam\NonPackaged\C:#Tools#cam.exe
    Value    REG_SZ    Deny
`

func TestParseReg(t *testing.T) {
	ps := parseReg(regFixture)
	var zoom, cam *perm
	for i := range ps {
		switch ps[i].App {
		case "Zoom.exe":
			zoom = &ps[i]
		case "cam.exe":
			cam = &ps[i]
		}
	}
	if zoom == nil || zoom.Status != "allowed" || zoom.Service != "Microphone" || zoom.When.IsZero() {
		t.Errorf("zoom wrong: %+v", zoom)
	}
	if cam == nil || cam.Status != "denied" {
		t.Errorf("cam wrong: %+v", cam)
	}
}

func TestParseFlatpak(t *testing.T) {
	out := "Table        Object      App                  Permissions\ndevices      camera      org.mozilla.firefox  yes\nbackground   background  org.foo.Bar          yes\nlocation     location    org.gnome.Maps       ask\n"
	ps := parseFlatpak(out)
	if len(ps) != 2 {
		t.Fatalf("want 2 got %d: %+v", len(ps), ps)
	}
	if ps[0].App != "org.mozilla.firefox" || !ps[0].Risky || ps[0].Status != "allowed" {
		t.Errorf("firefox wrong: %+v", ps[0])
	}
	if ps[1].Status != "ask" {
		t.Errorf("maps wrong: %+v", ps[1])
	}
}
