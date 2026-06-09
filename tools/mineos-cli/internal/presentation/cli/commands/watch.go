package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/freemancraft/mineos-sveltekit/tools/mineos-cli/internal/application/usecases"
)

const (
	updateRequestFile = "update-request.json"
	updateStatusFile  = "update-status.json"
)

// updateRequest mirrors update-request.json written by the MineOS web API.
type updateRequest struct {
	Channel     string `json:"channel"`     // "Stable" or "Preview"
	RequestedAt string `json:"requestedAt"` // RFC3339 UTC
	RequestedBy string `json:"requestedBy"`
}

// updateStatus mirrors update-status.json. Keys are case-sensitive and must
// stay present even when null, so finishedAt/error are pointers (encode as null).
type updateStatus struct {
	State       string  `json:"state"` // pending | in_progress | completed | failed
	Channel     string  `json:"channel"`
	Message     string  `json:"message"`
	RequestedAt string  `json:"requestedAt"`
	StartedAt   *string `json:"startedAt"`
	FinishedAt  *string `json:"finishedAt"`
	Error       *string `json:"error"`
}

func NewWatchCommand(loadConfig *usecases.LoadConfigUseCase) *cobra.Command {
	var interval int
	var once bool

	cmd := &cobra.Command{
		Use:   "watch",
		Short: "Watch for web-UI-initiated update requests and apply them",
		Long: `Run a long-lived host process that watches the shared data directory for
update requests written by the MineOS web UI.

The web API runs inside Docker and cannot run docker itself or write the host
.env file. Instead it drops an update-request.json marker into the shared data
directory. This command polls for that marker, applies the requested update
channel (Stable/Preview) to the host .env, runs the Docker stack update
(pull + graceful recreate), and writes update-status.json back so the API can
report progress.

With --once it processes a single pending request and exits; this is the mode
used by the path-triggered system service (systemd .path / launchd WatchPaths),
which launches the watcher only when the marker appears. If no request is
pending, --once is a clean no-op.

Without --once it runs as a foreground host process that keeps polling
(e.g. for manual use or under a non-systemd supervisor). Press Ctrl+C to stop.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()

			if interval <= 0 {
				interval = 5
			}

			cfg, err := loadConfig.Execute(cmd.Context())
			if err != nil {
				return err
			}
			dataDir := resolveDataDir(cfg, resolveEnvPath(cfg.EnvPath))

			if once {
				requestPath := filepath.Join(dataDir, updateRequestFile)
				if _, statErr := os.Stat(requestPath); statErr != nil {
					// No pending request: clean no-op (the path trigger fires on
					// any change in the data dir, including our own writes).
					return nil
				}
				return processUpdateRequest(cmd.Context(), loadConfig, dataDir, out)
			}

			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			fmt.Fprintf(out, "Watching for update requests in %s (every %ds). Press Ctrl+C to stop.\n", dataDir, interval)

			requestPath := filepath.Join(dataDir, updateRequestFile)

			// Process any request that arrived while the watcher was down.
			if _, statErr := os.Stat(requestPath); statErr == nil {
				if err := processUpdateRequest(ctx, loadConfig, dataDir, out); err != nil {
					fmt.Fprintf(out, "Update request failed: %v\n", err)
				}
			}

			ticker := time.NewTicker(time.Duration(interval) * time.Second)
			defer ticker.Stop()

			for {
				select {
				case <-ctx.Done():
					fmt.Fprintln(out, "\nWatcher stopped.")
					return nil
				case <-ticker.C:
					if _, statErr := os.Stat(requestPath); statErr != nil {
						continue
					}
					if err := processUpdateRequest(ctx, loadConfig, dataDir, out); err != nil {
						// A single failed request must not kill the watcher.
						fmt.Fprintf(out, "Update request failed: %v\n", err)
					}
				}
			}
		},
	}

	cmd.Flags().IntVar(&interval, "interval", 5, "Poll interval in seconds")
	cmd.Flags().BoolVar(&once, "once", false, "Process a single pending request and exit (used by the path-triggered service)")

	return cmd
}

// processUpdateRequest reads update-request.json, applies the requested channel
// to .env, runs the stack update, and writes update-status.json. It always
// deletes update-request.json afterwards so it isn't reprocessed. The returned
// error is informational; callers keep looping regardless.
func processUpdateRequest(ctx context.Context, loadConfig *usecases.LoadConfigUseCase, dataDir string, out io.Writer) error {
	requestPath := filepath.Join(dataDir, updateRequestFile)

	data, err := os.ReadFile(requestPath)
	if err != nil {
		return fmt.Errorf("reading %s: %w", updateRequestFile, err)
	}

	var req updateRequest
	if err := json.Unmarshal(data, &req); err != nil {
		// Bad request file: record failure, drop the file, don't crash.
		writeStatus(dataDir, updateStatus{
			State:       "failed",
			Message:     "Invalid update request",
			RequestedAt: "",
			StartedAt:   nil,
			FinishedAt:  ptr(nowUTC()),
			Error:       ptr(err.Error()),
		}, out)
		_ = os.Remove(requestPath)
		return fmt.Errorf("parsing %s: %w", updateRequestFile, err)
	}

	// Always remove the request file once we've taken ownership of it; the
	// status file records the outcome.
	defer func() { _ = os.Remove(requestPath) }()

	fmt.Fprintf(out, "Processing update request: channel=%s requestedBy=%s\n", req.Channel, req.RequestedBy)

	started := nowUTC()
	writeStatus(dataDir, updateStatus{
		State:       "in_progress",
		Channel:     req.Channel,
		Message:     "Pulling images and recreating containers",
		RequestedAt: req.RequestedAt,
		StartedAt:   ptr(started),
		FinishedAt:  nil,
		Error:       nil,
	}, out)

	if err := runChannelUpdate(ctx, loadConfig, req.Channel, out); err != nil {
		writeStatus(dataDir, updateStatus{
			State:       "failed",
			Channel:     req.Channel,
			Message:     "Update failed",
			RequestedAt: req.RequestedAt,
			StartedAt:   ptr(started),
			FinishedAt:  ptr(nowUTC()),
			Error:       ptr(err.Error()),
		}, out)
		return err
	}

	writeStatus(dataDir, updateStatus{
		State:       "completed",
		Channel:     req.Channel,
		Message:     "Update complete",
		RequestedAt: req.RequestedAt,
		StartedAt:   ptr(started),
		FinishedAt:  ptr(nowUTC()),
		Error:       nil,
	}, out)

	fmt.Fprintln(out, "Update complete.")
	return nil
}

// runChannelUpdate applies the channel->.env mapping, then runs the same
// pull + graceful recreate flow as `mineos stack update`.
func runChannelUpdate(ctx context.Context, loadConfig *usecases.LoadConfigUseCase, channel string, out io.Writer) error {
	var imageTag, prerelease string
	switch strings.ToLower(strings.TrimSpace(channel)) {
	case "stable":
		imageTag, prerelease = "latest", "false"
	case "preview":
		imageTag, prerelease = "preview", "true"
	default:
		return fmt.Errorf("unknown update channel %q (expected Stable or Preview)", channel)
	}

	// Load config to find the .env path, then write the channel selection.
	cfg, err := loadConfig.Execute(ctx)
	if err != nil {
		return err
	}
	envPath := resolveEnvPath(cfg.EnvPath)
	if err := setEnvFileValue(envPath, "MINEOS_IMAGE_TAG", imageTag); err != nil {
		return fmt.Errorf("setting MINEOS_IMAGE_TAG: %w", err)
	}
	if err := setEnvFileValue(envPath, "MINEOS_CLI_PRERELEASE_UPDATES", prerelease); err != nil {
		return fmt.Errorf("setting MINEOS_CLI_PRERELEASE_UPDATES: %w", err)
	}

	// Reload AFTER writing .env so compose picks up the new tag. Force
	// non-build mode for updates, matching `mineos stack update`.
	compose, cfg, err := loadComposeWithBuildOverride(ctx, loadConfig, false)
	if err != nil {
		return err
	}

	fmt.Fprintf(out, "Pulling images (%s)...\n", channel)
	if err := compose.run([]string{"pull"}); err != nil {
		return err
	}

	timeoutSeconds := effectiveShutdownTimeout(cfg, 0)
	if err := gracefulStop(ctx, loadConfig, compose, cfg, timeoutSeconds, false, out); err != nil {
		return err
	}

	fmt.Fprintln(out, "Recreating containers with new images...")
	return compose.run([]string{"up", "-d", "--force-recreate"})
}

// writeStatus atomically writes update-status.json into dataDir.
func writeStatus(dataDir string, status updateStatus, out io.Writer) {
	target := filepath.Join(dataDir, updateStatusFile)

	data, err := json.MarshalIndent(status, "", "  ")
	if err != nil {
		fmt.Fprintf(out, "Warning: failed to encode status: %v\n", err)
		return
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dataDir, updateStatusFile+".tmp-*")
	if err != nil {
		fmt.Fprintf(out, "Warning: failed to create status temp file: %v\n", err)
		return
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		fmt.Fprintf(out, "Warning: failed to write status: %v\n", err)
		return
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		fmt.Fprintf(out, "Warning: failed to close status temp file: %v\n", err)
		return
	}
	if err := os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		fmt.Fprintf(out, "Warning: failed to write status: %v\n", err)
	}
}

func nowUTC() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func ptr(s string) *string {
	return &s
}
