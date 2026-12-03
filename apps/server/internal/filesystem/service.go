package filesystem

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/pkg/sftp"
	sshx "nocodeserver/server/internal/ssh"
)

const maxReadBytes = 512 << 10

var (
	ErrNotFound   = errors.New("file not found")
	ErrPermission = errors.New("permission denied")
)

type Preview struct {
	Path      string `json:"path"`
	Content   string `json:"content"`
	Size      int64  `json:"size"`
	Truncated bool   `json:"truncated"`
	Mime      string `json:"mime"`
	Binary    bool   `json:"binary"`
	Writable  bool   `json:"writable"`
}

type Entry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Type    string `json:"type"`
	Size    int64  `json:"size"`
	Mode    string `json:"mode"`
	ModTime string `json:"modified"`
	Mime    string `json:"mime,omitempty"`
}

type Service struct {
	pool *sshx.Pool
}

func New(pool *sshx.Pool) *Service {
	return &Service{pool: pool}
}

func (s *Service) client(serverID string) (*sftp.Client, error) {
	return s.clientContext(context.Background(), serverID)
}

func (s *Service) clientContext(ctx context.Context, serverID string) (*sftp.Client, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(serverID) == "" {
		return nil, fmt.Errorf("server id is required")
	}
	conn, err := s.pool.Ensure(serverID)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	session, err := conn.NewSession()
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = session.Close() })
	ok := false
	defer func() {
		if !ok {
			stop()
			_ = session.Close()
		}
	}()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	input, err := session.StdinPipe()
	if err != nil {
		return nil, err
	}
	output, err := session.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := session.StderrPipe()
	if err != nil {
		return nil, err
	}
	go func() { _, _ = io.Copy(io.Discard, stderr) }()
	if err := session.RequestSubsystem("sftp"); err != nil {
		return nil, err
	}
	// Closing stdin alone sends EOF and can wait forever for a blocked remote
	// operation. Close this SSH channel, never the owner's shared SSH transport.
	client, err := sftp.NewClientPipe(output, struct {
		io.Writer
		io.Closer
	}{input, session})
	if err != nil {
		return nil, err
	}
	ok = true
	return client, nil
}

func (s *Service) List(serverID, rawPath string) ([]Entry, error) {
	return s.ListContext(context.Background(), serverID, rawPath)
}

func (s *Service) ListContext(ctx context.Context, serverID, rawPath string) ([]Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cleaned, err := CleanPath(rawPath)
	if err != nil {
		return nil, err
	}
	client, err := s.clientContext(ctx, serverID)
	if err != nil {
		return nil, err
	}
	defer client.Close()

	infos, err := client.ReadDir(cleaned)
	if err != nil {
		return nil, mapFSError(err)
	}
	entries := make([]Entry, 0, len(infos))
	for _, info := range infos {
		name := info.Name()
		entryPath := cleaned
		if cleaned == "/" {
			entryPath = "/" + name
		} else {
			entryPath = cleaned + "/" + name
		}
		kind := "file"
		mime := ""
		if info.IsDir() {
			kind = "dir"
		} else {
			mime = MIME(name)
		}
		entries = append(entries, Entry{
			Name:    name,
			Path:    entryPath,
			Type:    kind,
			Size:    info.Size(),
			Mode:    info.Mode().String(),
			ModTime: info.ModTime().UTC().Format(time.RFC3339),
			Mime:    mime,
		})
	}
	return entries, nil
}

// Home returns the SSH user's home directory (the SFTP session's starting
// directory), e.g. /root for root rather than /home/root.
func (s *Service) Home(serverID string) (string, error) {
	return s.HomeContext(context.Background(), serverID)
}

func (s *Service) HomeContext(ctx context.Context, serverID string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	client, err := s.clientContext(ctx, serverID)
	if err != nil {
		return "", err
	}
	defer client.Close()
	home, err := client.Getwd()
	if err != nil {
		return "", mapFSError(err)
	}
	return home, nil
}

func (s *Service) Read(serverID, rawPath string) (string, error) {
	preview, err := s.Preview(serverID, rawPath)
	if err != nil {
		return "", err
	}
	return preview.Content, nil
}

func (s *Service) Preview(serverID, rawPath string) (Preview, error) {
	return s.PreviewContext(context.Background(), serverID, rawPath)
}

func (s *Service) PreviewContext(ctx context.Context, serverID, rawPath string) (Preview, error) {
	if err := ctx.Err(); err != nil {
		return Preview{}, err
	}
	cleaned, err := CleanPath(rawPath)
	if err != nil {
		return Preview{}, err
	}
	client, err := s.clientContext(ctx, serverID)
	if err != nil {
		return Preview{}, err
	}
	defer client.Close()

	info, err := client.Stat(cleaned)
	if err != nil {
		return Preview{}, mapFSError(err)
	}
	if info.IsDir() {
		return Preview{}, fmt.Errorf("not a file")
	}
	file, err := client.Open(cleaned)
	if err != nil {
		return Preview{}, mapFSError(err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxReadBytes+1))
	if err != nil {
		return Preview{}, err
	}
	truncated := int64(len(data)) > maxReadBytes
	if truncated {
		data = data[:maxReadBytes]
	}
	mime := DetectMIME(info.Name(), data)
	binary := !LooksLikeText(data)
	content := ""
	if !binary {
		content = string(data)
	}
	// Opening for write without O_TRUNC or O_CREATE touches nothing, and answers with the
	// server's real permission check (owner, group, ACLs, read-only mounts) for this SSH user.
	writable := false
	if err := ctx.Err(); err != nil {
		return Preview{}, err
	}
	if probe, err := client.OpenFile(cleaned, os.O_WRONLY); err == nil {
		writable = true
		_ = probe.Close()
	}
	return Preview{
		Path:      cleaned,
		Content:   content,
		Size:      info.Size(),
		Truncated: truncated,
		Mime:      mime,
		Binary:    binary,
		Writable:  writable,
	}, nil
}

