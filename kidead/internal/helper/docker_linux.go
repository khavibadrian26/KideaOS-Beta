// SPDX-License-Identifier: Apache-2.0

//go:build linux

package helper

import (
	"context"
	"errors"
	"fmt"
	"io"
	"kidead/internal/helperproto"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

const maxComposeOutputLen = 48 * 1024

func (e *LinuxExecutor) dockerBin() (string, error) {
	return resolveAbsBinary(e.DockerPath, "/usr/bin/docker", "/usr/local/bin/docker")
}

func (e *LinuxExecutor) appsDir() string {
	if strings.TrimSpace(e.AppsDir) != "" {
		return filepath.Clean(e.AppsDir)
	}
	return DefaultAppsDir
}

func truncateComposeOutput(raw []byte) string {
	s := string(raw)
	if len(s) <= maxComposeOutputLen {
		return s
	}
	return "...[terpotong]...\n" + s[len(s)-maxComposeOutputLen:]
}

func (e *LinuxExecutor) AppDockerStatus(ctx context.Context) (helperproto.AppDockerStatusData, error) {
	if e.DisableDocker {
		return helperproto.AppDockerStatusData{
			DockerAvailable:  false,
			ComposeAvailable: false,
			Detail:           "Akses Docker dinonaktifkan pada kidea-helper (--disable-docker)",
		}, nil
	}
	bin, err := e.dockerBin()
	if err != nil {
		return helperproto.AppDockerStatusData{
			DockerAvailable:  false,
			ComposeAvailable: false,
			Detail:           "Docker Engine belum terpasang",
		}, nil
	}
	verCmd := exec.CommandContext(ctx, bin, "compose", "version")
	verCmd.Env = cleanEnv()
	composeOK := verCmd.Run() == nil

	psCmd := exec.CommandContext(ctx, bin, "ps", "-a", "--format", "{{.Names}}\t{{.Image}}\t{{.State}}\t{{.Status}}\t{{.Ports}}\t{{.Label \"com.docker.compose.project\"}}")
	psCmd.Env = cleanEnv()
	out, psErr := psCmd.CombinedOutput()
	if psErr != nil {
		return helperproto.AppDockerStatusData{
			DockerAvailable:  false,
			ComposeAvailable: composeOK,
			Detail:           strings.TrimSpace(truncateComposeOutput(out)),
		}, nil
	}

	var containers []helperproto.DockerContainerInfo
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		for len(parts) < 6 {
			parts = append(parts, "")
		}
		containers = append(containers, helperproto.DockerContainerInfo{
			Name:    parts[0],
			Image:   parts[1],
			State:   parts[2],
			Status:  parts[3],
			Ports:   parts[4],
			Project: parts[5],
		})
	}
	return helperproto.AppDockerStatusData{
		DockerAvailable:  true,
		ComposeAvailable: composeOK,
		Containers:       containers,
	}, nil
}

func (e *LinuxExecutor) AppComposeExec(ctx context.Context, params helperproto.AppComposeExecParams) (helperproto.AppComposeExecResult, error) {
	if e.DisableDocker {
		return helperproto.AppComposeExecResult{}, errors.New("akses Docker App Store dinonaktifkan pada kidea-helper (--disable-docker)")
	}
	if err := helperproto.ValidateAppComposeExecParams(params); err != nil {
		return helperproto.AppComposeExecResult{}, err
	}
	bin, err := e.dockerBin()
	if err != nil {
		return helperproto.AppComposeExecResult{}, fmt.Errorf("docker tidak tersedia: %w", err)
	}

	appsRoot, err := os.OpenRoot(e.appsDir())
	if err != nil {
		return helperproto.AppComposeExecResult{}, fmt.Errorf("direktori aplikasi tidak dapat dibuka: %w", err)
	}
	defer appsRoot.Close()

	appDirInfo, err := appsRoot.Lstat(params.AppID)
	if err != nil || !appDirInfo.IsDir() {
		return helperproto.AppComposeExecResult{}, fmt.Errorf("folder aplikasi %s tidak ditemukan atau bukan direktori biasa", params.AppID)
	}
	appRoot, err := appsRoot.OpenRoot(params.AppID)
	if err != nil {
		return helperproto.AppComposeExecResult{}, fmt.Errorf("gagal membuka folder aplikasi %s: %w", params.AppID, err)
	}
	defer appRoot.Close()

	composeInfo, err := appRoot.Lstat("docker-compose.yml")
	if err != nil || !composeInfo.Mode().IsRegular() {
		return helperproto.AppComposeExecResult{}, errors.New("berkas docker-compose.yml tidak ditemukan atau bukan berkas biasa")
	}
	composeFile, err := appRoot.Open("docker-compose.yml")
	if err != nil {
		return helperproto.AppComposeExecResult{}, err
	}
	raw, readErr := io.ReadAll(io.LimitReader(composeFile, helperproto.MaxComposeYAMLBytes+1))
	_ = composeFile.Close()
	if readErr != nil {
		return helperproto.AppComposeExecResult{}, readErr
	}
	if err := helperproto.ValidateComposePolicy(string(raw)); err != nil {
		return helperproto.AppComposeExecResult{}, fmt.Errorf("kebijakan keamanan Compose ditolak: %w", err)
	}

	absAppDir := filepath.Join(e.appsDir(), params.AppID)
	absCompose := filepath.Join(absAppDir, "docker-compose.yml")
	args := []string{"compose", "-f", absCompose, "--project-name", params.AppID}
	if envInfo, envErr := appRoot.Lstat(".env"); envErr == nil && envInfo.Mode().IsRegular() {
		args = append(args, "--env-file", filepath.Join(absAppDir, ".env"))
	}

	switch params.Operation {
	case helperproto.ComposeOpPull:
		args = append(args, "pull")
	case helperproto.ComposeOpUp:
		args = append(args, "up", "-d")
		if params.RemoveOrphans {
			args = append(args, "--remove-orphans")
		}
	case helperproto.ComposeOpStart:
		args = append(args, "start")
	case helperproto.ComposeOpStop:
		args = append(args, "stop")
	case helperproto.ComposeOpRestart:
		args = append(args, "restart")
	case helperproto.ComposeOpDown:
		args = append(args, "down")
		if params.RemoveVolumes {
			args = append(args, "--volumes")
		}
		if params.RemoveOrphans {
			args = append(args, "--remove-orphans")
		}
	case helperproto.ComposeOpLogs:
		tail := params.TailLines
		if tail <= 0 {
			tail = 100
		}
		args = append(args, "logs", "--no-color", "--tail", strconv.Itoa(tail))
	default:
		return helperproto.AppComposeExecResult{}, fmt.Errorf("operasi compose tidak diizinkan: %q", params.Operation)
	}

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = absAppDir
	cmd.Env = cleanEnv()
	out, cmdErr := cmd.CombinedOutput()
	exitCode := 0
	if cmdErr != nil {
		var ee *exec.ExitError
		if errors.As(cmdErr, &ee) {
			exitCode = ee.ExitCode()
		} else {
			return helperproto.AppComposeExecResult{
				AppID:     params.AppID,
				Operation: params.Operation,
				ExitCode:  -1,
				Output:    truncateComposeOutput(out),
			}, cmdErr
		}
	}
	return helperproto.AppComposeExecResult{
		AppID:     params.AppID,
		Operation: params.Operation,
		ExitCode:  exitCode,
		Output:    truncateComposeOutput(out),
	}, nil
}
