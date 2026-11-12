package chat

import (
	"errors"
	"net"
	"sync"

	"lanchat/internal/discovery"
)

// Manager handles TCP chat connections, receiving messages, and active peer state.
type Manager struct {
	mu             sync.Mutex
	localName      string
	listener       net.Listener
	activeConn     net.Conn
	activePeer     *discovery.Peer
	onMsgCallback  func(sender, text string)
	onFileCallback func(conn net.Conn, filename string, size int64)
}

// NewManager creates a new chat manager instance.
func NewManager(localName string, onMsg func(sender, text string), onFile func(conn net.Conn, filename string, size int64)) *Manager {
	return &Manager{
		localName:      localName,
		onMsgCallback:  onMsg,
		onFileCallback: onFile,
	}
}

// StartServer starts the TCP listener and accepts incoming connections.
func (m *Manager) StartServer(port int) error {
	// TODO: Lập trình TCP Acceptor
	// 1. Khởi tạo TCP listener bằng net.Listen("tcp", fmt.Sprintf(":%d", port)).
	// 2. Chạy goroutine vòng lặp AcceptLoop:
	//    - conn, err := m.listener.Accept()
	//    - Đọc dòng đầu tiên (dùng bufio.NewReader(conn).ReadString('\n')) để phân loại:
	//        * Nếu bắt đầu bằng "CHAT|": bàn giao kết nối cho goroutine xử lý tin nhắn chat.
	//        * Nếu bắt đầu bằng "FILE|": bàn giao kết nối cho File Receiver Goroutine (qua m.onFileCallback).
	return nil
}

// ConnectAndChat initiates a direct TCP chat connection to a peer.
func (m *Manager) ConnectAndChat(peer discovery.Peer) error {
	// TODO: Lập trình TCP Client
	// 1. Kiểm tra xem có đang chat với ai không, nếu có thì thông báo hoặc ngắt kết nối cũ.
	// 2. Tạo kết nối TCP đến peer.IP:peer.TCPPort bằng net.Dial("tcp", ...).
	// 3. Gửi gói tin bắt tay handshake: protocol.EncodeChatHandshake(m.localName).
	// 4. Lưu kết nối vào m.activeConn và chạy goroutine đọc tin nhắn đến (ReadLoop).
	return errors.New("not implemented")
}

// SendMessage sends a text message to the currently active chat peer.
func (m *Manager) SendMessage(text string) error {
	// TODO:
	// 1. Khóa m.mu.Lock().
	// 2. Kiểm tra m.activeConn có tồn tại không.
	// 3. Đóng gói tin nhắn bằng protocol.EncodeMessage(text).
	// 4. Ghi dữ liệu vào m.activeConn.Write(...).
	return errors.New("not connected to any peer")
}

// LeaveChat disconnects from the currently active peer cleanly.
func (m *Manager) LeaveChat() {
	// TODO:
	// 1. Gửi thông báo BYE: protocol.EncodeBye().
	// 2. Đóng m.activeConn.
	// 3. Đặt m.activeConn = nil và m.activePeer = nil.
}

// Stop closes the server listener and any active connection.
func (m *Manager) Stop() {
	m.LeaveChat()
	if m.listener != nil {
		_ = m.listener.Close()
	}
}
