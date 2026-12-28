package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/auth"
	"github.com/lehieu2003/coffee-pos/server/internal/settings"
)

// nameFields là tên hiện cho người dùng, được chuẩn hóa bằng cleanName.
var nameFields = map[string]bool{"name": true, "display_name": true, "shop_name": true}

// invisible là các ký tự rỗng thường dính theo khi chép chữ. Bỏ chúng để hai tên trông giống nhau là trùng nhau.
// Không bỏ U+200D và U+FE0F vì emoji ghép cần chúng.
var invisible = strings.NewReplacer("\u200b", "", "\u2060", "", "\ufeff", "")

// cleanName đưa tên về dạng để lưu: bỏ ký tự rỗng, Unicode NFC và cắt khoảng trắng hai đầu. ok là false khi tên có ký tự
// điều khiển, xuống dòng, ký tự đổi hướng chữ, hoặc không có gì nhìn thấy được. Tên rỗng để schema báo lỗi.
func cleanName(name string) (cleaned string, ok bool) {
	// Bỏ ký tự rỗng trước NFC, vì chúng có thể nằm giữa chữ và dấu.
	name = strings.TrimSpace(norm.NFC.String(invisible.Replace(name)))
	for _, r := range name {
		if unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp) ||
			r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			return "", false
		}
	}
	return name, name == "" || hasVisible(name)
}

// hasVisible cho biết text có ký tự nào nhìn thấy được không.
func hasVisible(text string) bool {
	return strings.ContainsFunc(text, func(r rune) bool {
		// U+2800 là ô chữ nổi trống; các ký tự đệm như U+3164 được Unicode xếp là chữ nhưng không hiện gì.
		return unicode.In(r, unicode.L, unicode.N, unicode.P, unicode.S) &&
			!unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r) && r != 0x2800
	})
}

// textFields là chữ tự do, được chuẩn hóa bằng cleanText. true là được xuống dòng.
var textFields = map[string]bool{"address": false, "receipt_footer": true, "note": true, "reason": true}

// cleanText đưa chữ về dạng để lưu: bỏ ký tự rỗng, Unicode NFC, xuống dòng là \n và cắt khoảng trắng hai đầu. Chữ không có gì
// nhìn thấy được thành rỗng, để schema báo lỗi nếu trường đó bắt buộc. ok là false khi còn ký tự điều khiển, ký tự đổi hướng
// chữ, hoặc xuống dòng mà multiline là false.
func cleanText(text string, multiline bool) (cleaned string, ok bool) {
	text = strings.ReplaceAll(norm.NFC.String(invisible.Replace(text)), "\r\n", "\n")
	text = strings.TrimSpace(text)
	if strings.ContainsFunc(text, func(r rune) bool {
		return (r != '\n' || !multiline) && (unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp, unicode.Bidi_Control))
	}) {
		return "", false
	}
	if !hasVisible(text) {
		return "", true
	}
	return text, true
}

// readBody đọc hết body. tooLarge là thông báo khi body vượt giới hạn mà router đã đặt.
func readBody(body io.Reader, tooLarge, field string) ([]byte, error) {
	data, err := io.ReadAll(body)
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		return nil, APIError{
			Status: http.StatusRequestEntityTooLarge, Code: apierr.CodePayloadTooLarge, Message: tooLarge, Field: field,
		}
	}
	if err != nil {
		return nil, invalidRequest("Không đọc được nội dung gửi lên", field)
	}
	return data, nil
}

// validateBody kiểm tra body theo schema của hợp đồng rồi thay bằng bản đã chuẩn hóa: tên đã qua cleanName, chữ tự do
// đã qua cleanText, mật khẩu ở dạng NFC và không còn trường lạ. Phải bỏ trường lạ, vì encoding/json không phân biệt hoa thường: "Name" sẽ ghi đè "name"
// mà không được kiểm tra.
func validateBody(r *http.Request, schema *openapi3.Schema) error {
	data, err := readBody(r.Body, "Nội dung gửi lên quá lớn", "")
	if err != nil {
		return err
	}
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		return invalidRequest("Nội dung gửi lên phải là JSON", "")
	}

	var value any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return invalidRequest("Nội dung gửi lên không phải JSON hợp lệ", "")
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return invalidRequest("Nội dung gửi lên không phải JSON hợp lệ", "")
	}

	value, err = normalize(schema, value, nil)
	if err != nil {
		return err
	}
	err = schema.VisitJSON(value, openapi3.VisitAsRequest(), openapi3.DisableSchemaErrorDetails(),
		openapi3.WithStringFormatValidator("uuid", openapi3.NewCallbackValidator(validateUUID)))
	if err != nil {
		var schemaErr *openapi3.SchemaError
		if errors.As(err, &schemaErr) {
			field, message := fieldName(schemaErr.JSONPointer()), schemaMessage(schemaErr.SchemaField)
			if field == "public_url" && schemaErr.SchemaField == "pattern" {
				message = settings.PublicURLMessage
			}
			return invalidRequest(message, field)
		}
		return invalidRequest("Yêu cầu không hợp lệ", "")
	}

	data, err = json.Marshal(value)
	if err != nil {
		return err
	}
	r.Body = io.NopCloser(bytes.NewReader(data))
	r.ContentLength = int64(len(data))
	return nil
}

