package web

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/pb33f/libopenapi"
	validator "github.com/pb33f/libopenapi-validator"
)

// contractValidator dan promises dibuat sekali dari openapi.yaml yang
// sama dengan yang disajikan server di /api/v1/openapi.yaml.
var contractValidator, promises = func() (validator.Validator,
	[]promise) {
	spec, err := assets.ReadFile("openapi.yaml")
	if err != nil {
		panic(err)
	}
	doc, err := libopenapi.NewDocument(spec)
	if err != nil {
		panic(err)
	}
	v, errs := validator.NewValidator(doc)
	if len(errs) > 0 {
		panic(errs[0])
	}
	model, err := doc.BuildV3Model()
	if err != nil {
		panic(err)
	}
	var list []promise
	for path, item := range model.Model.Paths.PathItems.FromOldest() {
		for method, op := range item.GetOperations().FromOldest() {
			for code := range op.Responses.Codes.FromOldest() {
				status, _ := strconv.Atoi(code)
				list = append(list,
					promise{strings.ToUpper(method), path, status})
			}
		}
	}
	return v, list
}()

// checkContract membungkus handler sehingga SETIAP request yang
// dikirim test di paket ini diperiksa terhadap kontrak:
//   - semua respons /api/v1 harus sesuai kontrak, termasuk kesalahan;
//   - request yang diterima server (2xx) harus sah menurut kontrak.
//
// Request yang sengaja salah boleh melanggar kontrak, tetapi server
// harus menolaknya dengan respons yang sesuai kontrak.
func checkContract(t *testing.T, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)

		if strings.HasPrefix(r.URL.Path, "/api/v1/") &&
			r.URL.Path != "/api/v1/openapi.yaml" && r.Method != "OPTIONS" &&
			!strings.HasPrefix(r.URL.Path, "/api/v1/tidak-ada") {
			req := r.Clone(r.Context())
			req.Body = io.NopCloser(bytes.NewReader(body))
			res := rec.Result()
			ok, errs := contractValidator.ValidateHttpResponse(req, res)
			record(r, rec.Code)
			if !ok {
				t.Errorf("respons %s %s %d melanggar kontrak: %s",
					r.Method, r.URL, rec.Code, describe(errs))
			}
			if rec.Code < 300 {
				req.Body = io.NopCloser(bytes.NewReader(body))
				if ok, errs := contractValidator.ValidateHttpRequest(
					req); !ok {
					t.Errorf("request %s %s diterima padahal melanggar "+
						"kontrak: %s", r.Method, r.URL, describe(errs))
				}
			}
		}
		for k, v := range rec.Header() {
			w.Header()[k] = v
		}
		w.WriteHeader(rec.Code)
		w.Write(rec.Body.Bytes())
	})
}

func describe[E interface{ Error() string }](errs []E) string {
	var b strings.Builder
	for _, e := range errs {
		b.WriteString("\n    " + e.Error())
	}
	return b.String()
}
