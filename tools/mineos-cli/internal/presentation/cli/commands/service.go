package commands

import (
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/freemancraft/mineos-sveltekit/tools/mineos-cli/internal/application/usecases"
)

const (
	systemdUnitName  = "mineos-watch.service"
	systemdUnitPath  = "/etc/systemd/system/mineos-watch.service"
	systemdPathName  = "mineos-watch.path"
	systemdPathPath  = "/etc/systemd/system/mineos-watch.path"
	launchdLabel     = "net.mineos.watch"
	launchdPlistPath = "/Library/LaunchDaemons/net.mineos.watch.plist"
)

func NewServiceCommand(loadConfig *usecases.LoadConfigUseCase) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "service",
		Short: "Install the MineOS update watcher as a system service",
		Long: `Manage the MineOS update watcher as a system service.

On Linux this installs a systemd .path unit that triggers a oneshot service;
on macOS it installs a launchd WatchPaths daemon. The OS watches the shared
data directory for free and launches 'mineos watch --once' only when a web-UI
initiated update request appears, applying it and exiting. Nothing runs idle,
and the trigger survives reboots.`,
	}

	cmd.AddCommand(NewServiceInstallCommand(loadConfig))
	cmd.AddCommand(NewServiceUninstallCommand())
	cmd.AddCommand(NewServiceStatusCommand())

	return cmd
}

func renderSystemdService(execPath, workingDir, runUser string) string {
	var b strings.Builder
	b.WriteString("[Unit]\n")
	b.WriteString("Description=MineOS update watcher (applies a pending web-initiated update)\n")
	b.WriteString("After=docker.service network-online.target\n")
	b.WriteString("Wants=network-online.target\n")
	b.WriteString("\n")
	b.WriteString("[Service]\n")
	b.WriteString("Type=oneshot\n")
	b.WriteString(fmt.Sprintf("ExecStart=%s watch --once\n", execPath))
	b.WriteString(fmt.Sprintf("WorkingDirectory=%s\n", workingDir))
	if runUser != "" {
		b.WriteString(fmt.Sprintf("User=%s\n", runUser))
	}
	return b.String()
}

func renderSystemdPath(dataDir string) string {
	markerPath := filepath.Join(dataDir, updateRequestFile)
	var b strings.Builder
	b.WriteString("[Unit]\n")
	b.WriteString("Description=Watch for MineOS web-initiated update requests\n")
	b.WriteString("\n")
	b.WriteString("[Path]\n")
	b.WriteString(fmt.Sprintf("PathExists=%s\n", markerPath))
	b.WriteString(fmt.Sprintf("Unit=%s\n", systemdUnitName))
	b.WriteString("\n")
	b.WriteString("[Install]\n")
	b.WriteString("WantedBy=multi-user.target\n")
	return b.String()
}

func renderLaunchdPlist(label, execPath, workingDir, dataDir string) string {
	logPath := filepath.Join(workingDir, "mineos-watch.log")
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	b.WriteString("<!DOCTYPE plist PUBLIC \"-//Apple//DTD PLIST 1.0//EN\" \"http://www.apple.com/DTDs/PropertyList-1.0.dtd\">\n")
	b.WriteString("<plist version=\"1.0\">\n")
	b.WriteString("<dict>\n")
	b.WriteString("  <key>Label</key>\n")
	b.WriteString(fmt.Sprintf("  <string>%s</string>\n", label))
	b.WriteString("  <key>ProgramArguments</key>\n")
	b.WriteString("  <array>\n")
	b.WriteString(fmt.Sprintf("    <string>%s</string>\n", execPath))
	b.WriteString("    <string>watch</string>\n")
	b.WriteString("    <string>--once</string>\n")
	b.WriteString("  </array>\n")
	b.WriteString("  <key>WorkingDirectory</key>\n")
	b.WriteString(fmt.Sprintf("  <string>%s</string>\n", workingDir))
	b.WriteString("  <key>WatchPaths</key>\n")
	b.WriteString("  <array>\n")
	b.WriteString(fmt.Sprintf("    <string>%s</string>\n", dataDir))
	b.WriteString("  </array>\n")
	b.WriteString("  <key>StandardOutPath</key>\n")
	b.WriteString(fmt.Sprintf("  <string>%s</string>\n", logPath))
	b.WriteString("  <key>StandardErrorPath</key>\n")
	b.WriteString(fmt.Sprintf("  <string>%s</string>\n", logPath))
	b.WriteString("</dict>\n")
	b.WriteString("</plist>\n")
	return b.String()
}

