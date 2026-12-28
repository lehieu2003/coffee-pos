//go:build window

package window

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"testing"
)

// serveImages nhận ảnh món và trả lời bằng mã băm của đúng những gì đã nhận.
func serveImages(mux *http.ServeMux) {
	mux.HandleFunc("PUT /v1/products/{id}/image", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		sum := sha256.Sum256(body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"size": len(body), "type": r.Header.Get("Content-Type"), "sum": hex.EncodeToString(sum[:]),
		})
	})
	mux.HandleFunc("GET /v1/product-images/{id}", func(w http.ResponseWriter, _ *http.Request) {
		var b bytes.Buffer
		_ = jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 40, 30)), nil)
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(b.Bytes())
	})
}

// Webview thật phải chuyển nguyên file nhị phân gần 10 MB đến Go, và hiện được ảnh nhận về mà không vi phạm CSP.
func TestImagesThroughWindow(t *testing.T) {
	w := open(t)
	got := eval(t, w, `const bytes = new Uint8Array(10 * 1024 * 1024);
		for (let i = 0; i < bytes.length; i++) bytes[i] = (i * 31 + (i >> 8)) % 256;
		const digest = new Uint8Array(await crypto.subtle.digest("SHA-256", bytes)).toHex?.() ??
			[...new Uint8Array(await crypto.subtle.digest("SHA-256", bytes))].map((b) => b.toString(16).padStart(2, "0")).join("");
		const request = new Request("http://pos.localhost/v1/products/a/image", {method: "PUT", headers: {"Content-Type": "image/jpeg"}, body: new File([bytes], "a.jpg")});
		const headers = new Headers(request.headers); headers.set("X-Pos-Visit", `+visit+`);
		const r = await fetch("`+origin()+`/v1/products/a/image?version=1", {method: "PUT", headers, body: await request.arrayBuffer()});
		const seen = await r.json();
		return [seen.size, seen.type, seen.sum === digest]`)
	if got != `[10485760,"image/jpeg",true]` {
		t.Errorf("server nhận %s", got)
	}
	got = eval(t, w, `const r = await fetch("`+origin()+`/v1/product-images/0198c0de-0000-7000-8000-0000000000aa", {headers: {"X-Pos-Visit": `+visit+`}});
		const img = new Image(); img.src = URL.createObjectURL(new Blob([await r.arrayBuffer()], {type: r.headers.get("Content-Type")}));
		await img.decode();
		return [r.status, r.headers.get("Content-Type"), img.naturalWidth, window.violations.length]`)
	if got != `[200,"image/jpeg",40,0]` {
		t.Errorf("trang nhận %s", got)
	}
}
