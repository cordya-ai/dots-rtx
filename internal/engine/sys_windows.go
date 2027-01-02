package engine

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	ntdll              = windows.NewLazySystemDLL("ntdll.dll")
	procNtSuspend      = ntdll.NewProc("NtSuspendProcess")
	procNtResume       = ntdll.NewProc("NtResumeProcess")
	originalPath       = os.Getenv("PATH")
	errNoSuchContainer = errors.New("could not create a console for the installer")
)

type winProc struct {
	pid       uint32
	r         io.Reader
	wait      func() (int, error)
	suspended []uint32
}

func (p *winProc) Read(b []byte) (int, error) { return p.r.Read(b) }
func (p *winProc) Wait() (int, error)         { return p.wait() }

// tree lists the process and all its descendants, parents first.
func (p *winProc) tree() []uint32 {
	h, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return []uint32{p.pid}
	}
	defer windows.CloseHandle(h)
	kids := map[uint32][]uint32{}
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(h, &e); err == nil; err = windows.Process32Next(h, &e) {
		if e.ProcessID != e.ParentProcessID {
			kids[e.ParentProcessID] = append(kids[e.ParentProcessID], e.ProcessID)
		}
	}
	out, seen := []uint32{p.pid}, map[uint32]bool{p.pid: true}
	for i := 0; i < len(out); i++ {
		for _, k := range kids[out[i]] {
			if !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
	}
	return out
}

func eachProcess(pids []uint32, access uint32, f func(windows.Handle)) {
	for _, id := range pids {
		if h, err := windows.OpenProcess(access, false, id); err == nil {
			f(h)
			windows.CloseHandle(h)
		}
	}
}

func (p *winProc) Suspend() {
	p.suspended = p.tree()
	eachProcess(p.suspended, windows.PROCESS_SUSPEND_RESUME, func(h windows.Handle) { procNtSuspend.Call(uintptr(h)) })
}

func (p *winProc) Resume() {
	eachProcess(p.suspended, windows.PROCESS_SUSPEND_RESUME, func(h windows.Handle) { procNtResume.Call(uintptr(h)) })
	p.suspended = nil
}

func (p *winProc) Kill() {
	eachProcess(p.tree(), windows.PROCESS_TERMINATE, func(h windows.Handle) { windows.TerminateProcess(h, 1) })
}

func startProcess(c command) (process, error) {
	name, err := exec.LookPath(c.name)
	if err != nil {
		return nil, err
	}
	if c.pty {
		return startConsole(name, c)
	}
	cmd := exec.Command(name, c.args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	if strings.EqualFold(filepath.Base(name), "winget.exe") {
		cmd.SysProcAttr.CmdLine = commandLine(name, c.args)
	}
	if c.raw != "" {
		cmd.SysProcAttr.CmdLine = c.raw
	}
	return startPiped(cmd, func(p *os.Process, r io.Reader, wait func() (int, error)) process {
		return &winProc{pid: uint32(p.Pid), r: r, wait: wait}
	})
}

func commandLine(name string, args []string) string {
	parts := []string{syscall.EscapeArg(name)}
	for _, a := range args {
		parts = append(parts, syscall.EscapeArg(a))
	}
	return strings.Join(parts, " ")
}

// startConsole runs a program in a pseudo console. winget hides its progress
// when its output is a pipe.
func startConsole(name string, c command) (process, error) {
	var inR, inW, outR, outW windows.Handle
	if err := windows.CreatePipe(&inR, &inW, nil, 0); err != nil {
		return nil, err
	}
	if err := windows.CreatePipe(&outR, &outW, nil, 0); err != nil {
		windows.CloseHandle(inR)
		windows.CloseHandle(inW)
		return nil, err
	}
	var pc windows.Handle
	err := windows.CreatePseudoConsole(windows.Coord{X: int16(c.width()), Y: 50}, inR, outW, 0, &pc)
	windows.CloseHandle(inR)
	windows.CloseHandle(outW)
	fail := func(err error) (process, error) {
		windows.CloseHandle(inW)
		windows.CloseHandle(outR)
		return nil, errors.Join(errNoSuchContainer, err)
	}
	if err != nil {
		return fail(err)
	}
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err == nil {
		defer attrs.Delete()
		// The attribute's value is the handle itself, not a pointer to it.
		err = attrs.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, *(*unsafe.Pointer)(unsafe.Pointer(&pc)), unsafe.Sizeof(pc))
	}
	if err != nil {
		windows.ClosePseudoConsole(pc)
		return fail(err)
	}
	si := windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	si.Cb = uint32(unsafe.Sizeof(si))
	si.Flags = windows.STARTF_USESTDHANDLES // keep our own handles out of the child
	cl, err := windows.UTF16PtrFromString(commandLine(name, c.args))
	if err != nil {
		windows.ClosePseudoConsole(pc)
		return fail(err)
	}
	var pi windows.ProcessInformation
	err = windows.CreateProcess(nil, cl, nil, nil, false, windows.EXTENDED_STARTUPINFO_PRESENT|windows.CREATE_UNICODE_ENVIRONMENT, nil, nil, &si.StartupInfo, &pi)
	if err != nil {
		windows.ClosePseudoConsole(pc)
		return fail(err)
	}
	windows.CloseHandle(pi.Thread)
	out := os.NewFile(uintptr(outR), "console")
	var once sync.Once
	return &winProc{pid: pi.ProcessId, r: out, wait: func() (int, error) {
		_, err := windows.WaitForSingleObject(pi.Process, windows.INFINITE)
		var code uint32
		if err == nil {
			err = windows.GetExitCodeProcess(pi.Process, &code)
		}
		once.Do(func() { // closing the console flushes it and ends the reader
			windows.CloseHandle(pi.Process)
			windows.ClosePseudoConsole(pc)
			windows.CloseHandle(inW)
		})
		return int(code), err
	}}, nil
}

