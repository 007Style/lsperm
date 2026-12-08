package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

const version = "1.0.0"

var toolName = "lsperm"

// ═══ MODEL ═══

type perm struct {
	App     string
	Service string // friendly permission name
	Status  string // allowed | denied | limited | ask
	When    time.Time
	Risky   bool
}

var (
	appF  = flag.String("a", "", "only apps whose name contains `TEXT` (case-insensitive)")
	svcF  = flag.String("s", "", "only permissions whose name contains `TEXT`")
	byPer = flag.Bool("p", false, "group by permission instead of by app")
	risky = flag.Bool("r", false, "only allowed high-risk permissions (screen, keyboard, disk, camera, mic)")
	deny  = flag.Bool("d", false, "include denied entries (default: allowed only)")
	dbArg = flag.String("db", "", "macOS: read this TCC database `FILE` instead of the default")
)

const help = `USAGE
    lsperm [-a APP] [-s PERMISSION] [-p] [-r] [-d] [-db FILE]

Shows which apps have been granted which privacy permissions
(camera, microphone, screen recording, full disk access, ...).

OPTIONS
    -a TEXT     Only apps whose name contains TEXT
    -s TEXT     Only permissions whose name contains TEXT (e.g. camera)
    -p          Group by permission instead of by app
    -r          Risky only: allowed screen / keyboard / full-disk / accessibility /
                camera / microphone grants — the ones worth auditing
    -d          Include denied entries (default shows allowed/limited only)
    -db FILE    macOS: read a specific TCC.db (e.g. a copy)
    -V / -h     Version / help

PLATFORMS
    macOS    TCC database via the built-in sqlite3.
             Needs Full Disk Access for your terminal app to read it.
    Windows  Registry: HKCU ...\CapabilityAccessManager\ConsentStore
    Linux    Flatpak portal permissions ('flatpak permissions'); native
             (non-Flatpak) apps have no central permission store.

EXAMPLES
    lsperm -r                  # who can see my screen / keystrokes / disk?
    lsperm -s camera
    lsperm -a zoom
    lsperm -p                  # group by permission`

// ═══ MACOS ═══

var macServices = map[string]string{
	"kTCCServiceCamera":                       "Camera",
	"kTCCServiceMicrophone":                   "Microphone",
	"kTCCServiceScreenCapture":                "Screen Recording",
	"kTCCServiceListenEvent":                  "Input Monitoring",
	"kTCCServicePostEvent":                    "Send Keystrokes",
	"kTCCServiceAccessibility":                "Accessibility",
	"kTCCServiceSystemPolicyAllFiles":         "Full Disk Access",
	"kTCCServiceSystemPolicyDocumentsFolder":  "Documents Folder",
	"kTCCServiceSystemPolicyDownloadsFolder":  "Downloads Folder",
	"kTCCServiceSystemPolicyDesktopFolder":    "Desktop Folder",
	"kTCCServiceSystemPolicyNetworkVolumes":   "Network Volumes",
	"kTCCServiceSystemPolicyRemovableVolumes": "Removable Volumes",
	"kTCCServiceSystemPolicySysAdminFiles":    "Admin Files",
	"kTCCServiceAddressBook":                  "Contacts",
	"kTCCServiceCalendar":                     "Calendar",
	"kTCCServiceReminders":                    "Reminders",
	"kTCCServicePhotos":                       "Photos",
	"kTCCServiceMediaLibrary":                 "Media Library",
	"kTCCServiceAppleEvents":                  "Automation",
	"kTCCServiceBluetoothAlways":              "Bluetooth",
	"kTCCServiceSpeechRecognition":            "Speech Recognition",
	"kTCCServiceDeveloperTool":                "Developer Tools",
}

var riskyNames = map[string]bool{
	"Camera": true, "Microphone": true, "Screen Recording": true, "Input Monitoring": true,
	"Send Keystrokes": true, "Accessibility": true, "Full Disk Access": true,
}

