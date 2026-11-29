package main

import (
	"fmt"
 "bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var user32 = syscall.NewLazyDLL("user32.dll")
var kernel32 = syscall.NewLazyDLL("kernel32.dll")

func msg(s string, flags uintptr) uintptr {
	f := user32.NewProc("MessageBoxW")
	t, _ := syscall.UTF16PtrFromString("KrKr2 Portable Game Installer Desktop prototype")
	p, _ := syscall.UTF16PtrFromString(s)
	r, _, _ := f.Call(0, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(t)), flags)
	return r
}

type openFileName struct {
	size                         uint32
	owner, instance              uintptr
	filter, customFilter         *uint16
	maxCustomFilter, filterIndex uint32
	file                         *uint16
	maxFile                      uint32
	fileTitle                    *uint16
	maxFileTitle                 uint32
	initialDir, title            *uint16
	flags                        uint32
	fileOffset, fileExtension    uint16
	defExt                       *uint16
	custData, hook               uintptr
	templateName                 *uint16
	reserved                     uintptr
	reserved2, flagsEx           uint32
}

func pickExe(dir string) (string, error) {
	buf := make([]uint16, 32768)
	filter := []uint16{}
	for _, s := range []string{"Game executable (*.exe)", "*.exe", "All files (*.*)", "*.*", ""} {
		v, _ := syscall.UTF16FromString(s)
		filter = append(filter, v...)
	}
	title, _ := syscall.UTF16PtrFromString("Select the original game EXE or an installed KrKr2 game launcher")
	initial, _ := syscall.UTF16PtrFromString(dir)
	of := openFileName{filter: &filter[0], filterIndex: 1, file: &buf[0], maxFile: uint32(len(buf)), initialDir: initial, title: title, flags: 0x00080000 | 0x00001000 | 0x00000800 | 0x00000008 | 0x02000000}
	of.size = uint32(unsafe.Sizeof(of))
	dll := syscall.NewLazyDLL("comdlg32.dll")
	r, _, _ := dll.NewProc("GetOpenFileNameW").Call(uintptr(unsafe.Pointer(&of)))
	runtime.KeepAlive(&of)
	runtime.KeepAlive(filter)
	runtime.KeepAlive(buf)
	if r == 0 {
		c, _, _ := dll.NewProc("CommDlgExtendedError").Call()
		if c != 0 {
			return "", fmt.Errorf("File picker failed (0x%x)", c)
		}
		return "", nil
	}
	return syscall.UTF16ToString(buf), nil
}
func writeIcons(path string, icons []iconResource) error {
	if len(icons) == 0 {
		return nil
	}
	p, e := syscall.UTF16PtrFromString(path)
	if e != nil {
		return e
	}
	h, _, er := kernel32.NewProc("BeginUpdateResourceW").Call(uintptr(unsafe.Pointer(p)), 0)
	if h == 0 {
		return fmt.Errorf("BeginUpdateResourceW: %v", er)
	}
	update := kernel32.NewProc("UpdateResourceW")
	end := kernel32.NewProc("EndUpdateResourceW")
	for _, i := range icons {
		if len(i.data) == 0 {
			continue
		}
		r, _, er := update.Call(h, uintptr(i.typ), uintptr(i.id), uintptr(i.lang), uintptr(unsafe.Pointer(&i.data[0])), uintptr(len(i.data)))
		runtime.KeepAlive(i.data)
		if r == 0 {
			end.Call(h, 1)
			return fmt.Errorf("UpdateResourceW: %v", er)
		}
	}
	r, _, er := end.Call(h, 0)
	if r == 0 {
		return fmt.Errorf("EndUpdateResourceW: %v", er)
	}
	return nil
}

