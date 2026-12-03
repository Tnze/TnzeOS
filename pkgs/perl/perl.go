package perl

import (
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "5.44.0"

// https://www.cpan.org/src/5.0/perl-5.44.0.tar.gz

// configureArgs are the answers passed to Perl's interactive Configure script.
// -des accepts the defaults for everything not given here.
var configureArgs = []string{
	"-des",
	"-Dprefix=/usr",
	"-Dcc=gcc",
}

// PerlPkg builds Perl. It is needed to run OpenSSL's Configure script.
type PerlPkg struct {
	Source  *source.SourcePkg `dep-type:"input"`
	Base    build.Pkg         `dep-type:"build" dep-name:"base"`
	Sysroot build.Pkg         `dep-type:"sysroot" dep-name:"sysroot"`

	Name string

	// Target is the GNU triplet to build for. Empty means native.
	Target string
	// Build is the GNU triplet of the build machine for a Canadian cross.
	Build string
}

// args returns the Configure answers. In a cross build Configure builds a
// build-machine miniperl and generate_uudmap itself, then produces the target
// perl. The build-machine perl is used again at install time (see Evaluate).
func (p *PerlPkg) args() []string {
	if p.Target == "" {
		return append([]string{}, configureArgs...)
	}
	args := []string{
		"-des",
		"-Dprefix=/usr",
		"-Dcc=" + p.Target + "-gcc",
		"-Dar=" + p.Target + "-ar",
		"-Dnm=" + p.Target + "-nm",
		"-Dranlib=" + p.Target + "-ranlib",
		"-Dusecrosscompile",
		"-Dtargetarch=" + p.Target,
		// A non-empty targethost makes Configure finish instead of stopping
		// after the cross-compile probe; without it Configure expects a hand
		// written config.sh and Makefile. The build machine cannot execute
		// target programs (there is no emulator in the build container), so use
		// the adb runner, which Configure creates as an empty script. Every
		// execute-and-check probe therefore falls back to a conservative
		// answer. The build itself only runs the build-machine miniperl.
		"-Dtargethost=" + p.Target,
		"-Dtargetrun=adb",
	}
	return args
}

// Descriptor implements [build.Pkg].
func (p *PerlPkg) Descriptor() *build.PkgDesc {
	name := p.Name
	if name == "" {
		name = "perl"
	}
	desc := build.Descriptor(name, p.Source.Version, build.CategoryDefault, p)
	desc.Config = strings.Join(p.args(), " ")
	if p.Target != "" {
		desc.Config += "\x00cross-no-emulator"
	}
	return desc
}

// Evaluate implements [build.Pkg].
func (p *PerlPkg) Evaluate(ctx build.BuildContext) error {
	src, err := p.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	if p.Target != "" {
		// Perl's Configure builds a build-machine miniperl and generate_uudmap
		// with a fresh Configure that defaults to "cc". The prebuilt compiler is
		// installed as "gcc" only, so provide a writable "cc" on PATH.
		if err := ctx.Run("mkdir", "-p", "bin"); err != nil {
			return err
		}
		if err := ctx.Run("ln", "-sfn", "/usr/bin/gcc", "bin/cc"); err != nil {
			return err
		}
		ctx.SetEnv("PATH", "/build/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	}

	// Perl's Configure writes its build system next to the sources, which are
	// mounted read-only, so build from a writable copy.
	const workSrc = "source"
	if err := ctx.Run("cp", "-a", src, workSrc); err != nil {
		return err
	}

	if p.Target != "" {
		// Two probes run the test program directly instead of through the
		// cross-aware $run helper: the C99-flags check and the lchown check.
		// A target binary cannot run here, so drop the run and accept a
		// successful compile and link as the answer.
		if err := ctx.Run("sed", "-i", "s| && \\./try||", workSrc+"/Configure"); err != nil {
			return err
		}
		if err := installConfigureRunner(ctx, workSrc); err != nil {
			return err
		}
	}

	// Invoke Configure through an absolute path: in a cross build Configure
	// locates its source tree from $0 and builds the host miniperl next to it.
	absSrc := "/build/" + workSrc
	configure := "cd " + absSrc + " && sh " + absSrc + "/Configure " + strings.Join(p.args(), " ")
	if err := ctx.Run("bash", "-c", configure); err != nil {
		return err
	}

	makeArgs := []string{"-C", workSrc}
	if p.Target != "" {
		// Build steps that run a perl (manisort, buildtoc) must use the build
		// machine interpreter, not the target one.
		makeArgs = append(makeArgs, "RUN_PERL=/usr/bin/perl")
	}
	if err := ctx.Run(append([]string{"make"}, makeArgs...)...); err != nil {
		return err
	}
	installArgs := append(append([]string{"make"}, makeArgs...), "install", "DESTDIR="+ctx.Output())
	return ctx.Run(installArgs...)
}

// installConfigureRunner places a Cross/run-adb script that Configure uses for
// its cross probes. There is no target emulator in the build container, so the
// script rebuilds each test program with the build machine's compiler and runs
// that. Perl is configured without long doubles, so NV is IEEE double on both
// the LP64 build machine and the LP64 target, which keeps the probe answers
// close. Tests whose source does not build natively are treated as succeeding
// without output.
func installConfigureRunner(ctx build.BuildContext, workSrc string) error {
	cmd := `mkdir -p ` + workSrc + `/Cross && cat > ` + workSrc + `/Cross/run-adb <<'EOF'
#!/bin/sh
# Run a Perl Configure test program on the build machine.
exe=$1
if [ -n "$exe" ]; then
  shift
fi
case "$exe" in
  ./*)
    src="$exe.c"
    host="$exe.host"
    if [ -f "$src" ] && gcc -o "$host" "$src" -lm -ldl -lpthread -lutil 2>/dev/null; then
      "$host" "$@"
      rc=$?
      rm -f "$host"
      exit $rc
    fi
    ;;
esac
exit 0
EOF
chmod 755 ` + workSrc + `/Cross/run-adb`
	return ctx.Run("bash", "-c", cmd)
}

var _ build.Pkg = (*PerlPkg)(nil)
