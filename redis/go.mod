module github.com/zaidfadhil/cerra/redis

go 1.27

require (
	github.com/redis/go-redis/v9 v9.24.1
	github.com/zaidfadhil/cerra v0.1.9
)

require (
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	go.uber.org/atomic v1.12.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
)

replace github.com/zaidfadhil/cerra => ../
