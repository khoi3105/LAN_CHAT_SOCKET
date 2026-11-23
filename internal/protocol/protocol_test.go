package protocol

import (
	"bufio"
	"bytes"
	"testing"
)

func TestEncodeHello(t *testing.T) {
	got := EncodeHello("Alice", 5000, "online")
	want := "HELLO|Alice|5000|online"
	if got != want {
		t.Errorf("EncodeHello() = %q; want %q", got, want)
	}
}

func TestDecodeHello_Valid(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantName   string
		wantPort   int
		wantStatus string
	}{
		{
			name:       "Standard online",
			input:      "HELLO|Alice|5000|online",
			wantName:   "Alice",
			wantPort:   5000,
			wantStatus: "online",
		},
		{
			name:       "Away with newline",
			input:      "HELLO|Bob|5001|away\n",
			wantName:   "Bob",
			wantPort:   5001,
			wantStatus: "away",
		},
		{
			name:       "With InstanceID",
			input:      "HELLO|Charlie|5002|online|a1b2",
			wantName:   "Charlie",
			wantPort:   5002,
			wantStatus: "online",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pkt, err := DecodeHello(tt.input)
			if err != nil {
				t.Fatalf("DecodeHello(%q) unexpected error: %v", tt.input, err)
			}
			if pkt.Name != tt.wantName || pkt.TCPPort != tt.wantPort || pkt.Status != tt.wantStatus {
				t.Errorf("DecodeHello(%q) = %+v; want Name=%q, Port=%d, Status=%q",
					tt.input, pkt, tt.wantName, tt.wantPort, tt.wantStatus)
			}
		})
	}
}

func TestDecodeHello_Invalid(t *testing.T) {
	invalidInputs := []string{
		"CHAT|Alice\n",
		"HELLO|Alice|not_a_number|online",
		"HELLO|Alice|5000",
		"INVALID_FORMAT",
	}

	for _, in := range invalidInputs {
		t.Run(in, func(t *testing.T) {
			_, err := DecodeHello(in)
			if err == nil {
				t.Errorf("DecodeHello(%q) expected error, got nil", in)
			}
		})
	}
}

func TestEncodeChatHandshake(t *testing.T) {
	got := string(EncodeChatHandshake("Alice"))
	want := "CHAT|Alice\n"
	if got != want {
		t.Errorf("EncodeChatHandshake() = %q; want %q", got, want)
	}
}

func TestEncodeMessage(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{
			name: "ASCII simple",
			text: "Hello World",
			want: "MSG|11|Hello World",
		},
		{
			name: "Vietnamese UTF-8 characters",
			text: "Xin chào bạn! Tiếng Việt có dấu 🚀",
			// "Xin chào bạn! Tiếng Việt có dấu 🚀" length in bytes:
			// "Xin " (4) + "chào " (6) + "bạn! " (6) + "Tiếng " (7) + "Việt " (6) + "có " (3) + "dấu " (5) + "🚀" (4) = 41 bytes
			want: "MSG|46|Xin chào bạn! Tiếng Việt có dấu 🚀",
		},
		{
			name: "Multiline message",
			text: "Line 1\nLine 2\nLine 3",
			want: "MSG|20|Line 1\nLine 2\nLine 3",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := string(EncodeMessage(tt.text))
			if got != tt.want {
				t.Errorf("EncodeMessage(%q) = %q; want %q", tt.text, got, tt.want)
			}
		})
	}
}

func TestEncodeFileHeader(t *testing.T) {
	got := string(EncodeFileHeader("report.pdf", 1048576))
	want := "FILE|report.pdf|1048576\n"
	if got != want {
		t.Errorf("EncodeFileHeader() = %q; want %q", got, want)
	}
}

func TestEncodeBye(t *testing.T) {
	got := string(EncodeBye())
	want := "BYE|\n"
	if got != want {
		t.Errorf("EncodeBye() = %q; want %q", got, want)
	}
}

func TestReadTCPMessage_MSG(t *testing.T) {
	text := "Xin chào mạng máy tính! 🌐\nDòng 2\nDòng 3"
	streamData := EncodeMessage(text)
	r := bufio.NewReader(bytes.NewReader(streamData))

	msgType, payload, err := ReadTCPMessage(r)
	if err != nil {
		t.Fatalf("ReadTCPMessage() unexpected error: %v", err)
	}
	if msgType != TypeMsg {
		t.Errorf("msgType = %q; want %q", msgType, TypeMsg)
	}
	if string(payload) != text {
		t.Errorf("payload = %q; want %q", string(payload), text)
	}
}

func TestReadTCPMessage_ChatHandshake(t *testing.T) {
	streamData := []byte("CHAT|Alice\n")
	r := bufio.NewReader(bytes.NewReader(streamData))

	msgType, payload, err := ReadTCPMessage(r)
	if err != nil {
		t.Fatalf("ReadTCPMessage() unexpected error: %v", err)
	}
	if msgType != TypeChat {
		t.Errorf("msgType = %q; want %q", msgType, TypeChat)
	}
	if string(payload) != "Alice" {
		t.Errorf("payload = %q; want %q", string(payload), "Alice")
	}
}

func TestReadTCPMessage_FileHeader(t *testing.T) {
	streamData := []byte("FILE|test.png|2048\n")
	r := bufio.NewReader(bytes.NewReader(streamData))

	msgType, payload, err := ReadTCPMessage(r)
	if err != nil {
		t.Fatalf("ReadTCPMessage() unexpected error: %v", err)
	}
	if msgType != TypeFile {
		t.Errorf("msgType = %q; want %q", msgType, TypeFile)
	}
	if string(payload) != "test.png|2048" {
		t.Errorf("payload = %q; want %q", string(payload), "test.png|2048")
	}
}

func TestReadTCPMessage_Bye(t *testing.T) {
	streamData := []byte("BYE|\n")
	r := bufio.NewReader(bytes.NewReader(streamData))

	msgType, payload, err := ReadTCPMessage(r)
	if err != nil {
		t.Fatalf("ReadTCPMessage() unexpected error: %v", err)
	}
	if msgType != TypeBye {
		t.Errorf("msgType = %q; want %q", msgType, TypeBye)
	}
	// Payload can be empty string or empty byte slice
	if len(payload) != 0 {
		t.Errorf("payload = %q; want empty", string(payload))
	}
}
