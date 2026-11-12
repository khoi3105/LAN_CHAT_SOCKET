package ui

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"sync"
)

var printMu sync.Mutex

// PrintAsync prints a formatted message to console thread-safely,
// clearing the current prompt line using ANSI escape codes and restoring it,
// so incoming messages do not break the user's active typing line.
func PrintAsync(format string, args ...any) {
	printMu.Lock()
	defer printMu.Unlock()

	// \r đưa con trỏ về đầu dòng, \033[K xóa từ con trỏ tới cuối dòng
	fmt.Printf("\r\033[K"+format+"\n", args...)
	fmt.Print("> ") // Vẽ lại prompt nhập lệnh
}

// CommandHandler defines the interface between UI and backend modules.
type CommandHandler interface {
	ListPeers()
	StartChat(target string)
	SendMessage(text string)
	SendFile(filePath string)
	LeaveChat()
	SetStatus(status string)
}

// StartCLI starts the non-blocking console input loop.
func StartCLI(handler CommandHandler) {
	scanner := bufio.NewScanner(os.Stdin)
	fmt.Print("> ")

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			fmt.Print("> ")
			continue
		}

		// TODO: Xử lý các lệnh console bắt đầu bằng ký tự '/'
		switch {
		case line == "/quit":
			fmt.Println("Tạm biệt!")
			return

		case line == "/help":
			PrintHelp()

		case line == "/list":
			handler.ListPeers()

		case strings.HasPrefix(line, "/chat "):
			target := strings.TrimSpace(strings.TrimPrefix(line, "/chat "))
			handler.StartChat(target)

		case strings.HasPrefix(line, "/send "):
			filePath := strings.TrimSpace(strings.TrimPrefix(line, "/send "))
			handler.SendFile(filePath)

		case line == "/leave":
			handler.LeaveChat()

		case strings.HasPrefix(line, "/status "):
			status := strings.TrimSpace(strings.TrimPrefix(line, "/status "))
			handler.SetStatus(status)

		default:
			// Tin nhắn chat thông thường
			handler.SendMessage(line)
		}

		fmt.Print("> ")
	}
}

// PrintHelp prints available slash commands to console.
func PrintHelp() {
	helpText := `
Danh sách các lệnh hỗ trợ:
  /list                 : Xem danh sách các peer đang online trong mạng LAN
  /chat <tên|số>        : Kết nối và bắt đầu chat riêng với một peer
  /send <đường_dẫn_file>: Gửi file cho peer đang chat
  /leave                : Rời khỏi phiên chat hiện tại
  /status <online|away> : Cập nhật trạng thái hiển thị của bạn
  /help                 : Hiển thị hướng dẫn này
  /quit                 : Thoát chương trình
`
	fmt.Println(helpText)
}
