// Command zero-downtime-migrations reviews SQL and Liquibase migration files for blocking operations.
package main

import (
	"os"

	zdm "github.com/Trysac/sk039-zero-downtime-migrations"
)

func main() { os.Exit(zdm.RunCLI(os.Args[1:], os.Stdout, os.Stderr)) }
