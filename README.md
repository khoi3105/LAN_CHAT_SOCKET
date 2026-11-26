# LAN_CHAT_SOCKET

Ứng dụng chat và gửi file trong mạng LAN theo mô hình **Peer-to-Peer**, viết bằng Go, giao diện console.
Đồ án 1 – Socket Programming, môn Mạng máy tính (lớp 25C04, ĐH KHTN TP.HCM).

- **UDP (cổng 9999):** tự động tìm peer trong mạng LAN và cập nhật trạng thái online/away.
- **TCP (mặc định cổng 5000):** chat trực tiếp 1-1 và truyền file trên kết nối riêng.

## Thành viên

| MSSV     | Họ và tên       |
| -------- | --------------- |
| 25127082 | Ngô Đăng Khôi   |
| 25127441 | Lưu Thiện Nhân  |
| 25127452 | Châu Tiến Phát  |

## Cấu trúc thư mục

```text
main.go                  Đọc tham số, khởi động TCP server + discovery, nối lệnh CLI với các module
internal/
  discovery/             UDP broadcast gói HELLO mỗi 3s, xóa peer quá 10s không thấy
  transport/             TCP server: Accept, đọc dòng đầu để phân loại CHAT / FILE; hàm Dial
  protocol/              Mã hóa / giải mã các gói HELLO, CHAT, MSG, FILE, BYE
  chat/                  Quản lý nhiều phiên chat, tin chưa đọc, gửi/nhận MSG và BYE
  filetransfer/          Gửi / nhận file theo khối 32KB, file tạm .part, báo tiến độ
  ui/                    Console ở Raw Mode, in bất đồng bộ không làm hỏng dòng đang gõ
downloads/               Thư mục mặc định lưu file nhận được
```

## Yêu cầu

- Go phiên bản trong [go.mod](go.mod) (hiện tại `go 1.27.3`).
- Các máy cùng một mạng LAN, firewall cho phép **UDP 9999** và **cổng TCP** của chương trình.

## Chạy chương trình

```bash
go run . -name Alice
```

Các tham số:

| Cờ           | Mặc định    | Ý nghĩa                                                       |
| ------------ | ----------- | ------------------------------------------------------------- |
| `-name`      | (bắt buộc)  | Tên hiển thị trong LAN. Có thể gõ thẳng `go run . Alice`, hoặc bỏ trống để chương trình hỏi |
| `-port`      | `5000`      | Cổng TCP nhận chat và file (1025–65535, khác 9999). Nếu cổng bận sẽ tự chuyển sang cổng kế tiếp |
| `-downloads` | `downloads` | Thư mục lưu file nhận được                                    |

Chạy thử 2 peer trên cùng một máy (mở 2 terminal):

```bash
go run . -name Alice -port 5000
```

```bash
go run . -name Bob -port 5001
```

## Các lệnh trong chương trình

| Lệnh                     | Ý nghĩa                                         |
| ------------------------ | ----------------------------------------------- |
| `/list`                  | Xem danh sách peer đang online                  |
| `/chat <tên>`            | Kết nối và chat với một peer (hoặc chuyển sang phiên đã có, kèm tin chưa đọc) |
| `<nội dung>`             | Gõ không có dấu `/` để gửi tin nhắn cho peer đang chat |
| `/send <đường_dẫn_file>` | Gửi file cho peer đang chat (chạy nền, vẫn chat được) |
| `/leave`                 | Rời phiên chat hiện tại                         |
| `/status <online\|away>` | Đổi trạng thái hiển thị                          |
| `/help`                  | Xem hướng dẫn                                   |
| `/quit`                  | Thoát (hoặc Ctrl+C / Ctrl+D)                    |
| `/clear`                 | Xóa màn hình                    |

Ví dụ:

```text
/list
  [1] Bob (192.168.1.12:5001) [online]
/chat Bob
[System] Đã kết nối chat với Bob.
xin chào
/send ./report.pdf
[File] Gửi report.pdf [#####-----] 50%
```

## Giao thức

Giao thức dạng văn bản, các trường cách nhau bằng dấu `|`:

| Gói    | Giao thức | Cú pháp                                   | Ghi chú                                   |
| ------ | --------- | ----------------------------------------- | ----------------------------------------- |
| HELLO  | UDP       | `HELLO\|<name>\|<tcp_port>\|<status>\|<id>`| Broadcast mỗi 3 giây                       |
| CHAT   | TCP       | `CHAT\|<sender_name>\n`                     | Dòng đầu tiên của kết nối chat             |
| MSG    | TCP       | `MSG\|<byte_length>\|<utf8_text>`            | Độ dài tính bằng byte, không có `\n` cuối  |
| FILE   | TCP       | `FILE\|<filename>\|<size>\n` + dữ liệu file  | Mỗi file một kết nối TCP riêng             |
| BYE    | TCP       | `BYE\|\n`                                   | Báo rời phiên chat                         |

## Chạy test

```bash
go test ./...
```

Test từng package:

```bash
go test -v ./internal/protocol
```

```bash
go test -v ./internal/filetransfer
```

Nếu tất cả đều `PASS` là ổn.

## Build cho nhiều hệ điều hành

File build ra nằm trong thư mục `build/` (đã có trong `.gitignore`).

### macOS / Linux (bash, zsh)

```bash
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o build/lanchat_windows_amd64.exe .
```

```bash
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -o build/lanchat_mac_arm64 .
```

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o build/lanchat_linux_amd64 .
```

```bash
CGO_ENABLED=0 GOOS=android GOARCH=arm64 go build -o build/lanchat_android_arm64 .
```

### Windows (PowerShell)

Build từng bản:

```powershell
$env:GOOS="windows"; $env:GOARCH="amd64"; go build -o build/lanchat_windows_amd64.exe .
```

```powershell
$env:GOOS="darwin"; $env:GOARCH="arm64"; $env:CGO_ENABLED="0"; go build -o build/lanchat_mac_arm64 .
```

```powershell
$env:GOOS="linux"; $env:GOARCH="amd64"; $env:CGO_ENABLED="0"; go build -o build/lanchat_linux_amd64 .
```

```powershell
$env:GOOS="android"; $env:GOARCH="arm64"; $env:CGO_ENABLED="0"; go build -o build/lanchat_android_arm64 .
```

Build tất cả một lần:

```powershell
$env:CGO_ENABLED="0"; $env:GOOS="windows"; $env:GOARCH="amd64"; go build -o build/lanchat.exe .;
$env:GOOS="linux"; $env:GOARCH="amd64"; go build -o build/lanchat_linux_amd64 .;
$env:GOOS="android"; $env:GOARCH="arm64"; go build -o build/lanchat_android_arm64 .;
$env:GOOS="darwin"; $env:GOARCH="arm64"; go build -o build/lanchat_mac_arm64 .;
Remove-Item env:GOOS, env:GOARCH, env:CGO_ENABLED -ErrorAction SilentlyContinue
```

Sau khi build xong, xóa biến môi trường tạm để `go run .` chạy lại bình thường trên Windows:

```powershell
Remove-Item env:GOOS, env:GOARCH, env:CGO_ENABLED -ErrorAction SilentlyContinue
```

### Chạy file đã build

```bash
./build/lanchat_mac_arm64 -name Alice
```

Trên Windows: `.\build\lanchat_windows_amd64.exe -name Alice`.
