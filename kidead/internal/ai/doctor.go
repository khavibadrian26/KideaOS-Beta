// SPDX-License-Identifier: Apache-2.0

package ai

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"kidead/internal/apps"
	"kidead/internal/fleet"
	"kidead/internal/system"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Config struct {
	Provider  string `json:"provider"`  // auto, gemini, openai, ollama
	APIKey    string `json:"apiKey"`    // masked when returned unless updated
	HasAPIKey bool   `json:"hasApiKey"` // UI indicator
	Model     string `json:"model"`
	OllamaURL string `json:"ollamaUrl"`
	OpenAIURL string `json:"openaiUrl"`
}

type Finding struct {
	ID                  string `json:"id"`
	Severity            string `json:"severity"` // info, warning, critical
	Category            string `json:"category"` // Memory, Storage, Services, Fleet, Security
	Title               string `json:"title"`
	BeginnerExplanation string `json:"beginnerExplanation"`
	TechnicalRootCause  string `json:"technicalRootCause"`
	RecommendedFix      string `json:"recommendedFix"`
	ActionID            string `json:"actionId,omitempty"`
	ActionLabel         string `json:"actionLabel,omitempty"`
}

type DiagnosisReport struct {
	GeneratedAt string    `json:"generatedAt"`
	EngineUsed  string    `json:"engineUsed"`
	HealthScore int       `json:"healthScore"`
	Summary     string    `json:"summary"`
	Findings    []Finding `json:"findings"`
}

type ChatResponse struct {
	Reply      string `json:"reply"`
	EngineUsed string `json:"engineUsed"`
	Timestamp  string `json:"timestamp"`
}

type Doctor struct {
	mu       sync.RWMutex
	filePath string
	cfg      Config
	client   *http.Client
}

func NewDoctor(dataDir string) *Doctor {
	d := &Doctor{
		filePath: filepath.Join(dataDir, "ai_config.json"),
		cfg: Config{
			Provider:  "auto",
			Model:     "gemini-2.5-flash",
			OllamaURL: "http://127.0.0.1:11434",
			OpenAIURL: "https://api.openai.com/v1/chat/completions",
		},
		client: &http.Client{Timeout: 25 * time.Second},
	}
	d.load()
	return d
}

func (d *Doctor) load() {
	data, err := os.ReadFile(d.filePath)
	if err != nil {
		return
	}
	var saved Config
	if err := json.Unmarshal(data, &saved); err == nil {
		if saved.Provider != "" {
			d.cfg.Provider = saved.Provider
		}
		if saved.Model != "" {
			d.cfg.Model = saved.Model
		}
		if saved.OllamaURL != "" {
			d.cfg.OllamaURL = saved.OllamaURL
		}
		if saved.OpenAIURL != "" {
			d.cfg.OpenAIURL = saved.OpenAIURL
		}
		if saved.APIKey != "" {
			d.cfg.APIKey = saved.APIKey
		}
	}
}

// Reload re-reads ai_config.json from disk (e.g. after full-server restore) under the write mutex.
func (d *Doctor) Reload() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	data, err := os.ReadFile(d.filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var saved Config
	if err := json.Unmarshal(data, &saved); err != nil {
		return fmt.Errorf("ai_config.json tidak valid: %w", err)
	}
	next := Config{
		Provider:  "auto",
		Model:     "gemini-2.5-flash",
		OllamaURL: "http://127.0.0.1:11434",
		OpenAIURL: "https://api.openai.com/v1/chat/completions",
	}
	if saved.Provider != "" {
		next.Provider = saved.Provider
	}
	if saved.Model != "" {
		next.Model = saved.Model
	}
	if saved.OllamaURL != "" {
		next.OllamaURL = strings.TrimRight(saved.OllamaURL, "/")
	}
	if saved.OpenAIURL != "" {
		next.OpenAIURL = saved.OpenAIURL
	}
	if saved.APIKey != "" {
		next.APIKey = strings.TrimSpace(saved.APIKey)
	}
	d.cfg = next
	return nil
}

func (d *Doctor) saveLocked() {
	toSave := d.cfg
	toSave.HasAPIKey = toSave.APIKey != ""
	data, err := json.MarshalIndent(toSave, "", "  ")
	if err == nil {
		_ = os.WriteFile(d.filePath, data, 0o600)
	}
}

