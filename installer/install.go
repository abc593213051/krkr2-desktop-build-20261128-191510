package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"debug/pe"
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed payload.zip
var payload []byte

func regular(p string) bool { s, e := os.Stat(p); return e == nil && s.Mode().IsRegular() }
func exists(p string) bool  { _, e := os.Lstat(p); return e == nil }
func isPatch3(p string) bool {
	b, e := os.ReadFile(p)
	return e == nil && fmt.Sprintf("%x", sha256.Sum256(b)) == "b17f7d21d2fda2e079af01b842e6f746b0e9b5f58f1fd3a1c265e7223a8a1a70"
}
func modernName(n string) string { return strings.TrimSuffix(n, filepath.Ext(n)) + " Modern.exe" }
func validateSelection(selected string) error {
	if !strings.EqualFold(filepath.Ext(selected), ".exe") || !regular(selected) {
		return fmt.Errorf("Select an existing game EXE file.")
	}
	p, e := pe.Open(selected)
	if e != nil {
		return fmt.Errorf("Not a valid Windows executable: %w", e)
	}
	p.Close()
	raw, e := os.ReadFile(selected)
	if e != nil {
		return e
	}
	if bytes.Contains(raw, []byte("KrKr2 Portable Game Installer")) {
		return fmt.Errorf("Select a game EXE, not the installer.")
	}
	root := filepath.Dir(selected)
	if !regular(filepath.Join(root, "data.xp3")) && !regular(filepath.Join(root, "startup.tjs")) {
		return fmt.Errorf("No data.xp3 or startup.tjs beside the selected EXE. Choose the original game executable in its game folder.")
	}
	return nil
}
func install(selected string, exact bool, customize func(string) error) (launcher, backup string, err error) {
	if e := validateSelection(selected); e != nil {
		return "", "", e
	}
	root := filepath.Dir(selected)
	launcher = modernName(filepath.Base(selected))
	if exact {
		launcher = filepath.Base(selected)
	}
	stage, e := os.MkdirTemp(root, ".krkr2-install-")
	if e != nil {
		return "", "", e
	}
	defer os.RemoveAll(stage)
	zr, e := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if e != nil {
		return "", "", e
	}
	runtime := filepath.Join(stage, "_krkr2")
	if e = os.Mkdir(runtime, 0755); e != nil {
		return "", "", e
	}
	for _, f := range zr.File {
		name := filepath.FromSlash(f.Name)
		dst := filepath.Join(runtime, name)
		if f.Name == "__launcher.exe" {
			dst = filepath.Join(stage, launcher)
		} else if !filepath.IsLocal(name) {
			return "", "", fmt.Errorf("Unsafe payload path: %s", name)
		}
		if f.FileInfo().IsDir() {
			if e = os.MkdirAll(dst, 0755); e != nil {
				return "", "", e
			}
			continue
		}
		if e = os.MkdirAll(filepath.Dir(dst), 0755); e != nil {
			return "", "", e
		}
		in, e := f.Open()
		if e != nil {
			return "", "", e
		}
		out, e := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if e != nil {
			in.Close()
			return "", "", e
		}
		_, ce := io.Copy(out, in)
		we := out.Close()
		in.Close()
		if ce != nil {
			return "", "", ce
		}
		if we != nil {
			return "", "", we
		}
	}
	if !regular(filepath.Join(runtime, "krkr2.exe")) || !regular(filepath.Join(stage, launcher)) {
		return "", "", fmt.Errorf("Incomplete embedded runtime")
	}
	if customize != nil {
		if e = customize(filepath.Join(stage, launcher)); e != nil {
			return "", "", fmt.Errorf("Could not apply original game icon: %w", e)
		}
	}
	// Move only previous kit files and identifiable KiriKiri Z experiment files. Never delete original game data.
	var old []string
	if !exact && exists(filepath.Join(root, launcher)) {
		b, e := os.ReadFile(filepath.Join(root, launcher))
		if e != nil || !bytes.Contains(b, []byte("KrKr2 Game Launcher")) {
			return "", "", fmt.Errorf("Refusing to replace unrelated file: %s", launcher)
		}
	}
	for _, n := range []string{"_krkr2", launcher} {
		if exists(filepath.Join(root, n)) {
			old = append(old, n)
		}
	}
	// Recognize the old kit launcher by its unique marker, not by name alone.
	for _, n := range []string{"SPCM Modern.exe", "Play Game.exe", modernName(filepath.Base(selected))} {
		if strings.EqualFold(n, launcher) || strings.EqualFold(n, filepath.Base(selected)) {
			continue
		}
		already := false
		for _, v := range old {
			if strings.EqualFold(v, n) {
				already = true
			}
		}
		if already {
			continue
		}
		b, e := os.ReadFile(filepath.Join(root, n))
		if e == nil && bytes.Contains(b, []byte("KrKr2 Game Launcher")) {
			old = append(old, n)
		}
	}
	if isPatch3(filepath.Join(root, "patch3.xp3")) {
		old = append(old, "patch3.xp3")
	}
	modern, _ := os.ReadFile(filepath.Join(root, "modern.tjs"))
	ms := string(modern)
	if strings.Contains(ms, "k2compat.xp3") && strings.Contains(ms, "Krkr2CompatUtils") && strings.Contains(ms, "startup.tjs") {
		for _, n := range []string{"modern.tjs", "k2compat.xp3", "tvpwin32.exe", "plugin/menu.tpm", "plugin/KAGParser.tpm"} {
			if !strings.EqualFold(n, filepath.Base(selected)) && exists(filepath.Join(root, filepath.FromSlash(n))) {
				old = append(old, n)
			}
		}
		b, _ := os.ReadFile(filepath.Join(root, "Start.bat"))
		if strings.Contains(strings.ToLower(string(b)), "tvpwin32.exe") && strings.Contains(strings.ToLower(string(b)), "modern.tjs") {
			old = append(old, "Start.bat")
		}
	}
	type move struct{ from, to string }
	var moved []move
	relocate := func(a, b string) error {
		if e := os.MkdirAll(filepath.Dir(b), 0755); e != nil {
			return e
		}
		if exists(b) {
			return fmt.Errorf("Destination exists: %s", b)
		}
		if e := os.Rename(a, b); e != nil {
			return e
		}
		moved = append(moved, move{a, b})
		return nil
	}
	defer func() {
		if err != nil {
			for i := len(moved) - 1; i >= 0; i-- {
				m := moved[i]
				if e := os.Rename(m.to, m.from); e != nil {
					err = fmt.Errorf("%v; rollback could not restore %s: %v", err, m.from, e)
				}
			}
		}
	}()
	if len(old) > 0 {
		backup = filepath.Join(root, "_krkr2_backup_"+time.Now().Format("20060102_150405.000"))
		for _, n := range old {
			p := filepath.FromSlash(n)
			if e = relocate(filepath.Join(root, p), filepath.Join(backup, p)); e != nil {
				return launcher, backup, e
			}
		}
	}
	if e = relocate(runtime, filepath.Join(root, "_krkr2")); e != nil {
		return launcher, backup, e
	}
	if e = relocate(filepath.Join(stage, launcher), filepath.Join(root, launcher)); e != nil {
		return launcher, backup, e
	}
	return launcher, backup, nil
}
