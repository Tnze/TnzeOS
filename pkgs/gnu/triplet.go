package gnu

// PlatformTriplets is bundle of platform triplets for autoconf building system.
type PlatformTriplets struct {
	// Build is triplet for the building machine (should be the local machine).
	Build string

	// Host is triplet for the machine that the artifacts runs on.
	Host string

	// Target triplet is only used on the compilers. Indicate the target platform of the compiler.
	Target string
}

func (p *PlatformTriplets) BuildArg() string  { return "--build=" + p.Build }
func (p *PlatformTriplets) HostArg() string   { return "--host=" + p.Host }
func (p *PlatformTriplets) TargetArg() string { return "--target=" + p.Target }
