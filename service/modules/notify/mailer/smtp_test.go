package mailer

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

func TestSendContext(t *testing.T) {
	for _, reject := range []bool{false, true} {
		t.Run(fmt.Sprint(reject), func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			done := make(chan error, 1)
			go func() {
				conn, err := listener.Accept()
				if err != nil {
					done <- err
					return
				}
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(5 * time.Second))
				r := textproto.NewReader(bufio.NewReader(conn))
				fmt.Fprint(conn, "220 localhost ready\r\n")
				for _, step := range []struct{ command, reply string }{
					{"EHLO localhost", "250-localhost\r\n250 AUTH PLAIN\r\n"},
					{"AUTH PLAIN AHNtdHAtdXNlcgBzZWNyZXQ=", "235 authenticated\r\n"},
					{"MAIL FROM:<sender@example.com>", "250 OK\r\n"},
					{"RCPT TO:<recipient@example.com>", "250 OK\r\n"},
					{"DATA", "354 send data\r\n"},
				} {
					line, err := r.ReadLine()
					if err != nil {
						done <- err
						return
					}
					if line != step.command {
						done <- fmt.Errorf("command = %q, want %q", line, step.command)
						return
					}
					if reject && strings.HasPrefix(line, "RCPT") {
						fmt.Fprint(conn, "550 recipient rejected\r\n")
						done <- nil
						return
					}
					fmt.Fprint(conn, step.reply)
				}
				body, err := io.ReadAll(r.DotReader())
				if err != nil {
					done <- err
					return
				}
				if !strings.Contains(string(body), "<sender@example.com>") || !strings.Contains(string(body), "test body") {
					done <- fmt.Errorf("unexpected message: %s", body)
					return
				}
				fmt.Fprint(conn, "250 accepted\r\n")
				line, err := r.ReadLine()
				if err != nil {
					done <- err
					return
				}
				if line != "QUIT" {
					done <- fmt.Errorf("expected QUIT, got %q", line)
					return
				}
				fmt.Fprint(conn, "221 bye\r\n")
				done <- nil
			}()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			m := NewMailer(listener.Addr().String(), "smtp-user", "secret", "sender@example.com")
			err = m.Send(ctx, "test subject", "test body", "Blog", []User{{Address: "recipient@example.com"}})
			if (err != nil) != reject {
				t.Fatalf("SendContext() = %v, reject = %v", err, reject)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSendContextTimeout(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(2 * time.Second))
		io.Copy(io.Discard, conn)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	m := NewMailer(listener.Addr().String(), "smtp-user", "secret", "sender@example.com")
	if err := m.Send(ctx, "test", "body", "Blog", nil); err == nil {
		t.Fatal("expected timeout")
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("connection remained open after timeout")
	}
}
