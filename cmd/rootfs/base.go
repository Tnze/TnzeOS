package main

import (
	"io/fs"
	"strings"

	"github.com/Tnze/TnzeOS/bundles/rootfs"
)

// defaultBase returns the basic rootfs environment. The files are written
// here in source form; rootfs.Pkg packs them into a tar so modes, symlinks and
// FIFOs survive into the final image.
//
// The files are laid out in tar order: a directory must appear before its
// children.
func defaultBase(target, libc string) *rootfs.Base {
	const (
		s6Current   = "etc/s6-linux-init/current"
		s6RunImage  = s6Current + "/run-image"
		s6Service   = s6RunImage + "/service"
		s6Svscan    = s6Service + "/.s6-svscan"
		s6Log       = s6Service + "/s6-svscan-log"
		s6Shutdownd = s6Service + "/s6-linux-init-shutdownd"
		s6Runleveld = s6Service + "/s6-linux-init-runleveld"
	)

	fill := strings.NewReplacer(
		"__TNZE_TARGET__", target,
		"__TNZE_LIBC__", libc,
	).Replace

	return &rootfs.Base{Files: []rootfs.File{
		// Top-level layout.
		dir("usr", 0o755),
		dir("usr/bin", 0o755),
		dir("usr/sbin", 0o755),
		dir("usr/lib", 0o755),
		dir("usr/lib64", 0o755),
		link("bin", "usr/bin"),
		link("sbin", "usr/sbin"),
		link("lib", "usr/lib"),
		link("lib64", "usr/lib64"),

		dir("etc", 0o755),
		dir("var", 0o755),
		dir("var/log", 0o755),
		dir("var/spool", 0o755),
		dir("var/tmp", 0o777|fs.ModeSticky),
		link("var/run", "../run"),
		link("var/lock", "../run"),
		dir("dev", 0o755),
		dir("proc", 0o755),
		dir("sys", 0o755),
		dir("run", 0o755),
		dir("tmp", 0o777|fs.ModeSticky),
		dir("mnt", 0o755),
		dir("media", 0o755),
		dir("opt", 0o755),
		dir("srv", 0o755),
		dir("root", 0o700),
		dir("home", 0o755),

		// utmp/wtmp bookkeeping files used by agetty.
		file("var/log/wtmp", "", 0o644),
		file("var/log/btmp", "", 0o644),
		file("var/log/lastlog", "", 0o644),

		// System identity and user database.
		file("etc/passwd", `root:x:0:0:root:/root:/bin/sh
nobody:x:65534:65534:nobody:/nonexistent:/bin/false
`, 0o644),
		file("etc/group", `root:x:0:
tty:x:5:
utmp:x:22:
nobody:x:65534:
nogroup:x:65534:
`, 0o644),
		file("etc/shadow", `root:!::0:::::
nobody:!::0:::::
`, 0o600),
		file("etc/hostname", "tnzeos\n", 0o644),
		file("etc/hosts", "127.0.0.1 localhost\n::1 localhost\n", 0o644),
		file("etc/nsswitch.conf", `passwd: files
group: files
shadow: files
hosts: files dns
`, 0o644),
		file("etc/resolv.conf", `# Configure the DNS resolver here, for example:
# nameserver 1.1.1.1
`, 0o644),
		file("etc/fstab", `# <file system> <mount point> <type> <options> <dump> <pass>
proc            /proc         proc     defaults           0 0
sysfs           /sys          sysfs    defaults           0 0
devtmpfs        /dev          devtmpfs mode=0755,nosuid  0 0
tmpfs           /tmp          tmpfs    mode=1777,nosuid,nodev 0 0
`, 0o644),
		file("etc/os-release", fill(`NAME="TnzeOS"
ID=tnzeos
PRETTY_NAME="TnzeOS (__TNZE_TARGET__, __TNZE_LIBC__, s6)"
`), 0o644),
		file("etc/shells", "/bin/sh\n/bin/bash\n", 0o644),
		file("etc/profile", `export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
export PS1='[\u@\h \W]\$ '
`, 0o644),
		file("root/.profile", "[ -r /etc/profile ] && . /etc/profile\n", 0o644),
		file("etc/motd", fill(`
Welcome to TnzeOS.
This is a __TNZE_TARGET__ __TNZE_LIBC__ system supervised by s6.

`), 0o644),

		// Console shell and sysvinit-compatible entry points.
		file("usr/bin/console-shell", `#!/bin/sh
exec /bin/sh -l
`, 0o755),
		file("usr/sbin/init", `#!/usr/bin/execlineb -S0

/usr/bin/s6-linux-init -v 1 -m 0022 -c /etc/s6-linux-init/current -p /usr/bin:/bin -d /dev -- "$@"
`, 0o755),
		file("usr/sbin/halt", `#!/usr/bin/execlineb -S0

/usr/bin/s6-linux-init-hpr -h $@
`, 0o755),
		file("usr/sbin/poweroff", `#!/usr/bin/execlineb -S0

/usr/bin/s6-linux-init-hpr -p $@
`, 0o755),
		file("usr/sbin/reboot", `#!/usr/bin/execlineb -S0

/usr/bin/s6-linux-init-hpr -r $@
`, 0o755),
		link("usr/sbin/shutdown", "/usr/bin/s6-linux-init-shutdown"),
		link("usr/sbin/telinit", "/usr/bin/s6-linux-init-telinit"),
		link("init", "sbin/init"),

		// s6-linux-init configuration and run-image.
		dir("etc/s6-linux-init", 0o755),
		dir(s6Current, 0o755),
		dir(s6Current+"/env", 0o755),
		dir(s6Current+"/scripts", 0o755),
		dir(s6RunImage, 0o755),
		dir(s6RunImage+"/service", 0o755),
		dir(s6Svscan, 0o755),
		dir(s6Log, 0o755),
		dir(s6Shutdownd, 0o755),
		dir(s6Runleveld, 0o755),
		dir(s6RunImage+"/uncaught-logs", 0o755),

		file(s6Svscan+"/SIGQUIT", `#!/usr/bin/execlineb -P
`, 0o755),
		file(s6Svscan+"/SIGINT", `#!/usr/bin/execlineb -P
/usr/bin/s6-linux-init-shutdown -r -- now
`, 0o755),
		file(s6Svscan+"/SIGUSR1", `#!/usr/bin/execlineb -P
/usr/bin/s6-linux-init-shutdown -p -- now
`, 0o755),
		file(s6Svscan+"/SIGUSR2", `#!/usr/bin/execlineb -P
/usr/bin/s6-linux-init-shutdown -h -- now
`, 0o755),
		file(s6Svscan+"/SIGPWR", `#!/usr/bin/execlineb -P
/usr/bin/s6-linux-init-shutdown -p -- now
`, 0o755),
		file(s6Svscan+"/SIGWINCH", `#!/usr/bin/execlineb -P
`, 0o755),
		file(s6Svscan+"/SIGTERM", `#!/usr/bin/execlineb -P
`, 0o755),
		file(s6Svscan+"/crash", `#!/usr/bin/execlineb -P
/usr/bin/redirfd -w 2 /dev/console
/usr/bin/fdmove -c 1 2
/usr/bin/foreground { /usr/bin/s6-linux-init-echo -- "s6-svscan crashed. Rebooting." }
/usr/bin/s6-linux-init-hpr -fr
`, 0o755),
		file(s6Svscan+"/finish", `#!/usr/bin/execlineb -P
/usr/bin/redirfd -w 2 /dev/console
/usr/bin/fdmove -c 1 2
/usr/bin/foreground { /usr/bin/s6-linux-init-echo -- "s6-svscan exited. Rebooting." }
/usr/bin/s6-linux-init-hpr -fr
`, 0o755),

		fifo(s6Log + "/fifo"),
		file(s6Log+"/notification-fd", "3\n", 0o644),
		file(s6Log+"/run", `#!/usr/bin/execlineb -P
/usr/bin/redirfd -w 1 /dev/null
/usr/bin/redirfd -rnb 0 fifo
/usr/bin/s6-log -bpd3 -- t /run/uncaught-logs
`, 0o755),

		fifo(s6Shutdownd + "/fifo"),
		file(s6Shutdownd+"/notification-fd", "3\n", 0o644),
		file(s6Shutdownd+"/run", `#!/usr/bin/execlineb -P
/usr/bin/s6-linux-init-shutdownd -d3 -c /etc/s6-linux-init/current -g 3000
`, 0o755),

		file(s6Runleveld+"/notification-fd", "3\n", 0o644),
		file(s6Runleveld+"/run", `#!/usr/bin/execlineb -P
/usr/bin/fdmove -c 2 1
/usr/bin/fdmove 1 3
/usr/bin/s6-ipcserver -1 -a 0700 -c 1 -- s
/usr/bin/s6-sudod -dt30000 -- /etc/s6-linux-init/current/scripts/runlevel
`, 0o755),

		file(s6Current+"/scripts/rc.init", `#!/bin/sh
# TnzeOS stage 2 init.

mount_pseudo() {
	[ -x /usr/bin/mount ] || return 0
	/usr/bin/mount "$@" 2>/dev/null || true
}

mount_pseudo -t proc proc /proc
mount_pseudo -t sysfs sysfs /sys
mount_pseudo -t tmpfs -o mode=1777,nosuid,nodev tmpfs /tmp

if [ -r /proc/sys/kernel/hostname ] && [ -r /etc/hostname ]; then
	read -r hostname < /etc/hostname
	[ -z "$hostname" ] || echo "$hostname" > /proc/sys/kernel/hostname 2>/dev/null || true
fi

mkdir -p /run/service
: > /run/utmp

# agetty launches a root shell directly. Only create a service for a console
# that actually exists, so a missing device does not cause a respawn loop.
if [ -x /usr/sbin/agetty ] && [ -x /usr/bin/console-shell ]; then
	for tty in ttyAMA0 ttyS0 tty1; do
		[ -c "/dev/$tty" ] || continue
		dir="/run/service/getty-$tty"
		mkdir -p "$dir"
		cat > "$dir/run" <<EOF
#!/bin/sh
exec /usr/sbin/agetty --autologin root --login-program /usr/bin/console-shell 115200 $tty
EOF
		chmod 0755 "$dir/run"
	done
fi

exec /usr/bin/s6-svscanctl -a /run/service
`, 0o755),
		file(s6Current+"/scripts/rc.shutdown", `#!/bin/sh -e
exec >/dev/console 2>&1
echo "TnzeOS is shutting down."
`, 0o755),
		file(s6Current+"/scripts/rc.shutdown.final", `#!/bin/sh
exit 0
`, 0o755),
		file(s6Current+"/scripts/runlevel", `#!/bin/sh -e
test "$#" -gt 0 || { echo "runlevel: missing argument" >&2; exit 100; }
exit 0
`, 0o755),
	}}
}

func dir(path string, mode fs.FileMode) rootfs.File {
	return rootfs.File{Path: path, Mode: fs.ModeDir | mode}
}

func file(path, data string, mode fs.FileMode) rootfs.File {
	return rootfs.File{Path: path, Mode: mode, Data: data}
}

func link(path, target string) rootfs.File {
	return rootfs.File{Path: path, Mode: fs.ModeSymlink | 0o777, Link: target}
}

func fifo(path string) rootfs.File {
	return rootfs.File{Path: path, Mode: fs.ModeNamedPipe | 0o644}
}
