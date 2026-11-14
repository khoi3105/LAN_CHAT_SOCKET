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
	printMu sync.Mutex
	inputBuf []rune // Bộ đệm lưu những gì người dùng đang gõ dở 
	rawMode bool // Đánh dấu xem terminal có đang ở Raw mode ko
)
// printMu.Lock(): Giúp tại 1 thời điểm chỉ có 1 luồng lên màn hình, các luồng phía sau sẽ được đưa vào queue
// defer printMu.Unlock(): Sau khi luồng giữ khóa in ra hết thì sẽ unlock và đưa quyền in ra màn hình cho luồng tiếp theo trong queue

// formatEOL xử lý các dấu xuống dòng NẰM BÊN TRONG nội dung chuỗi (vd: tin nhắn nhiều dòng, bảng /help, /list).
// - Ở Cooked Mode (rawMode = false): giữ nguyên '\n', hệ điều hành tự hiểu là xuống dòng + về đầu dòng.
// - Ở Raw Mode (rawMode = true): tính năng tự động đó bị tắt, '\n' chỉ nhảy xuống hàng dưới ngay tại cột hiện tại
//   (gây lỗi chữ chạy xéo như bậc thang), nên phải đổi mọi '\n' bên trong chuỗi thành "\r\n".
//   Bước ReplaceAll("\r\n", "\n") đầu tiên để chuẩn hóa, tránh chuỗi nào có sẵn "\r\n" bị biến thành "\r\r\n".
func formatEOL(s string) string{
	if !rawMode {
		return s
	}

	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\n", "\r\n")
}

// PrintAsync dùng cho các luồng nền (tin nhắn đến, tiến độ file, thông báo peer):
// Xóa dòng hiện tại, in thông báo mới, rồi khôi phục lại "> " kèm phần chữ user đang gõ dở!
func PrintAsync(format string, args ...any) {
	printMu.Lock()
	defer printMu.Unlock()

	msg := formatEOL(fmt.Sprintf(format, args...))
	// eol (End Of Line): ký tự xuống dòng kết thúc thông báo.
	// Raw Mode phải dùng "\r\n" (\r đưa con trỏ về sát lề trái, \n nhảy xuống dòng dưới).
	eol := "\n"
	if rawMode{
		eol = "\r\n"
	}
	// \r về đầu dòng, \033[K xóa sạch dòng đang gõ -> in tin mới -> vẽ lại "> " + chữ đang gõ dở
    fmt.Printf("\r\033[K%s%s> %s", msg, eol, string(inputBuf))
}

// Lý do phải có thêm hàm PrintLine:
// Nếu dùng PrintAsync (như code khung ban đầu của main.go)
//   Khi bạn bấm Enter, con trỏ đã tự xuống dòng mới rồi. Lúc này ListPeers() chạy:

//   1. Gọi PrintAsync("[System] Danh sách peer online:") → In dòng tiêu đề, xong tự vẽ thêm dấu > .
//   2. In tiếp Alice → Xóa > , in Alice, xong lại vẽ > .
//   3. In tiếp Bob → Xóa > , in Bob, xong lại vẽ > .
//   4. Xong xuôi quay về cuối vòng lặp StartCLI, StartCLI lại gọi fmt.Print("> ") một lần nữa!

//   Kết quả trên màn hình bị lỗi 2 dấu nhắc > >  như sau:

//     > /list
//     [System] Danh sách peer online:
//       [1] Alice (192.168.1.10:5000) [online]
//       [2] Bob (192.168.1.11:5001) [away]
//     > > _     <-- Bị thừa thành 2 dấu > > rất xấu

//  Nếu dùng PrintLine (cho các lệnh CLI)

//   PrintLine chỉ làm 2 việc: khóa printMu (để không bị luồng khác xen ngang) và in đúng 1 dòng chữ + xuống dòng \n, tuyệt đối không tự vẽ > .
//   1. ListPeers() dùng PrintLine in lần lượt tiêu đề, Alice, Bob.
//   2. Quay về cuối vòng lặp StartCLI, chỉ có duy nhất printPrompt() vẽ >  đúng 1 lần.

//   Kết quả trên màn hình sạch đẹp:

//     > /list
//     [System] Danh sách peer online:
//       [1] Alice (192.168.1.10:5000) [online]
//       [2] Bob (192.168.1.11:5001) [away]
//     > _       <-- Chỉ có duy nhất 1 dấu > chuẩn!

func PrintLine(format string, args ...any){
	printMu.Lock()
	defer printMu.Unlock()
	
	msg := formatEOL(fmt.Sprintf(format, args...))
	// eol (End Of Line): tương tự PrintAsync, dùng "\r\n" khi ở Raw Mode để con trỏ về sát lề trái.
	eol := "\n"
	if rawMode {
		eol = "\r\n"
	}
	fmt.Printf("%s%s", msg, eol)
}

// PrintPromt() chỉ có nhiệm vụ vẽ dấu '>'
func printPrompt(){
	printMu.Lock()
	defer printMu.Unlock()

	fmt.Printf("> %s", string(inputBuf))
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


// 1. Chế độ mặc định (Cooked Mode - Hệ điều hành quản lý):
//    - Hệ điều hành tự giữ các phím bạn gõ dở trong bộ đệm riêng, tự xử lý
//      Backspace/Ctrl+C và chỉ giao chuỗi cho app Go SAU KHI bấm Enter.
//    - Nhược điểm: Khi có tin nhắn từ mạng bay tới và PrintAsync xóa dòng,
//      app Go KHÔNG BIẾT bạn đang gõ dở chữ gì trong bụng Hệ điều hành nên không thể
//      vẽ lại câu bạn đang gõ xuống dòng dưới cùng.
//
// 2. Chế độ Raw Mode (term.MakeRaw - App tự quản lý từng phím):
//    - App yêu cầu HĐH ngừng can thiệp và đẩy thẳng từng phím vừa bấm cho Go.
//    - Nhờ lưu từng ký tự vào biến `inputBuf []rune`, bất cứ lúc nào tin nhắn
//      tới, PrintAsync có thể xóa dòng cũ, in tin nhắn lên trên rồi vẽ lại
//      nguyên vẹn `> <chữ đang gõ dở>` ở dòng dưới cùng.
//
// 3. Những thứ app phải tự code bù khi không còn HĐH làm giùm:
//    - Phím Enter (\r/\n): tự đóng gói lệnh và in "\r\n" để xuống dòng.
//    - Phím Backspace (127 Linux/macOS, 8 Windows): tự xóa 1 rune trong inputBuf
//      và vẽ lại dòng bằng "\r\033[K> ...".
//    - Phím Ctrl+C (3) / Ctrl+D (4): tự bắt để thoát vòng lặp sạch sẽ.
//    - Chống lỗi bậc thang: đổi '\n' thành "\r\n" qua formatEOL().
//    - BẮT BUỘC gọi `defer term.Restore(...)` để trả terminal về bình thường
//      khi thoát app, tránh làm kẹt phím cho cửa sổ terminal của người dùng.
