package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lehieu2003/coffee-pos/api/client"
)

// VisitHeader mang State.Visit của trang lúc gửi. Yêu cầu của người dùng trước đến muộn thì bị từ chối, không được gửi
// đi dưới tên người dùng sau.
const VisitHeader = "X-Pos-Visit"

// Mã lỗi do bridge tạo, không có trong hợp đồng API.
const (
	// CodeOffline là không nhận được câu trả lời: mất mạng, sai địa chỉ hoặc quá thời gian chờ. Server có thể đã làm.
	CodeOffline = "offline"
	// CodeSessionChanged là người dùng đã đổi trong lúc chờ. Server chưa nhận yêu cầu.
	CodeSessionChanged = "session_changed"
)

const (
	codeInternal        = string(client.ErrorCodeInternal)
	codeUnauthenticated = string(client.ErrorCodeUnauthenticated)
)

func (p *Problem) Error() string { return p.Message }

var (
	errOffline    = &Problem{CodeOffline, "Không kết nối được máy chủ. Hãy kiểm tra mạng rồi thử lại."}
	errUnreadable = &Problem{codeInternal, "Máy chủ đang gặp sự cố. Hãy thử lại sau ít phút."}
	errChanged    = &Problem{CodeSessionChanged, "Phiên đăng nhập đã đổi. Hãy thử lại."}
	errExpired    = &Problem{codeUnauthenticated, "Phiên đăng nhập đã hết hạn. Hãy đăng nhập lại."}
)

// apiPath chỉ nhận đường dẫn thường của hợp đồng: không mã hóa, không ".", ".." hay đoạn rỗng.
var apiPath = regexp.MustCompile(`^/v1(/[A-Za-z0-9_-][A-Za-z0-9._-]*)+$`)

// forwarded là các header của trang được gửi đến server.
var forwarded = []string{"Accept", "Content-Type", "Idempotency-Key"}

// request là một yêu cầu đến server.
type request struct {
	method, address, path, query, token string
	header                              http.Header
	body                                []byte
	// timeout là thời gian chờ riêng, 0 thì dùng requestTimeout.
	timeout time.Duration
}

// reply là câu trả lời đúng hợp đồng: JSON, 204 không có nội dung, hoặc ảnh JPEG của món.
type reply struct {
	status      int
	contentType string
	body        []byte
}

// API chuyển tiếp /v1/* đến server kèm token của phiên, trừ /v1/auth/* vì đăng nhập và đăng xuất đi qua Session. Trang
// luôn nhận JSON theo hợp đồng, trừ ảnh món, kể cả khi mất mạng hoặc proxy trả trang lỗi.
//
// Một yêu cầu chỉ được gửi một lần. Chờ đăng nhập lại rồi gửi lại là việc của trang.
func (b *Bridge) API() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			writeProblem(w, http.StatusMethodNotAllowed, &Problem{"invalid_request", "Yêu cầu không hợp lệ."})
			return
		}
		path := r.URL.EscapedPath()
		if !apiPath.MatchString(path) || path == "/v1/auth" || strings.HasPrefix(path, "/v1/auth/") {
			writeProblem(w, http.StatusNotFound, &Problem{"not_found", "Không tìm thấy."})
			return
		}
		// Trang chỉ nhận câu trả lời khi nó kết thúc, mà luồng sự kiện thì không kết thúc. Go giữ luồng, xem stream.go.
		if path == eventsPath {
			writeProblem(w, http.StatusNotFound, &Problem{"not_found", "Thay đổi được báo qua sự kiện changed, không qua đường dẫn này."})
			return
		}
		maxSize, tooLarge, timeout := int64(maxRequestSize), "Nội dung gửi đi quá lớn.", time.Duration(0)
		if isUpload(r.Method, path) {
			maxSize, tooLarge, timeout = maxUploadSize, "Ảnh lớn hơn 10 MB. Hãy thu nhỏ hoặc chọn ảnh khác.", uploadTimeout
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxSize))
		if err != nil {
			writeProblem(w, http.StatusRequestEntityTooLarge, &Problem{"payload_too_large", tooLarge})
			return
		}
		b.mu.Lock()
		address, token, visit := b.state.ServerURL, b.token, b.state.Visit
		mayReadMenu := b.state.Staff != nil && slices.Contains(b.state.Staff.Permissions, menuRead)
		b.mu.Unlock()
		if r.Header.Get(VisitHeader) != strconv.Itoa(visit) {
			writeProblem(w, http.StatusConflict, errChanged)
			return
		}
		if token == "" {
			writeProblem(w, http.StatusUnauthorized, errExpired)
			return
		}
		id := imageID(r.Method, path)
		if id != "" && mayReadMenu {
			if content := b.images.load(id); content != nil {
				writeContent(w, http.StatusOK, "image/jpeg", content)
				return
			}
		}
		header := http.Header{}
		for _, name := range forwarded {
			if v := r.Header.Values(name); len(v) > 0 {
				header[name] = v
			}
		}
		out := request{r.Method, address, path, r.URL.RawQuery, token, header, body, timeout}
		var got reply
		if id != "" {
			got, err = b.fetchImage(r.Context(), id, out)
		} else {
			got, err = b.send(r.Context(), out)
		}
		b.observe(r.Context(), err)
		var p *Problem
		switch {
		case err == nil && id != "":
			writeContent(w, got.status, "image/jpeg", got.body)
		case err == nil:
			write(w, got.status, got.body)
		case errors.As(err, &p) && p.Code == codeUnauthenticated:
			b.expire(token)
			write(w, got.status, got.body)
		case got.body != nil:
			write(w, got.status, got.body)
		case errors.Is(err, errOffline):
			writeProblem(w, http.StatusGatewayTimeout, errOffline)
		default:
			writeProblem(w, http.StatusBadGateway, errUnreadable)
		}
	})
}