func (d *Doctor) GetConfig() Config {
	d.mu.RLock()
	defer d.mu.RUnlock()
	cp := d.cfg
	cp.HasAPIKey = cp.APIKey != ""
	if cp.APIKey != "" {
		cp.APIKey = "••••••••"
	}
	return cp
}

func (d *Doctor) UpdateConfig(in Config) Config {
	d.mu.Lock()
	defer d.mu.Unlock()
	if in.Provider != "" {
		d.cfg.Provider = in.Provider
	}
	if in.Model != "" {
		d.cfg.Model = in.Model
	}
	if in.OllamaURL != "" {
		d.cfg.OllamaURL = strings.TrimRight(in.OllamaURL, "/")
	}
	if in.OpenAIURL != "" {
		d.cfg.OpenAIURL = in.OpenAIURL
	}
	if in.APIKey != "" && !strings.HasPrefix(in.APIKey, "••••") {
		d.cfg.APIKey = strings.TrimSpace(in.APIKey)
	}
	d.saveLocked()
	cp := d.cfg
	cp.HasAPIKey = cp.APIKey != ""
	if cp.APIKey != "" {
		cp.APIKey = "••••••••"
	}
	return cp
}

// Diagnose builds an instant real-time analysis from live metrics, apps, logs & fleet nodes.
func (d *Doctor) Diagnose(m system.SystemMetrics, appList []apps.AppItem, nodes []fleet.ServerNode, logs []system.LogEntry) DiagnosisReport {
	var findings []Finding

	if m.MemPercent >= 80 {
		sev := "warning"
		if m.MemPercent >= 90 {
			sev = "critical"
		}
		findings = append(findings, Finding{
			ID:                  "ram-pressure",
			Severity:            sev,
			Category:            "Memory",
			Title:               fmt.Sprintf("High memory utilization (%.1f%% used)", m.MemPercent),
			BeginnerExplanation: "Memori (RAM) server mendekati kapasitas penuh. Layanan berisiko mengalami OOM jika beban meningkat.",
			TechnicalRootCause:  fmt.Sprintf("Used %.2f GB / %.2f GB physical memory (free: %.2f GB).", float64(m.MemUsedBytes)/1e9, float64(m.MemTotalBytes)/1e9, float64(m.MemFreeBytes)/1e9),
			RecommendedFix:      "Terapkan batas memori container (mem_limit), aktifkan ZRAM swap di KIDEA OS, atau hentikan container non-kritis.",
			ActionID:            "optimize_memory",
			ActionLabel:         "Apply Low-Memory Profile",
		})
	} else {
		findings = append(findings, Finding{
			ID:                  "ram-healthy",
			Severity:            "info",
			Category:            "Memory",
			Title:               fmt.Sprintf("Memory utilization healthy (%.1f%% used)", m.MemPercent),
			BeginnerExplanation: "Kapasitas RAM tersedia memadai untuk beban kerja container dan storage.",
			TechnicalRootCause:  fmt.Sprintf("Available memory: %.2f GB.", float64(m.MemFreeBytes)/1e9),
			RecommendedFix:      "Tidak diperlukan tindakan.",
		})
	}

	for _, disk := range m.Disks {
		if disk.UsedPercent >= 80 {
			sev := "warning"
			if disk.UsedPercent >= 92 {
				sev = "critical"
			}
			findings = append(findings, Finding{
				ID:                  "disk-" + disk.MountPoint,
				Severity:            sev,
				Category:            "Storage",
				Title:               fmt.Sprintf("Volume %s space running low (%.1f%%)", disk.MountPoint, disk.UsedPercent),
				BeginnerExplanation: "Ruang penyimpanan tinggal sedikit. Database dan log sistem membutuhkan ruang bebas untuk penulisan data.",
				TechnicalRootCause:  fmt.Sprintf("Mount %s (%s) free %.1f GB / %.1f GB.", disk.MountPoint, disk.Filesystem, float64(disk.FreeBytes)/1e9, float64(disk.TotalBytes)/1e9),
				RecommendedFix:      "Bersihkan image Docker tidak terpakai atau arsipkan file lama ke /Backups.",
				ActionID:            "clean_cache",
				ActionLabel:         "Clean Temporary Cache",
			})
		}
	}

	stoppedNames := []string{}
	for _, a := range appList {
		if a.Installed && a.Status != "running" {
			stoppedNames = append(stoppedNames, a.Name)
		}
	}
	if len(stoppedNames) > 0 {
		findings = append(findings, Finding{
			ID:                  "stopped-services",
			Severity:            "warning",
			Category:            "Services",
			Title:               fmt.Sprintf("%d installed container(s) stopped (%s)", len(stoppedNames), strings.Join(stoppedNames, ", ")),
			BeginnerExplanation: "Terdapat layanan container terpasang yang saat ini dalam status berhenti.",
			TechnicalRootCause:  fmt.Sprintf("Service state != running for: %s.", strings.Join(stoppedNames, ", ")),
			RecommendedFix:      "Mulai ulang layanan dan periksa log container untuk memverifikasi tidak ada konflik port.",
			ActionID:            "restart_stopped_apps",
			ActionLabel:         "Start Stopped Containers",
		})
	}

	for _, n := range nodes {
		if n.IsLocal {
			continue
		}
		switch n.Status {
		case "offline":
			findings = append(findings, Finding{
				ID:                  "fleet-offline-" + n.ID,
				Severity:            "critical",
				Category:            "Fleet",
				Title:               fmt.Sprintf("Node Fleet %s (%s) terputus", n.Name, n.ClientOrg),
				BeginnerExplanation: fmt.Sprintf("Server %s (%s) berhenti mengirim sinyal heartbeat. Terakhir terlihat: %s.", n.Name, n.IPAddress, n.LastSeen),
				TechnicalRootCause:  fmt.Sprintf("Remote node %s (%s, %s) missed heartbeat deadline and entered offline state.", n.Name, n.IPAddress, n.Region),
				RecommendedFix:      "Periksa daya/jaringan node melalui tombol Ping di Servers & Fleet, lalu pastikan layanan kidea-fleet-agent berjalan.",
			})
		case "warning":
			var parts []string
			if n.CPUPercent != nil {
				parts = append(parts, fmt.Sprintf("CPU %.0f%%", *n.CPUPercent))
			}
			if n.MemPercent != nil {
				parts = append(parts, fmt.Sprintf("RAM %.0f%%", *n.MemPercent))
			}
			if n.DiskPercent != nil {
				parts = append(parts, fmt.Sprintf("Disk %.0f%%", *n.DiskPercent))
			}
			detail := strings.Join(parts, ", ")
			if detail == "" {
				detail = "skor kesehatan di bawah batas normal"
			}
			findings = append(findings, Finding{
				ID:                  "fleet-" + n.ID,
				Severity:            "warning",
				Category:            "Fleet",
				Title:               fmt.Sprintf("Node %s (%s) melewati ambang sumber daya", n.Name, n.ClientOrg),
				BeginnerExplanation: fmt.Sprintf("Node %s mengalami beban tinggi (%s).", n.Name, detail),
				TechnicalRootCause:  fmt.Sprintf("Remote node %s (%s) reported warning telemetry (%s).", n.Name, n.IPAddress, detail),
				RecommendedFix:      "Buka Infrastructure > Servers untuk memeriksa metrik dan beban kontainer pada node tersebut.",
			})
		case "pending":
			findings = append(findings, Finding{
				ID:                  "fleet-pending-" + n.ID,
				Severity:            "info",
				Category:            "Fleet",
				Title:               fmt.Sprintf("Node %s menunggu pendaftaran agen", n.Name),
				BeginnerExplanation: fmt.Sprintf("Node %s sudah dicatat di Hub, tetapi agen belum pernah terhubung.", n.Name),
				TechnicalRootCause:  fmt.Sprintf("Node %s (%s) has no completed agent handshake yet.", n.Name, n.IPAddress),
				RecommendedFix:      "Salin perintah pendaftaran agen (Linux/macOS/Windows) di Servers & Fleet dan jalankan di server target.",
			})
		}
	}

	if !m.DockerAvailable {
		findings = append(findings, Finding{
			ID:                  "docker-runtime-info",
			Severity:            "info",
			Category:            "Services",
			Title:               "Docker Engine unavailable",
			BeginnerExplanation: "Operasi container dinonaktifkan hingga Docker Engine tersedia.",
			TechnicalRootCause:  "Binary `docker` or compose plugin not found in system PATH.",
			RecommendedFix:      "Instal Docker Engine di host Linux atau deploy menggunakan KIDEA OS ISO.",
		})
	}

	summary := fmt.Sprintf("Host %s health %d/100 (%s). CPU %.1f%%, RAM %.1f%%, %d diagnostic finding(s).",
		m.Hostname, m.HealthScore, m.HealthStatus, m.CPUPercent, m.MemPercent, len(findings))

	return DiagnosisReport{
		GeneratedAt: time.Now().Format("15:04:05"),
		EngineUsed:  "KIDEA Diagnostic Rules Engine",
		HealthScore: m.HealthScore,
		Summary:     summary,
		Findings:    findings,
	}
}

