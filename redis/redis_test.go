package redis

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// Exercise the real client transport: command hooks would bypass socket deadlines.
func TestClientHonorsCommandDeadlineOnUnresponsiveConnection(t *testing.T) {
	for _, command := range []string{"get", "set"} {
		t.Run(command, func(t *testing.T) {
			clientConn, serverConn := net.Pipe()
			defer serverConn.Close()
			serverDone := make(chan struct{})
			go func() {
				defer close(serverDone)
				r := bufio.NewReader(serverConn)
				for {
					args, err := readCommand(r)
					if err != nil {
						return
					}
					var reply string
					switch strings.ToLower(args[0]) {
					case "hello":
						reply = "-ERR unknown command\r\n"
					case "ping":
						reply = "+PONG\r\n"
					default:
						// Consume commands but never respond to GET/SET.
						continue
					}
					if _, err := io.WriteString(serverConn, reply); err != nil {
						return
					}
				}
			}()
			client := newClient(&redis.Options{
				Addr: "127.0.0.1:6379", Protocol: 2, DisableIdentity: true, MaxRetries: -1,
				Dialer: func(context.Context, string, string) (net.Conn, error) { return clientConn, nil },
			})
			defer func() {
				client.Close()
				clientConn.Close()
				<-serverDone
			}()
			if err := client.Ping(context.Background()).Err(); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
			defer cancel()
			start := time.Now()
			var err error
			if command == "get" {
				err = client.Get(ctx, "key").Err()
			} else {
				err = client.Set(ctx, "key", "value", time.Minute).Err()
			}
			var timeout net.Error
			if !errors.Is(err, context.DeadlineExceeded) && (!errors.As(err, &timeout) || !timeout.Timeout()) {
				t.Fatalf("%s error=%v, want a deadline or socket timeout", command, err)
			}
			if elapsed := time.Since(start); elapsed > time.Second {
				t.Fatalf("%s took %s with a 50ms context deadline", command, elapsed)
			}
		})
	}
}

func readCommand(r *bufio.Reader) ([]string, error) {
	header, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	count, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(header, "*")))
	if err != nil {
		return nil, err
	}
	args := make([]string, count)
	for i := range args {
		header, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		size, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(header, "$")))
		if err != nil {
			return nil, err
		}
		data := make([]byte, size+2)
		if _, err := io.ReadFull(r, data); err != nil {
			return nil, err
		}
		args[i] = string(data[:size])
	}
	return args, nil
}
