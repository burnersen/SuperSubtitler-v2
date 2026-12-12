// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// The installation for the user alone (no sudo, no administrator):
//
//	SuperSubtitler-v2 install     the file goes to the user's program folder,
//	                              the start menu gets an entry with its icon,
//	                              then the page opens
//	SuperSubtitler-v2 uninstall   takes file and entry out again (settings,
//	                              speech models and results stay)
//
// Linux: ~/.local/bin and a .desktop file (also over remote desktop, xrdp).
// Windows: %LOCALAPPDATA%\Programs\SuperSubtitler-v2 and a shortcut in the
// start menu. Adapted from CryptBridge-v2 (install.go).

import (
	_ "embed"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/burnersen/SuperSubtitler-v2/internal/web"
)

// installMark is in the start menu entry the program wrote itself.
const installMark = "X-SuperSubtitler-v2-Installed=true"

// installPlaces are the files of an installation.
type installPlaces struct {
	Bin     string // the program
	Entry   string // the entry of the start menu (.desktop or .lnk)
	Icon    string // its picture (Linux; Windows takes it from the program): PNG, which every desktop shows
	SVG     string // the same as SVG, for desktops that prefer it
	Desktop string // the shortcut on the desktop (Linux), "" when there is no desktop folder
}

// iconPNG is the program's picture, 256 x 256 (also the Windows icon).
//
//go:embed winres/icon.png
var iconPNG []byte

func installPlacesFor() (installPlaces, error) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return installPlaces{}, errors.New("no home folder")
	}
	if runtime.GOOS == "windows" {
		local := os.Getenv("LOCALAPPDATA")
		roaming := os.Getenv("APPDATA")
		if local == "" || roaming == "" {
			return installPlaces{}, errors.New("LOCALAPPDATA or APPDATA is not set")
		}
		return installPlaces{
			Bin:   filepath.Join(local, "Programs", appName, appName+".exe"),
			Entry: filepath.Join(roaming, "Microsoft", "Windows", "Start Menu", "Programs", appName+".lnk"),
		}, nil
	}
	data := filepath.Join(home, ".local", "share")
	if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
		data = d
	}
	return installPlaces{
		Bin:     filepath.Join(home, ".local", "bin", appID),
		Entry:   filepath.Join(data, "applications", appID+".desktop"),
		Icon:    filepath.Join(data, "icons", "hicolor", "256x256", "apps", appID+".png"),
		SVG:     filepath.Join(data, "icons", "hicolor", "scalable", "apps", appID+".svg"),
		Desktop: desktopShortcut(home),
	}, nil
}

// desktopShortcut is where the shortcut on the desktop goes: the desktop
// folder of xdg-user-dirs (Schreibtisch on a German desktop), or ~/Desktop.
// "" when neither exists (a server without a desktop).
func desktopShortcut(home string) string {
	dir := ""
	if out, err := exec.Command("xdg-user-dir", "DESKTOP").Output(); err == nil {
		if d := strings.TrimSpace(string(out)); d != "" && d != home {
			dir = d
		}
	}
	if dir == "" {
		dir = filepath.Join(home, "Desktop")
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return ""
	}
	return filepath.Join(dir, appID+".desktop")
}