func removeOldDPICompat(exePath string) error {
    // Only delete the exact legacy value written by v3/v4, never unrelated flags.
    const key = `HKCU\Software\Microsoft\Windows NT\CurrentVersion\AppCompatFlags\Layers`
    query := exec.Command("reg.exe", "QUERY", key, "/v", exePath)
    query.SysProcAttr = &syscall.SysProcAttr{HideWindow:true, CreationFlags:0x08000000}
    out, err := query.CombinedOutput()
    if err != nil { return nil } // no matching readable value
    old := false
    for _, line := range strings.Split(string(out), "\n") {
        if i := strings.Index(line, "REG_SZ"); i >= 0 && strings.TrimSpace(line[i+len("REG_SZ"):]) == "~ DPIUNAWARE" { old = true }
    }
    if !old { return nil }
    cmd := exec.Command("reg.exe", "DELETE", key, "/v", exePath, "/f")
    cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow:true, CreationFlags:0x08000000}
    if out, err := cmd.CombinedOutput(); err != nil { return fmt.Errorf("could not remove old DPI override: %v (%s)", err, string(out)) }
    return nil
}

func main() {
	runtime.LockOSThread()
	self, e := os.Executable()
	if e != nil {
		msg(e.Error(), 0x10)
		return
	}
	selected, e := pickExe(filepath.Dir(self))
	if e != nil {
		msg(e.Error(), 0x10)
		return
	}
	if selected == "" {
		return
	}
	if strings.EqualFold(filepath.Clean(self), filepath.Clean(selected)) {
		msg("Select the original game executable, not this installer.", 0x10)
		return
	}
	if e = validateSelection(selected); e != nil {
		msg(e.Error(), 0x10)
		return
	}
	name := filepath.Base(selected)
    raw, _ := os.ReadFile(selected)
    upgrading := bytes.Contains(raw, []byte("KrKr2 Game Launcher"))
    var choice uintptr
    if upgrading {
        choice = msg("Upgrade this installed launcher and runtime?\n\n"+selected+"\n\nThe previous runtime and launcher will be backed up.",0x24)
        if choice != 6 { return }
    } else {
        choice = msg("Selected: "+selected+"\n\nYES: Keep the exact executable name ("+name+"). The original executable will be moved intact into a timestamped backup folder.\n\nNO: Leave the original in place and create "+modernName(name)+" instead.\n\nCANCEL: Make no changes.", 0x23)
        if choice != 6 && choice != 7 { return }
    }

	icons, iconErr := readIcons(selected)
	var warning string
	if iconErr != nil {
		warning = "Original icon could not be read: " + iconErr.Error()
	} else if len(icons) == 0 {
		warning = "The selected executable has no embedded icon."
	}
	l, b, e := install(selected, choice == 6, func(p string) error {
		if len(icons) == 0 {
			return nil
		}
		if e := writeIcons(p, icons); e != nil {
			return e
		}
		return nil
	})
	if e != nil {
		msg("Installation failed:\n"+e.Error(), 0x10)
		return
	}
	root := filepath.Dir(selected)
	compatPath := filepath.Join(root, "_krkr2", "krkr2.exe")
	compatMsg := ""
    if e := removeOldDPICompat(compatPath); e != nil {
        compatMsg = "\n\n"+e.Error()+"\nRemove the old DPI override in Properties > Compatibility before testing."
    } else {
        compatMsg = "\n\nNo DPI compatibility override installed. Native DPI-aware runtime included."
    }

	text := "Installed successfully.\n\nDouble-click " + l + " to play.\nLocation: " + root + "\n\nYou can delete this installer now."
	if b != "" {
		text += "\n\nOriginal / previous kit files backed up to:\n" + b
	}
	if warning != "" {
		text += "\n\nIcon: " + warning
	}
	text += compatMsg
	if regular(filepath.Join(root, "krkr2-launch.json")) {
		text += "\n\nExisting krkr2-launch.json retained; the launcher will use its settings."
	}
	sys := filepath.Join(os.Getenv("SystemRoot"), "System32")
	var missing []string
	for _, n := range []string{"MSVCP140.dll", "VCOMP140.DLL", "VCRUNTIME140.dll", "VCRUNTIME140_1.dll", "MSVCP140_ATOMIC_WAIT.dll"} {
		if !regular(filepath.Join(sys, n)) {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		text += fmt.Sprintf("\n\nMicrosoft Visual C++ x64 runtime may be missing (%s). Official redistributable:\nhttps://aka.ms/vc14/vc_redist.x64.exe", strings.Join(missing, ", "))
	}
	msg(text, 0x40)
}
