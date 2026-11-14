package discovery

import (
	"context"
	"fmt"
	"net"
	"sync"
	"syscall"
	"time"

	"lanchat/internal/protocol"
)

const discoveryPort = 9999

// Peer represents a discovered peer on the local network
type Peer struct {
	Name     string
	IP       string
	TCPPort  int
	Status   string // "online" or "away"
	LastSeen time.Time
}

// Service manages UDP peer broadcasting, listening, and peer table expiration.
type Service struct {
	mu       sync.RWMutex
	name     string
	tcpPort  int
	status   string
	peers    map[string]Peer // key: Name hoặc IP
	stopChan chan struct{}
}

// NewService creates a new discovery service instance.
func NewService(name string, tcpPort int) *Service {
	return &Service{
		name:     name,
		tcpPort:  tcpPort,
		status:   "online",
		peers:    make(map[string]Peer),
		stopChan: make(chan struct{}),
	}
}

// broadcastLoop phát gói tin HELLO mỗi 3 giây đến 255.255.255.255:9999
func (s *Service) broadcastLoop() {
	broadcastAddr, err := net.ResolveUDPAddr("udp4", fmt.Sprintf("255.255.255.255:%d", discoveryPort))
	if err != nil {
		fmt.Printf("[Broadcast] Lỗi resolve địa chỉ broadcast: %v\n", err)
		return
	}

	conn, err := net.DialUDP("udp4", nil, broadcastAddr)
	if err != nil {
		fmt.Printf("[Broadcast] Lỗi kết nối UDP: %v\n", err)
		return
	}
	defer conn.Close()

	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	// Hàm phụ để đóng gói và bắn tin
	sendHello := func() {
		s.mu.RLock()
		currentStatus := s.status
		s.mu.RUnlock()

		msg := protocol.EncodeHello(s.name, s.tcpPort, currentStatus)
		_, _ = conn.Write([]byte(msg))
	}

	// Bắn ngay 1 gói tin đầu tiên khi vừa bật app
	sendHello()

	for {
		select {
		case <-ticker.C:
			sendHello()
		case <-s.stopChan:
			return
		}
	}
}

// listenLoop lắng nghe UDP cổng 9999 và cập nhật s.peers
func (s *Service) listenLoop() {
	// Cấu hình SO_REUSEADDR để nhiều terminal trên cùng 1 máy tính có thể mở chung cổng UDP 9999
	lc := net.ListenConfig{
		Control: func(network, address string, c syscall.RawConn) error {
			return c.Control(func(fd uintptr) {
				_ = syscall.SetsockoptInt(syscall.Handle(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
			})
		},
	}

	pc, err := lc.ListenPacket(context.Background(), "udp4", fmt.Sprintf(":%d", discoveryPort))
	if err != nil {
		fmt.Printf("[Listener] Lỗi lắng nghe UDP: %v\n", err)
		return
	}
	defer pc.Close()

	conn := pc.(*net.UDPConn)

	// Khi ứng dụng gọi Stop(), s.stopChan đóng lại -> đóng conn để giải phóng ReadFromUDP
	go func() {
		<-s.stopChan
		conn.Close()
	}()

	buf := make([]byte, 1024)
	for {
		// 1. Đọc gói tin UDP đến
		n, remoteAddr, err := conn.ReadFromUDP(buf)
		if err != nil {
			select {
			case <-s.stopChan:
				return
			default:
				return
			}
		}

		rawMsg := string(buf[:n])

		// 2. Giải mã gói tin HELLO|<name>|<tcp_port>|<status>
		packet, err := protocol.DecodeHello(rawMsg)
		if err != nil {
			continue
		}

		// 3. Lọc bỏ gói tin do chính mình phát ra
		if packet.Name == s.name {
			continue
		}

		// 4. Lưu / Cập nhật vào danh bạ an toàn luồng (Write Lock)
		s.mu.Lock()
		s.peers[packet.Name] = Peer{
			Name:     packet.Name,
			IP:       remoteAddr.IP.String(), // Lấy IP thực của máy gửi
			TCPPort:  packet.TCPPort,
			Status:   packet.Status,
			LastSeen: time.Now(),             // Cập nhật nhịp tim mới nhất
		}
		s.mu.Unlock()
	}
}

// cleanupLoop quét danh bạ định kỳ mỗi giây để xóa peer quá hạn 10s
func (s *Service) cleanupLoop() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			s.mu.Lock()
			for key, peer := range s.peers {
				if time.Since(peer.LastSeen) > 10*time.Second {
					delete(s.peers, key)
				}
			}
			s.mu.Unlock()
		case <-s.stopChan:
			return
		}
	}
}

// Start begins the UDP broadcasting, listening, and cleanup goroutines.
func (s *Service) Start() error {
	go s.broadcastLoop()
	go s.listenLoop()
	go s.cleanupLoop()
	return nil
}

// GetOnlinePeers returns a slice of currently active peers.
func (s *Service) GetOnlinePeers() []Peer {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]Peer, 0, len(s.peers))
	for _, p := range s.peers {
		result = append(result, p)
	}
	return result
}

// SetStatus updates the local peer's status ("online" / "away").
func (s *Service) SetStatus(status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = status
}

// Stop gracefully shuts down discovery routines.
func (s *Service) Stop() {
	select {
	case <-s.stopChan:
		// already closed
	default:
		close(s.stopChan)
	}
}
