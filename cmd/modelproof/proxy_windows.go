package main

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// useSystemProxy copies the Windows system proxy (Settings → Proxy, which
// Clash and similar tools set) into HTTPS_PROXY / HTTP_PROXY, since Go reads
// only the environment. Requests to localhost are never proxied.
func useSystemProxy() string {
	if os.Getenv("HTTPS_PROXY") != "" || os.Getenv("https_proxy") != "" || os.Getenv("HTTP_PROXY") != "" {
		return ""
	}
	const key = `HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings`
	if !strings.Contains(regValue(key, "ProxyEnable"), "0x1") {
		return ""
	}
	server := strings.TrimSpace(regValue(key, "ProxyServer"))
	if server == "" {
		return ""
	}
	proxy := server
	if strings.Contains(server, "=") { // "http=host:port;https=host:port"
		proxy = ""
		for _, part := range strings.Split(server, ";") {
			k, v, ok := strings.Cut(part, "=")
			if ok && (k == "https" || k == "http" && proxy == "") {
				proxy = v
			}
		}
	}
	if proxy == "" {
		return ""
	}
	if !strings.Contains(proxy, "://") {
		proxy = "http://" + proxy
	}
	os.Setenv("HTTPS_PROXY", proxy)
	os.Setenv("HTTP_PROXY", proxy)
	return proxy
}

func regValue(key, name string) string {
	cmd := exec.Command("reg", "query", key, "/v", name)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) >= 3 && strings.EqualFold(f[0], name) {
			return strings.Join(f[2:], " ")
		}
	}
	return ""
}
