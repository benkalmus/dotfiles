// Command caps-esc-toggle toggles KDE's Caps Lock xkb option when both Shift keys are pressed together.
package main

import (
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	evKey          = 0x01
	keyMax         = 0x2ff
	keyLeftShift   = 42
	keyRightShift  = 54
	leftShiftBit   = 1
	rightShiftBit  = 2
	chordWindow    = 150 * time.Millisecond
	inputDir       = "/dev/input"
	eventSize      = 24
	eventBufferLen = 64
)

type chord struct {
	down        uint8
	firstAt     time.Time
	armed       bool
	interrupted bool
}

func (c *chord) press(bit uint8, now time.Time) {
	if c.down == 0 {
		c.firstAt = now
		c.armed = false
		c.interrupted = false
	} else if c.down != bit && !c.interrupted && now.Sub(c.firstAt) <= chordWindow {
		c.armed = true
	}
	c.down |= bit
}

func (c *chord) release(bit uint8) bool {
	c.down &^= bit
	if c.down != 0 {
		return false
	}
	fired := c.armed
	c.armed = false
	c.interrupted = false
	return fired
}

func (c *chord) interrupt() {
	if c.down != 0 {
		c.interrupted = true
		c.armed = false
	}
}

type device struct {
	path  string
	fd    int
	chord chord
}

type target struct {
	home   string
	config string
	kread  string
	kwrite string
	uid    uint32
	gid    uint32
	groups []uint32
	env    []string
}

func newTarget(username string) (*target, error) {
	account, err := user.Lookup(username)
	if err != nil {
		return nil, fmt.Errorf("lookup user %q: %w", username, err)
	}
	uid, err := strconv.ParseUint(account.Uid, 10, 32)
	if err != nil {
		return nil, fmt.Errorf("parse uid %q: %w", account.Uid, err)
	}
	gid, err := strconv.ParseUint(account.Gid, 10, 32)
	if err != nil {
		return nil, fmt.Errorf("parse gid %q: %w", account.Gid, err)
	}
	groupIDs, err := account.GroupIds()
	if err != nil {
		return nil, fmt.Errorf("lookup groups for %q: %w", username, err)
	}
	groups := make([]uint32, 0, len(groupIDs)+1)
	primaryListed := false
	for _, id := range groupIDs {
		value, err := strconv.ParseUint(id, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("parse gid %q: %w", id, err)
		}
		if uint32(value) == uint32(gid) {
			primaryListed = true
		}
		groups = append(groups, uint32(value))
	}
	if !primaryListed {
		groups = append(groups, uint32(gid))
	}
	kread, err := exec.LookPath("kreadconfig6")
	if err != nil {
		return nil, err
	}
	kwrite, err := exec.LookPath("kwriteconfig6")
	if err != nil {
		return nil, err
	}
	runtimeDir := fmt.Sprintf("/run/user/%d", uid)
	home := account.HomeDir
	return &target{
		home:   home,
		config: "kxkbrc",
		kread:  kread,
		kwrite: kwrite,
		uid:    uint32(uid),
		gid:    uint32(gid),
		groups: groups,
		env: []string{
			"HOME=" + home,
			"USER=" + username,
			"LOGNAME=" + username,
			"XDG_CONFIG_HOME=" + home + "/.config",
			"XDG_RUNTIME_DIR=" + runtimeDir,
			"DBUS_SESSION_BUS_ADDRESS=unix:path=" + runtimeDir + "/bus",
			"PATH=/usr/bin:/bin",
		},
	}, nil
}

func (t *target) command(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Env = t.env
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Credential: &syscall.Credential{Uid: t.uid, Gid: t.gid, Groups: t.groups},
	}
	return cmd
}

func (t *target) readOptions() (string, error) {
	cmd := t.command(t.kread, "--file", t.config, "--group", "Layout", "--key", "Options", "--default", "")
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return "", fmt.Errorf("kreadconfig6: %w: %s", err, strings.TrimSpace(string(exitErr.Stderr)))
		}
		return "", fmt.Errorf("kreadconfig6: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func (t *target) writeOptions(options string) error {
	cmd := t.command(t.kwrite, "--notify", "--file", t.config, "--group", "Layout", "--key", "Options", options)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("kwriteconfig6: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func toggleOptions(options string) string {
	parts := strings.Split(options, ",")
	next := make([]string, 0, len(parts)+1)
	found := false
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		switch part {
		case "caps:escape":
			part = "caps:capslock"
			found = true
		case "caps:capslock":
			part = "caps:escape"
			found = true
		case "caps:none":
			part = "caps:escape"
			found = true
		}
		next = append(next, part)
	}
	if !found {
		next = append(next, "caps:escape")
	}
	return strings.Join(next, ",")
}

