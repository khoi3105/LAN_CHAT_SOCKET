package discovery

import (
	"testing"
	"time"
)

func TestService_DuplicateNamesWithInstanceID(t *testing.T) {
	svc := NewService("Bob", 5000, nil, nil)

	p1 := Peer{
		Name:       "Alice",
		IP:         "192.168.1.10",
		TCPPort:    5000,
		Status:     "online",
		InstanceID: "a1b2",
		LastSeen:   time.Now(),
	}
	p2 := Peer{
		Name:       "Alice",
		IP:         "192.168.1.20",
		TCPPort:    5000,
		Status:     "online",
		InstanceID: "f3c8",
		LastSeen:   time.Now(),
	}

	svc.mu.Lock()
	svc.peers[p1.InstanceID] = p1
	svc.peers[p2.InstanceID] = p2
	svc.mu.Unlock()

	peers := svc.GetOnlinePeers()
	if len(peers) != 2 {
		t.Fatalf("Mong đợi 2 peer cùng tên nhưng khác InstanceID, thực tế: %d", len(peers))
	}

	if peers[0].DisplayName() != "Alice#a1b2" || peers[1].DisplayName() != "Alice#f3c8" {
		t.Errorf("DisplayName không đúng: %s và %s", peers[0].DisplayName(), peers[1].DisplayName())
	}
}

func TestService_MultiNICDeduplication(t *testing.T) {
	svc := NewService("Bob", 5000, nil, nil)

	// Gói 1 từ card Wi-Fi
	p1 := Peer{
		Name:       "Alice",
		IP:         "192.168.1.10",
		TCPPort:    5000,
		Status:     "online",
		InstanceID: "a1b2",
		LastSeen:   time.Now(),
	}

	// Gói 2 từ card ảo WSL của cùng 1 máy Alice (chung InstanceID)
	p2 := Peer{
		Name:       "Alice",
		IP:         "172.28.0.1",
		TCPPort:    5000,
		Status:     "online",
		InstanceID: "a1b2",
		LastSeen:   time.Now(),
	}

	svc.mu.Lock()
	svc.peers[p1.InstanceID] = p1
	svc.peers[p2.InstanceID] = p2
	svc.mu.Unlock()

	peers := svc.GetOnlinePeers()
	if len(peers) != 1 {
		t.Fatalf("Đáng lẽ cùng 1 InstanceID chỉ tạo đúng 1 peer duy nhất, thực tế: %d", len(peers))
	}
}
