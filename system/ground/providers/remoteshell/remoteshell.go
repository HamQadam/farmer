// File: system/ground/providers/remoteshell/remoteshell.go
package remoteshell

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"

	"farmer/internal/logger"
	"farmer/system/ground/models"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// RemoteShellProvider implements ground.Provider for SSH-based interactions.
// It handles both command execution (via SSH sessions) and file operations (via SFTP).
type RemoteShellProvider struct {
	client     *ssh.Client
	sftpClient *sftp.Client
}

// Type returns the ground type.
func (rsp *RemoteShellProvider) Type() models.Type {
	return models.RemoteShell
}

// Initialize establishes the SSH connection and opens an SFTP session.
// It expects Connection details in the Ground model:
// - host (string)
// - port (int or string)
// - user (string)
// - password (string, optional)
// - private_key_path (string, optional)
func (rsp *RemoteShellProvider) Initialize(g *models.Ground) error {
	logger.Info("RemoteShell: Initializing connection...", "ground", g.Name)

	host, _ := g.Connection["host"].(string)
	port := "22"
	if p, ok := g.Connection["port"]; ok {
		port = fmt.Sprintf("%v", p)
	}
	user, _ := g.Connection["user"].(string)
	pass, _ := g.Connection["password"].(string)
	keyPath, _ := g.Connection["private_key_path"].(string)

	if host == "" || user == "" {
		return fmt.Errorf("host and user are required for remote_shell")
	}

	authMethods := []ssh.AuthMethod{}

	// Priority 1: Private Key
	if keyPath != "" {
		key, err := os.ReadFile(keyPath)
		if err != nil {
			logger.Warn("RemoteShell: Failed to read private key", "path", keyPath, "error", err)
		} else {
			signer, err := ssh.ParsePrivateKey(key)
			if err != nil {
				return fmt.Errorf("failed to parse private key: %w", err)
			}
			authMethods = append(authMethods, ssh.PublicKeys(signer))
		}
	}

	// Priority 2: Password
	if pass != "" {
		authMethods = append(authMethods, ssh.Password(pass))
	}

	if len(authMethods) == 0 {
		return fmt.Errorf("no valid authentication method provided (password or private_key_path)")
	}

	// FIX: Changed from &ssh.Config to &ssh.ClientConfig
	sshConfig := &ssh.ClientConfig{
		User:            user,
		Auth:            authMethods,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // Note: For production, use KnownHosts
		Timeout:         10 * time.Second,
	}

	addr := net.JoinHostPort(host, port)
	client, err := ssh.Dial("tcp", addr, sshConfig)
	if err != nil {
		return fmt.Errorf("failed to dial ssh: %w", err)
	}

	// Start SFTP subsystem immediately
	sftpClient, err := sftp.NewClient(client)
	if err != nil {
		client.Close()
		return fmt.Errorf("failed to start sftp subsystem: %w", err)
	}

	rsp.client = client
	rsp.sftpClient = sftpClient
	
	// اگر مسیر با ~ شروع شده بود، آن را با Home Directory جایگزین کن (Simple Expansion)
	if len(g.Path) > 1 && g.Path[:2] == "~/" {
		wd, err := sftpClient.Getwd() // معمولاً هنگام لاگین در Home هستیم
		if err == nil {
			g.Path = filepath.Join(wd, g.Path[2:])
		}
	}

	// تلاش برای ساخت پوشه ریموت (mkdir -p)
	// این کار باعث می‌شود اگر پوشه وجود نداشت، ساخته شود و در Validate به خطا نخورید
	if err := sftpClient.MkdirAll(g.Path); err != nil {
		logger.Warn("RemoteShell: Could not auto-create remote directory (Validate might fail).", "path", g.Path, "error", err)
	}

	logger.Info("RemoteShell: Connected successfully.", "ground", g.Name, "remote_path", g.Path)
	return nil
}

