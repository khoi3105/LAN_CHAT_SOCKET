package chat

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"lanchat/internal/discovery"
	"lanchat/internal/protocol"
	"lanchat/internal/ui"
)

// peerConn là một kết nối chat với một người.
type peerConn struct {
	name   string
	conn   net.Conn
	unread []string // tin nhắn đến khi người này không phải đối tác hiện tại
}

// Manager handles TCP chat connections, receiving messages, and active peer state.
type Manager struct {
	mu             sync.Mutex
	localName      string
	listener       net.Listener
	conns          map[string]*peerConn // tên -> kết nối
	current        string               // tên người đang chat cùng ("" = chưa chat với ai)
	onMsgCallback  func(sender, text string)
	onFileCallback func(conn net.Conn, filename string, size int64)
}

// NewManager creates a new chat manager instance.
func NewManager(localName string, onMsg func(sender, text string), onFile func(conn net.Conn, filename string, size int64)) *Manager {
	return &Manager{
		localName:      localName,
		conns:          make(map[string]*peerConn),
		onMsgCallback:  onMsg,
		onFileCallback: onFile,
	}
}

// StartServer starts the TCP listener and accepts incoming connections.
// If the requested port is already in use (e.g. running multiple instances on same machine),
// it automatically finds the next available port and returns it.
func (m *Manager) StartServer(port int) (int, error) {
	var ln net.Listener
	var err error
	actualPort := port

	// Tự động dò tìm cổng trống nếu cổng mong muốn đã bị chiếm
	for attempts := 0; attempts < 100; attempts++ {
		ln, err = net.Listen("tcp", fmt.Sprintf(":%d", actualPort))
		if err == nil {
			break
		}
		actualPort++
	}
	if err != nil {
		return 0, err
	}
	m.listener = ln

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return // listener đã đóng (Stop)
			}
			go m.handleConn(conn) // mỗi kết nối một goroutine
		}
	}()
	return actualPort, nil
}

// handleConn đọc dòng đầu tiên để biết kết nối này là CHAT hay FILE.
func (m *Manager) handleConn(conn net.Conn) {
	r := bufio.NewReader(conn) // giữ lại r, không tạo reader mới về sau

	// Chống treo khi ai đó kết nối mà không gửi gì / không bấm Enter
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	line, err := r.ReadString('\n')
	conn.SetReadDeadline(time.Time{}) // bỏ giới hạn cho phần chat sau

	if err != nil {
		conn.Close()
		return
	}
	line = strings.TrimRight(line, "\r\n")

	switch {
	case strings.HasPrefix(line, protocol.TypeChat+"|"):
		name := strings.TrimPrefix(line, protocol.TypeChat+"|")
		if name == "" {
			conn.Close()
			return
		}
		pc := &peerConn{name: name, conn: conn}

		m.mu.Lock()
		if old, ok := m.conns[name]; ok {
			old.conn.Close() // cùng tên kết nối lại: đóng kết nối cũ
		}
		m.conns[name] = pc
		if m.current == "" {
			m.current = name // P5: người gọi đầu tiên thành đối tác
		}
		isCurrent := m.current == name
		m.mu.Unlock()

		if isCurrent {
			ui.PrintAsync("[System] %s đã kết nối chat với bạn.", name)
		} else {
			ui.PrintAsync("[System] %s đã kết nối (đang chờ, bạn đang chat với người khác).", name)
		}
		m.readLoop(pc, r)

	case strings.HasPrefix(line, protocol.TypeFile+"|"):
		rest := strings.TrimPrefix(line, protocol.TypeFile+"|") // "report.pdf|12345"
		i := strings.LastIndex(rest, "|")
		if i <= 0 {
			conn.Close()
			return
		}
		filename := rest[:i]
		size, err := strconv.ParseInt(rest[i+1:], 10, 64)
		if err != nil || size < 0 {
			conn.Close()
			return
		}
		// bufConn: đọc qua r để không mất phần đầu file đã nằm trong buffer
		m.onFileCallback(&bufConn{Conn: conn, r: r}, filename, size)

	default: // "abc", "MSG|...", "BYE|"... gói đầu không hợp lệ
		conn.Close()
	}
}

