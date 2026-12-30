// SPDX-License-Identifier: Apache-2.0

package helperproto

import (
	"strings"
	"testing"
)

func TestDecodeAppDockerAndComposeExec(t *testing.T) {
	req, err := DecodeAndValidateRequest(strings.NewReader(`{"action":"app.docker.status"}`))
	if err != nil || req.Action != ActionAppDockerStatus {
		t.Fatalf("unexpected app.docker.status decode: %+v %v", req, err)
	}

	req, err = DecodeAndValidateRequest(strings.NewReader(`{"action":"app.compose.exec","params":{"appId":"immich","operation":"up","removeOrphans":true}}`))
	if err != nil || req.AppComposeExec == nil || req.AppComposeExec.AppID != "immich" || req.AppComposeExec.Operation != ComposeOpUp {
		t.Fatalf("unexpected app.compose.exec decode: %+v %v", req, err)
	}
	if got := SummarizeParams(req); got != "app=immich op=up" {
		t.Fatalf("unexpected summary: %q", got)
	}

	badPayloads := []string{
		`{"action":"app.compose.exec"}`,
		`{"action":"app.compose.exec","params":{"appId":"../etc","operation":"up"}}`,
		`{"action":"app.compose.exec","params":{"appId":"immich","operation":"exec"}}`,
		`{"action":"app.compose.exec","params":{"appId":"immich","operation":"up","removeVolumes":true}}`,
		`{"action":"app.compose.exec","params":{"appId":"immich","operation":"logs","tailLines":999}}`,
		`{"action":"app.compose.exec","params":{"appId":"immich","operation":"stop","unknown":true}}`,
	}
	for _, p := range badPayloads {
		if _, err := DecodeAndValidateRequest(strings.NewReader(p)); err == nil {
			t.Fatalf("expected invalid request rejected: %s", p)
		}
	}
}

func TestValidateComposePolicy(t *testing.T) {
	safe := `
services:
  web:
    image: nginx:1.27-alpine
    restart: unless-stopped
    ports:
      - "127.0.0.1:8080:80"
    volumes:
      - /DATA/AppData/demo/html:/usr/share/nginx/html:ro
      - demo-cache:/var/cache/nginx
`
	if err := ValidateComposePolicy(safe); err != nil {
		t.Fatalf("expected safe compose allowed, got: %v", err)
	}

	rejected := map[string]string{
		"privileged": `
services:
  a:
    image: busybox
    privileged: true
`,
		"network_host": `
services:
  a:
    image: busybox
    network_mode: host
`,
		"pid_host": `
services:
  a:
    image: busybox
    pid: host
`,
		"cap_sys_admin": `
services:
  a:
    image: busybox
    cap_add: [SYS_ADMIN]
`,
		"devices": `
services:
  a:
    image: busybox
    devices: ["/dev/sda:/dev/sda"]
`,
		"docker_sock": `
services:
  a:
    image: busybox
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
`,
		"host_root": `
services:
  a:
    image: busybox
    volumes:
      - /:/host
`,
		"host_etc": `
services:
  a:
    image: busybox
    volumes:
      - /etc:/mnt/etc:ro
`,
		"kidea_state": `
services:
  a:
    image: busybox
    volumes:
      - /var/lib/kidea/kidea.db:/tmp/kidea.db
`,
		"long_bind_sensitive": `
services:
  a:
    image: busybox
    volumes:
      - type: bind
        source: /proc
        target: /hostproc
`,
	}
	for name, yml := range rejected {
		if err := ValidateComposePolicy(yml); err == nil {
			t.Fatalf("expected policy rejection for %s", name)
		}
	}
}
