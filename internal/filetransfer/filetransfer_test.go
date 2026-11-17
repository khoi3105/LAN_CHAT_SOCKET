package filetransfer

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"lanchat/internal/discovery"
	"lanchat/internal/protocol"
)

func TestSendAndReceiveSuccess(t *testing.T) {
	srcDir := t.TempDir()
	dstDir := t.TempDir()

	// 1. Tạo file nguồn ngẫu nhiên 1MB
	const fileSize = 1024 * 1024 // 1MB
	srcData := make([]byte, fileSize)
	if _, err := rand.Read(srcData); err != nil {
		t.Fatalf("failed to generate random data: %v", err)
	}
	srcPath := filepath.Join(srcDir, "random_1mb.bin")
	if err := os.WriteFile(srcPath, srcData, 0644); err != nil {
		t.Fatalf("failed to write source file: %v", err)
	}

	// 2. Mở listener cục bộ trên cổng ngẫu nhiên
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	// 3. Goroutine giả lập server nhận header và gọi HandleIncoming
	srvErrCh := make(chan error, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			srvErrCh <- err
			return
		}

		r := bufio.NewReader(conn)
		line, err := r.ReadString('\n')
		if err != nil {
			conn.Close()
			srvErrCh <- err
			return
		}
		line = strings.TrimRight(line, "\r\n")

		// Parse header dạng "FILE|<filename>|<size>"
		rest := strings.TrimPrefix(line, protocol.TypeFile+"|")
		sep := strings.LastIndex(rest, "|")
		filename := rest[:sep]
		size, _ := strconv.ParseInt(rest[sep+1:], 10, 64)

		srvErrCh <- HandleIncoming(&bufConn{Conn: conn, r: r}, filename, size, dstDir, nil)
	}()

	// 4. Gọi SendFile tới cổng vừa mở
	peer := discovery.Peer{
		Name:    "Receiver",
		IP:      "127.0.0.1",
		TCPPort: port,
	}
	var lastSendPct float64
	err = SendFile(peer, srcPath, func(percent float64) {
		lastSendPct = percent
	})
	if err != nil {
		t.Fatalf("SendFile failed: %v", err)
	}
	if lastSendPct != 100 {
		t.Errorf("expected final send progress 100%%, got %.0f%%", lastSendPct)
	}

	// Chờ server nhận xong
	if err := <-srvErrCh; err != nil {
		t.Fatalf("HandleIncoming failed: %v", err)
	}

	// 5. Kiểm tra nội dung file đích và đảm bảo không còn file .part
	dstPath := filepath.Join(dstDir, "random_1mb.bin")
	dstData, err := os.ReadFile(dstPath)
	if err != nil {
		t.Fatalf("failed to read destination file: %v", err)
	}
	if !bytes.Equal(srcData, dstData) {
		t.Errorf("file content mismatch between source and destination")
	}

	partPath := filepath.Join(dstDir, ".random_1mb.bin.part")
	if _, err := os.Stat(partPath); !os.IsNotExist(err) {
		t.Errorf("expected temp part file %q to be removed, but it still exists", partPath)
	}
}

func TestInterruptedTransferCleansUpPartFile(t *testing.T) {
	dstDir := t.TempDir()
	c1, c2 := net.Pipe()

	// Đầu gửi chỉ ghi 500 byte rồi đóng kết nối đột ngột (trong khi khai báo size = 1000)
	go func() {
		defer c1.Close()
		_, _ = c1.Write(make([]byte, 500))
	}()

	err := HandleIncoming(c2, "a.bin", 1000, dstDir, nil)
	if err == nil {
		t.Fatalf("expected error on interrupted transfer, got nil")
	}

	// Không được tồn tại file tạm .a.bin.part
	partPath := filepath.Join(dstDir, ".a.bin.part")
	if _, err := os.Stat(partPath); !os.IsNotExist(err) {
		t.Errorf("expected temp file %q to be deleted after error", partPath)
	}

	// Không được tồn tại file hoàn chỉnh a.bin
	finalPath := filepath.Join(dstDir, "a.bin")
	if _, err := os.Stat(finalPath); !os.IsNotExist(err) {
		t.Errorf("expected final file %q not to exist after error", finalPath)
	}
}