func (d *Doctor) Chat(question string, m system.SystemMetrics, appList []apps.AppItem, nodes []fleet.ServerNode, logs []system.LogEntry) ChatResponse {
	d.mu.RLock()
	cfg := d.cfg
	d.mu.RUnlock()

	contextPrompt := buildSystemContext(m, appList, nodes, logs)

	if cfg.Provider == "gemini" && cfg.APIKey != "" {
		if reply, err := d.callGemini(cfg, contextPrompt, question); err == nil {
			return ChatResponse{Reply: reply, EngineUsed: "Gemini Cloud AI (" + cfg.Model + ")", Timestamp: time.Now().Format("15:04:05")}
		}
	}
	if cfg.Provider == "openai" && cfg.APIKey != "" {
		if reply, err := d.callOpenAI(cfg, contextPrompt, question); err == nil {
			return ChatResponse{Reply: reply, EngineUsed: "OpenAI-Compatible Cloud AI", Timestamp: time.Now().Format("15:04:05")}
		}
	}
	if cfg.Provider == "ollama" {
		if reply, err := d.callOllama(cfg, contextPrompt, question); err == nil {
			return ChatResponse{Reply: reply, EngineUsed: "Ollama Local AI (" + cfg.Model + ")", Timestamp: time.Now().Format("15:04:05")}
		}
	}

	return ChatResponse{
		Reply:      d.localSmartAnswer(question, m, appList, nodes, logs),
		EngineUsed: "KIDEA Built-in Diagnostic Engine (Offline)",
		Timestamp:  time.Now().Format("15:04:05"),
	}
}

