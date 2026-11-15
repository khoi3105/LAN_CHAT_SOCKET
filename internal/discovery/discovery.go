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
	peers    map[string]Peer // key: Name
	stopChan chan struct{}

	onPeerJoin  func(p Peer)      // Callback khi phát hiện người mới online
	onPeerLeave func(name string) // Callback khi có người offline
}

// NewService creates a new discovery service instance.
func NewService(name string, tcpPort int, onJoin func(p Peer), onLeave func(name string)) *Service {
	return &Service{
		name:        name,
		tcpPort:     tcpPort,
		status:      "online",
		peers:       make(map[string]Peer),
		stopChan:    make(chan struct{}),
		onPeerJoin:  onJoin,
		onPeerLeave: onLeave,
	}
}

// broadcastLoop phát gói tin HELLO mỗi 3 giây đến 255.255.255.255:9999
func (s *Service) broadcastLoop() {
	broadcastAddr, err := net.ResolveUDPAddr("udp4", fmt.Sprintf("255.255.255.255:%d", discoveryPort))
	if err != nil {
		return
	}

	conn, err := net.DialUDP("udp4", nil, broadcastAddr)
	if err != nil {
		return
	}
	defer conn.Close()

	// Goroutine đóng socket khi tắt service
	go func() {
		<-s.stopChan
		conn.Close()
	}()

	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	sendHello := func() {
		s.mu.RLock()
		currentStatus := s.status
		s.mu.RUnlock()

		msg := protocol.EncodeHello(s.name, s.tcpPort, currentStatus)
		_ = conn.SetWriteDeadline(time.Now().Add(500 * time.Millisecond))
		_, _ = conn.Write([]byte(msg))
	}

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
func (s *Service) listenLoop(conn *net.UDPConn) {
	defer conn.Close()

	// Goroutine đóng conn khi ứng dụng dừng để unblock hàm ReadFromUDP
	go func() {
		<-s.stopChan
		conn.Close()
	}()

	buf := make([]byte, 1024)
	for {
		n, remoteAddr, err := conn.ReadFromUDP(buf)
		if err != nil {
			select {
			case <-s.stopChan:
				return // Thoát mượt mà khi dừng ứng dụng
			default:
				time.Sleep(10 * time.Millisecond)
				continue
			}
		}

		rawMsg := string(buf[:n])
		// Giải mã gói tin HELLO|<name>|<tcp_port>|<status>
		packet, err := protocol.DecodeHello(rawMsg)
		if err != nil {
			continue
		}

		// Lọc bỏ gói tin của chính mình
		if packet.Name == s.name {
			continue
		}
		s.mu.Lock()
		_, exists := s.peers[packet.Name]
		p := Peer{
			Name:     packet.Name,
			IP:       remoteAddr.IP.String(), // Lấy IP của máy gửi
			TCPPort:  packet.TCPPort,
			Status:   packet.Status,
			LastSeen: time.Now(),
		}
		s.peers[packet.Name] = p
		s.mu.Unlock()

		if !exists && s.onPeerJoin != nil {
			s.onPeerJoin(p)
		}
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
			var expiredPeers []string
			for key, peer := range s.peers {
				if time.Since(peer.LastSeen) > 10*time.Second {
					delete(s.peers, key)
					expiredPeers = append(expiredPeers, peer.Name)
				}
			}
			s.mu.Unlock()

			if s.onPeerLeave != nil {
				for _, name := range expiredPeers {
					s.onPeerLeave(name)
				}
			}

		case <-s.stopChan:
			return
		}
	}
}

// Start begins the UDP broadcasting, listening, and cleanup goroutines.
func (s *Service) Start() error {
	lc := net.ListenConfig{
		Control: func(network, address string, c syscall.RawConn) error {
			return c.Control(func(fd uintptr) {
				_ = syscall.SetsockoptInt(syscall.Handle(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
			})
		},
	}

	// Mở socket UDP ngay tại Start để báo lỗi cho main nếu cổng không thể mở
	pc, err := lc.ListenPacket(context.Background(), "udp4", fmt.Sprintf(":%d", discoveryPort))
	if err != nil {
		return fmt.Errorf("không thể mở cổng lắng nghe UDP %d: %w", discoveryPort, err)
	}

	conn := pc.(*net.UDPConn)

	go s.broadcastLoop()
	go s.listenLoop(conn)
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
