package gojafetch

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math/rand/v2"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dop251/goja"
)

// RequestHook runs right before each HTTP request attempt is dispatched.
// Returning a non-nil error aborts the request and rejects the JS Promise.
type RequestHook func(req *http.Request) error

// ResponseHook runs immediately after receiving an HTTP response (before reading the body).
// Returning a non-nil error aborts reading and rejects the JS Promise.
type ResponseHook func(resp *http.Response) error

// RetryConfig controls automatic retries for transient network errors or retryable HTTP status codgoja.
type RetryConfig struct {
	MaxRetries     int           // Number of retry attempts after the initial request
	InitialBackoff time.Duration // Initial delay before the first retry
	MaxBackoff     time.Duration // Upper bound on backoff delay
	RetryStatuses  map[int]bool  // HTTP status codes that trigger a retry
}

// Client provides synchronous Promise-based fetch, streaming ReadableStream, parseSSE,
// TextEncoder/TextDecoder, Blob, File, FormData, URLSearchParams, and AbortController
// for goja.Runtime instances without requiring an external event loop.
type Client struct {
	HTTPClient        *http.Client
	DefaultHeaders    map[string]string
	BaseURL           *url.URL
	AllowedHosts      map[string]struct{}
	MaxResponseBytes  int64
	MaxAllowedRetries int
	Retry             *RetryConfig
	RequestHooks      []RequestHook
	ResponseHooks     []ResponseHook
	UploadRootDir     string
}

// Option configures a Client instance.
type Option func(*Client)

// WithHTTPClient sets a custom *http.Client.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.HTTPClient = hc
		}
	}
}

// WithTimeout sets the request timeout on the underlying HTTP client.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		c.HTTPClient.Timeout = d
	}
}

// WithDefaultHeader adds a default header sent with every request unless overridden.
func WithDefaultHeader(key, value string) Option {
	return func(c *Client) {
		c.DefaultHeaders[key] = value
	}
}

// WithBaseURL configures a base URL so relative paths like fetch("/v1/users") resolve automatically.
func WithBaseURL(rawURL string) Option {
	return func(c *Client) {
		if parsed, err := url.Parse(rawURL); err == nil {
			c.BaseURL = parsed
		}
	}
}

// WithAllowedHosts restricts requests (and HTTP redirects) to an explicit list of hostnamgoja.
func WithAllowedHosts(hosts ...string) Option {
	return func(c *Client) {
		if c.AllowedHosts == nil {
			c.AllowedHosts = make(map[string]struct{})
		}
		for _, h := range hosts {
			c.AllowedHosts[strings.ToLower(strings.TrimSpace(h))] = struct{}{}
		}
	}
}

// WithMaxResponseBytes caps the maximum response body size in bytes (<= 0 means unlimited).
func WithMaxResponseBytes(maxBytes int64) Option {
	return func(c *Client) {
		c.MaxResponseBytes = maxBytes
	}
}

// WithRetry enables default automatic retries with exponential backoff and jitter.
func WithRetry(maxRetries int, initialBackoff, maxBackoff time.Duration) Option {
	return func(c *Client) {
		if maxRetries <= 0 {
			return
		}
		if initialBackoff <= 0 {
			initialBackoff = 200 * time.Millisecond
		}
		if maxBackoff <= 0 {
			maxBackoff = 5 * time.Second
		}
		c.Retry = &RetryConfig{
			MaxRetries:     maxRetries,
			InitialBackoff: initialBackoff,
			MaxBackoff:     maxBackoff,
			RetryStatuses:  defaultRetryStatuses(),
		}
	}
}

// WithMaxAllowedRetries sets the upper limit on retries a JS caller can request via { retries: N }.
func WithMaxAllowedRetries(max int) Option {
	return func(c *Client) {
		if max >= 0 {
			c.MaxAllowedRetries = max
		}
	}
}

// WithRequestHook registers a Go callback invoked before each outgoing HTTP request attempt.
func WithRequestHook(hook RequestHook) Option {
	return func(c *Client) {
		if hook != nil {
			c.RequestHooks = append(c.RequestHooks, hook)
		}
	}
}

// WithResponseHook registers a Go callback invoked after each HTTP response arrivgoja.
func WithResponseHook(hook ResponseHook) Option {
	return func(c *Client) {
		if hook != nil {
			c.ResponseHooks = append(c.ResponseHooks, hook)
		}
	}
}

// WithUploadRootDir enables FormData.appendFile(field, relPath, [contentType])
// restricted safely to files inside rootDir (prevents path traversal).
func WithUploadRootDir(rootDir string) Option {
	return func(c *Client) {
		c.UploadRootDir = rootDir
	}
}

func defaultRetryStatuses() map[int]bool {
	return map[int]bool{
		http.StatusRequestTimeout:      true, // 408
		http.StatusTooManyRequests:     true, // 429
		http.StatusInternalServerError: true, // 500
		http.StatusBadGateway:          true, // 502
		http.StatusServiceUnavailable:  true, // 503
		http.StatusGatewayTimeout:      true, // 504
	}
}

// New creates a new reusable Client with sensible defaults (15s timeout, 10MB max response, max 10 JS retries).
func New(opts ...Option) *Client {
	c := &Client{
		HTTPClient:        &http.Client{Timeout: 15 * time.Second},
		DefaultHeaders:    make(map[string]string),
		MaxResponseBytes:  10 << 20, // 10 MiB default
		MaxAllowedRetries: 10,
	}
	for _, opt := range opts {
		opt(c)
	}

	if len(c.AllowedHosts) > 0 && c.HTTPClient.CheckRedirect == nil {
		c.HTTPClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("stopped after 10 redirects")
			}
			return c.validateURL(req.URL)
		}
	}

	return c
}

// Enable registers all Web APIs, fetch, and parseSSE onto the provided es VM.
func (c *Client) Enable(vm *goja.Runtime) error {
	if err := c.registerTextEncoding(vm); err != nil {
		return err
	}
	if err := c.registerAbortController(vm); err != nil {
		return err
	}
	if err := c.registerURLSearchParams(vm); err != nil {
		return err
	}
	if err := c.registerBlobAndFile(vm); err != nil {
		return err
	}
	if err := c.registerFormData(vm); err != nil {
		return err
	}
	if err := c.registerFetch(vm); err != nil {
		return err
	}
	return c.registerSSEHelper(vm)
}

// --- URL Resolution & Validation ---

func (c *Client) resolveAndValidate(rawURL string) (string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("invalid URL %q: %w", rawURL, err)
	}
	if c.BaseURL != nil {
		parsed = c.BaseURL.ResolveReference(parsed)
	}
	if err := c.validateURL(parsed); err != nil {
		return "", err
	}
	return parsed.String(), nil
}

