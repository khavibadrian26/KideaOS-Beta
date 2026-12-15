// SPDX-License-Identifier: Apache-2.0

import React, { useRef, useState } from 'react';
import { Terminal, Play, Trash2, Copy } from 'lucide-react';
import { api } from '../api';

interface TerminalViewProps {
  onRefreshLogs: () => void;
  onToast: (level: 'success' | 'error' | 'info', text: string) => void;
}

const PRESET_CMDS = ['status', 'uptime', 'df -h', 'free -h', 'apps', 'fleet', 'ai diagnose', 'help'];

export const TerminalView: React.FC<TerminalViewProps> = ({ onRefreshLogs, onToast }) => {
  const [cmd, setCmd] = useState('');
  const [cmdHistory, setCmdHistory] = useState<string[]>([]);
  const [histCursor, setHistCursor] = useState(-1);
  const [entries, setEntries] = useState<{ cmd: string; output: string }[]>([
    {
      cmd: 'help',
      output:
        'KIDEA Safe Console (whitelisted diagnostic commands — no direct root shell exposure).\nSelect a preset command above or type a command below.',
    },
  ]);
  const outRef = useRef<HTMLDivElement>(null);

  const runCmd = async (input: string) => {
    const trimmed = input.trim();
    if (!trimmed) return;
    setCmd('');
    setCmdHistory((prev) => [trimmed, ...prev.slice(0, 29)]);
    setHistCursor(-1);

    if (trimmed.toLowerCase() === 'clear') {
      setEntries([]);
      return;
    }
    try {
      const res = await api.execTerminal(trimmed);
      setEntries((prev) => [...prev, { cmd: trimmed, output: res.output }]);
      onRefreshLogs();
      setTimeout(() => {
        outRef.current?.scrollTo({ top: outRef.current.scrollHeight });
      }, 30);
    } catch {
      setEntries((prev) => [...prev, { cmd: trimmed, output: 'Error executing command.' }]);
    }
  };

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'ArrowUp') {
      e.preventDefault();
      const next = Math.min(cmdHistory.length - 1, histCursor + 1);
      if (cmdHistory[next] !== undefined) {
        setHistCursor(next);
        setCmd(cmdHistory[next]);
      }
    } else if (e.key === 'ArrowDown') {
      e.preventDefault();
      const next = histCursor - 1;
      if (next < 0) {
        setHistCursor(-1);
        setCmd('');
      } else {
        setHistCursor(next);
        setCmd(cmdHistory[next] ?? '');
      }
    }
  };

  const copyTranscript = () => {
    const text = entries.map((e) => `$ ${e.cmd}\n${e.output}`).join('\n\n');
    navigator.clipboard?.writeText(text);
    onToast('info', 'Console transcript copied.');
  };

  return (
    <div className="p-4 md:p-6 space-y-6 max-w-[1600px] mx-auto">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-medium text-[var(--text-primary)]">Safe Terminal</h1>
          <p className="text-xs text-[var(--text-secondary)]">
            Whitelisted diagnostic command runner executed safely by <code className="font-mono">kidead</code>
          </p>
        </div>

        <div className="flex items-center gap-2">
          <button
            onClick={copyTranscript}
            className="kidea-btn-secondary inline-flex items-center gap-2 px-3 py-1.5 text-xs"
          >
            <Copy className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
            Copy Output
          </button>
          <button
            onClick={() => setEntries([])}
            className="kidea-btn-secondary inline-flex items-center gap-2 px-3 py-1.5 text-xs"
          >
            <Trash2 className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
            Clear
          </button>
        </div>
      </div>

      <div className="kidea-panel overflow-hidden flex flex-col h-[calc(100vh-14rem)] min-h-[420px]">
        <div className="px-4 py-2.5 border-b border-[var(--border-default)] bg-[var(--bg-elevated)] flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2 text-xs font-mono text-[var(--text-primary)]">
            <Terminal className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
            <span>kidea@server:~</span>
          </div>

          <div className="flex flex-wrap gap-1.5">
            {PRESET_CMDS.map((p) => (
              <button
                key={p}
                onClick={() => runCmd(p)}
                className="px-2 py-0.5 rounded bg-[var(--bg-surface)] border border-[var(--border-default)] hover:border-[var(--accent)] text-xs font-mono text-[var(--accent)]"
              >
                {p}
              </button>
            ))}
          </div>
        </div>

        <div
          ref={outRef}
          className="flex-1 overflow-y-auto p-4 bg-[#070a10] text-[#eef0f5] font-mono text-xs space-y-3"
        >
          {entries.map((item, idx) => (
            <div key={idx} className="space-y-1">
              <div className="text-[#4cc38a]">
                <span className="text-[#68b5ff]">kidea@control</span>:~$ {item.cmd}
              </div>
              <pre className="text-[#eef0f5] whitespace-pre-wrap leading-relaxed pl-3 border-l border-[rgba(238,240,245,0.10)]">
                {item.output}
              </pre>
            </div>
          ))}
        </div>

        <form
          onSubmit={(e) => {
            e.preventDefault();
            runCmd(cmd);
          }}
          className="p-3 border-t border-[var(--border-default)] bg-[var(--bg-elevated)] flex items-center gap-2"
        >
          <span className="text-[var(--accent)] font-mono text-xs pl-1">$</span>
          <input
            value={cmd}
            onChange={(e) => setCmd(e.target.value)}
            onKeyDown={handleKeyDown}
            placeholder="Enter command (status, uptime, df -h, free -h, apps, fleet, ai diagnose)"
            className="flex-1 bg-transparent text-xs font-mono text-[var(--text-primary)] focus:outline-none"
          />
          <button
            type="submit"
            className="kidea-btn-primary px-3 py-1.5 text-xs inline-flex items-center gap-1.5"
          >
            <Play className="w-4 h-4" strokeWidth={1.5} />
            Run
          </button>
        </form>
      </div>
    </div>
  );
};
