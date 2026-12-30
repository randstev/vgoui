package platform

import (
	"encoding/binary"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"

	"golang.org/x/sys/unix"
)

// The wire of Wayland: messages over a Unix socket, files along with them.
// A message is the id of an object, the number of a request or an event of
// its interface, and the arguments in words of 4 bytes. There is no library
// under it: what would be in C with libwayland-client is here.

// wlFd is an argument: a file to send. It is closed once sent.
type wlFd int

// wlFixed is an argument: a number with 8 bits after the point
type wlFixed float64

// wlMsg is an event, read by its handler argument by argument
type wlMsg struct {
	op   int
	data []byte
	conn *wlConn
}

func (m *wlMsg) u32() uint32 {
	if len(m.data) < 4 {
		m.data = nil
		return 0
	}
	v := binary.NativeEndian.Uint32(m.data)
	m.data = m.data[4:]
	return v
}

func (m *wlMsg) int() int { return int(int32(m.u32())) }

func (m *wlMsg) fixed() float64 { return float64(int32(m.u32())) / 256 }

// bytes is an array
func (m *wlMsg) bytes() []byte {
	n := int(m.u32())
	if n < 0 || n > len(m.data) {
		m.data = nil
		return nil
	}
	b := m.data[:n]
	m.data = m.data[min((n+3)&^3, len(m.data)):]
	return b
}

// str is a string, "" for none
func (m *wlMsg) str() string {
	b := m.bytes()
	if len(b) == 0 {
		return ""
	}
	return string(b[:len(b)-1])
}

// fd is a file that came with the event, -1 for none. The handler takes it
// first of all, before it calls anything that may read events.
func (m *wlMsg) fd() int {
	c := m.conn
	if len(c.inFds) == 0 {
		return -1
	}
	fd := c.inFds[0]
	c.inFds = c.inFds[1:]
	return fd
}

// wlConn is a connection to a compositor
type wlConn struct {
	fd       int
	out      []byte
	outFds   []int
	in       []byte
	inFds    []int
	nextID   uint32
	freeIDs  []uint32
	handlers map[uint32]func(m *wlMsg)
	err      error
}

// wlFirstServerID: the ids from here on are of the objects the compositor makes
const wlFirstServerID = 0xFF000000

func wlDial() (*wlConn, error) {
	name := os.Getenv("WAYLAND_DISPLAY")
	if s := os.Getenv("WAYLAND_SOCKET"); s != "" { // a connection made by who started the program
		fd, err := strconv.Atoi(s)
		if err != nil {
			return nil, err
		}
		os.Unsetenv("WAYLAND_SOCKET")
		unix.CloseOnExec(fd)
		return newWlConn(fd), nil
	}
	if name == "" {
		name = "wayland-0"
	}
	if !filepath.IsAbs(name) {
		dir := os.Getenv("XDG_RUNTIME_DIR")
		if dir == "" {
			return nil, &net.AddrError{Err: "no XDG_RUNTIME_DIR", Addr: name}
		}
		name = filepath.Join(dir, name)
	}
	fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	if err := unix.Connect(fd, &unix.SockaddrUnix{Name: name}); err != nil {
		unix.Close(fd)
		return nil, err
	}
	return newWlConn(fd), nil
}

func newWlConn(fd int) *wlConn {
	c := &wlConn{fd: fd, nextID: 2, handlers: map[uint32]func(m *wlMsg){}}
	c.handlers[1] = func(m *wlMsg) { // wl_display
		switch m.op {
		case 0: // error
			obj, code := m.u32(), m.u32()
			c.err = fmt.Errorf("wayland: error %d of object %d: %s", code, obj, m.str())
		case 1: // delete_id
			id := m.u32()
			delete(c.handlers, id)
			c.freeIDs = append(c.freeIDs, id)
		}
	}
	return c
}

// new makes an id for an object; its events go to h
func (c *wlConn) new(h func(m *wlMsg)) uint32 {
	id := c.nextID
	if n := len(c.freeIDs); n > 0 {
		id = c.freeIDs[n-1]
		c.freeIDs = c.freeIDs[:n-1]
	} else {
		c.nextID++
	}
	if h == nil {
		h = func(*wlMsg) {}
	}
	c.handlers[id] = h
	return id
}