func write(w http.ResponseWriter, status int, body []byte) {
	writeContent(w, status, "application/json; charset=utf-8", body)
}

func writeContent(w http.ResponseWriter, status int, contentType string, body []byte) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if status == http.StatusNoContent {
		w.WriteHeader(status)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	_, _ = w.Write(body) //nolint:gosec // Chỉ là JSON hoặc JPEG đã kiểm tra, và nosniff cấm coi nó là HTML.
}

func writeProblem(w http.ResponseWriter, status int, p *Problem) {
	body, _ := json.Marshal(p)
	write(w, status, body)
}

// observe cập nhật trạng thái mạng. Lỗi có mã của server nghĩa là vẫn có mạng; một yêu cầu thất bại chưa phải là mất
// mạng, nên hỏi lại ngay để biết chắc.
func (b *Bridge) observe(ctx context.Context, err error) {
	if ctx.Err() != nil {
		return
	}
	if answered(err) {
		b.setOnline(true)
	} else {
		b.checkSoon()
	}
}

// answered cho biết err là câu trả lời của chính server, không phải của mạng hay proxy.
func answered(err error) bool {
	return !errors.Is(err, errOffline) && !errors.Is(err, errUnreadable)
}

// ask gửi một yêu cầu của chính bridge và đọc câu trả lời vào out; out nil thì bỏ qua nội dung.
func (b *Bridge) ask(ctx context.Context, r request, out any) error {
	got, err := b.send(ctx, r)
	if err != nil || out == nil {
		return err
	}
	if json.Unmarshal(got.body, out) != nil {
		return errUnreadable
	}
	return nil
}

// send gửi một yêu cầu và chỉ nhận câu trả lời là JSON hoặc 204. Lỗi như exchange.
func (b *Bridge) send(ctx context.Context, r request) (reply, error) {
	got, err := b.exchange(ctx, r)
	if err == nil && got.status != http.StatusNoContent && !json.Valid(got.body) {
		return reply{}, errUnreadable
	}
	return got, err
}

// exchange gửi một yêu cầu đúng một lần, và chưa kiểm tra loại nội dung khi thành công. Lỗi luôn là *Problem; lỗi của server thì kèm cả reply để chuyển nguyên vẹn.
func (b *Bridge) exchange(ctx context.Context, r request) (reply, error) {
	target := r.address + r.path
	if r.query != "" {
		target += "?" + r.query
	}
	// io.NopCloser che kiểu của Reader để net/http không có GetBody. Có GetBody, hoặc không có thân, thì net/http tự gửi
	// lại yêu cầu mang Idempotency-Key khi kết nối cũ bị đứt, mà việc ghi thì không được tự gửi lại.
	var body io.Reader
	if r.method != http.MethodGet {
		body = io.NopCloser(bytes.NewReader(r.body))
	}
	req, err := http.NewRequestWithContext(ctx, r.method, target, body)
	if err != nil {
		return reply{}, errUnreadable
	}
	if body != nil {
		req.ContentLength = int64(len(r.body))
	}
	if r.header != nil {
		req.Header = r.header
	}
	if r.token != "" {
		req.Header.Set("Authorization", "Bearer "+r.token)
	}
	web := *b.http
	if r.timeout > 0 {
		web.Timeout = r.timeout
	}
	resp, err := web.Do(req)
	if err != nil {
		return reply{}, errOffline
	}
	defer func() { _ = resp.Body.Close() }()
	content, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize+1))
	if err != nil {
		return reply{}, errOffline
	}
	got := reply{resp.StatusCode, resp.Header.Get("Content-Type"), content}
	switch {
	case len(content) > maxResponseSize, r.token != "" && bytes.Contains(content, []byte(r.token)):
		return reply{}, errUnreadable
	case resp.StatusCode == http.StatusNoContent:
		return reply{status: resp.StatusCode}, nil
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return got, nil
	}
	var e client.Error
	if resp.StatusCode < 400 || json.Unmarshal(content, &e) != nil || e.Code == "" || e.Message == "" {
		return reply{}, errUnreadable
	}
	return got, &Problem{string(e.Code), e.Message}
}
