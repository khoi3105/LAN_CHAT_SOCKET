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

	"lanchat/internal/chat"
	"lanchat/internal/discovery"
	"lanchat/internal/filetransfer"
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
		ui.PrintLine("  [%d] %s (%s:%d) [%s]", i+1, p.Name, p.IP, p.TCPPort, p.Status)
	}
}

func (a *appHandler) StartChat(target string) {
	peers := a.discoveryService.GetOnlinePeers()
	var selected *discovery.Peer

	// Nếu target là số thứ tự thay vì tên thì nó sẽ vào đây
	index, err := strconv.Atoi(target)
	if err == nil {
		if index >= 1 && index <= len(peers) {
			selected = &peers[index-1]
		}
	}

	// Ví dụ khi ấn /list:
	// [1] Nhan
	// [2] Khoi
	// [3] Phat
	// Nếu chọn /chat 1 => mình phải lấy index số 0

	// Nếu không chọn theo số thứ tự thì tìm theo tên như bình thường
	if selected == nil {
		for _, p := range peers {
			if p.Name == target {
				selected = &p
				break
			}
		}
	}

	if selected == nil {
		ui.PrintLine("[System] Không tìm thấy peer có tên: %s", target)
		return
	}

	ui.PrintLine("[System] Đang kết nối tới %s (%s:%d)...", selected.Name, selected.IP, selected.TCPPort)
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

func (a *appHandler) SendFile(filePath string) {
	// TODO: Kiểm tra peer hiện tại đang chat và gọi filetransfer.SendFile
	ui.PrintLine("[System] Đang chuẩn bị gửi file: %s (chức năng đang hoàn thiện)", filePath)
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
	// Cho phép gõ trực tiếp tên không cần cờ: ./lanchat_arm64 BobPhone
	if displayName == "" && flag.NArg() > 0 {
		displayName = strings.TrimSpace(flag.Arg(0))
	}
	// Nếu vẫn chưa có tên, hỏi trực tiếp người dùng trên màn hình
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

	fmt.Printf("=== Khởi động LAN Chat ===\n")
	fmt.Printf("Tên: %s | TCP Port: %d | Thư mục nhận: %s\n", displayName, *portFlag, *downloadDir)
	fmt.Println("Gõ /help để xem các lệnh hỗ trợ hoặc /quit để thoát.")

	// 3. Khởi tạo Chat Manager & callbacks
	chatMgr := chat.NewManager(
		displayName,
		func(sender, text string) {
			ui.PrintAsync("[%s]: %s", sender, text)
		},
		func(conn net.Conn, filename string, size int64) {
			ui.PrintAsync("[File] Đang nhận file %s (%d bytes)...", filename, size)
			go func() {
				err := filetransfer.HandleIncomingFile(conn, filename, size, *downloadDir, func(pct float64) {
					ui.PrintAsync("[File] Tiến độ %s: %.1f%%", filename, pct)
				})
				if err != nil {
					ui.PrintAsync("[File] Error nhận file %s: %v", filename, err)
				} else {
					ui.PrintAsync("[File] Đã nhận thành công file %s vào thư mục %s!", filename, *downloadDir)
				}
			}()
		},
	)

	// 4. Khởi động TCP Server
	actualPort, err := chatMgr.StartServer(*portFlag)
	if err != nil {
		fmt.Printf("Error khởi động TCP Server: %v\n", err)
		os.Exit(1)
	}
	if actualPort != *portFlag {
		fmt.Printf("[System] Cổng %d đang bận, tự động chuyển sang lắng nghe trên cổng TCP %d.\n", *portFlag, actualPort)
	}

	// 5. Khởi động Discovery Service (với callback thông báo Peer Online / Offline)
	discoverySvc := discovery.NewService(
		displayName,
		actualPort,
		func(p discovery.Peer) {
			ui.PrintAsync("[System] Phát hiện peer mới: %s (%s:%d) [%s]", p.Name, p.IP, p.TCPPort, p.Status)
		},
		func(name string) {
			ui.PrintAsync("[System] Peer '%s' đã offline (hết thời gian chờ).", name)
		},
	)
	if err := discoverySvc.Start(); err != nil {
		fmt.Printf("Cảnh báo: Không thể khởi động UDP Discovery: %v\n", err)
	}

	// 6. Xử lý tắt ứng dụng (Graceful Shutdown)
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigChan
		discoverySvc.Stop()
		chatMgr.Stop()
		fmt.Println("\nĐã dừng ứng dụng LAN Chat.")
		os.Exit(0)
	}()

	// 7. Chạy giao diện dòng lệnh (CLI Loop)
	handler := &appHandler{
		displayName:      displayName,
		discoveryService: discoverySvc,
		chatManager:      chatMgr,
		downloadDir:      *downloadDir,
	}
	ui.StartCLI(handler)

	// Dọn dẹp trước khi thoát
	discoverySvc.Stop()
	chatMgr.Stop()
}