// req sends a request; it goes with the next flush
func (c *wlConn) req(id uint32, op int, args ...any) {
	at := len(c.out)
	word := func(v uint32) { c.out = binary.NativeEndian.AppendUint32(c.out, v) }
	word(id)
	word(0)
	for _, a := range args {
		switch v := a.(type) {
		case uint32:
			word(v)
		case int:
			word(uint32(int32(v)))
		case wlFixed:
			word(uint32(int32(v * 256)))
		case string:
			word(uint32(len(v) + 1))
			c.out = append(c.out, v...)
			for pad := 4 - len(v)%4; pad > 0; pad-- {
				c.out = append(c.out, 0)
			}
		case wlFd:
			c.outFds = append(c.outFds, int(v))
		default:
			panic("wayland: an argument of an unknown type")
		}
	}
	size := len(c.out) - at
	binary.NativeEndian.PutUint32(c.out[at+4:], uint32(size)<<16|uint32(op))
	if len(c.out) > 16<<10 || len(c.outFds) > 16 {
		c.flush()
	}
}

// flush sends the requests made so far
func (c *wlConn) flush() {
	for len(c.out) > 0 && c.err == nil {
		var oob []byte
		if len(c.outFds) > 0 {
			oob = unix.UnixRights(c.outFds...)
		}
		n, err := unix.SendmsgN(c.fd, c.out, oob, nil, unix.MSG_NOSIGNAL|unix.MSG_DONTWAIT)
		switch err {
		case nil:
			for _, fd := range c.outFds {
				unix.Close(fd)
			}
			c.outFds = c.outFds[:0]
			c.out = c.out[:copy(c.out, c.out[n:])]
		case unix.EINTR:
		case unix.EAGAIN: // its buffer is full: until it has read some
			unix.Poll([]unix.PollFd{{Fd: int32(c.fd), Events: unix.POLLOUT}}, 1000)
		default:
			c.read() // it may have told why
			if c.err == nil {
				c.err = fmt.Errorf("wayland: %w", err)
			}
		}
	}
}

// read reads what has come, without waiting
func (c *wlConn) read() {
	buf := make([]byte, 16<<10)
	oob := make([]byte, unix.CmsgSpace(28*4))
	for c.err == nil {
		n, oobn, _, _, err := unix.Recvmsg(c.fd, buf, oob, unix.MSG_DONTWAIT|unix.MSG_CMSG_CLOEXEC)
		if err == unix.EINTR {
			continue
		}
		if err == unix.EAGAIN {
			return
		}
		if err == nil && n == 0 {
			err = unix.EPIPE
		}
		if err != nil {
			if !c.saidWhy() {
				c.err = fmt.Errorf("wayland: the compositor is gone: %w", err)
			}
			return
		}
		if msgs, err := unix.ParseSocketControlMessage(oob[:oobn]); err == nil {
			for i := range msgs {
				if fds, err := unix.ParseUnixRights(&msgs[i]); err == nil {
					c.inFds = append(c.inFds, fds...)
				}
			}
		}
		c.in = append(c.in, buf[:n]...)
	}
}

// saidWhy looks for the error of the compositor in what was read before
// the connection broke
func (c *wlConn) saidWhy() bool {
	for rest := c.in; len(rest) >= 8; {
		size := int(binary.NativeEndian.Uint32(rest[4:]) >> 16)
		if size < 8 || size > len(rest) {
			break
		}
		if binary.NativeEndian.Uint32(rest) == 1 && binary.NativeEndian.Uint32(rest[4:])&0xFFFF == 0 {
			c.handlers[1](&wlMsg{op: 0, data: rest[8:size], conn: c})
			return true
		}
		rest = rest[size:]
	}
	return false
}

// dispatch hands the events that have come to their handlers. A handler
// may call it too (a nested event loop): each event is taken off first.
func (c *wlConn) dispatch() {
	c.read()
	for c.err == nil && len(c.in) >= 8 {
		id := binary.NativeEndian.Uint32(c.in)
		w := binary.NativeEndian.Uint32(c.in[4:])
		size := int(w >> 16)
		if size < 8 {
			c.err = fmt.Errorf("wayland: a broken event")
			return
		}
		if size > len(c.in) {
			return
		}
		data := append([]byte(nil), c.in[8:size]...)
		c.in = c.in[:copy(c.in, c.in[size:])]
		if h := c.handlers[id]; h != nil {
			h(&wlMsg{op: int(w & 0xFFFF), data: data, conn: c})
		}
	}
}

// wait waits for an event, not longer than ms milliseconds
func (c *wlConn) wait(ms int) {
	c.flush()
	unix.Poll([]unix.PollFd{{Fd: int32(c.fd), Events: unix.POLLIN}}, ms)
}

// roundtrip waits until the compositor has done all that was asked
func (c *wlConn) roundtrip() {
	done := false
	cb := c.new(func(*wlMsg) { done = true })
	c.req(1, 0, cb) // sync
	for !done && c.err == nil {
		c.wait(1000)
		c.dispatch()
	}
}

func (c *wlConn) close() { unix.Close(c.fd) }