// refreshPath picks up what installers added to PATH since the app started.
func refreshPath() {
	var parts []string
	add := func(s string) {
		for _, p := range strings.Split(s, ";") {
			if p = strings.TrimSpace(p); p != "" {
				dup := false
				for _, q := range parts {
					dup = dup || strings.EqualFold(p, q)
				}
				if !dup {
					parts = append(parts, p)
				}
			}
		}
	}
	read := func(k registry.Key, path string) {
		key, err := registry.OpenKey(k, path, registry.QUERY_VALUE)
		if err != nil {
			return
		}
		defer key.Close()
		if v, _, err := key.GetStringValue("Path"); err == nil {
			if x, err := registry.ExpandString(v); err == nil {
				v = x
			}
			add(v)
		}
	}
	read(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`)
	read(registry.CURRENT_USER, `Environment`)
	add(originalPath)
	home, local, roaming := os.Getenv("USERPROFILE"), os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")
	for _, p := range []string{home + `\.cargo\bin`, home + `\.local\bin`, home + `\go\bin`, home + `\scoop\shims`,
		os.Getenv("ProgramFiles") + `\LLVM\bin`, // its installer leaves PATH alone
		local + `\Microsoft\WinGet\Links`, local + `\Microsoft\WindowsApps`, roaming + `\npm`} {
		add(p)
	}
	os.Setenv("PATH", strings.Join(parts, ";"))
}

var procExecutionState = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadExecutionState")

// keepAwake stops Windows from sleeping during a run. The request belongs to
// the thread, so the caller's goroutine stays on it until the release.
func keepAwake() func() {
	const continuous, system = 0x80000000, 1
	runtime.LockOSThread()
	procExecutionState.Call(continuous | system)
	return func() {
		procExecutionState.Call(continuous)
		runtime.UnlockOSThread()
	}
}

func Elevated() bool { return windows.GetCurrentProcessToken().IsElevated() }

// RelaunchElevated opens the app again with administrator rights.
func RelaunchElevated() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return shellExecute("runas", exe)
}

// Open opens a page, a settings screen or a Steam link.
func Open(url string) error { return shellExecute("open", url) }

func shellExecute(verb, file string) error {
	v, err := windows.UTF16PtrFromString(verb)
	if err != nil {
		return err
	}
	f, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, v, f, nil, nil, windows.SW_SHOWNORMAL)
}

// openUbuntu opens a console window in which Ubuntu asks for a new account.
func openUbuntu(distro string) error {
	cmd := exec.Command("wsl.exe", "-d", distro)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

func DataDir() string { return filepath.Join(os.Getenv("LOCALAPPDATA"), "DotsRTX") }

func FreeSpace() uint64 {
	var free uint64
	p, err := windows.UTF16PtrFromString(os.Getenv("SystemDrive") + `\`)
	if err == nil {
		windows.GetDiskFreeSpaceEx(p, &free, nil, nil)
	}
	return free
}

var uninstallKeys = []struct {
	root registry.Key
	path string
	view uint32
}{
	{registry.LOCAL_MACHINE, `Software\Microsoft\Windows\CurrentVersion\Uninstall`, registry.WOW64_64KEY},
	{registry.LOCAL_MACHINE, `Software\Microsoft\Windows\CurrentVersion\Uninstall`, registry.WOW64_32KEY},
	{registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall`, 0},
}

// uninstallList reads what Settings shows under Installed apps.
var uninstallList = func() []uninstallEntry {
	var out []uninstallEntry
	for _, u := range uninstallKeys {
		k, err := registry.OpenKey(u.root, u.path, registry.ENUMERATE_SUB_KEYS|u.view)
		if err != nil {
			continue
		}
		names, _ := k.ReadSubKeyNames(-1)
		k.Close()
		for _, n := range names {
			k, err := registry.OpenKey(u.root, u.path+`\`+n, registry.QUERY_VALUE|u.view)
			if err != nil {
				continue
			}
			e := uninstallEntry{key: n}
			e.name, _, _ = k.GetStringValue("DisplayName")
			e.version, _, _ = k.GetStringValue("DisplayVersion")
			e.command, _, _ = k.GetStringValue("UninstallString")
			e.quiet, _, _ = k.GetStringValue("QuietUninstallString")
			msi, _, _ := k.GetIntegerValue("WindowsInstaller")
			e.msi = msi == 1
			k.Close()
			if e.name != "" {
				out = append(out, e)
			}
		}
	}
	return out
}
