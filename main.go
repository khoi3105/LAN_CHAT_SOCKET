package main

import (
	"bufio"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"path/filepath"

	"lanchat/internal/chat"
	"lanchat/internal/discovery"
	"lanchat/internal/filetransfer"
	"lanchat/internal/transport"
	"lanchat/internal/ui"
)

type appHandler struct {
	displayName      string
	discoveryService *discovery.Service
	chatManager      *chat.Manager
	downloadDir      string
}

func (a *appHandler) ListPeers() {
	peers := a.discoveryService.GetOnlinePeers()
	if len(peers) == 0 {
		ui.PrintLine("[System] Không có peer nào khác đang online trong mạng LAN.")
		return
	}
	ui.PrintLine("[System] Danh sách peer online:")
	for i, p := range peers {
		ui.PrintLine("  [%d] %s (%s:%d) [%s]", i+1, p.DisplayName(), p.IP, p.TCPPort, p.Status)
	}
}

func (a *appHandler) StartChat(target string) {
	peers := a.discoveryService.GetOnlinePeers()
	var selected *discovery.Peer

	// 1. Nếu target là số thứ tự thay vì tên (ví dụ: /chat 1)
	index, err := strconv.Atoi(target)
	if err == nil {
		if index >= 1 && index <= len(peers) {
			selected = &peers[index-1]
		} else {
			ui.PrintLine("[System] Số thứ tự không hợp lệ (1-%d). Gõ /list để xem danh sách.", len(peers))
			return
		}
	}

	// 2. Tìm theo DisplayName đầy đủ (ví dụ: /chat Bob#a1b2)
	if selected == nil {
		for _, p := range peers {
			if strings.EqualFold(p.DisplayName(), target) {
				pCopy := p
				selected = &pCopy
				break
			}
		}
	}

	// 3. Tìm theo tên cơ bản (ví dụ: /chat Bob)
	if selected == nil {
		var matches []discovery.Peer
		for _, p := range peers {
			if strings.EqualFold(p.Name, target) {
				matches = append(matches, p)
			}
		}

		if len(matches) > 1 {
			ui.PrintLine("[System] Phát hiện %d peer cùng tên '%s'. Vui lòng dùng /chat <số thứ tự> hoặc /chat <tên#id>:", len(matches), target)
			for i, p := range peers {
				if strings.EqualFold(p.Name, target) {
					ui.PrintLine("  [%d] %s (%s:%d) [%s]", i+1, p.DisplayName(), p.IP, p.TCPPort, p.Status)
				}
			}
			return
		} else if len(matches) == 1 {
			selected = &matches[0]
		}
	}

	if selected == nil {
		ui.PrintLine("[System] Không tìm thấy peer có tên: %s", target)
		return
	}

	ui.PrintLine("[System] Đang kết nối tới %s (%s:%d)...", selected.DisplayName(), selected.IP, selected.TCPPort)
	if err := a.chatManager.ConnectAndChat(*selected); err != nil {
		ui.PrintLine("[Error] Không thể kết nối chat: %v", err)
	}
}

func (a *appHandler) SendMessage(text string) {
	if err := a.chatManager.SendMessage(text); err != nil {
		ui.PrintLine("[Error] Gửi tin nhắn thất bại: %v", err)
		return
	}
	ui.PrintReplacePrevLine("[%s]: %s", a.displayName, text)
}

// findPeer tìm peer theo DisplayName (Bob#a1b2) hoặc theo Name cơ bản (Bob)
func (a *appHandler) findPeer(target string) *discovery.Peer {
	for _, p := range a.discoveryService.GetOnlinePeers() {
		if p.DisplayName() == target || p.Name == target {
			pCopy := p
			return &pCopy
		}
	}
	return nil
}

func (a *appHandler) SendFile(filePath string) {
	// Gọt sạch dấu nháy kép / nháy đơn do kéo thả file trên Windows terminal
	filePath = strings.Trim(filePath, "\"'")

	// 1. Đang chat với ai?
	name := a.chatManager.CurrentPeer()
	if name == "" {
		ui.PrintLine("[System] Bạn chưa chat với ai. Dùng /chat <tên|số> trước.")
		return
	}

	// 2. Tra IP + port qua discovery bằng DisplayName
	peer := a.findPeer(name)
	if peer == nil {
		ui.PrintLine("[Error] %s không còn online.", name)
		return
	}

	// 3. Gửi trong goroutine để CLI vẫn chat được
	p := *peer // copy ra biến riêng trước khi vào goroutine
	go func() {
		base := filepath.Base(filePath)
		err := filetransfer.SendFile(p, filePath, func(pct float64) {
			ui.PrintAsync("[File] Gửi %s %s", base, progressBar(pct))
		})
		if err != nil {
			ui.PrintAsync("[Error] Gửi %s thất bại: %v", base, err)
			return
		}
		ui.PrintAsync("[File] Đã gửi xong %s cho %s.", base, p.DisplayName())
	}()

	ui.PrintLine("[System] Bắt đầu gửi %s cho %s...", filePath, name)
}

func (a *appHandler) LeaveChat() {
	a.chatManager.LeaveChat()
	ui.PrintLine("[System] Đã rời khỏi phiên chat.")
}

func (a *appHandler) SetStatus(status string) {
	if status != "online" && status != "away" {
		ui.PrintLine("[Error] Trạng thái không hợp lệ. Chỉ chấp nhận 'online' hoặc 'away'.")
		return
	}
	a.discoveryService.SetStatus(status)
	ui.PrintLine("[System] Đã đổi trạng thái sang: %s", status)
}

