# conclim

`conclim` is a small Go library that limits how many operations run at once. Mainly a project for learning Go concurrency.

## Install

Requires Go 1.27.4 or later.

```sh
go get github.com/fcasibu/conclim
```

## Quick start

Create one limiter per resource and share it across goroutines. Acquire a slot before doing the work, then defer its release.

```go
package main

import (
	"context"
	"fmt"

	"github.com/fcasibu/conclim"
)

func main() {
    lim, err := conclim.New(conclim.DefaultConfig())
    if err != nil {
        fmt.Println(err)
        return
    }
    defer lim.Close()

    permit, err := lim.Acquire(context.Background())
    if err != nil {
        fmt.Println(err)
        return
    }
    defer permit.Release()
    fmt.Println("Work...")
}
```
