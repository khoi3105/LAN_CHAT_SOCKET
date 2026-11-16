package ui

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/term"
)

var (
	printMu  sync.Mutex
	inputBuf []rune // Bộ đệm lưu những gì người dùng đang gõ dở
	rawMode  bool   // Đánh dấu xem terminal có đang ở Raw mode ko
)

// formatEOL xử lý các dấu xuống dòng NẰM BÊN TRONG nội dung chuỗi (vd: tin nhắn nhiều dòng, bảng /help, /list).
func formatEOL(s string) string {
	if !rawMode {
		return s
	}

	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\n", "\r\n")
}

// PrintAsync dùng cho các luồng nền (tin nhắn đến, tiến độ file, thông báo peer online/offline):
// Xóa dòng hiện tại, in thông báo mới, rồi khôi phục lại "> " kèm phần chữ user đang gõ dở!
func PrintAsync(format string, args ...any) {
	printMu.Lock()
	defer printMu.Unlock()

	msg := formatEOL(fmt.Sprintf(format, args...))
	eol := "\n"
	if rawMode {
		eol = "\r\n"
	}
	// \r về đầu dòng, \033[K xóa sạch dòng đang gõ -> in tin mới -> vẽ lại "> " + chữ đang gõ dở
	fmt.Printf("\r\033[K%s%s> %s", msg, eol, string(inputBuf))
}

// PrintLine dùng cho các lệnh phản hồi trực tiếp khi user gõ lệnh (/list, /help, /status...):
// In thông báo và xuống dòng bình thường, không tự vẽ lại dấu > (để hàm StartCLI vẽ đúng 1 lần duy nhất).
func PrintLine(format string, args ...any) {
	printMu.Lock()
	defer printMu.Unlock()

	msg := formatEOL(fmt.Sprintf(format, args...))
	eol := "\n"
	if rawMode {
		eol = "\r\n"
	}
	fmt.Printf("%s%s", msg, eol)
}

// printPrompt xóa sạch dòng hiện tại và vẽ đúng 1 dấu '>' kèm chữ đang gõ dở
func printPrompt() {
	printMu.Lock()
	defer printMu.Unlock()

	// Dùng \r\033[K để xóa sạch dòng trước khi vẽ >, tránh bị lỗi lặp 2 dấu > >
	fmt.Printf("\r\033[K> %s", string(inputBuf))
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

// startFallbackCLI dùng khi không chạy trên terminal tương tác (ví dụ pipe file test).
func startFallbackCLI(handler CommandHandler) {
	scanner := bufio.NewScanner(os.Stdin)
	printPrompt()

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" {
			if handleCommand(line, handler) {
				return
			}
		}
		printPrompt()
	}
}

// StartCLI khởi chạy vòng lặp nhập lệnh. Tự dùng Raw Mode nếu đang chạy trên terminal thật.
func StartCLI(handler CommandHandler) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		startFallbackCLI(handler)
		return
	}

	oldState, err := term.MakeRaw(fd)
	if err != nil {
		startFallbackCLI(handler)
		return
	}
	// BẮT BUỘC: Luôn trả lại trạng thái terminal bình thường khi hàm kết thúc
	defer term.Restore(fd, oldState)

	printMu.Lock()
	rawMode = true
	printMu.Unlock()
	defer func() {
		printMu.Lock()
		rawMode = false
		printMu.Unlock()
	}()

	printPrompt()

	buf := make([]byte, 128)
	for {
		n, err := os.Stdin.Read(buf)
		if err != nil || n == 0 {
			return
		}

		// Bỏ qua các chuỗi phím đặc biệt (mũi tên lên/xuống/trái/phải, Home, End...)
		if n > 1 && buf[0] == 0x1b {
			continue
		}

		// Giải mã từng ký tự UTF-8 (hỗ trợ tiếng Việt có dấu / bộ gõ IME / paste văn bản)
		data := buf[:n]
		for len(data) > 0 {
			r, size := utf8.DecodeRune(data)
			data = data[size:]

			switch {
			case r == 3 || r == 4: // Ctrl+C (0x03) hoặc Ctrl+D (0x04)
				PrintLine("\nTạm biệt!")
				return

			case r == '\r' || r == '\n': // Phím Enter
				// Nếu vừa nhận \r mà ký tự tiếp theo trong cùng buffer là \n, nuốt luôn để tránh bị 2 lần Enter
				if r == '\r' && len(data) > 0 {
					nextR, nextSize := utf8.DecodeRune(data)
					if nextR == '\n' {
						data = data[nextSize:]
					}
				}

				printMu.Lock()
				line := strings.TrimSpace(string(inputBuf))
				inputBuf = nil
				fmt.Print("\r\n")
				printMu.Unlock() // Phải Unlock TRƯỚC khi gọi handleCommand để tránh deadlock!

				if line != "" {
					if handleCommand(line, handler) {
						return
					}
				}
				printPrompt()

			case r == 127 || r == 8: // Phím Backspace (Linux/macOS là 127, Windows là 8)
				printMu.Lock()
				if len(inputBuf) > 0 {
					inputBuf = inputBuf[:len(inputBuf)-1]
					// Vẽ lại cả dòng sạch sẽ để xóa đúng ký tự tiếng Việt có dấu
					fmt.Printf("\r\033[K> %s", string(inputBuf))
				}
				printMu.Unlock()

			case r < 32: // Bỏ qua các phím điều khiển khác (ESC đứng riêng, Tab...)
				continue

			default: // Ký tự chữ/số/dấu bình thường
				printMu.Lock()
				inputBuf = append(inputBuf, r)
				fmt.Print(string(r))
				printMu.Unlock()
			}
		}
	}
}

// handleCommand phân tích và điều phối câu lệnh. Trả về true nếu người dùng muốn thoát (/quit).
func handleCommand(line string, handler CommandHandler) bool {
	switch {
	case line == "/quit":
		PrintLine("Tạm biệt!")
		return true

	case line == "/help":
		PrintHelp()

	case line == "/list":
		handler.ListPeers()

	case line == "/leave":
		handler.LeaveChat()

	case line == "/chat" || strings.HasPrefix(line, "/chat "):
		target := strings.TrimSpace(strings.TrimPrefix(line, "/chat"))
		if target == "" {
			PrintLine("[System] Thiếu tên hoặc số thứ tự peer. Cách dùng: /chat <tên|số>")
		} else {
			handler.StartChat(target)
		}

	case line == "/send" || strings.HasPrefix(line, "/send "):
		filePath := strings.TrimSpace(strings.TrimPrefix(line, "/send"))
		if filePath == "" {
			PrintLine("[System] Thiếu đường dẫn file. Cách dùng: /send <đường_dẫn_file>")
		} else {
			handler.SendFile(filePath)
		}

	case line == "/status" || strings.HasPrefix(line, "/status "):
		status := strings.TrimSpace(strings.TrimPrefix(line, "/status"))
		if status == "" {
			PrintLine("[System] Thiếu trạng thái. Cách dùng: /status <online|away>")
		} else {
			handler.SetStatus(status)
		}

	case strings.HasPrefix(line, "/"):
		PrintLine("[System] Lệnh không hợp lệ: %q. Bạn hãy gõ /help để xem danh sách lệnh.", line)

	default:
		handler.SendMessage(line)
	}
	return false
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
	PrintLine("%s", helpText)
}
