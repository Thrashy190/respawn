package router

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTyped(t *testing.T) {
	for host, want := range map[string]string{
		"Survival.play.example.com":            "survival.play.example.com",
		"survival.play.example.com.":           "survival.play.example.com",
		"a.example.com\x00FML3\x00":            "a.example.com",
		"x.tunnel.gg?_o=b.example.com%3A25565": "b.example.com",
		"x.tunnel.gg?_o=b.example.com:25565":   "b.example.com",
		"x.tunnel.gg?_id=7":                    "x.tunnel.gg",
	} {
		if got := typed(host); got != want {
			t.Errorf("typed(%q) = %q, want %q", host, got, want)
		}
	}
}

func greeting(host string, next byte) []byte {
	body := binary.AppendUvarint([]byte{0}, 775)
	body = append(binary.AppendUvarint(body, uint64(len(host))), host...)
	body = append(binary.BigEndian.AppendUint16(body, 25565), next)
	return append(binary.AppendUvarint(nil, uint64(len(body))), body...)
}

func start(t *testing.T) string {
	game, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { game.Close() })
	go func() { // says back everything it gets
		for {
			c, err := game.Accept()
			if err != nil {
				return
			}
			go func() { _, _ = io.Copy(c, c); c.Close() }()
		}
	}()
	file := filepath.Join(t.TempDir(), "routes.json")
	routes := fmt.Sprintf(`{"a.example.com":{"name":"Survival","address":%q},"off.example.com":{"name":"Creative","address":"127.0.0.1:1"}}`, game.Addr())
	if err := os.WriteFile(file, []byte(routes), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { cancel(); l.Close() })
	go func() { _ = serve(ctx, l, file) }()
	return l.Addr().String()
}

func dial(t *testing.T, addr string, first []byte) net.Conn {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	_ = c.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := c.Write(first); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestPassesEverythingOn(t *testing.T) {
	first := append(greeting("a.example.com", 2), "and what came with it"...)
	c := dial(t, start(t), first)
	got := make([]byte, len(first))
	if _, err := io.ReadFull(c, got); err != nil || string(got) != string(first) {
		t.Errorf("the server got %q, %v, want %q", got, err, first)
	}
}

func TestSaysWhyThereIsNoServer(t *testing.T) {
	addr := start(t)
	for host, want := range map[string]string{"off.example.com": "Creative is off", "b.example.com": "no server at this address"} {
		b, _ := io.ReadAll(dial(t, addr, greeting(host, 2)))
		if !strings.Contains(string(b), want) {
			t.Errorf("joining %s says %q", host, b)
		}
		c := dial(t, addr, append(greeting(host, 1), 1, 0))
		in := bufio.NewReader(c)
		size, _ := binary.ReadUvarint(in)
		b = make([]byte, size)
		if _, err := io.ReadFull(in, b); err != nil || !strings.Contains(string(b), want) || !strings.Contains(string(b), "775") {
			t.Errorf("the list says %q, %v", b, err)
		}
		if _, err := c.Write([]byte{9, 1, 1, 2, 3, 4, 5, 6, 7, 8}); err != nil {
			t.Fatal(err)
		}
		if b, _ = io.ReadAll(in); string(b) != "\x09\x01\x01\x02\x03\x04\x05\x06\x07\x08" {
			t.Errorf("pong = %q", b)
		}
	}
}

func TestClosesOnNonsense(t *testing.T) {
	addr := start(t)
	for _, first := range []string{"GET / HTTP/1.1\r\n\r\n", "\xff\xff\xff\xff\xff\xff\xff\xff\xff\xff\xff", "\x06\x00\x01\x7fabc"} {
		if b, _ := io.ReadAll(dial(t, addr, []byte(first))); len(b) != 0 {
			t.Errorf("%q got the answer %q", first, b)
		}
	}
}
