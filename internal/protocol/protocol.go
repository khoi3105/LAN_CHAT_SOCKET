package protocol

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"bytes"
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
type HelloPacket struct { //Ex: [1] Alice (192.168.1.10:5000) [online]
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
	return fmt.Sprintf("%s|%s|%d|%s", TypeHello, name, tcpPort, status)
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
	cleaned_string := strings.TrimSpace(raw)
	parts_string := strings.Split(cleaned_string, "|")

	if len(parts_string) != 4{
		return nil, ErrInvalidPacket // Ko đủ 4 phần => sai gói tin
	}

	if parts_string[0] != TypeHello{
		return nil, ErrInvalidPacket
	}

	port_int, err := strconv.Atoi(parts_string[2]) // Nếu chuyển qua int được thì err = nil
	if err != nil{
		return nil, fmt.Errorf("%w: invalid port", ErrInvalidPacket)
	}

	return &HelloPacket{
		Name: parts_string[1],
		TCPPort: port_int,
		Status: parts_string[3],
	}, nil
}

// EncodeChatHandshake encodes the initial handshake line for a TCP chat stream.
// Format: CHAT|<sender_name>\n
func EncodeChatHandshake(name string) []byte {
	// TODO: Ghép chuỗi theo định dạng "CHAT|<name>\n" và ép kiểu sang []byte
	return []byte(fmt.Sprintf("%s|%s\n", TypeChat, name))
}

// EncodeMessage encodes a chat text message with byte-length prefix.
// Format: MSG|<byte_length>|<utf8_text>
// Chú ý: <byte_length> là số bytes thực tế của chuỗi (len([]byte(text))), KHÔNG PHẢI số ký tự.
func EncodeMessage(text string) []byte {
	// TODO:
	// 1. Lấy độ dài byte: byteLen := len([]byte(text))
	// 2. Ghép chuỗi theo định dạng "MSG|<byteLen>|<text>"
	// 3. Trả về []byte
	return []byte(fmt.Sprintf("%s|%d|%s", TypeMsg, len([]byte(text)), text))
}

// Ví dụ 1 user thực hiện các hành động TCP quá nhiều
// => Lúc đó dữ liệu dính 1 cục: CHAT|Alice\nMSG|5|HelloMSG|13|Line 1\nLine 2BYE|\n
// Hàm này sẽ giúp parse từng nội dung trong đó và trả về nội dung tương ứng.

// ReadTCPMessage reads and parses a message from a TCP buffered reader.
// - Với gói tin CHAT, FILE, BYE (kết thúc bằng '\n'): đọc hết dòng và trả về msgType + payload.
// - Với gói tin MSG: đọc phần header "MSG|<len>|", sau đó dùng io.ReadFull để đọc chính xác <len> bytes tiếp theo.
func ReadTCPMessage(r *bufio.Reader) (msgType string, payload []byte, err error) { // Hàm giúp cắt các packet message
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
	prefix, err := r.ReadString('|')
	if err != nil{
		return "", nil, err
	}
	msgType = strings.TrimSuffix(prefix, "|")

	switch msgType{
	case TypeMsg:
		lenStr, err := r.ReadString('|')
		if err != nil{
			return "", nil, err
		}
		lenStr = strings.TrimSuffix(lenStr, "|")

		length, err := strconv.Atoi(lenStr)
		if err != nil || length < 0 {
			return "", nil, ErrInvalidPacket
		}

		payload = make([]byte, length) // Khởi tạo 1 mảng byte có size = length
        if _, err := io.ReadFull(r, payload); err != nil { // Đọc dữ liệu từ r rồi cho vào payload cho đến khi đủ 'length' bytes
            return "", nil, err
        }
        return msgType, payload, nil
    
    case TypeChat, TypeFile, TypeBye:
        line, err := r.ReadBytes('\n')
        if err != nil {
            return "", nil, err
        }
        payload = bytes.TrimRight(line, "\r\n")
        return msgType, payload, nil    
    default:
        return "", nil, ErrUnknownType
    }
}


// EncodeFileHeader encodes the header line for a file transfer TCP stream.
// Format: FILE|<filename>|<file_size_in_bytes>\n
func EncodeFileHeader(filename string, size int64) []byte {
	// TODO: Ghép chuỗi theo định dạng "FILE|<filename>|<size>\n" và chuyển thành []byte
	return []byte(fmt.Sprintf("%s|%s|%d\n", TypeFile, filename, size))
}

// EncodeBye encodes a disconnect notification line.
// Format: BYE|\n
func EncodeBye() []byte {
	// TODO: Trả về []byte("BYE|\n")
	return []byte(fmt.Sprintf("%s|\n", TypeBye))
}