func buildSystemContext(m system.SystemMetrics, appList []apps.AppItem, nodes []fleet.ServerNode, logs []system.LogEntry) string {
	var b strings.Builder
	b.WriteString("Anda adalah KIDEA Diagnostics Assistant untuk infrastruktur Linux Server & NAS. Jawab ringkas, teknis akurat, dalam Bahasa Indonesia.\n")
	b.WriteString(fmt.Sprintf("LIVE TELEMETRY: Host=%s, OS=%s, CPU=%s (%d threads, %.1f%% load), RAM=%.2fGB/%.2fGB (%.1f%%), Health=%d/100 (%s).\n",
		m.Hostname, m.KernelVersion, m.CPUModel, m.CPUCores, m.CPUPercent,
		float64(m.MemUsedBytes)/1e9, float64(m.MemTotalBytes)/1e9, m.MemPercent, m.HealthScore, m.HealthStatus))
	for _, disk := range m.Disks {
		b.WriteString(fmt.Sprintf("DISK %s: %.1f%% used (%.1f GB free / %.1f GB total).\n", disk.MountPoint, disk.UsedPercent, float64(disk.FreeBytes)/1e9, float64(disk.TotalBytes)/1e9))
	}
	b.WriteString("INSTALLED APPS: ")
	for _, a := range appList {
		if a.Installed {
			b.WriteString(fmt.Sprintf("%s[%s, :%d] ", a.Name, a.Status, a.Port))
		}
	}
	b.WriteString("\nFLEET NODES: ")
	for _, n := range nodes {
		if n.CPUPercent != nil && n.MemPercent != nil && n.DiskPercent != nil {
			b.WriteString(fmt.Sprintf("%s(%s, %s, CPU:%.0f%% RAM:%.0f%% Disk:%.0f%%) ", n.Name, n.ClientOrg, n.Status, *n.CPUPercent, *n.MemPercent, *n.DiskPercent))
		} else {
			b.WriteString(fmt.Sprintf("%s(%s, %s, telemetry unavailable) ", n.Name, n.ClientOrg, n.Status))
		}
	}
	b.WriteString("\nRECENT LOGS:\n")
	start := len(logs) - 6
	if start < 0 {
		start = 0
	}
	for _, l := range logs[start:] {
		b.WriteString(fmt.Sprintf("[%s][%s][%s] %s\n", l.Timestamp, l.Level, l.Source, l.Message))
	}
	return b.String()
}