func (t *target) toggle() error {
	options, err := t.readOptions()
	if err != nil {
		return err
	}
	next := toggleOptions(options)
	if err := t.writeOptions(next); err != nil {
		return err
	}
	log.Printf("options %q -> %q", options, next)
	return nil
}

type watcher struct {
	epfd      int
	inotifyFd int
	devices   map[string]*device
	byFD      map[int]*device
	toggles   chan<- string
}

func newWatcher(toggles chan<- string) (*watcher, error) {
	epfd, err := syscall.EpollCreate1(syscall.EPOLL_CLOEXEC)
	if err != nil {
		return nil, fmt.Errorf("epoll: %w", err)
	}
	inotifyFd, err := syscall.InotifyInit1(syscall.IN_NONBLOCK | syscall.IN_CLOEXEC)
	if err != nil {
		syscall.Close(epfd)
		return nil, fmt.Errorf("inotify: %w", err)
	}
	w := &watcher{
		epfd:      epfd,
		inotifyFd: inotifyFd,
		devices:   make(map[string]*device),
		byFD:      make(map[int]*device),
		toggles:   toggles,
	}
	const mask = syscall.IN_CREATE | syscall.IN_DELETE | syscall.IN_ATTRIB | syscall.IN_MOVED_TO | syscall.IN_MOVED_FROM
	if _, err := syscall.InotifyAddWatch(inotifyFd, inputDir, mask); err != nil {
		w.close()
		return nil, fmt.Errorf("watch %s: %w", inputDir, err)
	}
	if err := w.addFD(inotifyFd, syscall.EPOLLIN); err != nil {
		w.close()
		return nil, fmt.Errorf("epoll add inotify: %w", err)
	}
	if err := w.scan(); err != nil {
		w.close()
		return nil, fmt.Errorf("scan %s: %w", inputDir, err)
	}
	return w, nil
}

func (w *watcher) close() {
	for _, d := range w.devices {
		syscall.Close(d.fd)
	}
	syscall.Close(w.inotifyFd)
	syscall.Close(w.epfd)
}

func (w *watcher) addFD(fd int, events uint32) error {
	event := syscall.EpollEvent{Events: events, Fd: int32(fd)}
	return syscall.EpollCtl(w.epfd, syscall.EPOLL_CTL_ADD, fd, &event)
}

func (w *watcher) scan() error {
	entries, err := os.ReadDir(inputDir)
	if err != nil {
		return err
	}
	present := make(map[string]bool)
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "event") {
			continue
		}
		path := filepath.Join(inputDir, name)
		present[path] = true
		if _, ok := w.devices[path]; !ok {
			w.addDevice(path)
		}
	}
	for path, d := range w.devices {
		if !present[path] {
			w.removeDevice(d)
		}
	}
	return nil
}

func (w *watcher) addDevice(path string) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		if err != syscall.ENOENT && err != syscall.ENODEV {
			log.Printf("open %s: %v", path, err)
		}
		return
	}
	if !isKeyboard(fd) {
		syscall.Close(fd)
		return
	}
	if err := w.addFD(fd, syscall.EPOLLIN); err != nil {
		log.Printf("epoll add %s: %v", path, err)
		syscall.Close(fd)
		return
	}
	d := &device{path: path, fd: fd}
	w.devices[path] = d
	w.byFD[fd] = d
	log.Printf("watching %s", path)
}

func (w *watcher) removeDevice(d *device) {
	syscall.Close(d.fd)
	delete(w.devices, d.path)
	delete(w.byFD, d.fd)
	log.Printf("stopped watching %s", d.path)
}

