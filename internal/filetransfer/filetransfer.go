package filetransfer

import (
	"errors"
	"net"
)

// SendFile establishes a dedicated TCP connection to send a file to a peer.
// Parameters:
//   - peerIP, peerPort: Địa chỉ TCP của peer nhận
//   - filePath: Đường dẫn file cần gửi trên máy gửi
//   - onProgress: Hàm callback nhận % tiến độ (0.0 -> 100.0)
func SendFile(peerIP string, peerPort int, filePath string, onProgress func(percent float64)) error {
	// TODO: Lập trình gửi file qua luồng TCP riêng biệt
	// 1. Mở file bằng os.Open(filePath), lấy kích thước bằng file.Stat().
	// 2. Kết nối TCP đến peerIP:peerPort bằng net.Dial("tcp", ...).
	// 3. Gửi header mở đầu: protocol.EncodeFileHeader(filepath.Base(filePath), fileSize).
	// 4. Đọc file và gửi dữ liệu qua socket theo từng khối đệm 8KB (make([]byte, 8192)).
	// 5. Cập nhật số bytes đã gửi và gọi callback onProgress để hiển thị thanh tiến độ trên giao diện.
	// 6. Đóng kết nối khi gửi xong.
	return errors.New("not implemented")
}

// HandleIncomingFile receives a file from an accepted dedicated TCP connection.
// Requirements:
//   - Ghi tạm dữ liệu vào file có đuôi `.part` (ví dụ: `downloads/report.pdf.part`).
//   - Cập nhật tiến độ nhận file.
//   - Nếu nhận thành công trọn vẹn: đổi tên (os.Rename) từ `.part` thành file thật.
//   - Nếu có lỗi hoặc bị gián đoạn giữa chừng: xóa file `.part` bằng os.Remove để tránh rác và hỏng dữ liệu.
func HandleIncomingFile(conn net.Conn, filename string, size int64, downloadDir string, onProgress func(percent float64)) error {
	// TODO: Lập trình nhận file qua luồng TCP
	// 1. Tạo đường dẫn file tạm: tempPath = filepath.Join(downloadDir, filename + ".part").
	// 2. Mở file tạm để ghi: os.Create(tempPath).
	// 3. Dùng vòng lặp đọc đúng `size` bytes từ `conn` theo khối 8KB và ghi vào file tạm.
	// 4. Nếu gặp lỗi giữa chừng: đóng file, xóa tempPath bằng os.Remove(tempPath), trả về lỗi.
	// 5. Nếu đọc đủ 100% bytes: đóng file, đổi tên file tạm thành filepath.Join(downloadDir, filename).
	return errors.New("not implemented")
}
