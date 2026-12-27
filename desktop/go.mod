module github.com/lehieu2003/coffee-pos/desktop

go 1.27.5

tool github.com/egoist/mygo/cmd/mygo

// Gói npm có thể chứa file Go.
ignore ./frontend/node_modules

require (
	github.com/egoist/mygo v1.0.0-beta.16
	github.com/lehieu2003/coffee-pos/api v0.0.0
	golang.org/x/mod v0.44.0
	golang.org/x/text v0.45.0
)

require (
	github.com/ProtonMail/go-crypto v1.4.1 // indirect
	github.com/apapsch/go-jsonmerge/v2 v2.0.0 // indirect
	github.com/cloudflare/circl v1.6.2 // indirect
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/klauspost/compress v1.18.6 // indirect
	github.com/oapi-codegen/runtime v1.10.1 // indirect
	github.com/ulikunitz/xz v0.5.15 // indirect
	go.digitalxero.dev/rpm v0.3.4 // indirect
	golang.org/x/crypto v0.62.0 // indirect
	golang.org/x/image v0.46.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
)

replace github.com/lehieu2003/coffee-pos/api => ../api