func main() {
	nameFlag := flag.String("name", "", "Tên hiển thị của bạn trong mạng LAN (bắt buộc)")
	portFlag := flag.Int("port", 5000, "Cổng TCP để nhận tin nhắn và file (mặc định: 5000)")
	downloadDir := flag.String("downloads", "downloads", "Thư mục lưu file nhận được")
	flag.Parse()

	// 1. Kiểm tra tham số đầu vào linh hoạt
	displayName := strings.TrimSpace(*nameFlag)
	if displayName == "" && flag.NArg() > 0 {
		displayName = strings.TrimSpace(flag.Arg(0))
	}
	if displayName == "" {
		fmt.Print("Nhập tên hiển thị của bạn (ví dụ: Bob): ")
		scanner := bufio.NewScanner(os.Stdin)
		if scanner.Scan() {
			displayName = strings.TrimSpace(scanner.Text())
		}
	}
	if displayName == "" {
		fmt.Println("Error: Tên hiển thị không được để trống!")
		os.Exit(1)
	}

	if *portFlag <= 1024 || *portFlag > 65535 || *portFlag == 9999 {
		fmt.Println("Error: Port TCP phải nằm trong khoảng 1025-65535 và khác 9999 (cổng UDP Discovery)")
		os.Exit(1)
	}

	// 2. Đảm bảo thư mục downloads tồn tại
	if err := os.MkdirAll(*downloadDir, 0755); err != nil {
		fmt.Printf("Error tạo thư mục downloads: %v\n", err)
		os.Exit(1)
	}

	// 3. Khởi động Discovery Service trước để lấy instanceID duy nhất
	discoverySvc := discovery.NewService(
		displayName,
		*portFlag, // Tạm thời dùng portFlag, sau khi start TCP server nếu đổi port sẽ cập nhật
		func(p discovery.Peer) {
			ui.PrintAsync("[System] Phát hiện peer mới: %s (%s:%d) [%s]", p.DisplayName(), p.IP, p.TCPPort, p.Status)
		},
		func(name string) {
			ui.PrintAsync("[System] Peer '%s' đã offline (hết thời gian chờ).", name)
		},
	)

	localDisplayName := fmt.Sprintf("%s#%s", displayName, discoverySvc.InstanceID())

	// 4. Khởi tạo Chat Manager
	chatMgr := chat.NewManager(
		localDisplayName,
		func(sender, text string) {
			ui.PrintAsync("[%s]: %s", sender, text)
		},
		nil,
	)

	// 5. Khởi tạo TCP Server qua transport
	tcpServer := transport.New(transport.Handlers{
		OnChat: chatMgr.HandleIncoming,
		OnFile: func(conn net.Conn, filename string, size int64) {
			ui.PrintAsync("[File] Đang nhận file %s (%d bytes)...", filename, size)
			go func() {
				err := filetransfer.HandleIncoming(conn, filename, size, *downloadDir, func(pct float64) {
					ui.PrintAsync("[File] Nhận %s %s", filename, progressBar(pct))
				})
				if err != nil {
					ui.PrintAsync("[File] Error nhận file %s: %v", filename, err)
				} else {
					ui.PrintAsync("[File] Đã nhận thành công file %s vào thư mục %s!", filename, *downloadDir)
				}
			}()
		},
	})

	actualPort, err := tcpServer.Start(*portFlag)
	if err != nil {
		fmt.Printf("Error khởi động TCP Server: %v\n", err)
		os.Exit(1)
	}
	if actualPort != *portFlag {
		discoverySvc.SetTCPPort(actualPort)
		fmt.Printf("[System] Cổng %d đang bận, tự động chuyển sang lắng nghe trên cổng TCP %d.\n", *portFlag, actualPort)
	}

	fmt.Printf("=== Khởi động LAN Chat ===\n")
	fmt.Printf("Tên: %s (ID: #%s) | TCP Port: %d | Thư mục nhận: %s\n", displayName, discoverySvc.InstanceID(), actualPort, *downloadDir)
	fmt.Println("Gõ /help để xem các lệnh hỗ trợ hoặc /quit để thoát.")

	if err := discoverySvc.Start(); err != nil {
		fmt.Printf("Cảnh báo: Không thể khởi động UDP Discovery: %v\n", err)
	}

	// 6. Xử lý tắt ứng dụng (Graceful Shutdown)
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigChan
		discoverySvc.Stop()
		tcpServer.Stop()
		chatMgr.Close()
		fmt.Println("\nĐã dừng ứng dụng LAN Chat.")
		os.Exit(0)
	}()

	// 7. Chạy giao diện dòng lệnh (CLI Loop)
	handler := &appHandler{
		displayName:      localDisplayName,
		discoveryService: discoverySvc,
		chatManager:      chatMgr,
		downloadDir:      *downloadDir,
	}
	ui.StartCLI(handler)

	// Dọn dẹp trước khi thoát
	discoverySvc.Stop()
	tcpServer.Stop()
	chatMgr.Close()
}

// progressBar(50) -> "[#####-----] 50%"
func progressBar(pct float64) string {
	if pct < 0 {
		pct = 0
	} else if pct > 100 {
		pct = 100
	}

	filled := int(pct / 10)
	return fmt.Sprintf("[%s%s] %.0f%%",
		strings.Repeat("#", filled),
		strings.Repeat("-", 10-filled),
		pct,
	)
}