func (w *watcher) run() error {
	events := make([]syscall.EpollEvent, 32)
	for {
		n, err := syscall.EpollWait(w.epfd, events, -1)
		if err != nil {
			if err == syscall.EINTR {
				continue
			}
			return fmt.Errorf("epoll wait: %w", err)
		}
		for i := 0; i < n; i++ {
			fd := int(events[i].Fd)
			if fd == w.inotifyFd {
				w.drainInotify()
				if err := w.scan(); err != nil {
					log.Printf("scan %s: %v", inputDir, err)
				}
				continue
			}
			d, ok := w.byFD[fd]
			if !ok {
				continue
			}
			w.readDevice(d)
		}
	}
}

func (w *watcher) drainInotify() {
	var buf [4096]byte
	for {
		n, err := syscall.Read(w.inotifyFd, buf[:])
		if err != nil {
			if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK {
				return
			}
			if err == syscall.EINTR {
				continue
			}
			log.Printf("read inotify: %v", err)
			return
		}
		if n <= 0 {
			return
		}
	}
}

func (w *watcher) readDevice(d *device) {
	var buf [eventSize * eventBufferLen]byte
	for {
		n, err := syscall.Read(d.fd, buf[:])
		if err != nil {
			if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK {
				return
			}
			if err == syscall.EINTR {
				continue
			}
			w.removeDevice(d)
			return
		}
		if n == 0 {
			w.removeDevice(d)
			return
		}
		for offset := 0; offset+eventSize <= n; offset += eventSize {
			typ := binary.LittleEndian.Uint16(buf[offset+16 : offset+18])
			code := binary.LittleEndian.Uint16(buf[offset+18 : offset+20])
			value := int32(binary.LittleEndian.Uint32(buf[offset+20 : offset+24]))
			if typ == evKey {
				w.handleKey(d, code, value)
			}
		}
	}
}

func (w *watcher) handleKey(d *device, code uint16, value int32) {
	switch code {
	case keyLeftShift, keyRightShift:
		bit := uint8(leftShiftBit)
		if code == keyRightShift {
			bit = rightShiftBit
		}
		switch value {
		case 1:
			d.chord.press(bit, time.Now())
		case 0:
			if d.chord.release(bit) {
				w.queueToggle(d.path)
			}
		}
	default:
		if value == 1 {
			d.chord.interrupt()
		}
	}
}

func (w *watcher) queueToggle(path string) {
	select {
	case w.toggles <- path:
	default:
		log.Printf("toggle queue full; chord from %s ignored", path)
	}
}

func isKeyboard(fd int) bool {
	var evBits [4]byte
	if err := ioctl(fd, eviocgbit(0, uintptr(len(evBits))), evBits[:]); err != nil {
		return false
	}
	if evBits[evKey/8]&(1<<uint(evKey%8)) == 0 {
		return false
	}
	var keyBits [(keyMax + 7) / 8]byte
	if err := ioctl(fd, eviocgbit(evKey, uintptr(len(keyBits))), keyBits[:]); err != nil {
		return false
	}
	return keyBitSet(keyBits[:], keyLeftShift) && keyBitSet(keyBits[:], keyRightShift)
}

func keyBitSet(bits []byte, code int) bool {
	return bits[code/8]&(1<<uint(code%8)) != 0
}

func ioctl(fd int, req uintptr, buf []byte) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, uintptr(unsafe.Pointer(&buf[0])))
	if errno != 0 {
		return errno
	}
	return nil
}

func eviocgbit(ev, size uintptr) uintptr {
	return (2 << 30) | (size << 16) | (uintptr('E') << 8) | (0x20 + ev)
}

func main() {
	username := flag.String("user", "", "user whose kxkbrc Options are toggled")
	flag.Parse()
	if *username == "" {
		fmt.Fprintln(os.Stderr, "usage: caps-esc-toggle -user <name>")
		os.Exit(2)
	}
	t, err := newTarget(*username)
	if err != nil {
		log.Fatal(err)
	}
	toggles := make(chan string, 4)
	go func() {
		for path := range toggles {
			log.Printf("chord from %s", path)
			if err := t.toggle(); err != nil {
				log.Printf("toggle: %v", err)
			}
		}
	}()
	w, err := newWatcher(toggles)
	if err != nil {
		log.Fatal(err)
	}
	defer w.close()
	if len(w.devices) == 0 {
		log.Printf("no keyboard with both Shift keys found in %s", inputDir)
	}
	if err := w.run(); err != nil {
		log.Fatal(err)
	}
}
