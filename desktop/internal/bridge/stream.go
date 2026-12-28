package bridge

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/lehieu2003/coffee-pos/api/client"
)

const eventsPath = "/v1/events"

// stream mở luồng và báo cho trang đến khi luồng đứt.
func (b *Bridge) stream(ctx context.Context, address, token string, visit int) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	alive := time.AfterFunc(min(requestTimeout, b.pace.quiet), cancel)
	defer alive.Stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address+eventsPath, nil)
	if err != nil {
		return errUnreadable
	}
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Accept-Encoding", "identity") // Nén thì proxy có thể giữ sự kiện lại cho đủ khối.
	req.Header.Set("Authorization", "Bearer "+token)
	// Không dùng chung Timeout với API, vì nó tính cả lúc đọc nội dung.
	resp, err := (&http.Client{Transport: b.http.Transport, CheckRedirect: b.http.CheckRedirect}).Do(req)
	if err != nil {
		return errOffline
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		content, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		var e client.Error
		if resp.StatusCode < 400 || json.Unmarshal(content, &e) != nil || e.Code == "" {
			return errUnreadable
		}
		return &Problem{string(e.Code), e.Message}
	}
	if kind, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type")); err != nil || kind != "text/event-stream" {
		return errUnreadable
	}

	changed := make(chan string)
	go func() {
		defer close(changed)
		readChanges(resp.Body, func() { alive.Reset(b.pace.quiet) }, func(topic string) bool {
			select {
			case changed <- topic:
				return true
			case <-ctx.Done():
				return false
			}
		})
	}()
	b.announce(token, visit, topics)
	last := time.Now()
	waiting := map[string]bool{}
	var due <-chan time.Time
	for {
		select {
		case topic, ok := <-changed:
			if !ok {
				return errOffline // Lần nối lại sẽ báo mọi nhóm, gồm cả những nhóm đang chờ.
			}
			waiting[topic] = true
			if due == nil {
				due = time.After(b.pace.gap - time.Since(last))
			}
		case <-due:
			due, last = nil, time.Now()
			b.announce(token, visit, slices.DeleteFunc(slices.Clone(topics), func(t string) bool { return !waiting[t] }))
			clear(waiting)
		}
	}
}

// readChanges đọc luồng SSE đến khi nó hết hoặc found trả false. alive được gọi mỗi khi có dòng mới. Chú thích, tên sự kiện
// lạ và topic lạ bị bỏ qua, nên không chữ nào của server đi thẳng đến trang.
func readChanges(body io.Reader, alive func(), found func(topic string) bool) {
	name, data := "", ""
	for lines := bufio.NewScanner(body); lines.Scan(); {
		alive()
		field, value, _ := strings.Cut(lines.Text(), ":")
		value = strings.TrimPrefix(value, " ")
		switch {
		case lines.Text() == "":
			var e client.ChangeEvent
			if name == "changed" && json.Unmarshal([]byte(data), &e) == nil && slices.Contains(topics, string(e.Topic)) {
				if !found(string(e.Topic)) {
					return
				}
			}
			name, data = "", ""
		case field == "event":
			name = value
		case field == "data":
			data += value
		}
	}
}