func macStatus(v string) string {
	switch v {
	case "0":
		return "denied"
	case "2":
		return "allowed"
	case "3":
		return "limited"
	}
	return "ask"
}

// parseTCC parses `sqlite3 -separator \x1f` rows: service, client, client_type, auth_value, last_modified.
func parseTCC(out string) []perm {
	var res []perm
	for _, ln := range strings.Split(out, "\n") {
		f := strings.Split(strings.TrimRight(ln, "\r"), "\x1f")
		if len(f) < 5 {
			continue
		}
		name := macServices[f[0]]
		if name == "" {
			name = strings.TrimPrefix(f[0], "kTCCService")
		}
		app := f[1]
		if f[2] != "0" { // client_type 1 = absolute path; 0 = bundle id (already readable)
			app = filepath.Base(app)
		}
		ts, _ := strconv.ParseInt(f[4], 10, 64)
		res = append(res, perm{App: app, Service: name, Status: macStatus(f[3]), When: time.Unix(ts, 0), Risky: riskyNames[name]})
	}
	return res
}

func collectMac() []perm {
	if !have("sqlite3") {
		die("sqlite3 not found")
	}
	home, _ := os.UserHomeDir()
	paths := []string{filepath.Join(home, "Library/Application Support/com.apple.TCC/TCC.db"), "/Library/Application Support/com.apple.TCC/TCC.db"}
	if *dbArg != "" {
		paths = []string{*dbArg}
	}
	var res []perm
	ok := 0
	var lastErr error
	for _, p := range paths {
		out, err := run(10*time.Second, "sqlite3", "-readonly", "-separator", "\x1f", p,
			"select service, client, client_type, auth_value, last_modified from access order by client")
		if err != nil {
			lastErr = err
			continue
		}
		ok++
		res = append(res, parseTCC(out)...)
	}
	if ok == 0 {
		die("cannot read the TCC database (%v)\n  Grant your terminal app Full Disk Access:\n  System Settings → Privacy & Security → Full Disk Access", lastErr)
	}
	return res
}

// ═══ WINDOWS ═══

func filetime(hex string) time.Time {
	hex = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(hex)), "0x")
	v, err := strconv.ParseUint(hex, 16, 64)
	if err != nil || v == 0 {
		return time.Time{}
	}
	return time.Unix(int64(v/10000000)-11644473600, 0)
}

