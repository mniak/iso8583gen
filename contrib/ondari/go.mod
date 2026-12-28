module github.com/mniak/iso8583gen/contrib/ondari

go 1.26.0

require (
	github.com/mniak/iso8583gen v0.0.2
	github.com/mniak/ondari v0.3.0
	github.com/stretchr/testify v1.12.1
)

require (
	github.com/mniak/tlv v0.0.3 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
)

replace github.com/mniak/iso8583gen => ../..
