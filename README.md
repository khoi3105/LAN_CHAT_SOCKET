# LAN_CHAT_SOCKET
Computer Networking socket project

# Cách test protocol trong file protocol_test.go
```bash
 go test -v ./internal/protocol
```
## Nếu thấy PASS hết thì ok

# run on windows
```bash
$env:GOOS = "windows"; $env:GOARCH = "amd64"
go run .
```

# build for windows
```bash
$env:GOOS="windows"; $env:GOARCH="amd64"; go build -o build/lanchat_windows_amd64.exe
```

# build for mac silicon
```bash
$env:GOOS="darwin"; $env:GOARCH="arm64"; $env:CGO_ENABLED="0"; go build -o build/lanchat_mac_arm64
```

# build for linux
```bash
$env:GOOS="linux"; $env:GOARCH="amd64"; $env:CGO_ENABLED="0"; go build -o build/lanchat_linux_amd64
```

# build for android
```bash
$env:GOOS="android"; $env:GOARCH="arm64"; $env:CGO_ENABLED="0"; go build -o build/lanchat_android_arm64
```

# build all
```bash
$env:CGO_ENABLED="0"; $env:GOOS="windows"; $env:GOARCH="amd64"; go build -o build/lanchat.exe .; 
$env:GOOS="linux"; $env:GOARCH="amd64"; go build -o build/lanchat_linux_amd64 .; 
$env:GOOS="android"; $env:GOARCH="arm64"; go build -o build/lanchat_android_arm64 .; 
$env:GOOS="darwin"; $env:GOARCH="arm64"; go build -o build/lanchat_mac_arm64 .; 
Remove-Item env:GOOS, env:GOARCH, env:CGO_ENABLED -ErrorAction SilentlyContinue
```

# remove temp env to run using go run . on windows
```bash
Remove-Item env:GOOS, env:GOARCH, env:CGO_ENABLED -ErrorAction SilentlyContinue
```