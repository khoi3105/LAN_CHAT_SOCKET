package protocol

import (
	"bufio"
	"errors"
)

// Message Types
const (
	TypeHello = "HELLO"
	TypeChat  = "CHAT"
	TypeMsg   = "MSG"
	TypeFile  = "FILE"
	TypeBye   = "BYE"
)

// HelloPacket represents a UDP presence broadcast message
type HelloPacket struct {
	Name    string
	TCPPort int
	Status  string // "online" or "away"
}

// ChatMessage represents a decoded chat text message
type ChatMessage struct {
	Length  int
	Content string
}

// FileHeader represents the header of a dedicated file transfer stream
type FileHeader struct {
	Filename string
	Size     int64
}

// Common errors
var (
	ErrInvalidPacket = errors.New("invalid packet format")
	ErrUnknownType   = errors.New("unknown message type")
)

// EncodeHello encodes a UDP discovery broadcast packet.
// Format: HELLO|<name>|<tcp_port>|<status>
// Example: HELLO|Quan|5000|online
func EncodeHello(name string, tcpPort int, status string) string {
	// TODO: Dùng fmt.Sprintf để ghép chuỗi theo đúng định dạng "HELLO|<name>|<tcp_port>|<status>"
	return ""
}

// DecodeHello parses a raw UDP discovery packet string.
// Returns an error if the format is invalid or message type is not HELLO.
func DecodeHello(raw string) (*HelloPacket, error) {
	// TODO:
	// 1. Dùng strings.TrimSpace loại bỏ khoảng trắng thừa / ký tự xuống dòng.
	// 2. Tách chuỗi bằng strings.Split(raw, "|").
	// 3. Kiểm tra số lượng phần tử (phải đủ 4 phần: HELLO, name, port, status).
	// 4. Kiểm tra phần tử đầu tiên có phải TypeHello ("HELLO") không.
	// 5. Chuyển đổi port từ chuỗi sang int bằng strconv.Atoi.
	// 6. Trả về con trỏ *HelloPacket.
	return nil, errors.New("not implemented")
}

// EncodeChatHandshake encodes the initial handshake line for a TCP chat stream.
// Format: CHAT|<sender_name>\n
func EncodeChatHandshake(name string) []byte {
	// TODO: Ghép chuỗi theo định dạng "CHAT|<name>\n" và ép kiểu sang []byte
	return nil
}

// EncodeMessage encodes a chat text message with byte-length prefix.
// Format: MSG|<byte_length>|<utf8_text>
// Chú ý: <byte_length> là số bytes thực tế của chuỗi (len([]byte(text))), KHÔNG PHẢI số ký tự.
func EncodeMessage(text string) []byte {
	// TODO:
	// 1. Lấy độ dài byte: byteLen := len([]byte(text))
	// 2. Ghép chuỗi theo định dạng "MSG|<byteLen>|<text>"
	// 3. Trả về []byte
	return nil
}

// ReadTCPMessage reads and parses a message from a TCP buffered reader.
// - Với gói tin CHAT, FILE, BYE (kết thúc bằng '\n'): đọc hết dòng và trả về msgType + payload.
// - Với gói tin MSG: đọc phần header "MSG|<len>|", sau đó dùng io.ReadFull để đọc chính xác <len> bytes tiếp theo.
func ReadTCPMessage(r *bufio.Reader) (msgType string, payload []byte, err error) {
	// TODO:
	// Gợi ý cách triển khai:
	// 1. Đọc tiền tố (prefix) trước dấu '|' để biết loại gói tin (dùng r.ReadString('|') hoặc r.ReadBytes('|')).
	// 2. Trim dấu '|' để lấy msgType sạch.
	// 3. Xử lý switch-case theo msgType:
	//    - Case TypeMsg ("MSG"):
	//        a. Đọc tiếp độ dài trước dấu '|' kế tiếp: lenStr, err := r.ReadString('|')
	//        b. Trim '|' và chuyển sang int: length, err := strconv.Atoi(...)
	//        c. Cấp phát buffer: payload = make([]byte, length)
	//        d. Đọc chính xác byte length: _, err = io.ReadFull(r, payload)
	//    - Case TypeChat ("CHAT"), TypeFile ("FILE"), TypeBye ("BYE"):
	//        a. Đọc phần còn lại của dòng: line, err := r.ReadBytes('\n')
	//        b. Cắt bỏ ký tự '\r' hoặc '\n' ở cuối: payload = bytes.TrimRight(line, "\r\n")
	//    - Default:
	//        Trả về ErrUnknownType
	return "", nil, errors.New("not implemented")
}

// EncodeFileHeader encodes the header line for a file transfer TCP stream.
// Format: FILE|<filename>|<file_size_in_bytes>\n
func EncodeFileHeader(filename string, size int64) []byte {
	// TODO: Ghép chuỗi theo định dạng "FILE|<filename>|<size>\n" và chuyển thành []byte
	return nil
}

// EncodeBye encodes a disconnect notification line.
// Format: BYE|\n
func EncodeBye() []byte {
	// TODO: Trả về []byte("BYE|\n")
	return nil
}