// parseReg parses `reg query ...ConsentStore /s` output.
func parseReg(out string) []perm {
	var res []perm
	var cap, app string
	var cur *perm
	flush := func() {
		if cur != nil && cur.Status != "" {
			res = append(res, *cur)
		}
		cur = nil
	}
	for _, ln := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if strings.HasPrefix(ln, "HKEY_") {
			flush()
			parts := strings.Split(ln, `\`)
			idx := -1
			for i, p := range parts {
				if p == "ConsentStore" {
					idx = i
				}
			}
			if idx < 0 || len(parts) < idx+4 {
				continue
			}
			cap = parts[idx+1]
			app = parts[idx+3]
			app = strings.ReplaceAll(app, "#", `\`)
			if i := strings.LastIndex(app, `\`); i >= 0 {
				app = app[i+1:]
			}
			name := strings.ToUpper(cap[:1]) + cap[1:]
			cur = &perm{App: app, Service: name, Risky: map[string]bool{"webcam": true, "microphone": true, "screenCapture": true, "location": true}[cap]}
			continue
		}
		f := strings.Fields(ln)
		if cur == nil || len(f) < 3 {
			continue
		}
		switch f[0] {
		case "Value":
			cur.Status = strings.ToLower(f[2])
			if cur.Status == "allow" {
				cur.Status = "allowed"
			} else if cur.Status == "deny" {
				cur.Status = "denied"
			}
		case "LastUsedTimeStop":
			cur.When = filetime(f[2])
		}
	}
	flush()
	return res
}

func collectWindows() []perm {
	out, err := run(20*time.Second, "reg", "query", `HKCU\Software\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore`, "/s")
	if err != nil {
		die("%v", err)
	}
	return parseReg(out)
}

// ═══ LINUX (Flatpak portals) ═══

func parseFlatpak(out string) []perm {
	var res []perm
	for i, ln := range strings.Split(out, "\n") {
		f := strings.Fields(ln)
		if i == 0 && len(f) > 0 && strings.EqualFold(f[0], "Table") {
			continue
		}
		if len(f) < 4 {
			continue
		}
		table, obj, app, val := f[0], f[1], f[2], strings.Join(f[3:], " ")
		if table == "background" || table == "notifications" {
			continue
		}
		name := table + ":" + obj
		st := "allowed"
		if strings.Contains(val, "no") || strings.Contains(val, "[]") {
			st = "denied"
		} else if strings.Contains(val, "ask") {
			st = "ask"
		}
		res = append(res, perm{App: app, Service: name, Status: st, Risky: table == "devices" || table == "screenshot" || table == "location"})
	}
	return res
}

func collectLinux() []perm {
	if !have("flatpak") {
		die("no central permission store on Linux. This tool reads Flatpak portal permissions, and flatpak is not installed")
	}
	out, err := run(10*time.Second, "flatpak", "permissions")
	if err != nil {
		die("%v", err)
	}
	return parseFlatpak(out)
}

// ═══ OUTPUT ═══

func filter(ps []perm) []perm {
	var res []perm
	for _, p := range ps {
		if !*deny && (p.Status == "denied" || p.Status == "ask") {
			continue
		}
		if *risky && !p.Risky {
			continue
		}
		if *appF != "" && !strings.Contains(strings.ToLower(p.App), strings.ToLower(*appF)) {
			continue
		}
		if *svcF != "" && !strings.Contains(strings.ToLower(p.Service), strings.ToLower(*svcF)) {
			continue
		}
		res = append(res, p)
	}
	return res
}

func main() {
	parse(help)
	var ps []perm
	switch runtime.GOOS {
	case "darwin":
		ps = collectMac()
	case "windows":
		ps = collectWindows()
	case "linux":
		ps = collectLinux()
	default:
		unsupported("this platform")
	}
	ps = filter(ps)
	if len(ps) == 0 {
		fmt.Fprintln(os.Stderr, toolName+": nothing matches")
		return
	}
	sort.SliceStable(ps, func(i, j int) bool {
		a, b := ps[i].App, ps[j].App
		if *byPer {
			a, b = ps[i].Service, ps[j].Service
		}
		if strings.ToLower(a) != strings.ToLower(b) {
			return strings.ToLower(a) < strings.ToLower(b)
		}
		return ps[i].Service < ps[j].Service
	})
	rows := make([][]string, 0, len(ps))
	for _, p := range ps {
		st := green(p.Status)
		switch p.Status {
		case "denied":
			st = dim(p.Status)
		case "ask":
			st = dim(p.Status)
		}
		svc := p.Service
		if p.Risky {
			svc = red(svc)
		}
		when := "-"
		if !p.When.IsZero() && p.When.Year() > 2000 {
			when = p.When.Format("2006-01-02")
		}
		if *byPer {
			rows = append(rows, []string{svc, trunc(p.App, 44), st, when})
		} else {
			rows = append(rows, []string{trunc(p.App, 44), svc, st, when})
		}
	}
	if *byPer {
		table([]string{"PERMISSION", "APP", "STATUS", "CHANGED"}, rows, nil)
	} else {
		table([]string{"APP", "PERMISSION", "STATUS", "CHANGED"}, rows, nil)
	}
	fmt.Fprintf(os.Stderr, "\n%d grant(s)  (%s = high-risk)\n", len(ps), red("red"))
}
