// Package router lets many Minecraft Java servers share one port. The game says which address the player typed before
// anything else, and that decides which server the connection goes to. From there on the router only passes bytes.
package router

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	// maxOpen is how many connections there can be at once: anyone can open them.
	maxOpen = 1000
	// patience is how long someone may take to say what they want.
	patience = 5 * time.Second
	// maxHello is more than the longest greeting there can be, with an address of 1024 characters.
	maxHello = 5000
)

// Route is where an address leads (games.Route, which writes them).
type Route struct {
	Name    string `json:"name"`
	Address string `json:"address"`
}

// Serve answers on addr until ctx ends. The routes are read from the file for each connection, so a change counts at
// once.
func Serve(ctx context.Context, addr, file string) error {
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer context.AfterFunc(ctx, func() { l.Close() })()
	slog.Info("routing players", "addr", l.Addr().String(), "routes", file)
	return serve(ctx, l, file)
}

func serve(ctx context.Context, l net.Listener, file string) error {
	open := make(chan struct{}, maxOpen)
	for {
		conn, err := l.Accept()
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			slog.Error("accept a player", "err", err)
			time.Sleep(100 * time.Millisecond) // out of files, most likely: let some close
			continue
		}
		select {
		case open <- struct{}{}:
			go func() {
				defer func() { <-open }()
				defer conn.Close()
				if err := handle(conn, file); err != nil {
					slog.Debug("player", "err", err)
				}
			}()
		default:
			conn.Close()
		}
	}
}

func handle(conn net.Conn, file string) error {
	_ = conn.SetDeadline(time.Now().Add(patience))
	in := bufio.NewReaderSize(conn, maxHello)
	h, err := readHello(in)
	if err != nil {
		return err
	}
	route, ok, err := find(file, h.host)
	if err != nil {
		slog.Error("read the routes", "err", err)
	}
	if !ok {
		return turnAway(conn, in, h, "There is no server at this address")
	}
	server, err := net.DialTimeout("tcp", route.Address, patience)
	if err != nil {
		return turnAway(conn, in, h, route.Name+" is off")
	}
	defer server.Close()
	_ = conn.SetDeadline(time.Time{})
	if _, err := server.Write(h.raw); err != nil {
		return err
	}
	// When either side ends, so does the other
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(server, in); done <- struct{}{} }()
	go func() { _, _ = io.Copy(conn, server); done <- struct{}{} }()
	<-done
	return nil
}

func find(file, host string) (Route, bool, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return Route{}, false, err
	}
	var routes map[string]Route
	if err := json.Unmarshal(data, &routes); err != nil {
		return Route{}, false, err
	}
	r, ok := routes[host]
	return r, ok, nil
}

// hello is the game's first message.
type hello struct {
	raw      []byte // as it came, to pass on
	protocol int
	host     string
	next     int // 1 asks how the server is, 2 and 3 want to join
}

func readHello(in *bufio.Reader) (hello, error) {
	var h hello
	size, err := binary.ReadUvarint(in)
	if err != nil {
		return h, err
	}
	if size < 5 || size > maxHello-10 {
		return h, fmt.Errorf("a greeting of %d bytes", size)
	}
	body := make([]byte, size)
	if _, err := io.ReadFull(in, body); err != nil {
		return h, err
	}
	h.raw = append(binary.AppendUvarint(nil, size), body...)

	r := bytes.NewReader(body)
	id, err0 := binary.ReadUvarint(r)
	protocol, err1 := binary.ReadUvarint(r)
	length, err2 := binary.ReadUvarint(r)
	if err := errors.Join(err0, err1, err2); err != nil || id != 0 || length > uint64(r.Len()) {
		return h, errors.New("not Minecraft")
	}
	host := make([]byte, length)
	_, _ = io.ReadFull(r, host)
	var port uint16
	err0 = binary.Read(r, binary.BigEndian, &port)
	next, err1 := binary.ReadUvarint(r)
	if err := errors.Join(err0, err1); err != nil {
		return h, errors.New("not Minecraft")
	}
	h.protocol, h.host, h.next = int(int32(protocol)), typed(string(host)), int(next)
	return h, nil
}

// typed is the address the player wrote. Forge adds its own marks after a zero, and since 26.4 the game adds
// "?_o=what.they.typed:25565" when a DNS record sent it to another name.
func typed(host string) string {
	host, _, _ = strings.Cut(host, "\x00")
	host, query, _ := strings.Cut(host, "?")
	if q, err := url.ParseQuery(query); err == nil && q.Get("_o") != "" {
		host = q.Get("_o")
	}
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	return strings.ToLower(strings.TrimSuffix(host, "."))
}

// turnAway says why there is no server, in the player's list of servers or when they try to join.
func turnAway(conn net.Conn, in *bufio.Reader, h hello, why string) error {
	if h.next != 1 {
		text, _ := json.Marshal(map[string]string{"text": why})
		return send(conn, 0, text)
	}
	if _, _, err := packet(in); err != nil { // the question itself, which says nothing
		return err
	}
	text, _ := json.Marshal(map[string]any{
		"version":     map[string]any{"name": "Respawn", "protocol": h.protocol},
		"players":     map[string]int{"max": 0, "online": 0},
		"description": map[string]string{"text": why},
	})
	if err := send(conn, 0, text); err != nil {
		return err
	}
	id, ping, err := packet(in)
	if err != nil || id != 1 {
		return err
	}
	return write(conn, 1, ping)
}

// packet reads a small message: its number and what it has.
func packet(in *bufio.Reader) (uint64, []byte, error) {
	size, err := binary.ReadUvarint(in)
	if err != nil {
		return 0, nil, err
	}
	if size < 1 || size > 100 {
		return 0, nil, fmt.Errorf("a message of %d bytes", size)
	}
	body := make([]byte, size)
	if _, err := io.ReadFull(in, body); err != nil {
		return 0, nil, err
	}
	id, n := binary.Uvarint(body)
	if n <= 0 {
		return 0, nil, errors.New("not Minecraft")
	}
	return id, body[n:], nil
}

// send writes a message with a text in it.
func send(w io.Writer, id uint64, text []byte) error {
	return write(w, id, append(binary.AppendUvarint(nil, uint64(len(text))), text...))
}

func write(w io.Writer, id uint64, body []byte) error {
	body = append(binary.AppendUvarint(nil, id), body...)
	_, err := w.Write(append(binary.AppendUvarint(nil, uint64(len(body))), body...))
	return err
}