func (c *Client) validateURL(u *url.URL) error {
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("disallowed URL scheme %q: only http and https are permitted", u.Scheme)
	}
	if len(c.AllowedHosts) > 0 {
		host := strings.ToLower(u.Host)
		hostname := strings.ToLower(u.Hostname())
		_, hostAllowed := c.AllowedHosts[host]
		_, hostnameAllowed := c.AllowedHosts[hostname]
		if !hostAllowed && !hostnameAllowed {
			return fmt.Errorf("request to host %q is blocked by allowlist", u.Host)
		}
	}
	return nil
}

func (c *Client) readResponseBody(body io.Reader) ([]byte, error) {
	if c.MaxResponseBytes <= 0 {
		return io.ReadAll(body)
	}
	limited := io.LimitReader(body, c.MaxResponseBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > c.MaxResponseBytes {
		return nil, fmt.Errorf("response body exceeded maximum allowed size of %d bytes", c.MaxResponseBytes)
	}
	return data, nil
}

// --- TextEncoder & TextDecoder ---

func (c *Client) registerTextEncoding(vm *goja.Runtime) error {
	if err := vm.Set("TextEncoder", func(call goja.ConstructorCall) *goja.Object {
		obj := call.This
		obj.Set("encoding", "utf-8")

		obj.Set("encode", func(fc goja.FunctionCall) goja.Value {
			var input string
			if len(fc.Arguments) > 0 && !goja.IsUndefined(fc.Argument(0)) {
				input = fc.Argument(0).String()
			}
			raw := []byte(input)
			ab := vm.NewArrayBuffer(raw)
			uint8Ctor, _ := goja.AssertConstructor(vm.Get("Uint8Array"))
			arr, err := uint8Ctor(nil, vm.ToValue(ab))
			if err != nil {
				panic(err)
			}
			return arr
		})

		obj.Set("encodeInto", func(fc goja.FunctionCall) goja.Value {
			if len(fc.Arguments) < 2 {
				panic(vm.NewTypeError("TextEncoder.encodeInto requires 2 arguments"))
			}
			src := fc.Argument(0).String()
			dstObj, ok := fc.Argument(1).(*goja.Object)
			if !ok {
				panic(vm.NewTypeError("destination must be a Uint8Array"))
			}
			bufVal := dstObj.Get("buffer")
			if bufVal == nil || goja.IsUndefined(bufVal) {
				panic(vm.NewTypeError("destination must be a Uint8Array"))
			}
			ab, ok := bufVal.Export().(goja.ArrayBuffer)
			if !ok {
				panic(vm.NewTypeError("destination must be a Uint8Array"))
			}

			offset := int(dstObj.Get("byteOffset").ToInteger())
			length := int(dstObj.Get("byteLength").ToInteger())
			dst := ab.Bytes()[offset : offset+length]

			readUTF16Units := 0
			writtenBytes := 0
			for _, r := range src {
				rLen := utf8.RuneLen(r)
				if rLen < 0 {
					rLen = 3
				}
				if writtenBytes+rLen > len(dst) {
					break
				}
				writtenBytes += utf8.EncodeRune(dst[writtenBytes:], r)
				if r > 0xFFFF {
					readUTF16Units += 2
				} else {
					readUTF16Units++
				}
			}

			res := vm.NewObject()
			res.Set("read", readUTF16Units)
			res.Set("written", writtenBytes)
			return res
		})

		return nil
	}); err != nil {
		return err
	}

	return vm.Set("TextDecoder", func(call goja.ConstructorCall) *goja.Object {
		label := "utf-8"
		if len(call.Arguments) > 0 && !goja.IsUndefined(call.Argument(0)) && !goja.IsNull(call.Argument(0)) {
			label = strings.ToLower(strings.TrimSpace(call.Argument(0).String()))
		}
		if label != "utf-8" && label != "utf8" && label != "unicode-1-1-utf-8" {
			panic(fmt.Errorf("The encoding label provided (%q) is invalid or unsupported.", label))
		}

		fatal := false
		ignoreBOM := false
		if len(call.Arguments) > 1 && !goja.IsUndefined(call.Argument(1)) && !goja.IsNull(call.Argument(1)) {
			opts := call.Argument(1).ToObject(vm)
			if f := opts.Get("fatal"); f != nil && !goja.IsUndefined(f) {
				fatal = f.ToBoolean()
			}
			if b := opts.Get("ignoreBOM"); b != nil && !goja.IsUndefined(b) {
				ignoreBOM = b.ToBoolean()
			}
		}
		var pending []byte
		bomChecked := false
		obj := call.This
		obj.Set("encoding", "utf-8")
		obj.Set("fatal", fatal)
		obj.Set("ignoreBOM", ignoreBOM)
		obj.Set("decode", func(fc goja.FunctionCall) goja.Value {
			stream := false
			if len(fc.Arguments) > 1 && !goja.IsUndefined(fc.Argument(1)) && !goja.IsNull(fc.Argument(1)) {
				opts := fc.Argument(1).ToObject(vm)
				if s := opts.Get("stream"); s != nil && !goja.IsUndefined(s) {
					stream = s.ToBoolean()
				}
			}
			var chunk []byte
			if len(fc.Arguments) > 0 && !goja.IsUndefined(fc.Argument(0)) && !goja.IsNull(fc.Argument(0)) {
				raw, ok := extractBytes(fc.Argument(0))
				if !ok {
					panic(vm.NewTypeError("The provided value is not of type '(ArrayBuffer or ArrayBufferView)'"))
				}
				chunk = raw
			}
			data := make([]byte, len(pending)+len(chunk))
			copy(data, pending)
			copy(data[len(pending):], chunk)
			pending = nil
			if !bomChecked && len(data) > 0 {
				if stream && len(data) < 3 && data[0] == 0xEF {
					pending = append(pending, data...)
					return vm.ToValue("")
				}
				bomChecked = true
				if !ignoreBOM && len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
					data = data[3:]
				}
			}
			if stream && len(data) > 0 {
				splitIdx := findIncompleteUTF8Suffix(data)
				if splitIdx < len(data) {
					pending = append(pending, data[splitIdx:]...)
					data = data[:splitIdx]
				}
			}
			if !stream {
				bomChecked = false
			}
			if !utf8.Valid(data) {
				if fatal {
					pending = nil
					panic(vm.NewTypeError("The encoded data was not valid."))
				}
				return vm.ToValue(strings.ToValidUTF8(string(data), "\uFFFD"))
			}
			return vm.ToValue(string(data))
		})
		return nil
	})
}
func findIncompleteUTF8Suffix(b []byte) int {
	n := len(b)
	for i := 1; i <= 3 && i <= n; i++ {
		lead := b[n-i]
		if lead < 0x80 {
			return n
		}
		if lead >= 0xC2 && lead <= 0xF4 {
			var expectedLen int
			switch {
			case lead < 0xE0:
				expectedLen = 2
			case lead < 0xF0:
				expectedLen = 3
			default:
				expectedLen = 4
			}
			if i < expectedLen {
				validTail := true
				for j := n - i + 1; j < n; j++ {
					if (b[j] & 0xC0) != 0x80 {
						validTail = false
						break
					}
				}
				if validTail {
					return n - i
				}
			}
			return n
		}
	}
	return n
}