func (d *Doctor) localSmartAnswer(q string, m system.SystemMetrics, appList []apps.AppItem, nodes []fleet.ServerNode, logs []system.LogEntry) string {
	ql := strings.ToLower(q)

	if strings.Contains(ql, "ram") || strings.Contains(ql, "memori") || strings.Contains(ql, "lambat") || strings.Contains(ql, "memory") {
		return fmt.Sprintf(
			"**Analisis Memori (%s):**\n"+
				"• Pemakaian RAM: **%.1f%%** (%.2f GB dari %.2f GB, tersedia %.2f GB).\n"+
				"• Beban CPU: **%.1f%%** pada %d core/thread (%s).\n\n"+
				"**Rekomendasi:**\n"+
				"1. Hentikan container yang tidak aktif melalui **Infrastructure > Containers**.\n"+
				"2. Pada KIDEA OS Linux, ZRAM swap menjaga stabilitas pada host memori 2–8 GB.\n"+
				"3. Jalankan **Apply Low-Memory Profile** pada tab Auto-Diagnosis bila RAM > 80%%.",
			m.Hostname, m.MemPercent, float64(m.MemUsedBytes)/1e9, float64(m.MemTotalBytes)/1e9, float64(m.MemFreeBytes)/1e9,
			m.CPUPercent, m.CPUCores, m.CPUModel,
		)
	}

	if strings.Contains(ql, "disk") || strings.Contains(ql, "storage") || strings.Contains(ql, "nas") || strings.Contains(ql, "penuh") || strings.Contains(ql, "penyimpanan") {
		diskSummary := "Tidak ada disk terdeteksi."
		if len(m.Disks) > 0 {
			d0 := m.Disks[0]
			diskSummary = fmt.Sprintf("Volume **%s** terpakai **%.1f%%** (tersedia **%.1f GB** dari %.1f GB, status: %s).",
				d0.MountPoint, d0.UsedPercent, float64(d0.FreeBytes)/1e9, float64(d0.TotalBytes)/1e9, d0.Health)
		}
		return fmt.Sprintf(
			"**Analisis Penyimpanan:**\n• %s\n\n"+
				"**Rekomendasi:**\n"+
				"1. Kelola direktori dan network share SMB/NFS di **Infrastructure > Storage**.\n"+
				"2. Pertahankan ruang kosong minimal 15%% untuk log sistem dan operasi database.",
			diskSummary,
		)
	}

	if strings.Contains(ql, "klien") || strings.Contains(ql, "client") || strings.Contains(ql, "fleet") || strings.Contains(ql, "server") || strings.Contains(ql, "node") {
		sum := fleet.SummarizeNodes(nodes)
		var offlineNodes, warnNodes []string
		for _, n := range nodes {
			if n.Status == "offline" {
				offlineNodes = append(offlineNodes, fmt.Sprintf("**%s** (%s — %s)", n.Name, n.IPAddress, n.LastSeen))
			} else if n.Status == "warning" {
				cpu, mem, disk := 0.0, 0.0, 0.0
				if n.CPUPercent != nil {
					cpu = *n.CPUPercent
				}
				if n.MemPercent != nil {
					mem = *n.MemPercent
				}
				if n.DiskPercent != nil {
					disk = *n.DiskPercent
				}
				warnNodes = append(warnNodes, fmt.Sprintf("**%s** (CPU %.0f%%, RAM %.0f%%, Disk %.0f%%)", n.Name, cpu, mem, disk))
			}
		}
		lines := []string{
			fmt.Sprintf("**Ringkasan Server Fleet (%d Node — 100%% Gratis):**", sum.Total),
			fmt.Sprintf("• Status: **%d Terhubung**, **%d Peringatan**, **%d Terputus**, **%d Menunggu Agen**.", sum.Online, sum.Warning, sum.Offline, sum.Pending),
		}
		if len(offlineNodes) > 0 {
			lines = append(lines, "• **Terputus:** "+strings.Join(offlineNodes, "; "))
		}
		if len(warnNodes) > 0 {
			lines = append(lines, "• **Peringatan:** "+strings.Join(warnNodes, "; "))
		}
		if len(offlineNodes) == 0 && len(warnNodes) == 0 {
			lines = append(lines, "• Semua node aktif berada dalam kondisi sehat.")
		}
		lines = append(lines, "\nBuka **Infrastructure > Servers** untuk ping node, atur interval heartbeat, atau menyalin perintah agen Linux/macOS/Windows.")
		return strings.Join(lines, "\n")
	}

	running, stopped := 0, 0
	for _, a := range appList {
		if a.Installed {
			if a.Status == "running" {
				running++
			} else {
				stopped++
			}
		}
	}
	return fmt.Sprintf(
		"**Ringkasan Kesehatan (%s):**\n"+
			"• **Skor Kesehatan:** %d/100 (%s)\n"+
			"• **CPU:** %.1f%% (%d thread) | **RAM:** %.1f%% (%.2f GB tersedia)\n"+
			"• **Kontainer:** %d berjalan, %d berhenti | **Server:** %d node\n\n"+
			"Ajukan pertanyaan terkait RAM, storage, kontainer, atau hubungkan Gemini / OpenAI / Ollama di tab **AI Provider**.",
		m.Hostname, m.HealthScore, m.HealthStatus, m.CPUPercent, m.CPUCores, m.MemPercent, float64(m.MemFreeBytes)/1e9,
		running, stopped, len(nodes),
	)
}