// desktopQuote writes a path for the Exec key of a desktop file: in double
// quotes, with ", `, $ and \ escaped (Desktop Entry Specification).
func desktopQuote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`)
	return `"` + r.Replace(s) + `"`
}

// startMenuEntry is the desktop file of the start menu.
func startMenuEntry(p installPlaces) string {
	return "[Desktop Entry]\n" +
		"Version=1.0\n" +
		"Type=Application\n" +
		"Name=" + appName + "\n" +
		"GenericName=Subtitles for videos\n" +
		"GenericName[de]=Untertitel für Videos\n" +
		"Comment=Automatic subtitles for your videos, on this computer\n" +
		"Comment[de]=Automatische Untertitel für deine Videos, auf diesem Computer\n" +
		"Exec=" + desktopQuote(p.Bin) + " serve\n" +
		"Icon=" + p.Icon + "\n" +
		"Terminal=false\n" +
		"Categories=AudioVideo;Video;Utility;\n" +
		"Keywords=subtitles;srt;whisper;video;Untertitel;\n" +
		"StartupNotify=false\n" +
		installMark + "\n"
}

func install(out *output, logger *slog.Logger, paths appPaths) error {
	if runtime.GOOS != "windows" && os.Geteuid() == 0 && os.Getenv("SUDO_USER") != "" {
		return userError(nil, "Please install without sudo: the program is installed for your user",
			"Run it again as the user who works on the desktop, without sudo.")
	}
	exe, err := os.Executable()
	if err != nil {
		return userError(err, "The program cannot find its own file", "")
	}
	if e, err := filepath.EvalSymlinks(exe); err == nil {
		exe = e
	}
	p, err := installPlacesFor()
	if err != nil {
		return userError(err, "Your home folder was not found", "")
	}
	if err := placeProgram(exe, p.Bin); err != nil {
		return fileError(err, "put the program into its folder", p.Bin)
	}
	out.OK("Installed: " + p.Bin)
	if err := writeStartMenu(p); err != nil {
		return fileError(err, "write the start menu entry", p.Entry)
	}
	out.OK("In the start menu: " + appName)
	logger.Info("installed", "bin", p.Bin, "entry", p.Entry)
	if runtime.GOOS != "windows" && !inPath(filepath.Dir(p.Bin)) {
		out.Info("The command " + appID + " works in a terminal after the next sign-in.")
	}
	out.Info("To remove it again: " + filepath.Base(p.Bin) + " uninstall")
	if hasDesktop() {
		if err := startOnItsOwn(p.Bin); err == nil {
			out.OK("Started: the page opens in the browser.")
		}
	}
	return nil
}

func uninstall(out *output, logger *slog.Logger, paths appPaths) error {
	p, err := installPlacesFor()
	if err != nil {
		return userError(err, "Your home folder was not found", "")
	}
	if data, err := os.ReadFile(p.Entry); err == nil && runtime.GOOS != "windows" && !strings.Contains(string(data), installMark) {
		return userError(nil, "The start menu entry was not written by this program: "+p.Entry, "Remove it yourself if it is no longer wanted.")
	}
	removed := false
	for _, f := range []string{p.Entry, p.Desktop, p.Icon, p.SVG, p.Bin, p.Bin + ".old"} {
		if f == "" {
			continue
		}
		err := os.Remove(f)
		switch {
		case err == nil:
			removed = true
			out.OK("Removed: " + f)
		case errors.Is(err, fs.ErrNotExist):
		case runtime.GOOS == "windows" && f == p.Bin:
			// A running program file cannot be deleted on Windows: renamed,
			// it goes at the next install or by hand.
			if os.Rename(f, f+".old") == nil {
				out.Info("The program runs right now; " + f + ".old can be deleted after it has ended.")
			}
		default:
			return fileError(err, "remove", f)
		}
	}
	if runtime.GOOS == "windows" {
		_ = os.Remove(filepath.Dir(p.Bin)) // ignore: only gone when empty
	}
	if !removed {
		out.Info("It was not installed.")
	}
	out.Info("Settings, speech models and log stay: " + filepath.Dir(paths.ConfigFile) + " and " + paths.DataDir)
	logger.Info("uninstalled")
	return nil
}

// placeProgram copies the program file to bin (the downloaded file stays
// where it is, so nothing surprising happens to the user's downloads).
func placeProgram(exe, bin string) error {
	if filepath.Clean(exe) == filepath.Clean(bin) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		return err
	}
	_ = os.Remove(bin + ".old") // ignore: left from an uninstall while it ran
	if _, err := os.Stat(bin); err == nil {
		// Windows cannot overwrite a running program file, but can rename it.
		if err := os.Rename(bin, bin+".old"); err != nil {
			return err
		}
	}
	in, err := os.Open(exe)
	if err != nil {
		return err
	}
	defer in.Close() // read only
	tmp := bin + ".new"
	outFile, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(outFile, in); err != nil {
		outFile.Close()
		_ = os.Remove(tmp) // ignore: a part of a copy is no use
		return err
	}
	if err := outFile.Close(); err != nil {
		_ = os.Remove(tmp) // ignore: a part of a copy is no use
		return err
	}
	if err := os.Rename(tmp, bin); err != nil {
		return err
	}
	_ = os.Remove(bin + ".old") // ignore: Windows keeps it while the old one runs
	return nil
}

// refreshInstall brings an installed start menu entry, its icons and the
// desktop shortcut up to date after an update (the update swaps only the
// program). Nothing happens when the program is not installed.
func refreshInstall(logger *slog.Logger) {
	if runtime.GOOS == "windows" {
		return
	}
	p, err := installPlacesFor()
	if err != nil {
		return
	}
	data, err := os.ReadFile(p.Entry)
	if err != nil || !strings.Contains(string(data), installMark) || string(data) == startMenuEntry(p) {
		return
	}
	if err := writeStartMenu(p); err != nil {
		logger.Warn("updating the start menu entry failed", "err", err)
	}
}

func writeStartMenu(p installPlaces) error {
	if err := os.MkdirAll(filepath.Dir(p.Entry), 0o755); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		return windowsShortcut(p.Entry, p.Bin)
	}
	svg, err := fs.ReadFile(web.Assets(), "icon.svg")
	if err != nil {
		return err
	}
	for _, f := range []struct {
		path string
		data []byte
	}{{p.Icon, iconPNG}, {p.SVG, svg}} {
		if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
			return err
		}
		if err := writeFileAtomic(f.path, f.data, 0o644); err != nil {
			return err
		}
	}
	entry := []byte(startMenuEntry(p))
	if err := writeFileAtomic(p.Entry, entry, 0o644); err != nil {
		return err
	}
	if p.Desktop != "" {
		// Executable and marked trusted, so the desktop starts it on a
		// double click instead of asking or showing the text.
		if err := writeFileAtomic(p.Desktop, entry, 0o755); err != nil {
			return err
		}
		if gio, err := exec.LookPath("gio"); err == nil {
			_ = exec.Command(gio, "set", p.Desktop, "metadata::trusted", "true").Run() // ignore: only some desktops know it
		}
	}
	// The menus of most desktops see a new entry by themselves; this only
	// helps the ones that keep a cache.
	if tool, err := exec.LookPath("update-desktop-database"); err == nil {
		_ = exec.Command(tool, filepath.Dir(p.Entry)).Run() // ignore: see above
	}
	return nil
}

// windowsShortcut writes a .lnk through the shell of Windows (PowerShell
// is part of every Windows 10 and 11). The paths go in as environment
// variables, never into the script text.
func windowsShortcut(lnk, target string) error {
	script := `$s = (New-Object -ComObject WScript.Shell).CreateShortcut($env:SSV2_LNK); ` +
		`$s.TargetPath = $env:SSV2_TARGET; $s.Arguments = 'serve'; ` +
		`$s.WorkingDirectory = Split-Path $env:SSV2_TARGET; $s.IconLocation = $env:SSV2_TARGET + ',0'; ` +
		`$s.Description = 'Automatic subtitles for your videos'; $s.Save()`
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	cmd.Env = append(os.Environ(), "SSV2_LNK="+lnk, "SSV2_TARGET="+target)
	if outText, err := cmd.CombinedOutput(); err != nil {
		return errors.New(strings.TrimSpace(string(outText)) + ": " + err.Error())
	}
	return nil
}

func inPath(dir string) bool {
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.Clean(d) == filepath.Clean(dir) {
			return true
		}
	}
	return false
}

// startOnItsOwn starts the installed program with its web page, detached
// from this terminal.
func startOnItsOwn(bin string) error {
	cmd := exec.Command(bin, "serve")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
