package chat

import (
	"bufio"
	"errors"
	"lanchat/internal/discovery"
	"lanchat/internal/protocol"
	"lanchat/internal/transport"
	"lanchat/internal/ui"
	"net"
	"sync"
)

type peerConn struct {
	name   string
	conn   net.Conn
	unread []string // tin nhắn đến khi người này không phải đối tác hiện tại
}

type Manager struct {
	mu            sync.Mutex
	localName     string
	conns         map[string]*peerConn // tên hiển thị (DisplayName) -> kết nối
	current       string               // tên người đang chat cùng ("" = chưa chat với ai)
	onMsgCallback func(sender, text string)
}

func NewManager(localName string, onMsg func(sender, text string), onFile func(conn net.Conn, filename string, size int64)) *Manager {
	return &Manager{
		localName:     localName,
		conns:         make(map[string]*peerConn),
		onMsgCallback: onMsg,
	}
}

func (m *Manager) HandleIncoming(name string, conn net.Conn, r *bufio.Reader) {
	pc := &peerConn{name: name, conn: conn}

	m.mu.Lock()
	if old, ok := m.conns[name]; ok {
		old.conn.Close() // cùng tên kết nối lại: đóng kết nối cũ
	}
	m.conns[name] = pc
	if m.current == "" {
		m.current = name // người gọi đầu tiên thành đối tác
	}
	isCurrent := m.current == name
	m.mu.Unlock()
	if isCurrent {
		ui.PrintAsync("[System] %s đã kết nối chat với bạn.", name)
	} else {
		ui.PrintAsync("[System] %s đã kết nối trong nền.", name)
	}
	m.readLoop(pc, r)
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
	peerName := peer.DisplayName()

	m.mu.Lock()
	pc, alreadyConnected := m.conns[peerName]

	// case 1: already connected
	if alreadyConnected {
		m.current = peerName
		unreadMessages := pc.unread
		pc.unread = nil
		m.mu.Unlock()

		ui.PrintLine("[System] Đã chuyển sang chat với %s (%d tin chưa đọc):", peerName, len(unreadMessages))
		for _, msg := range unreadMessages {
			ui.PrintLine("[%s]: %s", peerName, msg)
		}
		return nil
	}
	m.mu.Unlock()

	// case 2: not connected to any peer yet
	conn, err := transport.Dial(peer.IP, peer.TCPPort, protocol.EncodeChatHandshake(m.localName))
	if err != nil {
		return err
	}
	newPC := &peerConn{name: peerName, conn: conn}
	m.mu.Lock()
	m.conns[peerName] = newPC
	m.current = peerName
	m.mu.Unlock()

	ui.PrintLine("[System] Đã kết nối chat với %s.", peerName)
	go m.readLoop(newPC, bufio.NewReader(conn))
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

// Stop every chats
func (m *Manager) Close() {
	m.LeaveChat()
	m.mu.Lock()
	for _, pc := range m.conns {
		_, _ = pc.conn.Write(protocol.EncodeBye())
		pc.conn.Close()
	}
	m.mu.Unlock()
}

func (m *Manager) CurrentPeer() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.current
}