func resolveExecPath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(exe)
	if err != nil {
		abs = exe
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	return abs, nil
}

func defaultRunUser() string {
	name := strings.TrimSpace(os.Getenv("SUDO_USER"))
	if name == "" {
		if u, err := user.Current(); err == nil {
			name = strings.TrimSpace(u.Username)
		}
	}
	if name == "root" {
		return ""
	}
	return name
}

func NewServiceInstallCommand(loadConfig *usecases.LoadConfigUseCase) *cobra.Command {
	var runUser string

	cmd := &cobra.Command{
		Use:   "install",
		Short: "Install the watcher as a systemd service (Linux) or launchd daemon (macOS)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()

			execPath, err := resolveExecPath()
			if err != nil {
				return err
			}

			cfg, err := loadConfig.Execute(cmd.Context())
			if err != nil {
				return err
			}
			envPath := resolveEnvPath(cfg.EnvPath)
			workingDir := filepath.Dir(envPath)
			dataDir := resolveDataDir(cfg, envPath)

			if runUser == "" {
				runUser = defaultRunUser()
			}

			switch runtime.GOOS {
			case "linux":
				service := renderSystemdService(execPath, workingDir, runUser)
				pathUnit := renderSystemdPath(dataDir)
				if os.Geteuid() == 0 {
					if err := os.WriteFile(systemdUnitPath, []byte(service), 0o644); err != nil {
						return fmt.Errorf("writing %s: %w", systemdUnitPath, err)
					}
					if err := os.WriteFile(systemdPathPath, []byte(pathUnit), 0o644); err != nil {
						return fmt.Errorf("writing %s: %w", systemdPathPath, err)
					}
					if err := runCmd(cmd, "systemctl", "daemon-reload"); err != nil {
						return err
					}
					if err := runCmd(cmd, "systemctl", "enable", "--now", systemdPathName); err != nil {
						return err
					}
					fmt.Fprintf(out, "Installed and started %s.\n", systemdPathName)
					fmt.Fprintf(out, "Check status with: systemctl status %s\n", systemdPathName)
					return nil
				}
				fmt.Fprintln(out, "Root privileges are required to install the systemd units.")
				fmt.Fprintf(out, "Save the following oneshot service to %s:\n\n", systemdUnitPath)
				fmt.Fprint(out, service)
				fmt.Fprintf(out, "\nSave the following path unit to %s:\n\n", systemdPathPath)
				fmt.Fprint(out, pathUnit)
				fmt.Fprintln(out, "\nThen run:")
				fmt.Fprintf(out, "  sudo tee %s > /dev/null <<'EOF'\n", systemdUnitPath)
				fmt.Fprint(out, service)
				fmt.Fprintln(out, "EOF")
				fmt.Fprintf(out, "  sudo tee %s > /dev/null <<'EOF'\n", systemdPathPath)
				fmt.Fprint(out, pathUnit)
				fmt.Fprintln(out, "EOF")
				fmt.Fprintf(out, "  sudo systemctl daemon-reload && sudo systemctl enable --now %s\n", systemdPathName)
				return nil
			case "darwin":
				plist := renderLaunchdPlist(launchdLabel, execPath, workingDir, dataDir)
				if os.Geteuid() == 0 {
					if err := os.WriteFile(launchdPlistPath, []byte(plist), 0o644); err != nil {
						return fmt.Errorf("writing %s: %w", launchdPlistPath, err)
					}
					_ = os.Chown(launchdPlistPath, 0, 0)
					if err := runCmd(cmd, "launchctl", "load", "-w", launchdPlistPath); err != nil {
						return err
					}
					fmt.Fprintf(out, "Installed and loaded %s.\n", launchdLabel)
					fmt.Fprintf(out, "Check status with: launchctl print system/%s\n", launchdLabel)
					return nil
				}
				fmt.Fprintln(out, "Root privileges are required to install the launchd daemon.")
				fmt.Fprintf(out, "Save the following plist to %s:\n\n", launchdPlistPath)
				fmt.Fprint(out, plist)
				fmt.Fprintln(out, "\nThen run:")
				fmt.Fprintf(out, "  sudo tee %s > /dev/null <<'EOF'\n", launchdPlistPath)
				fmt.Fprint(out, plist)
				fmt.Fprintln(out, "EOF")
				fmt.Fprintf(out, "  sudo chown root:wheel %s\n", launchdPlistPath)
				fmt.Fprintf(out, "  sudo launchctl load -w %s\n", launchdPlistPath)
				return nil
			default:
				fmt.Fprintf(out, "Automatic service install is not supported on %s.\n", runtime.GOOS)
				fmt.Fprintln(out, "Run 'mineos watch' manually, e.g. under a process supervisor.")
				return nil
			}
		},
	}

	cmd.Flags().StringVar(&runUser, "user", "", "User to run the systemd service as (Linux only; defaults to the invoking user)")

	return cmd
}

func NewServiceUninstallCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "uninstall",
		Short: "Remove the installed watcher service",
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()

			switch runtime.GOOS {
			case "linux":
				if os.Geteuid() == 0 {
					_ = runCmd(cmd, "systemctl", "disable", "--now", systemdPathName)
					if err := os.Remove(systemdPathPath); err != nil && !os.IsNotExist(err) {
						return fmt.Errorf("removing %s: %w", systemdPathPath, err)
					}
					if err := os.Remove(systemdUnitPath); err != nil && !os.IsNotExist(err) {
						return fmt.Errorf("removing %s: %w", systemdUnitPath, err)
					}
					if err := runCmd(cmd, "systemctl", "daemon-reload"); err != nil {
						return err
					}
					fmt.Fprintf(out, "Removed %s and %s.\n", systemdPathName, systemdUnitName)
					return nil
				}
				fmt.Fprintln(out, "Root privileges are required to remove the systemd units. Run:")
				fmt.Fprintf(out, "  sudo systemctl disable --now %s\n", systemdPathName)
				fmt.Fprintf(out, "  sudo rm -f %s %s\n", systemdPathPath, systemdUnitPath)
				fmt.Fprintln(out, "  sudo systemctl daemon-reload")
				return nil
			case "darwin":
				if os.Geteuid() == 0 {
					_ = runCmd(cmd, "launchctl", "unload", launchdPlistPath)
					if err := os.Remove(launchdPlistPath); err != nil && !os.IsNotExist(err) {
						return fmt.Errorf("removing %s: %w", launchdPlistPath, err)
					}
					fmt.Fprintf(out, "Removed %s.\n", launchdLabel)
					return nil
				}
				fmt.Fprintln(out, "Root privileges are required to remove the launchd daemon. Run:")
				fmt.Fprintf(out, "  sudo launchctl unload %s\n", launchdPlistPath)
				fmt.Fprintf(out, "  sudo rm -f %s\n", launchdPlistPath)
				return nil
			default:
				fmt.Fprintf(out, "No service install is supported on %s; nothing to remove.\n", runtime.GOOS)
				return nil
			}
		},
	}
}

func NewServiceStatusCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the watcher service status",
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()

			switch runtime.GOOS {
			case "linux":
				_ = runCmd(cmd, "systemctl", "status", systemdPathName, systemdUnitName)
				return nil
			case "darwin":
				_ = runCmd(cmd, "launchctl", "print", "system/"+launchdLabel)
				return nil
			default:
				fmt.Fprintf(out, "No service install is supported on %s.\n", runtime.GOOS)
				return nil
			}
		},
	}
}

func runCmd(cmd *cobra.Command, name string, args ...string) error {
	c := exec.CommandContext(cmd.Context(), name, args...)
	c.Stdout = cmd.OutOrStdout()
	c.Stderr = cmd.ErrOrStderr()
	return c.Run()
}
