package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fsStub struct {
	stubHandler
	got  chan *Caller
	fail error
}

func (h *fsStub) FSList(c *Caller, req FSListRequest) (*FSListResponse, error) {
	h.got <- c
	if h.fail != nil {
		return nil, h.fail
	}
	return &FSListResponse{Listing: &FolderListing{Path: req.Path}}, nil
}
func (h *fsStub) FSMkdir(c *Caller, req FSMkdirRequest) (*FSMkdirResponse, error) {
	h.got <- c
	return &FSMkdirResponse{Path: req.Parent + `\` + req.Name}, h.fail
}

func TestTheFolderPickerRoutesReachTheHandlerWithTheCaller(t *testing.T) {
	h := &fsStub{stubHandler: *newStub(), got: make(chan *Caller, 4)}
	ts := httptest.NewUnstartedServer(NewServer(h).Handler())
	user := Caller{UserSID: "S-1-5-21-9", Account: "PC\\me"}
	ts.Config.ConnContext = FixedCallerContext(user)
	ts.Start()
	defer ts.Close()

	if code, body := do(t, ts, http.MethodPost, "/fs/list", FSListRequest{Path: `C:\Users`}); code != http.StatusOK {
		t.Fatalf("list %d %s", code, body)
	}
	if c := <-h.got; c == nil || c.UserSID != user.UserSID {
		t.Fatalf("the list handler got %+v", c)
	}
	if code, body := do(t, ts, http.MethodPost, "/fs/mkdir", FSMkdirRequest{Parent: `C:\Users`, Name: "n"}); code != http.StatusOK {
		t.Fatalf("mkdir %d %s", code, body)
	}
	<-h.got
	// A GET is not served: the route takes writes only.
	if code, _ := do(t, ts, http.MethodGet, "/fs/list", nil); code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /fs/list = %d, want 405", code)
	}
}

func TestAFolderTheAccountCannotOpenIsA403(t *testing.T) {
	h := &fsStub{stubHandler: *newStub(), got: make(chan *Caller, 1), fail: errors.New(errFSDenied + " :: nope")}
	ts := serveTest(NewServer(h))
	defer ts.Close()
	if code, body := do(t, ts, http.MethodPost, "/fs/list", FSListRequest{Path: `C:\Secret`}); code != http.StatusForbidden {
		t.Fatalf("got %d %s, want 403", code, body)
	}
}

func TestAnAgentWithoutAFileSystemAnswers501(t *testing.T) {
	ts := serveTest(NewServer(newStub()))
	defer ts.Close()
	if code, _ := do(t, ts, http.MethodPost, "/fs/list", FSListRequest{}); code != http.StatusNotImplemented {
		t.Fatalf("got %d, want 501", code)
	}
}
