// Lệnh coffee-server là server của Coffee POS.
package main

import (
	"fmt"
	"os"

	"github.com/lehieu2003/coffee-pos/server/internal/version"
)

func main() {
	if len(os.Args) != 2 || os.Args[1] != "version" {
		fmt.Fprintln(os.Stderr, "Cách dùng: coffee-server version")
		os.Exit(2)
	}
	fmt.Println(version.Version)
}