func (d *Doctor) callGemini(cfg Config, sysCtx, question string) (string, error) {
	model := cfg.Model
	if model == "" {
		model = "gemini-2.5-flash"
	}
	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s", model, cfg.APIKey)
	payload := map[string]any{
		"contents": []map[string]any{
			{
				"role": "user",
				"parts": []map[string]string{
					{"text": sysCtx + "\nPERTANYAAN PENGGUNA:\n" + question},
				},
			},
		},
	}
	body, _ := json.Marshal(payload)
	resp, err := d.client.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("gemini error %d: %s", resp.StatusCode, string(raw))
	}
	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("empty gemini response")
	}
	return parsed.Candidates[0].Content.Parts[0].Text, nil
}

func (d *Doctor) callOpenAI(cfg Config, sysCtx, question string) (string, error) {
	endpoint := cfg.OpenAIURL
	if endpoint == "" {
		endpoint = "https://api.openai.com/v1/chat/completions"
	}
	model := cfg.Model
	if model == "" {
		model = "gpt-4o-mini"
	}
	payload := map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": sysCtx},
			{"role": "user", "content": question},
		},
	}
	body, _ := json.Marshal(payload)
	req, _ := http.NewRequest("POST", endpoint, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	resp, err := d.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("openai error %d", resp.StatusCode)
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Choices) == 0 {
		return "", fmt.Errorf("empty openai response")
	}
	return parsed.Choices[0].Message.Content, nil
}

func (d *Doctor) callOllama(cfg Config, sysCtx, question string) (string, error) {
	endpoint := cfg.OllamaURL
	if endpoint == "" {
		endpoint = "http://127.0.0.1:11434"
	}
	model := cfg.Model
	if model == "" {
		model = "llama3.2"
	}
	payload := map[string]any{
		"model":  model,
		"stream": false,
		"messages": []map[string]string{
			{"role": "system", "content": sysCtx},
			{"role": "user", "content": question},
		},
	}
	body, _ := json.Marshal(payload)
	resp, err := d.client.Post(endpoint+"/api/chat", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("ollama error %d", resp.StatusCode)
	}
	var parsed struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || parsed.Message.Content == "" {
		return "", fmt.Errorf("empty ollama response")
	}
	return parsed.Message.Content, nil
}
