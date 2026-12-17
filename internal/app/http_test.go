package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"goempty/internal/entity"
	"goempty/internal/repo/cache"
	"goempty/internal/repo/db"
	"goempty/internal/service"
	"goempty/pkg/httpserver"
	"goempty/pkg/ratelimit"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// Intercept Redis scripts so HTTP tests exercise the real factory without a server.
type scriptResult func(key string) int64

func (scriptResult) DialHook(next redis.DialHook) redis.DialHook { return next }
func (scriptResult) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}
func (result scriptResult) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		if cmd.Name() != "evalsha" && cmd.Name() != "eval" {
			return errors.New("unexpected Redis command: " + cmd.Name())
		}
		cmd.(*redis.Cmd).SetVal(result(cmd.Args()[3].(string)))
		return nil
	}
}

var testLimiterFactory *ratelimit.Factory

func TestMain(m *testing.M) {
	client := redis.NewClient(&redis.Options{})
	defer client.Close()
	client.AddHook(scriptResult(func(string) int64 { return 1 }))
	factory, err := ratelimit.NewFactory(client)
	if err != nil {
		panic(err)
	}
	testLimiterFactory = factory
	m.Run()
}

func newTestHTTPHandler(t *testing.T, helloService *service.HelloService) *gin.Engine {
	t.Helper()
	return newHTTPHandler(&httpDependencies{HelloService: helloService, LimiterFactory: testLimiterFactory})
}

