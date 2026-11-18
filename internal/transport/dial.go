package transport

import (
	"net"
	"strconv"
	"time"
)

func Dial(ip string, port int, header []byte) (net.Conn, error) {
	addr := net.JoinHostPort(ip, strconv.Itoa(port))
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return nil, err
	}

	if _, err := conn.Write(header); err != nil {
		conn.Close()
		return nil, err
	}

	return conn, nil
}
