package discovery

import (
	"sync"
	"time"
)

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
	mu          sync.RWMutex
	name        string
	tcpPort     int
	status      string
	peers       map[string]Peer // key: IP hoặc Name
	stopChan    chan struct{}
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

// Start begins the UDP broadcasting, listening, and cleanup goroutines.
func (s *Service) Start() error {
	// TODO: Lập trình UDP Discovery
	// 1. Chạy goroutine broadcast gói tin UDP HELLO định kỳ mỗi 3 giây đến địa chỉ 255.255.255.255:9999.
	//    (Dùng net.DialUDP hoặc net.ListenUDP kết hợp net.UDPAddr).
	// 2. Chạy goroutine lắng nghe UDP trên cổng 9999 (net.ListenUDP).
	//    - Nhận gói tin, giải mã bằng protocol.DecodeHello().
	//    - Bỏ qua gói tin do chính máy mình gửi (kiểm tra tên hoặc IP+Port).
	//    - Cập nhật thông tin peer vào s.peers (cần khóa s.mu.Lock()).
	// 3. Chạy goroutine kiểm tra peer timeout:
	//    - Chạy ticker mỗi giây, xóa các peer có time.Since(p.LastSeen) > 10*time.Second.
	return nil
}

// GetOnlinePeers returns a slice of currently active peers.
func (s *Service) GetOnlinePeers() []Peer {
	// TODO:
	// Khóa s.mu.RLock(), duyệt map s.peers và gom vào slice []Peer rồi trả về.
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
	// TODO: Cập nhật s.status an toàn luồng (s.mu.Lock())
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = status
}

// Stop gracefully shuts down discovery routines.
func (s *Service) Stop() {
	// TODO: Đóng stopChan để các goroutine dừng lại
	select {
	case <-s.stopChan:
		// already closed
	default:
		close(s.stopChan)
	}
}