func (s *Service) Write(serverID, rawPath string, content []byte) error {
	return s.WriteContext(context.Background(), serverID, rawPath, content)
}

func (s *Service) WriteContext(ctx context.Context, serverID, rawPath string, content []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cleaned, err := CleanPath(rawPath)
	if err != nil {
		return err
	}
	if cleaned == "/" {
		return fmt.Errorf("not a file")
	}
	if len(content) > 32<<20 {
		return fmt.Errorf("file too large")
	}
	client, err := s.clientContext(ctx, serverID)
	if err != nil {
		return err
	}
	defer client.Close()
	if err := ctx.Err(); err != nil {
		return err
	}

	file, err := client.OpenFile(cleaned, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return mapFSError(err)
	}
	defer file.Close()
	_, err = file.Write(content)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return mapFSError(err)
	}
	return mapFSError(file.Close())
}

func (s *Service) Create(serverID, rawPath string) error {
	return s.CreateContext(context.Background(), serverID, rawPath)
}

func (s *Service) CreateContext(ctx context.Context, serverID, rawPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cleaned, err := CleanPath(rawPath)
	if err != nil {
		return err
	}
	if cleaned == "/" {
		return fmt.Errorf("not a file")
	}
	client, err := s.clientContext(ctx, serverID)
	if err != nil {
		return err
	}
	defer client.Close()
	if err := ctx.Err(); err != nil {
		return err
	}
	file, err := client.OpenFile(cleaned, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return mapFSError(err)
	}
	return file.Close()
}

func (s *Service) Mkdir(serverID, rawPath string) error {
	return s.MkdirContext(context.Background(), serverID, rawPath)
}

func (s *Service) MkdirContext(ctx context.Context, serverID, rawPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cleaned, err := CleanPath(rawPath)
	if err != nil {
		return err
	}
	client, err := s.clientContext(ctx, serverID)
	if err != nil {
		return err
	}
	defer client.Close()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := client.Mkdir(cleaned); err != nil {
		return mapFSError(err)
	}
	return nil
}

func (s *Service) Rename(serverID, fromRaw, toRaw string) error {
	return s.RenameContext(context.Background(), serverID, fromRaw, toRaw)
}

func (s *Service) RenameContext(ctx context.Context, serverID, fromRaw, toRaw string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	from, err := CleanPath(fromRaw)
	if err != nil {
		return err
	}
	to, err := CleanPath(toRaw)
	if err != nil {
		return err
	}
	if from == "/" || to == "/" {
		return fmt.Errorf("invalid path")
	}
	client, err := s.clientContext(ctx, serverID)
	if err != nil {
		return err
	}
	defer client.Close()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := client.Rename(from, to); err != nil {
		return mapFSError(err)
	}
	return nil
}

func (s *Service) Delete(serverID, rawPath string) error {
	return s.DeleteContext(context.Background(), serverID, rawPath)
}

func (s *Service) DeleteContext(ctx context.Context, serverID, rawPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cleaned, err := CleanPath(rawPath)
	if err != nil {
		return err
	}
	if cleaned == "/" {
		return fmt.Errorf("refusing to delete root")
	}
	client, err := s.clientContext(ctx, serverID)
	if err != nil {
		return err
	}
	defer client.Close()
	info, err := client.Stat(cleaned)
	if err != nil {
		return mapFSError(err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if info.IsDir() {
		if err := client.RemoveDirectory(cleaned); err != nil {
			return mapFSError(err)
		}
		return nil
	}
	if err := client.Remove(cleaned); err != nil {
		return mapFSError(err)
	}
	return nil
}

func (s *Service) Download(serverID, rawPath string) (*sftp.File, os.FileInfo, *sftp.Client, error) {
	return s.DownloadContext(context.Background(), serverID, rawPath)
}

// DownloadContext closes only this operation's SFTP channel on cancellation.
// The callback stays registered until the caller's request context ends.
func (s *Service) DownloadContext(ctx context.Context, serverID, rawPath string) (*sftp.File, os.FileInfo, *sftp.Client, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, nil, err
	}
	cleaned, err := CleanPath(rawPath)
	if err != nil {
		return nil, nil, nil, err
	}
	client, err := s.clientContext(ctx, serverID)
	if err != nil {
		return nil, nil, nil, err
	}
	success := false
	defer func() {
		if !success {
			_ = client.Close()
		}
	}()
	if err := ctx.Err(); err != nil {
		return nil, nil, nil, err
	}
	info, err := client.Stat(cleaned)
	if err != nil {
		_ = client.Close()
		return nil, nil, nil, mapFSError(err)
	}
	if info.IsDir() {
		_ = client.Close()
		return nil, nil, nil, fmt.Errorf("not a file")
	}
	file, err := client.Open(cleaned)
	if err != nil {
		_ = client.Close()
		return nil, nil, nil, mapFSError(err)
	}
	success = true
	return file, info, client, nil
}

func mapFSError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, os.ErrNotExist) || os.IsNotExist(err) {
		return ErrNotFound
	}
	if os.IsPermission(err) {
		return ErrPermission
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "not exist"), strings.Contains(msg, "no such file"):
		return ErrNotFound
	case strings.Contains(msg, "permission denied"):
		return ErrPermission
	default:
		return fmt.Errorf("filesystem operation failed")
	}
}