// --- AbortController & AbortSignal ---
type goAbortSignal struct {
	ctx       context.Context
	cancel    context.CancelFunc
	aborted   bool
	reason    goja.Value
	listeners []goja.Callable
}

func (s *goAbortSignal) triggerAbort(vm *goja.Runtime, reason goja.Value) {
	if s.aborted {
		return
	}
	s.aborted = true
	if reason == nil || goja.IsUndefined(reason) {
		reason = vm.NewTypeError("The operation was aborted")
	}
	s.reason = reason
	if s.cancel != nil {
		s.cancel()
	}
	for _, fn := range s.listeners {
		_, _ = fn(goja.Undefined(), reason)
	}
	s.listeners = nil
}
func (c *Client) newSignalObject(vm *goja.Runtime, sig *goAbortSignal) *goja.Object {
	obj := vm.NewObject()
	obj.Set("_signal", sig)
	obj.DefineAccessorProperty("aborted", vm.ToValue(func(goja.FunctionCall) goja.Value {
		return vm.ToValue(sig.aborted || sig.ctx.Err() != nil)
	}), nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
	obj.DefineAccessorProperty("reason", vm.ToValue(func(goja.FunctionCall) goja.Value {
		if sig.reason != nil {
			return sig.reason
		}
		if sig.ctx.Err() == context.DeadlineExceeded {
			return vm.NewTypeError("The operation was aborted due to timeout")
		}
		if sig.ctx.Err() != nil {
			return vm.NewTypeError("The operation was aborted")
		}
		return goja.Undefined()
	}), nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
	obj.Set("throwIfAborted", func(goja.FunctionCall) goja.Value {
		if sig.aborted || sig.ctx.Err() != nil {
			if sig.reason != nil {
				panic(sig.reason)
			}
			panic(vm.NewTypeError("The operation was aborted"))
		}
		return goja.Undefined()
	})
	obj.Set("addEventListener", func(fc goja.FunctionCall) goja.Value {
		if len(fc.Arguments) >= 2 && fc.Argument(0).String() == "abort" {
			if fn, ok := goja.AssertFunction(fc.Argument(1)); ok {
				if sig.aborted || sig.ctx.Err() != nil {
					_, _ = fn(goja.Undefined())
				} else {
					sig.listeners = append(sig.listeners, fn)
				}
			}
		}
		return goja.Undefined()
	})
	return obj
}
func (c *Client) registerAbortController(vm *goja.Runtime) error {
	if err := vm.Set("AbortController", func(call goja.ConstructorCall) *goja.Object {
		ctx, cancel := context.WithCancel(context.Background())
		sig := &goAbortSignal{ctx: ctx, cancel: cancel}
		call.This.Set("signal", c.newSignalObject(vm, sig))
		call.This.Set("abort", func(fc goja.FunctionCall) goja.Value {
			sig.triggerAbort(vm, fc.Argument(0))
			return goja.Undefined()
		})
		return nil
	}); err != nil {
		return err
	}
	abortSignalObj := vm.NewObject()
	abortSignalObj.Set("abort", func(fc goja.FunctionCall) goja.Value {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		sig := &goAbortSignal{ctx: ctx, cancel: cancel}
		sig.triggerAbort(vm, fc.Argument(0))
		return c.newSignalObject(vm, sig)
	})
	abortSignalObj.Set("timeout", func(fc goja.FunctionCall) goja.Value {
		ms := fc.Argument(0).ToInteger()
		if ms < 0 {
			ms = 0
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(ms)*time.Millisecond)
		sig := &goAbortSignal{
			ctx:    ctx,
			cancel: cancel,
			reason: vm.NewTypeError("The operation was aborted due to timeout"),
		}
		return c.newSignalObject(vm, sig)
	})
	return vm.Set("AbortSignal", abortSignalObj)
}

// --- URLSearchParams ---
type goURLSearchParams struct {
	values url.Values
}

func (c *Client) registerURLSearchParams(vm *goja.Runtime) error {
	return vm.Set("URLSearchParams", func(call goja.ConstructorCall) *goja.Object {
		usp := &goURLSearchParams{values: make(url.Values)}
		if len(call.Arguments) > 0 && !goja.IsUndefined(call.Argument(0)) && !goja.IsNull(call.Argument(0)) {
			arg := call.Argument(0)
			if obj, ok := arg.(*goja.Object); ok {
				for _, k := range obj.Keys() {
					usp.values.Add(k, obj.Get(k).String())
				}
			} else {
				raw := strings.TrimPrefix(arg.String(), "?")
				if parsed, err := url.ParseQuery(raw); err == nil {
					usp.values = parsed
				}
			}
		}
		obj := call.This
		obj.Set("_native", usp)
		obj.Set("append", func(fc goja.FunctionCall) goja.Value {
			usp.values.Add(fc.Argument(0).String(), fc.Argument(1).String())
			return goja.Undefined()
		})
		obj.Set("set", func(fc goja.FunctionCall) goja.Value {
			usp.values.Set(fc.Argument(0).String(), fc.Argument(1).String())
			return goja.Undefined()
		})
		obj.Set("get", func(fc goja.FunctionCall) goja.Value {
			key := fc.Argument(0).String()
			if !usp.values.Has(key) {
				return goja.Null()
			}
			return vm.ToValue(usp.values.Get(key))
		})
		obj.Set("getAll", func(fc goja.FunctionCall) goja.Value {
			return vm.ToValue(usp.values[fc.Argument(0).String()])
		})
		obj.Set("has", func(fc goja.FunctionCall) goja.Value {
			return vm.ToValue(usp.values.Has(fc.Argument(0).String()))
		})
		obj.Set("delete", func(fc goja.FunctionCall) goja.Value {
			usp.values.Del(fc.Argument(0).String())
			return goja.Undefined()
		})
		obj.Set("toString", func(goja.FunctionCall) goja.Value {
			return vm.ToValue(usp.values.Encode())
		})
		return nil
	})
}

// --- Blob & File ---
type goBlob struct {
	data         []byte
	contentType  string
	name         string
	lastModified int64
}

func (c *Client) registerBlobAndFile(vm *goja.Runtime) error {
	var attachBlobMethods func(obj *goja.Object, b *goBlob)
	attachBlobMethods = func(obj *goja.Object, b *goBlob) {
		obj.Set("_blob", b)
		obj.Set("size", len(b.data))
		obj.Set("type", b.contentType)
		obj.Set("arrayBuffer", func(goja.FunctionCall) goja.Value {
			p, res, _ := vm.NewPromise()
			cp := make([]byte, len(b.data))
			copy(cp, b.data)
			res(vm.NewArrayBuffer(cp))
			return vm.ToValue(p)
		})
		obj.Set("bytes", func(goja.FunctionCall) goja.Value {
			p, res, rej := vm.NewPromise()
			cp := make([]byte, len(b.data))
			copy(cp, b.data)
			ab := vm.NewArrayBuffer(cp)
			uint8Ctor, _ := goja.AssertConstructor(vm.Get("Uint8Array"))
			arr, err := uint8Ctor(nil, vm.ToValue(ab))
			if err != nil {
				rej(err)
			} else {
				res(arr)
			}
			return vm.ToValue(p)
		})
		obj.Set("text", func(goja.FunctionCall) goja.Value {
			p, res, _ := vm.NewPromise()
			res(string(b.data))
			return vm.ToValue(p)
		})
		obj.Set("slice", func(fc goja.FunctionCall) goja.Value {
			total := len(b.data)
			start, end := 0, total
			if len(fc.Arguments) > 0 && !goja.IsUndefined(fc.Argument(0)) {
				start = int(fc.Argument(0).ToInteger())
				if start < 0 {
					start = max(0, total+start)
				} else if start > total {
					start = total
				}
			}
			if len(fc.Arguments) > 1 && !goja.IsUndefined(fc.Argument(1)) {
				end = int(fc.Argument(1).ToInteger())
				if end < 0 {
					end = max(0, total+end)
				} else if end > total {
					end = total
				}
			}
			if end < start {
				end = start
			}
			sliceType := ""
			if len(fc.Arguments) > 2 && !goja.IsUndefined(fc.Argument(2)) {
				sliceType = strings.ToLower(fc.Argument(2).String())
			}
			sub := make([]byte, end-start)
			copy(sub, b.data[start:end])
			newBlob := &goBlob{data: sub, contentType: sliceType}
			blobCtor, _ := goja.AssertConstructor(vm.Get("Blob"))
			inst, _ := blobCtor(nil)
			attachBlobMethods(inst, newBlob)
			return inst
		})
	}
	if err := vm.Set("Blob", func(call goja.ConstructorCall) *goja.Object {
		var buf bytes.Buffer
		if len(call.Arguments) > 0 && !goja.IsUndefined(call.Argument(0)) && !goja.IsNull(call.Argument(0)) {
			appendBlobParts(vm, &buf, call.Argument(0))
		}
		contentType := ""
		if len(call.Arguments) > 1 && !goja.IsUndefined(call.Argument(1)) && !goja.IsNull(call.Argument(1)) {
			opts := call.Argument(1).ToObject(vm)
			if t := opts.Get("type"); t != nil && !goja.IsUndefined(t) {
				contentType = strings.ToLower(t.String())
			}
		}
		attachBlobMethods(call.This, &goBlob{data: buf.Bytes(), contentType: contentType})
		return nil
	}); err != nil {
		return err
	}
	return vm.Set("File", func(call goja.ConstructorCall) *goja.Object {
		if len(call.Arguments) < 2 {
			panic(vm.NewTypeError("File constructor requires at least 2 arguments"))
		}
		var buf bytes.Buffer
		if !goja.IsUndefined(call.Argument(0)) && !goja.IsNull(call.Argument(0)) {
			appendBlobParts(vm, &buf, call.Argument(0))
		}
		filename := call.Argument(1).String()
		contentType := ""
		lastModified := time.Now().UnixMilli()
		if len(call.Arguments) > 2 && !goja.IsUndefined(call.Argument(2)) && !goja.IsNull(call.Argument(2)) {
			opts := call.Argument(2).ToObject(vm)
			if t := opts.Get("type"); t != nil && !goja.IsUndefined(t) {
				contentType = strings.ToLower(t.String())
			}
			if lm := opts.Get("lastModified"); lm != nil && !goja.IsUndefined(lm) {
				lastModified = lm.ToInteger()
			}
		}
		b := &goBlob{
			data:         buf.Bytes(),
			contentType:  contentType,
			name:         filename,
			lastModified: lastModified,
		}
		attachBlobMethods(call.This, b)
		call.This.Set("name", filename)
		call.This.Set("lastModified", lastModified)
		return nil
	})
}
func appendBlobParts(vm *goja.Runtime, buf *bytes.Buffer, partsVal goja.Value) {
	partsObj := partsVal.ToObject(vm)
	length := int(partsObj.Get("length").ToInteger())
	for i := 0; i < length; i++ {
		part := partsObj.Get(fmt.Sprintf("%d", i))
		if part == nil || goja.IsUndefined(part) || goja.IsNull(part) {
			continue
		}
		if raw, ok := extractBytes(part); ok {
			buf.Write(raw)
		} else {
			buf.WriteString(part.String())
		}
	}
}

// --- FormData ---
type formEntry struct {
	name        string
	value       string
	openReader  func() (io.ReadCloser, error) // Streams large files or buffers on demand
	filename    string
	contentType string
	isFile      bool
}

type goFormData struct {
	entries []formEntry
}

func (c *Client) registerFormData(vm *goja.Runtime) error {
	return vm.Set("FormData", func(call goja.ConstructorCall) *goja.Object {
		fd := &goFormData{}
		obj := call.This
		obj.Set("_native", fd)
		makeEntry := func(name string, val goja.Value, args []goja.Value) formEntry {
			if objVal, ok := val.(*goja.Object); ok {
				if blobVal := objVal.Get("_blob"); blobVal != nil && !goja.IsUndefined(blobVal) {
					if b, ok := blobVal.Export().(*goBlob); ok {
						filename := "blob"
						if b.name != "" {
							filename = b.name
						}
						if len(args) > 2 && !goja.IsUndefined(args[2]) {
							filename = args[2].String()
						}
						contentType := "application/octet-stream"
						if b.contentType != "" {
							contentType = b.contentType
						}
						if len(args) > 3 && !goja.IsUndefined(args[3]) {
							contentType = args[3].String()
						}
						return formEntry{
							name: name,
							openReader: func() (io.ReadCloser, error) {
								return io.NopCloser(bytes.NewReader(b.data)), nil
							},
							filename:    filename,
							contentType: contentType,
							isFile:      true,
						}
					}
				}
			}
			if b, ok := extractBytes(val); ok {
				filename := "blob"
				if len(args) > 2 && !goja.IsUndefined(args[2]) {
					filename = args[2].String()
				}
				contentType := "application/octet-stream"
				if len(args) > 3 && !goja.IsUndefined(args[3]) {
					contentType = args[3].String()
				}
				return formEntry{
					name: name,
					openReader: func() (io.ReadCloser, error) {
						return io.NopCloser(bytes.NewReader(b)), nil
					},
					filename:    filename,
					contentType: contentType,
					isFile:      true,
				}
			}
			return formEntry{
				name:  name,
				value: val.String(),
			}
		}
		entryToJS := func(e formEntry) goja.Value {
			if e.isFile {
				rc, err := e.openReader()
				if err != nil {
					panic(vm.NewGoError(err))
				}
				defer rc.Close()

				data, err := io.ReadAll(rc)
				if err != nil {
					panic(vm.NewGoError(err))
				}

				ab := vm.NewArrayBuffer(data)
				uint8Ctor, _ := goja.AssertConstructor(vm.Get("Uint8Array"))
				arr, err := uint8Ctor(nil, vm.ToValue(ab))
				if err != nil {
					panic(err)
				}
				return arr
			}
			return vm.ToValue(e.value)
		}

		obj.Set("appendFile", func(fc goja.FunctionCall) goja.Value {
			if c.UploadRootDir == "" {
				panic(vm.NewTypeError("appendFile is disabled: WithUploadRootDir is not configured"))
			}
			if len(fc.Arguments) < 2 {
				panic(vm.NewTypeError("FormData.appendFile requires at least 2 arguments"))
			}

			name := fc.Argument(0).String()
			relPath := fc.Argument(1).String()

			// Prevent directory traversal outside UploadRootDir
			cleanRoot := filepath.Clean(c.UploadRootDir)
			fullPath := filepath.Clean(filepath.Join(cleanRoot, relPath))
			if fullPath != cleanRoot && !strings.HasPrefix(fullPath, cleanRoot+string(os.PathSeparator)) {
				panic(vm.NewTypeError("file path escapes allowed upload directory"))
			}

			info, err := os.Stat(fullPath)
			if err != nil || info.IsDir() {
				panic(vm.NewTypeError("file does not exist or is a directory"))
			}

			contentType := "application/octet-stream"
			if len(fc.Arguments) > 2 && !goja.IsUndefined(fc.Argument(2)) {
				contentType = fc.Argument(2).String()
			}

			fd.entries = append(fd.entries, formEntry{
				name:        name,
				filename:    filepath.Base(fullPath),
				contentType: contentType,
				isFile:      true,
				openReader: func() (io.ReadCloser, error) {
					return os.Open(fullPath)
				},
			})
			return goja.Undefined()
		})

		obj.Set("append", func(fc goja.FunctionCall) goja.Value {
			if len(fc.Arguments) < 2 {
				panic(vm.NewTypeError("FormData.append requires at least 2 arguments"))
			}
			fd.entries = append(fd.entries, makeEntry(fc.Argument(0).String(), fc.Argument(1), fc.Arguments))
			return goja.Undefined()
		})
		obj.Set("set", func(fc goja.FunctionCall) goja.Value {
			if len(fc.Arguments) < 2 {
				panic(vm.NewTypeError("FormData.set requires at least 2 arguments"))
			}
			name := fc.Argument(0).String()
			newEntry := makeEntry(name, fc.Argument(1), fc.Arguments)
			filtered := fd.entries[:0]
			inserted := false
			for _, e := range fd.entries {
				if e.name == name {
					if !inserted {
						filtered = append(filtered, newEntry)
						inserted = true
					}
					continue
				}
				filtered = append(filtered, e)
			}
			if !inserted {
				filtered = append(filtered, newEntry)
			}
			fd.entries = filtered
			return goja.Undefined()
		})
		obj.Set("get", func(fc goja.FunctionCall) goja.Value {
			name := fc.Argument(0).String()
			for _, e := range fd.entries {
				if e.name == name {
					return entryToJS(e)
				}
			}
			return goja.Null()
		})
		obj.Set("getAll", func(fc goja.FunctionCall) goja.Value {
			name := fc.Argument(0).String()
			var results []interface{}
			for _, e := range fd.entries {
				if e.name == name {
					results = append(results, entryToJS(e))
				}
			}
			return vm.ToValue(results)
		})
		obj.Set("has", func(fc goja.FunctionCall) goja.Value {
			name := fc.Argument(0).String()
			for _, e := range fd.entries {
				if e.name == name {
					return vm.ToValue(true)
				}
			}
			return vm.ToValue(false)
		})
		obj.Set("delete", func(fc goja.FunctionCall) goja.Value {
			name := fc.Argument(0).String()
			filtered := fd.entries[:0]
			for _, e := range fd.entries {
				if e.name != name {
					filtered = append(filtered, e)
				}
			}
			fd.entries = filtered
			return goja.Undefined()
		})
		obj.Set("keys", func(goja.FunctionCall) goja.Value {
			keys := make([]string, len(fd.entries))
			for i, e := range fd.entries {
				keys[i] = e.name
			}
			return vm.ToValue(keys)
		})
		obj.Set("values", func(goja.FunctionCall) goja.Value {
			vals := make([]interface{}, len(fd.entries))
			for i, e := range fd.entries {
				vals[i] = entryToJS(e)
			}
			return vm.ToValue(vals)
		})
		obj.Set("entries", func(goja.FunctionCall) goja.Value {
			pairs := make([][]interface{}, len(fd.entries))
			for i, e := range fd.entries {
				pairs[i] = []interface{}{e.name, entryToJS(e)}
			}
			return vm.ToValue(pairs)
		})
		obj.Set("forEach", func(fc goja.FunctionCall) goja.Value {
			fn, ok := goja.AssertFunction(fc.Argument(0))
			if !ok {
				panic(vm.NewTypeError("callback must be a function"))
			}
			for _, e := range fd.entries {
				if _, err := fn(goja.Undefined(), entryToJS(e), vm.ToValue(e.name), obj); err != nil {
					panic(err)
				}
			}
			return goja.Undefined()
		})
		return nil
	})
}

// --- Fetch, Retries & Streaming Response ---
func (c *Client) resolveRetryConfig(opts *goja.Object) *RetryConfig {
	var effective *RetryConfig
	if c.Retry != nil {
		cp := *c.Retry
		effective = &cp
	}
	if opts == nil {
		return effective
	}
	retriesVal := opts.Get("retries")
	delayVal := opts.Get("retryDelay")
	maxDelayVal := opts.Get("maxRetryDelay")
	hasOverride := (retriesVal != nil && !goja.IsUndefined(retriesVal)) ||
		(delayVal != nil && !goja.IsUndefined(delayVal)) ||
		(maxDelayVal != nil && !goja.IsUndefined(maxDelayVal))
	if !hasOverride {
		return effective
	}
	if effective == nil {
		effective = &RetryConfig{
			InitialBackoff: 200 * time.Millisecond,
			MaxBackoff:     5 * time.Second,
			RetryStatuses:  defaultRetryStatuses(),
		}
	}
	if retriesVal != nil && !goja.IsUndefined(retriesVal) {
		r := int(retriesVal.ToInteger())
		if r < 0 {
			r = 0
		}
		if c.MaxAllowedRetries > 0 && r > c.MaxAllowedRetries {
			r = c.MaxAllowedRetries
		}
		effective.MaxRetries = r
	}
	if delayVal != nil && !goja.IsUndefined(delayVal) {
		if ms := delayVal.ToInteger(); ms > 0 {
			effective.InitialBackoff = time.Duration(ms) * time.Millisecond
		}
	}
	if maxDelayVal != nil && !goja.IsUndefined(maxDelayVal) {
		if ms := maxDelayVal.ToInteger(); ms > 0 {
			effective.MaxBackoff = time.Duration(ms) * time.Millisecond
		}
	}
	return effective
}
func (c *Client) doWithRetry(
	ctx context.Context,
	retryCfg *RetryConfig,
	method, resolvedURL string,
	bodyBytes []byte,
	autoContentType string,
	headers map[string]string,
) (*http.Response, error) {
	maxAttempts := 1
	if retryCfg != nil && retryCfg.MaxRetries > 0 {
		maxAttempts += retryCfg.MaxRetries
	}
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var bodyReader io.Reader
		if bodyBytes != nil {
			bodyReader = bytes.NewReader(bodyBytes)
		}
		req, err := http.NewRequestWithContext(ctx, method, resolvedURL, bodyReader)
		if err != nil {
			return nil, err
		}
		for k, v := range c.DefaultHeaders {
			req.Header.Set(k, v)
		}
		if autoContentType != "" {
			req.Header.Set("Content-Type", autoContentType)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		for _, hook := range c.RequestHooks {
			if err := hook(req); err != nil {
				return nil, err
			}
		}
		resp, err := c.HTTPClient.Do(req)
		if err != nil {
			lastErr = err
			if ctx.Err() != nil || attempt == maxAttempts-1 {
				return nil, lastErr
			}
			if err := c.sleepBackoff(ctx, retryCfg, attempt, ""); err != nil {
				return nil, err
			}
			continue
		}
		for _, hook := range c.ResponseHooks {
			if err := hook(resp); err != nil {
				resp.Body.Close()
				return nil, err
			}
		}
		if retryCfg != nil && retryCfg.RetryStatuses[resp.StatusCode] && attempt < maxAttempts-1 {
			retryAfter := resp.Header.Get("Retry-After")
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
			resp.Body.Close()
			lastErr = fmt.Errorf("server returned retryable status %d", resp.StatusCode)
			if err := c.sleepBackoff(ctx, retryCfg, attempt, retryAfter); err != nil {
				return nil, err
			}
			continue
		}
		return resp, nil
	}
	return nil, lastErr
}
func (c *Client) sleepBackoff(ctx context.Context, retryCfg *RetryConfig, attempt int, retryAfterHeader string) error {
	backoff := retryCfg.InitialBackoff * (1 << attempt)
	if backoff > retryCfg.MaxBackoff || backoff <= 0 {
		backoff = retryCfg.MaxBackoff
	}
	delay := time.Duration(float64(backoff) * (0.8 + 0.4*rand.Float64()))
	if retryAfterHeader != "" {
		var secs int
		if _, err := fmt.Sscanf(retryAfterHeader, "%d", &secs); err == nil && secs > 0 {
			headerDelay := time.Duration(secs) * time.Second
			if headerDelay > retryCfg.MaxBackoff {
				headerDelay = retryCfg.MaxBackoff
			}
			delay = headerDelay
		}
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
func (c *Client) registerFetch(vm *goja.Runtime) error {
	return vm.Set("fetch", func(call goja.FunctionCall) goja.Value {
		promise, resolve, reject := vm.NewPromise()
		if len(call.Arguments) == 0 {
			reject(vm.NewTypeError("fetch requires at least 1 argument"))
			return vm.ToValue(promise)
		}
		resolvedURL, err := c.resolveAndValidate(call.Argument(0).String())
		if err != nil {
			reject(vm.NewTypeError(err.Error()))
			return vm.ToValue(promise)
		}
		reqCtx := context.Background()
		method := "GET"
		var bodyBytes []byte
		var autoContentType string
		headers := make(map[string]string)
		var optsObj *goja.Object
		if len(call.Arguments) > 1 && !goja.IsUndefined(call.Argument(1)) && !goja.IsNull(call.Argument(1)) {
			optsObj = call.Argument(1).ToObject(vm)
			if sigVal := optsObj.Get("signal"); sigVal != nil && !goja.IsUndefined(sigVal) && !goja.IsNull(sigVal) {
				if sigObj, ok := sigVal.(*goja.Object); ok {
					if nativeSig := sigObj.Get("_signal"); nativeSig != nil && !goja.IsUndefined(nativeSig) {
						if sig, ok := nativeSig.Export().(*goAbortSignal); ok {
							if sig.aborted || sig.ctx.Err() != nil {
								reason := sig.reason
								if reason == nil {
									reason = vm.NewTypeError("The operation was aborted")
								}
								reject(reason)
								return vm.ToValue(promise)
							}
							reqCtx = sig.ctx
						}
					}
				}
			}
			if m := optsObj.Get("method"); m != nil && !goja.IsUndefined(m) {
				method = strings.ToUpper(m.String())
			}
			var bodyVal goja.Value
			if optsObj != nil {
				bodyVal = optsObj.Get("body")
			}
			var bodyReader io.Reader
			bodyReader, autoContentType, err = buildRequestBody(bodyVal)
			if err != nil {
				reject(vm.NewGoError(err))
				return vm.ToValue(promise)
			}
			if bodyReader != nil {
				bodyBytes, err = io.ReadAll(bodyReader)
				if err != nil {
					reject(vm.NewGoError(err))
					return vm.ToValue(promise)
				}
			}
			if h := optsObj.Get("headers"); h != nil && !goja.IsUndefined(h) && !goja.IsNull(h) {
				hObj := h.ToObject(vm)
				for _, key := range hObj.Keys() {
					headers[key] = hObj.Get(key).String()
				}
			}
		}
		retryCfg := c.resolveRetryConfig(optsObj)
		resp, err := c.doWithRetry(reqCtx, retryCfg, method, resolvedURL, bodyBytes, autoContentType, headers)
		if err != nil {
			reject(vm.NewGoError(err))
			return vm.ToValue(promise)
		}
		resolve(c.buildResponseObject(vm, resp))
		return vm.ToValue(promise)
	})
}
func (c *Client) buildResponseObject(vm *goja.Runtime, resp *http.Response) *goja.Object {
	bodyUsed := false
	bodyLocked := false
	consumeFullBody := func() ([]byte, error) {
		if bodyUsed || bodyLocked {
			return nil, fmt.Errorf("Body has already been consumed or locked")
		}
		bodyUsed = true
		defer resp.Body.Close()
		return c.readResponseBody(resp.Body)
	}
	resObj := vm.NewObject()
	resObj.Set("status", resp.StatusCode)
	resObj.Set("statusText", resp.Status)
	resObj.Set("ok", resp.StatusCode >= 200 && resp.StatusCode < 300)
	resObj.Set("url", resp.Request.URL.String())
	resObj.DefineAccessorProperty("bodyUsed", vm.ToValue(func(goja.FunctionCall) goja.Value {
		return vm.ToValue(bodyUsed)
	}), nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
	respHeaders := vm.NewObject()
	for k, v := range resp.Header {
		respHeaders.Set(strings.ToLower(k), strings.Join(v, ", "))
	}
	resObj.Set("headers", respHeaders)
	// ReadableStream-compatible rgoja.body for SSE & chunked streaming
	bodyObj := vm.NewObject()
	bodyObj.DefineAccessorProperty("locked", vm.ToValue(func(goja.FunctionCall) goja.Value {
		return vm.ToValue(bodyLocked)
	}), nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
	bodyObj.Set("cancel", func(goja.FunctionCall) goja.Value {
		p, res, _ := vm.NewPromise()
		bodyUsed = true
		_ = resp.Body.Close()
		res(goja.Undefined())
		return vm.ToValue(p)
	})
	bodyObj.Set("getReader", func(goja.FunctionCall) goja.Value {
		if bodyUsed || bodyLocked {
			panic(vm.NewTypeError("ReadableStream is locked or already consumed"))
		}
		bodyLocked = true
		bodyUsed = true
		var totalRead int64
		buf := make([]byte, 4096)
		readerObj := vm.NewObject()
		readerObj.Set("read", func(goja.FunctionCall) goja.Value {
			p, res, rej := vm.NewPromise()
			n, err := resp.Body.Read(buf)
			if n > 0 {
				totalRead += int64(n)
				if c.MaxResponseBytes > 0 && totalRead > c.MaxResponseBytes {
					_ = resp.Body.Close()
					rej(vm.NewGoError(fmt.Errorf("stream exceeded maximum allowed size of %d bytes", c.MaxResponseBytes)))
					return vm.ToValue(p)
				}
				chunk := make([]byte, n)
				copy(chunk, buf[:n])
				ab := vm.NewArrayBuffer(chunk)
				uint8Ctor, _ := goja.AssertConstructor(vm.Get("Uint8Array"))
				uint8Arr, convErr := uint8Ctor(nil, vm.ToValue(ab))
				if convErr != nil {
					_ = resp.Body.Close()
					rej(convErr)
					return vm.ToValue(p)
				}
				resultObj := vm.NewObject()
				resultObj.Set("value", uint8Arr)
				resultObj.Set("done", false)
				res(resultObj)
				return vm.ToValue(p)
			}
			if err == io.EOF {
				_ = resp.Body.Close()
				resultObj := vm.NewObject()
				resultObj.Set("value", goja.Undefined())
				resultObj.Set("done", true)
				res(resultObj)
				return vm.ToValue(p)
			}
			if err != nil {
				_ = resp.Body.Close()
				rej(vm.NewGoError(err))
				return vm.ToValue(p)
			}
			resultObj := vm.NewObject()
			resultObj.Set("value", vm.NewArrayBuffer(nil))
			resultObj.Set("done", false)
			res(resultObj)
			return vm.ToValue(p)
		})
		readerObj.Set("cancel", func(goja.FunctionCall) goja.Value {
			p, res, _ := vm.NewPromise()
			_ = resp.Body.Close()
			res(goja.Undefined())
			return vm.ToValue(p)
		})
		readerObj.Set("releaseLock", func(goja.FunctionCall) goja.Value {
			bodyLocked = false
			return goja.Undefined()
		})
		return readerObj
	})
	resObj.Set("body", bodyObj)
	resObj.Set("arrayBuffer", func(goja.FunctionCall) goja.Value {
		p, res, rej := vm.NewPromise()
		data, err := consumeFullBody()
		if err != nil {
			rej(vm.NewTypeError(err.Error()))
			return vm.ToValue(p)
		}
		res(vm.NewArrayBuffer(data))
		return vm.ToValue(p)
	})
	resObj.Set("bytes", func(goja.FunctionCall) goja.Value {
		p, res, rej := vm.NewPromise()
		data, err := consumeFullBody()
		if err != nil {
			rej(vm.NewTypeError(err.Error()))
			return vm.ToValue(p)
		}
		ab := vm.NewArrayBuffer(data)
		uint8Ctor, _ := goja.AssertConstructor(vm.Get("Uint8Array"))
		uint8Arr, convErr := uint8Ctor(nil, vm.ToValue(ab))
		if convErr != nil {
			rej(convErr)
		} else {
			res(uint8Arr)
		}
		return vm.ToValue(p)
	})
	resObj.Set("blob", func(goja.FunctionCall) goja.Value {
		p, res, rej := vm.NewPromise()
		data, err := consumeFullBody()
		if err != nil {
			rej(vm.NewTypeError(err.Error()))
			return vm.ToValue(p)
		}
		ct := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Type")))
		ab := vm.NewArrayBuffer(data)
		uint8Ctor, _ := goja.AssertConstructor(vm.Get("Uint8Array"))
		uint8Arr, _ := uint8Ctor(nil, vm.ToValue(ab))
		blobCtor, _ := goja.AssertConstructor(vm.Get("Blob"))
		blobInst, convErr := blobCtor(nil, vm.NewArray(uint8Arr), vm.ToValue(map[string]any{"type": ct}))
		if convErr != nil {
			rej(convErr)
		} else {
			res(blobInst)
		}
		return vm.ToValue(p)
	})
	resObj.Set("text", func(goja.FunctionCall) goja.Value {
		p, res, rej := vm.NewPromise()
		data, err := consumeFullBody()
		if err != nil {
			rej(vm.NewTypeError(err.Error()))
			return vm.ToValue(p)
		}
		res(string(data))
		return vm.ToValue(p)
	})
	resObj.Set("json", func(goja.FunctionCall) goja.Value {
		p, res, rej := vm.NewPromise()
		data, err := consumeFullBody()
		if err != nil {
			rej(vm.NewTypeError(err.Error()))
			return vm.ToValue(p)
		}
		jsonObj := vm.Get("JSON").ToObject(vm)
		parseMethod, _ := goja.AssertFunction(jsonObj.Get("parse"))
		parsed, parseErr := parseMethod(goja.Undefined(), vm.ToValue(string(data)))
		if parseErr != nil {
			rej(parseErr)
		} else {
			res(parsed)
		}
		return vm.ToValue(p)
	})
	return resObj
}

// registerSSEHelper exposes parseSSE(response, onEvent) -> Promise<void> on the global object.
// onEvent receives { event: string, data: string, id: string, retry?: number }.
// Returning false (or calling reader.cancel()) stops reading early.
func (c *Client) registerSSEHelper(vm *goja.Runtime) error {
	_, err := vm.RunString(`
		async function parseSSE(response, onEvent) {
			if (!response || !response.body) {
				throw new TypeError("parseSSE requires a Response with a readable body");
			}
			const reader = response.body.getReader();
			const decoder = new TextDecoder("utf-8");

			let buffer = "";
			let eventType = "message";
			let dataLines = [];
			let lastEventId = "";

			const dispatchEvent = async () => {
				if (dataLingoja.length === 0) {
					eventType = "message";
					return true;
				}
				const evt = {
					event: eventType,
					data: dataLingoja.join("\n"),
					id: lastEventId
				};
				eventType = "message";
				dataLines = [];

				if (typeof onEvent === "function") {
					const keepGoing = await onEvent(evt);
					if (keepGoing === false) {
						await reader.cancel();
						return false;
					}
				}
				return true;
			};

			while (true) {
				const { done, value } = await reader.read();
				if (done) {
					buffer += decoder.decode(); // flush remaining bytes
					if (buffer.length > 0) {
						buffer += "\n";
					}
				} else {
					buffer += decoder.decode(value, { stream: true });
				}

				let newlineIdx;
				while ((newlineIdx = buffer.indexOf("\n")) !== -1) {
					let line = buffer.slice(0, newlineIdx);
					buffer = buffer.slice(newlineIdx + 1);
					if (line.endsWith("\r")) {
						line = line.slice(0, -1);
					}

					// Blank line dispatches the accumulated SSE event
					if (line === "") {
						if (!(await dispatchEvent())) return;
						continue;
					}

					// Ignore SSE comments starting with ':'
					if (line.startsWith(":")) {
						continue;
					}

					const colonIdx = line.indexOf(":");
					let field = line;
					let val = "";
					if (colonIdx !== -1) {
						field = line.slice(0, colonIdx);
						val = line.slice(colonIdx + 1);
						if (val.startsWith(" ")) {
							val = val.slice(1);
						}
					}

					switch (field) {
						case "event":
							eventType = val || "message";
							break;
						case "data":
							dataLingoja.push(val);
							break;
						case "id":
							if (!val.includes("\0")) {
								lastEventId = val;
							}
							break;
					}
				}

				if (done) {
					await dispatchEvent();
					break;
				}
			}
		}
	`)
	return err
}

// --- Binary & Body Helpers ---
func extractBytes(val goja.Value) ([]byte, bool) {
	if val == nil || goja.IsUndefined(val) || goja.IsNull(val) {
		return nil, false
	}
	if ab, ok := val.Export().(goja.ArrayBuffer); ok {
		return ab.Bytes(), true
	}
	if obj, ok := val.(*goja.Object); ok {
		if blobVal := obj.Get("_blob"); blobVal != nil && !goja.IsUndefined(blobVal) {
			if b, ok := blobVal.Export().(*goBlob); ok {
				return b.data, true
			}
		}
		bufVal := obj.Get("buffer")
		if bufVal != nil && !goja.IsUndefined(bufVal) {
			if ab, ok := bufVal.Export().(goja.ArrayBuffer); ok {
				offset := int(obj.Get("byteOffset").ToInteger())
				length := int(obj.Get("byteLength").ToInteger())
				raw := ab.Bytes()
				if offset >= 0 && length >= 0 && offset+length <= len(raw) {
					return raw[offset : offset+length], true
				}
			}
		}
	}
	return nil, false
}

func escapeQuotes(s string) string {
	return strings.ReplaceAll(`s`, `"`, `\"`)
}

// buildRequestBody returns a streaming io.ReadCloser, automatic Content-Type, and error.
// Calling buildRequestBody per retry attempt avoids buffering multi-GB uploads in RAM.
func buildRequestBody(bodyVal goja.Value) (io.ReadCloser, string, error) {
	if bodyVal == nil || goja.IsUndefined(bodyVal) || goja.IsNull(bodyVal) {
		return nil, "", nil
	}

	if obj, ok := bodyVal.(*goja.Object); ok {
		if blobVal := obj.Get("_blob"); blobVal != nil && !goja.IsUndefined(blobVal) {
			if b, ok := blobVal.Export().(*goBlob); ok {
				return io.NopCloser(bytes.NewReader(b.data)), b.contentType, nil
			}
		}

		if native := obj.Get("_native"); native != nil && !goja.IsUndefined(native) {
			switch v := native.Export().(type) {
			case *goFormData:
				pr, pw := io.Pipe()
				writer := multipart.NewWriter(pw)
				contentType := writer.FormDataContentType()

				// Stream multipart parts concurrently as HTTPClient.Do reads from pr
				go func() {
					var writeErr error
					defer func() {
						if closeErr := writer.Close(); writeErr == nil && closeErr != nil {
							writeErr = closeErr
						}
						pw.CloseWithError(writeErr)
					}()

					for _, entry := range v.entries {
						if entry.isFile {
							h := make(textproto.MIMEHeader)
							h.Set("Content-Disposition", fmt.Sprintf(
								`form-data; name="%s"; filename="%s"`,
								escapeQuotes(entry.name),
								escapeQuotes(entry.filename),
							))
							h.Set("Content-Type", entry.contentType)

							part, err := writer.CreatePart(h)
							if err != nil {
								writeErr = err
								return
							}

							rc, err := entry.openReader()
							if err != nil {
								writeErr = err
								return
							}
							_, copyErr := io.Copy(part, rc)
							closeErr := rc.Close()
							if copyErr != nil {
								writeErr = copyErr
								return
							}
							if closeErr != nil {
								writeErr = closeErr
								return
							}
						} else {
							if err := writer.WriteField(entry.name, entry.value); err != nil {
								writeErr = err
								return
							}
						}
					}
				}()

				return pr, contentType, nil

			case *goURLSearchParams:
				return io.NopCloser(strings.NewReader(v.values.Encode())), "application/x-www-form-urlencoded;charset=UTF-8", nil
			}
		}
	}

	if b, ok := extractBytes(bodyVal); ok {
		return io.NopCloser(bytes.NewReader(b)), "", nil
	}

	return io.NopCloser(bytes.NewBufferString(bodyVal.String())), "", nil
}