// Validate checks if the connection works and the base path exists.
func (rsp *RemoteShellProvider) Validate(g *models.Ground) error {
	if rsp.client == nil || rsp.sftpClient == nil {
		return fmt.Errorf("connection not initialized")
	}

	// Check if we can stat the remote path
	info, err := rsp.sftpClient.Stat(g.Path)
	if err != nil {
		return fmt.Errorf("failed to access remote path '%s': %w", g.Path, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("remote path '%s' is not a directory", g.Path)
	}

	return nil
}

// GetPath returns the remote base path.
func (rsp *RemoteShellProvider) GetPath(g *models.Ground) (string, error) {
	return g.Path, nil
}

// ExecuteCommand runs a shell command on the remote server.
func (rsp *RemoteShellProvider) ExecuteCommand(g *models.Ground, command string, args ...string) (string, error) {
	if rsp.client == nil {
		return "", fmt.Errorf("ssh client not connected")
	}

	session, err := rsp.client.NewSession()
	if err != nil {
		return "", fmt.Errorf("failed to create ssh session: %w", err)
	}
	defer session.Close()

	// Combine command and args
	fullCmd := command
	if len(args) > 0 {
		// Simple space join; in a real shell, might need escaping
		for _, arg := range args {
			fullCmd += " " + arg
		}
	}

	// Important: Run command inside the Ground's path
	// We wrap it in a subshell to change directory first
	finalCmd := fmt.Sprintf("cd %s && %s", g.Path, fullCmd)

	logger.Debug("RemoteShell: Executing command.", "cmd", finalCmd)

	var b bytes.Buffer
	session.Stdout = &b
	session.Stderr = &b // Combine output for now

	if err := session.Run(finalCmd); err != nil {
		return b.String(), fmt.Errorf("remote command failed: %w", err)
	}

	return b.String(), nil
}

// --- File System Operations (Implementing via SFTP) ---

func (rsp *RemoteShellProvider) ListFiles(g *models.Ground, relativePath string) ([]models.FileInfo, error) {
	fullPath := filepath.Join(g.Path, relativePath)
	// Note: on Windows local machine + Linux remote, filepath.Join might use backslash.
	// SFTP requires forward slash.
	fullPath = filepath.ToSlash(fullPath)

	infos, err := rsp.sftpClient.ReadDir(fullPath)
	if err != nil {
		return nil, err
	}

	var files []models.FileInfo
	for _, info := range infos {
		files = append(files, models.FileInfo{
			Name:    info.Name(),
			Size:    info.Size(),
			IsDir:   info.IsDir(),
			ModTime: info.ModTime(),
		})
	}
	return files, nil
}

func (rsp *RemoteShellProvider) ReadFile(g *models.Ground, relativePath string) ([]byte, error) {
	fullPath := filepath.ToSlash(filepath.Join(g.Path, relativePath))

	f, err := rsp.sftpClient.Open(fullPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	return io.ReadAll(f)
}

func (rsp *RemoteShellProvider) WriteFile(g *models.Ground, relativePath string, data []byte) error {
	fullPath := filepath.ToSlash(filepath.Join(g.Path, relativePath))

	f, err := rsp.sftpClient.Create(fullPath)
	if err != nil {
		return err
	}
	defer f.Close()

	_, err = f.Write(data)
	return err
}

func (rsp *RemoteShellProvider) StatFile(g *models.Ground, relativePath string) (models.FileInfo, error) {
	fullPath := filepath.ToSlash(filepath.Join(g.Path, relativePath))
	info, err := rsp.sftpClient.Stat(fullPath)
	if err != nil {
		return models.FileInfo{}, err
	}
	return models.FileInfo{
		Name:    info.Name(),
		Size:    info.Size(),
		IsDir:   info.IsDir(),
		ModTime: info.ModTime(),
	}, nil
}

func (rsp *RemoteShellProvider) Mkdir(g *models.Ground, relativePath string) error {
	fullPath := filepath.ToSlash(filepath.Join(g.Path, relativePath))
	// MkdirAll does "mkdir -p" behavior
	return rsp.sftpClient.MkdirAll(fullPath)
}

func (rsp *RemoteShellProvider) Rm(g *models.Ground, relativePath string, recursive bool) error {
	fullPath := filepath.ToSlash(filepath.Join(g.Path, relativePath))

	// SFTP doesn't have a simple "RemoveAll".
	// If recursive is true, we might need a helper walker.
	// For now, let's implement basic Remove (files) and RemoveDirectory (empty dirs).
	// A proper recursive remove over SFTP is complex (walk, delete files, delete dirs).

	if recursive {
		// Simplify: Try to exec "rm -rf" via SSH if SFTP gets complicated?
		// Or implement a simple walker.
		// Let's rely on SSH command for reliability/speed of recursive delete.
		_, err := rsp.ExecuteCommand(g, "rm", "-rf", relativePath)
		return err
	}

	// Non-recursive
	info, err := rsp.sftpClient.Stat(fullPath)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return rsp.sftpClient.RemoveDirectory(fullPath)
	}
	return rsp.sftpClient.Remove(fullPath)
}

func (rsp *RemoteShellProvider) Teardown(g *models.Ground) error {
	logger.Info("RemoteShell: Tearing down connection.", "ground", g.Name)
	if rsp.sftpClient != nil {
		rsp.sftpClient.Close()
	}
	if rsp.client != nil {
		rsp.client.Close()
	}
	return nil
}