// readLoop đọc liên tục các gói MSG/BYE từ một peer.
func (m *Manager) readLoop(pc *peerConn, r *bufio.Reader) {
	defer func() {
		pc.conn.Close()

		m.mu.Lock()
		// Chỉ dọn nếu map vẫn trỏ tới chính pc này,
		// tránh goroutine cũ đóng muộn xóa nhầm kết nối mới cùng tên.
		if existing, ok := m.conns[pc.name]; ok && existing == pc {
			delete(m.conns, pc.name)
			if m.current == pc.name {
				m.current = ""
			}
		}
		m.mu.Unlock()
	}()

	for {
		msgType, payload, err := protocol.ReadTCPMessage(r)
		if err != nil {
			// io.EOF khi peer tắt đột ngột, hoặc gói sai định dạng
			// Không báo "Mất kết nối" nếu chính mình tự đóng socket qua /leave hoặc Stop()
			if !errors.Is(err, net.ErrClosed) {
				ui.PrintAsync("[System] Mất kết nối với %s.", pc.name)
			}
			return
		}

		switch msgType {
		case protocol.TypeMsg:
			text := string(payload)

			m.mu.Lock()
			isCurrent := m.current == pc.name
			unreadCount := 0
			if !isCurrent {
				pc.unread = append(pc.unread, text)
				unreadCount = len(pc.unread)
			}
			m.mu.Unlock()

			// Gọi callback ngoài khóa để không giữ mutex lâu
			if isCurrent {
				if m.onMsgCallback != nil {
					m.onMsgCallback(pc.name, text)
				}
			} else {
				ui.PrintAsync("[System] Tin nhắn mới từ %s (%d chưa đọc).", pc.name, unreadCount)
			}

		case protocol.TypeBye:
			ui.PrintAsync("[System] %s đã rời phiên chat.", pc.name)
			return
		}
	}
}

// ConnectAndChat initiates a direct TCP chat connection to a peer.
func (m *Manager) ConnectAndChat(peer discovery.Peer) error {
	addr := net.JoinHostPort(peer.IP, strconv.Itoa(peer.TCPPort))
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return err
	}

	// Gửi handshake để bên kia biết mình là ai
	if _, err := conn.Write(protocol.EncodeChatHandshake(m.localName)); err != nil {
		conn.Close()
		return err
	}

	pc := &peerConn{name: peer.Name, conn: conn}

	m.mu.Lock()
	if old, ok := m.conns[peer.Name]; ok {
		old.conn.Close()
	}
	m.conns[peer.Name] = pc
	m.current = peer.Name
	m.mu.Unlock()

	ui.PrintLine("[System] Đã kết nối chat với %s.", peer.Name)
	go m.readLoop(pc, bufio.NewReader(conn))
	return nil
}

// SendMessage sends a text message to the currently active chat peer.
func (m *Manager) SendMessage(text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	pc, ok := m.conns[m.current]
	if m.current == "" || !ok {
		return errors.New("not connected to any peer")
	}
	_, err := pc.conn.Write(protocol.EncodeMessage(text))
	return err
}

// LeaveChat disconnects from the currently active peer cleanly.
func (m *Manager) LeaveChat() {
	m.mu.Lock()
	pc, ok := m.conns[m.current]
	if ok {
		delete(m.conns, pc.name)
	}
	m.current = ""
	m.mu.Unlock()

	if !ok {
		return
	}
	_, _ = pc.conn.Write(protocol.EncodeBye())
	pc.conn.Close() // readLoop của pc sẽ nhận lỗi và tự thoát
}

// Stop closes the server listener and any active connection.
func (m *Manager) Stop() {
	m.LeaveChat()
	if m.listener != nil {
		_ = m.listener.Close()
	}

	m.mu.Lock()
	for _, pc := range m.conns {
		_, _ = pc.conn.Write(protocol.EncodeBye())
		pc.conn.Close()
	}
	m.mu.Unlock()
}

// bufConn là một net.Conn nhưng đọc qua bufio.Reader,
// để không mất những byte reader đã đọc dư.
type bufConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufConn) Read(p []byte) (int, error) {
	return c.r.Read(p)
}
