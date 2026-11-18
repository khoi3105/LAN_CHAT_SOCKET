package discovery

import (
	"context"
	"fmt"
	"net"
	"sync"
	"syscall"
	"time"
	"sort"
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

// getBroadcastTargets tìm tất cả địa chỉ broadcast khả dụng (cả toàn cầu 255.255.255.255 và từng card mạng con)
// Giúp tránh lỗi gói tin bị đi nhầm vào card mạng ảo (VMware, VirtualBox, WSL) thay vì card Wi-Fi thật.
func (s *Service) getBroadcastTargets() []*net.UDPAddr {
	var targets []*net.UDPAddr
	if global, err := net.ResolveUDPAddr("udp4", fmt.Sprintf("255.255.255.255:%d", discoveryPort)); err == nil {
		targets = append(targets, global)
	}

	ifaces, err := net.Interfaces()
	if err != nil {
		return targets
	}

	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok || ipNet.IP.To4() == nil {
				continue
			}
			ip := ipNet.IP.To4()
			mask := ipNet.Mask
			bcast := make(net.IP, 4)
			for i := 0; i < 4; i++ {
				bcast[i] = ip[i] | ^mask[i]
			}
			if addr, err := net.ResolveUDPAddr("udp4", fmt.Sprintf("%s:%d", bcast.String(), discoveryPort)); err == nil {
				targets = append(targets, addr)
			}
		}
	}
	return targets
}

// broadcastLoop phát gói tin HELLO mỗi 3 giây đến tất cả dải mạng
func (s *Service) broadcastLoop() {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	sendHello := func() {
		s.mu.RLock()
		currentStatus := s.status
		s.mu.RUnlock()

		msg := protocol.EncodeHello(s.name, s.tcpPort, currentStatus)
		targets := s.getBroadcastTargets()

		for _, target := range targets {
			conn, err := net.DialUDP("udp4", nil, target)
			if err != nil {
				continue
			}
			_ = conn.SetWriteDeadline(time.Now().Add(100 * time.Millisecond))
			_, _ = conn.Write([]byte(msg))
			conn.Close()
		}
	}

	// Bắn gói tin đầu tiên ngay khi vừa khởi động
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

		// Cập nhật vào danh bạ an toàn luồng
		s.mu.Lock()
		_, exists := s.peers[packet.Name]
		p := Peer{
			Name:     packet.Name,
			IP:       remoteAddr.IP.String(), // Lấy IP thực của máy gửi
			TCPPort:  packet.TCPPort,
			Status:   packet.Status,
			LastSeen: time.Now(),             // Cập nhật nhịp tim mới nhất
		}
		s.peers[packet.Name] = p
		s.mu.Unlock()

		// Nếu đây là peer mới:
		if !exists {
			// Bắn ngay 1 gói HELLO trực tiếp tới IP của người vừa tìm thấy (Unicast Reply)
			// Vừa giúp người kia thấy mình ngay lập tức, vừa vượt qua bộ lọc tiết kiệm pin (broadcast filter) của Android!
			go func(targetIP string) {
				targetAddr, err := net.ResolveUDPAddr("udp4", fmt.Sprintf("%s:%d", targetIP, discoveryPort))
				if err != nil {
					return
				}
				s.mu.RLock()
				curStatus := s.status
				s.mu.RUnlock()

				replyMsg := protocol.EncodeHello(s.name, s.tcpPort, curStatus)
				rConn, err := net.DialUDP("udp4", nil, targetAddr)
				if err == nil {
					_ = rConn.SetWriteDeadline(time.Now().Add(200 * time.Millisecond))
					_, _ = rConn.Write([]byte(replyMsg))
					rConn.Close()
				}
			}(remoteAddr.IP.String())

			// Kích hoạt callback thông báo ra ngoài
			if s.onPeerJoin != nil {
				s.onPeerJoin(p)
			}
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

			// Kích hoạt callback ngoài khóa khi có peer offline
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
				_ = setReuseAddr(fd)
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

	// Vì result đang là map (duyệt ngẫu nhiên) nên cần sort để cố định số thứ tự
	sort.Slice(result, func(i, j int) bool{
		return result[i].Name < result[j].Name
	})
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
