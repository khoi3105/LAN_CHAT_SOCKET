package discovery

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"sort"
	"sync"
	"syscall"
	"time"

	"lanchat/internal/protocol"
)

const discoveryPort = 9999

// Peer represents a discovered peer on the local network
type Peer struct {
	Name       string
	IP         string
	TCPPort    int
	Status     string // "online" or "away"
	LastSeen   time.Time
	InstanceID string // ID phiên chạy của node (ngăn chặn loopback và phân biệt trùng tên)
}

// DisplayName returns Name#InstanceID if InstanceID is present, else Name.
func (p Peer) DisplayName() string {
	if p.InstanceID != "" {
		return fmt.Sprintf("%s#%s", p.Name, p.InstanceID)
	}
	return p.Name
}

// Service manages UDP peer broadcasting, listening, and peer table expiration.
type Service struct {
	mu         sync.RWMutex
	name       string
	tcpPort    int
	status     string
	instanceID string
	peers      map[string]Peer // key: InstanceID (hoặc Name nếu bản cũ không có InstanceID)
	stopChan   chan struct{}

	onPeerJoin  func(p Peer)      // Callback khi phát hiện người mới online
	onPeerLeave func(name string) // Callback khi có người offline
}

func generateInstanceID() string {
	b := make([]byte, 2)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%04x", time.Now().UnixNano()&0xffff)
	}
	return hex.EncodeToString(b)
}

// NewService creates a new discovery service instance.
func NewService(name string, tcpPort int, onJoin func(p Peer), onLeave func(name string)) *Service {
	return &Service{
		name:        name,
		tcpPort:     tcpPort,
		status:      "online",
		instanceID:  generateInstanceID(),
		peers:       make(map[string]Peer),
		stopChan:    make(chan struct{}),
		onPeerJoin:  onJoin,
		onPeerLeave: onLeave,
	}
}

// InstanceID trả về chuỗi ID ngẫu nhiên của Service
func (s *Service) InstanceID() string {
	return s.instanceID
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

		msg := protocol.EncodeHello(s.name, s.tcpPort, currentStatus, s.instanceID)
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

		// Giải mã gói tin HELLO|<name>|<tcp_port>|<status>|[instance_id]
		packet, err := protocol.DecodeHello(rawMsg)
		if err != nil {
			continue
		}

		// 1. Lọc bỏ gói tin của chính mình
		if packet.InstanceID != "" && packet.InstanceID == s.instanceID {
			continue
		}
		if packet.InstanceID == "" && packet.Name == s.name {
			continue
		}

		// 2. Dùng InstanceID làm key duy nhất để gom các gói từ nhiều card mạng của cùng 1 máy,
		// đồng thời giữ riêng biệt nếu 2 máy khác nhau vô tình đặt trùng tên.
		peerKey := packet.InstanceID
		if peerKey == "" {
			peerKey = packet.Name
		}

		s.mu.Lock()
		existing, exists := s.peers[peerKey]
		p := Peer{
			Name:       packet.Name,
			IP:         remoteAddr.IP.String(), // Lấy IP thực của máy gửi
			TCPPort:    packet.TCPPort,
			Status:     packet.Status,
			LastSeen:   time.Now(), // Cập nhật nhịp tim mới nhất
			InstanceID: packet.InstanceID,
		}

		// Multi-NIC: Nếu đã có IP LAN hợp lệ (không phải loopback 127.0.0.1) mà gói mới đến từ loopback, giữ IP LAN
		if exists && existing.IP != "" && existing.IP != "127.0.0.1" && p.IP == "127.0.0.1" {
			p.IP = existing.IP
		}

		s.peers[peerKey] = p
		s.mu.Unlock()

		// Nếu đây là peer mới:
		if !exists {
			// Bắn ngay 1 gói HELLO trực tiếp tới IP của người vừa tìm thấy (Unicast Reply)
			go func(targetIP string) {
				targetAddr, err := net.ResolveUDPAddr("udp4", fmt.Sprintf("%s:%d", targetIP, discoveryPort))
				if err != nil {
					return
				}
				s.mu.RLock()
				curStatus := s.status
				s.mu.RUnlock()

				replyMsg := protocol.EncodeHello(s.name, s.tcpPort, curStatus, s.instanceID)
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
					expiredPeers = append(expiredPeers, peer.DisplayName())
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

// GetOnlinePeers returns a slice of currently active peers sorted deterministically.
func (s *Service) GetOnlinePeers() []Peer {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]Peer, 0, len(s.peers))
	for _, p := range s.peers {
		result = append(result, p)
	}

	sort.Slice(result, func(i, j int) bool {
		if result[i].Name == result[j].Name {
			return result[i].InstanceID < result[j].InstanceID
		}
		return result[i].Name < result[j].Name
	})
	return result
}

// SetTCPPort cập nhật cổng TCP thực tế đang lắng nghe
func (s *Service) SetTCPPort(port int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tcpPort = port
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
