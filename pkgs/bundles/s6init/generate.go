package s6init

import (
	"strings"
	"testing/fstest"
)

const execlineShebang = "#!/usr/bin/execlineb -P"

func (b *S6InitBundle) skelFS() fstest.MapFS {
	return fstest.MapFS{
		"rc.init": {
			Mode: 0o755,
			Data: []byte(strings.Join(b.rcInitScript(), "\n") + "\n"),
		},
		"rc.shutdown": {
			Mode: 0o755,
			Data: []byte(strings.Join(b.rcShutdownScript(), "\n") + "\n"),
		},
		"runlevel": {
			Mode: 0o755,
			Data: []byte(execlineShebang + "\n# runlevel changes are not configured\n"),
		},
		"rc.shutdown.final": {
			Mode: 0o755,
			Data: []byte(execlineShebang + "\n# nothing to do\n"),
		},
	}
}

func (b *S6InitBundle) rcInitScript() []string {
	lines := []string{
		execlineShebang,
		foregroundInstruction([]string{"mount", "-t", "proc", "proc", "/proc"}),
		foregroundInstruction([]string{"mount", "-t", "sysfs", "sysfs", "/sys"}),
		foregroundInstruction([]string{"mount", "-t", "tmpfs", "-o", "mode=1777", "tmpfs", "/tmp"}),
		foregroundInstruction([]string{"s6-rc-init", "/run/service"}),
	}
	for _, cmd := range b.initCommands {
		lines = append(lines, foregroundInstruction(cmd))
	}
	lines = append(lines, execlineWords([]string{"s6-rc", "-u", "change", defaultBundleName}))
	return lines
}

func (b *S6InitBundle) rcShutdownScript() []string {
	lines := []string{execlineShebang}
	for _, cmd := range b.shutdownCommands {
		lines = append(lines, foregroundInstruction(cmd))
	}
	lines = append(lines, execlineWords([]string{"s6-rc", "-v2", "-bDa", "change"}))
	return lines
}
