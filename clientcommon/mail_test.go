package clientcommon

import (
	"bufio"
	"io"
	"net"
	"net/smtp"
	"slices"
	"strings"
	"testing"
)

func TestEachRecipientIsNamedOnItsOwn(t *testing.T) {
	conn, srv := net.Pipe()
	rcpt := make(chan string, 8)
	go func() {
		defer func() { _ = srv.Close() }()
		r := bufio.NewReader(srv)
		_, _ = io.WriteString(srv, "220 x\r\n")
		data := false
		for {
			l, err := r.ReadString('\n')
			if err != nil {
				return
			}
			l = strings.TrimSpace(l)
			if data {
				if l == "." {
					data = false
					_, _ = io.WriteString(srv, "250 ok\r\n")
				}
				continue
			}
			reply := "250 ok\r\n"
			switch {
			case strings.HasPrefix(l, "RCPT"):
				rcpt <- l
			case l == "DATA":
				data, reply = true, "354 go\r\n"
			}
			_, _ = io.WriteString(srv, reply)
		}
	}()
	c, err := smtp.NewClient(conn, "x")
	if err != nil {
		t.Fatal(err)
	}
	if err := SendMail("a@example.com", "b@example.com, c@example.com", "s", "b", c); err != nil {
		t.Fatal(err)
	}
	close(rcpt)
	var got []string
	for l := range rcpt {
		got = append(got, l)
	}
	if want := []string{"RCPT TO:<b@example.com>", "RCPT TO:<c@example.com>"}; !slices.Equal(got, want) {
		t.Errorf("recipients sent as %q, want %q", got, want)
	}
}
