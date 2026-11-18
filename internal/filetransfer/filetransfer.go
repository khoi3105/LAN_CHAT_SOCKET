package filetransfer

import (
	"fmt"
	"io"
	"lanchat/internal/discovery"
	"lanchat/internal/protocol"
	"lanchat/internal/transport"
	"net"
	"os"
	"path/filepath"
	"time"
)

type progress struct {
	total    int64
	done     int64
	lastStep int64 // mốc 10% đã báo gần nhất, khởi tạo = -1
	cb       func(float64)
}

func newProgress(t int64, d int64, cb func(float64)) *progress {
	return &progress{
		total:    t,
		lastStep: -1,
		cb:       cb,
	}
}

func (p *progress) add(n int) {
	if p.total <= 0 || n <= 0 {
		return
	}

	p.done += int64(n)
	step := p.done * 10 / p.total
	if step > 10 {
		step = 10
	}

	if step > p.lastStep {
		p.lastStep = step
		if p.cb != nil {
			p.cb(float64(step * 10))
		}
	}
}

func SendFile(peer discovery.Peer, filePath string, onProgress func(percent float64)) error {

	// 1. Mở file và kiểm tra thông tin
	f, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("open file: %w", err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("stat file: %w", err)
	}
	if info.IsDir() {
		return fmt.Errorf("cannot send a directory: %q", filePath)
	}
	size := info.Size()

	// 2. Kết nối TCP và gửi header mở đầu
	conn, err := transport.Dial(peer.IP, peer.TCPPort, protocol.EncodeFileHeader(filepath.Base(filePath), size))
	if err != nil {
		return fmt.Errorf("dial peer: %w", err)
	}
	defer conn.Close()

	// Khởi tạo bộ theo dõi tiến độ
	p := newProgress(size, 0, onProgress)

	// 3. Đọc file theo khối 32KB và gửi qua
	limited := io.LimitReader(f, size)
	buf := make([]byte, 32*1024)
	var sent int64
	for {
		n, err := limited.Read(buf)
		if n > 0 {
			_ = conn.SetWriteDeadline(time.Now().Add(30 * time.Second))
			if _, wErr := conn.Write(buf[:n]); wErr != nil {
				return fmt.Errorf("write stream: %w", wErr)
			}
			sent += int64(n)
			p.add(n)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read file: %w", err)
		}
	}

	// Trường hợp file rỗng (size == 0): báo hoàn tất 100%
	if size == 0 && onProgress != nil {
		onProgress(100)
	}

	// 4. Kiểm tra tính toàn vẹn kích thước sau khi gửi
	if sent != size {
		return fmt.Errorf("file size changed during transfer: expected %d, sent %d", size, sent)
	}

	return nil
}

// HandleIncoming receives a file from an accepted dedicated TCP connection.
// Requirements:
//   - Ghi tạm dữ liệu vào file có đuôi `.part` (ví dụ: `downloads/report.pdf.part`).
//   - Cập nhật tiến độ nhận file.
//   - Nếu nhận thành công trọn vẹn: đổi tên (os.Rename) từ `.part` thành file thật.
//   - Nếu có lỗi hoặc bị gián đoạn giữa chừng: xóa file `.part` bằng os.Remove để tránh rác và hỏng dữ liệu.
func HandleIncoming(conn net.Conn, filename string, size int64, downloadDir string, onProgress func(percent float64)) error {
	defer conn.Close()

	if size < 0 {
		return fmt.Errorf("invalid file size: %d", size)
	}

	// 1. Làm sạch tên file chống Path Traversal
	name := filepath.Base(filename)
	if name == "" || name == "." || name == ".." || name == "/" || name == `\` {
		return fmt.Errorf("invalid filename: %q", filename)
	}

	// Đảm bảo thư mục lưu file tồn tại
	if err := os.MkdirAll(downloadDir, 0755); err != nil {
		return fmt.Errorf("create download dir: %w", err)
	}

	// 2. Đường dẫn file tạm và file đích
	tempPath := filepath.Join(downloadDir, "."+name+".part")
	finalPath := filepath.Join(downloadDir, name)

	// 3. Tạo file tạm + "lưới an toàn" tự dọn dẹp nếu lỗi
	f, err := os.Create(tempPath)
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}

	ok := false
	defer func() {
		if !ok {
			_ = f.Close()
			_ = os.Remove(tempPath) // lỗi/đứt giữa chừng -> xoá .part
		}
	}()

	// Khởi tạo bộ theo dõi tiến độ
	p := newProgress(size, 0, onProgress)

	// 4. Vòng lặp đọc ĐÚNG size byte
	buf := make([]byte, 32*1024)
	remaining := size
	for remaining > 0 {
		_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))

		chunk := buf
		if remaining < int64(len(buf)) {
			chunk = buf[:remaining]
		}

		n, err := conn.Read(chunk)
		if n > 0 {
			if _, wErr := f.Write(chunk[:n]); wErr != nil {
				return fmt.Errorf("write file: %w", wErr)
			}
			remaining -= int64(n)
			p.add(n)
		}
		if err != nil {
			// EOF khi remaining > 0 nghĩa là bên gửi đứt kết nối trước khi đủ dữ liệu
			return fmt.Errorf("read stream: %w", err)
		}
	}

	// Trường hợp file rỗng (size == 0): báo hoàn tất 100%
	if size == 0 && onProgress != nil {
		onProgress(100)
	}

	// 5. Đủ 100%: đóng file RỒI mới đổi tên
	if err := f.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tempPath, finalPath); err != nil {
		return fmt.Errorf("rename temp file: %w", err)
	}

	ok = true
	return nil
}
