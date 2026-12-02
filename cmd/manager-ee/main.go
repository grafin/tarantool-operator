package main

import (
	"tarantool-operator/internal/operator/manager"
	"tarantool-operator/pkg/sdk/edition"
)

func main() {
	manager.Run(manager.Config{ForceEdition: edition.EE})
}
