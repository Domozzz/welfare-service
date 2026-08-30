package httpapi

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func multipartDocRequest(t *testing.T, fieldName, filename, contentType string, content []byte, docType string) (*http.Request, string) {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	_ = writer.WriteField("documentType", docType)
	part, err := writer.CreatePart(map[string][]string{
		"Content-Disposition": {`form-data; name="` + fieldName + `"; filename="` + filename + `"`},
		"Content-Type":        {contentType},
	})
	if err != nil {
		t.Fatalf("create part: %v", err)
	}
	_, _ = part.Write(content)
	_ = writer.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/applications/me/documents", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req, writer.FormDataContentType()
}

func TestUploadDocument_RejectsDisallowedMimeType(t *testing.T) {
	r, fakeMail, _ := newTestRouter(t)
	cookie := loginAsNewUser(t, r, fakeMail, "doc-badtype@example.com")

	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/applications", strings.NewReader(validFormJSON()))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.AddCookie(cookie)
	r.ServeHTTP(httptest.NewRecorder(), createReq)

	req, _ := multipartDocRequest(t, "file", "id.gif", "image/gif", []byte("fakeimg"), "ID_CARD_COPY")
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 422 {
		t.Fatalf("status = %d, want 422; body=%s", w.Code, w.Body.String())
	}
}

func TestUploadDocument_AcceptsPDFAndPersistsMetadata(t *testing.T) {
	r, fakeMail, db := newTestRouter(t)
	cookie := loginAsNewUser(t, r, fakeMail, "doc-goodtype@example.com")

	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/applications", strings.NewReader(validFormJSON()))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.AddCookie(cookie)
	r.ServeHTTP(httptest.NewRecorder(), createReq)

	req, _ := multipartDocRequest(t, "file", "id.pdf", "application/pdf", []byte("%PDF-1.4 fake"), "ID_CARD_COPY")
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}

	var count int
	_ = db.WithContext(req.Context()).Raw(`select count(*) from app_private.documents`).Row().Scan(&count)
	if count == 0 {
		t.Fatal("expected a document row to be persisted")
	}
}

// Regression guard: the upload route's LimitBodyN(11<<20) must actually take
// effect. Before the fix a global 1 MiB LimitBody truncated this body.
func TestUploadDocument_AcceptsBodyOverOneMiB(t *testing.T) {
	r, fakeMail, _ := newTestRouter(t)
	cookie := loginAsNewUser(t, r, fakeMail, "doc-bigbody@example.com")

	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/applications", strings.NewReader(validFormJSON()))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.AddCookie(cookie)
	r.ServeHTTP(httptest.NewRecorder(), createReq)

	content := bytes.Repeat([]byte("a"), 3<<20) // 3 MiB: over the 1 MiB JSON cap, under 10 MiB
	req, _ := multipartDocRequest(t, "file", "id.pdf", "application/pdf", content, "ID_CARD_COPY")
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("status = %d, want 200 for a 3 MiB upload; body=%s", w.Code, w.Body.String())
	}
}
