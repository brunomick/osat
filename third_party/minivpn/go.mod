module github.com/ooni/minivpn

go 1.25

// pinning for backwards-incompatible change
// replace gitlab.com/yawning/obfs4.git v0.0.0-20220204003609-77af0cba934d => gitlab.com/yawning/obfs4.git v0.0.0-20210511220700-e330d1b7024b

require (
	github.com/apex/log v1.9.0
	github.com/google/go-cmp v0.5.9
	github.com/google/martian v2.1.0+incompatible
	github.com/refraction-networking/utls v1.8.2
)

require golang.org/x/exp v0.0.0-20240325151524-a685a6edb6d8

require (
	github.com/andybalholm/brotli v1.3.0 // indirect
	github.com/klauspost/compress v1.21.0 // indirect
	github.com/pkg/errors v0.9.1 // indirect
	github.com/stretchr/testify v1.8.4 // indirect
	golang.org/x/crypto v0.36.0 // indirect
	golang.org/x/sys v0.31.0 // indirect
)
