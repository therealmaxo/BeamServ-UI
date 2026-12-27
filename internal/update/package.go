package update

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// packageKind tells whether this program came as a package that it can renew: deb, rpm or nothing.
func packageKind() string {
	path, err := ownFile()
	if err != nil || runtime.GOOS != "linux" || !have("pkexec") {
		return ""
	}
	switch {
	case exec.Command("dpkg-query", "-S", path).Run() == nil:
		return "deb"
	case exec.Command("rpm", "-qf", path).Run() == nil:
		return "rpm"
	}
	return ""
}

func have(program string) bool {
	_, err := exec.LookPath(program)
	return err == nil
}

// installPackage hands a package to the package manager. The system asks for the password in a window of its own.
func installPackage(ctx context.Context, kind string, content []byte) error {
	dir, err := os.MkdirTemp("", "beamserv-ui-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "beamserv-ui-app."+kind)
	if err := os.WriteFile(file, content, 0o600); err != nil {
		return err
	}
	out, err := exec.CommandContext(ctx, "pkexec", installCommand(kind, file)...).CombinedOutput()
	var failed *exec.ExitError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &failed) && (failed.ExitCode() == 126 || failed.ExitCode() == 127): // see man pkexec
		return errors.New("The installation was not confirmed")
	}
	return errors.New("The package could not be installed: " + lastLine(out))
}

func installCommand(kind, file string) []string {
	switch {
	case kind == "deb":
		return []string{"apt-get", "install", "-y", "-o", "DPkg::Lock::Timeout=120", file}
	case have("dnf"):
		return []string{"dnf", "install", "-y", file}
	case have("zypper"):
		return []string{"zypper", "--non-interactive", "install", "--allow-unsigned-rpm", file}
	}
	return []string{"rpm", "-U", file}
}
