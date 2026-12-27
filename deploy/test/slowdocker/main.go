// Slowdocker đứng giữa docker CLI và Docker thật để deploy_test.sh dựng lại đúng thời điểm "Docker đang làm dở".
//
// Cách dùng: slowdocker <socket nghe> <socket của Docker> <create|start>
//
// Yêu cầu create hoặc start đầu tiên của container "compose run" bị giữ lại, cho đến khi có một lần liệt kê
// container của "compose run" được trả lời sau đó. Rồi nó được chuyển tiếp dù client đã ngắt, vì Docker thật cũng
// làm nốt yêu cầu đã nhận. Mỗi sự kiện là một dòng ở stdout.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"os"
	"strings"
	"sync"
	"time"
)

type gate struct {
	mu       sync.Mutex
	oneoff   string // ID của container "compose run".
	held     bool
	released chan struct{}
}

func main() {
	if len(os.Args) != 4 {
		log.Fatal("cách dùng: slowdocker <socket nghe> <socket của Docker> <create|start>")
	}
	listener, err := net.Listen("unix", os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	target, hold := os.Args[2], os.Args[3]
	g := &gate{released: make(chan struct{})}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.Out.URL.Scheme, r.Out.URL.Host = "http", "docker"
		},
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "unix", target)
		}},
		FlushInterval:  -1,
		ModifyResponse: g.watch,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			fmt.Println("lỗi", r.Method, r.URL.Path, err)
			w.WriteHeader(http.StatusBadGateway)
		},
	}
	log.Fatal(http.Serve(listener, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if kind := g.kind(r); kind != "" {
			fmt.Println("nhận", kind)
			if kind == hold {
				r = g.wait(r)
			}
		}
		proxy.ServeHTTP(w, r)
		if listsOneoff(r) {
			g.release()
		}
	})))
}

// kind là "create" hoặc "start" nếu yêu cầu thuộc về container "compose run".
func (g *gate) kind(r *http.Request) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	switch {
	case r.Method != http.MethodPost:
		return ""
	case strings.HasSuffix(r.URL.Path, "/containers/create") && strings.Contains(r.URL.Query().Get("name"), "-run-"):
		return "create"
	case g.oneoff != "" && strings.HasSuffix(r.URL.Path, "/containers/"+g.oneoff+"/start"):
		return "start"
	}
	return ""
}

func listsOneoff(r *http.Request) bool {
	return strings.HasSuffix(r.URL.Path, "/containers/json") &&
		strings.Contains(r.URL.Query().Get("filters"), "oneoff=True")
}

// wait giữ yêu cầu lại. Đọc hết body trước, vì client có thể ngắt trong lúc chờ.
func (g *gate) wait(r *http.Request) *http.Request {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		log.Fatal(err)
	}
	g.mu.Lock()
	g.held = true
	g.mu.Unlock()
	fmt.Println("giữ")
	select {
	case <-g.released:
	case <-time.After(time.Minute):
		log.Fatal("không có lần liệt kê nào sau một phút")
	}
	if r.Context().Err() != nil {
		fmt.Println("thả, client đã ngắt")
	} else {
		fmt.Println("thả, client còn chờ")
	}
	// Cần một context có Done, nếu không ReverseProxy vẫn tự hủy khi client ngắt.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), time.Minute)
	context.AfterFunc(ctx, cancel)
	r = r.WithContext(ctx)
	r.Body = io.NopCloser(bytes.NewReader(body))
	return r
}

func (g *gate) release() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.held {
		g.held = false
		close(g.released)
	}
}

// watch ghi kết quả của create và start, và nhớ ID của container.
func (g *gate) watch(resp *http.Response) error {
	kind := g.kind(resp.Request)
	if kind == "" {
		return nil
	}
	if kind == "create" && resp.StatusCode == http.StatusCreated {
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return err
		}
		resp.Body = io.NopCloser(bytes.NewReader(body))
		var created struct{ ID string }
		if err := json.Unmarshal(body, &created); err != nil {
			return err
		}
		g.mu.Lock()
		g.oneoff = created.ID
		g.mu.Unlock()
	}
	fmt.Println("xong", kind, resp.StatusCode)
	return nil
}
