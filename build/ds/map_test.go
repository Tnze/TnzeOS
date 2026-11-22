package ds

import (
	"fmt"
)

func ExampleBTreeMap() {
	m := NewBTreeMap[string, struct{}]()
	m.Put("/", struct{}{})
	m.Put("/usr/bin", struct{}{})
	m.Put("/usr/local/bin", struct{}{})
	m.Put("/usr/lib", struct{}{})
	m.Put("/usr/local/lib", struct{}{})
	m.Put("/etc", struct{}{})
	m.Put("/var", struct{}{})

	for path, _ := range m.AscendAll() {
		fmt.Println(path)
	}

	// Output:
	// /
	// /etc
	// /usr/bin
	// /usr/lib
	// /usr/local/bin
	// /usr/local/lib
	// /var
}
