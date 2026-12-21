package source

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"path"
	"strings"
	"time"

	"github.com/cloudsoda/go-smb2"

	"github.com/therealmaxo/BeamServ-UI/internal/form"
)

var networkDriveKind = kind{form.Kind{
	ID: "smb", Name: "Network drive", Icon: "hard-drive",
	Summary: "Windows share, NAS or router (SMB)",
	Help: []string{
		"Share the folder on your PC, NAS or router.",
		"The address of \\\\nas\\mods\\beamng is made up of the computer nas, the share mods and the folder beamng.",
		"Enter the name and password of an account that may read there.",
		"The machine running BeamServ-UI must be in the same network.",
	},
	Fields: []form.Field{
		{Key: "host", Label: "Computer", Type: form.Text, Icon: "server", Placeholder: "192.168.1.20"},
		{Key: "share", Label: "Share", Type: form.Text, Icon: "hard-drive", Placeholder: "mods"},
		{Key: "folder", Label: "Folder in it", Type: form.Text, Icon: "folder", Optional: true},
		{Key: "user", Label: "Name", Type: form.Text, Icon: "user", Optional: true},
		{Key: "password", Label: "Password", Type: form.Password, Icon: "lock", Optional: true},
	},
}, newNetworkDrive}

type networkDrive struct {
	address, share, folder string
	login                  smb2.NTLMInitiator
}

func newNetworkDrive(v form.Values) (Source, error) {
	address := strings.Trim(v["host"], `\/`)
	if _, _, err := net.SplitHostPort(address); err != nil {
		address = net.JoinHostPort(address, "445")
	}
	domain, user, hasDomain := strings.Cut(v["user"], `\`)
	if !hasDomain {
		domain, user = "", v["user"]
	}
	if user == "" {
		user = "Guest"
	}
	folder := path.Clean("/" + strings.ReplaceAll(v["folder"], `\`, "/"))[1:]
	return &networkDrive{address, strings.Trim(v["share"], `\/`), folder, smb2.NTLMInitiator{Domain: domain, User: user, Password: v["password"]}}, nil
}

// mount signs in. close ends the connection again.
func (n *networkDrive) mount(ctx context.Context) (files fs.FS, close func(), err error) {
	signIn, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(signIn, "tcp", n.address)
	if err != nil {
		return nil, nil, errUnreachable
	}
	login := n.login
	session, err := (&smb2.Dialer{Initiator: &login}).DialConn(signIn, conn, n.address)
	if err != nil {
		conn.Close()
		return nil, nil, errLogin
	}
	share, err := session.WithContext(signIn).Mount(n.share)
	if err != nil {
		session.Logoff()
		conn.Close()
		return nil, nil, Error("The share does not exist or may not be read")
	}
	close = func() {
		share.Umount()
		session.Logoff()
		conn.Close()
	}
	return share.WithContext(ctx).DirFS(n.folder), close, nil
}

func (n *networkDrive) Files(ctx context.Context) ([]File, error) {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	files, close, err := n.mount(ctx)
	if err != nil {
		return nil, err
	}
	defer close()
	return filesIn(ctx, files)
}

func (n *networkDrive) Open(ctx context.Context, f File, offset int64) (io.ReadCloser, error) {
	files, close, err := n.mount(ctx)
	if err != nil {
		return nil, errors.New("no connection") // worth another try
	}
	file, err := openAt(files, f.Path, offset)
	if err != nil {
		close()
		return nil, err
	}
	return &mounted{file, close}, nil
}

// mounted ends the connection together with the file.
type mounted struct {
	io.ReadCloser
	unmount func()
}

func (m *mounted) Close() error {
	err := m.ReadCloser.Close()
	m.unmount()
	return err
}
