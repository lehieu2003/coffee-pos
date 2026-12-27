// Lệnh fakeserver giả lập coffee-server serve trong deploy_test.sh.
// Lệnh khác được chuyển cho /coffee-server thật trong cùng image.
package main

import (
	"fmt"
	"net/http"
	"os"
	"syscall"
	"time"
)

func main() {
	if len(os.Args) != 2 || os.Args[1] != "serve" {
		if os.Getenv("FAKE_MIGRATE") == "hang" {
			time.Sleep(time.Hour)
		}
		if os.Getenv("FAKE_MIGRATE") == "fail" {
			fmt.Fprintln(os.Stderr, "Lỗi: migrate hỏng có chủ đích")
			os.Exit(1)
		}
		args := append([]string{"/coffee-server"}, os.Args[1:]...)
		fmt.Fprintln(os.Stderr, "Lỗi:", syscall.Exec(args[0], args, os.Environ()))
		os.Exit(1)
	}

	reply := func(status int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = fmt.Fprintln(w, body)
		}
	}
	ready := http.StatusOK
	if os.Getenv("FAKE_READYZ") == "fail" {
		ready = http.StatusServiceUnavailable
	}
	http.Handle("GET /healthz", reply(http.StatusOK, "{}"))
	http.Handle("GET /readyz", reply(ready, "{}"))
	http.Handle("GET /v1/meta", reply(http.StatusOK, fmt.Sprintf(`{"version":%q}`, os.Getenv("FAKE_VERSION"))))
	// Cho test biết Caddy gửi gì cho server.
	http.HandleFunc("GET /forwarded-for", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintln(w, r.Header.Values("X-Forwarded-For"))
	})

	server := &http.Server{Addr: ":8080", ReadHeaderTimeout: 5 * time.Second}
	fmt.Fprintln(os.Stderr, server.ListenAndServe())
	os.Exit(1)
}
