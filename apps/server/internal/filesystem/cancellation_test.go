package filesystem

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	sshx "nocodeserver/server/internal/ssh"
)

type blockedFileReader struct {
	sftp.FileReader
	started, release chan struct{}
	once             sync.Once
}

func (r *blockedFileReader) Fileread(request *sftp.Request) (io.ReaderAt, error) {
	reader, err := r.FileReader.Fileread(request)
	if err != nil {
		return nil, err
	}
	return &blockedReaderAt{ReaderAt: reader, gate: r}, nil
}

type blockedReaderAt struct {
	io.ReaderAt
	gate *blockedFileReader
}

func (r *blockedReaderAt) ReadAt(data []byte, offset int64) (int, error) {
	r.gate.once.Do(func() { close(r.gate.started) })
	<-r.gate.release
	return r.ReaderAt.ReadAt(data, offset)
}

type failingCloseFileWriter struct{ sftp.FileWriter }

func (w failingCloseFileWriter) Filewrite(request *sftp.Request) (io.WriterAt, error) {
	writer, err := w.FileWriter.Filewrite(request)
	if err != nil || request.Filepath != "/close-failure" {
		return writer, err
	}
	return closeFailureWriter{WriterAt: writer}, nil
}

type closeFailureWriter struct{ io.WriterAt }

func (w closeFailureWriter) Close() error {
	if closer, ok := w.WriterAt.(io.Closer); ok {
		_ = closer.Close()
	}
	return errors.New("injected remote flush failure")
}

func TestTransferCancellationAndCloseFailurePreserveSource(t *testing.T) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	config := &ssh.ServerConfig{NoClientAuth: true}
	config.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	handlers := sftp.InMemHandler()
	handlers.FilePut = failingCloseFileWriter{FileWriter: handlers.FilePut}
	gate := &blockedFileReader{FileReader: handlers.FileGet, started: make(chan struct{}), release: make(chan struct{})}
	handlers.FileGet = gate
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(gate.release) }) }
	defer release()
	go func() {
		for {
			raw, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				conn, channels, requests, err := ssh.NewServerConn(raw, config)
				if err != nil {
					raw.Close()
					return
				}
				defer conn.Close()
				go ssh.DiscardRequests(requests)
				for request := range channels {
					channel, requests, err := request.Accept()
					if err != nil {
						continue
					}
					go func() {
						defer channel.Close()
						for request := range requests {
							if request.Type != "subsystem" {
								_ = request.Reply(false, nil)
								continue
							}
							_ = request.Reply(true, nil)
							server := sftp.NewRequestServer(channel, handlers)
							_ = server.Serve()
							_ = server.Close()
							return
						}
					}()
				}
			}()
		}
	}()
	port := listener.Addr().(*net.TCPAddr).Port
	pool := sshx.NewPool(func(string) (sshx.Config, sshx.AuthMethod, error) {
		return sshx.Config{Host: "127.0.0.1", Port: port, Username: "test", HostKeyCallback: ssh.FixedHostKey(signer.PublicKey())}, sshx.PasswordAuth{Password: "test"}, nil
	})
	defer pool.Close()
	service := New(pool)
	if err := service.Write("source", "/source", []byte(strings.Repeat("x", 65536))); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := make(chan error, 1)
	go func() {
		finished <- service.Transfer(ctx, "source", "destination", "/source", "/", "copy", false, true)
	}()
	select {
	case <-gate.started:
	case <-time.After(3 * time.Second):
		t.Fatal("copy never reached blocked source read")
	}
	cancel()
	select {
	case err := <-finished:
		if err == nil {
			t.Fatal("cancelled transfer succeeded")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancel did not unblock remote copy")
	}
	file, info, client, err := service.Download("source", "/source")
	if err != nil {
		t.Fatalf("source removed after cancellation: %v", err)
	}
	_ = file.Close()
	_ = client.Close()
	if info.Size() != 65536 {
		t.Fatal("source changed")
	}
	if err := service.Write("source", "/unrelated", []byte("still connected")); err != nil {
		t.Fatalf("cancellation closed shared SSH transport: %v", err)
	}
	release()
	if err := service.Write("destination", "/close-failure", []byte("test")); err == nil {
		t.Fatal("write ignored destination close failure")
	}
	if err := service.Transfer(context.Background(), "source", "destination", "/source", "/", "close-failure", true, true); err == nil {
		t.Fatal("destination close failure was ignored")
	}
	file, info, client, err = service.Download("source", "/source")
	if err != nil {
		t.Fatalf("source removed despite failed destination close: %v", err)
	}
	_ = file.Close()
	_ = client.Close()
	if info.Size() != 65536 {
		t.Fatal("source changed after failed close")
	}
}

func TestCancelledFilesystemWorkNeverAcquiresTransport(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	service := New(nil)
	if err := service.WriteContext(ctx, "server", "/file", []byte("data")); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, _, _, err := service.DownloadContext(ctx, "server", "/file"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := service.Transfer(ctx, "source", "destination", "/file", "/", "copy", false, true); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := service.Copy(ctx, "server", "/file", "/copy", false); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
