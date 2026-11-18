package transport

import (
	"bufio"
	"fmt"
	"lanchat/internal/protocol"
	"net"
	"strconv"
	"strings"
	"time"
)

type Handlers struct {
	OnChat func(name string, conn net.Conn, r *bufio.Reader)
	OnFile func(conn net.Conn, filename string, size int64)
}

type Server struct {
	listener net.Listener
	h        Handlers
}

func New(h Handlers) *Server {
	return &Server{
		h: h,
	}
}

func (s *Server) Start(port int) (int, error) {
	var ln net.Listener
	var err error
	actualPort := port

	// Tự động dò tìm cổng trống nếu cổng mong muốn đã bị chiếm
	for attempts := 0; attempts < 100; attempts++ {
		ln, err = net.Listen("tcp", fmt.Sprintf(":%d", actualPort))
		if err == nil {
			break
		}
		actualPort++
	}
	if err != nil {
		return 0, err
	}
	s.listener = ln

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return // listener đã đóng (Stop)
			}
			go s.dispatch(conn) // mỗi kết nối một goroutine
		}
	}()
	return actualPort, nil
}

// dispatch đọc dòng đầu tiên để biết kết nối này là CHAT hay FILE.
func (s *Server) dispatch(conn net.Conn) {
	r := bufio.NewReader(conn) // giữ lại r, không tạo reader mới về sau

	// Chống treo khi ai đó kết nối mà không gửi gì / không bấm Enter
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	line, err := r.ReadString('\n')
	conn.SetReadDeadline(time.Time{}) // bỏ giới hạn cho phần chat sau

	if err != nil {
		conn.Close()
		return
	}
	line = strings.TrimRight(line, "\r\n")

	switch {
	case strings.HasPrefix(line, protocol.TypeChat+"|"):
		name := strings.TrimPrefix(line, protocol.TypeChat+"|")
		if name == "" {
			conn.Close()
			return
		}
		s.h.OnChat(name, conn, r)

	case strings.HasPrefix(line, protocol.TypeFile+"|"):
		rest := strings.TrimPrefix(line, protocol.TypeFile+"|") // "report.pdf|12345"
		i := strings.LastIndex(rest, "|")
		if i <= 0 {
			conn.Close()
			return
		}
		filename := rest[:i]
		size, err := strconv.ParseInt(rest[i+1:], 10, 64)
		if err != nil || size < 0 {
			conn.Close()
			return
		}
		// bufConn: đọc qua r để không mất phần đầu file đã nằm trong buffer
		s.h.OnFile(&bufConn{Conn: conn, r: r}, filename, size)

	default: // "abc", "MSG|...", "BYE|"... gói đầu không hợp lệ
		conn.Close()
	}
}

func (s *Server) Stop() {
	if s.listener != nil {
		s.listener.Close()
	}
}

// bufConn là một net.Conn nhưng đọc qua bufio.Reader,
// để không mất những byte reader đã đọc dư.
type bufConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufConn) Read(p []byte) (int, error) {
	return c.r.Read(p)
}