// normalize sửa value theo schema, và bắt những lỗi mà việc kiểm tra theo schema bỏ sót:
// U+0000, thứ PostgreSQL không lưu được, và số nguyên không vừa int64.
func normalize(schema *openapi3.Schema, value any, path []string) (any, error) {
	switch v := value.(type) {
	case map[string]any:
		// Duyệt theo thứ tự cố định để luôn báo cùng một lỗi.
		for _, key := range slices.Sorted(maps.Keys(v)) {
			property := schema.Properties[key]
			if property == nil {
				delete(v, key)
				continue
			}
			child, err := normalize(property.Value, v[key], append(path, key))
			if err != nil {
				return nil, err
			}
			if text, ok := child.(string); ok {
				multiline, isText := textFields[key]
				switch {
				case isText:
					if child, ok = cleanText(text, multiline); !ok {
						message := "Không được có xuống dòng, tab hay ký tự điều khiển"
						if multiline {
							message = "Không được có tab hay ký tự điều khiển"
						}
						return nil, invalidRequest(message, fieldName(append(path, key)))
					}
				case nameFields[key]:
					if child, ok = cleanName(text); !ok {
						return nil, invalidRequest("Tên có ký tự không dùng được hoặc không có chữ nào", fieldName(append(path, key)))
					}
				case key == "username":
					child = strings.TrimSpace(text)
				}
			}
			v[key] = child
		}
	case []any:
		if schema.Items == nil {
			break
		}
		for i := range v {
			child, err := normalize(schema.Items.Value, v[i], append(path, strconv.Itoa(i)))
			if err != nil {
				return nil, err
			}
			v[i] = child
		}
	case string:
		if strings.ContainsRune(v, 0) {
			return nil, invalidRequest("Có ký tự không hợp lệ", fieldName(path))
		}
		if schema.Format == "password" {
			value = auth.NormalizePassword(v)
		}
	case json.Number:
		if schema.Type.Is(openapi3.TypeInteger) {
			if _, err := strconv.ParseInt(v.String(), 10, 64); err != nil {
				return nil, invalidRequest("Phải là số nguyên trong khoảng cho phép", fieldName(path))
			}
		}
	}
	return value, nil
}

func validateUUID(s string) error {
	// uuid.Parse còn nhận dạng urn:uuid:, có ngoặc và không có gạch.
	if len(s) != 36 {
		return errors.New("sai độ dài")
	}
	_, err := uuid.Parse(s)
	return err
}

// fieldName đổi [variants 0 price] thành variants[0].price. Hợp đồng không có thuộc tính nào tên là số.
func fieldName(path []string) string {
	var b strings.Builder
	for _, part := range path {
		if _, err := strconv.Atoi(part); err == nil {
			b.WriteString("[" + part + "]")
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('.')
		}
		b.WriteString(part)
	}
	return b.String()
}

// schemaMessage nhận từ khóa của schema bị vi phạm. Không đưa giá trị vào thông báo vì nó có thể là mật khẩu.
func schemaMessage(keyword string) string {
	switch keyword {
	case "required":
		return "Thiếu thông tin bắt buộc"
	case "minLength":
		return "Nội dung quá ngắn hoặc để trống"
	case "maxLength":
		return "Nội dung quá dài"
	case "minimum":
		return "Số quá nhỏ"
	case "maximum":
		return "Số quá lớn"
	case "minItems", "minProperties":
		return "Cần ít nhất một mục"
	case "maxItems":
		return "Có quá nhiều mục"
	case "uniqueItems":
		return "Có mục bị trùng"
	case "pattern":
		return "Có ký tự không được phép"
	case "enum":
		return "Giá trị không nằm trong danh sách cho phép"
	default:
		return "Dữ liệu không đúng dạng"
	}
}