func TestPathTraversalSanitized(t *testing.T) {
	parentDir := t.TempDir()
	dstDir := filepath.Join(parentDir, "downloads")

	c1, c2 := net.Pipe()
	payload := []byte("malicious content")

	go func() {
		defer c1.Close()
		_, _ = c1.Write(payload)
	}()

	// Truyền tên file có đường dẫn thoát ra thư mục cha
	err := HandleIncoming(c2, "../evil", int64(len(payload)), dstDir, nil)
	if err != nil {
		t.Fatalf("HandleIncoming returned unexpected error: %v", err)
	}

	// File tuyệt đối không được xuất hiện ở thư mục cha
	escapedPath := filepath.Join(parentDir, "evil")
	if _, err := os.Stat(escapedPath); !os.IsNotExist(err) {
		t.Fatalf("SECURITY ISSUE: file escaped to parent directory %q", escapedPath)
	}

	// File phải nằm an toàn bên trong dstDir/evil
	safePath := filepath.Join(dstDir, "evil")
	got, err := os.ReadFile(safePath)
	if err != nil {
		t.Fatalf("expected file at %q, got error: %v", safePath, err)
	}
	if !bytes.Equal(got, payload) {
		t.Errorf("content mismatch: got %q, want %q", got, payload)
	}
}

func TestEmptyFile(t *testing.T) {
	dstDir := t.TempDir()
	c1, c2 := net.Pipe()
	_ = c1.Close()

	var reportedPct float64
	err := HandleIncoming(c2, "empty.txt", 0, dstDir, func(percent float64) {
		reportedPct = percent
	})
	if err != nil {
		t.Fatalf("HandleIncoming failed on 0-byte file: %v", err)
	}
	if reportedPct != 100 {
		t.Errorf("expected 100%% progress callback on empty file, got %.0f%%", reportedPct)
	}

	finalPath := filepath.Join(dstDir, "empty.txt")
	info, err := os.Stat(finalPath)
	if err != nil {
		t.Fatalf("expected empty file %q to be created, got error: %v", finalPath, err)
	}
	if info.Size() != 0 {
		t.Errorf("expected file size 0, got %d", info.Size())
	}
}

func TestSenderSendsExtraBytes(t *testing.T) {
	dstDir := t.TempDir()
	c1, c2 := net.Pipe()

	// Tạo dữ liệu 1500 byte (1000 byte đầu khác với 500 byte thừa phía sau để kiểm tra)
	payload := make([]byte, 1500)
	for i := range 1000 {
		payload[i] = 'A'
	}
	for i := 1000; i < 1500; i++ {
		payload[i] = 'B'
	}

	// 1. Đầu gửi ghi 1500 byte rồi đóng kết nối.
	// Lưu ý: vì net.Pipe() đồng bộ và HandleIncoming sẽ đóng c2 ngay khi đọc đủ 1000 byte,
	// lần ghi 500 byte thừa có thể trả về io.ErrClosedPipe — bỏ qua lỗi Write ở đây.
	go func() {
		defer c1.Close()
		_, _ = c1.Write(payload)
	}()

	// 2. Gọi HandleIncoming chỉ nhận đúng 1000 byte
	if err := HandleIncoming(c2, "x.bin", 1000, dstDir, nil); err != nil {
		t.Fatalf("HandleIncoming failed: %v", err)
	}

	// 3. Kiểm tra file x.bin có đúng 1000 byte và khớp phần đầu
	finalPath := filepath.Join(dstDir, "x.bin")
	got, err := os.ReadFile(finalPath)
	if err != nil {
		t.Fatalf("failed to read x.bin: %v", err)
	}
	if len(got) != 1000 {
		t.Fatalf("expected file size 1000 bytes, got %d", len(got))
	}
	if !bytes.Equal(got, payload[:1000]) {
		t.Errorf("file content mismatch: expected first 1000 bytes of payload")
	}
}

// bufConn bọc net.Conn để đọc qua bufio.Reader, tránh mất những byte
// đã bị bufio.Reader đọc dư vào buffer sau dòng header.
type bufConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufConn) Read(p []byte) (int, error) {
	return c.r.Read(p)
}