func TestHTTPServerRateLimitAssembly(t *testing.T) {
	_, err := newHTTPServer(httpserver.Config{Addr: "127.0.0.1:0"}, &httpDependencies{
		HelloService:   newTestHelloService(helloRepoStub{message: "hello"}),
		LimiterFactory: testLimiterFactory,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestHTTPHelloRateLimit(t *testing.T) {
	client := redis.NewClient(&redis.Options{})
	t.Cleanup(func() { client.Close() })
	var key string
	client.AddHook(scriptResult(func(k string) int64 {
		key = k
		return 0
	}))
	factory, err := ratelimit.NewFactory(client)
	if err != nil {
		t.Fatal(err)
	}
	handler := newHTTPHandler(&httpDependencies{LimiterFactory: factory})
	req := httptest.NewRequest(http.MethodGet, "/goempty/v1/hello", nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if !strings.HasSuffix(key, ":ratelimit:v1:token_bucket:hello:ip:192.0.2.1") {
		t.Fatalf("key = %q", key)
	}
	var body struct{ Code int }
	if rec.Code != http.StatusBadRequest || json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.Code != 100007 || rec.Header().Get("X-Request-ID") == "" {
		t.Fatalf("response = %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
}

type helloRepoStub struct {
	message string
}

func (r helloRepoStub) Hello() string {
	return r.message
}

func (r helloRepoStub) GetGreeting(context.Context, int64) (*entity.Greeting, error) {
	panic("unexpected greeting lookup")
}

func (r helloRepoStub) GetGreetings(context.Context, []int64) (map[int64]*entity.Greeting, error) {
	panic("unexpected batch greeting lookup")
}

func TestHTTPHelloRoute(t *testing.T) {
	// A distinct greeting verifies that the response comes through the injected repository.
	handler := newTestHTTPHandler(t, newTestHelloService(helloRepoStub{message: "from repository"}))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/goempty/v1/hello", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if got := response.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
	var body struct {
		Code int `json:"code"`
		Data struct {
			Message string `json:"message"`
		} `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 0 || body.Data.Message != "from repository" {
		t.Fatalf("body = %+v, want code 0 and greeting from repository", body)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &fields); err != nil {
		t.Fatal(err)
	}
	if string(fields["code"]) != "0" {
		t.Fatalf("code must be present as JSON number 0: %s", response.Body.String())
	}

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
	if response.Code != http.StatusBadRequest {
		t.Errorf("GET / status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

type helloMessagePublisherStub struct {
	messages []entity.HelloGreetingMessage
	err      error
}

func (p *helloMessagePublisherStub) PublishGreeting(_ context.Context, message entity.HelloGreetingMessage) error {
	p.messages = append(p.messages, message)
	return p.err
}

func TestHTTPHelloMessageRoute(t *testing.T) {
	publisher := &helloMessagePublisherStub{}
	handler := newTestHTTPHandler(t, service.NewHelloService(helloRepoStub{message: "repo greeting"}, unexpectedHelloPublisher{}, publisher, nil, nil, nil))
	post := func(body string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/goempty/v1/hello/message", strings.NewReader(body)))
		return recorder
	}

	response := post(`{"message":"from request"}`)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	var body struct {
		Code int `json:"code"`
		Data struct {
			Message string `json:"message"`
		} `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 0 || body.Data.Message != "from request" {
		t.Fatalf("body = %s", response.Body.String())
	}
	if len(publisher.messages) != 1 || publisher.messages[0].Message != "from request" {
		t.Fatalf("published messages = %#v", publisher.messages)
	}

	for _, invalid := range []string{`{}`, `{"message":""}`, `not json`} {
		response := post(invalid)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("status for %q = %d, want %d", invalid, response.Code, http.StatusBadRequest)
		}
		var body struct {
			Code int `json:"code"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Code != entity.ErrInvalidArgument.Code {
			t.Fatalf("code for %q = %d, want %d", invalid, body.Code, entity.ErrInvalidArgument.Code)
		}
	}
	if len(publisher.messages) != 1 {
		t.Fatalf("invalid requests published %#v", publisher.messages)
	}

	publisher.err = errors.New("kafka unavailable")
	response = post(`{"message":"fails"}`)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("publish failure status = %d, want %d", response.Code, http.StatusBadRequest)
	}
	var failure struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &failure); err != nil {
		t.Fatal(err)
	}
	if failure.Code != -1 {
		t.Fatalf("publish failure code = %d, want -1", failure.Code)
	}
}

func TestHTTPFrameworkErrors(t *testing.T) {
	handler := newTestHTTPHandler(t, newTestHelloService(helloRepoStub{message: "hello"}))
	handler.GET("/panic", func(c *gin.Context) { panic("private panic detail") })
	handler.GET("/written-panic", func(c *gin.Context) {
		c.String(http.StatusOK, "already sent")
		panic("private panic detail")
	})
	for _, tc := range []struct {
		method string
		path   string
		status int
		code   int
	}{
		{http.MethodGet, "/missing", http.StatusBadRequest, 100004},
		{http.MethodPost, "/goempty/v1/hello", http.StatusBadRequest, 100001},
		{http.MethodGet, "/panic", http.StatusBadRequest, -1},
	} {
		t.Run(tc.path, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(tc.method, tc.path, nil))
			var body struct {
				Code    int             `json:"code"`
				Message string          `json:"message"`
				Data    json.RawMessage `json:"data"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if recorder.Code != tc.status || body.Code != tc.code || string(body.Data) != "null" {
				t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
			}
			if tc.path == "/panic" && body.Message != "未知错误" {
				t.Fatalf("private panic exposed: %s", recorder.Body.String())
			}
			if tc.method == http.MethodPost && recorder.Header().Get("Allow") != http.MethodGet {
				t.Fatalf("Allow = %q, want GET", recorder.Header().Get("Allow"))
			}
		})
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/goempty/v1/hello", nil))
	if recorder.Code != http.StatusOK {
		t.Errorf("GET /goempty/v1/hello after panic: status = %d, want %d", recorder.Code, http.StatusOK)
	}
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/written-panic", nil))
	if recorder.Code != http.StatusOK || recorder.Body.String() != "already sent" {
		t.Fatalf("response corrupted after panic: %d %s", recorder.Code, recorder.Body.String())
	}
}

func TestHTTPRequestID(t *testing.T) {
	handler := newTestHTTPHandler(t, newTestHelloService(helloRepoStub{message: "hello"}))
	handler.GET("/panic-id", func(c *gin.Context) { panic("test request ID") })
	for _, tc := range []struct {
		method string
		path   string
		status int
	}{
		{http.MethodGet, "/goempty/v1/hello", http.StatusOK},
		{http.MethodGet, "/missing", http.StatusBadRequest},
		{http.MethodPost, "/goempty/v1/hello", http.StatusBadRequest},
		{http.MethodGet, "/panic-id", http.StatusBadRequest},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			request := httptest.NewRequest(tc.method, tc.path, nil)
			request.Header.Set("X-Request-ID", "app-request-1")
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != tc.status || recorder.Header().Get("X-Request-ID") != "app-request-1" {
				t.Fatalf("status = %d, X-Request-ID = %q", recorder.Code, recorder.Header().Get("X-Request-ID"))
			}
		})
	}
}

type missHelloCache struct{}

func (missHelloCache) GetKey(id int64) string { return "greeting:" + strconv.FormatInt(id, 10) }

func (missHelloCache) Get(context.Context, int64) (*entity.Greeting, bool, error) {
	return nil, false, nil
}
func (missHelloCache) Set(context.Context, int64, *entity.Greeting) error { return nil }
func (missHelloCache) Delete(context.Context, int64) error                { panic("unexpected deletion") }

func TestHTTPGreetingCache(t *testing.T) {
	handler := newTestHTTPHandler(t, service.NewHelloService(db.NewHelloRepo(), nil, nil, cache.NewAside(missHelloCache{}), nil, nil))
	for _, tc := range []struct {
		id           string
		status, code int
	}{
		{"1", 200, 0}, {"2", 400, 100004}, {"0", 400, 100001}, {"-1", 400, 100001}, {"abc", 400, 100001},
	} {
		t.Run(tc.id, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/goempty/v1/hello/cache/"+tc.id, nil))
			var body struct {
				Code int
				Data *entity.Greeting
			}
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.status || body.Code != tc.code {
				t.Fatalf("status %d: %s", w.Code, w.Body)
			}
			if tc.code == 0 && (body.Data == nil || *body.Data != (entity.Greeting{ID: 1, Message: "hello"})) {
				t.Fatalf("unexpected greeting: %s", w.Body)
			}
		})
	}
}
